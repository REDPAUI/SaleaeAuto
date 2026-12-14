package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// 桌面控制器进程生命周期：启动、复用外部服务、切换单/多会话、重启与退出清理。

var (
	svcMu        sync.Mutex
	svcCmd       *exec.Cmd
	svcOwned     bool
	svcMulti     bool
	svcMultiPath string
	svcLogFile   *os.File
)

// localHTTP 用于桌面壳访问本机控制器。禁用系统代理；每次请求的超时由
// context 控制，停止并保存这类长操作允许超过一分钟。
var localHTTP = &http.Client{
	Transport: &http.Transport{Proxy: nil},
}

// probeHTTP 只用于健康检查和端口探测，统一使用短超时，避免阻塞界面。
var probeHTTP = &http.Client{
	Timeout:   1200 * time.Millisecond,
	Transport: &http.Transport{Proxy: nil},
}

func serviceBaseURL() string {
	if v := strings.TrimSpace(os.Getenv("SALEAE_API_URL")); v != "" {
		return strings.TrimRight(v, "/")
	}
	return "http://127.0.0.1:8765"
}

// serviceHostPort 从服务地址中取出 host:port，兼容 http:// 前缀和尾部路径。
func serviceHostPort() string {
	listen := strings.TrimPrefix(strings.TrimPrefix(serviceBaseURL(), "http://"), "https://")
	if i := strings.IndexByte(listen, '/'); i >= 0 {
		listen = listen[:i]
	}
	return listen
}

var (
	serviceDataDirOnce  sync.Once
	serviceDataDirValue string
)

// serviceDataDir 优先使用应用所在目录；该目录不可写（例如 /Applications 或无权限）
// 时回退到用户数据目录。
func serviceDataDir() string {
	serviceDataDirOnce.Do(func() {
		serviceDataDirValue = resolveServiceDataDir()
	})
	return serviceDataDirValue
}

func resolveServiceDataDir() string {
	if v := strings.TrimSpace(os.Getenv("SALAE_DATA_DIR")); v != "" {
		return filepath.Clean(v)
	}
	if base := appBaseDir(); base != "" {
		dir := filepath.Join(base, "SaleaeCaptureController", "service")
		if writableDir(dir) {
			return dir
		}
	}
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		if d, err := os.UserConfigDir(); err == nil {
			base = d
		} else {
			base = os.TempDir()
		}
	}
	return filepath.Join(base, "SaleaeCaptureController", "service")
}

