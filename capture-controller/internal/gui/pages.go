package gui

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/richardwilkes/toolbox/v2/geom"
	"github.com/richardwilkes/unison"
	"github.com/richardwilkes/unison/enums/align"
	"github.com/richardwilkes/unison/enums/behavior"
	"github.com/richardwilkes/unison/enums/paintstyle"

	"github.com/w52bai/saleae-auto/capture-controller/internal/config"
)

func (a *app) buildPages() {
	a.addScrollPage("device", "设备连接",
		"Logic 2 Automation Server 连接、设备选择与诊断", a.buildDevicePageBody())
	a.addScrollPage("config", "配置",
		"设备设置：通道、采样率、采集模式与输出", a.buildConfigPageBody())
	a.addScrollPage("automation", "自动化接口",
		"配置好后用 shell 脚本开始采集、停止并保存波形", a.buildAutomationPageBody())
	a.buildLogPage()
	a.addPlainPage("about", "关于",
		"版本、运行环境与校准缓存", a.buildAboutPageBody())
}

// --- 设备连接页 ---

func (a *app) buildDevicePageBody() *unison.Panel {
	row := unison.NewPanel()
	row.SetLayout(&unison.FlexLayout{Columns: 2, HSpacing: 14, VSpacing: 0})
	row.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})

	leftCard, left := a.card("连接设置")
	leftCard.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(440, 0), SizeHint: geom.NewSize(440, 0), HAlign: align.Fill, VAlign: align.Start})
	a.addressField = a.newField(a.cfg.Logic2.Address, "127.0.0.1:10430")
	a.addressField.SetMinimumTextWidthUsing("127.0.0.1:10430")
	connectBtn := a.newButton("连接 / 重连", inkAccent, inkWhite, func() { a.doConnect() })
	refreshBtn := a.smallButton("刷新设备", func() { a.doRefreshDevices() })
	connectBtn.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(110, 30), VAlign: align.Middle})
	left.AddChild(a.formRow("Automation 地址", a.addressField))
	btnRow := unison.NewPanel()
	btnRow.SetLayout(&unison.FlexLayout{Columns: 2, HSpacing: 8, VSpacing: 0})
	btnRow.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Start})
	btnRow.AddChild(connectBtn)
	btnRow.AddChild(refreshBtn)
	left.AddChild(btnRow)
	left.AddChild(a.divider())

	a.connBadge = a.badge("未连接", inkRed, inkText)
	a.connBadge.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(84, 24), VAlign: align.Middle})
	a.appVerBadge = a.badge("Logic 2: -", inkMuted, inkMuted)
	a.appVerBadge.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(108, 24), VAlign: align.Middle})
	a.apiVerBadge = a.badge("API: -", inkMuted, inkMuted)
	a.apiVerBadge.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(78, 24), VAlign: align.Middle})
	badges := unison.NewPanel()
	badges.SetLayout(&unison.FlexLayout{Columns: 2, HSpacing: 8, VSpacing: 6})
	badges.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Start})
	badges.AddChild(a.connBadge)
	versions := unison.NewPanel()
	versions.SetLayout(&unison.FlexLayout{Columns: 2, HSpacing: 8, VSpacing: 0})
	versions.AddChild(a.appVerBadge)
	versions.AddChild(a.apiVerBadge)
	badges.AddChild(versions)
	left.AddChild(badges)

	a.deviceField = a.newField("", "选择设备")
	a.deviceField.InstallDropdown(func() []string { return a.deviceLabels() })
	a.deviceField.ModifiedCallback = func(_, _ *unison.FieldState) {
		if a.updatingUI {
			return
		}
		a.onDeviceChosen(a.deviceField.Text())
	}
	left.AddChild(a.formRow("当前设备", a.deviceField))
	left.AddChild(a.deviceInfoBox())
	left.AddChild(a.newLabel("在 Logic 2 偏好设置底部启用 Automation Server。", a.fonts.small, inkFaint))

	rightCard, right := a.card("设备列表", a.smallButton("刷新", func() { a.doRefreshDevices() }))
	rightCard.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true, VAlign: align.Start})
	a.deviceTablePanel = unison.NewPanel()
	a.deviceTablePanel.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 3})
	a.deviceTablePanel.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	a.rebuildDeviceTable()
	right.AddChild(a.deviceTablePanel)
	right.AddChild(a.newLabel("设备来自官方 GetDevices；模拟设备标记为 [DEMO]。", a.fonts.small, inkFaint))

	row.AddChild(leftCard)
	row.AddChild(rightCard)

	body := unison.NewPanel()
	body.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 14})
	body.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	body.AddChild(row)
	return body
}

