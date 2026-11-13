package gui

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/richardwilkes/toolbox/v2/geom"
	"github.com/richardwilkes/unison"
	"github.com/richardwilkes/unison/enums/align"
	"github.com/richardwilkes/unison/enums/paintstyle"
	"gopkg.in/yaml.v3"

	"github.com/w52bai/saleae-auto/capture-controller/internal/config"
	"github.com/w52bai/saleae-auto/capture-controller/internal/saleae"
)

type channelCell struct {
	btn     *unison.Button
	index   int
	analog  bool
	enabled bool
}

type channelNameRow struct {
	field *unison.Field
	index int
}

func (c *channelCell) setEnabled(enabled bool) {
	c.enabled = enabled
	color := channelColor(c.index)
	if enabled {
		c.btn.BackgroundInk = color
		c.btn.OnBackgroundInk = inkCellText
		c.btn.EdgeInk = color
	} else {
		c.btn.BackgroundInk = inkCardAlt
		c.btn.OnBackgroundInk = color
		c.btn.EdgeInk = inkBorder
	}
	c.btn.MarkForLayoutAndRedraw()
}

func (a *app) caps() config.DeviceCapabilities {
	if d, ok := a.selectedDevice(); ok {
		if c := config.CapabilitiesFor(d.Kind); c.DigitalChannels > 0 {
			return c
		}
	}
	return config.DeviceCapabilities{
		Kind: config.DeviceUnknown, Model: "未连接",
		DigitalChannels: 8, AnalogChannels: 8,
		MaxDigitalRate: 100_000_000, MaxAnalogRate: 10_000_000,
	}
}

func (a *app) selectedDevice() (saleae.Device, bool) {
	if a.cfg.Logic2.DeviceID != "" {
		for _, d := range a.devices {
			if d.ID == a.cfg.Logic2.DeviceID {
				return d, true
			}
		}
	}
	for _, d := range a.devices {
		if !d.Simulation {
			return d, true
		}
	}
	if len(a.devices) > 0 {
		return a.devices[0], true
	}
	return saleae.Device{}, false
}

func deviceLabel(d saleae.Device) string {
	prefix := ""
	if d.Simulation {
		prefix = "[DEMO] "
	}
	return fmt.Sprintf("%s%s (ID: %s)", prefix, d.Model, d.ID)
}

func (a *app) deviceLabels() []string {
	out := make([]string, 0, len(a.devices))
	for _, d := range a.devices {
		out = append(out, deviceLabel(d))
	}
	return out
}

func (a *app) updateDeviceField() {
	d, ok := a.selectedDevice()
	label := ""
	if ok {
		label = deviceLabel(d)
	}
	if a.deviceField == nil {
		return
	}
	a.updatingUI = true
	a.deviceField.SetText(label)
	a.deviceField.SetSelection(0, 0)
	a.deviceField.ScrollSelectionIntoView()
	a.updatingUI = false
}

func (a *app) updateDeviceInfo() {
	d, ok := a.selectedDevice()
	if !ok {
		a.setLabelText(a.deviceModelLabel, "设备型号: 未发现设备")
		a.setLabelText(a.deviceCapsLabel, "数字 - 路 / 模拟 - 路")
		a.setLabelText(a.deviceIDLabel, "设备 ID: -")
		a.setLabelText(a.configDeviceLabel, "设备: 未连接")
		return
	}
	c := config.CapabilitiesFor(d.Kind)
	model := d.Model
	if d.Simulation {
		model += "（模拟设备）"
	}
	a.setLabelText(a.deviceModelLabel, "设备型号: "+model)
	a.setLabelText(a.deviceCapsLabel, fmt.Sprintf("数字通道: %d 路    模拟通道: %d 路", c.DigitalChannels, c.AnalogChannels))
	a.setLabelText(a.deviceIDLabel, "设备 ID: "+d.ID)
	a.setLabelText(a.configDeviceLabel, fmt.Sprintf("设备: %s · 数字 %d 路 / 模拟 %d 路", model, c.DigitalChannels, c.AnalogChannels))
}

