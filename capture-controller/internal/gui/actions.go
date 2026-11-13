package gui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/richardwilkes/toolbox/v2/geom"
	"github.com/richardwilkes/unison"
	"github.com/richardwilkes/unison/enums/align"
	"github.com/richardwilkes/unison/enums/check"

	"github.com/w52bai/saleae-auto/capture-controller/internal/config"
	"github.com/w52bai/saleae-auto/capture-controller/internal/core"
)

func (a *app) applyConfigToWidgets() {
	cfg := a.cfg
	a.setFieldText(a.addressField, cfg.Logic2.Address)
	a.setFieldText(a.digitalRate, formatRate(cfg.Capture.Digital.SampleRate))
	a.setFieldText(a.analogRate, formatRate(cfg.Capture.Analog.SampleRate))
	a.setFieldText(a.threshold, thresholdLabel(cfg.Capture.Digital.ThresholdVolts))
	a.setFieldText(a.durationField, formatSeconds(cfg.Capture.DurationSeconds))
	a.setFieldText(a.triggerType, triggerLabel(cfg.Capture.Trigger.Type))
	a.setFieldText(a.triggerChan, fmt.Sprintf("D%d", cfg.Capture.Trigger.ChannelIndex))
	a.setFieldText(a.afterTrigger, formatSeconds(cfg.Capture.Trigger.AfterTriggerSeconds))
	a.setFieldText(a.minPulse, formatSeconds(cfg.Capture.Trigger.MinPulseWidth))
	a.setFieldText(a.maxPulse, formatSeconds(cfg.Capture.Trigger.MaxPulseWidth))
	a.setFieldText(a.outDirField, cfg.Output.Directory)
	a.setFieldText(a.filenameField, cfg.Output.Filename)
	if a.autoSave != nil {
		a.autoSave.State = checkState(cfg.Output.AutoSave)
	}
	if a.overwrite != nil {
		a.overwrite.State = checkState(cfg.Output.Overwrite)
	}
	a.modeValue = cfg.CaptureMode()
	a.bufferMB = cfg.Capture.BufferSizeMB
	a.setFieldText(a.bufferField, formatGBValue(a.bufferMB))
	a.setToggleStyle(a.trimToggle, cfg.Capture.TrimDataSeconds > 0)
	a.rebuildTrimValue()
	a.setToggleStyle(a.glitchToggle, cfg.Capture.Digital.GlitchFilterSeconds > 0)
	a.rebuildGlitchValue()
	a.updateDeviceField()
	a.updateDeviceInfo()
	a.updateChannelAvailability()
	a.updateModeUI()
	a.updatePreview()
}