func (a *app) deviceInfoBox() *unison.Panel {
	box := unison.NewPanel()
	box.SetLayout(&unison.FlexLayout{Columns: 2, HSpacing: 12, VSpacing: 0})
	box.SetBorder(unison.NewEmptyBorder(geom.Insets{Top: 12, Left: 12, Bottom: 12, Right: 12}))
	box.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	fillRounded(box, inkCardAlt, 8)
	box.AddChild(a.waveTile(42))
	text := unison.NewPanel()
	text.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 3})
	text.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	a.deviceModelLabel = a.growLabel(a.newLabel("设备型号: -", a.fonts.bold, inkText))
	a.deviceCapsLabel = a.growLabel(a.newLabel("数字通道: -    模拟通道: -", a.fonts.small, inkMuted))
	a.deviceIDLabel = a.growLabel(a.newLabel("设备 ID: -", a.fonts.small, inkMuted))
	text.AddChild(a.deviceModelLabel)
	text.AddChild(a.deviceCapsLabel)
	text.AddChild(a.deviceIDLabel)
	box.AddChild(text)
	return box
}

func fillRounded(p *unison.Panel, ink unison.Color, radius float32) {
	p.DrawCallback = func(gc *unison.Canvas, r geom.Rect) {
		gc.DrawRoundedRect(r, geom.NewUniformSize(radius), ink.Paint(gc, r, paintstyle.Fill))
	}
}

// --- 配置页：Logic 2 style device settings ---

