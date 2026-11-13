// Command capture-controller is the Saleae capture controller. With no
// subcommand it opens the Unison GUI; "serve" runs the headless resident
// service, and start/stop/status/devices are the built-in CLI.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/w52bai/saleae-auto/capture-controller/internal/api"
	"github.com/w52bai/saleae-auto/capture-controller/internal/calibration"
	"github.com/w52bai/saleae-auto/capture-controller/internal/cli"
	"github.com/w52bai/saleae-auto/capture-controller/internal/config"
	"github.com/w52bai/saleae-auto/capture-controller/internal/core"
	"github.com/w52bai/saleae-auto/capture-controller/internal/gui"
	"github.com/w52bai/saleae-auto/capture-controller/internal/logging"
	"github.com/w52bai/saleae-auto/capture-controller/internal/mock"
	"github.com/w52bai/saleae-auto/capture-controller/internal/saleae"
)

const version = "0.1.0"

func main() {
	args := os.Args[1:]
	if isGUIMode(args) {
		hideConsoleIfOwned()
	}
	if len(args) > 0 && isCLICommand(args[0]) {
		os.Exit(cli.Run(args, os.Stdout, os.Stderr))
	}
	if err := run(args); err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}

func isCLICommand(cmd string) bool {
	switch cmd {
	case "start", "stop", "status", "devices":
		return true
	default:
		return false
	}
}

// isGUIMode is true when the executable was started without a CLI or service
// subcommand. A console is hidden only in that mode, and only when it belongs
// to this process alone; a console shared with the launching terminal is kept.
func isGUIMode(args []string) bool {
	if len(args) == 0 {
		return true
	}
	switch args[0] {
	case "serve", "start", "stop", "status", "devices", "calibration",
		"version", "--version", "-v", "help", "--help", "-h":
		return false
	default:
		return true
	}
}

func run(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "serve":
			return runServe(args[1:])
		case "calibration":
			return runCalibration(args[1:])
		case "version", "--version", "-v":
			fmt.Printf("capture-controller %s (Saleae Automation API 1.0.0)\n", version)
			return nil
		case "help", "--help", "-h":
			printUsage()
			return nil
		}
	}
	return runGUI(args)
}

func printUsage() {
	fmt.Print(`capture-controller - Saleae 自动抓波控制器

用法:
  capture-controller [--config config.yaml] [--api host:port] [--mock] [--no-spawn]
      打开图形界面。若常驻服务未运行，会自动拉起同目录下的 capture-controller serve。
  capture-controller serve [--config config.yaml] [--api host:port] [--mock]
      仅运行常驻服务（无窗口），供 GUI 与 CLI 共用。
  capture-controller start   [--config config.yaml] [--api host:port] [--mock] [--no-spawn] [--json]
      开始采集；服务未运行时会自动拉起。
  capture-controller stop    [--save 输出.sal] [--api host:port] [--json]
      停止并保存采集。
  capture-controller status  [--api host:port] [--json]
      查看采集状态。
  capture-controller devices [--api host:port] [--json]
      列出设备。
  capture-controller calibration [--dir 目录]... [--deploy-from 源目录 --deploy-to 目标目录]
      检查或部署 Logic 2 校准缓存文件（复制成功不代表设备已校准）。
  capture-controller version
`)
}

type configOptions struct {
	ConfigPath string
	API        string
	Mock       bool
	NoSpawn    bool
}

func loadConfig(path string, required bool) (config.Config, string, error) {
	cfgPath := path
	if cfgPath == "" {
		cfgPath = "config.yaml"
	}
	abs, err := filepath.Abs(cfgPath)
	if err != nil {
		return config.Config{}, cfgPath, fmt.Errorf("解析配置路径失败: %w", err)
	}
	cfg := config.Default()
	if _, statErr := os.Stat(abs); statErr == nil {
		cfg, err = config.Load(abs)
		if err != nil {
			return config.Config{}, abs, err
		}
	} else if required {
		return config.Config{}, abs, fmt.Errorf("配置文件 %q 不存在", abs)
	}
	return cfg.ResolvePaths(filepath.Dir(abs)), abs, nil
}

