package main

import (
	"flag"
	"fmt"
	"strings"

	"github.com/w52bai/saleae-auto/capture-controller/internal/calibration"
)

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
		fmt.Println("注意: 目标文件名已按内容改为 <十进制设备ID>-1.cal；复制成功不代表设备已完成校准，必须用真实设备采集验证。")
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
	fmt.Println("官方离线校准要求：")
	fmt.Println("  1. 只能使用 https://downloads.saleae.com/calibration/ 手动下载的原始 .cal，不能使用 Logic 2 GUI 缓存文件。")
	fmt.Println("  2. 文件名必须是 <十进制设备ID>-1.cal；十六进制 ID 需先转十进制。")
	fmt.Println("  3. macOS 目录：~/Library/Application Support/LogicAutomation/calibration/")
	fmt.Println("  4. Headless 正确识别本地文件后不会再尝试联网下载。")
	fmt.Println("  5. Windows/Linux 默认目录尚未确认，请用 --dir 指定已确认的实际目录，不要猜测。")
	return nil
}