func (a *app) collectConfig() (config.Config, error) {
	cfg := a.cfg
	cfg.Logic2.Address = strings.TrimSpace(a.addressField.Text())
	if cfg.Logic2.Address == "" {
		return cfg, fmt.Errorf("Automation 地址不能为空")
	}
	digitalRate, err := parseRateLabel(a.digitalRate.Text())
	if err != nil {
		return cfg, err
	}
	analogRate, err := parseRateLabel(a.analogRate.Text())
	if err != nil {
		return cfg, err
	}
	cfg.Capture.Digital.SampleRate = digitalRate
	cfg.Capture.Analog.SampleRate = analogRate

	cfg.Capture.Digital.GlitchFilterSeconds = 0
	if a.glitchField != nil {
		value, ferr := parseFloat(a.glitchField.Text(), "毛刺过滤脉宽")
		if ferr != nil {
			return cfg, ferr
		}
		if value < 0 {
			return cfg, fmt.Errorf("毛刺过滤脉宽不能为负数")
		}
		cfg.Capture.Digital.GlitchFilterSeconds = value * glitchMultiplier(a.glitchUnit.Text())
	}
	buffer, err := parseBufferGB(a.bufferField.Text())
	if err != nil {
		return cfg, err
	}
	cfg.Capture.BufferSizeMB = buffer
	a.bufferMB = buffer

	threshold := 0.0
	if config.ThresholdForDevice(a.caps().Kind) {
		threshold, err = thresholdValue(a.threshold.Text())
		if err != nil {
			return cfg, err
		}
	}
	cfg.Capture.Digital.ThresholdVolts = threshold

	cfg.Capture.Mode = a.modeValue
	if cfg.CaptureMode() == "" {
		cfg.Capture.Mode = config.ModeManual
	}
	if cfg.CaptureMode() == config.ModeTimed {
		duration, ferr := parseFloat(a.durationField.Text(), "采集时长")
		if ferr != nil {
			return cfg, ferr
		}
		if duration <= 0 {
			return cfg, fmt.Errorf("Timer 模式的停止时间必须大于 0 秒")
		}
		cfg.Capture.DurationSeconds = duration
	}
	if cfg.CaptureMode() == config.ModeDigitalTrigger {
		cfg.Capture.Trigger.Type = triggerFromLabel(a.triggerType.Text())
		channel, ferr := parseTriggerChannel(a.triggerChan.Text())
		if ferr != nil {
			return cfg, ferr
		}
		cfg.Capture.Trigger.ChannelIndex = channel
		after, ferr := parseFloat(a.afterTrigger.Text(), "触发后采集时长")
		if ferr != nil {
			return cfg, ferr
		}
		if after < 0 {
			return cfg, fmt.Errorf("触发后采集时长不能为负数")
		}
		cfg.Capture.Trigger.AfterTriggerSeconds = after
		if a.pulseTrigger() {
			minPulse, ferr := parseFloat(a.minPulse.Text(), "最小脉宽")
			if ferr != nil {
				return cfg, ferr
			}
			maxPulse, ferr := parseFloat(a.maxPulse.Text(), "最大脉宽")
			if ferr != nil {
				return cfg, ferr
			}
			cfg.Capture.Trigger.MinPulseWidth = minPulse
			cfg.Capture.Trigger.MaxPulseWidth = maxPulse
		}
	}

	cfg.Capture.TrimDataSeconds = 0
	if a.trimField != nil {
		trim, ferr := parseFloat(a.trimField.Text(), "裁剪时长")
		if ferr != nil {
			return cfg, ferr
		}
		if trim <= 0 {
			return cfg, fmt.Errorf("裁剪时长必须大于 0 秒")
		}
		cfg.Capture.TrimDataSeconds = trim
	}

	cfg.Output.Directory = strings.TrimSpace(a.outDirField.Text())
	if cfg.Output.Directory == "" {
		return cfg, fmt.Errorf("保存目录不能为空")
	}
	cfg.Output.Filename = strings.TrimSpace(a.filenameField.Text())
	if cfg.Output.Filename == "" {
		return cfg, fmt.Errorf("文件名模板不能为空")
	}
	cfg.Output.AutoSave = a.autoSave.State == check.On
	cfg.Output.Overwrite = a.overwrite.State == check.On

	cfg.Normalize()
	if err = cfg.Validate(); err != nil {
		return cfg, err
	}
	a.cfg = cfg
	return cfg, nil
}

func (a *app) validateForSelected(cfg config.Config) error {
	d, ok := a.selectedDevice()
	if !ok {
		return fmt.Errorf("没有可用设备：请先连接 Logic 2 并刷新设备列表（或在 Mock 模式下启动服务）")
	}
	return cfg.ValidateForDevice(d.Kind)
}

func (a *app) doConnect() {
	a.clearError()
	address := strings.TrimSpace(a.addressField.Text())
	if address == "" {
		a.showError(fmt.Errorf("Automation 地址不能为空"))
		return
	}
	a.cfg.Logic2.Address = address
	a.localLog("INFO", "正在连接 "+address)
	a.async("连接 Logic 2", "连接成功", func(ctx context.Context) error {
		_, err := a.client.Connect(ctx, address)
		return err
	})
}

func (a *app) doRefreshDevices() {
	a.clearError()
	a.localLog("INFO", "正在刷新设备列表")
	a.async("刷新设备", "设备列表已刷新", func(ctx context.Context) error {
		_, err := a.client.RefreshDevices(ctx)
		return err
	})
}

