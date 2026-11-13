// Package config defines the YAML configuration model for the capture controller.
//
// The model is specific to this project; it is not a Saleae-native format. The
// conversion to Saleae gRPC messages happens in internal/saleae.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Version is the supported configuration schema version.
const Version = 1

// Capture modes supported by the Saleae automation API.
const (
	ModeManual         = "manual"
	ModeTimed          = "timed"
	ModeDigitalTrigger = "digital_trigger"
)

// Trigger types supported by the Saleae automation API.
const (
	TriggerRising    = "rising"
	TriggerFalling   = "falling"
	TriggerPulseHigh = "pulse_high"
	TriggerPulseLow  = "pulse_low"
)

// Device type identifiers used by the capability table.
const (
	DeviceLogic8  = "logic8"
	DevicePro8    = "pro8"
	DevicePro16   = "pro16"
	DeviceUnknown = "unknown"
)

// Config is the complete YAML document.
type Config struct {
	Version int           `yaml:"version" json:"version"`
	Logic2  Logic2Config  `yaml:"logic2" json:"logic2"`
	Capture CaptureConfig `yaml:"capture" json:"capture"`
	Output  OutputConfig  `yaml:"output" json:"output"`
	API     APIConfig     `yaml:"api" json:"api"`
	Logging LoggingConfig `yaml:"logging" json:"logging"`
}

// Logic2Config points at the Logic 2 GUI Automation Server.
type Logic2Config struct {
	Address  string `yaml:"address" json:"address"`
	DeviceID string `yaml:"device_id" json:"device_id"`
}

// CaptureConfig holds everything passed to StartCapture.
type CaptureConfig struct {
	Mode            string        `yaml:"mode" json:"mode"`
	DurationSeconds float64       `yaml:"duration_seconds" json:"duration_seconds"`
	BufferSizeMB    uint32        `yaml:"buffer_size_mb" json:"buffer_size_mb"`
	TrimDataSeconds float64       `yaml:"trim_data_seconds" json:"trim_data_seconds"`
	Digital         DigitalConfig `yaml:"digital" json:"digital"`
	Analog          AnalogConfig  `yaml:"analog" json:"analog"`
	Trigger         TriggerConfig `yaml:"trigger" json:"trigger"`
}

// DigitalConfig describes the digital side of a capture.
type DigitalConfig struct {
	// SampleRate in samples per second. Zero is only valid when no digital
	// channel is enabled.
	SampleRate uint32 `yaml:"sample_rate" json:"sample_rate"`
	// ThresholdVolts is the digital logic threshold. Only Logic Pro 8/16
	// support a configurable threshold; 0 means "leave to the device".
	ThresholdVolts float64 `yaml:"threshold_volts" json:"threshold_volts"`
	// GlitchFilterSeconds applies the software glitch filter to every enabled
	// digital channel. 0 disables it.
	GlitchFilterSeconds float64 `yaml:"glitch_filter_seconds" json:"glitch_filter_seconds"`
	// Channels lists the digital channels by index, starting at 0.
	Channels []ChannelConfig `yaml:"channels" json:"channels"`
}

// AnalogConfig describes the analog side of a capture.
type AnalogConfig struct {
	// SampleRate in samples per second. Zero is only valid when no analog
	// channel is enabled.
	SampleRate uint32          `yaml:"sample_rate" json:"sample_rate"`
	Channels   []ChannelConfig `yaml:"channels" json:"channels"`
}

// ChannelConfig is the per-channel enable flag and user-facing alias.
//
// The alias is stored only by this application. The Saleae automation API has
// no channel-rename call, so it never reaches Logic 2 or the .sal file.
type ChannelConfig struct {
	Index   int    `yaml:"index" json:"index"`
	Enabled bool   `yaml:"enabled" json:"enabled"`
	Name    string `yaml:"name" json:"name"`
}

