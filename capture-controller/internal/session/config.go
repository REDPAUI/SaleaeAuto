// Package session manages multiple independent capture sessions in one
// capture-controller process. Each session has its own device configuration,
// gRPC connection, state machine and output path, which is what a headless
// Automation Server supports for concurrent captures on different devices.
package session

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/w52bai/saleae-auto/capture-controller/internal/config"
)

// Ref points at one full capture-controller YAML config.
type Ref struct {
	Name   string `yaml:"name" json:"name"`
	Config string `yaml:"config" json:"config"`
}

// MultiConfig is the YAML file used by `capture-controller serve --multi`.
type MultiConfig struct {
	API      config.APIConfig     `yaml:"api" json:"api"`
	Logging  config.LoggingConfig `yaml:"logging" json:"logging"`
	Sessions []Ref                `yaml:"sessions" json:"sessions"`
}

// LoadMulti reads the multi-session file, resolves relative paths against its
// own directory and validates names and referenced config files.
func LoadMulti(path string) (MultiConfig, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return MultiConfig{}, fmt.Errorf("解析会话配置路径失败: %w", err)
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return MultiConfig{}, fmt.Errorf("读取会话配置 %q 失败: %w", abs, err)
	}
	var cfg MultiConfig
	if err = yaml.Unmarshal(data, &cfg); err != nil {
		return MultiConfig{}, fmt.Errorf("解析会话配置 %q 失败: %w", abs, err)
	}
	if cfg.API.Address == "" {
		cfg.API.Address = "127.0.0.1:8765"
	}
	if cfg.Logging.Level == "" {
		cfg.Logging.Level = "info"
	}
	if cfg.Logging.Directory == "" {
		cfg.Logging.Directory = "./logs"
	}
	base := filepath.Dir(abs)
	if !filepath.IsAbs(cfg.Logging.Directory) {
		cfg.Logging.Directory = filepath.Join(base, cfg.Logging.Directory)
	}
	if len(cfg.Sessions) == 0 {
		return MultiConfig{}, fmt.Errorf("会话配置 %q 至少需要一个 sessions 条目", abs)
	}
	names := make(map[string]bool, len(cfg.Sessions))
	for i := range cfg.Sessions {
		ref := &cfg.Sessions[i]
		ref.Name = strings.TrimSpace(ref.Name)
		if ref.Name == "" {
			ref.Name = fmt.Sprintf("session-%d", i+1)
		}
		if names[ref.Name] {
			return MultiConfig{}, fmt.Errorf("会话名称 %q 重复", ref.Name)
		}
		names[ref.Name] = true
		ref.Config = strings.TrimSpace(ref.Config)
		if ref.Config == "" {
			return MultiConfig{}, fmt.Errorf("会话 %q 缺少 config 路径", ref.Name)
		}
		if !filepath.IsAbs(ref.Config) {
			ref.Config = filepath.Join(base, ref.Config)
		}
		if _, statErr := os.Stat(ref.Config); statErr != nil {
			return MultiConfig{}, fmt.Errorf("会话 %q 的配置文件不存在: %w", ref.Name, statErr)
		}
	}
	return cfg, nil
}