func (a *app) doStart() {
	a.clearError()
	cfg, err := a.collectConfig()
	if err != nil {
		a.showError(err)
		return
	}
	if err = a.validateForSelected(cfg); err != nil {
		a.showError(err)
		return
	}
	deviceID := cfg.Logic2.DeviceID
	if deviceID == "" {
		if d, ok := a.selectedDevice(); ok {
			deviceID = d.ID
		}
	}
	a.localLog("INFO", fmt.Sprintf("请求开始采集：模式=%s 设备=%s 服务=%s", cfg.CaptureMode(), deviceID, a.client.BaseURL))
	a.async("开始采集", "采集已开始", func(ctx context.Context) error {
		_, err := a.client.StartWithConfig(ctx, cfg)
		return err
	})
}

func (a *app) doStop() {
	a.clearError()
	a.localLog("INFO", "请求停止采集并保存")
	a.async("停止并保存", "采集已停止", func(ctx context.Context) error {
		_, err := a.client.Stop(ctx, "")
		return err
	})
}

func (a *app) doPrimaryAction() {
	if a.lastState == core.StateCapturing {
		a.doStop()
		return
	}
	a.doStart()
}

func (a *app) async(label, successMsg string, run func(ctx context.Context) error) {
	if a.busy {
		a.localLog("WARN", label+"：已有操作正在进行，请稍候")
		return
	}
	a.busy = true
	if a.actionBtn != nil {
		a.actionBtn.SetEnabled(false)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		err := run(ctx)
		unison.InvokeTask(func() {
			a.busy = false
			if err != nil {
				a.showError(fmt.Errorf("%s失败: %w", label, err))
			} else {
				a.clearError()
				a.localLog("INFO", successMsg)
			}
			a.refreshStatusNow()
		})
	}()
}

func (a *app) showError(err error) {
	if err == nil {
		return
	}
	a.localError = true
	a.setErrorText(err.Error())
	a.localLog("ERROR", err.Error())
}

func (a *app) clearError() {
	a.localError = false
	a.setErrorText("")
}

func (a *app) setErrorText(text string) {
	if a.errorHost == nil {
		return
	}
	text = strings.TrimSpace(text)
	if text == "-" {
		text = ""
	}
	if a.errorText == text {
		return
	}
	a.errorText = text
	h, v := a.pagePosition()
	a.clearRows(a.errorHost)
	if text == "" {
		a.errorHost.AddChild(a.newLabel("无", a.fonts.small, inkFaint))
	} else {
		for _, line := range wrapLine(text, 42) {
			a.errorHost.AddChild(a.newLabel(line, a.fonts.small, inkRed))
		}
	}
	a.errorHost.MarkForLayoutRecursivelyUpward()
	a.errorHost.MarkForRedraw()
	a.restorePage(h, v)
}

func (a *app) startPolling() {
	a.polling.Store(true)
	a.refreshStatusNow()
	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for a.polling.Load() {
			<-ticker.C
			if !a.polling.Load() {
				return
			}
			a.fetchOnce(3 * time.Second)
		}
	}()
}

func (a *app) refreshStatusNow() {
	go a.fetchOnce(5 * time.Second)
}

func (a *app) fetchOnce(timeout time.Duration) {
	if !a.fetching.CompareAndSwap(false, true) {
		return
	}
	defer a.fetching.Store(false)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	st, err := a.client.Status(ctx)
	if err != nil {
		unison.InvokeTask(func() { a.markOffline(err) })
		return
	}
	entries, lastSeq, _ := a.client.Logs(ctx, a.logSeq.Load())
	unison.InvokeTask(func() {
		a.offline = false
		a.applyStatus(st)
		a.appendLogs(entries)
		if lastSeq > a.logSeq.Load() {
			a.logSeq.Store(lastSeq)
		}
	})
}

func (a *app) markOffline(err error) {
	if !a.polling.Load() {
		return
	}
	if !a.offline {
		a.offline = true
		a.localLog("ERROR", fmt.Sprintf("无法连接常驻服务: %v", err))
	}
	a.setBadge(a.stateBadge, "服务离线", inkRed, inkText)
	a.setBadge(a.connBadge, "未连接", inkRed, inkText)
	a.setLabelText(a.footerService, "● 服务离线")
	a.footerService.OnBackgroundInk = inkRed
	a.footerService.MarkForRedraw()
	if a.actionBtn != nil {
		a.actionBtn.SetEnabled(false)
	}
}

