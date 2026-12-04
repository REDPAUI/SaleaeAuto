// Package saleae implements the Saleae Logic 2 automation backend used by the
// controller. The gRPC bindings come from the official proto/saleae/grpc/saleae.proto
// (Automation API 1.0.0).
package saleae

import (
	"context"

	"github.com/w52bai/saleae-auto/capture-controller/internal/config"
	"github.com/w52bai/saleae-auto/capture-controller/internal/saleae/pb"
)

// AppInfo mirrors the fields of saleae.automation.AppInfo that the UI shows.
type AppInfo struct {
	APIMajor   uint32 `json:"api_major"`
	APIMinor   uint32 `json:"api_minor"`
	APIPatch   uint32 `json:"api_patch"`
	AppVersion string `json:"app_version"`
	LaunchPID  uint64 `json:"launch_pid"`
}

// String renders the API version as major.minor.patch.
func (a AppInfo) String() string {
	return trimVersion(a.APIMajor, a.APIMinor, a.APIPatch)
}

// Device is a connected Logic device, including simulation devices.
type Device struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Model      string `json:"model"`
	Type       string `json:"type"`
	Simulation bool   `json:"is_simulation"`
}

// Backend is the capture engine. Both the real gRPC client and the mock
// implementation satisfy it, and the core state machine only talks to this
// interface.
type Backend interface {
	// Connect establishes a session with the automation server.
	Connect(ctx context.Context, address string) (AppInfo, error)
	// Close releases the connection.
	Close() error
	// GetDevices lists devices. includeSimulation mirrors the official flag.
	GetDevices(ctx context.Context, includeSimulation bool) ([]Device, error)
	// StartCapture starts a capture and returns its id.
	StartCapture(ctx context.Context, cfg config.Config, deviceID string) (uint64, error)
	// StopCapture stops a running capture.
	StopCapture(ctx context.Context, captureID uint64) error
	// WaitCapture blocks until the capture ends on its own.
	WaitCapture(ctx context.Context, captureID uint64) error
	// SaveCapture writes the capture and returns the path actually written.
	SaveCapture(ctx context.Context, captureID uint64, path string) (string, error)
	// CloseCapture releases the capture.
	CloseCapture(ctx context.Context, captureID uint64) error
	// Mock reports whether this backend simulates hardware.
	Mock() bool
}

// KindFromProto maps the official DeviceType enum to our capability key.
func KindFromProto(t pb.DeviceType) string {
	switch t {
	case pb.DeviceType_DEVICE_TYPE_LOGIC_8:
		return config.DeviceLogic8
	case pb.DeviceType_DEVICE_TYPE_LOGIC_PRO_8:
		return config.DevicePro8
	case pb.DeviceType_DEVICE_TYPE_LOGIC_PRO_16:
		return config.DevicePro16
	default:
		return config.DeviceUnknown
	}
}

// ProtoTypeName returns the enum name without the common prefix.
func ProtoTypeName(t pb.DeviceType) string {
	switch t {
	case pb.DeviceType_DEVICE_TYPE_LOGIC_8:
		return "Logic 8"
	case pb.DeviceType_DEVICE_TYPE_LOGIC_PRO_8:
		return "Logic Pro 8"
	case pb.DeviceType_DEVICE_TYPE_LOGIC_PRO_16:
		return "Logic Pro 16"
	case pb.DeviceType_DEVICE_TYPE_LOGIC:
		return "Logic（不支持）"
	case pb.DeviceType_DEVICE_TYPE_LOGIC_4:
		return "Logic 4（不支持）"
	case pb.DeviceType_DEVICE_TYPE_LOGIC_16:
		return "Logic 16（不支持）"
	default:
		return "未知设备"
	}
}
