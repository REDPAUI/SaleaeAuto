//go:build darwin

package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

func pickExecutable() (string, error) {
	script := `POSIX path of (choose file with prompt "选择 Headless server 可执行文件")`
	out, err := exec.Command("osascript", "-e", script).Output()
	if err != nil {
		// User cancellation is reported as a non-zero exit; fall back to the
		// text field instead of surfacing an error.
		return "", nil
	}
	return strings.TrimSpace(string(out)), nil
}

func pickYAMLPath(initial string) (string, error) {
	name := "config.yaml"
	if strings.TrimSpace(initial) != "" {
		name = filepath.Base(initial)
	}
	name = strings.ReplaceAll(name, `\`, `\`)
	name = strings.ReplaceAll(name, `"`, `\"`)
	script := fmt.Sprintf(`POSIX path of (choose file name with prompt "选择 YAML 配置保存位置" default name "%s")`, name)
	out, err := exec.Command("osascript", "-e", script).Output()
	if err != nil {
		return "", nil
	}
	return strings.TrimSpace(string(out)), nil
}
