//go:build darwin

package main

import (
	"encoding/json"

	"github.com/energye/energy/v3/ipc"
)

func handleAPICall(ctx ipc.IContext) {
	call, err := parseAPICallData(ctx.Data())
	if err != nil {
		ctx.Result(apiReply{Error: err.Error()})
		return
	}
	ctx.Result(proxyAPICall(call))
}

func handleServiceEnsure(ctx ipc.IContext) {
	ctx.Result(serviceEnsureReply())
}

func handleAppInfo(ctx ipc.IContext) {
	ctx.Result(appInfoReply())
}

func handlePickExecutable(ctx ipc.IContext) {
	ctx.Result(pickExecutableReply())
}

func handleHeadlessEnsure(ctx ipc.IContext) {
	ctx.Result(headlessEnsureFromData(ctx.Data()))
}

func handleHeadlessStop(ctx ipc.IContext) {
	ctx.Result(stopHeadlessReply())
}

func handleConfigRead(ctx ipc.IContext) {
	req, err := configFileRequestFromData(ctx.Data())
	if err != nil {
		ctx.Result(map[string]any{"ok": false, "error": err.Error()})
		return
	}
	ctx.Result(readConfigFileReply(req.Path, req.Mode))
}

func handleConfigWrite(ctx ipc.IContext) {
	req, err := configFileRequestFromData(ctx.Data())
	if err != nil {
		ctx.Result(map[string]any{"ok": false, "error": err.Error()})
		return
	}
	ctx.Result(writeConfigFileReply(req))
}

func handleConfigDefault(ctx ipc.IContext) {
	req, _ := configFileRequestFromData(ctx.Data())
	ctx.Result(map[string]any{"ok": true, "path": defaultConfigFilePath(req.Mode)})
}

func handlePickYAML(ctx ipc.IContext) {
	req, err := configFileRequestFromData(ctx.Data())
	if err != nil {
		ctx.Result(map[string]any{"ok": false, "error": err.Error()})
		return
	}
	ctx.Result(pickYAMLFileReply(req.Path))
}

func handleMultiRead(ctx ipc.IContext) {
	raw, err := firstJSONArg(ctx.Data())
	if err != nil {
		ctx.Result(map[string]any{"ok": false, "error": err.Error()})
		return
	}
	var req multiReadRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		ctx.Result(map[string]any{"ok": false, "error": err.Error()})
		return
	}
	ctx.Result(readMultiConfigReply(req.Path))
}

func handleMultiWrite(ctx ipc.IContext) {
	raw, err := firstJSONArg(ctx.Data())
	if err != nil {
		ctx.Result(map[string]any{"ok": false, "error": err.Error()})
		return
	}
	var req multiWriteRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		ctx.Result(map[string]any{"ok": false, "error": err.Error()})
		return
	}
	ctx.Result(writeMultiConfigReply(req))
}

func handleServiceRestart(ctx ipc.IContext) {
	raw, err := firstJSONArg(ctx.Data())
	if err != nil {
		ctx.Result(map[string]any{"ok": false, "error": err.Error()})
		return
	}
	var req struct {
		Mode      string `json:"mode"`
		MultiPath string `json:"multi_path"`
		Force     bool   `json:"force"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		ctx.Result(map[string]any{"ok": false, "error": err.Error()})
		return
	}
	ctx.Result(restartServiceReply(req.Mode, req.MultiPath, req.Force))
}
