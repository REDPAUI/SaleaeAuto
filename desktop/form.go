//go:build darwin

package main

import (
	"github.com/energye/energy/v3/window"
	"github.com/energye/energy/v3/wv"
	"github.com/energye/lcl/lcl"
	"github.com/energye/lcl/types"
)

type TMainForm struct {
	window.TWindow
	Webview1 wv.IWebview
}

var MainForm TMainForm

func (m *TMainForm) FormCreate(sender lcl.IObject) {
	m.InternalBeforeFormCreate()
	m.SetCaption("Saleae 自动抓波控制器")
	m.SetPosition(types.PoDesigned)
	m.SetLeft(24)
	m.SetTop(24)
	m.SetWidth(1120)
	m.SetHeight(700)

	m.Webview1 = wv.NewWebview(m)
	m.Webview1.SetParent(m)
	m.Webview1.SetAlign(types.AlClient)
	m.Webview1.SetWindow(m)

	m.AddOnWindowClose(func(sender lcl.IObject, action *types.TCloseAction) {
		shutdownServices()
	})
	m.SetOnDestroy(func(sender lcl.IObject) {
		shutdownServices()
	})

	m.TWindow.FormCreate(sender)
}

func (m *TMainForm) OnShow(sender lcl.IObject) {
	m.Webview1.CreateBrowser()
}
