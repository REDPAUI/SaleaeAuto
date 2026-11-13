// Package gui implements the multi-page Unison desktop console. It is a thin
// client of the resident service over the local HTTP API, so the GUI and the
// built-in CLI operate on the same state machine.
package gui

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/richardwilkes/toolbox/v2/geom"
	"github.com/richardwilkes/unison"
	"github.com/richardwilkes/unison/enums/align"
	"github.com/richardwilkes/unison/enums/behavior"
	"github.com/richardwilkes/unison/enums/check"
	"github.com/richardwilkes/unison/enums/paintstyle"
	"github.com/richardwilkes/unison/enums/slant"
	"github.com/richardwilkes/unison/enums/spacing"
	"github.com/richardwilkes/unison/enums/thememode"
	"github.com/richardwilkes/unison/enums/weight"

	"github.com/w52bai/saleae-auto/capture-controller/internal/api"
	"github.com/w52bai/saleae-auto/capture-controller/internal/config"
	"github.com/w52bai/saleae-auto/capture-controller/internal/core"
	"github.com/w52bai/saleae-auto/capture-controller/internal/logging"
	"github.com/w52bai/saleae-auto/capture-controller/internal/saleae"
)

// Options configures the GUI.
type Options struct {
	Client     *api.Client
	ConfigPath string
	Config     config.Config
	Version    string
}

type appFonts struct {
	body  unison.Font
	bold  unison.Font
	small unison.Font
	tiny  unison.Font
	title unison.Font
	page  unison.Font
	card  unison.Font
	mono  unison.Font
}

type pageView struct {
	panel  unison.Paneler
	scroll *unison.ScrollPanel
}

// badgeView is a compact rounded status pill with a colored dot.
type badgeView struct {
	*unison.Panel
	label   *unison.Label
	dot     *unison.Panel
	accent  unison.Color
	textInk unison.Color
}

type app struct {
	opts   Options
	client *api.Client
	cfg    config.Config
	wnd    *unison.Window
	fonts  appFonts

	contentHost   *unison.Panel
	pages         map[string]*pageView
	navButtons    map[string]*unison.Button
	currentPage   string
	currentScroll *unison.ScrollPanel

	headerMode *badgeView

	// 设备连接页
	addressField     *unison.Field
	deviceField      *unison.Field
	connBadge        *badgeView
	appVerBadge      *badgeView
	apiVerBadge      *badgeView
	deviceModelLabel *unison.Label
	deviceCapsLabel  *unison.Label
	deviceIDLabel    *unison.Label
	deviceTablePanel *unison.Panel

	// 配置页设备提示（只读，设备管理在“设备连接”页）
	configDeviceLabel *unison.Label

	// 配置页：通道网格与名称
	digitalGridPanel *unison.Panel
	analogGridPanel  *unison.Panel
	digitalNameHost  *unison.Panel
	analogNameHost   *unison.Panel
	digitalCells     []*channelCell
	analogCells      []*channelCell

	// 采样率 / 阈值
	digitalRate *unison.Field
	analogRate  *unison.Field
	threshold   *unison.Field

	// 采集模式
	modeValue        string
	modeButtons      map[string]*unison.Button
	modeNote         *unison.Label
	modeExtra        *unison.Panel
	durationRow      *unison.Panel
	durationField    *unison.Field
	triggerSection   *unison.Panel
	triggerType      *unison.Field
	triggerChan      *unison.Field
	triggerPulseHost *unison.Panel
	pulseRow         *unison.Panel
	afterTrigger     *unison.Field
	minPulse         *unison.Field
	maxPulse         *unison.Field

	// 裁剪 / 毛刺过滤 / 内存缓冲
	trimLabel     *unison.Label
	trimToggle    *unison.Button
	trimValueHost *unison.Panel
	trimField     *unison.Field
	glitchToggle  *unison.Button
	glitchHost    *unison.Panel
	glitchField   *unison.Field
	glitchUnit    *unison.Field
	bufferMB      uint32
	bufferField   *unison.Field

	errorHost *unison.Panel
	errorText string

	// 保存设置页
	outDirField   *unison.Field
	filenameField *unison.Field
	autoSave      *unison.CheckBox
	overwrite     *unison.CheckBox
	previewField  *unison.Field
	pathField     *unison.Field

	// 运行日志
	logContent    *unison.Panel
	logScroll     *unison.ScrollPanel
	logLines      []string
	logText       string
	logMu         sync.Mutex
	logSeq        atomic.Uint64
	autoScrollLog *unison.CheckBox

	// 关于 / 校准
	calibrationResult *unison.Field

	// 底部状态栏
	stateBadge   *badgeView
	taskValue    *unison.Label
	elapsedValue *unison.Label
	saveValue    *unison.Label
	actionBtn    *unison.Button
	lastState    core.State

	// 页脚
	footerService *unison.Label
	footerMode    *unison.Label

	devices   []saleae.Device
	deviceSig string

	updatingUI bool
	busy       bool
	offline    bool
	localError bool
	polling    atomic.Bool
	fetching   atomic.Bool
}