func (a *app) onDeviceChosen(text string) {
	text = strings.TrimSpace(text)
	for _, d := range a.devices {
		if text == deviceLabel(d) || text == d.ID || strings.Contains(text, "ID: "+d.ID+")") {
			if a.cfg.Logic2.DeviceID == d.ID {
				a.updateDeviceField()
				return
			}
			a.cfg.Logic2.DeviceID = d.ID
			a.rebuildChannels()
			a.updateDeviceField()
			a.updateDeviceInfo()
			a.localLog("INFO", fmt.Sprintf("已选择设备 %s（%s）", d.Model, d.ID))
			return
		}
	}
	a.localLog("WARN", fmt.Sprintf("设备选择 %q 不在当前设备列表中，未做修改", text))
	a.updateDeviceField()
}

func (a *app) applyDevices(devices []saleae.Device) {
	sig := deviceSignature(devices)
	if sig == a.deviceSig {
		return
	}
	a.deviceSig = sig
	a.devices = devices
	if a.cfg.Logic2.DeviceID != "" && !deviceInList(devices, a.cfg.Logic2.DeviceID) {
		a.localLog("WARN", fmt.Sprintf("配置中的设备 %s 已不在列表中，改为自动选择", a.cfg.Logic2.DeviceID))
		a.cfg.Logic2.DeviceID = ""
	}
	a.updateDeviceField()
	a.updateDeviceInfo()
	a.rebuildDeviceTable()
	a.rebuildChannels()
}

func deviceSignature(devices []saleae.Device) string {
	var b strings.Builder
	for _, d := range devices {
		b.WriteString(d.ID)
		b.WriteByte('|')
		b.WriteString(d.Kind)
		b.WriteByte('|')
		if d.Simulation {
			b.WriteByte('s')
		}
		b.WriteByte(';')
	}
	return b.String()
}

func deviceInList(devices []saleae.Device, id string) bool {
	for _, d := range devices {
		if d.ID == id {
			return true
		}
	}
	return false
}

// --- 设备列表表格 ---

func (a *app) rebuildDeviceTable() {
	if a.deviceTablePanel == nil {
		return
	}
	a.clearRows(a.deviceTablePanel)

	head := unison.NewPanel()
	head.SetLayout(&unison.FlexLayout{Columns: 5, HSpacing: 8, VSpacing: 0})
	head.SetBorder(unison.NewEmptyBorder(geom.Insets{Top: 6, Left: 8, Bottom: 6, Right: 8}))
	head.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	head.DrawCallback = func(gc *unison.Canvas, r geom.Rect) {
		gc.DrawRect(r, inkTableHead.Paint(gc, r, paintstyle.Fill))
	}
	head.AddChild(a.tableColumnLabel("设备型号", 0, true))
	head.AddChild(a.tableColumnLabel("ID", 110, false))
	head.AddChild(a.tableColumnLabel("类型", 90, false))
	head.AddChild(a.tableColumnLabel("数字 / 模拟", 100, false))
	head.AddChild(a.tableColumnLabel("状态", 64, false))
	a.deviceTablePanel.AddChild(head)

	if len(a.devices) == 0 {
		a.deviceTablePanel.AddChild(a.newLabel("未发现设备，请确认 Logic 2 已连接设备后刷新。", a.fonts.small, inkMuted))
		a.deviceTablePanel.MarkForLayoutAndRedraw()
		return
	}
	for _, d := range a.devices {
		row := unison.NewPanel()
		row.SetLayout(&unison.FlexLayout{Columns: 5, HSpacing: 8, VSpacing: 0})
		row.SetBorder(unison.NewEmptyBorder(geom.Insets{Top: 6, Left: 8, Bottom: 6, Right: 8}))
		row.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
		row.DrawCallback = func(gc *unison.Canvas, r geom.Rect) {
			gc.DrawRect(geom.NewRect(r.X, r.Bottom()-1, r.Width, 1), inkBorder.Paint(gc, r, paintstyle.Fill))
		}
		model := d.Model
		if d.Simulation {
			model += " [DEMO]"
		}
		row.AddChild(a.growLabel(a.newLabel(model, a.fonts.body, inkText)))
		row.AddChild(a.tableValueLabel(d.ID, 110))
		row.AddChild(a.tableValueLabel(d.Kind, 90))
		c := config.CapabilitiesFor(d.Kind)
		row.AddChild(a.tableValueLabel(fmt.Sprintf("%d / %d", c.DigitalChannels, c.AnalogChannels), 100))
		row.AddChild(a.tableValueLabel("已连接", 64))
		a.deviceTablePanel.AddChild(row)
	}
	a.deviceTablePanel.MarkForLayoutAndRedraw()
}