func (a *app) applyStatus(st core.Status) {
	a.applyDevices(st.Devices)

	a.lastState = st.State
	if st.Mock {
		a.setBadge(a.headerMode, "Demo 模式", inkGreen, inkText)
		a.setLabelText(a.footerMode, "Demo 模式")
	} else {
		a.setBadge(a.headerMode, "真实硬件", inkAccent, inkText)
		a.setLabelText(a.footerMode, "真实硬件")
	}

	if st.Connected {
		a.setBadge(a.connBadge, "已连接", inkGreen, inkText)
	} else {
		a.setBadge(a.connBadge, "未连接", inkRed, inkText)
	}
	a.setBadge(a.appVerBadge, "Logic 2: "+shortVersion(st.AppVersion), inkMuted, inkMuted)
	a.setBadge(a.apiVerBadge, "API: "+shortVersion(st.APIVersion), inkMuted, inkMuted)

	var stateBg unison.Color
	switch st.State {
	case core.StateCapturing:
		stateBg = inkAccent
	case core.StateReady, core.StateCompleted:
		stateBg = inkGreen
	case core.StateError:
		stateBg = inkRed
	case core.StateStopping, core.StateSaving:
		stateBg = inkOrange
	default:
		stateBg = inkMuted
	}
	a.setBadge(a.stateBadge, stateText(st.State), stateBg, inkText)
	a.setLabelText(a.taskValue, dash(st.TaskID))
	a.setLabelText(a.elapsedValue, formatDuration(st.ElapsedSeconds))

	saveText, saveInk := saveStageText(st.SaveStage)
	a.setLabelText(a.saveValue, saveText)
	a.saveValue.OnBackgroundInk = saveInk
	a.saveValue.MarkForRedraw()

	savedName := st.SavePath
	if savedName != "" {
		savedName = filepath.Base(savedName)
	}
	a.setFieldTextSilent(a.pathField, dash(savedName))
	if strings.TrimSpace(st.LastError) != "" {
		a.localError = false
		a.setErrorText(st.LastError)
	} else if !a.localError {
		a.setErrorText("")
	}

	a.setLabelText(a.footerService, "● 服务运行中")
	a.footerService.OnBackgroundInk = inkGreen
	a.footerService.MarkForRedraw()

	busyOp := a.busy || st.Operation != "" || st.State == core.StateStopping || st.State == core.StateSaving
	switch st.State {
	case core.StateCapturing:
		a.setActionButton("停止并保存", inkRed, !a.busy)
	case core.StateStopping:
		a.setActionButton("停止中…", inkOrange, false)
	case core.StateSaving:
		a.setActionButton("保存中…", inkOrange, false)
	case core.StateConnecting:
		a.setActionButton("连接中…", inkMuted, false)
	case core.StateDisconnected:
		a.setActionButton("开始采集", inkMuted, false)
	default:
		a.setActionButton("开始采集", inkGreen, !busyOp && st.Connected)
	}
}

func (a *app) setActionButton(label string, bg unison.Color, enabled bool) {
	b := a.actionBtn
	if b == nil {
		return
	}
	if b.Text == nil || b.Text.String() != label {
		b.SetTitle(label)
	}
	b.BackgroundInk = bg
	b.EdgeInk = bg
	b.SetEnabled(enabled)
	b.MarkForLayoutAndRedraw()
}

func shortVersion(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return "-"
	}
	if i := strings.Index(v, " ("); i > 0 {
		return v[:i]
	}
	return v
}

func saveStageText(stage string) (string, unison.Color) {
	switch stage {
	case "saving":
		return "保存中…", inkOrange
	case "saved":
		return "已保存", inkGreen
	case "failed":
		return "保存失败", inkRed
	case "skipped":
		return "未保存", inkMuted
	default:
		return "-", inkText
	}
}