var (
	// Logic 2 style dark palette.
	inkPageBg     = unison.RGB(24, 24, 24)
	inkSidebar    = unison.RGB(30, 30, 30)
	inkHeader     = unison.RGB(26, 26, 26)
	inkFooterBg   = unison.RGB(20, 20, 20)
	inkCard       = unison.RGB(36, 36, 36)
	inkCardAlt    = unison.RGB(44, 44, 44)
	inkBorder     = unison.RGB(60, 60, 60)
	inkTableHead  = unison.RGB(42, 42, 42)
	inkText       = unison.RGB(232, 232, 232)
	inkMuted      = unison.RGB(150, 150, 150)
	inkFaint      = unison.RGB(112, 112, 112)
	inkAccent     = unison.RGB(64, 132, 255)
	inkAccentSoft = unison.RGB(38, 54, 82)
	inkGreen      = unison.RGB(46, 160, 94)
	inkGreenSoft  = unison.RGB(31, 64, 45)
	inkOrange     = unison.RGB(214, 138, 46)
	inkOrangeSoft = unison.RGB(68, 48, 24)
	inkRed        = unison.RGB(214, 80, 70)
	inkRedSoft    = unison.RGB(70, 34, 32)
	inkWhite      = unison.White
	inkCellText   = unison.RGB(26, 26, 26)
	inkNavActive  = unison.RGB(48, 58, 72)
)

// Logic 2's per-channel colors, repeated for channels 8-15.
var channelPalette = []unison.Color{
	unison.RGB(208, 208, 208),
	unison.RGB(217, 160, 122),
	unison.RGB(224, 108, 117),
	unison.RGB(229, 160, 74),
	unison.RGB(229, 209, 92),
	unison.RGB(111, 191, 115),
	unison.RGB(90, 162, 224),
	unison.RGB(176, 139, 224),
	unison.RGB(160, 166, 172),
	unison.RGB(176, 137, 104),
	unison.RGB(217, 122, 134),
	unison.RGB(217, 164, 91),
	unison.RGB(212, 196, 106),
	unison.RGB(121, 184, 138),
	unison.RGB(111, 159, 216),
	unison.RGB(157, 142, 214),
}

func channelColor(index int) unison.Color {
	if len(channelPalette) == 0 {
		return inkMuted
	}
	return channelPalette[index%len(channelPalette)]
}

var navIcons = map[string]string{
	"device":     "◉",
	"config":     "≡",
	"automation": "↔",
	"log":        "▤",
	"about":      "ⓘ",
}

// Run starts the Unison event loop. It never returns.
func Run(opts Options) {
	unison.Start(unison.StartupFinishedCallback(func() {
		unison.SetThemeMode(thememode.Dark)
		unison.SetFocusForReading(true)
		fonts := setupFonts()
		a := &app{
			opts:       opts,
			client:     opts.Client,
			cfg:        opts.Config,
			fonts:      fonts,
			pages:      make(map[string]*pageView),
			navButtons: make(map[string]*unison.Button),
		}
		a.cfg.Normalize()
		if err := a.buildWindow(); err != nil {
			unison.ErrorDialogWithError("界面初始化失败", err)
			return
		}
		a.applyConfigToWidgets()
		a.rebuildChannels()
		a.startPolling()
		a.contentHost.SetFocusable(true)
		unison.InvokeTaskAfter(func() { a.wnd.SetFocus(a.contentHost) }, 80*time.Millisecond)
		// 首帧布局完成后把当前页固定在顶部。
		unison.InvokeTaskAfter(func() { a.restorePage(0, 0) }, 400*time.Millisecond)
		unison.InvokeTaskAfter(func() { a.restorePage(0, 0) }, 1200*time.Millisecond)
	}))
}

func setupFonts() appFonts {
	family := chooseCJKFamily()
	var fonts appFonts
	regular := unison.MatchFontFace(family, weight.Regular, spacing.Standard, slant.Upright)
	bold := unison.MatchFontFace(family, weight.Bold, spacing.Standard, slant.Upright)
	monoFace := unison.MatchFontFace("Consolas", weight.Regular, spacing.Standard, slant.Upright)
	if monoFace == nil {
		monoFace = regular
	}
	if regular != nil && bold != nil {
		fonts.body = regular.Font(10)
		fonts.bold = bold.Font(10)
		fonts.small = regular.Font(9)
		fonts.tiny = regular.Font(8)
		fonts.title = bold.Font(18)
		fonts.page = bold.Font(15)
		fonts.card = bold.Font(12)
		fonts.mono = monoFace.Font(9)
		unison.LabelFont.Font = fonts.body
		unison.FieldFont.Font = fonts.body
		unison.SystemFont.Font = fonts.body
		unison.EmphasizedSystemFont.Font = fonts.bold
		unison.ThemeChanged()
	}
	return fonts
}

func chooseCJKFamily() string {
	candidates := []string{"Microsoft YaHei", "Microsoft YaHei UI", "SimHei", "PingFang SC", "Noto Sans CJK SC", "Source Han Sans SC"}
	families := unison.FontFamilies()
	for _, want := range candidates {
		for _, have := range families {
			if strings.EqualFold(have, want) {
				return have
			}
		}
	}
	switch runtime.GOOS {
	case "darwin":
		return "PingFang SC"
	case "windows":
		return "Microsoft YaHei"
	default:
		return "Noto Sans CJK SC"
	}
}

