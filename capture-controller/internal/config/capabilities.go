package config

import (
	"fmt"
	"net"
	"strings"
)

// DeviceCapabilities is what the UI needs to show valid choices for a device.
//
// The channel counts and maximum sample rates below are the published product
// specs for the three supported devices. Logic 2 only accepts sample rates it
// offers for the exact channel combination in use, so these values are an upper
// bound, not a guarantee: a rate inside the bound may still be rejected by the
// server, and that error is surfaced to the user unchanged.
type DeviceCapabilities struct {
	Kind            string    `json:"kind"`
	Model           string    `json:"model"`
	DigitalChannels int       `json:"digital_channels"`
	AnalogChannels  int       `json:"analog_channels"`
	MaxDigitalRate  uint32    `json:"max_digital_rate"`
	MaxAnalogRate   uint32    `json:"max_analog_rate"`
	Thresholds      []float64 `json:"thresholds,omitempty"`
}

// CapabilitiesFor returns the capability record for a device kind.
func CapabilitiesFor(kind string) DeviceCapabilities {
	switch kind {
	case DeviceLogic8:
		return DeviceCapabilities{
			Kind: DeviceLogic8, Model: "Logic 8",
			DigitalChannels: 8, AnalogChannels: 8,
			MaxDigitalRate: 100_000_000, MaxAnalogRate: 10_000_000,
		}
	case DevicePro8:
		return DeviceCapabilities{
			Kind: DevicePro8, Model: "Logic Pro 8",
			DigitalChannels: 8, AnalogChannels: 8,
			MaxDigitalRate: 500_000_000, MaxAnalogRate: 50_000_000,
			Thresholds: []float64{1.2, 1.8, 3.3},
		}
	case DevicePro16:
		return DeviceCapabilities{
			Kind: DevicePro16, Model: "Logic Pro 16",
			DigitalChannels: 16, AnalogChannels: 16,
			MaxDigitalRate: 500_000_000, MaxAnalogRate: 50_000_000,
			Thresholds: []float64{1.2, 1.8, 3.3},
		}
	default:
		return DeviceCapabilities{Kind: DeviceUnknown, Model: "未知设备"}
	}
}

// Official sample rate tables from the Saleae datasheets. Digital rates above
// 1 MSPS are the datasheet values; the lower digital rates are Logic 2's
// decimation presets. Analog lists follow the Power-of-two divisions documented
// for the Pro devices plus the low rates listed in the datasheets.
var (
	proDigitalRates = []uint32{
		500_000_000, 100_000_000, 50_000_000, 25_000_000, 12_500_000,
		10_000_000, 6_250_000, 5_000_000, 4_000_000, 2_500_000, 2_000_000,
		1_000_000, 500_000, 250_000, 200_000, 100_000, 50_000, 20_000,
		10_000, 5_000, 2_000, 1_000,
	}
	logic8DigitalRates = []uint32{
		100_000_000, 50_000_000, 40_000_000, 25_000_000, 20_000_000,
		12_500_000, 10_000_000, 5_000_000, 2_500_000, 2_000_000, 1_000_000,
		500_000, 250_000, 200_000, 100_000, 50_000, 20_000, 10_000,
		5_000, 2_000, 1_000,
	}
	proAnalogRates = []uint32{
		50_000_000, 25_000_000, 12_500_000, 6_250_000, 3_125_000,
		1_562_500, 781_250, 125_000, 5_000, 1_000, 100, 10,
	}
	logic8AnalogRates = []uint32{
		10_000_000, 5_000_000, 2_500_000, 1_250_000, 625_000,
		125_000, 5_000, 1_000, 100, 10,
	}
)

// DigitalRateMax returns the official channel-count-dependent digital maximum.
func DigitalRateMax(kind string, digitalCount, analogCount int) uint32 {
	switch kind {
	case DevicePro8, DevicePro16:
		if digitalCount <= 4 && analogCount == 0 {
			return 500_000_000
		}
		return 100_000_000
	case DeviceLogic8:
		switch {
		case digitalCount <= 3:
			return 100_000_000
		case digitalCount <= 6:
			return 50_000_000
		case digitalCount == 7:
			return 40_000_000
		default:
			return 25_000_000
		}
	default:
		return 0
	}
}

// AnalogRateMax returns the official channel-count-dependent analog maximum.
func AnalogRateMax(kind string, analogCount int) uint32 {
	switch kind {
	case DevicePro16:
		switch {
		case analogCount <= 3:
			return 50_000_000
		case analogCount <= 13:
			return 12_500_000
		default:
			return 6_250_000
		}
	case DevicePro8:
		if analogCount <= 3 {
			return 50_000_000
		}
		return 12_500_000
	case DeviceLogic8:
		if analogCount <= 3 {
			return 10_000_000
		}
		return 5_000_000
	default:
		return 0
	}
}

// AllowedDigitalRates returns the official rates for the current channel mix.
func AllowedDigitalRates(kind string, digitalCount, analogCount int) []uint32 {
	var base []uint32
	switch kind {
	case DevicePro8, DevicePro16:
		base = proDigitalRates
	case DeviceLogic8:
		base = logic8DigitalRates
	default:
		return nil
	}
	max := DigitalRateMax(kind, digitalCount, analogCount)
	out := make([]uint32, 0, len(base))
	for _, r := range base {
		if max == 0 || r <= max {
			out = append(out, r)
		}
	}
	return out
}