func (a *app) buildConfigPageBody() *unison.Panel {
	toolbar := unison.NewPanel()
	toolbar.SetLayout(&unison.FlexLayout{Columns: 5, HSpacing: 8, VSpacing: 0})
	toolbar.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	a.configDeviceLabel = a.growLabel(a.newLabel("设备: -", a.fonts.small, inkMuted))
	toolbar.AddChild(a.configDeviceLabel)
	spacer := unison.NewPanel()
	spacer.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	toolbar.AddChild(spacer)
	toolbar.AddChild(a.smallButton("加载模板", func() { a.loadChannelTemplate() }))
	toolbar.AddChild(a.smallButton("保存模板", func() { a.saveChannelTemplate() }))
	toolbar.AddChild(a.smallButton("恢复默认名称", func() { a.restoreDefaultNames() }))

	// Digital
	digitalCard, digital := a.card("Digital",
		a.pillButton("All", func() { a.setAllChannels(false, true) }),
		a.pillButton("Clear", func() { a.setAllChannels(false, false) }),
	)
	digitalCard.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true, VAlign: align.Start})
	a.digitalGridPanel = unison.NewPanel()
	digital.AddChild(a.digitalGridPanel)
	a.digitalRate = a.rateField(a.cfg.Capture.Digital.SampleRate, func() []uint32 {
		return config.AllowedDigitalRates(
			a.caps().Kind,
			len(a.cfg.EnabledDigitalChannels()),
			len(a.cfg.EnabledAnalogChannels()),
		)
	})
	a.threshold = a.choiceFieldFunc(thresholdLabel(a.cfg.Capture.Digital.ThresholdVolts), func() []string {
		if config.ThresholdForDevice(a.caps().Kind) {
			return []string{"1.2 Volts", "1.8 Volts", "3.3 Volts"}
		}
		return []string{"Fixed (Logic 8)"}
	})
	rateRow := unison.NewPanel()
	rateRow.SetLayout(&unison.FlexLayout{Columns: 2, HSpacing: 12, VSpacing: 0, EqualColumns: true})
	rateRow.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	rateRow.AddChild(a.labeledControl("采样率", a.digitalRate))
	rateRow.AddChild(a.labeledControl("阈值", a.threshold))
	digital.AddChild(rateRow)
	digital.AddChild(a.newLabel("可直接输入 10 MS/s、1.5625 MS/s 或 10000000；纯数字按 Hz 解析", a.fonts.tiny, inkFaint))
	digital.AddChild(a.divider())
	a.digitalNameHost = unison.NewPanel()
	a.digitalNameHost.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 4})
	a.digitalNameHost.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	digital.AddChild(a.sectionTitle("通道名称"))
	digital.AddChild(a.digitalNameHost)

	// Analog
	analogCard, analog := a.card("Analog",
		a.pillButton("All", func() { a.setAllChannels(true, true) }),
		a.pillButton("Clear", func() { a.setAllChannels(true, false) }),
	)
	analogCard.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true, VAlign: align.Start})
	a.analogGridPanel = unison.NewPanel()
	analog.AddChild(a.analogGridPanel)
	a.analogRate = a.rateField(a.cfg.Capture.Analog.SampleRate, func() []uint32 {
		return config.AllowedAnalogRates(a.caps().Kind, len(a.cfg.EnabledAnalogChannels()))
	})
	analog.AddChild(a.labeledControl("采样率", a.analogRate))
	analog.AddChild(a.newLabel("可直接输入 1.5625 MS/s 或 1562500；纯数字按 Hz 解析", a.fonts.tiny, inkFaint))
	analog.AddChild(a.divider())
	a.analogNameHost = unison.NewPanel()
	a.analogNameHost.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 4})
	a.analogNameHost.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	analog.AddChild(a.sectionTitle("通道名称"))
	analog.AddChild(a.analogNameHost)

	// Capture settings
	captureCard, capture := a.card("采集设置")
	captureCard.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true, VAlign: align.Start})
	a.modeValue = a.cfg.Capture.Mode
	capture.AddChild(a.buildModeSelector())
	a.modeNote = a.newLabel("", a.fonts.small, inkMuted)
	capture.AddChild(a.modeNote)
	a.modeExtra = a.sectionBody()
	capture.AddChild(a.modeExtra)
	a.durationRow = a.buildDurationRow()
	a.triggerSection = a.buildTriggerSection()
	capture.AddChild(a.divider())
	capture.AddChild(a.buildTrimSection())
	capture.AddChild(a.buildGlitchSection())
	capture.AddChild(a.buildBufferRow())
	a.errorHost = unison.NewPanel()
	a.errorHost.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 2})
	a.errorHost.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	a.errorText = "\x00"
	a.setErrorText("")
	capture.AddChild(a.labeledControl("最近错误", a.errorHost))

	// Output
	outputCard, outputBody := a.card("输出")
	outputCard.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true, VAlign: align.Start})
	a.outDirField = a.newField(a.cfg.Output.Directory, "./captures")
	browse := a.newButton("浏览...", inkCardAlt, inkText, func() { a.chooseOutputDir() })
	browse.EdgeInk = inkBorder
	browse.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(84, 30), VAlign: align.Middle})
	a.filenameField = a.newField(a.cfg.Output.Filename, "capture_{timestamp}.sal")
	a.filenameField.SetMinimumTextWidthUsing("capture_20261110_153000.sal")
	a.filenameField.ModifiedCallback = func(_, _ *unison.FieldState) { a.updatePreview() }
	a.outDirField.ModifiedCallback = func(_, _ *unison.FieldState) { a.updatePreview() }
	a.autoSave = unison.NewCheckBox()
	a.autoSave.SetTitle("停止后自动保存")
	a.autoSave.State = checkState(a.cfg.Output.AutoSave)
	a.overwrite = unison.NewCheckBox()
	a.overwrite.SetTitle("允许覆盖")
	a.overwrite.State = checkState(a.cfg.Output.Overwrite)
	a.previewField = a.readOnlyTextBox("", 2)
	a.pathField = a.readOnlyTextBox("-", 1)
	outputBody.AddChild(a.formRow("保存目录", a.outDirField, browse))
	outputBody.AddChild(a.formRow("文件名", a.filenameField))
	outputBody.AddChild(a.formRow("选项", a.autoSave, a.overwrite))
	outputBody.AddChild(a.formRow("预览", a.previewField))
	cfgBtns := unison.NewPanel()
	cfgBtns.SetLayout(&unison.FlexLayout{Columns: 2, HSpacing: 8, VSpacing: 0})
	cfgBtns.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Start})
	cfgBtns.AddChild(a.smallButton("保存配置", func() { a.saveConfigFile() }))
	cfgBtns.AddChild(a.smallButton("重新载入", func() { a.reloadConfigFile() }))
	outputBody.AddChild(cfgBtns)
	outputBody.AddChild(a.formRow("最近文件", a.pathField))
	outputBody.AddChild(a.newLabel("Mock 模式保存为 .mock.json，不生成真实 .sal。", a.fonts.tiny, inkFaint))
	a.updatePreview()

	leftCol := unison.NewPanel()
	leftCol.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 14})
	leftCol.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	leftCol.AddChild(digitalCard)
	leftCol.AddChild(analogCard)

	rightCol := unison.NewPanel()
	rightCol.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 14})
	rightCol.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	rightCol.AddChild(captureCard)
	rightCol.AddChild(outputCard)

	columns := unison.NewPanel()
	columns.SetLayout(&unison.FlexLayout{Columns: 2, HSpacing: 14, VSpacing: 0, EqualColumns: true})
	columns.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	columns.AddChild(leftCol)
	columns.AddChild(rightCol)

	body := unison.NewPanel()
	body.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 14})
	body.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	body.AddChild(toolbar)
	body.AddChild(columns)
	return body
}

