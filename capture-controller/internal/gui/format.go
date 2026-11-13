package gui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

func trimNumber(v float64, decimals int) string {
	s := strconv.FormatFloat(v, 'f', decimals, 64)
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}

// formatRate renders a sample rate the way Logic 2 does.
func formatRate(v uint32) string {
	switch {
	case v == 0:
		return "Disabled"
	case v >= 1_000_000:
		return trimNumber(float64(v)/1_000_000, 4) + " MS/s"
	case v >= 1_000:
		return trimNumber(float64(v)/1_000, 3) + " kS/s"
	default:
		return fmt.Sprintf("%d S/s", v)
	}
}

func parseRateLabel(text string) (uint32, error) {
	s := strings.ToLower(strings.TrimSpace(text))
	if s == "" || s == "disabled" || s == "—" {
		return 0, nil
	}
	s = strings.ReplaceAll(s, ",", "")
	s = strings.ReplaceAll(s, " ", "")
	multiplier := float64(1)
	for _, suffix := range []struct {
		text string
		mult float64
	}{
		{"ms/s", 1e6}, {"msps", 1e6}, {"mhz", 1e6}, {"m/s", 1e6},
		{"ks/s", 1e3}, {"ksps", 1e3}, {"khz", 1e3}, {"k/s", 1e3},
		{"hz", 1}, {"s/s", 1}, {"m", 1e6}, {"k", 1e3},
	} {
		if strings.HasSuffix(s, suffix.text) {
			s = strings.TrimSuffix(s, suffix.text)
			multiplier = suffix.mult
			break
		}
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || v < 0 {
		return 0, fmt.Errorf("采样率 %q 无效，可输入 10 MS/s、1.5625 MS/s、500k 或 10000000（Hz）", text)
	}
	hz := v * multiplier
	if hz != math.Trunc(hz) {
		return 0, fmt.Errorf("采样率 %q 不是整数 Hz；请带单位，如 6.25 MS/s", text)
	}
	if hz > float64(^uint32(0)) {
		return 0, fmt.Errorf("采样率 %q 超出范围", text)
	}
	return uint32(hz), nil
}

func formatSeconds(v float64) string {
	if v <= 0 {
		return "0"
	}
	return trimNumber(v, 6)
}

func formatGBValue(megabytes uint32) string {
	if megabytes == 0 {
		return "0"
	}
	return trimNumber(float64(megabytes)/1024, 3)
}

// parseBufferGB accepts a plain number as GB, or an explicit GB/MB suffix.
func parseBufferGB(text string) (uint32, error) {
	s := strings.ToLower(strings.TrimSpace(text))
	s = strings.ReplaceAll(s, ",", "")
	s = strings.ReplaceAll(s, " ", "")
	if s == "" {
		return 0, fmt.Errorf("内存缓冲大小不能为空")
	}
	multiplier := float64(1024)
	switch {
	case strings.HasSuffix(s, "gb"):
		s = strings.TrimSuffix(s, "gb")
	case strings.HasSuffix(s, "mb"):
		s, multiplier = strings.TrimSuffix(s, "mb"), 1
	case strings.HasSuffix(s, "g"):
		s = strings.TrimSuffix(s, "g")
	case strings.HasSuffix(s, "m"):
		s, multiplier = strings.TrimSuffix(s, "m"), 1
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("内存缓冲大小 %q 无效，请输入正数（GB）", text)
	}
	mb := math.Round(v * multiplier)
	if mb > float64(^uint32(0)) {
		return 0, fmt.Errorf("内存缓冲大小 %q 超出上限", text)
	}
	return uint32(mb), nil
}

func glitchDisplay(seconds float64) (string, string) {
	switch {
	case seconds <= 0:
		return "0", "us"
	case seconds >= 1e-3:
		return trimNumber(seconds*1e3, 6), "ms"
	case seconds >= 1e-6:
		return trimNumber(seconds*1e6, 6), "us"
	default:
		return trimNumber(seconds*1e9, 6), "ns"
	}
}

func glitchMultiplier(unit string) float64 {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "ms":
		return 1e-3
	case "us", "µs", "μs":
		return 1e-6
	default:
		return 1e-9
	}
}
