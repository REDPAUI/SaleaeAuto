// Package core owns the capture state machine shared by the GUI, the HTTP API
// and the CLI.
package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/w52bai/saleae-auto/capture-controller/internal/config"
	"github.com/w52bai/saleae-auto/capture-controller/internal/logging"
	"github.com/w52bai/saleae-auto/capture-controller/internal/saleae"
)

// State is the lifecycle state of the controller.
type State string

const (
	StateDisconnected State = "DISCONNECTED"
	StateConnecting   State = "CONNECTING"
	StateReady        State = "READY"
	StateCapturing    State = "CAPTURING"
	StateStopping     State = "STOPPING"
	StateSaving       State = "SAVING"
	StateCompleted    State = "COMPLETED"
	StateError        State = "ERROR"
)

// Common errors returned to callers.
var (
	ErrBusy          = errors.New("采集正在进行中，无法执行该操作")
	ErrNotConnected  = errors.New("尚未连接 Logic 2 Automation Server")
	ErrNotCapturing  = errors.New("当前没有正在进行的采集")
	ErrFinishing     = errors.New("采集正在停止或保存，请稍候")
	ErrInvalidConfig = errors.New("配置无效")
	ErrNoDevice      = errors.New("没有可用设备")
)

type session struct {
	taskID     string
	captureID  uint64
	mode       string
	startedAt  time.Time
	endedAt    time.Time
	active     bool
	finishing  bool
	savePath   string
	waitCancel context.CancelFunc
	waitDone   chan struct{}
}

// Controller serializes every capture operation and exposes a consistent
// snapshot for the GUI, HTTP API and CLI.
type Controller struct {
	mu          sync.Mutex
	cfg         config.Config
	backend     saleae.Backend
	log         *logging.Logger
	state       State
	connected   bool
	appInfo     saleae.AppInfo
	devices     []saleae.Device
	deviceID    string
	deviceKind  string
	deviceModel string
	session     *session
	lastError   string
	saveStage   string
	operation   string
}

// New creates a controller. The backend must already be chosen (real or mock).
func New(backend saleae.Backend, cfg config.Config, log *logging.Logger) *Controller {
	cfg.Normalize()
	c := &Controller{
		cfg:     cfg,
		backend: backend,
		log:     log,
		state:   StateDisconnected,
	}
	c.selectDeviceLocked()
	return c
}

// Mock reports whether captures are simulated.
func (c *Controller) Mock() bool { return c.backend.Mock() }

// Config returns a copy of the active configuration.
func (c *Controller) Config() config.Config {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg
}

// Logs returns buffered log entries newer than since.
func (c *Controller) Logs(since uint64) []logging.Entry { return c.log.Entries(since) }

// LastLogSeq returns the newest log sequence.
func (c *Controller) LastLogSeq() uint64 { return c.log.LastSeq() }

// ApplyConfig validates and stores a new configuration. If the automation
// address changed, it reconnects. It refuses to change anything while a
// capture is active.
func (c *Controller) ApplyConfig(ctx context.Context, cfg config.Config) error {
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidConfig, err)
	}
	c.mu.Lock()
	if c.isBusyLocked() {
		c.mu.Unlock()
		return ErrBusy
	}
	oldAddress := c.cfg.Logic2.Address
	c.cfg = cfg.Cleaned()
	c.log.SetLevel(cfg.Logging.Level)
	c.selectDeviceLocked()
	c.mu.Unlock()
	if cfg.Logic2.Address != oldAddress {
		return c.Connect(ctx, cfg.Logic2.Address)
	}
	return nil
}

