package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigFileName(t *testing.T) {
	cases := map[string]string{
		"logic2_server":   "logic2_server.yaml",
		"Headless_server": "Headless_server.sessions.yaml",
		"other":           "config.yaml",
	}
	for mode, want := range cases {
		if got := configFileName(mode); got != want {
			t.Fatalf("configFileName(%q) = %q, want %q", mode, got, want)
		}
	}
}

func TestResolveConfigPath(t *testing.T) {
	dir := t.TempDir()
	if got, want := resolveConfigPath(dir+string(os.PathSeparator), "logic2_server"), filepath.Join(dir, "logic2_server.yaml"); got != want {
		t.Fatalf("目录路径解析 = %q, want %q", got, want)
	}
	if got, want := resolveConfigPath(dir, "Headless_server"), filepath.Join(dir, "Headless_server.sessions.yaml"); got != want {
		t.Fatalf("已存在目录解析 = %q, want %q", got, want)
	}
	file := filepath.Join(dir, "custom.yaml")
	if got := resolveConfigPath(file, "logic2_server"); got != file {
		t.Fatalf("文件路径不应被改写: %q", got)
	}
}

func TestExpandUserPath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("无法获取用户目录")
	}
	if got := expandUserPath("~"); got != home {
		t.Fatalf("~ = %q, want %q", got, home)
	}
	if got, want := expandUserPath("~/captures"), filepath.Join(home, "captures"); got != want {
		t.Fatalf("~/captures = %q, want %q", got, want)
	}
}

func TestSanitizeFilePart(t *testing.T) {
	cases := map[string]string{
		"DUT-A":   "DUT-A",
		"DUT A/B": "DUT_A_B",
		"会话/一号":   "device",
		"":        "device",
	}
	for in, want := range cases {
		if got := sanitizeFilePart(in); got != want {
			t.Fatalf("sanitizeFilePart(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseAPICallRaw(t *testing.T) {
	call, err := parseAPICallRaw([]byte(`{"method":"POST","path":"/api/v1/capture/start","body":{},"timeout_ms":1200}`))
	if err != nil {
		t.Fatal(err)
	}
	if call.Method != "POST" || call.Path != "/api/v1/capture/start" || call.TimeoutMS != 1200 {
		t.Fatalf("解析结果异常: %+v", call)
	}
	call, err = parseAPICallRaw([]byte(`[{"path":"/api/v1/health"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if call.Path != "/api/v1/health" {
		t.Fatalf("数组参数解析失败: %+v", call)
	}
	if _, err := parseAPICallRaw([]byte(`{"method":"GET"}`)); err == nil || !strings.Contains(err.Error(), "path") {
		t.Fatalf("缺少 path 时应报错，实际: %v", err)
	}
}

func TestServiceBaseURL(t *testing.T) {
	t.Setenv("SALEAE_API_URL", "http://127.0.0.1:9999/")
	if got, want := serviceBaseURL(), "http://127.0.0.1:9999"; got != want {
		t.Fatalf("serviceBaseURL = %q, want %q", got, want)
	}
}