func (a *app) tableColumnLabel(text string, width float32, grow bool) *unison.Label {
	l := a.newLabel(text, a.fonts.small, inkMuted)
	l.SetLayoutData(&unison.FlexLayoutData{
		MinSize: geom.NewSize(width, 22), HAlign: align.Fill, HGrab: grow, VAlign: align.Middle,
	})
	return l
}

func (a *app) tableValueLabel(text string, width float32) *unison.Label {
	l := a.newLabel(text, a.fonts.small, inkText)
	l.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(width, 22), VAlign: align.Middle})
	return l
}

// --- 通道网格 ---

func (a *app) buildChannelGrid(panel *unison.Panel, analog bool) []*channelCell {
	panel.SetLayout(&unison.FlexLayout{Columns: 8, HSpacing: 6, VSpacing: 6})
	panel.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	count := a.caps().DigitalChannels
	list := &a.cfg.Capture.Digital.Channels
	if analog {
		count = a.caps().AnalogChannels
		list = &a.cfg.Capture.Analog.Channels
	}
	cells := make([]*channelCell, 0, count)
	for i := 0; i < count; i++ {
		ch := findChannel(*list, i)
		b := unison.NewButton()
		if a.fonts.bold != nil {
			b.Font = a.fonts.bold
		}
		b.HAlign = align.Middle
		b.VAlign = align.Middle
		b.CornerRadius = geom.NewUniformSize(6)
		b.SetTitle(fmt.Sprintf("%d", i))
		b.SetLayoutData(&unison.FlexLayoutData{
			MinSize: geom.NewSize(38, 36), SizeHint: geom.NewSize(38, 36),
			HAlign: align.Fill, HGrab: true, VAlign: align.Middle,
		})
		cell := &channelCell{btn: b, index: i, analog: analog}
		cell.setEnabled(ch.Enabled)
		b.ClickCallback = func() { a.setChannelEnabled(analog, i, !cell.enabled) }
		cells = append(cells, cell)
		panel.AddChild(b)
	}
	return cells
}

func (a *app) rebuildChannelNames(host *unison.Panel, analog bool) {
	if host == nil {
		return
	}
	a.clearRows(host)
	list := &a.cfg.Capture.Digital.Channels
	prefix := "D"
	count := a.caps().DigitalChannels
	if analog {
		list = &a.cfg.Capture.Analog.Channels
		prefix = "A"
		count = a.caps().AnalogChannels
	}
	half := (count + 1) / 2
	columns := unison.NewPanel()
	columns.SetLayout(&unison.FlexLayout{Columns: 2, HSpacing: 14, VSpacing: 4})
	columns.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
	for col := 0; col < 2; col++ {
		column := unison.NewPanel()
		column.SetLayout(&unison.FlexLayout{Columns: 1, HSpacing: 0, VSpacing: 4})
		column.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
		for row := 0; row < half; row++ {
			index := col*half + row
			if index >= count {
				break
			}
			ch := findChannel(*list, index)
			chIndex := index
			line := unison.NewPanel()
			line.SetLayout(&unison.FlexLayout{Columns: 2, HSpacing: 6, VSpacing: 0})
			line.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
			label := a.newLabel(fmt.Sprintf("%s%d", prefix, index), a.fonts.tiny, inkMuted)
			label.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(26, 24), VAlign: align.Middle})
			field := a.newField(ch.Name, "通道名称")
			field.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(80, 24), HAlign: align.Fill, HGrab: true, VAlign: align.Middle})
			field.ModifiedCallback = func(_, _ *unison.FieldState) {
				if a.updatingUI {
					return
				}
				a.setChannelName(analog, chIndex, field.Text())
			}
			line.AddChild(label)
			line.AddChild(field)
			column.AddChild(line)
		}
		columns.AddChild(column)
	}
	host.AddChild(columns)
	note := "名称仅保存在本工具配置中，不写入 Logic 2 或 .sal 文件。"
	host.AddChild(a.newLabel(note, a.fonts.tiny, inkFaint))
	host.MarkForLayoutAndRedraw()
}

