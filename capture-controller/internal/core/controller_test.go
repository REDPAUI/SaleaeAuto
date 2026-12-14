package core

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/w52bai/saleae-auto/capture-controller/internal/config"
	"github.com/w52bai/saleae-auto/capture-controller/internal/logging"
	"github.com/w52bai/saleae-auto/capture-controller/internal/saleae"
)

type fakeBackend struct {
	mu        sync.Mutex
	devices   []saleae.Device
	startErr  error
	stopErr   error
	waitErr   error
	saveErr   error
	waitBlock bool
	waitDelay time.Duration
	release   chan struct{}
	calls     []string
	savedPath string
	startCfg  config.Config
	nextID    uint64
}

func newFakeBackend() *fakeBackend {
	return &fakeBackend{
		devices: []saleae.Device{
			{ID: "sim-1", Kind: config.DevicePro16, Model: "Logic Pro 16（模拟）", Simulation: true},
			{ID: "phys-1", Kind: config.DevicePro8, Model: "Logic Pro 8"},
		},
		release: make(chan struct{}),
	}
}

func (f *fakeBackend) record(name string) {
	f.calls = append(f.calls, name)
}

func (f *fakeBackend) count(name string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if c == name {
			n++
		}
	}
	return n
}

func (f *fakeBackend) order() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func (f *fakeBackend) Mock() bool { return false }

func (f *fakeBackend) Connect(ctx context.Context, address string) (saleae.AppInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record("Connect")
	return saleae.AppInfo{APIMajor: 1, AppVersion: "Fake Logic 2"}, nil
}

func (f *fakeBackend) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record("CloseBackend")
	return nil
}

func (f *fakeBackend) GetDevices(ctx context.Context, includeSimulation bool) ([]saleae.Device, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record("GetDevices")
	return append([]saleae.Device(nil), f.devices...), nil
}

func (f *fakeBackend) StartCapture(ctx context.Context, cfg config.Config, deviceID string) (uint64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record("StartCapture")
	if f.startErr != nil {
		return 0, f.startErr
	}
	f.startCfg = cfg
	f.nextID++
	return f.nextID, nil
}

func (f *fakeBackend) StopCapture(ctx context.Context, captureID uint64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record("StopCapture")
	return f.stopErr
}

func (f *fakeBackend) WaitCapture(ctx context.Context, captureID uint64) error {
	f.mu.Lock()
	f.record("WaitCapture")
	block, delay, waitErr := f.waitBlock, f.waitDelay, f.waitErr
	release := f.release
	f.mu.Unlock()
	if block {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-release:
			return waitErr
		}
	}
	if delay > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
	return waitErr
}

func (f *fakeBackend) SaveCapture(ctx context.Context, captureID uint64, path string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record("SaveCapture")
	if f.saveErr != nil {
		return "", f.saveErr
	}
	f.savedPath = path
	return path, nil
}

func (f *fakeBackend) CloseCapture(ctx context.Context, captureID uint64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record("CloseCapture")
	return nil
}

func testConfig(t *testing.T) config.Config {
	t.Helper()
	cfg := config.Default()
	cfg.Output.Directory = t.TempDir()
	cfg.Output.Filename = "cap_{timestamp}.sal"
	cfg.Capture.Digital.SampleRate = 1_000_000
	return cfg
}

func newTestController(t *testing.T, cfg config.Config) (*Controller, *fakeBackend) {
	t.Helper()
	backend := newFakeBackend()
	ctrl := New(backend, cfg, logging.New("", "debug"))
	if err := ctrl.Connect(context.Background(), "127.0.0.1:10430"); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	return ctrl, backend
}

func waitFor(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("等待超时: %s", what)
}

