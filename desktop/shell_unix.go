//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strings"
)

const zshShellBlock = `
# >>> SaleaeCaptureController >>>
saleae() {
  local _saleae_cli
  if [ -r "$HOME/.saleae/cli-path" ]; then
    _saleae_cli="$(cat "$HOME/.saleae/cli-path")"
  fi
  if [ -z "$_saleae_cli" ] || [ ! -x "$_saleae_cli" ]; then
    echo "SaleaeCaptureController 未运行，请先打开应用" >&2
    return 1
  fi
  "$_saleae_cli" "$@"
}
alias capture-controller='saleae'
# <<< SaleaeCaptureController <<<
`

// ensureShellIntegration 在 ~/.zshrc 和 ~/.bashrc 安装一次 saleae 命令，
// 让终端无需手工设置 CLI 路径。
func ensureShellIntegration() {
	home, err := os.UserHomeDir()
	if err != nil {
		desktopLogf("安装 saleae 命令失败（无法定位用户目录）: %v", err)
		return
	}
	for _, name := range []string{".zshrc", ".bashrc"} {
		installShellBlock(filepath.Join(home, name))
	}
}

func installShellBlock(rc string) {
	data, err := os.ReadFile(rc)
	if err == nil && strings.Contains(string(data), "# >>> SaleaeCaptureController >>>") {
		return
	}
	if err != nil && !os.IsNotExist(err) {
		desktopLogf("安装 saleae 命令失败（读取 %s）: %v", rc, err)
		return
	}
	prefix := ""
	if len(data) > 0 && !strings.HasSuffix(string(data), "\n") {
		prefix = "\n"
	}
	f, err := os.OpenFile(rc, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		desktopLogf("安装 saleae 命令失败（写入 %s）: %v", rc, err)
		return
	}
	_, writeErr := f.WriteString(prefix + zshShellBlock)
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		desktopLogf("写入 %s 失败: %v %v", rc, writeErr, closeErr)
		return
	}
	desktopLogf("已安装 saleae 命令到 %s", rc)
}
