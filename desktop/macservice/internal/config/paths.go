package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// TimestampPlaceholder is replaced in output.filename.
const TimestampPlaceholder = "{timestamp}"

// PreviewPath renders the filename pattern for the supplied time.
func (c Config) PreviewPath(now time.Time) string {
	name := strings.ReplaceAll(c.Output.Filename, TimestampPlaceholder, now.Format("20060102_150405"))
	if !strings.HasSuffix(strings.ToLower(name), ".sal") {
		name += ".sal"
	}
	return filepath.Join(c.Output.Directory, name)
}

// CapturePath returns the path to save to and the final filename. When
// overwrite is false, a numeric suffix is added until the name is free.
func (c Config) CapturePath(now time.Time) string {
	base := c.PreviewPath(now)
	if c.Output.Overwrite {
		return base
	}
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	candidate := base
	for i := 1; ; i++ {
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
		candidate = fmt.Sprintf("%s_%d%s", stem, i, ext)
	}
}

// CaptureMode returns the normalized capture mode.
func (c Config) CaptureMode() string { return strings.ToLower(c.Capture.Mode) }

// ThresholdForDevice reports whether the connected device supports a
// configurable digital threshold.
func ThresholdForDevice(kind string) bool {
	return kind == DevicePro8 || kind == DevicePro16
}

// TrimDataSecondsValue returns the trim value only when it is meaningful.
func (c Config) TrimDataSecondsValue() *float64 {
	if c.Capture.TrimDataSeconds <= 0 {
		return nil
	}
	v := c.Capture.TrimDataSeconds
	return &v
}