func TestManualStartStopSavesOnce(t *testing.T) {
	cfg := testConfig(t)
	ctrl, backend := newTestController(t, cfg)

	if err := ctrl.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	st := ctrl.Status()
	if st.State != StateCapturing || st.TaskID == "" || st.CaptureID == 0 {
		t.Fatalf("开始后状态异常: %+v", st)
	}
	if st.DeviceKind != config.DevicePro8 {
		t.Fatalf("应优先选择真实设备，得到 %q", st.DeviceKind)
	}

	if err := ctrl.Start(context.Background()); err == nil || !strings.Contains(err.Error(), "已有采集") {
		t.Fatalf("重复 Start 应失败，得到: %v", err)
	}

	if err := ctrl.Stop(context.Background(), ""); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	st = ctrl.Status()
	if st.State != StateCompleted {
		t.Fatalf("停止后状态 = %s，期望 COMPLETED（错误: %s）", st.State, st.LastError)
	}
	if st.SaveStage != "saved" || !strings.HasSuffix(st.SavePath, ".sal") {
		t.Fatalf("保存状态异常: stage=%q path=%q", st.SaveStage, st.SavePath)
	}
	if backend.count("StopCapture") != 1 || backend.count("SaveCapture") != 1 || backend.count("CloseCapture") != 1 {
		t.Fatalf("调用次数异常: %v", backend.order())
	}

	if err := ctrl.Stop(context.Background(), ""); !errors.Is(err, ErrNotCapturing) {
		t.Fatalf("重复 Stop 应返回 ErrNotCapturing，得到: %v", err)
	}
	if backend.count("SaveCapture") != 1 {
		t.Fatalf("SaveCapture 被调用了 %d 次", backend.count("SaveCapture"))
	}
}

func TestTimedCaptureCompletesAndSaves(t *testing.T) {
	cfg := testConfig(t)
	cfg.Capture.Mode = config.ModeTimed
	cfg.Capture.DurationSeconds = 0.05
	ctrl, backend := newTestController(t, cfg)
	backend.waitDelay = 20 * time.Millisecond

	if err := ctrl.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitFor(t, 2*time.Second, "timed 采集完成", func() bool {
		return ctrl.Status().State == StateCompleted
	})
	if backend.count("StopCapture") != 0 {
		t.Fatalf("定时采集应通过 WaitCapture 完成，不应调用 StopCapture: %v", backend.order())
	}
	if backend.count("SaveCapture") != 1 || backend.count("CloseCapture") != 1 {
		t.Fatalf("调用异常: %v", backend.order())
	}
	if ctrl.Status().SaveStage != "saved" {
		t.Fatalf("保存状态: %+v", ctrl.Status())
	}
}

func TestSaveFailureReportsError(t *testing.T) {
	cfg := testConfig(t)
	ctrl, backend := newTestController(t, cfg)
	backend.saveErr = errors.New("磁盘已满")

	if err := ctrl.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	err := ctrl.Stop(context.Background(), "")
	if err == nil || !strings.Contains(err.Error(), "磁盘已满") {
		t.Fatalf("Stop 应返回保存错误，得到: %v", err)
	}
	st := ctrl.Status()
	if st.State != StateError || st.SaveStage != "failed" {
		t.Fatalf("保存失败后状态异常: %+v", st)
	}
	if backend.count("CloseCapture") != 1 {
		t.Fatalf("保存失败后仍应 CloseCapture: %v", backend.order())
	}
}

func TestEarlyStopTriggerWaitsBeforeStop(t *testing.T) {
	cfg := testConfig(t)
	cfg.Capture.Mode = config.ModeDigitalTrigger
	cfg.Capture.Trigger.Type = config.TriggerRising
	cfg.Capture.Trigger.ChannelIndex = 0
	ctrl, backend := newTestController(t, cfg)
	backend.waitBlock = true

	if err := ctrl.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitFor(t, time.Second, "WaitCapture 进入阻塞", func() bool { return backend.count("WaitCapture") == 1 })

	if err := ctrl.Stop(context.Background(), ""); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if ctrl.Status().State != StateCompleted {
		t.Fatalf("状态 = %+v", ctrl.Status())
	}
	calls := backend.order()
	waitIdx, stopIdx := -1, -1
	for i, c := range calls {
		if c == "WaitCapture" && waitIdx < 0 {
			waitIdx = i
		}
		if c == "StopCapture" && stopIdx < 0 {
			stopIdx = i
		}
	}
	if waitIdx < 0 || stopIdx < 0 || waitIdx > stopIdx {
		t.Fatalf("应先结束 WaitCapture 再 StopCapture，调用序列: %v", calls)
	}
}