func (a *app) buildModeSelector() *unison.Panel {
	p := unison.NewPanel()
	p.SetLayout(&unison.FlexLayout{Columns: 3, HSpacing: 2, VSpacing: 0, EqualColumns: true})
	p.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	a.modeButtons = make(map[string]*unison.Button, 3)
	for _, item := range []struct{ key, title string }{
		{config.ModeManual, "Looping"},
		{config.ModeTimed, "Timer"},
		{config.ModeDigitalTrigger, "Trigger"},
	} {
		key := item.key
		b := unison.NewButton()
		if a.fonts.body != nil {
			b.Font = a.fonts.body
		}
		b.CornerRadius = geom.NewUniformSize(6)
		b.SetTitle(item.title)
		b.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(0, 34), HAlign: align.Fill, HGrab: true, VAlign: align.Middle})
		b.ClickCallback = func() { a.setMode(key) }
		a.modeButtons[key] = b
		p.AddChild(b)
	}
	return p
}

func (a *app) buildTrimSection() *unison.Panel {
	p := unison.NewPanel()
	p.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 5})
	p.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	head := unison.NewPanel()
	head.SetLayout(&unison.FlexLayout{Columns: 3, HSpacing: 8, VSpacing: 0})
	head.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	a.trimLabel = a.newLabel("Trim data after stopping", a.fonts.body, inkText)
	head.AddChild(a.trimLabel)
	spacer := unison.NewPanel()
	spacer.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	head.AddChild(spacer)
	a.trimToggle = a.toggleButton(a.cfg.Capture.TrimDataSeconds > 0, func() { a.toggleTrim() })
	head.AddChild(a.trimToggle)
	a.trimValueHost = unison.NewPanel()
	a.trimValueHost.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 4})
	a.trimValueHost.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	p.AddChild(head)
	p.AddChild(a.trimValueHost)
	return p
}