func (a *app) buildWindow() error {
	wnd, err := unison.NewWindow("Capture Controller - Saleae 自动抓波控制器")
	if err != nil {
		return err
	}
	a.wnd = wnd
	wnd.MinMaxContentSizeCallback = func() (geom.Size, geom.Size) {
		return geom.NewSize(1320, 720), geom.NewSize(10000, 10000)
	}

	root := wnd.Content()
	root.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 0})
	root.AddChild(a.buildHeader())

	main := unison.NewPanel()
	main.SetLayout(&unison.FlexLayout{Columns: 2, HSpacing: 0, VSpacing: 0})
	main.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, VAlign: align.Fill, HGrab: true, VGrab: true})
	main.AddChild(a.buildSidebar())
	a.contentHost = unison.NewPanel()
	a.contentHost.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 0})
	a.contentHost.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, VAlign: align.Fill, HGrab: true, VGrab: true})
	main.AddChild(a.contentHost)
	root.AddChild(main)

	a.buildPages()
	root.AddChild(a.buildStatusBar())
	root.AddChild(a.buildFooter())

	a.showPage("config")

	frame := geom.NewRect(0, 0, 1400, 900)
	if d := unison.PrimaryDisplay(); d != nil {
		scale := d.Scale.X
		if scale <= 0 {
			scale = 1
		}
		usableW := d.Usable.Width / scale
		usableH := d.Usable.Height / scale
		if frame.Width > usableW-40 {
			frame.Width = usableW - 40
		}
		if frame.Height > usableH-40 {
			frame.Height = usableH - 40
		}
		frame.X = d.Usable.X/scale + (usableW-frame.Width)/2
		frame.Y = d.Usable.Y/scale + (usableH-frame.Height)/2
	}
	wnd.SetFrameRect(frame)
	wnd.WillCloseCallback = func() { a.polling.Store(false) }
	wnd.ToFront()
	return nil
}

// --- 顶部品牌栏 ---

func (a *app) buildHeader() *unison.Panel {
	p := unison.NewPanel()
	p.SetLayout(&unison.FlexLayout{Columns: 3, HSpacing: 16, VSpacing: 0})
	p.SetBorder(unison.NewEmptyBorder(geom.Insets{Top: 9, Left: 18, Bottom: 9, Right: 18}))
	p.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(0, 56), SizeHint: geom.NewSize(0, 56), HAlign: align.Fill, HGrab: true})
	p.DrawCallback = func(gc *unison.Canvas, r geom.Rect) {
		gc.DrawRect(r, inkHeader.Paint(gc, r, paintstyle.Fill))
		gc.DrawRect(geom.NewRect(r.X, r.Bottom()-1, r.Width, 1), inkBorder.Paint(gc, r, paintstyle.Fill))
	}

	brand := unison.NewPanel()
	brand.SetLayout(&unison.FlexLayout{Columns: 2, HSpacing: 11, VSpacing: 0})
	brand.SetLayoutData(&unison.FlexLayoutData{VAlign: align.Middle})
	brand.AddChild(a.waveTile(30))
	text := unison.NewPanel()
	text.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 1})
	text.SetLayoutData(&unison.FlexLayoutData{VAlign: align.Middle})
	text.AddChild(a.newLabel("Saleae 自动抓波控制器", a.fonts.card, inkText))
	text.AddChild(a.newLabel("Logic 2 Automation API · v"+a.opts.Version, a.fonts.tiny, inkMuted))
	brand.AddChild(text)
	p.AddChild(brand)

	spacer := unison.NewPanel()
	spacer.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	p.AddChild(spacer)

	right := unison.NewPanel()
	right.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 0})
	right.SetLayoutData(&unison.FlexLayoutData{HAlign: align.End, VAlign: align.Middle})
	a.headerMode = a.badge("Demo 模式", inkGreen, inkText)
	a.headerMode.SetLayoutData(&unison.FlexLayoutData{VAlign: align.Middle})
	right.AddChild(a.headerMode)
	p.AddChild(right)
	return p
}

// waveTile draws a rounded accent tile with a small waveform.
func (a *app) waveTile(size float32) *unison.Panel {
	p := unison.NewPanel()
	p.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(size, size), VAlign: align.Middle})
	p.DrawCallback = func(gc *unison.Canvas, r geom.Rect) {
		gc.DrawRoundedRect(r, geom.NewUniformSize(size*0.22), inkAccent.Paint(gc, r, paintstyle.Fill))
		heights := []float32{0.28, 0.52, 0.74, 0.46, 0.26}
		barW := r.Width * 0.075
		gap := r.Width * 0.075
		total := float32(len(heights))*barW + float32(len(heights)-1)*gap
		x := r.X + (r.Width-total)/2
		for _, h := range heights {
			bh := r.Height * h
			bar := geom.NewRect(x, r.Y+(r.Height-bh)/2, barW, bh)
			gc.DrawRoundedRect(bar, geom.NewUniformSize(barW/2), inkWhite.Paint(gc, r, paintstyle.Fill))
			x += barW + gap
		}
	}
	return p
}

// --- 左侧导航 ---

