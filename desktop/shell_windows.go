//go:build windows

package main

import (
	"os"
	"path/filepath"
)

const windowsShellShim = "@echo off\r\n" +
	"setlocal\r\n" +
	"set \"P=%USERPROFILE%\\.saleae\\cli-path\"\r\n" +
	"if not exist \"%P%\" (\r\n" +
	"  echo SaleaeCaptureController is not running. Open the app first. 1>&2\r\n" +
	"  exit /b 1\r\n" +
	")\r\n" +
	"set /p CLI=<\"%P%\"\r\n" +
	"if not defined CLI (\r\n" +
	"  echo SaleaeCaptureController is not running. Open the app first. 1>&2\r\n" +
	"  exit /b 1\r\n" +
	")\r\n" +
	"if not exist \"%CLI%\" (\r\n" +
	"  echo SaleaeCaptureController is not running. Open the app first. 1>&2\r\n" +
	"  exit /b 1\r\n" +
	")\r\n" +
	"\"%CLI%\" %*\r\n" +
	"exit /b %ERRORLEVEL%\r\n"

// ensureShellIntegration 在用户 PATH 目录安装 saleae.cmd / capture-controller.cmd。
func ensureShellIntegration() {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return
	}
	dir := filepath.Join(base, "Microsoft", "WindowsApps")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		desktopLogf("安装 saleae 命令失败（%s）: %v", dir, err)
		return
	}
	for _, name := range []string{"saleae.cmd", "capture-controller.cmd"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(windowsShellShim), 0o644); err != nil {
			desktopLogf("写入 %s 失败: %v", path, err)
		}
	}
}
