package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/w52bai/saleae-auto/capture-controller/internal/api"
	"github.com/w52bai/saleae-auto/capture-controller/internal/config"
	"github.com/w52bai/saleae-auto/capture-controller/internal/core"
	"github.com/w52bai/saleae-auto/capture-controller/internal/session"
)

// CLI 子命令实现；每个命令独立进程启动，采集状态只保存在常驻服务内。

func runStart(args []string, opts Options) int {
	fs := flag.NewFlagSet("start", flag.ContinueOnError)
	fs.SetOutput(opts.Stderr)
	fs.StringVar(&opts.API, "api", "", "服务地址")
	fs.StringVar(&opts.Config, "config", "", "YAML 配置文件")
	fs.BoolVar(&opts.Mock, "mock", false, "以 Mock 模式启动服务")
	fs.BoolVar(&opts.NoSpawn, "no-spawn", false, "禁止自动启动服务")
	fs.BoolVar(&opts.JSON, "json", false, "JSON 输出")
	fs.StringVar(&opts.Session, "session", "", "多会话服务中的会话名称")
	fs.BoolVar(&opts.All, "all", false, "启动多会话服务中的全部会话")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if opts.Session != "" && opts.All {
		fmt.Fprintln(opts.Stderr, "--session 与 --all 不能同时使用")
		return 2
	}
	if opts.Session != "" || opts.All {
		if opts.Config != "" || opts.Mock || opts.NoSpawn {
			fmt.Fprintln(opts.Stderr, "会话模式由已运行的 serve --multi 服务决定，不能同时使用 --config/--mock/--no-spawn")
			return 2
		}
		apiAddr := resolveAPIAddress(opts.API, nil)
		client := api.NewClient(apiAddr)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if opts.All {
			results, err := client.StartAllSessions(ctx)
			if err != nil {
				fmt.Fprintln(opts.Stderr, "启动全部会话失败（服务需以 serve --multi 运行）:", err)
				return 2
			}
			return printResults(opts, results, "全部会话启动结果")
		}
		st, err := client.StartSession(ctx, opts.Session)
		if err != nil {
			fmt.Fprintln(opts.Stderr, "启动会话失败（服务需以 serve --multi 运行）:", err)
			return 1
		}
		return printStatus(opts, st, "会话 "+opts.Session+" 已开始")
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
	fs.BoolVar(&opts.Discard, "discard", false, "停止但不保存本次采集")
	fs.BoolVar(&opts.ForceSave, "force-save", false, "停止并按当前输出配置保存")
	fs.BoolVar(&opts.JSON, "json", false, "JSON 输出")
	fs.StringVar(&opts.Session, "session", "", "多会话服务中的会话名称")
	fs.BoolVar(&opts.All, "all", false, "停止并保存多会话服务中的全部会话")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if opts.Session != "" && opts.All {
		fmt.Fprintln(opts.Stderr, "--session 与 --all 不能同时使用")
		return 2
	}
	if opts.Discard && (opts.Save != "" || opts.ForceSave) {
		fmt.Fprintln(opts.Stderr, "--discard 不能与 --save/--force-save 同时使用")
		return 2
	}
	if opts.Save != "" && opts.ForceSave {
		fmt.Fprintln(opts.Stderr, "--save 与 --force-save 不能同时使用")
		return 2
	}
	if opts.All && opts.Save != "" {
		fmt.Fprintln(opts.Stderr, "--all 不支持 --save；请用 --force-save 或逐会话保存")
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
	stopOpts := core.StopOptions{SavePath: opts.Save, Discard: opts.Discard, ForceSave: opts.ForceSave}
	if opts.All {
		results, stopErr := client.StopAllSessionsWithOptions(ctx, stopOpts)
		if stopErr != nil {
			fmt.Fprintln(opts.Stderr, "停止全部会话失败:", stopErr)
			return 1
		}
		return printResults(opts, results, "全部会话停止结果")
	}
	if opts.Session != "" {
		st, stopErr := client.StopSessionWithOptions(ctx, opts.Session, stopOpts)
		if stopErr != nil {
			fmt.Fprintln(opts.Stderr, "停止会话失败:", stopErr)
			return 1
		}
		return printStatus(opts, st, "会话 "+opts.Session+" 已停止")
	}
	st, err := client.StopWithOptions(ctx, stopOpts)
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
	fs.StringVar(&opts.Session, "session", "", "多会话服务中的会话名称")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	apiAddr := resolveAPIAddress(opts.API, nil)
	client := api.NewClient(apiAddr)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if opts.Session != "" {
		st, err := client.SessionStatus(ctx, opts.Session)
		if err != nil {
			fmt.Fprintf(opts.Stderr, "读取会话 %s 状态失败: %v\n", opts.Session, err)
			return 2
		}
		return printStatus(opts, st, "会话 "+opts.Session)
	}
	st, err := client.Status(ctx)
	if err != nil {
		fmt.Fprintf(opts.Stderr, "服务未运行（%s）: %v\n", apiAddr, err)
		return 2
	}
	return printStatus(opts, st, "")
}

func runSessions(args []string, opts Options) int {
	fs := flag.NewFlagSet("sessions", flag.ContinueOnError)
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
	sessions, err := client.Sessions(ctx)
	if err != nil {
		fmt.Fprintf(opts.Stderr, "读取会话列表失败（服务需以 serve --multi 运行）: %v\n", err)
		return 2
	}
	if opts.JSON {
		data, _ := json.MarshalIndent(sessions, "", "  ")
		fmt.Fprintln(opts.Stdout, string(data))
		return 0
	}
	if len(sessions) == 0 {
		fmt.Fprintln(opts.Stdout, "没有会话")
		return 0
	}
	for _, s := range sessions {
		fmt.Fprintf(opts.Stdout, "%s\t%s\t设备=%s\t任务=%s\n",
			s.Name, s.Status.State, dash(s.Status.DeviceID), dash(s.Status.TaskID))
	}
	return 0
}

func printResults(opts Options, results []session.ActionResult, title string) int {
	if opts.JSON {
		data, _ := json.MarshalIndent(results, "", "  ")
		fmt.Fprintln(opts.Stdout, string(data))
	} else {
		if title != "" {
			fmt.Fprintln(opts.Stdout, title)
		}
		for _, r := range results {
			line := fmt.Sprintf("%s\t%s\t设备=%s\t任务=%s",
				r.Name, r.Status.State, dash(r.Status.DeviceID), dash(r.Status.TaskID))
			if r.Status.SavePath != "" {
				line += "\t文件=" + r.Status.SavePath
			}
			if r.Error != "" {
				line += "\t错误=" + r.Error
			}
			fmt.Fprintln(opts.Stdout, line)
		}
	}
	for _, r := range results {
		if r.Error != "" {
			return 1
		}
	}
	return 0
}

func dash(value string) string {
	if value == "" {
		return "-"
	}
	return value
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
