package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/w52bai/saleae-auto/capture-controller/internal/calibration"
	"github.com/w52bai/saleae-auto/capture-controller/internal/config"
	"github.com/w52bai/saleae-auto/capture-controller/internal/core"
	"github.com/w52bai/saleae-auto/capture-controller/internal/httpx"
	"github.com/w52bai/saleae-auto/capture-controller/internal/logging"
	"github.com/w52bai/saleae-auto/capture-controller/internal/saleae"
	"github.com/w52bai/saleae-auto/capture-controller/internal/session"
)

// Client is the HTTP client used by the GUI and CLI.
type Client struct {
	BaseURL string
	HTTP    *http.Client
}

// NewClient builds a client for host:port or an http:// URL.
func NewClient(address string) *Client {
	base := strings.TrimRight(address, "/")
	if !strings.Contains(base, "://") {
		base = "http://" + base
	}
	return &Client{
		BaseURL: base,
		// Timeouts are applied per call through contexts, because stopping a
		// capture can legitimately take minutes while the .sal file is saved.
		HTTP: &http.Client{},
	}
}

// HTTPError is a normalized error response.
type HTTPError struct {
	Status  int
	Code    string
	Message string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("%s（HTTP %d，%s）", e.Message, e.Status, e.Code)
}

// Health reports the service status.
type Health struct {
	Status  string `json:"status"`
	Version string `json:"version"`
	Mock    bool   `json:"mock"`
	State   string `json:"state"`
}

// Health pings the service.
func (c *Client) Health(ctx context.Context) (Health, error) {
	var out Health
	err := c.do(ctx, http.MethodGet, "/api/v1/health", nil, &out)
	return out, err
}

// Status returns the controller snapshot.
func (c *Client) Status(ctx context.Context) (core.Status, error) {
	var out core.Status
	err := c.do(ctx, http.MethodGet, "/api/v1/capture/status", nil, &out)
	return out, err
}

// Devices returns the current device list.
func (c *Client) Devices(ctx context.Context) ([]saleae.Device, error) {
	var out struct {
		Devices []saleae.Device `json:"devices"`
	}
	err := c.do(ctx, http.MethodGet, "/api/v1/devices", nil, &out)
	return out.Devices, err
}

// RefreshDevices asks the service to re-read the device list.
func (c *Client) RefreshDevices(ctx context.Context) ([]saleae.Device, error) {
	var out struct {
		Devices []saleae.Device `json:"devices"`
	}
	err := c.do(ctx, http.MethodPost, "/api/v1/devices/refresh", map[string]any{}, &out)
	return out.Devices, err
}

// Start begins a capture using the service's active configuration.
func (c *Client) Start(ctx context.Context) (core.Status, error) {
	var out core.Status
	err := c.do(ctx, http.MethodPost, "/api/v1/capture/start", map[string]any{}, &out)
	return out, err
}

// StartWithConfig applies cfg and then starts a capture.
func (c *Client) StartWithConfig(ctx context.Context, cfg config.Config) (core.Status, error) {
	var out core.Status
	err := c.do(ctx, http.MethodPost, "/api/v1/capture/start", map[string]any{"config": cfg}, &out)
	return out, err
}

// Stop stops the active capture with the default save behavior.
func (c *Client) Stop(ctx context.Context, savePath string) (core.Status, error) {
	return c.StopWithOptions(ctx, core.StopOptions{SavePath: savePath})
}

// StopWithOptions stops the active capture with explicit save/discard behavior.
func (c *Client) StopWithOptions(ctx context.Context, opts core.StopOptions) (core.Status, error) {
	var out core.Status
	err := c.do(ctx, http.MethodPost, "/api/v1/capture/stop", stopBody(opts), &out)
	return out, err
}

func stopBody(opts core.StopOptions) map[string]any {
	body := map[string]any{}
	if opts.SavePath != "" {
		body["save_path"] = opts.SavePath
	}
	if opts.Discard {
		body["discard"] = true
	}
	if opts.ForceSave {
		body["force_save"] = true
	}
	return body
}

// Config fetches the active configuration.
func (c *Client) Config(ctx context.Context) (config.Config, error) {
	var out config.Config
	err := c.do(ctx, http.MethodGet, "/api/v1/config", nil, &out)
	return out, err
}

// PutConfig validates and applies a configuration.
func (c *Client) PutConfig(ctx context.Context, cfg config.Config) (config.Config, error) {
	var out config.Config
	err := c.do(ctx, http.MethodPut, "/api/v1/config", cfg, &out)
	return out, err
}

// Connect asks the service to connect to an automation server.
func (c *Client) Connect(ctx context.Context, address string) (core.Status, error) {
	var out core.Status
	err := c.do(ctx, http.MethodPost, "/api/v1/connect", map[string]any{"address": address}, &out)
	return out, err
}

