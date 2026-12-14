//go:build darwin

package main

import (
	"encoding/base64"
	"encoding/json"

	"github.com/energye/energy/v3/ipc"
)

// resultJSON 把结果编码为 base64 JSON 字符串再交给 Energy。
// Energy macOS 的 SendMessage 会把 JSON 直接拼进单引号 JS 字符串，
// 响应里的 \"、反斜杠会被吞掉，触发 Script error 且回调不返回；
// base64 只含安全字符，前端 ipcCall 解码后还原 JSON。
func resultJSON(ctx ipc.IContext, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		data = []byte(`{"ok":false,"error":"IPC 结果序列化失败"}`)
	}
	ctx.Result("__json_b64:" + base64.StdEncoding.EncodeToString(data))
}

func handleAPICall(ctx ipc.IContext) {
	call, err := parseAPICallData(ctx.Data())
	if err != nil {
		desktopLogf("IPC api 参数解析失败: %v data=%T", err, ctx.Data())
		resultJSON(ctx, apiReply{Error: err.Error()})
		return
	}
	resultJSON(ctx, proxyAPICall(call))
}

func handleServiceEnsure(ctx ipc.IContext) {
	resultJSON(ctx, serviceEnsureReply())
}

func handleAppInfo(ctx ipc.IContext) {
	resultJSON(ctx, appInfoReply())
}

func handlePickExecutable(ctx ipc.IContext) {
	resultJSON(ctx, pickExecutableReply())
}

func handleHeadlessEnsure(ctx ipc.IContext) {
	resultJSON(ctx, headlessEnsureFromData(ctx.Data()))
}

func handleHeadlessStop(ctx ipc.IContext) {
	resultJSON(ctx, stopHeadlessReply())
}

func handleConfigRead(ctx ipc.IContext) {
	req, err := configFileRequestFromData(ctx.Data())
	if err != nil {
		resultJSON(ctx, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	resultJSON(ctx, readConfigFileReply(req.Path, req.Mode))
}

func handleConfigWrite(ctx ipc.IContext) {
	req, err := configFileRequestFromData(ctx.Data())
	if err != nil {
		resultJSON(ctx, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	resultJSON(ctx, writeConfigFileReply(req))
}

func handleConfigDefault(ctx ipc.IContext) {
	req, _ := configFileRequestFromData(ctx.Data())
	resultJSON(ctx, map[string]any{"ok": true, "path": defaultConfigFilePath(req.Mode)})
}

func handlePickYAML(ctx ipc.IContext) {
	req, err := configFileRequestFromData(ctx.Data())
	if err != nil {
		resultJSON(ctx, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	resultJSON(ctx, pickYAMLFileReply(req.Path))
}

func handleMultiRead(ctx ipc.IContext) {
	raw, err := firstJSONArg(ctx.Data())
	if err != nil {
		resultJSON(ctx, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	var req multiReadRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		resultJSON(ctx, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	resultJSON(ctx, readMultiConfigReply(req.Path))
}

func handleMultiWrite(ctx ipc.IContext) {
	raw, err := firstJSONArg(ctx.Data())
	if err != nil {
		resultJSON(ctx, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	var req multiWriteRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		resultJSON(ctx, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	resultJSON(ctx, writeMultiConfigReply(req))
}

func handleLogWrite(ctx ipc.IContext) {
	raw, err := firstJSONArg(ctx.Data())
	if err != nil {
		return
	}
	var req logRequest
	if json.Unmarshal(raw, &req) != nil {
		return
	}
	handleLogRequest(req)
}

func handleServiceRestart(ctx ipc.IContext) {
	raw, err := firstJSONArg(ctx.Data())
	if err != nil {
		resultJSON(ctx, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	var req struct {
		Mode      string `json:"mode"`
		MultiPath string `json:"multi_path"`
		Force     bool   `json:"force"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		resultJSON(ctx, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	resultJSON(ctx, restartServiceReply(req.Mode, req.MultiPath, req.Force))
}
