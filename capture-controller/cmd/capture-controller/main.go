// Command capture-controller is the Saleae capture controller. "serve" runs
// the resident service, and start/stop/status/devices are the built-in CLI.
package main

import (
	"fmt"
	"os"

	"github.com/w52bai/saleae-auto/capture-controller/internal/cli"
)

const version = "0.1.0"

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		printUsage()
		return
	}
	if isCLICommand(args[0]) {
		os.Exit(cli.Run(args, os.Stdout, os.Stderr))
	}
	if err := run(args); err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}

func isCLICommand(cmd string) bool {
	switch cmd {
	case "start", "stop", "status", "devices", "sessions":
		return true
	default:
		return false
	}
}

func run(args []string) error {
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
	default:
		printUsage()
		return fmt.Errorf("未知子命令 %q", args[0])
	}
}

func printUsage() {
	fmt.Print(`capture-controller - Saleae 自动抓波控制器

用法:
  capture-controller serve [--config config.yaml] [--api host:port] [--mock]
      仅运行常驻服务（无窗口），供桌面应用与 CLI 共用。
  capture-controller serve --multi sessions.yaml [--api host:port] [--mock]
      运行多设备会话服务（面向 headless Automation Server）。
  capture-controller start   [--config config.yaml] [--api host:port] [--mock] [--no-spawn] [--json]
      开始采集；服务未运行时会自动拉起。
  capture-controller stop    [--save 输出.sal | --force-save | --discard] [--api host:port] [--json]
      停止采集；默认按 output.auto_save，--discard 不保存，--force-save 强制保存，--save 指定路径。
  capture-controller status  [--api host:port] [--json]
      查看采集状态。
  capture-controller devices [--api host:port] [--json]
      列出设备。
  capture-controller sessions [--api host:port] [--json]
      列出多会话服务中的会话。
  capture-controller calibration [--dir 目录]... [--deploy-from 源目录 --deploy-to 目标目录]
      检查或部署 Logic 2 校准缓存文件（复制成功不代表设备已校准）。
  capture-controller version
`)
}