func TestConcurrentStopOnlyOneSucceeds(t *testing.T) {
	cfg := testConfig(t)
	ctrl, backend := newTestController(t, cfg)
	if err := ctrl.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- ctrl.Stop(context.Background(), "")
		}()
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatalf("并发 Stop 成功次数 = %d，期望 1", success)
	}
	if backend.count("StopCapture") != 1 || backend.count("SaveCapture") != 1 {
		t.Fatalf("并发 Stop 调用了多次完成操作: %v", backend.order())
	}
}

func TestStopWithoutAutoSave(t *testing.T) {
	cfg := testConfig(t)
	cfg.Output.AutoSave = false
	ctrl, backend := newTestController(t, cfg)
	if err := ctrl.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := ctrl.Stop(context.Background(), ""); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	st := ctrl.Status()
	if st.State != StateCompleted || st.SaveStage != "skipped" || st.SavePath != "" {
		t.Fatalf("未自动保存时状态异常: %+v", st)
	}
	if backend.count("SaveCapture") != 0 {
		t.Fatalf("AutoSave=false 不应调用 SaveCapture")
	}

	cfg2 := testConfig(t)
	ctrl2, backend2 := newTestController(t, cfg2)
	if err := ctrl2.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	explicit := filepath.Join(t.TempDir(), "显式.sal")
	if err := ctrl2.Stop(context.Background(), explicit); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if backend2.savedPath != explicit {
		t.Fatalf("显式保存路径未被使用: %q", backend2.savedPath)
	}
}

func TestStopDiscardDoesNotSave(t *testing.T) {
	cfg := testConfig(t)
	ctrl, backend := newTestController(t, cfg)
	if err := ctrl.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := ctrl.StopWithOptions(context.Background(), StopOptions{Discard: true}); err != nil {
		t.Fatalf("StopWithOptions: %v", err)
	}
	st := ctrl.Status()
	if st.State != StateCompleted || st.SaveStage != "skipped" || st.SavePath != "" {
		t.Fatalf("丢弃采集后状态异常: %+v", st)
	}
	if backend.count("SaveCapture") != 0 {
		t.Fatalf("Discard=true 不应调用 SaveCapture")
	}
}

func TestStopForceSaveWhenAutoSaveDisabled(t *testing.T) {
	cfg := testConfig(t)
	cfg.Output.AutoSave = false
	ctrl, backend := newTestController(t, cfg)
	if err := ctrl.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := ctrl.StopWithOptions(context.Background(), StopOptions{ForceSave: true}); err != nil {
		t.Fatalf("StopWithOptions: %v", err)
	}
	st := ctrl.Status()
	if st.State != StateCompleted || st.SaveStage != "saved" || !strings.HasSuffix(st.SavePath, ".sal") {
		t.Fatalf("强制保存后状态异常: %+v", st)
	}
	if backend.count("SaveCapture") != 1 {
		t.Fatalf("ForceSave=true 应调用 SaveCapture")
	}
}