// TriggerConfig configures DigitalTriggerCaptureMode.
type TriggerConfig struct {
	Type                string                `yaml:"type" json:"type"`
	ChannelIndex        int                   `yaml:"channel_index" json:"channel_index"`
	AfterTriggerSeconds float64               `yaml:"after_trigger_seconds" json:"after_trigger_seconds"`
	MinPulseWidth       float64               `yaml:"min_pulse_width_seconds" json:"min_pulse_width_seconds"`
	MaxPulseWidth       float64               `yaml:"max_pulse_width_seconds" json:"max_pulse_width_seconds"`
	LinkedChannels      []LinkedChannelConfig `yaml:"linked_channels" json:"linked_channels"`
}

// LinkedChannelConfig is a condition on another digital channel at trigger time.
type LinkedChannelConfig struct {
	ChannelIndex int    `yaml:"channel_index" json:"channel_index"`
	State        string `yaml:"state" json:"state"` // "low" or "high"
}

// OutputConfig controls where and how captures are saved.
type OutputConfig struct {
	Directory string `yaml:"directory" json:"directory"`
	Filename  string `yaml:"filename" json:"filename"`
	AutoSave  bool   `yaml:"auto_save" json:"auto_save"`
	Overwrite bool   `yaml:"overwrite" json:"overwrite"`
}

// APIConfig controls the local HTTP server.
type APIConfig struct {
	Address string `yaml:"address" json:"address"`
}

// LoggingConfig controls the rotating log file.
type LoggingConfig struct {
	Level     string `yaml:"level" json:"level"`
	Directory string `yaml:"directory" json:"directory"`
}

// ChannelTemplate is the YAML shape used by the GUI's template buttons.
type ChannelTemplate struct {
	Version int             `yaml:"version" json:"version"`
	Digital []ChannelConfig `yaml:"digital_channels" json:"digital_channels"`
	Analog  []ChannelConfig `yaml:"analog_channels" json:"analog_channels"`
}

// Default returns the documented default configuration.
func Default() Config {
	cfg := Config{
		Version: Version,
		Logic2: Logic2Config{
			Address: "127.0.0.1:10430",
		},
		Capture: CaptureConfig{
			Mode:            ModeManual,
			DurationSeconds: 300,
			BufferSizeMB:    4096,
			Digital: DigitalConfig{
				SampleRate:     10_000_000,
				ThresholdVolts: 3.3,
				Channels:       defaultChannels(8, "D"),
			},
			Analog: AnalogConfig{
				Channels: defaultChannels(8, "A"),
			},
			Trigger: TriggerConfig{
				Type:         TriggerRising,
				ChannelIndex: 0,
			},
		},
		Output: OutputConfig{
			Directory: "./captures",
			Filename:  "capture_{timestamp}.sal",
			AutoSave:  true,
		},
		API: APIConfig{Address: "127.0.0.1:8765"},
		Logging: LoggingConfig{
			Level:     "info",
			Directory: "./logs",
		},
	}
	return cfg
}

func defaultChannels(count int, prefix string) []ChannelConfig {
	list := make([]ChannelConfig, count)
	for i := range list {
		list[i] = ChannelConfig{Index: i, Enabled: i < 4 && prefix == "D", Name: fmt.Sprintf("%s%d", prefix, i)}
	}
	return list
}

// Load reads a YAML file, fills in defaults for omitted fields, normalizes it
// and validates the result.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("读取配置文件 %q 失败: %w", path, err)
	}
	cfg := Default()
	// Decode onto the defaults so missing keys keep their default values.
	if err = yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("解析配置文件 %q 失败: %w", path, err)
	}
	cfg.Normalize()
	if err = cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("配置文件 %q 无效: %w", path, err)
	}
	return cfg, nil
}

// Save writes the configuration as YAML.
func Save(path string, cfg Config) error {
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("拒绝保存无效配置: %w", err)
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("序列化配置失败: %w", err)
	}
	if err = os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}
	if err = os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("写入配置文件 %q 失败: %w", path, err)
	}
	return nil
}

