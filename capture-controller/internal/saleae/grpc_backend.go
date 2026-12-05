package saleae

import (
	"context"
	"fmt"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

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