func formatDuration(seconds float64) string {
	if seconds < 0 {
		seconds = 0
	}
	total := int(seconds)
	return fmt.Sprintf("%02d:%02d:%02d", total/3600, (total%3600)/60, total%60)
}

func (a *app) updatePreview() {
	if a.previewField == nil {
		return
	}
	cfg := a.cfg
	dir := strings.TrimSpace(a.outDirField.Text())
	name := strings.TrimSpace(a.filenameField.Text())
	if dir == "" {
		dir = "(未设置目录)"
	}
	if name == "" {
		name = "(未设置文件名)"
	}
	cfg.Output.Directory = dir
	cfg.Output.Filename = name
	a.setFieldTextSilent(a.previewField, cfg.PreviewPath(time.Now()))
}

func (a *app) pulseTrigger() bool {
	t := triggerFromLabel(a.triggerType.Text())
	return t == config.TriggerPulseHigh || t == config.TriggerPulseLow
}

func (a *app) setMode(mode string) {
	if mode == a.modeValue {
		return
	}
	a.modeValue = mode
	a.cfg.Capture.Mode = mode
	a.updateModeUI()
}

func (a *app) updateModeUI() {
	if a.modeValue == "" {
		a.modeValue = config.ModeManual
	}
	a.cfg.Capture.Mode = a.modeValue
	a.refreshModeButtons()
	switch a.modeValue {
	case config.ModeTimed:
		a.setLabelText(a.modeNote, "Timer：到时自动停止并保存，也可提前停止。")
	case config.ModeDigitalTrigger:
		a.setLabelText(a.modeNote, "Trigger：等待触发条件，命中后继续采集设定时长再保存。")
	default:
		a.setLabelText(a.modeNote, "Looping：循环缓冲；停止时保存，缓冲满后覆盖最旧数据。")
	}
	trimText := "Trim data after stopping"
	if a.modeValue == config.ModeDigitalTrigger {
		trimText = "Trim pre-trigger data"
	}
	a.setLabelText(a.trimLabel, trimText)

	h, v := a.pagePosition()
	if a.modeExtra != nil {
		a.clearRows(a.modeExtra)
		switch a.modeValue {
		case config.ModeTimed:
			if a.durationRow != nil {
				a.modeExtra.AddChild(a.durationRow)
			}
		case config.ModeDigitalTrigger:
			if a.triggerSection != nil {
				a.modeExtra.AddChild(a.triggerSection)
			}
			a.updateTriggerUI()
		}
		a.modeExtra.MarkForLayoutRecursivelyUpward()
		a.modeExtra.MarkForRedraw()
	}
	a.restorePage(h, v)
}

func (a *app) refreshModeButtons() {
	selected := channelPalette[0]
	for key, b := range a.modeButtons {
		if key == a.modeValue {
			b.BackgroundInk = selected
			b.OnBackgroundInk = inkCellText
			b.EdgeInk = selected
		} else {
			b.BackgroundInk = inkCardAlt
			b.OnBackgroundInk = inkMuted
			b.EdgeInk = inkBorder
		}
		b.MarkForLayoutAndRedraw()
	}
}

func (a *app) updateTriggerUI() {
	if a.triggerPulseHost == nil || a.pulseRow == nil {
		return
	}
	h, v := a.pagePosition()
	a.clearRows(a.triggerPulseHost)
	if a.pulseTrigger() {
		a.triggerPulseHost.AddChild(a.pulseRow)
	}
	a.triggerPulseHost.MarkForLayoutRecursivelyUpward()
	a.triggerPulseHost.MarkForRedraw()
	a.restorePage(h, v)
}

func (a *app) resetTrigger() {
	a.setFieldText(a.triggerType, "Rising edge")
	a.setFieldText(a.triggerChan, "D0")
	a.setFieldText(a.minPulse, "0")
	a.setFieldText(a.maxPulse, "0")
	a.setFieldText(a.afterTrigger, "0")
	a.cfg.Capture.Trigger.Type = config.TriggerRising
	a.cfg.Capture.Trigger.ChannelIndex = 0
	a.cfg.Capture.Trigger.MinPulseWidth = 0
	a.cfg.Capture.Trigger.MaxPulseWidth = 0
	a.cfg.Capture.Trigger.AfterTriggerSeconds = 0
	a.updateTriggerUI()
}

