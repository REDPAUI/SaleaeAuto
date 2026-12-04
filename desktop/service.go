package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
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

// localHTTP bypasses system proxies for 127.0.0.1 requests. Per-request
// deadlines come from the context, so long stop/save operations are allowed.
var localHTTP = &http.Client{
	Transport: &http.Transport{Proxy: nil},
}

func serviceBaseURL() string {
	if v := strings.TrimSpace(os.Getenv("SALEAE_API_URL")); v != "" {
		return strings.TrimRight(v, "/")
	}
	return "http://127.0.0.1:8765"
}

func serviceDataDir() string {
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

func serviceBinaryPath() (string, error) {
	dir := serviceDataDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if len(embeddedController) > 0 {
		sum := sha256.Sum256(embeddedController)
		binDir := filepath.Join(dir, "bin", hex.EncodeToString(sum[:8]))
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			return "", err
		}
		path := filepath.Join(binDir, embeddedControllerName())
		if st, err := os.Stat(path); err == nil && st.Size() == int64(len(embeddedController)) {
			return path, nil
		}
		tmp := path + ".tmp"
		if err := os.WriteFile(tmp, embeddedController, 0o755); err != nil {
			return "", err
		}
		_ = os.Remove(path)
		if err := os.Rename(tmp, path); err != nil {
			return "", err
		}
		return path, nil
	}
	exe, _ := os.Executable()
	base := filepath.Dir(exe)
	for _, p := range []string{
		filepath.Join(base, embeddedControllerName()),
		filepath.Join(base, "..", "Resources", embeddedControllerName()),
		filepath.Join(base, "..", "MacOS", embeddedControllerName()),
	} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	return "", fmt.Errorf("未找到控制器服务程序 %s", embeddedControllerName())
}

func serviceHealthy() bool {
	client := &http.Client{Timeout: 1200 * time.Millisecond, Transport: &http.Transport{Proxy: nil}}
	resp, err := client.Get(serviceBaseURL() + "/api/v1/health")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}

// ensureService starts the bundled capture-controller when no instance is
// listening. It is safe to call repeatedly.
func ensureService() error {
	svcMu.Lock()
	defer svcMu.Unlock()
	if serviceHealthy() {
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
	listen := strings.TrimPrefix(strings.TrimPrefix(serviceBaseURL(), "http://"), "https://")
	if i := strings.IndexByte(listen, '/'); i >= 0 {
		listen = listen[:i]
	}
	args := []string{"serve", "--api", listen}
	if multi {
		args = append(args, "--multi", multiPath)
	}
	if os.Getenv("SALEAE_MOCK") == "1" {
		args = append(args, "--mock")
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir = dataDir
	if svcLogFile != nil {
		cmd.Stdout = svcLogFile
		cmd.Stderr = svcLogFile
	}
	configureServiceProcess(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动控制器服务失败: %w", err)
	}
	svcCmd = cmd
	svcOwned = true
	svcMulti = multi
	svcMultiPath = multiPath
	if waitHealth(15*time.Second) && (!multi || serviceSupportsMulti()) {
		return nil
	}
	tail := logTail(filepath.Join(dataDir, "service.log"), 400)
	if tail != "" {
		return fmt.Errorf("控制器服务未就绪: %s", tail)
	}
	return fmt.Errorf("控制器服务未在预期时间内就绪")
}

func serviceSupportsMulti() bool {
	client := &http.Client{Timeout: 1200 * time.Millisecond, Transport: &http.Transport{Proxy: nil}}
	resp, err := client.Get(serviceBaseURL() + "/api/v1/sessions")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode >= 200 && resp.StatusCode < 300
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
			return map[string]any{"ok": false, "error": "已有外部控制器服务占用 8765，无法切换服务模式；请先停止该服务"}
		}
		if serviceCapturing() {
			return map[string]any{"ok": false, "error": "当前有采集任务，无法重启控制器服务"}
		}
		stopOwnedLocked()
	}
	if waitPort(serviceListenAddr(), 1*time.Second) {
		return map[string]any{"ok": false, "error": "8765 端口仍被占用，无法启动控制器服务"}
	}
	if err := startServiceLocked(desiredMulti, multiPath); err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}
	return map[string]any{"ok": true, "reused": false, "multi": desiredMulti}
}

func serviceListenAddr() string {
	listen := strings.TrimPrefix(strings.TrimPrefix(serviceBaseURL(), "http://"), "https://")
	if i := strings.IndexByte(listen, '/'); i >= 0 {
		listen = listen[:i]
	}
	return listen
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

func serviceCapturing() bool {
	client := &http.Client{Timeout: 1200 * time.Millisecond, Transport: &http.Transport{Proxy: nil}}
	if resp, err := client.Get(serviceBaseURL() + "/api/v1/sessions"); err == nil {
		defer resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			data, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
			var payload struct {
				Sessions []struct {
					Status struct {
						State string `json:"state"`
					} `json:"status"`
				} `json:"sessions"`
			}
			if json.Unmarshal(data, &payload) == nil {
				for _, sess := range payload.Sessions {
					switch sess.Status.State {
					case "CAPTURING", "STOPPING", "SAVING":
						return true
					}
				}
			}
			return false
		}
	}
	resp, err := client.Get(serviceBaseURL() + "/api/v1/capture/status")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	s := string(data)
	return strings.Contains(s, `"state":"CAPTURING"`) ||
		strings.Contains(s, `"state":"STOPPING"`) ||
		strings.Contains(s, `"state":"SAVING"`)
}

func stopOwnedLocked() {
	if svcOwned && svcCmd != nil && svcCmd.Process != nil {
		_ = svcCmd.Process.Kill()
		_, _ = svcCmd.Process.Wait()
	}
	svcOwned = false
	svcCmd = nil
	svcMulti = false
	svcMultiPath = ""
	if svcLogFile != nil {
		_ = svcLogFile.Close()
		svcLogFile = nil
	}
}

func stopOwnedService() {
	svcMu.Lock()
	defer svcMu.Unlock()
	if svcOwned && serviceCapturing() {
		// Leave the service running so an in-flight capture can still finish
		// and save. The next launch will reuse it.
		svcOwned = false
		svcCmd = nil
		if svcLogFile != nil {
			_ = svcLogFile.Close()
			svcLogFile = nil
		}
		return
	}
	stopOwnedLocked()
}
