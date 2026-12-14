package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/w52bai/saleae-auto/capture-controller/internal/config"
	"github.com/w52bai/saleae-auto/capture-controller/internal/core"
	"github.com/w52bai/saleae-auto/capture-controller/internal/httpx"
	"github.com/w52bai/saleae-auto/capture-controller/internal/logging"
	"github.com/w52bai/saleae-auto/capture-controller/internal/mock"
)

func newTestServer(t *testing.T) (*httptest.Server, *core.Controller, string) {
	t.Helper()
	outDir := t.TempDir()
	cfg := config.Default()
	cfg.Output.Directory = outDir
	cfg.Output.Filename = "cap_{timestamp}.sal"
	cfg.Capture.Digital.SampleRate = 1_000_000
	log := logging.New("", "debug")
	ctrl := core.New(mock.New(), cfg, log)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := ctrl.Connect(ctx, "127.0.0.1:10430"); err != nil {
		t.Fatalf("mock Connect: %v", err)
	}
	srv := httptest.NewServer(NewServer(ctrl, log, "test").Handler())
	t.Cleanup(srv.Close)
	return srv, ctrl, outDir
}

func TestHealthAndStatus(t *testing.T) {
	srv, _, _ := newTestServer(t)
	resp, err := http.Get(srv.URL + "/api/v1/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var health map[string]any
	if err = json.NewDecoder(resp.Body).Decode(&health); err != nil {
		t.Fatal(err)
	}
	if health["status"] != "ok" || health["mock"] != true {
		t.Fatalf("health 响应异常: %+v", health)
	}
	if health["state"] != string(core.StateReady) {
		t.Fatalf("state = %v", health["state"])
	}
}

func TestClientStartStopAndMockFile(t *testing.T) {
	srv, _, outDir := newTestServer(t)
	client := NewClient(srv.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	st, err := client.Start(ctx)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if st.State != core.StateCapturing || st.CaptureID == 0 {
		t.Fatalf("开始状态异常: %+v", st)
	}
	if st.Mock != true {
		t.Fatalf("status 未标记 Mock")
	}

	if _, err = client.Start(ctx); err == nil {
		t.Fatalf("重复 Start 应失败")
	} else if httpErr, ok := err.(*HTTPError); !ok || httpErr.Status != http.StatusConflict {
		t.Fatalf("重复 Start 错误类型异常: %v", err)
	}

	entries, lastSeq, err := client.Logs(ctx, 0)
	if err != nil {
		t.Fatalf("Logs: %v", err)
	}
	if len(entries) == 0 || lastSeq == 0 {
		t.Fatalf("日志为空")
	}
	found := false
	for _, e := range entries {
		if strings.Contains(e.Message, "开始采集") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("日志中没有开始采集记录")
	}

	savePath := filepath.Join(outDir, "手动停止.sal")
	st, err = client.Stop(ctx, savePath)
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if st.State != core.StateCompleted {
		t.Fatalf("停止后状态 = %s（%s）", st.State, st.LastError)
	}
	if !strings.HasSuffix(st.SavePath, ".mock.json") {
		t.Fatalf("Mock 保存路径应带 .mock.json: %q", st.SavePath)
	}
	if _, statErr := os.Stat(st.SavePath); statErr != nil {
		t.Fatalf("模拟文件未生成: %v", statErr)
	}
	if _, statErr := os.Stat(savePath); statErr == nil {
		t.Fatalf("Mock 模式不应生成真实 .sal 文件")
	}
}

func TestTimedAutoSaveViaAPI(t *testing.T) {
	srv, ctrl, _ := newTestServer(t)
	client := NewClient(srv.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	cfg := ctrl.Config()
	cfg.Capture.Mode = config.ModeTimed
	cfg.Capture.DurationSeconds = 0.05
	if _, err := client.PutConfig(ctx, cfg); err != nil {
		t.Fatalf("PutConfig: %v", err)
	}
	if _, err := client.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		st, err := client.Status(ctx)
		if err != nil {
			t.Fatalf("Status: %v", err)
		}
		if st.State == core.StateCompleted {
			if st.SavePath == "" {
				t.Fatalf("自动保存路径为空")
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("定时采集未在 5 秒内完成: %+v", ctrl.Status())
}

func TestInvalidConfigReturns400(t *testing.T) {
	srv, _, _ := newTestServer(t)
	bad := config.Default()
	bad.Capture.Mode = "nonsense"
	body, _ := json.Marshal(bad)
	req, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/v1/config", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("状态码 = %d，期望 400", resp.StatusCode)
	}
	var eb httpx.ErrorBody
	if err = json.NewDecoder(resp.Body).Decode(&eb); err != nil {
		t.Fatal(err)
	}
	if eb.Error.Code != "invalid_config" || !strings.Contains(eb.Error.Message, "未知模式") {
		t.Fatalf("错误响应异常: %+v", eb)
	}
}

func TestLoopbackOnly(t *testing.T) {
	ctrl := core.New(mock.New(), config.Default(), logging.New("", "error"))
	handler := NewServer(ctrl, logging.New("", "error"), "test").Handler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	req.RemoteAddr = "192.168.1.10:5555"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("非回环访问状态码 = %d，期望 403", rec.Code)
	}
}

func TestClientLogEndpoint(t *testing.T) {
	srv, ctrl, _ := newTestServer(t)
	before := ctrl.LastLogSeq()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/logs", strings.NewReader(`{"level":"error","message":"界面测试错误"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("状态码 = %d，期望 200", resp.StatusCode)
	}
	found := false
	for _, e := range ctrl.Logs(before) {
		if strings.Contains(e.Message, "界面测试错误") && e.Level == "ERROR" {
			found = true
		}
	}
	if !found {
		t.Fatal("界面错误未进入控制器日志")
	}
}

func TestStopDiscardDoesNotCreateFile(t *testing.T) {
	srv, ctrl, outDir := newTestServer(t)
	ctx := context.Background()
	if err := ctrl.Start(ctx); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/capture/stop", strings.NewReader(`{"discard":true}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("停止失败: HTTP %d", resp.StatusCode)
	}
	var st core.Status
	if err = json.NewDecoder(resp.Body).Decode(&st); err != nil {
		t.Fatal(err)
	}
	if st.State != core.StateCompleted || st.SavePath != "" || st.SaveStage != "skipped" {
		t.Fatalf("丢弃后状态异常: %+v", st)
	}
	if entries, _ := os.ReadDir(outDir); len(entries) != 0 {
		t.Fatalf("discard 不应生成文件，实际 %d 个", len(entries))
	}
}

func TestStopForceSaveWhenAutoSaveDisabled(t *testing.T) {
	srv, ctrl, outDir := newTestServer(t)
	ctx := context.Background()
	cfg := ctrl.Config()
	cfg.Output.AutoSave = false
	if err := ctrl.ApplyConfig(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if err := ctrl.Start(ctx); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/capture/stop", strings.NewReader(`{"force_save":true}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("停止失败: HTTP %d", resp.StatusCode)
	}
	var st core.Status
	if err = json.NewDecoder(resp.Body).Decode(&st); err != nil {
		t.Fatal(err)
	}
	if st.SavePath == "" || st.SaveStage != "saved" {
		t.Fatalf("强制保存后状态异常: %+v", st)
	}
	if entries, _ := os.ReadDir(outDir); len(entries) == 0 {
		t.Fatal("force_save 应生成输出文件")
	}
}

func TestStopWithoutRunningCapture(t *testing.T) {
	srv, _, _ := newTestServer(t)
	client := NewClient(srv.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := client.Stop(ctx, "")
	if err == nil {
		t.Fatalf("未采集时 Stop 应失败")
	}
	if httpErr, ok := err.(*HTTPError); !ok || httpErr.Status != http.StatusConflict {
		t.Fatalf("错误类型异常: %v", err)
	}
}