func appBaseDir() string {
	if v := strings.TrimSpace(os.Getenv("SALAE_APP_DIR")); v != "" {
		return filepath.Clean(v)
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	exe = filepath.Clean(exe)
	if runtime.GOOS == "darwin" {
		dir := filepath.Dir(exe)
		for {
			if strings.EqualFold(filepath.Ext(dir), ".app") {
				return filepath.Dir(dir)
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return filepath.Dir(exe)
}

func writableDir(dir string) bool {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false
	}
	f, err := os.CreateTemp(dir, ".write-test-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

func serviceBinaryPath() (string, error) {
	if len(embeddedController) > 0 {
		return stageServiceBinary(embeddedController)
	}
	exe, _ := os.Executable()
	base := filepath.Dir(exe)
	for _, p := range []string{
		filepath.Join(base, embeddedControllerName()),
		filepath.Join(base, "..", "Resources", embeddedControllerName()),
		filepath.Join(base, "..", "MacOS", embeddedControllerName()),
	} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			data, readErr := os.ReadFile(p)
			if readErr != nil {
				return "", fmt.Errorf("读取控制器服务程序 %q 失败: %w", p, readErr)
			}
			return stageServiceBinary(data)
		}
	}
	return "", fmt.Errorf("未找到控制器服务程序 %s", embeddedControllerName())
}

// stageServiceBinary 把控制器 CLI 释放到运行时 bin 目录；应用退出时清理该目录。
func stageServiceBinary(data []byte) (string, error) {
	dir := serviceDataDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	binDir := filepath.Join(dir, "bin", hex.EncodeToString(sum[:8]))
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(binDir, embeddedControllerName())
	if st, err := os.Stat(path); err == nil && st.Size() == int64(len(data)) {
		writeCLIPath(path)
		return path, nil
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o755); err != nil {
		return "", err
	}
	_ = os.Remove(path)
	if err := os.Rename(tmp, path); err != nil {
		return "", err
	}
	writeCLIPath(path)
	return path, nil
}

// writeCLIPath 记录当前运行时 CLI 路径，供各平台的 saleae 命令读取。
func writeCLIPath(path string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	dir := filepath.Join(home, ".saleae")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	if err := os.WriteFile(filepath.Join(dir, "cli-path"), []byte(path+"\n"), 0o600); err != nil {
		desktopLogf("写入 CLI 路径标记失败: %v", err)
	}
}

// cleanupServiceRuntime 删除打开应用时释放的控制器 CLI，保留配置、日志和抓波文件。
func cleanupServiceRuntime() {
	if home, err := os.UserHomeDir(); err == nil {
		_ = os.Remove(filepath.Join(home, ".saleae", "cli-path"))
	}
	binRoot := filepath.Join(serviceDataDir(), "bin")
	var err error
	for attempt := 0; attempt < 12; attempt++ {
		err = os.RemoveAll(binRoot)
		if err == nil {
			desktopLogf("已清理运行时 CLI: %s", binRoot)
			return
		}
		time.Sleep(120 * time.Millisecond)
	}
	desktopLogf("清理运行时 CLI 失败: %v", err)
}

// probeOK 判断控制器指定接口是否返回 2xx，用于健康检查和能力探测。
func probeOK(path string) bool {
	resp, err := probeHTTP.Get(serviceBaseURL() + path)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}

func serviceHealthy() bool {
	return probeOK("/api/v1/health")
}

// ensureService 在端口未监听时拉起内置控制器；可重复调用。
func ensureService() error {
	svcMu.Lock()
	defer svcMu.Unlock()
	if serviceHealthy() {
		desktopLogf("ensureService: 复用已在运行的控制器 %s", serviceHostPort())
		return nil
	}
	if svcCmd != nil && svcCmd.Process != nil {
		if svcCmd.ProcessState == nil || !svcCmd.ProcessState.Exited() {
			if waitHealth(6 * time.Second) {
				return nil
			}
		}
	}
	return startServiceLocked(false, "")
}

func startServiceLocked(multi bool, multiPath string) error {
	bin, err := serviceBinaryPath()
	if err != nil {
		return err
	}
	dataDir := serviceDataDir()
	_ = os.MkdirAll(dataDir, 0o755)
	if svcLogFile == nil {
		f, err := os.OpenFile(filepath.Join(dataDir, "service.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err == nil {
			svcLogFile = f
		}
	}
	args := []string{"serve", "--api", serviceHostPort()}
	if multi {
		args = append(args, "--multi", multiPath)
	}
	if os.Getenv("SALEAE_MOCK") == "1" {
		args = append(args, "--mock")
	}
	if st, statErr := os.Stat(bin); statErr != nil {
		desktopLogf("控制器不可用: %v（%s）", statErr, bin)
	} else {
		// 通过 tar/Finder 解压时可能丢失可执行位；启动前补齐。
		if mode := st.Mode().Perm(); mode&0o111 == 0 {
			_ = os.Chmod(bin, 0o755)
		}
		desktopLogf("启动控制器: %s mode=%s args=%v", bin, st.Mode(), args)
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir = dataDir
	if svcLogFile != nil {
		cmd.Stdout = svcLogFile
		cmd.Stderr = svcLogFile
	}
	configureServiceProcess(cmd)
	if err := cmd.Start(); err != nil {
		desktopLogf("启动控制器失败: %v", err)
		return fmt.Errorf("启动控制器服务失败: %w", err)
	}
	svcCmd = cmd
	svcOwned = true
	svcMulti = multi
	svcMultiPath = multiPath
	if waitHealth(15*time.Second) && (!multi || serviceSupportsMulti()) {
		return nil
	}
	// 启动失败时清理已拉起的进程，避免下次重试覆盖句柄后留下孤儿进程。
	stopOwnedLocked()
	tail := logTail(filepath.Join(dataDir, "service.log"), 400)
	if out, probeErr := exec.Command(bin, "version").CombinedOutput(); probeErr != nil {
		desktopLogf("控制器版本探测失败: %v output=%s", probeErr, out)
	} else {
		desktopLogf("控制器版本探测: %s", strings.TrimSpace(string(out)))
	}
	if tail != "" {
		desktopLogf("控制器未就绪，service.log: %s", tail)
		return fmt.Errorf("控制器服务未就绪: %s", tail)
	}
	desktopLogf("控制器服务未在预期时间内就绪")
	return fmt.Errorf("控制器服务未在预期时间内就绪")
}

func serviceSupportsMulti() bool {
	return probeOK("/api/v1/sessions")
}

func restartServiceReply(mode, multiPath string, force bool) map[string]any {
	svcMu.Lock()
	defer svcMu.Unlock()
	desiredMulti := mode == "Headless_server" && multiPath != ""
	healthy := serviceHealthy()
	if healthy {
		currentMulti := serviceSupportsMulti()
		sameSpec := currentMulti == desiredMulti
		if sameSpec && !svcOwned {
			return map[string]any{"ok": true, "reused": true, "multi": currentMulti}
		}
		if sameSpec && !force && (!desiredMulti || svcMultiPath == "" || svcMultiPath == multiPath) {
			return map[string]any{"ok": true, "reused": true, "multi": currentMulti}
		}
		if !svcOwned {
			return map[string]any{"ok": false, "error": fmt.Sprintf("已有外部控制器服务占用 %s，无法切换服务模式；请先停止该服务", serviceHostPort())}
		}
		switch probeCaptureState() {
		case captureActive:
			return map[string]any{"ok": false, "error": "当前有采集任务，无法重启控制器服务"}
		case captureUnknown:
			return map[string]any{"ok": false, "error": "无法确认控制器采集状态，已拒绝重启；请稍后重试"}
		}
		stopOwnedLocked()
	}
	if waitPort(serviceHostPort(), 1*time.Second) {
		return map[string]any{"ok": false, "error": fmt.Sprintf("%s 端口仍被占用，无法启动控制器服务", serviceHostPort())}
	}
	if err := startServiceLocked(desiredMulti, multiPath); err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}
	return map[string]any{"ok": true, "reused": false, "multi": desiredMulti}
}

func waitHealth(timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if serviceHealthy() {
			return true
		}
		time.Sleep(250 * time.Millisecond)
	}
	return serviceHealthy()
}

func logTail(path string, max int) string {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return ""
	}
	if len(data) > max {
		data = data[len(data)-max:]
	}
	s := strings.TrimSpace(string(data))
	s = strings.ReplaceAll(s, "\r", "")
	if i := strings.LastIndexByte(s, '\n'); i >= 0 && len(s) > 240 {
		s = s[i+1:]
	}
	return s
}

type captureState int

const (
	captureIdle captureState = iota
	captureActive
	captureUnknown
)

func isBusyState(state string) bool {
	switch state {
	case "CAPTURING", "STOPPING", "SAVING":
		return true
	}
	return false
}

// probeCaptureState 区分“未采集 / 采集中 / 无法判断”。无法判断时调用方必须
// 保守处理，不能把控制器当成空闲进程停止。
func probeCaptureState() captureState {
	if resp, err := probeHTTP.Get(serviceBaseURL() + "/api/v1/sessions"); err == nil {
		defer resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			data, readErr := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
			if readErr != nil {
				return captureUnknown
			}
			var payload struct {
				Sessions *[]struct {
					Status struct {
						State string `json:"state"`
					} `json:"status"`
				} `json:"sessions"`
			}
			if json.Unmarshal(data, &payload) != nil || payload.Sessions == nil {
				return captureUnknown
			}
			for _, sess := range *payload.Sessions {
				if isBusyState(sess.Status.State) {
					return captureActive
				}
			}
			return captureIdle
		}
	}

	resp, err := probeHTTP.Get(serviceBaseURL() + "/api/v1/capture/status")
	if err != nil {
		return captureUnknown
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return captureUnknown
	}
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if readErr != nil {
		return captureUnknown
	}
	var payload struct {
		State string `json:"state"`
	}
	if json.Unmarshal(data, &payload) != nil || payload.State == "" {
		return captureUnknown
	}
	if isBusyState(payload.State) {
		return captureActive
	}
	return captureIdle
}

// gracefulStopCapture 在关闭应用前请求控制器停止并保存当前采集。
// 超时或失败时仍会由 shutdownServices 终止本应用启动的进程。
func gracefulStopCapture() {
	if !serviceHealthy() {
		return
	}
	if probeCaptureState() == captureIdle {
		return
	}
	path := "/api/v1/capture/stop"
	if serviceSupportsMulti() {
		path = "/api/v1/sessions/stop-all"
	}
	deadline := time.Now().Add(30 * time.Second)
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, serviceBaseURL()+path, strings.NewReader("{}"))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := localHTTP.Do(req)
	if err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	resp.Body.Close()

	// 控制器可能已在 STOPPING/SAVING（Stop 返回 409）；继续等待保存结束。
	for time.Now().Before(deadline) {
		if probeCaptureState() != captureActive {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// releaseServiceLocked 清空本进程持有的服务句柄，不终止外部进程。
func releaseServiceLocked() {
	svcOwned = false
	svcCmd = nil
	svcMulti = false
	svcMultiPath = ""
	if svcLogFile != nil {
		_ = svcLogFile.Close()
		svcLogFile = nil
	}
}

func stopOwnedLocked() {
	if svcOwned && svcCmd != nil && svcCmd.Process != nil {
		desktopLogf("停止本应用启动的控制器 pid=%d", svcCmd.Process.Pid)
		_ = svcCmd.Process.Kill()
		_, _ = svcCmd.Process.Wait()
	}
	releaseServiceLocked()
}
