package core

import (
	"time"

	"github.com/w52bai/saleae-auto/capture-controller/internal/saleae"
)

// Status is the snapshot shared with the GUI and HTTP clients.
type Status struct {
	State          State           `json:"state"`
	Operation      string          `json:"operation,omitempty"`
	Mock           bool            `json:"mock"`
	Connected      bool            `json:"connected"`
	Address        string          `json:"address"`
	AppVersion     string          `json:"app_version,omitempty"`
	APIVersion     string          `json:"api_version,omitempty"`
	LaunchPID      uint64          `json:"launch_pid,omitempty"`
	Devices        []saleae.Device `json:"devices"`
	DeviceID       string          `json:"device_id,omitempty"`
	DeviceKind     string          `json:"device_kind,omitempty"`
	DeviceModel    string          `json:"device_model,omitempty"`
	CaptureID      uint64          `json:"capture_id,omitempty"`
	TaskID         string          `json:"task_id,omitempty"`
	Mode           string          `json:"mode"`
	StartedAt      string          `json:"started_at,omitempty"`
	ElapsedSeconds float64         `json:"elapsed_seconds"`
	SaveStage      string          `json:"save_stage,omitempty"`
	SavePath       string          `json:"save_path,omitempty"`
	LastError      string          `json:"last_error,omitempty"`
	OutputPreview  string          `json:"output_preview"`
	LogSeq         uint64          `json:"log_seq"`
}

// Status returns a consistent snapshot.
func (c *Controller) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	st := Status{
		State:         c.state,
		Operation:     c.operation,
		Mock:          c.backend.Mock(),
		Connected:     c.connected,
		Address:       c.cfg.Logic2.Address,
		AppVersion:    c.appInfo.AppVersion,
		APIVersion:    c.appInfo.String(),
		LaunchPID:     c.appInfo.LaunchPID,
		Devices:       append([]saleae.Device(nil), c.devices...),
		DeviceID:      c.deviceID,
		DeviceKind:    c.deviceKind,
		DeviceModel:   c.deviceModel,
		Mode:          c.cfg.CaptureMode(),
		SaveStage:     c.saveStage,
		LastError:     c.lastError,
		OutputPreview: c.cfg.PreviewPath(now),
		LogSeq:        c.log.LastSeq(),
	}
	if s := c.session; s != nil {
		st.CaptureID = s.captureID
		st.TaskID = s.taskID
		st.Mode = s.mode
		st.StartedAt = s.startedAt.Format(time.RFC3339)
		st.SavePath = s.savePath
		st.ElapsedSeconds = now.Sub(s.startedAt).Seconds()
		if !s.active && !s.endedAt.IsZero() {
			st.ElapsedSeconds = s.endedAt.Sub(s.startedAt).Seconds()
		}
	}
	return st
}
