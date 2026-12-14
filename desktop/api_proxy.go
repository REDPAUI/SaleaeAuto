package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"time"
)

// 桌面 IPC 到本机控制器 HTTP 的代理；限制路径前缀、回环来源和单次超时。

const appVersion = "0.2.23"

// headlessVersion 是配套的 Saleae logic_automation_server 版本。
const headlessVersion = "2.4.45-insider.1"

type apiCall struct {
	Method    string          `json:"method"`
	Path      string          `json:"path"`
	Body      json.RawMessage `json:"body"`
	TimeoutMS int             `json:"timeout_ms"`
}

type apiReply struct {
	OK     bool   `json:"ok"`
	Status int    `json:"status"`
	Data   any    `json:"data,omitempty"`
	Error  string `json:"error,omitempty"`
}

func parseAPICallData(data any) (apiCall, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return apiCall{}, fmt.Errorf("无法读取 IPC 参数: %w", err)
	}
	return parseAPICallRaw(raw)
}

func parseAPICallRaw(raw []byte) (apiCall, error) {
	var call apiCall
	if err := json.Unmarshal(raw, &call); err == nil && call.Path != "" {
		return call, nil
	}
	var list []json.RawMessage
	if err := json.Unmarshal(raw, &list); err == nil && len(list) > 0 {
		if err := json.Unmarshal(list[0], &call); err == nil && call.Path != "" {
			return call, nil
		}
	}
	return apiCall{}, fmt.Errorf("IPC 参数缺少 path")
}

func proxyAPICall(call apiCall) apiReply {
	call.Method = strings.ToUpper(strings.TrimSpace(call.Method))
	if call.Method == "" {
		call.Method = http.MethodGet
	}
	if !strings.HasPrefix(call.Path, "/api/v1/") {
		return apiReply{Error: "仅允许访问 /api/v1/ 接口"}
	}
	timeout := time.Duration(call.TimeoutMS) * time.Millisecond
	if timeout < time.Second {
		timeout = 15 * time.Second
	}
	if timeout > 3*time.Minute {
		timeout = 3 * time.Minute
	}
	cctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	var body io.Reader
	if len(call.Body) > 0 && string(call.Body) != "null" {
		body = bytes.NewReader(call.Body)
	}
	req, err := http.NewRequestWithContext(cctx, call.Method, serviceBaseURL()+call.Path, body)
	if err != nil {
		return apiReply{Error: err.Error()}
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := localHTTP.Do(req)
	if err != nil {
		desktopLogf("代理请求失败 %s %s: %v", call.Method, call.Path, err)
		return apiReply{Error: "请求控制器服务失败: " + err.Error()}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return apiReply{Error: "读取响应失败: " + err.Error()}
	}
	var parsed any
	if len(data) > 0 {
		_ = json.Unmarshal(data, &parsed)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(data))
		var eb struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(data, &eb) == nil && eb.Error.Message != "" {
			msg = eb.Error.Message
			if eb.Error.Code != "" {
				msg += "（" + eb.Error.Code + "）"
			}
		}
		if len(msg) > 500 {
			msg = msg[:500] + "…"
		}
		desktopLogf("代理请求返回错误 %s %s -> HTTP %d: %s", call.Method, call.Path, resp.StatusCode, msg)
		return apiReply{Status: resp.StatusCode, Error: msg}
	}
	return apiReply{OK: true, Status: resp.StatusCode, Data: parsed}
}

func serviceEnsureReply() map[string]any {
	err := ensureService()
	reply := map[string]any{"ok": err == nil, "base_url": serviceBaseURL()}
	if err != nil {
		reply["error"] = err.Error()
	}
	return reply
}

func appInfoReply() map[string]any {
	reply := map[string]any{
		"version":          appVersion,
		"headless_version": headlessVersion,
		"platform":         runtime.GOOS,
		"arch":             runtime.GOARCH,
		"base_url":         serviceBaseURL(),
		"service":          serviceHealthy(),
	}
	if path, err := serviceBinaryPath(); err == nil {
		reply["cli_path"] = path
	} else {
		reply["cli_error"] = err.Error()
	}
	return reply
}