// Logs returns entries newer than since, plus the newest sequence number.
func (c *Client) Logs(ctx context.Context, since uint64) ([]logging.Entry, uint64, error) {
	var out struct {
		Entries []logging.Entry `json:"entries"`
		LastSeq uint64          `json:"last_seq"`
	}
	err := c.do(ctx, http.MethodGet, "/api/v1/logs?since="+strconv.FormatUint(since, 10), nil, &out)
	return out.Entries, out.LastSeq, err
}

// Calibration scans the given directories, or the platform defaults when empty.
func (c *Client) Calibration(ctx context.Context, dirs []string) (calibration.Report, error) {
	query := url.Values{}
	for _, d := range dirs {
		query.Add("dir", d)
	}
	path := "/api/v1/calibration"
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	var out calibration.Report
	err := c.do(ctx, http.MethodGet, path, nil, &out)
	return out, err
}

// Sessions lists all sessions of a multi-session service.
func (c *Client) Sessions(ctx context.Context) ([]session.Summary, error) {
	var out struct {
		Sessions []session.Summary `json:"sessions"`
	}
	err := c.do(ctx, http.MethodGet, "/api/v1/sessions", nil, &out)
	return out.Sessions, err
}

// SessionStatus returns one session status.
func (c *Client) SessionStatus(ctx context.Context, name string) (core.Status, error) {
	var out core.Status
	err := c.do(ctx, http.MethodGet, "/api/v1/sessions/"+url.PathEscape(name)+"/status", nil, &out)
	return out, err
}

// SessionConfig returns one session's configuration.
func (c *Client) SessionConfig(ctx context.Context, name string) (config.Config, error) {
	var out config.Config
	err := c.do(ctx, http.MethodGet, "/api/v1/sessions/"+url.PathEscape(name)+"/config", nil, &out)
	return out, err
}

// PutSessionConfig updates and persists one session's configuration.
func (c *Client) PutSessionConfig(ctx context.Context, name string, cfg config.Config) (config.Config, error) {
	var out config.Config
	err := c.do(ctx, http.MethodPut, "/api/v1/sessions/"+url.PathEscape(name)+"/config", cfg, &out)
	return out, err
}

// StartSession starts one session.
func (c *Client) StartSession(ctx context.Context, name string) (core.Status, error) {
	var out core.Status
	err := c.do(ctx, http.MethodPost, "/api/v1/sessions/"+url.PathEscape(name)+"/start", nil, &out)
	return out, err
}

// StopSession stops one session with the default save behavior.
func (c *Client) StopSession(ctx context.Context, name, savePath string) (core.Status, error) {
	return c.StopSessionWithOptions(ctx, name, core.StopOptions{SavePath: savePath})
}

// StopSessionWithOptions stops one session with explicit save/discard behavior.
func (c *Client) StopSessionWithOptions(ctx context.Context, name string, opts core.StopOptions) (core.Status, error) {
	var out core.Status
	err := c.do(ctx, http.MethodPost, "/api/v1/sessions/"+url.PathEscape(name)+"/stop", stopBody(opts), &out)
	return out, err
}

// StartAllSessions starts every session and returns per-session results.
func (c *Client) StartAllSessions(ctx context.Context) ([]session.ActionResult, error) {
	var out struct {
		Results []session.ActionResult `json:"results"`
	}
	err := c.do(ctx, http.MethodPost, "/api/v1/sessions/start-all", nil, &out)
	return out.Results, err
}

// StopAllSessions stops every session with the default save behavior.
func (c *Client) StopAllSessions(ctx context.Context) ([]session.ActionResult, error) {
	return c.StopAllSessionsWithOptions(ctx, core.StopOptions{})
}

// StopAllSessionsWithOptions stops every session with explicit behavior.
func (c *Client) StopAllSessionsWithOptions(ctx context.Context, opts core.StopOptions) ([]session.ActionResult, error) {
	var out struct {
		Results []session.ActionResult `json:"results"`
	}
	err := c.do(ctx, http.MethodPost, "/api/v1/sessions/stop-all", stopBody(opts), &out)
	return out.Results, err
}

func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("序列化请求失败: %w", err)
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)
	if err != nil {
		return fmt.Errorf("构造请求失败: %w", err)
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("请求服务 %s 失败: %w", c.BaseURL, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return fmt.Errorf("读取响应失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var eb httpx.ErrorBody
		if json.Unmarshal(data, &eb) == nil && eb.Error.Message != "" {
			return &HTTPError{Status: resp.StatusCode, Code: eb.Error.Code, Message: eb.Error.Message}
		}
		return &HTTPError{Status: resp.StatusCode, Code: "http_error", Message: strings.TrimSpace(string(data))}
	}
	if out == nil {
		return nil
	}
	if err = json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("解析响应失败: %w", err)
	}
	return nil
}
