package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDefaultIsValid(t *testing.T) {
	cfg := Default()
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("默认配置无效: %v", err)
	}
	if err := cfg.ValidateForDevice(DevicePro16); err != nil {
		t.Fatalf("默认配置对 Pro 16 无效: %v", err)
	}
	if got := len(cfg.Capture.Digital.Channels); got != 8 {
		t.Fatalf("默认数字通道数 = %d，期望 8", got)
	}
}

func TestSaveLoadRoundTripWithChinese(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "配置 测试.yaml")
	cfg := Default()
	cfg.Capture.Digital.Channels[0].Name = "时钟信号"
	cfg.Capture.Digital.Channels[1].Name = "数据 MOSI"
	cfg.Output.Directory = filepath.Join(dir, "抓波 输出")
	cfg.Output.Filename = "采集_{timestamp}.sal"
	cfg.Capture.Mode = ModeTimed
	cfg.Capture.DurationSeconds = 12.5
	if err := Save(path, cfg); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	if loaded.Capture.Digital.Channels[0].Name != "时钟信号" {
		t.Fatalf("中文通道名丢失: %q", loaded.Capture.Digital.Channels[0].Name)
	}
	if loaded.Capture.Mode != ModeTimed || loaded.Capture.DurationSeconds != 12.5 {
		t.Fatalf("模式/时长未保留: %s %v", loaded.Capture.Mode, loaded.Capture.DurationSeconds)
	}
	if loaded.Output.Directory != cfg.Output.Directory {
		t.Fatalf("输出目录未保留: %q", loaded.Output.Directory)
	}
}

func TestValidateRejectsBadValues(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Config)
		want   string
	}{
		{"bad mode", func(c *Config) { c.Capture.Mode = "free" }, "未知模式"},
		{"threshold", func(c *Config) { c.Capture.Digital.ThresholdVolts = 2.5 }, "threshold_volts"},
		{"timed duration", func(c *Config) { c.Capture.Mode = ModeTimed; c.Capture.DurationSeconds = 0 }, "duration_seconds"},
		{"trigger channel", func(c *Config) {
			c.Capture.Mode = ModeDigitalTrigger
			c.Capture.Trigger.ChannelIndex = 99
		}, "channel_index"},
		{"trigger type", func(c *Config) { c.Capture.Mode = ModeDigitalTrigger; c.Capture.Trigger.Type = "both" }, "trigger.type"},
		{"duplicate channel", func(c *Config) {
			c.Capture.Digital.Channels[1].Index = 0
		}, "重复"},
		{"filename separator", func(c *Config) { c.Output.Filename = "../x.sal" }, "路径分隔符"},
		{"api not loopback ok but invalid", func(c *Config) { c.API.Address = "nope" }, "api.address"},
		{"digital rate missing", func(c *Config) { c.Capture.Digital.SampleRate = 0 }, "sample_rate"},
		{"analog rate missing", func(c *Config) {
			c.Capture.Analog.Channels[0].Enabled = true
			c.Capture.Analog.SampleRate = 0
		}, "analog.sample_rate"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Default()
			tc.mutate(&cfg)
			err := cfg.Validate()
			if err == nil {
				t.Fatalf("期望校验失败，实际通过")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("错误 %q 不包含 %q", err.Error(), tc.want)
			}
		})
	}
}

func TestValidateForDeviceCapabilities(t *testing.T) {
	cfg := Default()
	cfg.Capture.Digital.SampleRate = 500_000_000
	if err := cfg.ValidateForDevice(DeviceLogic8); err == nil {
		t.Fatalf("Logic 8 应拒绝 500MHz")
	}
	if err := cfg.ValidateForDevice(DevicePro16); err != nil {
		t.Fatalf("Pro 16 在 4 数字/0 模拟下应接受 500MHz: %v", err)
	}

	cfg = Default()
	cfg.Capture.Digital.ThresholdVolts = 1.8
	if err := cfg.ValidateForDevice(DeviceLogic8); err == nil || !strings.Contains(err.Error(), "阈值") {
		t.Fatalf("Logic 8 应拒绝阈值设置，得到: %v", err)
	}
	if err := cfg.ValidateForDevice(DevicePro8); err != nil {
		t.Fatalf("Pro 8 应接受 1.8V: %v", err)
	}

	cfg = Default()
	cfg.Capture.Digital.Channels = append(cfg.Capture.Digital.Channels,
		ChannelConfig{Index: 12, Enabled: true, Name: "D12"})
	if err := cfg.ValidateForDevice(DevicePro8); err == nil || !strings.Contains(err.Error(), "D12") {
		t.Fatalf("Pro 8 应拒绝 D12，得到: %v", err)
	}
	if err := cfg.ValidateForDevice(DevicePro16); err != nil {
		t.Fatalf("Pro 16 应接受 D12: %v", err)
	}

	cfg = Default()
	cfg.Capture.Mode = ModeDigitalTrigger
	cfg.Capture.Trigger.ChannelIndex = 1
	cfg.Capture.Digital.Channels[1].Enabled = false
	if err := cfg.ValidateForDevice(DevicePro16); err == nil || !strings.Contains(err.Error(), "未启用") {
		t.Fatalf("触发通道未启用应报错，得到: %v", err)
	}
}