// AllowedAnalogRates returns the official rates for the analog channel count.
func AllowedAnalogRates(kind string, analogCount int) []uint32 {
	var base []uint32
	switch kind {
	case DevicePro8, DevicePro16:
		base = proAnalogRates
	case DeviceLogic8:
		base = logic8AnalogRates
	default:
		return nil
	}
	max := AnalogRateMax(kind, analogCount)
	out := make([]uint32, 0, len(base))
	for _, r := range base {
		if max == 0 || r <= max {
			out = append(out, r)
		}
	}
	return out
}

// CoerceRate returns the closest allowed rate at or below current, or the
// lowest allowed rate when current is already below the whole table.
func CoerceRate(current uint32, allowed []uint32) uint32 {
	if len(allowed) == 0 || current == 0 {
		return current
	}
	for _, r := range allowed {
		if r == current {
			return current
		}
	}
	for _, r := range allowed {
		if r < current {
			return r
		}
	}
	return allowed[len(allowed)-1]
}

func rateListText(rates []uint32) string {
	if len(rates) == 0 {
		return "无"
	}
	limit := len(rates)
	if limit > 8 {
		limit = 8
	}
	parts := make([]string, limit)
	for i := 0; i < limit; i++ {
		parts[i] = fmt.Sprintf("%d", rates[i])
	}
	s := strings.Join(parts, ", ")
	if len(rates) > limit {
		s += " …"
	}
	return s
}

// ValidateForDevice verifies the capture settings against a device.
func (c Config) ValidateForDevice(kind string) error {
	if err := c.Validate(); err != nil {
		return err
	}
	caps := CapabilitiesFor(kind)
	if caps.DigitalChannels == 0 {
		return fmt.Errorf("设备 %q 不支持自动化采集", kind)
	}
	digital := c.EnabledDigitalChannels()
	analog := c.EnabledAnalogChannels()
	if len(digital) == 0 && len(analog) == 0 {
		return fmt.Errorf("至少需要启用一个数字或模拟通道")
	}
	for _, idx := range digital {
		if idx >= caps.DigitalChannels {
			return fmt.Errorf("数字通道 D%d 超出设备 %s 的通道上限 %d", idx, caps.Model, caps.DigitalChannels)
		}
	}
	for _, idx := range analog {
		if idx >= caps.AnalogChannels {
			return fmt.Errorf("模拟通道 A%d 超出设备 %s 的通道上限 %d", idx, caps.Model, caps.AnalogChannels)
		}
	}
	if len(digital) > 0 {
		allowed := AllowedDigitalRates(kind, len(digital), len(analog))
		if !containsRate(allowed, c.Capture.Digital.SampleRate) {
			return fmt.Errorf("数字采样率 %d Hz 不是 %s 在 %d 数字/%d 模拟通道下的官方档位；可选: %s",
				c.Capture.Digital.SampleRate, caps.Model, len(digital), len(analog), rateListText(allowed))
		}
	}
	if len(analog) > 0 {
		allowed := AllowedAnalogRates(kind, len(analog))
		if !containsRate(allowed, c.Capture.Analog.SampleRate) {
			return fmt.Errorf("模拟采样率 %d Hz 不是 %s 在 %d 模拟通道下的官方档位；可选: %s",
				c.Capture.Analog.SampleRate, caps.Model, len(analog), rateListText(allowed))
		}
	}
	if c.Capture.Digital.ThresholdVolts != 0 && !ThresholdForDevice(kind) {
		return fmt.Errorf("%s 不支持数字电平阈值设置（仅 Logic Pro 8/16 支持）", caps.Model)
	}
	if c.CaptureMode() == ModeDigitalTrigger && !containsInt(digital, c.Capture.Trigger.ChannelIndex) {
		return fmt.Errorf("触发通道 D%d 未启用", c.Capture.Trigger.ChannelIndex)
	}
	for i, linked := range c.Capture.Trigger.LinkedChannels {
		if !containsInt(digital, linked.ChannelIndex) {
			return fmt.Errorf("capture.trigger.linked_channels[%d]: 联动通道 D%d 未启用", i, linked.ChannelIndex)
		}
	}
	if c.Capture.Digital.GlitchFilterSeconds > 0 && len(digital) == 0 {
		return fmt.Errorf("启用了数字毛刺过滤但没有启用数字通道")
	}
	return nil
}

func containsRate(list []uint32, value uint32) bool {
	for _, v := range list {
		if v == value {
			return true
		}
	}
	return false
}

func containsInt(list []int, value int) bool {
	for _, v := range list {
		if v == value {
			return true
		}
	}
	return false
}

func parseHostPort(address string) (string, string, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return "", "", fmt.Errorf("地址 %q 无效，应为 host:port: %w", address, err)
	}
	if host == "" {
		return "", "", fmt.Errorf("地址 %q 缺少主机部分", address)
	}
	if port == "" {
		return "", "", fmt.Errorf("地址 %q 缺少端口", address)
	}
	return host, port, nil
}

// IsLoopbackAddress reports whether the host part of host:port is loopback.
func IsLoopbackAddress(address string) bool {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