func (a *app) toggleTrim() {
	on := a.cfg.Capture.TrimDataSeconds <= 0
	if on {
		a.cfg.Capture.TrimDataSeconds = 1
	} else {
		a.cfg.Capture.TrimDataSeconds = 0
	}
	a.setToggleStyle(a.trimToggle, on)
	a.rebuildTrimValue()
}

func (a *app) rebuildTrimValue() {
	if a.trimValueHost == nil {
		return
	}
	h, v := a.pagePosition()
	a.clearRows(a.trimValueHost)
	a.trimField = nil
	if a.cfg.Capture.TrimDataSeconds > 0 {
		a.trimField = a.newField(formatSeconds(a.cfg.Capture.TrimDataSeconds), "1")
		row := unison.NewPanel()
		row.SetLayout(&unison.FlexLayout{Columns: 2, HSpacing: 6, VSpacing: 0})
		row.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
		row.AddChild(a.trimField)
		unit := a.newLabel("s", a.fonts.small, inkMuted)
		unit.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(18, 26), VAlign: align.Middle})
		row.AddChild(unit)
		a.trimValueHost.AddChild(row)
	}
	a.trimValueHost.MarkForLayoutRecursivelyUpward()
	a.trimValueHost.MarkForRedraw()
	a.restorePage(h, v)
}

func (a *app) toggleGlitch() {
	on := a.cfg.Capture.Digital.GlitchFilterSeconds <= 0
	if on {
		a.cfg.Capture.Digital.GlitchFilterSeconds = 1e-6
	} else {
		a.cfg.Capture.Digital.GlitchFilterSeconds = 0
	}
	a.setToggleStyle(a.glitchToggle, on)
	a.rebuildGlitchValue()
}

func (a *app) rebuildGlitchValue() {
	if a.glitchHost == nil {
		return
	}
	h, v := a.pagePosition()
	a.clearRows(a.glitchHost)
	a.glitchField = nil
	a.glitchUnit = nil
	if a.cfg.Capture.Digital.GlitchFilterSeconds > 0 {
		value, unit := glitchDisplay(a.cfg.Capture.Digital.GlitchFilterSeconds)
		a.glitchField = a.newField(value, "1")
		a.glitchUnit = a.choiceField(unit, []string{"ns", "us", "ms"})
		a.glitchUnit.SetLayoutData(&unison.FlexLayoutData{MinSize: geom.NewSize(78, 26), VAlign: align.Middle})
		row := unison.NewPanel()
		row.SetLayout(&unison.FlexLayout{Columns: 2, HSpacing: 6, VSpacing: 0})
		row.SetLayoutData(&unison.FlexLayoutData{HAlign: align.Fill, HGrab: true})
		row.AddChild(a.glitchField)
		row.AddChild(a.glitchUnit)
		a.glitchHost.AddChild(row)
	}
	a.glitchHost.MarkForLayoutRecursivelyUpward()
	a.glitchHost.MarkForRedraw()
	a.restorePage(h, v)
}

func (a *app) stepBuffer(deltaMB int) {
	base, err := parseBufferGB(a.bufferField.Text())
	if err != nil {
		base = a.bufferMB
	}
	mb := int64(base) + int64(deltaMB)
	if mb < 1 {
		mb = 1
	}
	if mb > int64(^uint32(0)) {
		mb = int64(^uint32(0))
	}
	a.bufferMB = uint32(mb)
	a.cfg.Capture.BufferSizeMB = a.bufferMB
	a.setFieldText(a.bufferField, formatGBValue(a.bufferMB))
}

func (a *app) chooseOutputDir() {
	dlg := unison.NewOpenDialog()
	dlg.SetCanChooseFiles(false)
	dlg.SetCanChooseDirectories(true)
	dlg.SetAllowsMultipleSelection(false)
	dlg.SetInitialDirectory(a.cfg.Output.Directory)
	if !dlg.RunModal() {
		return
	}
	a.setFieldText(a.outDirField, dlg.Path())
	a.updatePreview()
}