func (a *app) buildGlitchSection() *unison.Panel {
	p := unison.NewPanel()
	p.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 5})
	p.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	head := unison.NewPanel()
	head.SetLayout(&unison.FlexLayout{Columns: 3, HSpacing: 8, VSpacing: 0})
	head.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	head.AddChild(a.newLabel("Glitch filter", a.fonts.body, inkText))
	spacer := unison.NewPanel()
	spacer.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	head.AddChild(spacer)
	a.glitchToggle = a.toggleButton(a.cfg.Capture.Digital.GlitchFilterSeconds > 0, func() { a.toggleGlitch() })
	head.AddChild(a.glitchToggle)
	a.glitchHost = unison.NewPanel()
	a.glitchHost.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 4})
	a.glitchHost.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	p.AddChild(head)
	p.AddChild(a.glitchHost)
	p.AddChild(a.newLabel("对所有已启用数字通道生效；更窄的脉冲会被滤除。", a.fonts.tiny, inkFaint))
	return p
}

func (a *app) buildBufferRow() *unison.Panel {
	p := unison.NewPanel()
	p.SetLayout(&unison.FlexLayout{Columns: 5, HSpacing: 8, VSpacing: 0})
	p.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	label := a.newLabel("Memory buffer size", a.fonts.body, inkText)
	label.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true, VAlign: align.Middle})
	p.AddChild(label)
	minus := a.newButton("−", inkCardAlt, inkText, func() { a.stepBuffer(-1024) })
	minus.EdgeInk = inkBorder
	minus.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(34, 32), VAlign: align.Middle})
	a.bufferMB = a.cfg.Capture.BufferSizeMB
	a.bufferField = a.newField(formatGBValue(a.bufferMB), "GB")
	a.bufferField.HAlign = align.Middle
	a.bufferField.SetMinimumTextWidthUsing("0000.000")
	a.bufferField.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(86, 32), SizeHint: geom.NewSize(86, 32), HAlign: align.Middle, VAlign: align.Middle})
	unit := a.newLabel("GB", a.fonts.small, inkMuted)
	unit.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(22, 26), VAlign: align.Middle})
	plus := a.newButton("+", inkCardAlt, inkText, func() { a.stepBuffer(1024) })
	plus.EdgeInk = inkBorder
	plus.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(34, 32), VAlign: align.Middle})
	p.AddChild(minus)
	p.AddChild(a.bufferField)
	p.AddChild(unit)
	p.AddChild(plus)
	return p
}

func (a *app) buildDurationRow() *unison.Panel {
	a.durationField = a.newField(formatSeconds(a.cfg.Capture.DurationSeconds), "1")
	return a.labeledField("Stop recording after", a.durationField, "s")
}

func (a *app) buildTriggerSection() *unison.Panel {
	p := unison.NewPanel()
	p.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 8})
	p.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})

	head := unison.NewPanel()
	head.SetLayout(&unison.FlexLayout{Columns: 3, HSpacing: 8, VSpacing: 0})
	head.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	head.AddChild(a.newLabel("Pattern and Channel", a.fonts.small, inkMuted))
	spacer := unison.NewPanel()
	spacer.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	head.AddChild(spacer)
	head.AddChild(a.pillButton("reset", func() { a.resetTrigger() }))
	p.AddChild(head)

	a.triggerType = a.choiceField(triggerLabel(a.cfg.Capture.Trigger.Type), []string{
		"Rising edge", "Falling edge", "High pulse", "Low pulse",
	})
	a.triggerChan = a.choiceFieldFunc(fmt.Sprintf("D%d", a.cfg.Capture.Trigger.ChannelIndex), a.triggerChannelOptions)
	a.triggerType.ModifiedCallback = func(_, _ *unison.FieldState) {
		if a.updatingUI {
			return
		}
		a.updateTriggerUI()
	}
	row := unison.NewPanel()
	row.SetLayout(&unison.FlexLayout{Columns: 2, HSpacing: 8, VSpacing: 0})
	row.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	row.AddChild(a.labeledControl("边沿 / 脉冲", a.triggerType))
	row.AddChild(a.labeledControl("通道", a.triggerChan))
	p.AddChild(row)

	a.triggerPulseHost = unison.NewPanel()
	a.triggerPulseHost.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 6})
	a.triggerPulseHost.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	a.minPulse = a.newField(formatSeconds(a.cfg.Capture.Trigger.MinPulseWidth), "0")
	a.maxPulse = a.newField(formatSeconds(a.cfg.Capture.Trigger.MaxPulseWidth), "0")
	a.pulseRow = unison.NewPanel()
	a.pulseRow.SetLayout(&unison.FlexLayout{Columns: 2, HSpacing: 8, VSpacing: 0})
	a.pulseRow.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	a.pulseRow.AddChild(a.labeledField("最小脉宽", a.minPulse, "s"))
	a.pulseRow.AddChild(a.labeledField("最大脉宽", a.maxPulse, "s"))
	p.AddChild(a.triggerPulseHost)

	a.afterTrigger = a.newField(formatSeconds(a.cfg.Capture.Trigger.AfterTriggerSeconds), "1")
	p.AddChild(a.labeledField("Capture duration after trigger", a.afterTrigger, "s"))
	return p
}

