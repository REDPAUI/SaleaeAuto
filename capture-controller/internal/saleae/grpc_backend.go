package saleae

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	"github.com/w52bai/saleae-auto/capture-controller/internal/config"
	"github.com/w52bai/saleae-auto/capture-controller/internal/saleae/pb"
)

// GRPCBackend talks to the Logic 2 GUI Automation Server.
type GRPCBackend struct {
	mu     sync.Mutex
	conn   *grpc.ClientConn
	client pb.ManagerClient
}

// NewGRPCBackend creates a backend; call Connect before use.
func NewGRPCBackend() *GRPCBackend { return &GRPCBackend{} }

// Mock reports false.
func (b *GRPCBackend) Mock() bool { return false }

// Connect dials the automation server and verifies the API major version.
func (b *GRPCBackend) Connect(ctx context.Context, address string) (AppInfo, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closeLocked()

	conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return AppInfo{}, fmt.Errorf("创建 gRPC 连接失败（%s）: %w", address, err)
	}
	client := pb.NewManagerClient(conn)
	reply, err := client.GetAppInfo(ctx, &pb.GetAppInfoRequest{})
	if err != nil {
		_ = conn.Close()
		return AppInfo{}, wrapRPCError("GetAppInfo", err)
	}
	info := AppInfo{
		AppVersion: reply.GetAppInfo().GetApplicationVersion(),
		LaunchPID:  reply.GetAppInfo().GetLaunchPid(),
	}
	if v := reply.GetAppInfo().GetApiVersion(); v != nil {
		info.APIMajor, info.APIMinor, info.APIPatch = v.GetMajor(), v.GetMinor(), v.GetPatch()
	}
	// The official protocol promises compatibility only within a major version.
	if info.APIMajor != supportedAPIMajor {
		_ = conn.Close()
		return AppInfo{}, fmt.Errorf("Logic 2 Automation API 主版本不兼容：服务器 %s，客户端支持 1.x（请升级 Logic 2 或本工具）", info.String())
	}
	b.conn = conn
	b.client = client
	return info, nil
}

const supportedAPIMajor uint32 = 1

// Close releases the gRPC connection.
func (b *GRPCBackend) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	err := b.closeLocked()
	return err
}

func (b *GRPCBackend) closeLocked() error {
	if b.conn == nil {
		return nil
	}
	err := b.conn.Close()
	b.conn = nil
	b.client = nil
	return err
}

func (b *GRPCBackend) stub() (pb.ManagerClient, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.client == nil {
		return nil, fmt.Errorf("尚未连接 Logic 2 Automation Server")
	}
	return b.client, nil
}

// GetDevices lists devices from Logic 2.
func (b *GRPCBackend) GetDevices(ctx context.Context, includeSimulation bool) ([]Device, error) {
	client, err := b.stub()
	if err != nil {
		return nil, err
	}
	reply, err := client.GetDevices(ctx, &pb.GetDevicesRequest{IncludeSimulationDevices: includeSimulation})
	if err != nil {
		return nil, wrapRPCError("GetDevices", err)
	}
	out := make([]Device, 0, len(reply.GetDevices()))
	for _, d := range reply.GetDevices() {
		out = append(out, Device{
			ID:         d.GetDeviceId(),
			Kind:       KindFromProto(d.GetDeviceType()),
			Model:      ProtoTypeName(d.GetDeviceType()),
			Type:       d.GetDeviceType().String(),
			Simulation: d.GetIsSimulation(),
		})
	}
	return out, nil
}

// StartCapture starts a capture using the official oneof layout.
func (b *GRPCBackend) StartCapture(ctx context.Context, cfg config.Config, deviceID string) (uint64, error) {
	client, err := b.stub()
	if err != nil {
		return 0, err
	}
	req, err := buildStartRequest(cfg, deviceID)
	if err != nil {
		return 0, err
	}
	reply, err := client.StartCapture(ctx, req)
	if err != nil {
		return 0, wrapRPCError("StartCapture", err)
	}
	return reply.GetCaptureInfo().GetCaptureId(), nil
}

// StopCapture stops a running capture.
func (b *GRPCBackend) StopCapture(ctx context.Context, captureID uint64) error {
	client, err := b.stub()
	if err != nil {
		return err
	}
	_, err = client.StopCapture(ctx, &pb.StopCaptureRequest{CaptureId: captureID})
	if err != nil {
		return wrapRPCError("StopCapture", err)
	}
	return nil
}