func (a *app) buildSidebar() *unison.Panel {
	sidebar := unison.NewPanel()
	sidebar.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 3})
	sidebar.SetBorder(unison.NewEmptyBorder(geom.Insets{Top: 14, Left: 10, Bottom: 12, Right: 10}))
	sidebar.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(188, 0), SizeHint: geom.NewSize(188, 0), VAlign: align.Fill, VGrab: true})
	sidebar.DrawCallback = func(gc *unison.Canvas, r geom.Rect) {
		gc.DrawRect(r, inkSidebar.Paint(gc, r, paintstyle.Fill))
		gc.DrawRect(geom.NewRect(r.Right()-1, r.Y, 1, r.Height), inkBorder.Paint(gc, r, paintstyle.Fill))
	}

	items := []struct {
		key, title string
	}{
		{"device", "设备连接"},
		{"config", "配置"},
		{"automation", "自动化接口"},
		{"log", "运行日志"},
		{"about", "关于"},
	}
	for _, item := range items {
		key := item.key
		b := unison.NewButton()
		if a.fonts.body != nil {
			b.Font = a.fonts.body
		}
		b.HAlign = align.Start
		b.HMargin = 12
		b.VMargin = 5
		b.CornerRadius = geom.NewUniformSize(6)
		b.SetTitle(navIcons[key] + "   " + item.title)
		b.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(0, 38), HAlign: align.Fill, HGrab: true})
		b.SetFocusable(false)
		b.ClickCallback = func() { a.showPage(key) }
		a.navButtons[key] = b
		sidebar.AddChild(b)
	}

	filler := unison.NewPanel()
	filler.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, VAlign: align.Fill, HGrab: true, VGrab: true})
	sidebar.AddChild(filler)
	sidebar.AddChild(a.newLabel("Automation API 1.0.0", a.fonts.tiny, inkFaint))
	return sidebar
}

func (a *app) showPage(key string) {
	view, ok := a.pages[key]
	if !ok || a.currentPage == key {
		return
	}
	if current, exists := a.pages[a.currentPage]; exists {
		a.contentHost.RemoveChild(current.panel)
	}
	a.contentHost.AddChild(view.panel)
	a.currentPage = key
	a.currentScroll = view.scroll
	a.updateNavStyles()
	a.contentHost.MarkForLayoutAndRedraw()
}

func (a *app) updateNavStyles() {
	for key, b := range a.navButtons {
		if key == a.currentPage {
			b.BackgroundInk = inkNavActive
			b.OnBackgroundInk = inkWhite
			b.EdgeInk = inkNavActive
		} else {
			b.BackgroundInk = inkSidebar
			b.OnBackgroundInk = inkMuted
			b.EdgeInk = inkSidebar
		}
		b.MarkForLayoutAndRedraw()
	}
}

// --- 页面框架 ---

func (a *app) addScrollPage(key, title, subtitle string, body *unison.Panel) {
	content := unison.NewPanel()
	content.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 14})
	content.SetBorder(unison.NewEmptyBorder(geom.Insets{Top: 18, Left: 22, Bottom: 22, Right: 46}))
	content.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	content.DrawCallback = func(gc *unison.Canvas, r geom.Rect) {
		gc.DrawRect(r, inkPageBg.Paint(gc, r, paintstyle.Fill))
	}
	content.AddChild(a.pageHeader(title, subtitle))
	content.AddChild(body)

	scroll := unison.NewScrollPanel()
	scroll.BackgroundInk = inkPageBg
	styleScrollPanel(scroll)
	scroll.SetContent(content, behavior.Follow, behavior.Unmodified)
	scroll.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, VAlign: align.Fill, HGrab: true, VGrab: true})
	a.pages[key] = &pageView{panel: scroll, scroll: scroll}
}

func (a *app) addPlainPage(key, title, subtitle string, body *unison.Panel) {
	page := unison.NewPanel()
	page.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 12})
	page.SetBorder(unison.NewEmptyBorder(geom.Insets{Top: 18, Left: 22, Bottom: 18, Right: 46}))
	page.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, VAlign: align.Fill, HGrab: true, VGrab: true})
	page.DrawCallback = func(gc *unison.Canvas, r geom.Rect) {
		gc.DrawRect(r, inkPageBg.Paint(gc, r, paintstyle.Fill))
	}
	page.AddChild(a.pageHeader(title, subtitle))
	page.AddChild(body)
	a.pages[key] = &pageView{panel: page, scroll: nil}
}

func styleScrollPanel(scroll *unison.ScrollPanel) {
	for _, horizontal := range []bool{false, true} {
		bar := scroll.Bar(horizontal)
		if bar == nil {
			continue
		}
		bar.ThumbInk = inkBorder
		bar.EdgeInk = inkPageBg
		bar.MinimumThickness = 8
		bar.ThumbIndent = 2
		bar.MarkForLayoutAndRedraw()
	}
}

func (a *app) pageHeader(title, subtitle string) *unison.Panel {
	p := unison.NewPanel()
	p.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 3})
	p.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	p.AddChild(a.newLabel(title, a.fonts.page, inkText))
	p.AddChild(a.newLabel(subtitle, a.fonts.small, inkMuted))
	return p
}