func (a *app) labeledControl(label string, control unison.Paneler) *unison.Panel {
	p := unison.NewPanel()
	p.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 4})
	p.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	p.AddChild(a.newLabel(label, a.fonts.small, inkMuted))
	p.AddChild(control)
	return p
}

func (a *app) labeledField(label string, field *unison.Field, unit string) *unison.Panel {
	p := unison.NewPanel()
	p.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 4})
	p.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	p.AddChild(a.newLabel(label, a.fonts.small, inkMuted))
	row := unison.NewPanel()
	row.SetLayout(&unison.FlexLayout{Columns: 2, HSpacing: 6, VSpacing: 0})
	row.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	row.AddChild(field)
	unitLabel := a.newLabel(unit, a.fonts.small, inkMuted)
	unitLabel.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(18, 26), VAlign: align.Middle})
	row.AddChild(unitLabel)
	p.AddChild(row)
	return p
}

func (a *app) sectionTitle(text string) *unison.Label {
	return a.newLabel(text, a.fonts.small, inkMuted)
}

func (a *app) pillButton(title string, click func()) *unison.Button {
	b := unison.NewButton()
	if a.fonts.small != nil {
		b.Font = a.fonts.small
	}
	b.HMargin = 11
	b.VMargin = 3
	b.CornerRadius = geom.NewUniformSize(11)
	b.BackgroundInk = inkCardAlt
	b.OnBackgroundInk = inkMuted
	b.EdgeInk = inkBorder
	b.SetTitle(title)
	b.ClickCallback = click
	b.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(54, 24), VAlign: align.Middle})
	return b
}

func (a *app) toggleButton(on bool, click func()) *unison.Button {
	b := unison.NewButton()
	if a.fonts.body != nil {
		b.Font = a.fonts.body
	}
	b.HMargin = 9
	b.VMargin = 2
	b.CornerRadius = geom.NewUniformSize(11)
	b.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(34, 24), VAlign: align.Middle})
	a.setToggleStyle(b, on)
	b.ClickCallback = click
	return b
}

func (a *app) setToggleStyle(b *unison.Button, on bool) {
	if b == nil {
		return
	}
	if on {
		b.SetTitle("✓")
		b.BackgroundInk = inkGreen
		b.OnBackgroundInk = inkWhite
		b.EdgeInk = inkGreen
	} else {
		b.SetTitle("✕")
		b.BackgroundInk = inkCardAlt
		b.OnBackgroundInk = inkMuted
		b.EdgeInk = inkBorder
	}
	b.MarkForLayoutAndRedraw()
}

// --- 运行日志页 ---

