package cli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/w52bai/saleae-auto/capture-controller/internal/api"
	"github.com/w52bai/saleae-auto/capture-controller/internal/config"
	"github.com/w52bai/saleae-auto/capture-controller/internal/core"
)

// 常驻服务探测与拉起；优先复用已运行服务，避免重复监听 8765。

// serveArgs builds the command line for the spawned service. An explicit
// --config must exist, so a missing default path falls back to built-in defaults.
func serveArgs(apiAddr, configPath string, mock bool) []string {
	args := []string{"serve", "--api", apiAddr}
	if configPath != "" {
		if _, err := os.Stat(configPath); err == nil {
			args = append(args, "--config", configPath)
		}
	}
	if mock {
		args = append(args, "--mock")
	}
	return args
}

// EnsureService verifies a service is reachable, launching a detached
// capture-controller serve process if needed.
func EnsureService(ctx context.Context, apiAddr, configPath string, cfg *config.Config, mock, noSpawn bool) error {
	if probeHealth(ctx, apiAddr) {
		return nil
	}
	if noSpawn {
		return fmt.Errorf("服务 %s 未运行，且已指定 --no-spawn", apiAddr)
	}
	exe, err := controllerExecutable()
	if err != nil {
		return err
	}
	args := serveArgs(apiAddr, configPath, mock)
	logPath := serviceLogPath(cfg)
	logFile, openErr := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if openErr != nil {
		logFile = nil
	}
	cmd := exec.Command(exe, args...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Stdin = nil
	configureDetached(cmd)
	if err = cmd.Start(); err != nil {
		return fmt.Errorf("启动服务进程失败（%s serve）: %w", exe, err)
	}
	_ = cmd.Process.Release()
	if logFile != nil {
		_ = logFile.Close()
	}

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if probeReady(ctx, apiAddr) {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("等待服务启动超时: %w", ctx.Err())
		case <-time.After(250 * time.Millisecond):
		}
	}
	return fmt.Errorf("服务进程已启动，但 %s 在 15 秒内未就绪（详见 %s）", apiAddr, logPath)
}

// EnsureMultiService verifies a multi-session service is reachable, launching
// a detached `capture-controller serve --multi` process if needed.
func EnsureMultiService(ctx context.Context, apiAddr, multiPath string, mock, noSpawn bool) error {
	if probeHealth(ctx, apiAddr) {
		return nil
	}
	if noSpawn {
		return fmt.Errorf("服务 %s 未运行，且已指定 --no-spawn", apiAddr)
	}
	exe, err := controllerExecutable()
	if err != nil {
		return err
	}
	args := []string{"serve", "--multi", multiPath, "--api", apiAddr}
	if mock {
		args = append(args, "--mock")
	}
	logPath := serviceLogPath(nil)
	logFile, openErr := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if openErr != nil {
		logFile = nil
	}
	cmd := exec.Command(exe, args...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Stdin = nil
	configureDetached(cmd)
	if err = cmd.Start(); err != nil {
		return fmt.Errorf("启动多会话服务进程失败（%s serve --multi）: %w", exe, err)
	}
	_ = cmd.Process.Release()
	if logFile != nil {
		_ = logFile.Close()
	}
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if probeReady(ctx, apiAddr) {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("等待多会话服务启动超时: %w", ctx.Err())
		case <-time.After(250 * time.Millisecond):
		}
	}
	return fmt.Errorf("多会话服务已启动，但 %s 在 20 秒内未就绪（详见 %s）", apiAddr, logPath)
}

func probeHealth(ctx context.Context, apiAddr string) bool {
	probeCtx, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
	defer cancel()
	client := api.NewClient(apiAddr)
	if _, err := client.Health(probeCtx); err != nil {
		return false
	}
	return true
}

// probeReady also waits out the service's initial Logic 2 connection attempt,
// so a start request sent right after spawning does not race CONNECTING.
func probeReady(ctx context.Context, apiAddr string) bool {
	probeCtx, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
	defer cancel()
	client := api.NewClient(apiAddr)
	if _, err := client.Health(probeCtx); err != nil {
		return false
	}
	st, err := client.Status(probeCtx)
	if err != nil {
		return false
	}
	return st.State != core.StateConnecting
}

func controllerExecutable() (string, error) {
	if env := os.Getenv("CAPTURE_CONTROLLER_BIN"); env != "" {
		return env, nil
	}
	self, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("无法定位当前可执行文件: %w", err)
	}
	dir := filepath.Dir(self)
	name := "capture-controller"
	if strings.EqualFold(filepath.Ext(self), ".exe") {
		name += ".exe"
	}
	candidate := filepath.Join(dir, name)
	if _, statErr := os.Stat(candidate); statErr == nil {
		return candidate, nil
	}
	if strings.Contains(strings.ToLower(filepath.Base(self)), "capture-controller") {
		return self, nil
	}
	if found, lookErr := exec.LookPath(name); lookErr == nil {
		return found, nil
	}
	return "", fmt.Errorf("找不到 capture-controller 可执行文件（查找了 %s 和 PATH，可用 CAPTURE_CONTROLLER_BIN 指定）", candidate)
}

func serviceLogPath(cfg *config.Config) string {
	dir := "./logs"
	if cfg != nil && cfg.Logging.Directory != "" {
		dir = cfg.Logging.Directory
	}
	_ = os.MkdirAll(dir, 0o755)
	return filepath.Join(dir, "service.log")
}
