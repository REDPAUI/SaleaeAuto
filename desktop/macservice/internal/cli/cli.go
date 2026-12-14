// Package cli implements the built-in start/stop/status/devices subcommands
// and the service auto-start used by both the CLI and the GUI. The CLI never
// keeps capture state in its own process: every command talks to the resident
// service over HTTP.
package cli

import (
	"fmt"
	"io"
)

// DefaultAPIAddress is used when neither flags nor configuration provide one.
const DefaultAPIAddress = "127.0.0.1:8765"

// Options are shared by the subcommands.
type Options struct {
	API       string
	Config    string
	Save      string
	Discard   bool
	ForceSave bool
	Mock      bool
	NoSpawn   bool
	JSON      bool
	Session   string
	All       bool
	Stdout    io.Writer
	Stderr    io.Writer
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
	case "sessions":
		return runSessions(args[1:], opts)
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
  capture-controller start   --session 名称 [--api host:port] [--json]
  capture-controller start   --all [--api host:port] [--json]
  capture-controller stop    [--save 输出.sal | --force-save | --discard] [--api host:port] [--json]
  capture-controller stop    --session 名称 [--save 输出.sal | --force-save | --discard] [--api host:port] [--json]
  capture-controller stop    --all [--force-save | --discard] [--api host:port] [--json]
  capture-controller status  [--api host:port] [--json]
  capture-controller status  --session 名称 [--api host:port] [--json]
  capture-controller sessions [--api host:port] [--json]
  capture-controller devices [--api host:port] [--json]

说明:
  start 和 stop 是两个独立进程，真正的采集会话由常驻服务管理。
  服务地址优先级: --api > 环境变量 CAPTURE_CONTROLLER_API > 配置文件 api.address > `+DefaultAPIAddress+`
  start 在服务未运行时会尝试拉起同目录下的 capture-controller 服务（--no-spawn 可禁用）。
  --session/--all 用于 serve --multi sessions.yaml 启动的多会话服务，不会自动拉起服务。
  stop 默认按 output.auto_save；--discard 停止但不保存；--force-save 强制保存；
  --save 指定保存路径。命令行不会弹出确认，执行即生效。
`)
}
