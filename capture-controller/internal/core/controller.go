// Package core owns the capture state machine shared by the GUI, the HTTP API
// and the CLI.
package core

import (
	"context"
	"errors"
	"fmt"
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