func (a *app) buildLogPage() {
	page := unison.NewPanel()
	page.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 12})
	page.SetBorder(unison.NewEmptyBorder(geom.Insets{Top: 18, Left: 22, Bottom: 18, Right: 28}))
	page.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, VAlign: align.Fill, HGrab: true, VGrab: true})
	page.DrawCallback = func(gc *unison.Canvas, r geom.Rect) {
		gc.DrawRect(r, inkPageBg.Paint(gc, r, paintstyle.Fill))
	}
	page.AddChild(a.pageHeader("运行日志", "设备连接、参数校验、采集、保存与 gRPC 错误"))

	a.logContent = unison.NewPanel()
	a.logContent.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 2})
	a.logContent.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	a.logScroll = unison.NewScrollPanel()
	a.logScroll.BackgroundInk = inkHeader
	styleScrollPanel(a.logScroll)
	a.logScroll.SetContent(a.logContent, behavior.Follow, behavior.Unmodified)
	a.logScroll.SetBorder(unison.NewLineBorder(inkBorder, geom.Size{}, geom.NewUniformInsets(1), false))
	a.logScroll.SetLayoutData(&unison.FlexLayoutData{
		MinSize: geom.NewSize(0, 300), HAlign: align.Fill, VAlign: align.Fill, HGrab: true, VGrab: true,
	})

	a.autoScrollLog = unison.NewCheckBox()
	a.autoScrollLog.SetTitle("自动滚动")
	a.autoScrollLog.State = checkState(true)
	copyBtn := a.smallButton("复制日志", func() { a.copyLog() })
	clearBtn := a.smallButton("清空显示", func() { a.clearLog() })
	exportBtn := a.smallButton("导出日志", func() { a.exportLog() })

	card, body := a.card("实时日志", a.autoScrollLog, copyBtn, clearBtn, exportBtn)
	card.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, VAlign: align.Fill, HGrab: true, VGrab: true})
	body.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, VAlign: align.Fill, HGrab: true, VGrab: true})
	body.AddChild(a.logScroll)
	page.AddChild(card)

	a.pages["log"] = &pageView{panel: page, scroll: nil}
}

// --- 自动化接口页（单屏） ---

func (a *app) buildAutomationPageBody() *unison.Panel {
	intro := a.newLabel("先在“配置”页设置通道、采样率、模式和输出并保存 config.yaml；脚本只负责开始、停止和保存。start 会在服务未运行时自动拉起后台服务。", a.fonts.small, inkMuted)
	intro.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})

	startCmd := `.\capture-controller.exe start --config .\config.yaml`
	stopCmd := `.\capture-controller.exe stop --save .\captures\wave.sal`
	row := unison.NewPanel()
	row.SetLayout(&unison.FlexLayout{Columns: 2, HSpacing: 14, VSpacing: 0, EqualColumns: true})
	row.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})

	startCard, startBody := a.card("1. 开始抓波", a.smallButton("复制", func() { a.copyText(startCmd) }))
	startCard.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true, VAlign: align.Start})
	startBody.AddChild(a.codeBlock(startCmd))
	startBody.AddChild(a.newLabel("服务未运行时自动拉起；重复执行不会重复开始。", a.fonts.tiny, inkFaint))

	stopCard, stopBody := a.card("2. 停止并保存", a.smallButton("复制", func() { a.copyText(stopCmd) }))
	stopCard.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true, VAlign: align.Start})
	stopBody.AddChild(a.codeBlock(stopCmd))
	stopBody.AddChild(a.newLabel("--save 可覆盖配置中的输出文件名；省略则按配置命名。", a.fonts.tiny, inkFaint))
	row.AddChild(startCard)
	row.AddChild(stopCard)

	psText := strings.Join([]string{
		`$exe  = ".\capture-controller.exe"`,
		`$cfg  = ".\config.yaml"`,
		`$save = ".\captures\wave.sal"`,
		"",
		`& $exe start --config $cfg`,
		`if ($LASTEXITCODE -ne 0) { throw "start failed" }`,
		"",
		"try {",
		"    # 在这里运行你的测试或等待触发",
		"    Start-Sleep -Seconds 3",
		"}",
		"finally {",
		`    & $exe stop --save $save`,
		"}",
	}, "\n")
	psCard, psBody := a.card("完整脚本（PowerShell）", a.smallButton("复制", func() { a.copyText(psText) }))
	psCard.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true, VAlign: align.Start})
	psBody.AddChild(a.codeBlock(psText))

	bashText := strings.Join([]string{
		"#!/usr/bin/env bash",
		"set -euo pipefail",
		"",
		`exe="./capture-controller"`,
		`cfg="./config.yaml"`,
		`save="./captures/wave.sal"`,
		"",
		`"$exe" start --config "$cfg"`,
		"",
		"cleanup() {",
		`    "$exe" stop --save "$save" || true`,
		"}",
		"trap cleanup EXIT",
		"",
		"# 在这里运行你的测试或等待触发",
		"sleep 3",
	}, "\n")
	bashCard, bashBody := a.card("完整脚本（Bash / macOS）", a.smallButton("复制", func() { a.copyText(bashText) }))
	bashCard.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true, VAlign: align.Start})
	bashBody.AddChild(a.codeBlock(bashText))

	apiCard, apiBody := a.card("底层 HTTP API（CLI 内部使用）")
	apiCard.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true, VAlign: align.Start})
	apiBody.AddChild(a.newLabel("HTTP: "+a.client.BaseURL+"，仅监听回环地址。", a.fonts.small, inkMuted))
	apiBody.AddChild(a.codeBlock(strings.Join([]string{
		"GET  /api/v1/capture/status   查看状态",
		"POST /api/v1/capture/start    开始采集",
		"POST /api/v1/capture/stop     停止并保存",
	}, "\n")))

	body := unison.NewPanel()
	body.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 14})
	body.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	body.AddChild(intro)
	body.AddChild(row)
	body.AddChild(psCard)
	body.AddChild(bashCard)
	body.AddChild(apiCard)
	return body
}

