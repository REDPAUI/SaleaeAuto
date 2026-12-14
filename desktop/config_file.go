package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// YAML 配置路径规则、模板读写与默认目录；不改变配置字段语义。

type configFileRequest struct {
	Path   string          `json:"path"`
	Mode   string          `json:"mode"`
	Config json.RawMessage `json:"config"`
}

func configFileName(mode string) string {
	switch mode {
	case "logic2_server":
		return "logic2_server.yaml"
	case "Headless_server":
		return "Headless_server.sessions.yaml"
	default:
		return "config.yaml"
	}
}

func defaultConfigFilePath(mode string) string {
	return filepath.Join(filepath.Dir(serviceDataDir()), configFileName(mode))
}

func expandUserPath(path string) string {
	path = strings.TrimSpace(path)
	if strings.HasPrefix(path, "~/") || path == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			if path == "~" {
				return home
			}
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

func resolveConfigPath(path, mode string) string {
	if strings.HasSuffix(path, string(os.PathSeparator)) || strings.HasSuffix(path, "/") || strings.HasSuffix(path, "\\") {
		return filepath.Join(path, configFileName(mode))
	}
	if st, err := os.Stat(path); err == nil && st.IsDir() {
		return filepath.Join(path, configFileName(mode))
	}
	return path
}

func readYAMLValue(path string) (any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var value any
	if err := yaml.Unmarshal(data, &value); err != nil {
		return nil, err
	}
	return value, nil
}

// yamlValueToJSON 将 YAML 解析结果转成 JSON 可传输的 map/slice 结构。
func yamlValueToJSON(value any) (any, error) {
	normalized, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var out any
	if err := json.Unmarshal(normalized, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func writeYAMLValue(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(value); err != nil {
		return err
	}
	_ = enc.Close()
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return err
	}
	_ = os.Remove(path)
	return os.Rename(tmp, path)
}

func readConfigFileReply(path, mode string) map[string]any {
	path = resolveConfigPath(expandUserPath(path), mode)
	if path == "" {
		return map[string]any{"ok": false, "error": "配置文件路径为空"}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return map[string]any{"ok": false, "error": fmt.Sprintf("读取配置文件失败: %v", err)}
	}
	var value any
	if err := yaml.Unmarshal(data, &value); err != nil {
		return map[string]any{"ok": false, "error": fmt.Sprintf("解析 YAML 失败: %v", err)}
	}
	config, err := yamlValueToJSON(value)
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}
	return map[string]any{"ok": true, "path": path, "config": config}
}

func writeConfigFileReply(req configFileRequest) map[string]any {
	path := resolveConfigPath(expandUserPath(req.Path), req.Mode)
	if path == "" {
		return map[string]any{"ok": false, "error": "配置文件路径为空"}
	}
	if len(req.Config) == 0 || string(req.Config) == "null" {
		return map[string]any{"ok": false, "error": "配置内容为空"}
	}
	var value any
	if err := json.Unmarshal(req.Config, &value); err != nil {
		return map[string]any{"ok": false, "error": "配置 JSON 无效: " + err.Error()}
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(value); err != nil {
		return map[string]any{"ok": false, "error": "生成 YAML 失败: " + err.Error()}
	}
	_ = enc.Close()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return map[string]any{"ok": false, "error": fmt.Sprintf("创建目录失败: %v", err)}
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return map[string]any{"ok": false, "error": fmt.Sprintf("写入配置失败: %v", err)}
	}
	_ = os.Remove(path)
	if err := os.Rename(tmp, path); err != nil {
		return map[string]any{"ok": false, "error": fmt.Sprintf("保存配置失败: %v", err)}
	}
	return map[string]any{"ok": true, "path": path}
}

func pickYAMLFileReply(initial string) map[string]any {
	path, err := pickYAMLPath(initial)
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}
	if path != "" && filepath.Ext(path) == "" {
		path += ".yaml"
	}
	return map[string]any{"ok": true, "path": path}
}

func firstJSONArg(data any) (json.RawMessage, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	var args []json.RawMessage
	if err := json.Unmarshal(raw, &args); err == nil && len(args) > 0 {
		return args[0], nil
	}
	return raw, nil
}

func configFileRequestFromData(data any) (configFileRequest, error) {
	raw, err := firstJSONArg(data)
	if err != nil {
		return configFileRequest{}, err
	}
	var req configFileRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return configFileRequest{}, fmt.Errorf("无法解析配置请求: %w", err)
	}
	return req, nil
}
