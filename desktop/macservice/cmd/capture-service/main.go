// Command capture-service is the headless-only build of capture-controller.
// It is used for the macOS arm64 slice so the bundle can support macOS 11.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/w52bai/saleae-auto/capture-controller/internal/api"
	"github.com/w52bai/saleae-auto/capture-controller/internal/cli"
	"github.com/w52bai/saleae-auto/capture-controller/internal/config"
	"github.com/w52bai/saleae-auto/capture-controller/internal/core"
	"github.com/w52bai/saleae-auto/capture-controller/internal/logging"
	"github.com/w52bai/saleae-auto/capture-controller/internal/mock"
	"github.com/w52bai/saleae-auto/capture-controller/internal/multiserver"
	"github.com/w52bai/saleae-auto/capture-controller/internal/saleae"
	"github.com/w52bai/saleae-auto/capture-controller/internal/session"
)

const version = "0.1.0"

func main() {
	if len(os.Args) < 2 {
		os.Exit(cli.Run(nil, os.Stdout, os.Stderr))
	}
	if os.Args[1] != "serve" {
		os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
	}
	var configPath, apiAddr, multiPath string
	var useMock bool
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.StringVar(&configPath, "config", "", "YAML 配置文件（默认 config.yaml）")
	fs.StringVar(&apiAddr, "api", "", "覆盖 API 监听地址")
	fs.StringVar(&multiPath, "multi", "", "多会话配置文件")
	fs.BoolVar(&useMock, "mock", false, "使用 Mock 后端")
	if err := fs.Parse(os.Args[2:]); err != nil {
		os.Exit(2)
	}
	var err error
	if multiPath != "" {
		if configPath != "" {
			err = fmt.Errorf("--multi 不能与 --config 同时使用")
		} else {
			err = runMultiServe(multiPath, apiAddr, useMock)
		}
	} else {
		err = runServe(configPath, apiAddr, useMock)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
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

func runServe(configPath, apiAddr string, useMock bool) error {
	cfg, cfgPath, err := loadConfig(configPath, configPath != "")
	if err != nil {
		return err
	}
	if apiAddr != "" {
		cfg.API.Address = apiAddr
	}
	log := logging.New(cfg.Logging.Directory, cfg.Logging.Level)
	defer log.Close()
	log.Infof("capture-controller %s 启动，配置=%s", version, cfgPath)

	var backend saleae.Backend
	if useMock {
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
		log.Warnf("启动时连接 Logic 2 失败（服务继续运行，可重试）: %v", err)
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

func runMultiServe(multiPath, apiAddr string, useMock bool) error {
	multi, err := session.LoadMulti(multiPath)
	if err != nil {
		return err
	}
	if apiAddr != "" {
		multi.API.Address = apiAddr
	}
	log := logging.New(multi.Logging.Directory, multi.Logging.Level)
	defer log.Close()
	log.Infof("capture-controller %s 多会话启动，配置=%s，会话数=%d", version, multiPath, len(multi.Sessions))
	if useMock {
		log.Infof("后端: MOCK 模拟模式（每个会话独立 Mock）")
	} else {
		log.Infof("后端: 真实 gRPC（每个会话独立连接 Automation Server）")
	}
	manager, err := session.NewManager(multi, useMock, log)
	if err != nil {
		return err
	}
	srv := multiserver.NewServer(manager, log, version)
	ln, err := api.Listen(multi.API.Address)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	serveErr := make(chan error, 1)
	go func() { serveErr <- api.Serve(ctx, ln, srv.Handler(), log) }()
	connectCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	for name, connectErr := range manager.ConnectAll(connectCtx) {
		if connectErr != nil {
			log.Warnf("会话 %s 启动时连接失败（服务继续运行）: %v", name, connectErr)
		}
	}
	cancel()
	select {
	case <-ctx.Done():
		log.Infof("收到退出信号，正在关闭多会话服务")
	case err := <-serveErr:
		if err != nil {
			log.Errorf("HTTP 服务异常退出: %v", err)
			manager.Shutdown(context.Background())
			return err
		}
	}
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancelShutdown()
	manager.Shutdown(shutdownCtx)
	return nil
}