func (a *app) copyText(text string) {
	unison.ClipboardSetText(text)
	a.localLog("INFO", "已复制到剪贴板")
}

// --- 关于页（单屏） ---

func (a *app) buildAboutPageBody() *unison.Panel {
	row := unison.NewPanel()
	row.SetLayout(&unison.FlexLayout{Columns: 2, HSpacing: 14, VSpacing: 0})
	row.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})

	verCard, ver := a.card("版本信息")
	verCard.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true, VAlign: align.Start})
	ver.AddChild(a.formRow("应用版本", a.newLabel("v"+a.opts.Version, a.fonts.body, inkText)))
	ver.AddChild(a.formRow("Automation API", a.newLabel("1.0.0", a.fonts.body, inkText)))
	ver.AddChild(a.formRow("通信", a.newLabel("gRPC / Protocol Buffers", a.fonts.body, inkText)))

	envCard, env := a.card("运行环境")
	envCard.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true, VAlign: align.Start})
	env.AddChild(a.formRow("Go", a.newLabel(runtime.Version(), a.fonts.body, inkText)))
	env.AddChild(a.formRow("操作系统", a.newLabel(runtime.GOOS+"/"+runtime.GOARCH, a.fonts.body, inkText)))
	env.AddChild(a.formRow("配置文件", a.readOnlyField(a.opts.ConfigPath)))
	env.AddChild(a.formRow("采集目录", a.readOnlyField(a.cfg.Output.Directory)))
	env.AddChild(a.formRow("日志目录", a.readOnlyField(a.cfg.Logging.Directory)))
	row.AddChild(verCard)
	row.AddChild(envCard)

	calCard, cal := a.card("校准缓存", a.smallButton("检查校准缓存", func() { a.doCalibrationCheck() }))
	calCard.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true, VAlign: align.Start})
	a.calibrationResult = a.noteField("尚未检查。存在 .cal 不代表设备已完成校准。", 4)
	cal.AddChild(a.calibrationResult)

	body := unison.NewPanel()
	body.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 12})
	body.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	body.AddChild(row)
	body.AddChild(calCard)
	return body
}
