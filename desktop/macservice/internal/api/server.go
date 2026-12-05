// Package api exposes the controller over a local HTTP/JSON interface and
// provides the matching client used by the GUI and CLI.
package api

import (
	"context"
	"encoding/json"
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
	mux.HandleFunc("GET /api/v1/calibration", s.handleCalibration)
	s.handler = loopbackOnly(mux)
	return s
}

// Handler returns the root handler.
func (s *Server) Handler() http.Handler { return s.handler }

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	st := s.ctrl.Status()
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"version": s.version,
		"mock":    st.Mock,
		"state":   st.State,
	})
}

func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"devices": s.ctrl.Devices()})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.ctrl.Status())
}

func (s *Server) handleRefreshDevices(w http.ResponseWriter, r *http.Request) {
	if err := s.ctrl.RefreshDevices(r.Context()); err != nil {
		s.writeCoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": s.ctrl.Devices()})
}

type startRequest struct {
	Config *config.Config `json:"config,omitempty"`
}

func (s *Server) handleStart(w http.ResponseWriter, r *http.Request) {
	var req startRequest
	if r.ContentLength != 0 {
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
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
	writeJSON(w, http.StatusOK, s.ctrl.Status())
}

type stopRequest struct {
	SavePath string `json:"save_path,omitempty"`
}

func (s *Server) handleStop(w http.ResponseWriter, r *http.Request) {
	var req stopRequest
	if r.ContentLength != 0 {
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
	}
	if err := s.ctrl.Stop(r.Context(), req.SavePath); err != nil {
		s.writeCoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.ctrl.Status())
}

func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.ctrl.Config())
}

func (s *Server) handlePutConfig(w http.ResponseWriter, r *http.Request) {
	var cfg config.Config
	if err := decodeJSON(r, &cfg); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if err := s.ctrl.ApplyConfig(r.Context(), cfg); err != nil {
		s.writeCoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.ctrl.Config())
}

type connectRequest struct {
	Address string `json:"address,omitempty"`
}

func (s *Server) handleConnect(w http.ResponseWriter, r *http.Request) {
	var req connectRequest
	if r.ContentLength != 0 {
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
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
	writeJSON(w, http.StatusOK, s.ctrl.Status())
}

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	var since uint64
	if raw := r.URL.Query().Get("since"); raw != "" {
		v, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_query", "since 必须是无符号整数")
			return
		}
		since = v
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"entries":  s.ctrl.Logs(since),
		"last_seq": s.ctrl.LastLogSeq(),
	})
}

func (s *Server) handleCalibration(w http.ResponseWriter, r *http.Request) {
	dirs := r.URL.Query()["dir"]
	if len(dirs) == 0 {
		dirs = calibration.DefaultRoots()
	}
	writeJSON(w, http.StatusOK, calibration.Scan(dirs...))
}

func (s *Server) writeCoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, core.ErrInvalidConfig):
		writeError(w, http.StatusBadRequest, "invalid_config", err.Error())
		return
	case errors.Is(err, core.ErrBusy), errors.Is(err, core.ErrFinishing),
		errors.Is(err, core.ErrNotCapturing), errors.Is(err, core.ErrNotConnected),
		errors.Is(err, core.ErrNoDevice):
		writeError(w, http.StatusConflict, "conflict", err.Error())
		return
	}
	var rpcErr *saleae.RPCError
	if errors.As(err, &rpcErr) {
		writeError(w, http.StatusBadGateway, "saleae_error", err.Error())
		return
	}
	writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
}

func decodeJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	r.Body = http.MaxBytesReader(nil, r.Body, 4<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("请求体不是有效的 JSON: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	var body errorBody
	body.Error.Code = code
	body.Error.Message = message
	writeJSON(w, status, body)
}

func loopbackOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			writeError(w, http.StatusForbidden, "forbidden", "无法识别客户端地址")
			return
		}
		ip := net.ParseIP(host)
		if !strings.EqualFold(host, "localhost") && (ip == nil || !ip.IsLoopback()) {
			writeError(w, http.StatusForbidden, "forbidden", "该接口仅允许本机访问")
			return
		}
		next.ServeHTTP(w, r)
	})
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