// Connect connects to the Logic 2 automation server and refreshes devices.
func (c *Controller) Connect(ctx context.Context, address string) error {
	c.mu.Lock()
	if c.isBusyLocked() {
		c.mu.Unlock()
		return ErrBusy
	}
	c.state = StateConnecting
	c.operation = "connect"
	c.lastError = ""
	c.mu.Unlock()

	c.log.Infof("正在连接 Logic 2 Automation Server: %s", address)
	info, err := c.backend.Connect(ctx, address)
	if err != nil {
		c.mu.Lock()
		c.state = StateDisconnected
		c.connected = false
		c.operation = ""
		c.lastError = err.Error()
		c.mu.Unlock()
		c.log.Errorf("连接 %s 失败: %v", address, err)
		return err
	}
	devices, err := c.backend.GetDevices(ctx, true)
	if err != nil {
		_ = c.backend.Close()
		c.mu.Lock()
		c.state = StateDisconnected
		c.connected = false
		c.operation = ""
		c.lastError = err.Error()
		c.mu.Unlock()
		c.log.Errorf("读取设备列表失败: %v", err)
		return err
	}
	c.mu.Lock()
	c.cfg.Logic2.Address = address
	c.connected = true
	c.appInfo = info
	c.devices = devices
	c.state = StateReady
	c.operation = ""
	if !deviceExists(devices, c.cfg.Logic2.DeviceID) {
		c.cfg.Logic2.DeviceID = ""
	}
	c.selectDeviceLocked()
	c.mu.Unlock()

	c.log.Infof("已连接 Logic 2 %s（API %s），发现 %d 个设备", info.AppVersion, info.String(), len(devices))
	for _, d := range devices {
		c.log.Infof("设备: %s id=%s 型号=%s 模拟=%t", d.Model, d.ID, d.Kind, d.Simulation)
	}
	return nil
}

// RefreshDevices re-reads the device list from Logic 2.
func (c *Controller) RefreshDevices(ctx context.Context) error {
	c.mu.Lock()
	if c.isBusyLocked() {
		c.mu.Unlock()
		return ErrBusy
	}
	if !c.connected {
		c.mu.Unlock()
		return ErrNotConnected
	}
	c.operation = "devices"
	c.mu.Unlock()

	devices, err := c.backend.GetDevices(ctx, true)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.operation = ""
	if err != nil {
		c.lastError = err.Error()
		c.log.Errorf("刷新设备列表失败: %v", err)
		return err
	}
	c.devices = devices
	if !deviceExists(devices, c.cfg.Logic2.DeviceID) {
		c.cfg.Logic2.DeviceID = ""
	}
	c.selectDeviceLocked()
	c.log.Infof("设备列表已刷新，共 %d 个设备", len(devices))
	return nil
}

// Devices returns the last known device list.
func (c *Controller) Devices() []saleae.Device {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]saleae.Device(nil), c.devices...)
}

// Start begins a capture with the active configuration.
func (c *Controller) Start(ctx context.Context) error {
	c.mu.Lock()
	if c.state == StateCapturing {
		c.mu.Unlock()
		return fmt.Errorf("%w：已有采集正在运行（任务 %s），不能重复开始", ErrBusy, c.session.taskID)
	}
	if c.isBusyLocked() {
		c.mu.Unlock()
		return ErrBusy
	}
	if !c.connected {
		c.mu.Unlock()
		return ErrNotConnected
	}
	cfg := c.cfg
	device, ok := c.selectedDeviceLocked()
	if !ok {
		c.mu.Unlock()
		return fmt.Errorf("%w：请在 Logic 2 中连接设备，或刷新设备列表", ErrNoDevice)
	}
	c.operation = "start"
	c.mu.Unlock()

	defer func() {
		c.mu.Lock()
		c.operation = ""
		c.mu.Unlock()
	}()

	if err := cfg.ValidateForDevice(device.Kind); err != nil {
		c.fail("参数校验失败: " + err.Error())
		c.log.Errorf("开始采集参数校验失败（设备 %s）: %v", device.Model, err)
		return fmt.Errorf("%w: %v", ErrInvalidConfig, err)
	}

	c.log.Infof("开始采集: 设备=%s(%s) 模式=%s 数字通道=%v 模拟通道=%v 数字采样率=%d 模拟采样率=%d 缓冲=%dMB",
		device.Model, device.ID, cfg.CaptureMode(), cfg.EnabledDigitalChannels(), cfg.EnabledAnalogChannels(),
		cfg.Capture.Digital.SampleRate, cfg.Capture.Analog.SampleRate, cfg.Capture.BufferSizeMB)

	startCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	captureID, err := c.backend.StartCapture(startCtx, cfg, device.ID)
	if err != nil {
		c.fail(err.Error())
		c.log.Errorf("StartCapture 失败: %v", err)
		return err
	}

	now := time.Now()
	s := &session{
		taskID:    fmt.Sprintf("C%d-%s", captureID, now.Format("20060102-150405")),
		captureID: captureID,
		mode:      cfg.CaptureMode(),
		startedAt: now,
		active:    true,
	}
	c.mu.Lock()
	c.session = s
	c.state = StateCapturing
	c.lastError = ""
	c.saveStage = ""
	c.mu.Unlock()
	c.log.Infof("采集已开始: 任务=%s capture_id=%d", s.taskID, captureID)

	if s.mode != config.ModeManual {
		waitCtx, waitCancel := context.WithCancel(context.Background())
		s.waitCancel = waitCancel
		s.waitDone = make(chan struct{})
		go c.waitLoop(waitCtx, s)
	}
	return nil
}

