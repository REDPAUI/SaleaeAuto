// Package cli implements the built-in start/stop/status/devices subcommands
// and the service auto-start used by both the CLI and the GUI. The CLI never
// keeps capture state in its own process: every command talks to the resident
// service over HTTP.
package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/w52bai/saleae-auto/capture-controller/internal/api"
	"github.com/w52bai/saleae-auto/capture-controller/internal/config"
	"github.com/w52bai/saleae-auto/capture-controller/internal/core"
)

// DefaultAPIAddress is used when neither flags nor configuration provide one.
const DefaultAPIAddress = "127.0.0.1:8765"

// Options are shared by the subcommands.
type Options struct {
	API     string
	Config  string
	Save    string
	Mock    bool
	NoSpawn bool
	JSON    bool
	Stdout  io.Writer
	Stderr  io.Writer
}

// Run executes the CLI subcommands and returns a process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		printUsage(stdout)
		return 0
	}
	opts := Options{Stdout: stdout, Stderr: stderr}
	switch args[0] {
	case "start":
		return runStart(args[1:], opts)
	case "stop":
		return runStop(args[1:], opts)
	case "status":
		return runStatus(args[1:], opts)
	case "devices":
		return runDevices(args[1:], opts)
	default:
		fmt.Fprintf(stderr, "未知子命令 %q\n\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `capture-controller - Saleae 自动抓波控制器命令行

用法:
  capture-controller start   [--config config.yaml] [--api host:port] [--mock] [--no-spawn] [--json]
  capture-controller stop    [--save 输出.sal] [--api host:port] [--json]
  capture-controller status  [--api host:port] [--json]
  capture-controller devices [--api host:port] [--json]

说明:
  start 和 stop 是两个独立进程，真正的采集会话由常驻服务管理。
  服务地址优先级: --api > 环境变量 CAPTURE_CONTROLLER_API > 配置文件 api.address > `+DefaultAPIAddress+`
  start 在服务未运行时会尝试拉起同目录下的 capture-controller 服务（--no-spawn 可禁用）。
`)
}

func runStart(args []string, opts Options) int {
	fs := flag.NewFlagSet("start", flag.ContinueOnError)
	fs.SetOutput(opts.Stderr)
	fs.StringVar(&opts.API, "api", "", "服务地址")
	fs.StringVar(&opts.Config, "config", "", "YAML 配置文件")
	fs.BoolVar(&opts.Mock, "mock", false, "以 Mock 模式启动服务")
	fs.BoolVar(&opts.NoSpawn, "no-spawn", false, "禁止自动启动服务")
	fs.BoolVar(&opts.JSON, "json", false, "JSON 输出")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	var cfg *config.Config
	if opts.Config != "" {
		loaded, err := config.Load(opts.Config)
		if err != nil {
			fmt.Fprintln(opts.Stderr, err)
			return 1
		}
		abs, _ := filepath.Abs(opts.Config)
		resolved := loaded.ResolvePaths(filepath.Dir(abs))
		cfg = &resolved
	}
	apiAddr := resolveAPIAddress(opts.API, cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := EnsureService(ctx, apiAddr, opts.Config, cfg, opts.Mock, opts.NoSpawn); err != nil {
		fmt.Fprintln(opts.Stderr, "无法连接或启动服务:", err)
		return 2
	}

	client := api.NewClient(apiAddr)
	callCtx, callCancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer callCancel()
	var st core.Status
	var err error
	if cfg != nil {
		st, err = client.StartWithConfig(callCtx, *cfg)
	} else {
		st, err = client.Start(callCtx)
	}
	if err != nil {
		fmt.Fprintln(opts.Stderr, "开始采集失败:", err)
		return 1
	}
	return printStatus(opts, st, "采集已开始")
}

func runStop(args []string, opts Options) int {
	fs := flag.NewFlagSet("stop", flag.ContinueOnError)
	fs.SetOutput(opts.Stderr)
	fs.StringVar(&opts.API, "api", "", "服务地址")
	fs.StringVar(&opts.Save, "save", "", "保存路径（覆盖配置中的命名规则）")
	fs.BoolVar(&opts.JSON, "json", false, "JSON 输出")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	apiAddr := resolveAPIAddress(opts.API, nil)
	client := api.NewClient(apiAddr)
	healthCtx, healthCancel := context.WithTimeout(context.Background(), 5*time.Second)
	_, err := client.Health(healthCtx)
	healthCancel()
	if err != nil {
		fmt.Fprintf(opts.Stderr, "服务未运行（%s），没有可停止的采集: %v\n", apiAddr, err)
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	st, err := client.Stop(ctx, opts.Save)
	if err != nil {
		fmt.Fprintln(opts.Stderr, "停止采集失败:", err)
		return 1
	}
	return printStatus(opts, st, "采集已停止")
}

func runStatus(args []string, opts Options) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(opts.Stderr)
	fs.StringVar(&opts.API, "api", "", "服务地址")
	fs.BoolVar(&opts.JSON, "json", false, "JSON 输出")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	apiAddr := resolveAPIAddress(opts.API, nil)
	client := api.NewClient(apiAddr)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	st, err := client.Status(ctx)
	if err != nil {
		fmt.Fprintf(opts.Stderr, "服务未运行（%s）: %v\n", apiAddr, err)
		return 2
	}
	return printStatus(opts, st, "")
}

func runDevices(args []string, opts Options) int {
	fs := flag.NewFlagSet("devices", flag.ContinueOnError)
	fs.SetOutput(opts.Stderr)
	fs.StringVar(&opts.API, "api", "", "服务地址")
	fs.BoolVar(&opts.JSON, "json", false, "JSON 输出")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	apiAddr := resolveAPIAddress(opts.API, nil)
	client := api.NewClient(apiAddr)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	devices, err := client.Devices(ctx)
	if err != nil {
		fmt.Fprintf(opts.Stderr, "读取设备列表失败: %v\n", err)
		return 2
	}
	if opts.JSON {
		data, _ := json.MarshalIndent(devices, "", "  ")
		fmt.Fprintln(opts.Stdout, string(data))
		return 0
	}
	if len(devices) == 0 {
		fmt.Fprintln(opts.Stdout, "没有可用设备")
		return 0
	}
	for _, d := range devices {
		sim := ""
		if d.Simulation && !strings.Contains(d.Model, "模拟") {
			sim = "（模拟）"
		}
		fmt.Fprintf(opts.Stdout, "%s  id=%s  型号=%s%s\n", d.Kind, d.ID, d.Model, sim)
	}
	return 0
}

func printStatus(opts Options, st core.Status, title string) int {
	if opts.JSON {
		data, _ := json.MarshalIndent(st, "", "  ")
		fmt.Fprintln(opts.Stdout, string(data))
		return 0
	}
	if title != "" {
		fmt.Fprintln(opts.Stdout, title)
	}
	mock := ""
	if st.Mock {
		mock = "（MOCK 模拟模式）"
	}
	fmt.Fprintf(opts.Stdout, "状态: %s%s\n", st.State, mock)
	if st.TaskID != "" {
		fmt.Fprintf(opts.Stdout, "任务 ID: %s（capture_id=%d）\n", st.TaskID, st.CaptureID)
	}
	if st.DeviceModel != "" {
		fmt.Fprintf(opts.Stdout, "设备: %s  id=%s\n", st.DeviceModel, st.DeviceID)
	}
	fmt.Fprintf(opts.Stdout, "模式: %s\n", st.Mode)
	if st.ElapsedSeconds > 0 {
		fmt.Fprintf(opts.Stdout, "已运行: %.1f 秒\n", st.ElapsedSeconds)
	}
	if st.SaveStage != "" {
		fmt.Fprintf(opts.Stdout, "保存: %s\n", st.SaveStage)
	}
	if st.SavePath != "" {
		fmt.Fprintf(opts.Stdout, "文件: %s\n", st.SavePath)
	}
	if st.LastError != "" {
		fmt.Fprintf(opts.Stdout, "错误: %s\n", st.LastError)
	}
	return 0
}

func resolveAPIAddress(flagValue string, cfg *config.Config) string {
	if flagValue != "" {
		return flagValue
	}
	if env := os.Getenv("CAPTURE_CONTROLLER_API"); env != "" {
		return env
	}
	if cfg != nil && cfg.API.Address != "" {
		return cfg.API.Address
	}
	return DefaultAPIAddress
}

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
