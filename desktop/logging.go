package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// logRequest 是界面通过 IPC 上报的错误/诊断信息。
type logRequest struct {
	Level   string `json:"level"`
	Message string `json:"message"`
}

var desktopLogMu sync.Mutex

// desktopLogf 把桌面壳、IPC 和界面错误追加到 service/desktop.log。
// 控制器自身的日志仍写入 service.log。
func desktopLogf(format string, args ...any) {
	dir := serviceDataDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	desktopLogMu.Lock()
	defer desktopLogMu.Unlock()
	f, err := os.OpenFile(filepath.Join(dir, "desktop.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintf(f, "%s %s\n", time.Now().Format(time.RFC3339), fmt.Sprintf(format, args...))
}

func handleLogRequest(req logRequest) {
	level := req.Level
	if level == "" {
		level = "error"
	}
	message := req.Message
	if len(message) > 4000 {
		message = message[:4000]
	}
	desktopLogf("UI[%s] %s", level, message)
}