func TestCapturePathAvoidsOverwrite(t *testing.T) {
	dir := t.TempDir()
	cfg := Default()
	cfg.Output.Directory = dir
	cfg.Output.Filename = "cap_{timestamp}.sal"
	now := time.Date(2026, 11, 10, 15, 30, 0, 0, time.Local)
	first := cfg.CapturePath(now)
	if want := filepath.Join(dir, "cap_20261110_153000.sal"); first != want {
		t.Fatalf("路径 = %q，期望 %q", first, want)
	}
	if err := os.WriteFile(first, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	second := cfg.CapturePath(now)
	if want := filepath.Join(dir, "cap_20261110_153000_1.sal"); second != want {
		t.Fatalf("第二个路径 = %q，期望 %q", second, want)
	}
	cfg.Output.Overwrite = true
	if got := cfg.CapturePath(now); got != first {
		t.Fatalf("允许覆盖时应返回原路径，得到 %q", got)
	}
}

func TestNormalizeChannelsFillsGaps(t *testing.T) {
	cfg := Default()
	cfg.Capture.Digital.Channels = []ChannelConfig{{Index: 3, Enabled: true, Name: "D3"}}
	cfg.Normalize()
	channels := cfg.Capture.Digital.Channels
	if len(channels) != 8 {
		t.Fatalf("通道数 = %d，期望补齐到 8", len(channels))
	}
	for i, ch := range channels {
		if ch.Index != i {
			t.Fatalf("通道顺序错误: 位置 %d 的 index=%d", i, ch.Index)
		}
	}
	if channels[3].Name != "D3" {
		t.Fatalf("已有通道名被覆盖: %q", channels[3].Name)
	}
	if channels[0].Name != "D0" {
		t.Fatalf("补齐通道名 = %q", channels[0].Name)
	}
}

func TestShippedDefaultConfig(t *testing.T) {
	cfg, err := Load(filepath.Join("..", "..", "configs", "default.yaml"))
	if err != nil {
		t.Fatalf("configs/default.yaml 无法加载: %v", err)
	}
	if err = cfg.ValidateForDevice(DevicePro16); err != nil {
		t.Fatalf("configs/default.yaml 对 Pro 16 无效: %v", err)
	}
}

func TestResolvePaths(t *testing.T) {
	cfg := Default()
	cfg.Output.Directory = "./captures"
	got := cfg.ResolvePaths(`C:\work\proj`)
	if !filepath.IsAbs(got.Output.Directory) {
		t.Fatalf("输出目录未绝对化: %q", got.Output.Directory)
	}
	if cfg.Output.Directory != "./captures" {
		t.Fatalf("ResolvePaths 不应修改原值: %q", cfg.Output.Directory)
	}
}

func TestOfficialCapabilitiesAndRates(t *testing.T) {
	if got := CapabilitiesFor(DevicePro16).AnalogChannels; got != 16 {
		t.Fatalf("Logic Pro 16 模拟通道 = %d，期望 16", got)
	}
	if !containsRate(AllowedDigitalRates(DevicePro16, 4, 0), 500_000_000) {
		t.Fatalf("Pro 16 在 4 数字/0 模拟时应提供 500 MSPS")
	}
	if containsRate(AllowedDigitalRates(DevicePro16, 5, 0), 500_000_000) {
		t.Fatalf("Pro 16 在 5 数字通道时不应提供 500 MSPS")
	}
	if !containsRate(AllowedDigitalRates(DevicePro16, 16, 0), 100_000_000) {
		t.Fatalf("Pro 16 在 16 数字通道时应提供 100 MSPS")
	}
	if !containsRate(AllowedAnalogRates(DevicePro16, 3), 50_000_000) {
		t.Fatalf("Pro 16 在 3 模拟通道时应提供 50 MSPS")
	}
	if containsRate(AllowedAnalogRates(DevicePro16, 16), 12_500_000) {
		t.Fatalf("Pro 16 在 16 模拟通道时不应提供 12.5 MSPS")
	}
	if got := CoerceRate(500_000_000, AllowedDigitalRates(DevicePro16, 5, 0)); got != 100_000_000 {
		t.Fatalf("500MSPS 在 5 通道下应下调到 100MSPS，得到 %d", got)
	}
	if got := CoerceRate(1_562_500, AllowedAnalogRates(DeviceLogic8, 3)); got != 1_250_000 {
		t.Fatalf("1.5625MSPS 在 Logic 8 下应下调到 1.25MSPS，得到 %d", got)
	}
	cfg := Default()
	cfg.Capture.Digital.SampleRate = 7_000_000
	if err := cfg.ValidateForDevice(DevicePro16); err == nil {
		t.Fatalf("非官方数字采样率 7MSPS 应被拒绝")
	}
}
