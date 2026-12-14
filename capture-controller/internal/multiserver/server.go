// Package multiserver exposes a SessionManager over the same local HTTP API
// style as the single-session server. The legacy /capture/* routes operate on
// the first (default) session so the existing GUI keeps working unchanged.
package multiserver

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/w52bai/saleae-auto/capture-controller/internal/calibration"
	"github.com/w52bai/saleae-auto/capture-controller/internal/config"
	"github.com/w52bai/saleae-auto/capture-controller/internal/core"
	"github.com/w52bai/saleae-auto/capture-controller/internal/httpx"
	"github.com/w52bai/saleae-auto/capture-controller/internal/logging"
	"github.com/w52bai/saleae-auto/capture-controller/internal/session"
)

// Server serves the multi-session REST API.
type Server struct {
	manager *session.Manager
	log     *logging.Logger
	version string
	handler http.Handler
}

// NewServer creates the handler tree.
func NewServer(manager *session.Manager, log *logging.Logger, version string) *Server {
	s := &Server{manager: manager, log: log, version: version}
	mux := http.NewServeMux()

	// Legacy single-session routes: they operate on the default session.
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

	// Multi-session routes.
	mux.HandleFunc("GET /api/v1/sessions", s.handleSessions)
	mux.HandleFunc("GET /api/v1/sessions/{name}/status", s.handleSessionStatus)
	mux.HandleFunc("GET /api/v1/sessions/{name}/config", s.handleSessionGetConfig)
	mux.HandleFunc("PUT /api/v1/sessions/{name}/config", s.handleSessionPutConfig)
	mux.HandleFunc("POST /api/v1/sessions/{name}/start", s.handleSessionStart)
	mux.HandleFunc("POST /api/v1/sessions/{name}/stop", s.handleSessionStop)
	mux.HandleFunc("POST /api/v1/sessions/start-all", s.handleStartAll)
	mux.HandleFunc("POST /api/v1/sessions/stop-all", s.handleStopAll)

	s.handler = httpx.LoopbackOnly(mux, "只允许本机回环地址访问")
	return s
}

// Handler returns the root handler.
func (s *Server) Handler() http.Handler { return s.handler }

func (s *Server) defaultSession() (*session.Session, error) {
	d := s.manager.Default()
	if d == nil {
		return nil, fmt.Errorf("没有默认会话")
	}
	return d, nil
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	health := map[string]any{
		"status":   "ok",
		"version":  s.version,
		"mock":     s.manager.Mock(),
		"sessions": len(s.manager.Sessions()),
	}
	if d, err := s.defaultSession(); err == nil {
		health["state"] = d.Ctrl.Status().State
	}
	httpx.WriteJSON(w, http.StatusOK, health)
}

func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"sessions": s.manager.Sessions()})
}

func (s *Server) handleSessionStatus(w http.ResponseWriter, r *http.Request) {
	sess, err := s.manager.Get(r.PathValue("name"))
	if err != nil {
		s.writeCoreError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, sess.Ctrl.Status())
}

func (s *Server) handleSessionGetConfig(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.manager.SessionConfig(r.PathValue("name"))
	if err != nil {
		s.writeCoreError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, cfg)
}

func (s *Server) handleSessionPutConfig(w http.ResponseWriter, r *http.Request) {
	var cfg config.Config
	if err := httpx.DecodeJSON(r, &cfg); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	name := r.PathValue("name")
	if err := s.manager.PutSessionConfig(r.Context(), name, cfg); err != nil {
		s.writeCoreError(w, err)
		return
	}
	updated, err := s.manager.SessionConfig(name)
	if err != nil {
		s.writeCoreError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, updated)
}

func (s *Server) handleSessionStart(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := s.manager.Start(r.Context(), name); err != nil {
		s.writeCoreError(w, err)
		return
	}
	sess, _ := s.manager.Get(name)
	httpx.WriteJSON(w, http.StatusOK, sess.Ctrl.Status())
}

type stopRequest struct {
	SavePath  string `json:"save_path,omitempty"`
	Discard   bool   `json:"discard,omitempty"`
	ForceSave bool   `json:"force_save,omitempty"`
}

func (s *Server) handleSessionStop(w http.ResponseWriter, r *http.Request) {
	var req stopRequest
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(r, &req); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
	}
	name := r.PathValue("name")
	if err := s.manager.StopWithOptions(r.Context(), name, core.StopOptions{
		SavePath:  req.SavePath,
		Discard:   req.Discard,
		ForceSave: req.ForceSave,
	}); err != nil {
		s.writeCoreError(w, err)
		return
	}
	sess, _ := s.manager.Get(name)
	httpx.WriteJSON(w, http.StatusOK, sess.Ctrl.Status())
}