// Stop stops the active capture and saves it. An empty savePath uses
// output.auto_save / output.filename. savePath is only used when auto_save is
// false or when the caller explicitly requests a path.
func (c *Controller) Stop(ctx context.Context, savePath string) error {
	c.mu.Lock()
	if c.session == nil || c.state != StateCapturing {
		state := c.state
		c.mu.Unlock()
		if state == StateStopping || state == StateSaving {
			return ErrFinishing
		}
		return ErrNotCapturing
	}
	s := c.session
	if s.finishing {
		c.mu.Unlock()
		return ErrFinishing
	}
	s.finishing = true
	c.state = StateStopping
	c.operation = "stop"
	if s.waitCancel != nil {
		s.waitCancel()
	}
	c.mu.Unlock()

	c.log.Infof("正在停止采集: 任务=%s capture_id=%d", s.taskID, s.captureID)
	if s.waitDone != nil {
		select {
		case <-s.waitDone:
		case <-time.After(10 * time.Second):
			c.log.Warnf("等待 WaitCapture 退出超时（任务=%s），继续执行 StopCapture", s.taskID)
		}
	}

	stopCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := c.backend.StopCapture(stopCtx, s.captureID); err != nil {
		c.log.Errorf("StopCapture 失败: %v", err)
		c.finishError(s, err.Error())
		c.closeCapture(s)
		return err
	}
	c.log.Infof("StopCapture 成功: 任务=%s", s.taskID)
	return c.complete(s, savePath)
}

// waitLoop waits for TimedCaptureMode / DigitalTriggerCaptureMode to finish on
// its own. Only one of waitLoop and Stop ever claims the completion.
func (c *Controller) waitLoop(ctx context.Context, s *session) {
	defer close(s.waitDone)
	err := c.backend.WaitCapture(ctx, s.captureID)
	c.mu.Lock()
	if c.session != s || s.finishing {
		c.mu.Unlock()
		return
	}
	if err != nil {
		if ctx.Err() != nil {
			c.mu.Unlock()
			return
		}
		s.finishing = true
		c.state = StateError
		c.lastError = err.Error()
		c.operation = ""
		c.mu.Unlock()
		c.log.Errorf("WaitCapture 失败（任务=%s）: %v", s.taskID, err)
		c.closeCapture(s)
		return
	}
	s.finishing = true
	if c.cfg.Output.AutoSave {
		c.state = StateSaving
	} else {
		c.state = StateStopping
	}
	c.operation = ""
	c.mu.Unlock()
	c.log.Infof("采集已按模式自动结束: 任务=%s，开始保存/关闭", s.taskID)
	if err := c.complete(s, ""); err != nil {
		c.log.Errorf("自动完成采集失败（任务=%s）: %v", s.taskID, err)
	}
}

