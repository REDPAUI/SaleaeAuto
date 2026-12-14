package core

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/w52bai/saleae-auto/capture-controller/internal/config"
)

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

// StopOptions controls what happens after the capture is stopped.
type StopOptions struct {
	// SavePath overrides the configured output path when non-empty.
	SavePath string
	// Discard stops without saving, regardless of auto_save or SavePath.
	Discard bool
	// ForceSave saves even when output.auto_save is false.
	ForceSave bool
}

// Stop stops the active capture and saves it according to the configured
// auto_save and output filename. It keeps the original call contract.
func (c *Controller) Stop(ctx context.Context, savePath string) error {
	return c.StopWithOptions(ctx, StopOptions{SavePath: savePath})
}

// StopWithOptions stops the active capture and applies the requested save
// behavior. An empty SavePath uses output.auto_save unless ForceSave is set.
func (c *Controller) StopWithOptions(ctx context.Context, opts StopOptions) error {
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
	return c.complete(s, opts)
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
	if err := c.complete(s, StopOptions{}); err != nil {
		c.log.Errorf("自动完成采集失败（任务=%s）: %v", s.taskID, err)
	}
}

// complete saves and closes a capture. It is only called by the goroutine or
// call path that owns the session's completion.
func (c *Controller) complete(s *session, opts StopOptions) error {
	cfg := c.Config()
	savePath := opts.SavePath
	if opts.Discard {
		savePath = ""
	} else if savePath == "" && (opts.ForceSave || cfg.Output.AutoSave) {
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
		if opts.Discard {
			c.log.Infof("采集已结束，本次数据未保存（任务=%s）", s.taskID)
		} else {
			c.log.Infof("采集已结束，未启用自动保存（任务=%s）", s.taskID)
		}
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