func (s *Server) handleStartAll(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"results": s.manager.StartAll(r.Context())})
}

func (s *Server) handleStopAll(w http.ResponseWriter, r *http.Request) {
	var req stopRequest
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(r, &req); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
	}
	results := s.manager.StopAllWithOptions(r.Context(), core.StopOptions{
		Discard:   req.Discard,
		ForceSave: req.ForceSave,
	})
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"results": results})
}

// --- legacy routes, backed by the default session ---

func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	d, err := s.defaultSession()
	if err != nil {
		s.writeCoreError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"devices": d.Ctrl.Devices()})
}

func (s *Server) handleRefreshDevices(w http.ResponseWriter, r *http.Request) {
	d, err := s.defaultSession()
	if err != nil {
		s.writeCoreError(w, err)
		return
	}
	if err = d.Ctrl.RefreshDevices(r.Context()); err != nil {
		s.writeCoreError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"devices": d.Ctrl.Devices()})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	d, err := s.defaultSession()
	if err != nil {
		s.writeCoreError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, d.Ctrl.Status())
}

type startRequest struct {
	Config *config.Config `json:"config,omitempty"`
}

func (s *Server) handleStart(w http.ResponseWriter, r *http.Request) {
	d, err := s.defaultSession()
	if err != nil {
		s.writeCoreError(w, err)
		return
	}
	var req startRequest
	if r.ContentLength != 0 {
		if err = httpx.DecodeJSON(r, &req); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
	}
	if req.Config != nil {
		if err = d.Ctrl.ApplyConfig(r.Context(), *req.Config); err != nil {
			s.writeCoreError(w, err)
			return
		}
	}
	if err = d.Ctrl.Start(r.Context()); err != nil {
		s.writeCoreError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, d.Ctrl.Status())
}

func (s *Server) handleStop(w http.ResponseWriter, r *http.Request) {
	d, err := s.defaultSession()
	if err != nil {
		s.writeCoreError(w, err)
		return
	}
	var req stopRequest
	if r.ContentLength != 0 {
		if err = httpx.DecodeJSON(r, &req); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
	}
	if err = d.Ctrl.StopWithOptions(r.Context(), core.StopOptions{
		SavePath:  req.SavePath,
		Discard:   req.Discard,
		ForceSave: req.ForceSave,
	}); err != nil {
		s.writeCoreError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, d.Ctrl.Status())
}

func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	d, err := s.defaultSession()
	if err != nil {
		s.writeCoreError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, d.Ctrl.Config())
}

func (s *Server) handlePutConfig(w http.ResponseWriter, r *http.Request) {
	d, err := s.defaultSession()
	if err != nil {
		s.writeCoreError(w, err)
		return
	}
	var cfg config.Config
	if err = httpx.DecodeJSON(r, &cfg); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if err = d.Ctrl.ApplyConfig(r.Context(), cfg); err != nil {
		s.writeCoreError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, d.Ctrl.Config())
}

type connectRequest struct {
	Address string `json:"address,omitempty"`
}

func (s *Server) handleConnect(w http.ResponseWriter, r *http.Request) {
	d, err := s.defaultSession()
	if err != nil {
		s.writeCoreError(w, err)
		return
	}
	var req connectRequest
	if r.ContentLength != 0 {
		if err = httpx.DecodeJSON(r, &req); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
	}
	address := strings.TrimSpace(req.Address)
	if address == "" {
		address = d.Ctrl.Config().Logic2.Address
	}
	if err = d.Ctrl.Connect(r.Context(), address); err != nil {
		s.writeCoreError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, d.Ctrl.Status())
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
		"entries":  s.manager.Logs(since),
		"last_seq": s.manager.LastLogSeq(),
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
	s.manager.Logf(logging.ParseLevel(req.Level), "界面: %s", message)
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
	case errors.Is(err, session.ErrSessionNotFound):
		httpx.WriteError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, core.ErrInvalidConfig):
		httpx.WriteError(w, http.StatusBadRequest, "invalid_config", err.Error())
	case errors.Is(err, core.ErrBusy), errors.Is(err, core.ErrFinishing),
		errors.Is(err, core.ErrNotCapturing), errors.Is(err, core.ErrNotConnected),
		errors.Is(err, core.ErrNoDevice):
		httpx.WriteError(w, http.StatusConflict, "conflict", err.Error())
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "internal_error", err.Error())
	}
}