// WaitCapture blocks until the capture ends or ctx is canceled.
func (b *GRPCBackend) WaitCapture(ctx context.Context, captureID uint64) error {
	client, err := b.stub()
	if err != nil {
		return err
	}
	_, err = client.WaitCapture(ctx, &pb.WaitCaptureRequest{CaptureId: captureID})
	if err != nil {
		return wrapRPCError("WaitCapture", err)
	}
	return nil
}

// SaveCapture writes the .sal file. Logic 2 writes exactly the given path.
func (b *GRPCBackend) SaveCapture(ctx context.Context, captureID uint64, path string) (string, error) {
	client, err := b.stub()
	if err != nil {
		return "", err
	}
	_, err = client.SaveCapture(ctx, &pb.SaveCaptureRequest{CaptureId: captureID, Filepath: path})
	if err != nil {
		return "", wrapRPCError("SaveCapture", err)
	}
	return path, nil
}

// CloseCapture releases the capture.
func (b *GRPCBackend) CloseCapture(ctx context.Context, captureID uint64) error {
	client, err := b.stub()
	if err != nil {
		return err
	}
	_, err = client.CloseCapture(ctx, &pb.CloseCaptureRequest{CaptureId: captureID})
	if err != nil {
		return wrapRPCError("CloseCapture", err)
	}
	return nil
}

func buildStartRequest(cfg config.Config, deviceID string) (*pb.StartCaptureRequest, error) {
	digital := cfg.EnabledDigitalChannels()
	analog := cfg.EnabledAnalogChannels()
	if len(digital) == 0 && len(analog) == 0 {
		return nil, fmt.Errorf("至少需要启用一个通道")
	}
	digital32 := make([]uint32, len(digital))
	for i, v := range digital {
		digital32[i] = uint32(v)
	}
	analog32 := make([]uint32, len(analog))
	for i, v := range analog {
		analog32[i] = uint32(v)
	}

	dev := &pb.LogicDeviceConfiguration{
		EnabledChannels: &pb.LogicDeviceConfiguration_LogicChannels{
			LogicChannels: &pb.LogicChannels{DigitalChannels: digital32, AnalogChannels: analog32},
		},
		DigitalSampleRate:     cfg.Capture.Digital.SampleRate,
		AnalogSampleRate:      cfg.Capture.Analog.SampleRate,
		DigitalThresholdVolts: cfg.Capture.Digital.ThresholdVolts,
	}
	if len(digital) == 0 {
		dev.DigitalSampleRate = 0
	}
	if len(analog) == 0 {
		dev.AnalogSampleRate = 0
	}
	if cfg.Capture.Digital.GlitchFilterSeconds > 0 {
		for _, idx := range digital {
			dev.GlitchFilters = append(dev.GlitchFilters, &pb.GlitchFilterEntry{
				ChannelIndex:      uint32(idx),
				PulseWidthSeconds: cfg.Capture.Digital.GlitchFilterSeconds,
			})
		}
	}

	capture := &pb.CaptureConfiguration{BufferSizeMegabytes: cfg.Capture.BufferSizeMB}
	trim := cfg.TrimDataSecondsValue()
	switch cfg.CaptureMode() {
	case config.ModeManual:
		mode := &pb.ManualCaptureMode{}
		if trim != nil {
			mode.TrimDataSeconds = *trim
		}
		capture.CaptureMode = &pb.CaptureConfiguration_ManualCaptureMode{ManualCaptureMode: mode}
	case config.ModeTimed:
		mode := &pb.TimedCaptureMode{DurationSeconds: cfg.Capture.DurationSeconds}
		if trim != nil {
			mode.TrimDataSeconds = *trim
		}
		capture.CaptureMode = &pb.CaptureConfiguration_TimedCaptureMode{TimedCaptureMode: mode}
	case config.ModeDigitalTrigger:
		mode := &pb.DigitalTriggerCaptureMode{
			TriggerType:         triggerTypeProto(cfg.Capture.Trigger.Type),
			TriggerChannelIndex: uint32(cfg.Capture.Trigger.ChannelIndex),
			AfterTriggerSeconds: cfg.Capture.Trigger.AfterTriggerSeconds,
		}
		switch cfg.Capture.Trigger.Type {
		case config.TriggerPulseHigh, config.TriggerPulseLow:
			mode.MinPulseWidthSeconds = cfg.Capture.Trigger.MinPulseWidth
			mode.MaxPulseWidthSeconds = cfg.Capture.Trigger.MaxPulseWidth
		}
		if trim != nil {
			mode.TrimDataSeconds = *trim
		}
		for _, linked := range cfg.Capture.Trigger.LinkedChannels {
			state := pb.DigitalTriggerLinkedChannelState_DIGITAL_TRIGGER_LINKED_CHANNEL_STATE_LOW
			if strings.EqualFold(linked.State, "high") {
				state = pb.DigitalTriggerLinkedChannelState_DIGITAL_TRIGGER_LINKED_CHANNEL_STATE_HIGH
			}
			mode.LinkedChannels = append(mode.LinkedChannels, &pb.DigitalTriggerLinkedChannel{
				ChannelIndex: uint32(linked.ChannelIndex),
				State:        state,
			})
		}
		capture.CaptureMode = &pb.CaptureConfiguration_DigitalCaptureMode{DigitalCaptureMode: mode}
	default:
		return nil, fmt.Errorf("不支持的采集模式 %q", cfg.Capture.Mode)
	}

	return &pb.StartCaptureRequest{
		DeviceId:             deviceID,
		DeviceConfiguration:  &pb.StartCaptureRequest_LogicDeviceConfiguration{LogicDeviceConfiguration: dev},
		CaptureConfiguration: capture,
	}, nil
}

