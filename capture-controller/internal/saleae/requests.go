package saleae

import (
	"fmt"
	"strings"

	"github.com/w52bai/saleae-auto/capture-controller/internal/config"
	"github.com/w52bai/saleae-auto/capture-controller/internal/saleae/pb"
)

func buildStartRequest(cfg config.Config, deviceID string) (*pb.StartCaptureRequest, error) {
	digital := cfg.EnabledDigitalChannels()
	analog := cfg.EnabledAnalogChannels()
	if len(digital) == 0 && len(analog) == 0 {
		return nil, fmt.Errorf("至少需要启用一个通道")
	}
	digital32 := make([]uint32, len(digital))
	for i, v := range digital {
		digital32[i] = uint32(v)
	}
	analog32 := make([]uint32, len(analog))
	for i, v := range analog {
		analog32[i] = uint32(v)
	}

	dev := &pb.LogicDeviceConfiguration{
		EnabledChannels: &pb.LogicDeviceConfiguration_LogicChannels{
			LogicChannels: &pb.LogicChannels{DigitalChannels: digital32, AnalogChannels: analog32},
		},
		DigitalSampleRate:     cfg.Capture.Digital.SampleRate,
		AnalogSampleRate:      cfg.Capture.Analog.SampleRate,
		DigitalThresholdVolts: cfg.Capture.Digital.ThresholdVolts,
	}
	if len(digital) == 0 {
		dev.DigitalSampleRate = 0
	}
	if len(analog) == 0 {
		dev.AnalogSampleRate = 0
	}
	dev.GlitchFilters = buildGlitchFilters(cfg, digital)

	capture := &pb.CaptureConfiguration{BufferSizeMegabytes: cfg.Capture.BufferSizeMB}
	trim := cfg.TrimDataSecondsValue()
	switch cfg.CaptureMode() {
	case config.ModeManual:
		mode := &pb.ManualCaptureMode{}
		if trim != nil {
			mode.TrimDataSeconds = *trim
		}
		capture.CaptureMode = &pb.CaptureConfiguration_ManualCaptureMode{ManualCaptureMode: mode}
	case config.ModeTimed:
		mode := &pb.TimedCaptureMode{DurationSeconds: cfg.Capture.DurationSeconds}
		if trim != nil {
			mode.TrimDataSeconds = *trim
		}
		capture.CaptureMode = &pb.CaptureConfiguration_TimedCaptureMode{TimedCaptureMode: mode}
	case config.ModeDigitalTrigger:
		mode := &pb.DigitalTriggerCaptureMode{
			TriggerType:         triggerTypeProto(cfg.Capture.Trigger.Type),
			TriggerChannelIndex: uint32(cfg.Capture.Trigger.ChannelIndex),
			AfterTriggerSeconds: cfg.Capture.Trigger.AfterTriggerSeconds,
		}
		switch cfg.Capture.Trigger.Type {
		case config.TriggerPulseHigh, config.TriggerPulseLow:
			mode.MinPulseWidthSeconds = cfg.Capture.Trigger.MinPulseWidth
			mode.MaxPulseWidthSeconds = cfg.Capture.Trigger.MaxPulseWidth
		}
		if trim != nil {
			mode.TrimDataSeconds = *trim
		}
		for _, linked := range cfg.Capture.Trigger.LinkedChannels {
			state := pb.DigitalTriggerLinkedChannelState_DIGITAL_TRIGGER_LINKED_CHANNEL_STATE_LOW
			if strings.EqualFold(linked.State, "high") {
				state = pb.DigitalTriggerLinkedChannelState_DIGITAL_TRIGGER_LINKED_CHANNEL_STATE_HIGH
			}
			mode.LinkedChannels = append(mode.LinkedChannels, &pb.DigitalTriggerLinkedChannel{
				ChannelIndex: uint32(linked.ChannelIndex),
				State:        state,
			})
		}
		capture.CaptureMode = &pb.CaptureConfiguration_DigitalCaptureMode{DigitalCaptureMode: mode}
	default:
		return nil, fmt.Errorf("不支持的采集模式 %q", cfg.Capture.Mode)
	}

	return &pb.StartCaptureRequest{
		DeviceId:             deviceID,
		DeviceConfiguration:  &pb.StartCaptureRequest_LogicDeviceConfiguration{LogicDeviceConfiguration: dev},
		CaptureConfiguration: capture,
	}, nil
}

func triggerTypeProto(t string) pb.DigitalTriggerType {
	switch t {
	case config.TriggerFalling:
		return pb.DigitalTriggerType_DIGITAL_TRIGGER_TYPE_FALLING
	case config.TriggerPulseHigh:
		return pb.DigitalTriggerType_DIGITAL_TRIGGER_TYPE_PULSE_HIGH
	case config.TriggerPulseLow:
		return pb.DigitalTriggerType_DIGITAL_TRIGGER_TYPE_PULSE_LOW
	default:
		return pb.DigitalTriggerType_DIGITAL_TRIGGER_TYPE_RISING
	}
}

// buildGlitchFilters maps per-channel digital glitch filters. When no channel
// has an explicit width, the legacy global width is applied to all enabled
// digital channels for backward compatibility.
func buildGlitchFilters(cfg config.Config, digital []int) []*pb.GlitchFilterEntry {
	hasPerChannel := false
	for _, idx := range digital {
		for _, ch := range cfg.Capture.Digital.Channels {
			if ch.Index == idx && ch.GlitchFilterSeconds > 0 {
				hasPerChannel = true
				break
			}
		}
	}
	out := make([]*pb.GlitchFilterEntry, 0, len(digital))
	for _, idx := range digital {
		width := cfg.Capture.Digital.GlitchFilterSeconds
		if hasPerChannel {
			width = 0
			for _, ch := range cfg.Capture.Digital.Channels {
				if ch.Index == idx {
					width = ch.GlitchFilterSeconds
					break
				}
			}
		}
		if width > 0 {
			out = append(out, &pb.GlitchFilterEntry{
				ChannelIndex:      uint32(idx),
				PulseWidthSeconds: width,
			})
		}
	}
	return out
}