// card builds a white rounded card and returns its body.
func (a *app) card(title string, actions ...unison.Paneler) (*unison.Panel, *unison.Panel) {
	card := unison.NewPanel()
	card.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 10})
	card.SetBorder(unison.NewCompoundBorder(
		unison.NewEmptyBorder(geom.Insets{Top: 14, Left: 16, Bottom: 16, Right: 16}),
		unison.NewLineBorder(inkBorder, geom.NewUniformSize(8), geom.NewUniformInsets(1), false),
	))
	card.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true, VAlign: align.Start})
	card.DrawCallback = func(gc *unison.Canvas, r geom.Rect) {
		gc.DrawRoundedRect(r, geom.NewUniformSize(8), inkCard.Paint(gc, r, paintstyle.Fill))
	}

	cols := 1
	if len(actions) > 0 {
		cols += 1 + len(actions)
	}
	head := unison.NewPanel()
	head.SetLayout(&unison.FlexLayout{Columns: cols, HSpacing: 8, VSpacing: 0})
	head.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	head.AddChild(a.newLabel(title, a.fonts.card, inkText))
	if len(actions) > 0 {
		spacer := unison.NewPanel()
		spacer.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
		head.AddChild(spacer)
		for _, action := range actions {
			head.AddChild(action)
		}
	}
	card.AddChild(head)

	body := unison.NewPanel()
	body.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 8})
	body.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	card.AddChild(body)
	return card, body
}

// --- 底部状态栏 ---

func (a *app) buildStatusBar() *unison.Panel {
	bar := unison.NewPanel()
	bar.SetLayout(&unison.FlexLayout{Columns: 10, HSpacing: 12, VSpacing: 0})
	bar.SetBorder(unison.NewEmptyBorder(geom.Insets{Top: 7, Left: 18, Bottom: 7, Right: 18}))
	bar.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(0, 48), SizeHint: geom.NewSize(0, 48), HAlign: align.Fill, HGrab: true})
	bar.DrawCallback = func(gc *unison.Canvas, r geom.Rect) {
		gc.DrawRect(r, inkSidebar.Paint(gc, r, paintstyle.Fill))
		gc.DrawRect(geom.NewRect(r.X, r.Y, r.Width, 1), inkBorder.Paint(gc, r, paintstyle.Fill))
	}

	a.stateBadge = a.badge("未连接", inkMuted, inkText)
	a.stateBadge.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(76, 24), VAlign: align.Middle})
	a.taskValue = a.newLabel("-", a.fonts.body, inkText)
	a.elapsedValue = a.newLabel("00:00:00", a.fonts.body, inkText)
	a.saveValue = a.newLabel("-", a.fonts.body, inkText)
	a.taskValue.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(200, 26), VAlign: align.Middle})
	a.elapsedValue.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(96, 26), VAlign: align.Middle})
	a.saveValue.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(120, 26), VAlign: align.Middle})

	a.actionBtn = a.newButton("开始采集", inkGreen, inkWhite, func() { a.doPrimaryAction() })
	a.actionBtn.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(140, 34), VAlign: align.Middle})

	bar.AddChild(a.statusCaption("当前状态"))
	bar.AddChild(a.stateBadge)
	bar.AddChild(a.statusSeparator())
	bar.AddChild(a.taskGroup())
	bar.AddChild(a.statusSeparator())
	bar.AddChild(a.elapsedGroup())
	bar.AddChild(a.statusSeparator())
	bar.AddChild(a.saveGroup())
	gap := unison.NewPanel()
	gap.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	bar.AddChild(gap)
	bar.AddChild(a.actionBtn)
	return bar
}

func (a *app) statusCaption(text string) *unison.Label {
	return a.newLabel(text+":", a.fonts.small, inkMuted)
}

func (a *app) statusSeparator() *unison.Panel {
	p := unison.NewPanel()
	p.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(1, 22), VAlign: align.Middle})
	p.DrawCallback = func(gc *unison.Canvas, r geom.Rect) {
		gc.DrawRect(geom.NewRect(r.X, r.Y+3, 1, r.Height-6), inkBorder.Paint(gc, r, paintstyle.Fill))
	}
	return p
}

func (a *app) taskGroup() *unison.Panel {
	p := unison.NewPanel()
	p.SetLayout(&unison.FlexLayout{Columns: 2, HSpacing: 6, VSpacing: 0})
	p.AddChild(a.statusCaption("采集任务 ID"))
	p.AddChild(a.taskValue)
	return p
}

func (a *app) elapsedGroup() *unison.Panel {
	p := unison.NewPanel()
	p.SetLayout(&unison.FlexLayout{Columns: 2, HSpacing: 6, VSpacing: 0})
	p.AddChild(a.statusCaption("已运行时长"))
	p.AddChild(a.elapsedValue)
	return p
}

func (a *app) saveGroup() *unison.Panel {
	p := unison.NewPanel()
	p.SetLayout(&unison.FlexLayout{Columns: 2, HSpacing: 6, VSpacing: 0})
	p.AddChild(a.statusCaption("保存"))
	p.AddChild(a.saveValue)
	return p
}

// --- 页脚 ---

