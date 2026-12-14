//go:build darwin

package main

import (
	"github.com/energye/energy/v3/application"
	"github.com/energye/energy/v3/ipc"
	"github.com/energye/energy/v3/wv"
	"github.com/energye/lcl/api/libname"
)

func main() {
	libname.LibName = prepareNativeLib()

	wvApp := wv.Init()
	wvApp.SetOptions(application.Options{
		DefaultURL: "app://saleae/index.html",
		Caption:    "Saleae 自动抓波控制器",
		Width:      1120,
		Height:     700,
		MinWidth:   880,
		MinHeight:  600,
	})
	wvApp.SetLocalLoad(application.LocalLoad{
		Scheme:     "app",
		Domain:     "saleae",
		ResRootDir: "web",
		FS:         webFS,
	})

	ipc.On("api", handleAPICall)
	ipc.On("service.ensure", handleServiceEnsure)
	ipc.On("app.info", handleAppInfo)
	ipc.On("pick.executable", handlePickExecutable)
	ipc.On("headless.ensure", handleHeadlessEnsure)
	ipc.On("headless.stop", handleHeadlessStop)
	ipc.On("config.read", handleConfigRead)
	ipc.On("config.write", handleConfigWrite)
	ipc.On("config.default", handleConfigDefault)
	ipc.On("pick.yaml", handlePickYAML)
	ipc.On("multi.read", handleMultiRead)
	ipc.On("multi.write", handleMultiWrite)
	ipc.On("service.restart", handleServiceRestart)
	ipc.On("log.write", handleLogWrite)

	ensureShellIntegration()
	if _, err := serviceBinaryPath(); err != nil {
		desktopLogf("准备运行时 CLI 失败: %v", err)
	}
	go func() {
		if err := ensureService(); err != nil {
			desktopLogf("ensureService 失败: %v", err)
		}
	}()
	wv.Run(&MainForm)
}