func TestWaitErrorMovesToError(t *testing.T) {
	cfg := testConfig(t)
	cfg.Capture.Mode = config.ModeTimed
	cfg.Capture.DurationSeconds = 10
	ctrl, backend := newTestController(t, cfg)
	backend.waitDelay = 10 * time.Millisecond
	backend.waitErr = errors.New("USB 读取超时")

	if err := ctrl.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitFor(t, 2*time.Second, "WaitCapture 错误", func() bool { return ctrl.Status().State == StateError })
	if !strings.Contains(ctrl.Status().LastError, "USB") {
		t.Fatalf("错误信息未保留: %q", ctrl.Status().LastError)
	}
	if backend.count("SaveCapture") != 0 {
		t.Fatalf("等待失败的采集不应保存")
	}
	waitFor(t, time.Second, "失败后 CloseCapture", func() bool { return backend.count("CloseCapture") == 1 })
}

func TestStartRejectsUnsupportedConfig(t *testing.T) {
	cfg := testConfig(t)
	cfg.Capture.Digital.Channels = append(cfg.Capture.Digital.Channels,
		config.ChannelConfig{Index: 9, Enabled: true, Name: "D9"})
	ctrl, backend := newTestController(t, cfg)
	err := ctrl.Start(context.Background())
	if err == nil || !strings.Contains(err.Error(), "D9") {
		t.Fatalf("应拒绝超出 Pro 8 的通道，得到: %v", err)
	}
	if backend.count("StartCapture") != 0 {
		t.Fatalf("校验失败时不应调用 gRPC StartCapture")
	}
	if ctrl.Status().State != StateError {
		t.Fatalf("校验失败后状态 = %s", ctrl.Status().State)
	}
}

func TestApplyConfigBlockedWhileCapturing(t *testing.T) {
	cfg := testConfig(t)
	ctrl, _ := newTestController(t, cfg)
	if err := ctrl.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := ctrl.ApplyConfig(context.Background(), cfg); !errors.Is(err, ErrBusy) {
		t.Fatalf("采集中修改配置应返回 ErrBusy，得到: %v", err)
	}
	if err := ctrl.Stop(context.Background(), ""); err != nil {
		t.Fatalf("Stop: %v", err)
	}
}

func TestDeviceSelection(t *testing.T) {
	cfg := testConfig(t)
	ctrl, _ := newTestController(t, cfg)
	if got := ctrl.Status().DeviceKind; got != config.DevicePro8 {
		t.Fatalf("默认应选择物理设备 Pro 8，得到 %q", got)
	}
	if err := ctrl.SelectDevice("sim-1"); err != nil {
		t.Fatalf("SelectDevice: %v", err)
	}
	st := ctrl.Status()
	if st.DeviceID != "sim-1" || st.DeviceKind != config.DevicePro16 {
		t.Fatalf("设备切换失败: %+v", st)
	}
	if err := ctrl.SelectDevice("missing"); err == nil {
		t.Fatalf("选择不存在的设备应失败")
	}
}

func TestCapturingBlocksConnectAndRefresh(t *testing.T) {
	cfg := testConfig(t)
	ctrl, _ := newTestController(t, cfg)
	if err := ctrl.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = ctrl.Stop(context.Background(), "") }()
	if err := ctrl.Connect(context.Background(), "127.0.0.1:10430"); !errors.Is(err, ErrBusy) {
		t.Fatalf("采集中 Connect 应返回 ErrBusy，得到: %v", err)
	}
	if err := ctrl.RefreshDevices(context.Background()); !errors.Is(err, ErrBusy) {
		t.Fatalf("采集中 RefreshDevices 应返回 ErrBusy，得到: %v", err)
	}
}

func TestStatusElapsedAfterCompletion(t *testing.T) {
	cfg := testConfig(t)
	ctrl, _ := newTestController(t, cfg)
	if err := ctrl.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if err := ctrl.Stop(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	st := ctrl.Status()
	if st.ElapsedSeconds <= 0 {
		t.Fatalf("完成后应保留运行时长，得到 %v", st.ElapsedSeconds)
	}
	if st.OutputPreview == "" {
		t.Fatalf("缺少输出路径预览")
	}
	_ = fmt.Sprintf("%v", st)
}
