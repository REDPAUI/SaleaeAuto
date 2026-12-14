// Package api exposes the controller over a local HTTP/JSON interface and
// provides the matching client used by the GUI and CLI.
package api

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/w52bai/saleae-auto/capture-controller/internal/calibration"
	"github.com/w52bai/saleae-auto/capture-controller/internal/config"
	"github.com/w52bai/saleae-auto/capture-controller/internal/core"
	"github.com/w52bai/saleae-auto/capture-controller/internal/httpx"
	"github.com/w52bai/saleae-auto/capture-controller/internal/logging"
	"github.com/w52bai/saleae-auto/capture-controller/internal/saleae"
)

// Server serves the local REST API.
type Server struct {
	ctrl    *core.Controller
	log     *logging.Logger
	version string
	handler http.Handler
}

// NewServer creates the HTTP handler tree.
func NewServer(ctrl *core.Controller, log *logging.Logger, version string) *Server {
	s := &Server{ctrl: ctrl, log: log, version: version}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	mux.HandleFunc("GET /api/v1/devices", s.handleDevices)
	mux.HandleFunc("POST /api/v1/devices/refresh", s.handleRefreshDevices)
	mux.HandleFunc("GET /api/v1/capture/status", s.handleStatus)
	mux.HandleFunc("POST /api/v1/capture/start", s.handleStart)
	mux.HandleFunc("POST /api/v1/capture/stop", s.handleStop)
	mux.HandleFunc("GET /api/v1/config", s.handleGetConfig)
	mux.HandleFunc("PUT /api/v1/config", s.handlePutConfig)
	mux.HandleFunc("POST /api/v1/connect", s.handleConnect)
	mux.HandleFunc("GET /api/v1/logs", s.handleLogs)
	mux.HandleFunc("POST /api/v1/logs", s.handleClientLog)
	mux.HandleFunc("GET /api/v1/calibration", s.handleCalibration)
	s.handler = httpx.LoopbackOnly(mux, "该接口仅允许本机访问")
	return s
}

// Handler returns the root handler.
func (s *Server) Handler() http.Handler { return s.handler }

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	st := s.ctrl.Status()
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"version": s.version,
		"mock":    st.Mock,
		"state":   st.State,
	})
}

func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"devices": s.ctrl.Devices()})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, s.ctrl.Status())
}

func (s *Server) handleRefreshDevices(w http.ResponseWriter, r *http.Request) {
	if err := s.ctrl.RefreshDevices(r.Context()); err != nil {
		s.writeCoreError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"devices": s.ctrl.Devices()})
}

type startRequest struct {
	Config *config.Config `json:"config,omitempty"`
}

func (s *Server) handleStart(w http.ResponseWriter, r *http.Request) {
	var req startRequest
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(r, &req); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
	}
	if req.Config != nil {
		if err := s.ctrl.ApplyConfig(r.Context(), *req.Config); err != nil {
			s.writeCoreError(w, err)
			return
		}
	}
	if err := s.ctrl.Start(r.Context()); err != nil {
		s.writeCoreError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, s.ctrl.Status())
}

type stopRequest struct {
	SavePath  string `json:"save_path,omitempty"`
	Discard   bool   `json:"discard,omitempty"`
	ForceSave bool   `json:"force_save,omitempty"`
}

func (s *Server) handleStop(w http.ResponseWriter, r *http.Request) {
	var req stopRequest
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(r, &req); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
	}
	if err := s.ctrl.StopWithOptions(r.Context(), core.StopOptions{
		SavePath:  req.SavePath,
		Discard:   req.Discard,
		ForceSave: req.ForceSave,
	}); err != nil {
		s.writeCoreError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, s.ctrl.Status())
}

func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, s.ctrl.Config())
}

func (s *Server) handlePutConfig(w http.ResponseWriter, r *http.Request) {
	var cfg config.Config
	if err := httpx.DecodeJSON(r, &cfg); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if err := s.ctrl.ApplyConfig(r.Context(), cfg); err != nil {
		s.writeCoreError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, s.ctrl.Config())
}

type connectRequest struct {
	Address string `json:"address,omitempty"`
}

func (s *Server) handleConnect(w http.ResponseWriter, r *http.Request) {
	var req connectRequest
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(r, &req); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
	}
	address := strings.TrimSpace(req.Address)
	if address == "" {
		address = s.ctrl.Config().Logic2.Address
	}
	if err := s.ctrl.Connect(r.Context(), address); err != nil {
		s.writeCoreError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, s.ctrl.Status())
}

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	var since uint64
	if raw := r.URL.Query().Get("since"); raw != "" {
		v, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_query", "since 必须是无符号整数")
			return
		}
		since = v
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"entries":  s.ctrl.Logs(since),
		"last_seq": s.ctrl.LastLogSeq(),
	})
}

type clientLogRequest struct {
	Level   string `json:"level"`
	Message string `json:"message"`
}

func (s *Server) handleClientLog(w http.ResponseWriter, r *http.Request) {
	var req clientLogRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	message := strings.TrimSpace(req.Message)
	if message == "" {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_log", "日志内容为空")
		return
	}
	if len(message) > 4000 {
		message = message[:4000]
	}
	s.log.Logf(logging.ParseLevel(req.Level), "界面: %s", message)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleCalibration(w http.ResponseWriter, r *http.Request) {
	dirs := r.URL.Query()["dir"]
	if len(dirs) == 0 {
		dirs = calibration.DefaultRoots()
	}
	httpx.WriteJSON(w, http.StatusOK, calibration.Scan(dirs...))
}

func (s *Server) writeCoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, core.ErrInvalidConfig):
		httpx.WriteError(w, http.StatusBadRequest, "invalid_config", err.Error())
		return
	case errors.Is(err, core.ErrBusy), errors.Is(err, core.ErrFinishing),
		errors.Is(err, core.ErrNotCapturing), errors.Is(err, core.ErrNotConnected),
		errors.Is(err, core.ErrNoDevice):
		httpx.WriteError(w, http.StatusConflict, "conflict", err.Error())
		return
	}
	var rpcErr *saleae.RPCError
	if errors.As(err, &rpcErr) {
		httpx.WriteError(w, http.StatusBadGateway, "saleae_error", err.Error())
		return
	}
	httpx.WriteError(w, http.StatusInternalServerError, "internal_error", err.Error())
}

// Listen binds the API address. Binding is done synchronously so a duplicate
// service instance fails fast instead of racing another instance.
func Listen(address string) (net.Listener, error) {
	if !config.IsLoopbackAddress(address) {
		return nil, fmt.Errorf("API 地址 %q 不是回环地址：为防止暴露到网络，本服务只监听 127.0.0.1/localhost/::1", address)
	}
	ln, err := net.Listen("tcp", address)
	if err != nil {
		return nil, fmt.Errorf("监听 %s 失败（可能已有服务在运行）: %w", address, err)
	}
	return ln, nil
}

// Serve runs the HTTP server on ln until ctx is canceled.
func Serve(ctx context.Context, ln net.Listener, handler http.Handler, log *logging.Logger) error {
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		log.Infof("HTTP API 监听 http://%s", ln.Addr().String())
		errCh <- srv.Serve(ln)
	}()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		return nil
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
