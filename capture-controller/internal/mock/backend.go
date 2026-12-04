// Package mock provides a hardware-free implementation of saleae.Backend.
// It deliberately never writes a .sal file: saved captures are JSON manifests
// named <capture>.mock.json so they cannot be mistaken for real recordings.
package mock

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/w52bai/saleae-auto/capture-controller/internal/config"
	"github.com/w52bai/saleae-auto/capture-controller/internal/saleae"
)

// Backend is the mock capture engine.
type Backend struct {
	mu        sync.Mutex
	connected bool
	nextID    uint64
	captures  map[uint64]*capture
}

type capture struct {
	cfg      config.Config
	started  time.Time
	stopped  chan struct{}
	stopOnce sync.Once
}

// New creates a mock backend.
func New() *Backend {
	return &Backend{captures: make(map[uint64]*capture)}
}

// Mock reports true.
func (b *Backend) Mock() bool { return true }

// Connect simulates a short connection handshake.
func (b *Backend) Connect(ctx context.Context, address string) (saleae.AppInfo, error) {
	select {
	case <-time.After(150 * time.Millisecond):
	case <-ctx.Done():
		return saleae.AppInfo{}, ctx.Err()
	}
	b.mu.Lock()
	b.connected = true
	b.mu.Unlock()
	return saleae.AppInfo{
		APIMajor: 1, APIMinor: 0, APIPatch: 0,
		AppVersion: "2.4.18 (Demo)",
		LaunchPID:  uint64(os.Getpid()),
	}, nil
}

// Close drops all simulated captures.
func (b *Backend) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.connected = false
	b.captures = make(map[uint64]*capture)
	return nil
}

// GetDevices returns one simulated Logic Pro 16.
func (b *Backend) GetDevices(ctx context.Context, includeSimulation bool) ([]saleae.Device, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.connected {
		return nil, fmt.Errorf("Mock 后端尚未连接")
	}
	if !includeSimulation {
		return nil, nil
	}
	// A stable demo fleet lets the GUI exercise the per-device channel counts
	// without any hardware. The Pro 16 is first so it is selected by default.
	return []saleae.Device{
		{ID: "F4241", Kind: config.DevicePro16, Model: "Logic Pro 16", Type: "DEVICE_TYPE_LOGIC_PRO_16", Simulation: true},
		{ID: "A1008", Kind: config.DeviceLogic8, Model: "Logic 8", Type: "DEVICE_TYPE_LOGIC_8", Simulation: true},
		{ID: "B2008", Kind: config.DevicePro8, Model: "Logic Pro 8", Type: "DEVICE_TYPE_LOGIC_PRO_8", Simulation: true},
	}, nil
}

// StartCapture simulates the capture start latency and returns an id.
func (b *Backend) StartCapture(ctx context.Context, cfg config.Config, deviceID string) (uint64, error) {
	select {
	case <-time.After(300 * time.Millisecond):
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.connected {
		return 0, fmt.Errorf("Mock 后端尚未连接")
	}
	b.nextID++
	c := &capture{cfg: cfg, started: time.Now(), stopped: make(chan struct{})}
	b.captures[b.nextID] = c
	return b.nextID, nil
}

// StopCapture marks the simulated capture stopped.
func (b *Backend) StopCapture(ctx context.Context, captureID uint64) error {
	b.mu.Lock()
	c, ok := b.captures[captureID]
	b.mu.Unlock()
	if !ok {
		return fmt.Errorf("StopCapture: 采集 %d 不存在", captureID)
	}
	c.stopOnce.Do(func() { close(c.stopped) })
	return nil
}

// WaitCapture blocks until the simulated capture ends.
func (b *Backend) WaitCapture(ctx context.Context, captureID uint64) error {
	b.mu.Lock()
	c, ok := b.captures[captureID]
	b.mu.Unlock()
	if !ok {
		return fmt.Errorf("WaitCapture: 采集 %d 不存在", captureID)
	}
	switch c.cfg.CaptureMode() {
	case config.ModeManual:
		return fmt.Errorf("ManualCaptureMode 不使用 WaitCapture（官方 API 约束）")
	case config.ModeTimed:
		timer := time.NewTimer(time.Duration(c.cfg.Capture.DurationSeconds * float64(time.Second)))
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-c.stopped:
			return nil
		case <-timer.C:
			return nil
		}
	default:
		timer := time.NewTimer(2 * time.Second)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-c.stopped:
			return nil
		case <-timer.C:
			return nil
		}
	}
}

// SaveCapture writes a JSON manifest next to the requested .sal path.
func (b *Backend) SaveCapture(ctx context.Context, captureID uint64, path string) (string, error) {
	b.mu.Lock()
	c, ok := b.captures[captureID]
	b.mu.Unlock()
	if !ok {
		return "", fmt.Errorf("SaveCapture: 采集 %d 不存在", captureID)
	}
	select {
	case <-time.After(200 * time.Millisecond):
	case <-ctx.Done():
		return "", ctx.Err()
	}
	mockPath := path
	if strings.HasSuffix(strings.ToLower(mockPath), ".sal") {
		mockPath = mockPath[:len(mockPath)-4]
	}
	mockPath += ".mock.json"
	if err := os.MkdirAll(filepath.Dir(mockPath), 0o755); err != nil {
		return "", fmt.Errorf("创建目录 %q 失败: %w", filepath.Dir(mockPath), err)
	}
	manifest := map[string]any{
		"mock":                true,
		"note":                "模拟采集文件，不是真实 Saleae .sal 数据",
		"capture_id":          captureID,
		"saved_at":            time.Now().Format(time.RFC3339),
		"mode":                c.cfg.CaptureMode(),
		"digital_channels":    c.cfg.EnabledDigitalChannels(),
		"analog_channels":     c.cfg.EnabledAnalogChannels(),
		"digital_sample_rate": c.cfg.Capture.Digital.SampleRate,
		"analog_sample_rate":  c.cfg.Capture.Analog.SampleRate,
		"buffer_size_mb":      c.cfg.Capture.BufferSizeMB,
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return "", fmt.Errorf("序列化模拟采集信息失败: %w", err)
	}
	if err = os.WriteFile(mockPath, data, 0o644); err != nil {
		return "", fmt.Errorf("写入模拟采集文件 %q 失败: %w", mockPath, err)
	}
	return mockPath, nil
}

// CloseCapture forgets the simulated capture.
func (b *Backend) CloseCapture(ctx context.Context, captureID uint64) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.captures, captureID)
	return nil
}