func (a *app) rebuildChannels() {
	if a.digitalGridPanel == nil || a.analogGridPanel == nil {
		return
	}
	caps := a.caps()
	a.cfg.Capture.Digital.Channels = ensureChannelList(a.cfg.Capture.Digital.Channels, caps.DigitalChannels, "D")
	a.cfg.Capture.Analog.Channels = ensureChannelList(a.cfg.Capture.Analog.Channels, caps.AnalogChannels, "A")

	var disabled []string
	for i := range a.cfg.Capture.Digital.Channels {
		ch := &a.cfg.Capture.Digital.Channels[i]
		if ch.Index >= caps.DigitalChannels && ch.Enabled {
			ch.Enabled = false
			disabled = append(disabled, fmt.Sprintf("D%d", ch.Index))
		}
	}
	for i := range a.cfg.Capture.Analog.Channels {
		ch := &a.cfg.Capture.Analog.Channels[i]
		if ch.Index >= caps.AnalogChannels && ch.Enabled {
			ch.Enabled = false
			disabled = append(disabled, fmt.Sprintf("A%d", ch.Index))
		}
	}
	if len(disabled) > 0 {
		a.localLog("WARN", fmt.Sprintf("当前设备 %s 仅支持 %d 路数字 / %d 路模拟通道，已关闭超出范围的通道: %s",
			caps.Model, caps.DigitalChannels, caps.AnalogChannels, strings.Join(disabled, ", ")))
	}

	a.clearRows(a.digitalGridPanel)
	a.clearRows(a.analogGridPanel)
	a.digitalCells = a.buildChannelGrid(a.digitalGridPanel, false)
	a.analogCells = a.buildChannelGrid(a.analogGridPanel, true)
	a.rebuildChannelNames(a.digitalNameHost, false)
	a.rebuildChannelNames(a.analogNameHost, true)

	a.updateDeviceInfo()
	a.updateChannelAvailability()
	a.coerceRates()
	a.updatePreview()
}

func (a *app) setAllChannels(analog bool, enabled bool) {
	list := &a.cfg.Capture.Digital.Channels
	count := a.caps().DigitalChannels
	if analog {
		list = &a.cfg.Capture.Analog.Channels
		count = a.caps().AnalogChannels
	}
	for i := range *list {
		if (*list)[i].Index < count {
			(*list)[i].Enabled = enabled
		}
	}
	if enabled {
		if analog && a.cfg.Capture.Analog.SampleRate == 0 {
			a.cfg.Capture.Analog.SampleRate = 1_000_000
		}
		if !analog && a.cfg.Capture.Digital.SampleRate == 0 {
			a.cfg.Capture.Digital.SampleRate = 10_000_000
		}
	}
	a.refreshCells(analog)
	a.coerceRates()
	action := "启用"
	if !enabled {
		action = "关闭"
	}
	a.localLog("INFO", fmt.Sprintf("已%s全部%s通道", action, map[bool]string{true: "模拟", false: "数字"}[analog]))
}

func (a *app) refreshCells(analog bool) {
	cells := a.digitalCells
	list := a.cfg.Capture.Digital.Channels
	if analog {
		cells = a.analogCells
		list = a.cfg.Capture.Analog.Channels
	}
	for _, cell := range cells {
		cell.setEnabled(findChannel(list, cell.index).Enabled)
	}
}