// Normalize repairs missing values in place: schema version, channel lists and
// mode names. It never invents sample rates for enabled channels.
func (c *Config) Normalize() {
	if c.Version == 0 {
		c.Version = Version
	}
	if c.Logic2.Address == "" {
		c.Logic2.Address = "127.0.0.1:10430"
	}
	if c.API.Address == "" {
		c.API.Address = "127.0.0.1:8765"
	}
	if c.Capture.BufferSizeMB == 0 {
		c.Capture.BufferSizeMB = 4096
	}
	if c.Capture.Mode == "" {
		c.Capture.Mode = ModeManual
	}
	if c.Capture.Trigger.Type == "" {
		c.Capture.Trigger.Type = TriggerRising
	}
	if c.Output.Directory == "" {
		c.Output.Directory = "./captures"
	}
	if c.Output.Filename == "" {
		c.Output.Filename = "capture_{timestamp}.sal"
	}
	if c.Logging.Level == "" {
		c.Logging.Level = "info"
	}
	if c.Logging.Directory == "" {
		c.Logging.Directory = "./logs"
	}
	c.Capture.Digital.Channels = normalizeChannels(c.Capture.Digital.Channels, 8, "D")
	c.Capture.Analog.Channels = normalizeChannels(c.Capture.Analog.Channels, 8, "A")
}

func normalizeChannels(list []ChannelConfig, minimum int, prefix string) []ChannelConfig {
	byIndex := make(map[int]ChannelConfig, len(list))
	maxIndex := -1
	for _, ch := range list {
		if ch.Index < 0 {
			continue
		}
		if ch.Name == "" {
			ch.Name = fmt.Sprintf("%s%d", prefix, ch.Index)
		}
		byIndex[ch.Index] = ch
		if ch.Index > maxIndex {
			maxIndex = ch.Index
		}
	}
	count := maxIndex + 1
	if count < minimum {
		count = minimum
	}
	out := make([]ChannelConfig, 0, count)
	for i := 0; i < count; i++ {
		ch, ok := byIndex[i]
		if !ok {
			ch = ChannelConfig{Index: i, Name: fmt.Sprintf("%s%d", prefix, i)}
		}
		out = append(out, ch)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Index < out[j].Index })
	return out
}

// ResolvePaths returns a copy whose relative output and log directories are
// resolved against baseDir. The returned configuration is what gets sent to the
// service, so a client's relative paths never resolve against the service's
// working directory by accident.
func (c Config) ResolvePaths(baseDir string) Config {
	out := c
	if !filepath.IsAbs(out.Output.Directory) {
		out.Output.Directory = filepath.Join(baseDir, out.Output.Directory)
	}
	if !filepath.IsAbs(out.Logging.Directory) {
		out.Logging.Directory = filepath.Join(baseDir, out.Logging.Directory)
	}
	out = out.Cleaned()
	return out
}

// Cleaned returns a copy with both directories cleaned.
func (c Config) Cleaned() Config {
	out := c
	out.Output.Directory = filepath.Clean(out.Output.Directory)
	out.Logging.Directory = filepath.Clean(out.Logging.Directory)
	return out
}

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

// EnabledDigitalChannels returns the enabled digital indices in ascending order.
func (c Config) EnabledDigitalChannels() []int { return enabledChannels(c.Capture.Digital.Channels) }

// EnabledAnalogChannels returns the enabled analog indices in ascending order.
func (c Config) EnabledAnalogChannels() []int { return enabledChannels(c.Capture.Analog.Channels) }

func enabledChannels(list []ChannelConfig) []int {
	out := make([]int, 0, len(list))
	for _, ch := range list {
		if ch.Enabled {
			out = append(out, ch.Index)
		}
	}
	sort.Ints(out)
	return out
}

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
