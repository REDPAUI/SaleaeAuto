package gui

import "testing"

func TestParseBufferGB(t *testing.T) {
	cases := []struct {
		in   string
		want uint32
	}{
		{"100", 102400},
		{"100 GB", 102400},
		{"100gb", 102400},
		{"512 MB", 512},
		{"0.5", 512},
	}
	for _, tc := range cases {
		got, err := parseBufferGB(tc.in)
		if err != nil {
			t.Fatalf("parseBufferGB(%q) 失败: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("parseBufferGB(%q) = %d，期望 %d", tc.in, got, tc.want)
		}
	}
	for _, in := range []string{"", "0", "-1", "abc"} {
		if _, err := parseBufferGB(in); err == nil {
			t.Fatalf("parseBufferGB(%q) 应当返回错误", in)
		}
	}
}

func TestFormatGBValue(t *testing.T) {
	cases := map[uint32]string{
		4096:   "4",
		512:    "0.5",
		102400: "100",
		103424: "101",
	}
	for mb, want := range cases {
		if got := formatGBValue(mb); got != want {
			t.Fatalf("formatGBValue(%d) = %q，期望 %q", mb, got, want)
		}
	}
}

func TestParseRateLabel(t *testing.T) {
	cases := []struct {
		in   string
		want uint32
	}{
		{"10 MS/s", 10_000_000},
		{"10ms/s", 10_000_000},
		{"1.5625 MS/s", 1_562_500},
		{"6.25 MS/s", 6_250_000},
		{"10M", 10_000_000},
		{"10MHz", 10_000_000},
		{"10 MHz", 10_000_000},
		{"500k", 500_000},
		{"10kHz", 10_000},
		{"10000000", 10_000_000},
		{"10000000 Hz", 10_000_000},
		{"1 kS/s", 1_000},
		{"Disabled", 0},
	}
	for _, tc := range cases {
		got, err := parseRateLabel(tc.in)
		if err != nil {
			t.Fatalf("parseRateLabel(%q) 失败: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("parseRateLabel(%q) = %d，期望 %d", tc.in, got, tc.want)
		}
	}
	for _, in := range []string{"abc", "-10 MS/s", "6.25"} {
		if _, err := parseRateLabel(in); err == nil {
			t.Fatalf("parseRateLabel(%q) 应当返回错误", in)
		}
	}
}
