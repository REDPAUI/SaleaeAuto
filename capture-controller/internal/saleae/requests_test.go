package saleae

import (
	"strings"
	"testing"

	"github.com/w52bai/saleae-auto/capture-controller/internal/config"
	"github.com/w52bai/saleae-auto/capture-controller/internal/saleae/pb"
)

func digitalTriggerConfig(triggerType string) config.Config {
	cfg := config.Default()
	cfg.Capture.Mode = config.ModeDigitalTrigger
	cfg.Capture.Trigger.Type = triggerType
	cfg.Capture.Trigger.ChannelIndex = 0
	return cfg
}

func TestBuildStartRequestNormalizesTriggerType(t *testing.T) {
	cases := []struct {
		input string
		want  pb.DigitalTriggerType
	}{
		{"rising", pb.DigitalTriggerType_DIGITAL_TRIGGER_TYPE_RISING},
		{"FALLING", pb.DigitalTriggerType_DIGITAL_TRIGGER_TYPE_FALLING},
		{"pulse_high", pb.DigitalTriggerType_DIGITAL_TRIGGER_TYPE_PULSE_HIGH},
		{"Pulse_Low", pb.DigitalTriggerType_DIGITAL_TRIGGER_TYPE_PULSE_LOW},
		{"  pulse_high  ", pb.DigitalTriggerType_DIGITAL_TRIGGER_TYPE_PULSE_HIGH},
	}
	for _, tc := range cases {
		req, err := buildStartRequest(digitalTriggerConfig(tc.input), "dev-1")
		if err != nil {
			t.Fatalf("trigger %q: %v", tc.input, err)
		}
		mode := req.GetCaptureConfiguration().GetDigitalCaptureMode()
		if mode == nil {
			t.Fatalf("trigger %q: 未生成数字触发配置", tc.input)
		}
		if got := mode.GetTriggerType(); got != tc.want {
			t.Fatalf("trigger %q: got %v, want %v", tc.input, got, tc.want)
		}
	}
}

func TestBuildStartRequestPulseWidthCaseInsensitive(t *testing.T) {
	cfg := digitalTriggerConfig("PULSE_HIGH")
	cfg.Capture.Trigger.MinPulseWidth = 0.001
	cfg.Capture.Trigger.MaxPulseWidth = 0.002
	req, err := buildStartRequest(cfg, "dev-1")
	if err != nil {
		t.Fatal(err)
	}
	mode := req.GetCaptureConfiguration().GetDigitalCaptureMode()
	if mode.GetMinPulseWidthSeconds() != 0.001 || mode.GetMaxPulseWidthSeconds() != 0.002 {
		t.Fatalf("脉冲宽度未传递: min=%v max=%v", mode.GetMinPulseWidthSeconds(), mode.GetMaxPulseWidthSeconds())
	}
}

func TestBuildStartRequestRejectsUnknownTriggerType(t *testing.T) {
	_, err := buildStartRequest(digitalTriggerConfig("bogus"), "dev-1")
	if err == nil || !strings.Contains(err.Error(), "不支持的触发类型") {
		t.Fatalf("未知触发类型应报错，实际: %v", err)
	}
}
