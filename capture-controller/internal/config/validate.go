package config

import (
	"fmt"
	"strings"
)

// Validate checks the configuration without device knowledge.
func (c Config) Validate() error {
	if c.Version != Version {
		return fmt.Errorf("不支持的配置版本 %d（期望 %d）", c.Version, Version)
	}
	if _, _, err := parseHostPort(c.Logic2.Address); err != nil {
		return fmt.Errorf("logic2.address: %w", err)
	}
	if _, _, err := parseHostPort(c.API.Address); err != nil {
		return fmt.Errorf("api.address: %w", err)
	}
	switch strings.ToLower(c.Logging.Level) {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("logging.level: 未知级别 %q（可选 debug/info/warn/error）", c.Logging.Level)
	}
	if strings.TrimSpace(c.Output.Filename) == "" {
		return fmt.Errorf("output.filename 不能为空")
	}
	if strings.ContainsAny(c.Output.Filename, `/\`) {
		return fmt.Errorf("output.filename %q 不能包含路径分隔符", c.Output.Filename)
	}
	if c.Capture.BufferSizeMB == 0 {
		return fmt.Errorf("capture.buffer_size_mb 必须大于 0")
	}
	if c.Capture.DurationSeconds < 0 || c.Capture.TrimDataSeconds < 0 {
		return fmt.Errorf("capture 时长/裁剪时长不能为负数")
	}
	if c.Capture.Digital.GlitchFilterSeconds < 0 {
		return fmt.Errorf("capture.digital.glitch_filter_seconds 不能为负数")
	}
	for i, ch := range c.Capture.Digital.Channels {
		if ch.GlitchFilterSeconds < 0 {
			return fmt.Errorf("capture.digital.channels[%d]（索引 %d）: glitch_filter_seconds 不能为负数", i, ch.Index)
		}
	}
	if c.Capture.Digital.ThresholdVolts != 0 {
		switch c.Capture.Digital.ThresholdVolts {
		case 1.2, 1.8, 3.3:
		default:
			return fmt.Errorf("capture.digital.threshold_volts: %v 不受支持（Logic Pro 仅支持 1.2/1.8/3.3）", c.Capture.Digital.ThresholdVolts)
		}
	}
	mode := strings.ToLower(c.Capture.Mode)
	switch mode {
	case ModeManual:
	case ModeTimed:
		if c.Capture.DurationSeconds <= 0 {
			return fmt.Errorf("capture.duration_seconds 在 timed 模式下必须大于 0")
		}
	case ModeDigitalTrigger:
		if err := validateTrigger(c.Capture.Trigger, len(c.Capture.Digital.Channels)); err != nil {
			return err
		}
	default:
		return fmt.Errorf("capture.mode: 未知模式 %q（可选 manual/timed/digital_trigger）", c.Capture.Mode)
	}
	if err := validateChannels("capture.digital.channels", c.Capture.Digital.Channels); err != nil {
		return err
	}
	if err := validateChannels("capture.analog.channels", c.Capture.Analog.Channels); err != nil {
		return err
	}
	enabled := c.EnabledDigitalChannels()
	if len(enabled) > 0 && c.Capture.Digital.SampleRate == 0 {
		return fmt.Errorf("capture.digital.sample_rate 在启用数字通道时必须大于 0")
	}
	if len(c.EnabledAnalogChannels()) > 0 && c.Capture.Analog.SampleRate == 0 {
		return fmt.Errorf("capture.analog.sample_rate 在启用模拟通道时必须大于 0")
	}
	return nil
}

func validateChannels(field string, list []ChannelConfig) error {
	seen := make(map[int]bool, len(list))
	maxIndex := -1
	for i, ch := range list {
		if ch.Index < 0 {
			return fmt.Errorf("%s[%d]: index 不能为负数", field, i)
		}
		if seen[ch.Index] {
			return fmt.Errorf("%s[%d]: 通道索引 %d 重复", field, i, ch.Index)
		}
		seen[ch.Index] = true
		if ch.Index > maxIndex {
			maxIndex = ch.Index
		}
		if ch.Enabled && strings.TrimSpace(ch.Name) == "" {
			return fmt.Errorf("%s[%d]（索引 %d）: 已启用通道的名称不能为空", field, i, ch.Index)
		}
	}
	return nil
}

func validateTrigger(t TriggerConfig, digitalChannelCount int) error {
	switch strings.ToLower(t.Type) {
	case TriggerRising, TriggerFalling:
	case TriggerPulseHigh, TriggerPulseLow:
		if t.MinPulseWidth < 0 || t.MaxPulseWidth < 0 {
			return fmt.Errorf("capture.trigger: 脉宽不能为负数")
		}
		if t.MaxPulseWidth > 0 && t.MaxPulseWidth < t.MinPulseWidth {
			return fmt.Errorf("capture.trigger: max_pulse_width_seconds (%v) 小于 min_pulse_width_seconds (%v)", t.MaxPulseWidth, t.MinPulseWidth)
		}
	default:
		return fmt.Errorf("capture.trigger.type: 未知触发类型 %q（可选 rising/falling/pulse_high/pulse_low）", t.Type)
	}
	if t.ChannelIndex < 0 || t.ChannelIndex >= digitalChannelCount {
		return fmt.Errorf("capture.trigger.channel_index: %d 超出通道数 %d", t.ChannelIndex, digitalChannelCount)
	}
	if t.AfterTriggerSeconds < 0 {
		return fmt.Errorf("capture.trigger.after_trigger_seconds 不能为负数")
	}
	for i, linked := range t.LinkedChannels {
		if linked.ChannelIndex < 0 || linked.ChannelIndex >= digitalChannelCount {
			return fmt.Errorf("capture.trigger.linked_channels[%d]: 通道 %d 超出范围", i, linked.ChannelIndex)
		}
		switch strings.ToLower(linked.State) {
		case "low", "high":
		default:
			return fmt.Errorf("capture.trigger.linked_channels[%d]: 状态 %q 必须是 low 或 high", i, linked.State)
		}
	}
	return nil
}