func triggerTypeProto(t string) pb.DigitalTriggerType {
	switch t {
	case config.TriggerFalling:
		return pb.DigitalTriggerType_DIGITAL_TRIGGER_TYPE_FALLING
	case config.TriggerPulseHigh:
		return pb.DigitalTriggerType_DIGITAL_TRIGGER_TYPE_PULSE_HIGH
	case config.TriggerPulseLow:
		return pb.DigitalTriggerType_DIGITAL_TRIGGER_TYPE_PULSE_LOW
	default:
		return pb.DigitalTriggerType_DIGITAL_TRIGGER_TYPE_RISING
	}
}

var saleaeErrorPattern = regexp.MustCompile(`^(\d+):\s*(.*)$`)

// RPCError is a Saleae error with its original code preserved.
type RPCError struct {
	Operation   string
	GRPCCode    codes.Code
	SaleaeCode  int
	SaleaeName  string
	Description string
}

func (e *RPCError) Error() string {
	name := e.SaleaeName
	if name == "" {
		name = "UNSPECIFIED"
	}
	return fmt.Sprintf("%s 失败: %s（gRPC=%s，Saleae=%s，错误码=%d）", e.Operation, e.Description, e.GRPCCode, name, e.SaleaeCode)
}

func wrapRPCError(operation string, err error) error {
	st, ok := status.FromError(err)
	if !ok {
		return fmt.Errorf("%s 失败: %w", operation, err)
	}
	rpcErr := &RPCError{
		Operation:   operation,
		GRPCCode:    st.Code(),
		Description: st.Message(),
	}
	if st.Code() == codes.Aborted {
		if m := saleaeErrorPattern.FindStringSubmatch(st.Message()); m != nil {
			rpcErr.SaleaeCode, _ = strconv.Atoi(m[1])
			rpcErr.Description = strings.TrimSpace(m[2])
		}
	}
	rpcErr.SaleaeName = saleaeErrorName(rpcErr.SaleaeCode)
	return rpcErr
}

func saleaeErrorName(code int) string {
	switch code {
	case 1:
		return "INTERNAL_EXCEPTION"
	case 10:
		return "INVALID_REQUEST"
	case 20:
		return "LOAD_CAPTURE_FAILED"
	case 21:
		return "EXPORT_FAILED"
	case 50:
		return "MISSING_DEVICE"
	case 51:
		return "DEVICE_ERROR"
	case 52:
		return "OUT_OF_MEMORY"
	default:
		return "UNSPECIFIED"
	}
}

func trimVersion(major, minor, patch uint32) string {
	return fmt.Sprintf("%d.%d.%d", major, minor, patch)
}
