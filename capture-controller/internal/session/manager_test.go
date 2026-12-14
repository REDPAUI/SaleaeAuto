package session

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/w52bai/saleae-auto/capture-controller/internal/config"
	"github.com/w52bai/saleae-auto/capture-controller/internal/core"
	"github.com/w52bai/saleae-auto/capture-controller/internal/logging"
)

func TestManagerStartsAndStopsAllSessions(t *testing.T) {
	dir := t.TempDir()
	writeSession := func(name, device string) string {
		cfg := config.Default()
		cfg.Logic2.DeviceID = device
		cfg.Capture.Digital.SampleRate = 1_000_000
		cfg.Output.Directory = filepath.Join(dir, name+"-captures")
		cfg.Logging.Directory = filepath.Join(dir, "logs")
		path := filepath.Join(dir, name+".yaml")
		if err := config.Save(path, cfg); err != nil {
			t.Fatalf("保存会话配置 %s: %v", name, err)
		}
		return path
	}
	multi := MultiConfig{
		API:     config.APIConfig{Address: "127.0.0.1:0"},
		Logging: config.LoggingConfig{Level: "error", Directory: filepath.Join(dir, "logs")},
		Sessions: []Ref{
			{Name: "A", Config: writeSession("A", "F4241")},
			{Name: "B", Config: writeSession("B", "B2008")},
		},
	}
	multiPath := filepath.Join(dir, "sessions.yaml")
	data, err := yaml.Marshal(multi)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(multiPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadMulti(multiPath)
	if err != nil {
		t.Fatalf("LoadMulti: %v", err)
	}
	log := logging.New(loaded.Logging.Directory, loaded.Logging.Level)
	defer log.Close()
	manager, err := NewManager(loaded, true, log)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	ctx := context.Background()
	for name, err := range manager.ConnectAll(ctx) {
		if err != nil {
			t.Fatalf("连接会话 %s: %v", name, err)
		}
	}
	results := manager.StartAll(ctx)
	for _, r := range results {
		if r.Error != "" {
			t.Fatalf("启动会话 %s: %s", r.Name, r.Error)
		}
		if r.Status.State != core.StateCapturing {
			t.Fatalf("会话 %s 状态 = %s，期望 CAPTURING", r.Name, r.Status.State)
		}
	}
	results = manager.StopAll(ctx)
	for _, r := range results {
		if r.Error != "" {
			t.Fatalf("停止会话 %s: %s", r.Name, r.Error)
		}
		if r.Status.State != core.StateCompleted {
			t.Fatalf("会话 %s 状态 = %s，期望 COMPLETED", r.Name, r.Status.State)
		}
	}
	manager.Shutdown(ctx)
}

func TestPutSessionConfigRollsBackWhenSaveFails(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.Logic2.DeviceID = "F4241"
	cfg.Capture.Digital.SampleRate = 1_000_000
	cfg.Output.Directory = filepath.Join(dir, "captures")
	cfg.Logging.Directory = filepath.Join(dir, "logs")
	cfgPath := filepath.Join(dir, "dut.yaml")
	if err := config.Save(cfgPath, cfg); err != nil {
		t.Fatal(err)
	}
	multi := MultiConfig{
		API:     config.APIConfig{Address: "127.0.0.1:0"},
		Logging: config.LoggingConfig{Level: "error", Directory: filepath.Join(dir, "logs")},
		Sessions: []Ref{
			{Name: "A", Config: cfgPath},
		},
	}
	log := logging.New("", "error")
	defer log.Close()
	manager, err := NewManager(multi, true, log)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := manager.Get("A")
	if err != nil {
		t.Fatal(err)
	}
	// 指向目录，让 config.Save 必然失败，验证运行时配置回滚。
	sess.ConfigPath = dir
	next := sess.Ctrl.Config()
	next.Capture.DurationSeconds = 42
	err = manager.PutSessionConfig(context.Background(), "A", next)
	if err == nil || !strings.Contains(err.Error(), "已回滚") {
		t.Fatalf("保存失败应回滚，实际错误: %v", err)
	}
	if got := sess.Ctrl.Config().Capture.DurationSeconds; got != cfg.Capture.DurationSeconds {
		t.Fatalf("运行时配置未回滚: duration=%v, want %v", got, cfg.Capture.DurationSeconds)
	}
}