func (a *app) buildFooter() *unison.Panel {
	p := unison.NewPanel()
	p.SetLayout(&unison.FlexLayout{Columns: 7, HSpacing: 10, VSpacing: 0})
	p.SetBorder(unison.NewEmptyBorder(geom.Insets{Top: 3, Left: 18, Bottom: 3, Right: 18}))
	p.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(0, 24), SizeHint: geom.NewSize(0, 24), HAlign: align.Fill, HGrab: true})
	p.DrawCallback = func(gc *unison.Canvas, r geom.Rect) {
		gc.DrawRect(r, inkFooterBg.Paint(gc, r, paintstyle.Fill))
		gc.DrawRect(geom.NewRect(r.X, r.Y, r.Width, 1), inkBorder.Paint(gc, r, paintstyle.Fill))
	}
	a.footerService = a.newLabel("● 服务运行中", a.fonts.tiny, inkGreen)
	a.footerMode = a.newLabel("Demo 模式", a.fonts.tiny, inkMuted)
	cfgName := filepath.Base(a.opts.ConfigPath)
	if cfgName == "." || cfgName == "" {
		cfgName = "-"
	}
	configLabel := a.newLabel("配置文件: "+cfgName, a.fonts.tiny, inkMuted)
	configLabel.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(360, 18), VAlign: align.Middle})
	runtimeLabel := a.newLabel(fmt.Sprintf("Go %s  |  Unison  |  gRPC (Saleae Automation API 1.0.0)", strings.TrimPrefix(runtime.Version(), "go")), a.fonts.tiny, inkMuted)
	runtimeLabel.SetLayoutData(&unison.FlexLayoutData{HAlign: align.End})
	spacer := unison.NewPanel()
	spacer.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})

	p.AddChild(a.footerService)
	p.AddChild(a.footerSeparator())
	p.AddChild(a.footerMode)
	p.AddChild(a.footerSeparator())
	p.AddChild(configLabel)
	p.AddChild(spacer)
	p.AddChild(runtimeLabel)
	return p
}

func (a *app) footerSeparator() *unison.Label {
	return a.newLabel("|", a.fonts.tiny, inkBorder)
}

// --- 通用控件 ---

func (a *app) newLabel(text string, font unison.Font, ink unison.Ink) *unison.Label {
	l := unison.NewLabel()
	if font != nil {
		l.Font = font
	}
	l.OnBackgroundInk = ink
	l.SetTitle(text)
	return l
}

func (a *app) setLabelText(l *unison.Label, text string) {
	if l == nil {
		return
	}
	if l.Text == nil || l.Text.String() != text {
		l.SetTitle(text)
		l.MarkForLayoutAndRedraw()
		if p := l.Parent(); p != nil {
			p.MarkForLayoutAndRedraw()
		}
	}
}

func tint(base, accent unison.Color, amount float32) unison.Color {
	blend := func(b, a int) int {
		return int(float32(b)*(1-amount) + float32(a)*amount + 0.5)
	}
	return unison.RGB(
		blend(base.Red(), accent.Red()),
		blend(base.Green(), accent.Green()),
		blend(base.Blue(), accent.Blue()),
	)
}

func (a *app) badge(text string, accent, textInk unison.Color) *badgeView {
	b := &badgeView{
		Panel:   unison.NewPanel(),
		accent:  accent,
		textInk: textInk,
	}
	b.Panel.SetLayout(&unison.FlexLayout{Columns: 2, HSpacing: 5, VSpacing: 0})
	b.Panel.SetBorder(unison.NewEmptyBorder(geom.Insets{Top: 4, Left: 9, Bottom: 4, Right: 11}))
	b.Panel.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(0, 24), VAlign: align.Middle})
	b.Panel.DrawCallback = func(gc *unison.Canvas, r geom.Rect) {
		fill := tint(inkCardAlt, b.accent, 0.18)
		edge := tint(inkCardAlt, b.accent, 0.55)
		unison.DrawRoundedRectBase(gc, r, geom.NewUniformSize(10), 1, fill, edge)
	}

	b.dot = unison.NewPanel()
	b.dot.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(6, 6), VAlign: align.Middle})
	b.dot.DrawCallback = func(gc *unison.Canvas, r geom.Rect) {
		d := min(r.Width, r.Height)
		center := geom.NewPoint(r.X+r.Width/2, r.Y+r.Height/2)
		gc.DrawCircle(center, d/2, b.accent.Paint(gc, r, paintstyle.Fill))
	}

	b.label = a.newLabel(text, a.fonts.small, textInk)
	b.label.SetLayoutData(&unison.FlexLayoutData{VAlign: align.Middle})
	b.Panel.AddChild(b.dot)
	b.Panel.AddChild(b.label)
	return b
}

func (a *app) setBadge(b *badgeView, text string, accent, textInk unison.Color) {
	if b == nil {
		return
	}
	changed := b.label.Text == nil || b.label.Text.String() != text
	if changed {
		b.label.SetTitle(text)
	}
	b.accent = accent
	b.textInk = textInk
	b.label.OnBackgroundInk = textInk
	b.label.MarkForRedraw()
	b.dot.MarkForRedraw()
	b.MarkForRedraw()
	if changed {
		b.MarkForLayoutRecursivelyUpward()
	}
}

func (a *app) newField(text, watermark string) *unison.Field {
	f := unison.NewField()
	if a.fonts.body != nil {
		f.Font = a.fonts.body
	}
	f.Watermark = watermark
	f.SetMinimumTextWidthUsing("0000000000000000000000")
	f.SetLayoutData(&unison.FlexLayoutData{
		MinSize: geom.NewSize(150, 26), HAlign: align.Fill, HGrab: true, VAlign: align.Middle,
	})
	f.SetText(text)
	return f
}