// complete saves and closes a capture. It is only called by the goroutine or
// call path that owns the session's completion.
func (c *Controller) complete(s *session, explicitPath string) error {
	cfg := c.Config()
	savePath := explicitPath
	if savePath == "" && cfg.Output.AutoSave {
		savePath = cfg.CapturePath(time.Now())
	}

	saveCtx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	if savePath != "" {
		abs, err := filepath.Abs(savePath)
		if err != nil {
			c.log.Errorf("保存路径 %q 无效: %v", savePath, err)
			c.finishError(s, "保存路径无效: "+err.Error())
			c.closeCapture(s)
			return fmt.Errorf("保存路径无效: %w", err)
		}
		if err = os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			c.log.Errorf("创建保存目录 %q 失败: %v", filepath.Dir(abs), err)
			c.finishError(s, "创建保存目录失败: "+err.Error())
			c.closeCapture(s)
			return fmt.Errorf("创建保存目录 %q 失败: %w", filepath.Dir(abs), err)
		}
		c.setSaveStage("saving")
		c.mu.Lock()
		c.state = StateSaving
		c.mu.Unlock()
		c.log.Infof("正在保存采集到: %s", abs)
		saved, err := c.backend.SaveCapture(saveCtx, s.captureID, abs)
		if err != nil {
			c.log.Errorf("SaveCapture 失败（目标 %s）: %v", abs, err)
			c.finishSaveFailed(s, err.Error())
			c.closeCapture(s)
			return fmt.Errorf("保存失败（目标 %s）: %w", abs, err)
		}
		c.mu.Lock()
		s.savePath = saved
		c.saveStage = "saved"
		c.mu.Unlock()
		c.log.Infof("保存成功: %s", saved)
	} else {
		c.setSaveStage("skipped")
		c.log.Infof("采集已结束，未启用自动保存（任务=%s）", s.taskID)
	}

	c.closeCapture(s)
	c.mu.Lock()
	if c.state != StateError {
		c.state = StateCompleted
	}
	s.active = false
	s.endedAt = time.Now()
	c.operation = ""
	c.mu.Unlock()
	c.log.Infof("采集任务 %s 已结束，用时 %.1f 秒", s.taskID, s.endedAt.Sub(s.startedAt).Seconds())
	return nil
}

func (c *Controller) closeCapture(s *session) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := c.backend.CloseCapture(ctx, s.captureID); err != nil {
		c.log.Warnf("CloseCapture 失败（任务=%s，capture_id=%d）: %v", s.taskID, s.captureID, err)
	}
}

func (c *Controller) fail(message string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.state = StateError
	c.lastError = message
	c.saveStage = ""
}

func (c *Controller) finishError(s *session, message string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.state = StateError
	c.lastError = message
	c.saveStage = "failed"
	s.active = false
	s.endedAt = time.Now()
	c.operation = ""
}

func (c *Controller) finishSaveFailed(s *session, message string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.state = StateError
	c.lastError = "保存失败: " + message
	c.saveStage = "failed"
	s.active = false
	s.endedAt = time.Now()
	c.operation = ""
}

func (c *Controller) setSaveStage(stage string) {
	c.mu.Lock()
	c.saveStage = stage
	c.mu.Unlock()
}

// Shutdown stops any active capture and closes the backend.
func (c *Controller) Shutdown(ctx context.Context) {
	c.mu.Lock()
	active := c.session != nil && c.state == StateCapturing
	c.mu.Unlock()
	if active {
		c.log.Infof("服务关闭前停止正在进行的采集")
		if err := c.Stop(ctx, ""); err != nil {
			c.log.Errorf("关闭前停止采集失败: %v", err)
		}
	}
	if err := c.backend.Close(); err != nil {
		c.log.Warnf("关闭后端连接失败: %v", err)
	}
}

func (c *Controller) isBusyLocked() bool {
	return c.operation != "" || c.state == StateCapturing || c.state == StateStopping || c.state == StateSaving
}

func (c *Controller) selectedDeviceLocked() (saleae.Device, bool) {
	if len(c.devices) == 0 {
		return saleae.Device{}, false
	}
	if c.cfg.Logic2.DeviceID != "" {
		for _, d := range c.devices {
			if d.ID == c.cfg.Logic2.DeviceID {
				return d, true
			}
		}
		return saleae.Device{}, false
	}
	for _, d := range c.devices {
		if !d.Simulation {
			return d, true
		}
	}
	return c.devices[0], true
}

func (c *Controller) selectDeviceLocked() {
	c.deviceID, c.deviceKind, c.deviceModel = "", "", ""
	if d, ok := c.selectedDeviceLocked(); ok {
		c.deviceID = d.ID
		c.deviceKind = d.Kind
		c.deviceModel = d.Model
	}
}

func deviceExists(devices []saleae.Device, id string) bool {
	if id == "" {
		return true
	}
	for _, d := range devices {
		if d.ID == id {
			return true
		}
	}
	return false
}

// SelectDevice changes the device used by the next capture.
func (c *Controller) SelectDevice(deviceID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.isBusyLocked() {
		return ErrBusy
	}
	if !deviceExists(c.devices, deviceID) {
		return fmt.Errorf("设备 ID %q 不在当前设备列表中", deviceID)
	}
	c.cfg.Logic2.DeviceID = deviceID
	c.selectDeviceLocked()
	return nil
}