func (a *app) coerceRates() {
	d, ok := a.selectedDevice()
	if !ok {
		return
	}
	digitalCount := len(a.cfg.EnabledDigitalChannels())
	analogCount := len(a.cfg.EnabledAnalogChannels())
	if a.digitalRate != nil {
		if digitalCount == 0 {
			a.setFieldTextSilent(a.digitalRate, formatRate(0))
		} else {
			old := a.cfg.Capture.Digital.SampleRate
			allowed := config.AllowedDigitalRates(d.Kind, digitalCount, analogCount)
			if r := config.CoerceRate(old, allowed); r != old {
				a.cfg.Capture.Digital.SampleRate = r
				a.localLog("WARN", fmt.Sprintf("当前通道组合下数字采样率 %d Hz 不可用，已调整为 %d Hz", old, r))
			}
			a.setFieldText(a.digitalRate, formatRate(a.cfg.Capture.Digital.SampleRate))
		}
	}
	if a.analogRate != nil {
		if analogCount == 0 {
			a.setFieldTextSilent(a.analogRate, formatRate(0))
		} else {
			old := a.cfg.Capture.Analog.SampleRate
			allowed := config.AllowedAnalogRates(d.Kind, analogCount)
			if r := config.CoerceRate(old, allowed); r != old {
				a.cfg.Capture.Analog.SampleRate = r
				a.localLog("WARN", fmt.Sprintf("当前通道组合下模拟采样率 %d Hz 不可用，已调整为 %d Hz", old, r))
			}
			a.setFieldText(a.analogRate, formatRate(a.cfg.Capture.Analog.SampleRate))
		}
	}
	a.clampTriggerChannel()
}

func (a *app) triggerChannelOptions() []string {
	enabled := a.cfg.EnabledDigitalChannels()
	if len(enabled) == 0 {
		for i := 0; i < a.caps().DigitalChannels; i++ {
			enabled = append(enabled, i)
		}
	}
	options := make([]string, len(enabled))
	for i, idx := range enabled {
		options[i] = fmt.Sprintf("D%d", idx)
	}
	return options
}

func (a *app) clampTriggerChannel() {
	if a.triggerChan == nil {
		return
	}
	enabled := a.cfg.EnabledDigitalChannels()
	if len(enabled) == 0 {
		return
	}
	current := a.cfg.Capture.Trigger.ChannelIndex
	for _, idx := range enabled {
		if idx == current {
			return
		}
	}
	a.cfg.Capture.Trigger.ChannelIndex = enabled[0]
	a.setFieldText(a.triggerChan, fmt.Sprintf("D%d", enabled[0]))
}

func (a *app) updateChannelAvailability() {
	d, haveDevice := a.selectedDevice()
	if a.threshold != nil {
		supported := haveDevice && config.ThresholdForDevice(d.Kind)
		a.threshold.SetEnabled(supported)
		switch {
		case !haveDevice:
			a.setFieldTextSilent(a.threshold, "未连接")
		case supported:
			if a.cfg.Capture.Digital.ThresholdVolts == 0 {
				a.cfg.Capture.Digital.ThresholdVolts = 3.3
			}
			a.setFieldTextSilent(a.threshold, thresholdLabel(a.cfg.Capture.Digital.ThresholdVolts))
		default:
			a.cfg.Capture.Digital.ThresholdVolts = 0
			a.setFieldTextSilent(a.threshold, "Fixed (Logic 8)")
		}
	}
	if a.analogRate != nil {
		a.analogRate.SetEnabled(a.caps().AnalogChannels > 0)
	}
}

func (a *app) setChannelEnabled(analog bool, index int, enabled bool) {
	ch := a.findMutableChannel(analog, index)
	if ch == nil {
		return
	}
	ch.Enabled = enabled
	if enabled {
		if analog && a.cfg.Capture.Analog.SampleRate == 0 {
			a.cfg.Capture.Analog.SampleRate = 1_000_000
			a.localLog("INFO", "启用模拟通道时模拟采样率为空，已默认设为 1000000 Hz")
		}
		if !analog && a.cfg.Capture.Digital.SampleRate == 0 {
			a.cfg.Capture.Digital.SampleRate = 10_000_000
			a.localLog("INFO", "启用数字通道时数字采样率为空，已默认设为 10000000 Hz")
		}
	}
	a.refreshCells(analog)
	a.coerceRates()
}

func (a *app) setChannelName(analog bool, index int, name string) {
	if ch := a.findMutableChannel(analog, index); ch != nil {
		ch.Name = name
	}
}