func runServe(args []string) error {
	var opts configOptions
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.StringVar(&opts.ConfigPath, "config", "", "YAML 配置文件（默认 config.yaml）")
	fs.StringVar(&opts.API, "api", "", "覆盖配置中的 API 监听地址")
	fs.BoolVar(&opts.Mock, "mock", false, "使用 Mock 后端（无硬件）")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, cfgPath, err := loadConfig(opts.ConfigPath, opts.ConfigPath != "")
	if err != nil {
		return err
	}
	if opts.API != "" {
		cfg.API.Address = opts.API
	}
	log := logging.New(cfg.Logging.Directory, cfg.Logging.Level)
	defer log.Close()
	log.Infof("capture-controller %s 启动，配置=%s", version, cfgPath)

	var backend saleae.Backend
	if opts.Mock {
		backend = mock.New()
		log.Infof("后端: MOCK 模拟模式（不会生成真实 .sal 文件）")
	} else {
		backend = saleae.NewGRPCBackend()
		log.Infof("后端: 真实 gRPC（Logic 2 Automation Server）")
	}
	ctrl := core.New(backend, cfg, log)
	srv := api.NewServer(ctrl, log, version)

	ln, err := api.Listen(cfg.API.Address)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serveErr := make(chan error, 1)
	go func() { serveErr <- api.Serve(ctx, ln, srv.Handler(), log) }()

	connectCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	if err := ctrl.Connect(connectCtx, cfg.Logic2.Address); err != nil {
		log.Warnf("启动时连接 Logic 2 失败（服务继续运行，可在 GUI 中重试）: %v", err)
	}
	cancel()

	select {
	case <-ctx.Done():
		log.Infof("收到退出信号，正在关闭服务")
	case err := <-serveErr:
		if err != nil {
			log.Errorf("HTTP 服务异常退出: %v", err)
			ctrl.Shutdown(context.Background())
			return err
		}
	}
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancelShutdown()
	ctrl.Shutdown(shutdownCtx)
	return nil
}

func runGUI(args []string) error {
	var opts configOptions
	fs := flag.NewFlagSet("capture-controller", flag.ContinueOnError)
	fs.StringVar(&opts.ConfigPath, "config", "", "YAML 配置文件（默认 config.yaml）")
	fs.StringVar(&opts.API, "api", "", "覆盖配置中的 API 监听地址")
	fs.BoolVar(&opts.Mock, "mock", false, "服务未运行时以 Mock 模式拉起")
	fs.BoolVar(&opts.NoSpawn, "no-spawn", false, "不自动拉起服务")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, cfgPath, err := loadConfig(opts.ConfigPath, opts.ConfigPath != "")
	if err != nil {
		return err
	}
	apiAddr := cfg.API.Address
	if opts.API != "" {
		apiAddr = opts.API
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	err = cli.EnsureService(ctx, apiAddr, cfgPath, &cfg, opts.Mock, opts.NoSpawn)
	cancel()
	if err != nil {
		return fmt.Errorf("服务不可用: %w", err)
	}
	client := api.NewClient(apiAddr)
	gui.Run(gui.Options{
		Client:     client,
		ConfigPath: cfgPath,
		Config:     cfg,
		Version:    version,
	})
	return nil
}

type dirList []string

func (d *dirList) String() string { return strings.Join(*d, ",") }
func (d *dirList) Set(v string) error {
	*d = append(*d, v)
	return nil
}

func runCalibration(args []string) error {
	var dirs dirList
	var deployFrom, deployTo string
	var overwrite bool
	fs := flag.NewFlagSet("calibration", flag.ContinueOnError)
	fs.Var(&dirs, "dir", "要扫描的校准目录（可重复）")
	fs.StringVar(&deployFrom, "deploy-from", "", "从该目录复制 .cal 文件")
	fs.StringVar(&deployTo, "deploy-to", "", "复制到该目录")
	fs.BoolVar(&overwrite, "overwrite", false, "覆盖目标目录中的同名文件（会先备份为 .bak）")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if deployFrom != "" {
		if deployTo == "" {
			return fmt.Errorf("--deploy-from 需要同时指定 --deploy-to")
		}
		copied, err := calibration.Deploy(deployFrom, deployTo, overwrite)
		if err != nil {
			return err
		}
		fmt.Printf("已复制 %d 个校准文件:\n", len(copied))
		for _, p := range copied {
			fmt.Printf("  %s\n", p)
		}
		fmt.Println("注意: 复制成功不代表设备已完成校准，必须用真实设备采集验证。")
		return nil
	}
	scanDirs := []string(dirs)
	if len(scanDirs) == 0 {
		scanDirs = calibration.DefaultRoots()
	}
	report := calibration.Scan(scanDirs...)
	fmt.Println("扫描目录:")
	for _, r := range report.Roots {
		fmt.Printf("  %s\n", r)
	}
	fmt.Printf("找到 %d 个 .cal 文件:\n", len(report.Files))
	for _, f := range report.Files {
		fmt.Printf("  %s  (%d 字节, %s)\n", f.Path, f.Size, f.Modified)
	}
	for _, w := range report.Warnings {
		fmt.Printf("警告: %s\n", w)
	}
	fmt.Println("说明: 以上为候选默认目录，不同 Logic 2 版本可能不同；可用 --dir 指定实际目录。")
	return nil
}