func (a *app) saveConfigFile() {
	a.clearError()
	cfg, err := a.collectConfig()
	if err != nil {
		a.showError(err)
		return
	}
	path := a.opts.ConfigPath
	if path == "" {
		path = "config.yaml"
	}
	if err = config.Save(path, cfg); err != nil {
		a.showError(err)
		return
	}
	a.opts.ConfigPath = path
	a.setFieldText(a.digitalRate, formatRate(cfg.Capture.Digital.SampleRate))
	a.setFieldText(a.analogRate, formatRate(cfg.Capture.Analog.SampleRate))
	a.localLog("INFO", "配置已保存: "+path)
}

func (a *app) reloadConfigFile() {
	a.clearError()
	path := a.opts.ConfigPath
	if path == "" {
		a.showError(fmt.Errorf("没有配置文件路径"))
		return
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		a.showError(err)
		return
	}
	cfg, err := config.Load(abs)
	if err != nil {
		a.showError(err)
		return
	}
	a.cfg = cfg.ResolvePaths(filepath.Dir(abs))
	a.applyConfigToWidgets()
	a.rebuildChannels()
	a.localLog("INFO", "配置已重新载入: "+abs)
}

func (a *app) doCalibrationCheck() {
	if a.busy {
		return
	}
	a.setFieldTextSilent(a.calibrationResult, "正在检查校准缓存...")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		report, err := a.client.Calibration(ctx, nil)
		unison.InvokeTask(func() {
			if err != nil {
				a.setFieldTextSilent(a.calibrationResult, "检查失败: "+err.Error())
				return
			}
			var b strings.Builder
			fmt.Fprintf(&b, "找到 %d 个 .cal 文件", len(report.Files))
			for _, f := range report.Files {
				b.WriteString("\n" + f.Path)
			}
			for _, w := range report.Warnings {
				b.WriteString("\n警告: " + w)
			}
			b.WriteString("\n注意: 存在/复制 .cal 不代表设备已完成校准。")
			a.setFieldTextSilent(a.calibrationResult, b.String())
			a.localLog("INFO", fmt.Sprintf("校准缓存检查完成：%d 个 .cal 文件，%d 条警告", len(report.Files), len(report.Warnings)))
		})
	}()
}

func (a *app) exportLog() {
	dlg := unison.NewSaveDialog()
	dlg.SetAllowedExtensions(".txt", "txt")
	dlg.SetInitialFileName("capture-log.txt")
	dlg.SetInitialDirectory(a.cfg.Output.Directory)
	if !dlg.RunModal() {
		return
	}
	a.logMu.Lock()
	text := strings.Join(a.logLines, "\n")
	a.logMu.Unlock()
	if err := os.WriteFile(dlg.Path(), []byte(text), 0o644); err != nil {
		a.showError(fmt.Errorf("导出日志失败: %w", err))
		return
	}
	a.localLog("INFO", "日志已导出: "+dlg.Path())
}

func parseFloat(text, name string) (float64, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, fmt.Errorf("%s 不能为空", name)
	}
	v, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0, fmt.Errorf("%s %q 不是有效数字", name, text)
	}
	return v, nil
}

func parseTriggerChannel(text string) (int, error) {
	text = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(text, "D"), "d"))
	if text == "" {
		return 0, fmt.Errorf("触发通道不能为空")
	}
	v, err := strconv.Atoi(text)
	if err != nil || v < 0 {
		return 0, fmt.Errorf("触发通道 %q 无效，应为 D0…D15", text)
	}
	return v, nil
}

func thresholdValue(label string) (float64, error) {
	switch strings.TrimSpace(label) {
	case "", "不设置":
		return 0, nil
	case "1.2 V", "1.2 Volts":
		return 1.2, nil
	case "1.8 V", "1.8 Volts":
		return 1.8, nil
	case "3.3 V", "3.3 Volts":
		return 3.3, nil
	default:
		return 0, fmt.Errorf("数字电平阈值 %q 无效，可选：1.2 / 1.8 / 3.3 Volts", label)
	}
}