func (a *app) findMutableChannel(analog bool, index int) *config.ChannelConfig {
	list := &a.cfg.Capture.Digital.Channels
	if analog {
		list = &a.cfg.Capture.Analog.Channels
	}
	for i := range *list {
		if (*list)[i].Index == index {
			return &(*list)[i]
		}
	}
	return nil
}

func (a *app) restoreDefaultNames() {
	for i := range a.cfg.Capture.Digital.Channels {
		ch := &a.cfg.Capture.Digital.Channels[i]
		ch.Name = fmt.Sprintf("D%d", ch.Index)
	}
	for i := range a.cfg.Capture.Analog.Channels {
		ch := &a.cfg.Capture.Analog.Channels[i]
		ch.Name = fmt.Sprintf("A%d", ch.Index)
	}
	a.rebuildChannels()
	a.localLog("INFO", "已恢复默认通道名称（D0… / A0…）")
}

func (a *app) saveChannelTemplate() {
	dlg := unison.NewSaveDialog()
	dlg.SetAllowedExtensions(".yaml", "yaml")
	dlg.SetInitialFileName("channel-template.yaml")
	dlg.SetInitialDirectory(a.cfg.Output.Directory)
	if !dlg.RunModal() {
		return
	}
	path := dlg.Path()
	template := config.ChannelTemplate{
		Version: config.Version,
		Digital: a.cfg.Capture.Digital.Channels,
		Analog:  a.cfg.Capture.Analog.Channels,
	}
	data, err := yaml.Marshal(template)
	if err == nil {
		err = os.WriteFile(path, data, 0o644)
	}
	if err != nil {
		a.localLog("ERROR", fmt.Sprintf("保存通道模板 %q 失败: %v", path, err))
		return
	}
	a.localLog("INFO", fmt.Sprintf("通道模板已保存: %s", path))
}

func (a *app) loadChannelTemplate() {
	dlg := unison.NewOpenDialog()
	dlg.SetAllowedExtensions(".yaml", "yaml")
	dlg.SetCanChooseFiles(true)
	dlg.SetCanChooseDirectories(false)
	dlg.SetInitialDirectory(a.cfg.Output.Directory)
	if !dlg.RunModal() {
		return
	}
	path := dlg.Path()
	data, err := os.ReadFile(path)
	if err != nil {
		a.localLog("ERROR", fmt.Sprintf("读取通道模板 %q 失败: %v", path, err))
		return
	}
	var template config.ChannelTemplate
	if err = yaml.Unmarshal(data, &template); err != nil {
		a.localLog("ERROR", fmt.Sprintf("解析通道模板 %q 失败: %v", path, err))
		return
	}
	if len(template.Digital) > 0 {
		a.cfg.Capture.Digital.Channels = template.Digital
	}
	if len(template.Analog) > 0 {
		a.cfg.Capture.Analog.Channels = template.Analog
	}
	a.rebuildChannels()
	a.localLog("INFO", fmt.Sprintf("通道模板已加载: %s", path))
}

func findChannel(list []config.ChannelConfig, index int) config.ChannelConfig {
	for _, ch := range list {
		if ch.Index == index {
			return ch
		}
	}
	return config.ChannelConfig{Index: index, Name: fmt.Sprintf("%d", index)}
}

func ensureChannelList(list []config.ChannelConfig, count int, prefix string) []config.ChannelConfig {
	byIndex := make(map[int]config.ChannelConfig, len(list))
	for _, ch := range list {
		if ch.Index >= 0 {
			byIndex[ch.Index] = ch
		}
	}
	out := make([]config.ChannelConfig, 0, len(list)+count)
	for i := 0; i < count; i++ {
		ch, ok := byIndex[i]
		if !ok {
			ch = config.ChannelConfig{Index: i}
		}
		if ch.Name == "" {
			ch.Name = fmt.Sprintf("%s%d", prefix, i)
		}
		out = append(out, ch)
	}
	var extras []config.ChannelConfig
	for _, ch := range list {
		if ch.Index >= count {
			if ch.Name == "" {
				ch.Name = fmt.Sprintf("%s%d", prefix, ch.Index)
			}
			extras = append(extras, ch)
		}
	}
	sort.Slice(extras, func(i, j int) bool { return extras[i].Index < extras[j].Index })
	return append(out, extras...)
}
