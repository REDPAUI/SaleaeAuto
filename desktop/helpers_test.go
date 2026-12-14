package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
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

func TestReadMultiConfigMissingConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sessions.yaml")
	if err := os.WriteFile(path, []byte("sessions:\n  - name: DUT-A\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := readMultiConfigReply(path)
	if ok, _ := res["ok"].(bool); ok {
		t.Fatalf("缺少 config 时应失败: %v", res)
	}
	message, _ := res["error"].(string)
	if !strings.Contains(message, "缺少 config 路径") {
		t.Fatalf("错误信息应指出缺少 config，实际: %q", message)
	}
}

func TestReadMultiConfigAutoNamesSession(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "dut-a.yaml"), []byte("version: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "sessions.yaml")
	if err := os.WriteFile(path, []byte("sessions:\n  - config: ./dut-a.yaml\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := readMultiConfigReply(path)
	if ok, _ := res["ok"].(bool); !ok {
		t.Fatalf("读取 sessions 失败: %v", res)
	}
	devices, _ := res["devices"].([]map[string]any)
	if len(devices) != 1 {
		t.Fatalf("devices = %d, want 1", len(devices))
	}
	if name, _ := devices[0]["name"].(string); name != "session-1" {
		t.Fatalf("缺少名称时应自动命名，实际: %q", name)
	}
}

func TestHeadlessEnsureFromDataRejectsMissingPath(t *testing.T) {
	cases := []any{
		map[string]any{},
		[]any{map[string]any{}},
		[]any{},
	}
	for i, data := range cases {
		res := headlessEnsureFromData(data)
		if ok, _ := res["ok"].(bool); ok {
			t.Fatalf("case %d: 缺少 path 时应失败: %v", i, res)
		}
	}
}

func TestProbeCaptureState(t *testing.T) {
	cases := []struct {
		name         string
		sessionsCode int
		sessionsBody string
		statusCode   int
		statusBody   string
		want         captureState
	}{
		{"multi-capturing", http.StatusOK, `{"sessions":[{"status":{"state":"CAPTURING"}}]}`, http.StatusNotFound, "", captureActive},
		{"multi-stopping", http.StatusOK, `{"sessions":[{"status":{"state":"STOPPING"}},{"status":{"state":"READY"}}]}`, http.StatusNotFound, "", captureActive},
		{"multi-idle", http.StatusOK, `{"sessions":[{"status":{"state":"READY"}}]}`, http.StatusNotFound, "", captureIdle},
		{"multi-empty", http.StatusOK, `{"sessions":[]}`, http.StatusNotFound, "", captureIdle},
		{"multi-malformed", http.StatusOK, `{}`, http.StatusNotFound, "", captureUnknown},
		{"single-capturing", http.StatusNotFound, "", http.StatusOK, `{"state":"SAVING"}`, captureActive},
		{"single-idle", http.StatusNotFound, "", http.StatusOK, `{"state":"READY"}`, captureIdle},
		{"single-malformed", http.StatusNotFound, "", http.StatusOK, `{`, captureUnknown},
		{"single-missing-state", http.StatusNotFound, "", http.StatusOK, `{}`, captureUnknown},
		{"both-unavailable", http.StatusInternalServerError, "", http.StatusInternalServerError, "", captureUnknown},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v1/sessions":
					w.WriteHeader(tc.sessionsCode)
					_, _ = w.Write([]byte(tc.sessionsBody))
				case "/api/v1/capture/status":
					w.WriteHeader(tc.statusCode)
					_, _ = w.Write([]byte(tc.statusBody))
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			t.Setenv("SALEAE_API_URL", srv.URL)
			if got := probeCaptureState(); got != tc.want {
				t.Fatalf("probeCaptureState = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestGracefulStopCapture(t *testing.T) {
	cases := []struct {
		name         string
		multi        bool
		initialState string
		stopCode     int
		wantStopPath string
	}{
		{"single", false, "CAPTURING", http.StatusOK, "/api/v1/capture/stop"},
		{"multi", true, "CAPTURING", http.StatusOK, "/api/v1/sessions/stop-all"},
		{"saving", false, "SAVING", http.StatusConflict, "/api/v1/capture/stop"},
		{"idle", false, "READY", http.StatusOK, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			state := tc.initialState
			stopPath := ""
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				current := state
				mu.Unlock()
				switch r.URL.Path {
				case "/api/v1/health":
					w.WriteHeader(http.StatusOK)
				case "/api/v1/sessions":
					if !tc.multi {
						http.NotFound(w, r)
						return
					}
					w.WriteHeader(http.StatusOK)
					fmt.Fprintf(w, `{"sessions":[{"status":{"state":%q}}]}`, current)
				case "/api/v1/capture/status":
					w.WriteHeader(http.StatusOK)
					fmt.Fprintf(w, `{"state":%q}`, current)
				case "/api/v1/capture/stop", "/api/v1/sessions/stop-all":
					stopPath = r.URL.Path
					w.WriteHeader(tc.stopCode)
					if tc.stopCode == http.StatusOK {
						mu.Lock()
						state = "COMPLETED"
						mu.Unlock()
					} else {
						// 模拟正在保存：稍后完成，验证关闭前会等待。
						go func() {
							time.Sleep(50 * time.Millisecond)
							mu.Lock()
							state = "COMPLETED"
							mu.Unlock()
						}()
					}
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			t.Setenv("SALEAE_API_URL", srv.URL)
			gracefulStopCapture()
			if stopPath != tc.wantStopPath {
				t.Fatalf("stop path = %q, want %q", stopPath, tc.wantStopPath)
			}
		})
	}
}

func TestResolveServiceDataDirPrefersAppDir(t *testing.T) {
	base := t.TempDir()
	t.Setenv("SALAE_DATA_DIR", "")
	t.Setenv("SALAE_APP_DIR", base)
	want := filepath.Join(base, "SaleaeCaptureController", "service")
	if got := resolveServiceDataDir(); got != want {
		t.Fatalf("resolveServiceDataDir = %q, want %q", got, want)
	}
}

func TestResolveServiceDataDirFallsBackWhenAppDirUnwritable(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	fallback := t.TempDir()
	t.Setenv("SALAE_DATA_DIR", "")
	t.Setenv("SALAE_APP_DIR", blocker)
	t.Setenv("LOCALAPPDATA", fallback)
	want := filepath.Join(fallback, "SaleaeCaptureController", "service")
	if got := resolveServiceDataDir(); got != want {
		t.Fatalf("resolveServiceDataDir fallback = %q, want %q", got, want)
	}
}

func TestResolveServiceDataDirOverride(t *testing.T) {
	override := filepath.Join(t.TempDir(), "custom-service")
	t.Setenv("SALAE_DATA_DIR", override)
	if got := resolveServiceDataDir(); got != override {
		t.Fatalf("resolveServiceDataDir override = %q, want %q", got, override)
	}
}

func TestServiceHostPort(t *testing.T) {
	t.Setenv("SALEAE_API_URL", "http://127.0.0.1:9999/base/")
	if got, want := serviceHostPort(), "127.0.0.1:9999"; got != want {
		t.Fatalf("serviceHostPort = %q, want %q", got, want)
	}
	t.Setenv("SALEAE_API_URL", "")
	if got, want := serviceHostPort(), "127.0.0.1:8765"; got != want {
		t.Fatalf("默认 serviceHostPort = %q, want %q", got, want)
	}
}
