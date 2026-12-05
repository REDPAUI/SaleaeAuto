package saleae

import (
	"testing"

	"github.com/w52bai/saleae-auto/capture-controller/internal/config"
)

func TestBuildGlitchFiltersLegacyGlobal(t *testing.T) {
	cfg := config.Default()
	cfg.Capture.Digital.GlitchFilterSeconds = 1e-6
	got := buildGlitchFilters(cfg, []int{0, 1, 2})
	if len(got) != 3 {
		t.Fatalf("got %d filters, want 3", len(got))
	}
	for i, e := range got {
		if e.ChannelIndex != uint32(i) || e.PulseWidthSeconds != 1e-6 {
			t.Fatalf("entry %d = %d/%v", i, e.ChannelIndex, e.PulseWidthSeconds)
		}
	}
}

func TestBuildGlitchFiltersPerChannel(t *testing.T) {
	cfg := config.Default()
	cfg.Capture.Digital.GlitchFilterSeconds = 5e-6 // ignored once per-channel is used
	cfg.Capture.Digital.Channels[0].GlitchFilterSeconds = 1e-6
	cfg.Capture.Digital.Channels[1].GlitchFilterSeconds = 2e-6
	cfg.Capture.Digital.Channels[3].GlitchFilterSeconds = 3e-6 // disabled channel, must be ignored

	got := buildGlitchFilters(cfg, []int{0, 1, 2})
	if len(got) != 2 {
		t.Fatalf("got %d filters, want 2: %+v", len(got), got)
	}
	if got[0].ChannelIndex != 0 || got[0].PulseWidthSeconds != 1e-6 {
		t.Fatalf("entry 0 = %d/%v", got[0].ChannelIndex, got[0].PulseWidthSeconds)
	}
	if got[1].ChannelIndex != 1 || got[1].PulseWidthSeconds != 2e-6 {
		t.Fatalf("entry 1 = %d/%v", got[1].ChannelIndex, got[1].PulseWidthSeconds)
	}
}
