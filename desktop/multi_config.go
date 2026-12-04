package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// 多设备 sessions YAML 与逐设备 YAML 的读写；最多 4 台并校验名称/路径唯一性。

type multiDevice struct {
	Name       string          `json:"name"`
	ConfigPath string          `json:"config_path"`
	Config     json.RawMessage `json:"config"`
}

type multiReadRequest struct {
	Path string `json:"path"`
}

type multiWriteRequest struct {
	Path    string        `json:"path"`
	Devices []multiDevice `json:"devices"`
}

func readMultiConfigReply(path string) map[string]any {
	path = resolveConfigPath(expandUserPath(path), "Headless_server")
	value, err := readYAMLValue(path)
	if err != nil {
		return map[string]any{"ok": false, "error": fmt.Sprintf("读取 sessions YAML 失败: %v", err)}
	}
	normalized, err := json.Marshal(value)
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}
	var m map[string]any
	if err := json.Unmarshal(normalized, &m); err != nil {
		return map[string]any{"ok": false, "error": "sessions YAML 格式无效"}
	}
	baseDir := filepath.Dir(path)
	rawSessions, _ := m["sessions"].([]any)
	devices := make([]map[string]any, 0, len(rawSessions))
	for i, item := range rawSessions {
		entry, ok := item.(map[string]any)
		if !ok {
			return map[string]any{"ok": false, "error": fmt.Sprintf("sessions[%d] 格式无效", i)}
		}
		name := strings.TrimSpace(fmt.Sprint(entry["name"]))
		configRel := strings.TrimSpace(fmt.Sprint(entry["config"]))
		configPath := configRel
		if configPath == "" {
			return map[string]any{"ok": false, "error": fmt.Sprintf("sessions[%d] 缺少 config 路径", i)}
		}
		if !filepath.IsAbs(configPath) {
			configPath = filepath.Join(baseDir, configPath)
		}
		cfgValue, err := readYAMLValue(configPath)
		if err != nil {
			return map[string]any{"ok": false, "error": fmt.Sprintf("读取设备 %q 的 YAML 失败: %v", name, err)}
		}
		cfgJSON, err := json.Marshal(cfgValue)
		if err != nil {
			return map[string]any{"ok": false, "error": err.Error()}
		}
		var cfgany any
		if err := json.Unmarshal(cfgJSON, &cfgany); err != nil {
			return map[string]any{"ok": false, "error": err.Error()}
		}
		devices = append(devices, map[string]any{"name": name, "config_path": configPath, "config": cfgany})
	}
	if len(devices) == 0 {
		return map[string]any{"ok": false, "error": "sessions YAML 中没有会话"}
	}
	return map[string]any{"ok": true, "path": path, "base_dir": baseDir, "devices": devices}
}

func writeMultiConfigReply(req multiWriteRequest) map[string]any {
	path := resolveConfigPath(expandUserPath(req.Path), "Headless_server")
	if path == "" {
		return map[string]any{"ok": false, "error": "sessions YAML 路径为空"}
	}
	if len(req.Devices) == 0 {
		return map[string]any{"ok": false, "error": "至少需要配置一个设备"}
	}
	if len(req.Devices) > 4 {
		return map[string]any{"ok": false, "error": "最多支持 4 台设备"}
	}
	baseDir := filepath.Dir(path)
	seenNames := map[string]bool{}
	seenPaths := map[string]bool{}
	refs := make([]map[string]any, 0, len(req.Devices))
	written := make([]string, 0, len(req.Devices))
	for i, dev := range req.Devices {
		name := strings.TrimSpace(dev.Name)
		if name == "" {
			return map[string]any{"ok": false, "error": fmt.Sprintf("第 %d 个设备缺少名称", i+1)}
		}
		if seenNames[name] {
			return map[string]any{"ok": false, "error": fmt.Sprintf("设备名称 %q 重复", name)}
		}
		seenNames[name] = true
		if len(dev.Config) == 0 || string(dev.Config) == "null" {
			return map[string]any{"ok": false, "error": fmt.Sprintf("设备 %q 的配置为空", name)}
		}
		var cfg any
		if err := json.Unmarshal(dev.Config, &cfg); err != nil {
			return map[string]any{"ok": false, "error": fmt.Sprintf("设备 %q 的配置 JSON 无效: %v", name, err)}
		}
		cfgPath := strings.TrimSpace(dev.ConfigPath)
		if cfgPath == "" {
			safe := sanitizeFilePart(name)
			base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
			cfgPath = filepath.Join(baseDir, base+"."+safe+".yaml")
		} else if !filepath.IsAbs(cfgPath) {
			cfgPath = filepath.Join(baseDir, cfgPath)
		}
		if seenPaths[cfgPath] {
			return map[string]any{"ok": false, "error": fmt.Sprintf("设备 YAML 路径重复: %s", cfgPath)}
		}
		seenPaths[cfgPath] = true
		if err := writeYAMLValue(cfgPath, cfg); err != nil {
			return map[string]any{"ok": false, "error": fmt.Sprintf("写入设备 %q 的 YAML 失败: %v", name, err)}
		}
		written = append(written, cfgPath)
		ref := cfgPath
		if rel, err := filepath.Rel(baseDir, cfgPath); err == nil && !strings.HasPrefix(rel, "..") {
			ref = "./" + filepath.ToSlash(rel)
		}
		refs = append(refs, map[string]any{"name": name, "config": ref})
	}
	loggingDir := filepath.Join(baseDir, "logs")
	multi := map[string]any{
		"api": map[string]any{"address": "127.0.0.1:8765"},
		"logging": map[string]any{
			"level":     "info",
			"directory": loggingDir,
		},
		"sessions": refs,
	}
	if err := writeYAMLValue(path, multi); err != nil {
		return map[string]any{"ok": false, "error": fmt.Sprintf("写入 sessions YAML 失败: %v", err)}
	}
	return map[string]any{"ok": true, "path": path, "devices": written}
}

func sanitizeFilePart(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "device"
	}
	return out
}