func (a *app) readOnlyField(text string) *unison.Field {
	f := unison.NewField()
	if a.fonts.body != nil {
		f.Font = a.fonts.body
	}
	f.SetText(text)
	f.SetEnabled(false)
	f.SetLayoutData(&unison.FlexLayoutData{
		MinSize: geom.NewSize(200, 26), HAlign: align.Fill, HGrab: true, VAlign: align.Middle,
	})
	return f
}

func (a *app) readOnlyTextBox(text string, lines int) *unison.Field {
	f := unison.NewMultiLineField()
	if a.fonts.mono != nil {
		f.Font = a.fonts.mono
	} else if a.fonts.small != nil {
		f.Font = a.fonts.small
	}
	f.SetWrap(true)
	f.SetText(text)
	f.SetEnabled(false)
	f.SetBorder(unison.NewEmptyBorder(geom.Insets{Top: 4, Left: 6, Bottom: 4, Right: 6}))
	f.BackgroundInk = inkCardAlt
	f.OnBackgroundInk = inkText
	height := float32(18*lines + 8)
	f.SetLayoutData(&unison.FlexLayoutData{
		MinSize: geom.NewSize(0, height), SizeHint: geom.NewSize(0, height),
		HAlign: align.Fill, HGrab: true,
	})
	return f
}

func (a *app) noteField(text string, lines int) *unison.Field {
	f := unison.NewMultiLineField()
	if a.fonts.small != nil {
		f.Font = a.fonts.small
	}
	f.SetWrap(true)
	f.SetText(text)
	f.SetEnabled(false)
	f.SetBorder(unison.NewEmptyBorder(geom.Insets{Top: 4, Left: 6, Bottom: 4, Right: 6}))
	f.BackgroundInk = inkCardAlt
	f.OnBackgroundInk = inkMuted
	height := float32(20*lines + 10)
	f.SetLayoutData(&unison.FlexLayoutData{
		MinSize: geom.NewSize(0, height), SizeHint: geom.NewSize(0, height),
		HAlign: align.Fill, HGrab: true,
	})
	return f
}

func (a *app) codeBlock(text string) *unison.Panel {
	p := unison.NewPanel()
	p.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 2})
	p.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	for _, line := range strings.Split(text, "\n") {
		if line == "" {
			line = " "
		}
		p.AddChild(a.newLabel(line, a.fonts.mono, inkText))
	}
	return p
}

func (a *app) newButton(title string, bg, fg unison.Color, click func()) *unison.Button {
	b := unison.NewButton()
	if a.fonts.body != nil {
		b.Font = a.fonts.body
	}
	b.BackgroundInk = bg
	b.OnBackgroundInk = fg
	b.EdgeInk = bg
	b.CornerRadius = geom.NewUniformSize(6)
	b.SetTitle(title)
	b.ClickCallback = click
	return b
}

func (a *app) smallButton(title string, click func()) *unison.Button {
	b := a.newButton(title, inkCard, inkText, click)
	b.EdgeInk = inkBorder
	if a.fonts.small != nil {
		b.Font = a.fonts.small
	}
	b.SetTitle(title)
	b.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(80, 26), VAlign: align.Middle})
	return b
}

func (a *app) growLabel(l *unison.Label) *unison.Label {
	l.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true, VAlign: align.Middle})
	return l
}

func (a *app) formRow(label string, controls ...unison.Paneler) *unison.Panel {
	p := unison.NewPanel()
	p.SetLayout(&unison.FlexLayout{Columns: 1 + len(controls), HSpacing: 8, VSpacing: 0})
	p.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	lbl := a.newLabel(label, a.fonts.body, inkText)
	lbl.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(112, 26), VAlign: align.Middle})
	p.AddChild(lbl)
	for _, c := range controls {
		p.AddChild(c)
	}
	return p
}

func (a *app) sectionBody() *unison.Panel {
	p := unison.NewPanel()
	p.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 8})
	p.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	return p
}

func (a *app) clearRows(panel *unison.Panel) {
	if panel == nil {
		return
	}
	for len(panel.Children()) > 0 {
		children := panel.Children()
		panel.RemoveChild(children[len(children)-1])
	}
}

func (a *app) rateField(value uint32, options func() []uint32) *unison.Field {
	f := a.newField(formatRate(value), "")
	f.InstallDropdown(func() []string {
		rates := options()
		out := make([]string, len(rates))
		for i, r := range rates {
			out[i] = formatRate(r)
		}
		return out
	})
	f.SetMinimumTextWidthUsing("000.0000 MS/s")
	return f
}

func (a *app) choiceField(initial string, options []string) *unison.Field {
	f := a.newField(initial, "")
	f.InstallDropdown(func() []string { return options })
	return f
}

func (a *app) choiceFieldFunc(initial string, options func() []string) *unison.Field {
	f := a.newField(initial, "")
	f.InstallDropdown(options)
	return f
}

func (a *app) divider() *unison.Panel {
	p := unison.NewPanel()
	p.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(0, 9), HAlign: align.Fill, HGrab: true})
	p.DrawCallback = func(gc *unison.Canvas, r geom.Rect) {
		y := r.Y + r.Height/2
		gc.DrawRect(geom.NewRect(r.X, y, r.Width, 1), inkBorder.Paint(gc, r, paintstyle.Fill))
	}
	return p
}

// --- 状态与滚动 ---

func (a *app) pagePosition() (float32, float32) {
	if a.currentScroll == nil {
		return 0, 0
	}
	return a.currentScroll.Position()
}

