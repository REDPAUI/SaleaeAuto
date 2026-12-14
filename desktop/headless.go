package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Headless server 生命周期：只停止本应用启动的进程，端口被外部占用时复用而不是强杀。

type headlessRequest struct {
	Path              string `json:"path"`
	Address           string `json:"address"`
	AllowUncalibrated bool   `json:"allow_uncalibrated"`
}

var (
	headlessMu      sync.Mutex
	headlessCmd     *exec.Cmd
	headlessOwned   bool
	headlessAddr    string
	headlessLogFile *os.File
)

func ensureHeadlessServer(req headlessRequest) map[string]any {
	path := strings.TrimSpace(req.Path)
	addr := strings.TrimSpace(req.Address)
	if path == "" {
		return map[string]any{"ok": false, "error": "请选择 Headless server 可执行文件"}
	}
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return map[string]any{"ok": false, "error": fmt.Sprintf("Headless server 路径无效: %s", path)}
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		return map[string]any{"ok": false, "error": fmt.Sprintf("服务地址必须是 host:port（当前 %q）", addr)}
	}
	if !isLoopbackHost(host) {
		return map[string]any{"ok": false, "error": fmt.Sprintf("选择本地可执行文件时，服务地址必须是本机地址（当前 %s）", addr)}
	}

	headlessMu.Lock()
	defer headlessMu.Unlock()

	if portOpen(addr) {
		return map[string]any{"ok": true, "started": false, "existing": true, "address": addr}
	}
	if headlessOwned && headlessCmd != nil {
		if headlessAddr == addr && waitPort(addr, 8*time.Second) {
			return map[string]any{"ok": true, "started": false, "address": addr}
		}
		stopHeadlessLocked()
	}

	dir := filepath.Dir(path)
	if headlessLogFile == nil {
		logPath := filepath.Join(serviceDataDir(), "headless.log")
		_ = os.MkdirAll(filepath.Dir(logPath), 0o755)
		if f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
			headlessLogFile = f
			fmt.Fprintf(f, "\n=== %s start %s %s ===\n", time.Now().Format(time.RFC3339), path, addr)
		}
	}

	args := []string{"--port", port}
	if req.AllowUncalibrated {
		args = append(args, "--allow-uncalibrated-devices")
	}
	desktopLogf("启动 Headless server: %s args=%v", path, args)
	cmd := exec.Command(path, args...)
	cmd.Dir = dir
	if headlessLogFile != nil {
		cmd.Stdout = headlessLogFile
		cmd.Stderr = headlessLogFile
	}
	configureServiceProcess(cmd)
	if err := cmd.Start(); err != nil {
		desktopLogf("启动 Headless server 失败: %v", err)
		return map[string]any{"ok": false, "error": "启动 Headless server 失败: " + err.Error()}
	}
	headlessCmd = cmd
	headlessOwned = true
	headlessAddr = addr
	if waitPort(addr, 30*time.Second) {
		return map[string]any{"ok": true, "started": true, "address": addr}
	}
	tail := ""
	if headlessLogFile != nil {
		tail = logTail(filepath.Join(serviceDataDir(), "headless.log"), 500)
	}
	stopHeadlessLocked()
	if tail != "" {
		desktopLogf("Headless server 未就绪: %s", tail)
		return map[string]any{"ok": false, "error": "Headless server 未就绪: " + tail}
	}
	desktopLogf("Headless server 未在预期时间内监听 %s", addr)
	return map[string]any{"ok": false, "error": "Headless server 未在预期时间内监听 " + addr}
}

func stopHeadlessServer() {
	headlessMu.Lock()
	defer headlessMu.Unlock()
	stopHeadlessLocked()
}

func stopHeadlessLocked() {
	if headlessOwned && headlessCmd != nil && headlessCmd.Process != nil {
		_ = headlessCmd.Process.Kill()
		_, _ = headlessCmd.Process.Wait()
	}
	headlessOwned = false
	headlessCmd = nil
	headlessAddr = ""
	if headlessLogFile != nil {
		_ = headlessLogFile.Close()
		headlessLogFile = nil
	}
}

var shutdownOnce sync.Once

// shutdownServices 关闭本应用启动的服务。若控制器归本应用所有，先请求停止
// 并保存采集，再终止进程；外部控制器不会被误杀。
func shutdownServices() {
	shutdownOnce.Do(func() {
		svcMu.Lock()
		owned := svcOwned
		svcMu.Unlock()
		if owned {
			gracefulStopCapture()
		}
		svcMu.Lock()
		stopOwnedLocked()
		svcMu.Unlock()
		stopHeadlessServer()
		cleanupServiceRuntime()
	})
}

func isLoopbackHost(host string) bool {
	h := strings.Trim(strings.ToLower(host), "[]")
	return h == "127.0.0.1" || h == "localhost" || h == "::1"
}

func portOpen(addr string) bool {
	conn, err := net.DialTimeout("tcp", addr, 400*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func waitPort(addr string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if portOpen(addr) {
			return true
		}
		time.Sleep(250 * time.Millisecond)
	}
	return portOpen(addr)
}

func pickExecutableReply() map[string]any {
	path, err := pickExecutable()
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}
	return map[string]any{"ok": true, "path": path}
}

func headlessEnsureReply(raw []byte) map[string]any {
	var req headlessRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return map[string]any{"ok": false, "error": "无法解析 Headless 启动参数: " + err.Error()}
	}
	return ensureHeadlessServer(req)
}

func headlessEnsureFromData(data any) map[string]any {
	payload, err := json.Marshal(data)
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}
	// Energy IPC 可能传对象，也可能传 [对象]；前者直接解析，后者取第一个参数。
	var args []json.RawMessage
	if err := json.Unmarshal(payload, &args); err == nil && len(args) > 0 {
		return headlessEnsureReply(args[0])
	}
	return headlessEnsureReply(payload)
}

func stopHeadlessReply() map[string]any {
	stopHeadlessServer()
	return map[string]any{"ok": true}
}