func (a *app) restorePage(h, v float32) {
	if a.currentScroll != nil {
		a.currentScroll.SetPosition(h, v)
	}
}

func (a *app) setFieldTextSilent(f *unison.Field, text string) {
	if f == nil || f.Text() == text {
		return
	}
	h, v := a.pagePosition()
	a.updatingUI = true
	f.SetText(text)
	if !f.Enabled() {
		f.SetSelection(0, 0)
	}
	a.updatingUI = false
	a.restorePage(h, v)
}

func (a *app) setFieldText(f *unison.Field, text string) {
	a.setFieldTextSilent(f, text)
}

// --- 日志 ---

func (a *app) localLog(level, message string) {
	a.appendLogLines([]string{fmt.Sprintf("%s %-5s %s", time.Now().Format("15:04:05.000"), level, message)})
}

func (a *app) appendLogs(entries []logging.Entry) {
	if len(entries) == 0 {
		return
	}
	lines := make([]string, 0, len(entries))
	for _, e := range entries {
		stamp := e.Time
		if len(stamp) >= 23 {
			stamp = stamp[11:]
		}
		lines = append(lines, fmt.Sprintf("%s %-5s %s", stamp, e.Level, e.Message))
	}
	a.appendLogLines(lines)
}

func (a *app) appendLogLines(lines []string) {
	a.logMu.Lock()
	a.logLines = append(a.logLines, lines...)
	if len(a.logLines) > 500 {
		a.logLines = append([]string(nil), a.logLines[len(a.logLines)-500:]...)
	}
	snapshot := append([]string(nil), a.logLines...)
	text := strings.Join(snapshot, "\n")
	a.logMu.Unlock()
	if text == a.logText {
		return
	}
	a.logText = text
	h, v := a.pagePosition()
	a.rebuildLogPanel(a.logContent, snapshot)
	a.restorePage(h, v)
	if a.logScroll != nil && (a.autoScrollLog == nil || a.autoScrollLog.State == check.On) {
		unison.InvokeTaskAfter(func() { a.logScroll.SetPosition(0, 1e9) }, 30*time.Millisecond)
	}
}

func (a *app) rebuildLogPanel(panel *unison.Panel, lines []string) {
	if panel == nil {
		return
	}
	a.clearRows(panel)
	if len(lines) == 0 {
		panel.AddChild(a.newLabel("暂无日志", a.fonts.small, inkMuted))
		panel.MarkForLayoutAndRedraw()
		return
	}
	for _, line := range lines {
		ink := inkText
		if strings.Contains(line, " ERROR ") {
			ink = inkRed
		} else if strings.Contains(line, " WARN ") {
			ink = inkOrange
		}
		for _, part := range wrapLine(line, 150) {
			panel.AddChild(a.newLabel(part, a.fonts.mono, ink))
		}
	}
	panel.MarkForLayoutAndRedraw()
}

func (a *app) copyLog() {
	a.logMu.Lock()
	text := strings.Join(a.logLines, "\n")
	a.logMu.Unlock()
	unison.ClipboardSetText(text)
}

func (a *app) clearLog() {
	a.logMu.Lock()
	a.logLines = nil
	a.logMu.Unlock()
	a.logText = ""
	a.rebuildLogPanel(a.logContent, nil)
}

func wrapLine(line string, limit int) []string {
	runes := []rune(line)
	if len(runes) <= limit {
		return []string{line}
	}
	var out []string
	for len(runes) > limit {
		out = append(out, string(runes[:limit]))
		runes = runes[limit:]
	}
	if len(runes) > 0 {
		out = append(out, string(runes))
	}
	return out
}

// --- 小工具 ---

func checkState(on bool) check.Enum {
	if on {
		return check.On
	}
	return check.Off
}

func triggerLabel(t string) string {
	switch strings.ToLower(t) {
	case config.TriggerFalling:
		return "Falling edge"
	case config.TriggerPulseHigh:
		return "High pulse"
	case config.TriggerPulseLow:
		return "Low pulse"
	default:
		return "Rising edge"
	}
}

func triggerFromLabel(label string) string {
	lower := strings.ToLower(label)
	switch {
	case strings.Contains(label, "下降") || strings.Contains(lower, "falling"):
		return config.TriggerFalling
	case strings.Contains(label, "高脉") || strings.Contains(lower, "high"):
		return config.TriggerPulseHigh
	case strings.Contains(label, "低脉") || strings.Contains(lower, "low"):
		return config.TriggerPulseLow
	default:
		return config.TriggerRising
	}
}

func thresholdLabel(v float64) string {
	switch v {
	case 1.2:
		return "1.2 Volts"
	case 1.8:
		return "1.8 Volts"
	case 3.3:
		return "3.3 Volts"
	default:
		return "3.3 Volts"
	}
}

func stateText(s core.State) string {
	switch s {
	case core.StateDisconnected:
		return "未连接"
	case core.StateConnecting:
		return "连接中"
	case core.StateReady:
		return "就绪"
	case core.StateCapturing:
		return "采集中"
	case core.StateStopping:
		return "停止中"
	case core.StateSaving:
		return "保存中"
	case core.StateCompleted:
		return "已完成"
	case core.StateError:
		return "错误"
	default:
		return string(s)
	}
}

func dash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}
