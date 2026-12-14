package session

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/w52bai/saleae-auto/capture-controller/internal/config"
	"github.com/w52bai/saleae-auto/capture-controller/internal/core"
	"github.com/w52bai/saleae-auto/capture-controller/internal/logging"
	"github.com/w52bai/saleae-auto/capture-controller/internal/mock"
	"github.com/w52bai/saleae-auto/capture-controller/internal/saleae"
)

// ErrSessionNotFound is returned for an unknown session name.
var ErrSessionNotFound = errors.New("会话不存在")

// Session is one independent device/capture pipeline.
type Session struct {
	Name       string
	ConfigPath string
	Cfg        config.Config
	Backend    saleae.Backend
	Ctrl       *core.Controller
}

// Summary is the JSON representation used by the session API.
type Summary struct {
	Name   string      `json:"name"`
	Config string      `json:"config"`
	Status core.Status `json:"status"`
}

// ActionResult reports the outcome of a start-all/stop-all request.
type ActionResult struct {
	Name   string      `json:"name"`
	Status core.Status `json:"status"`
	Error  string      `json:"error,omitempty"`
}

// Manager owns all sessions of one service process.
type Manager struct {
	sessions []*Session
	byName   map[string]*Session
	mock     bool
	log      *logging.Logger
}

// NewManager loads every referenced config and builds one controller per
// session. Each session gets its own backend connection, so sessions may point
// at the same or different Automation Servers.
func NewManager(multi MultiConfig, useMock bool, log *logging.Logger) (*Manager, error) {
	m := &Manager{
		byName: make(map[string]*Session, len(multi.Sessions)),
		mock:   useMock,
		log:    log,
	}
	for _, ref := range multi.Sessions {
		cfg, err := config.Load(ref.Config)
		if err != nil {
			return nil, fmt.Errorf("加载会话 %q: %w", ref.Name, err)
		}
		cfg = cfg.ResolvePaths(filepath.Dir(ref.Config))
		var backend saleae.Backend
		if useMock {
			backend = mock.New()
		} else {
			backend = saleae.NewGRPCBackend()
		}
		s := &Session{
			Name:       ref.Name,
			ConfigPath: ref.Config,
			Cfg:        cfg,
			Backend:    backend,
			Ctrl:       core.New(backend, cfg, log),
		}
		m.sessions = append(m.sessions, s)
		m.byName[ref.Name] = s
	}
	if len(m.sessions) == 0 {
		return nil, fmt.Errorf("没有可用的会话")
	}
	return m, nil
}

// Default returns the first session. The legacy single-capture HTTP endpoints
// continue to operate on this session.
func (m *Manager) Default() *Session {
	if len(m.sessions) == 0 {
		return nil
	}
	return m.sessions[0]
}

// Mock reports whether all sessions use the mock backend.
func (m *Manager) Mock() bool { return m.mock }

// Get looks up a session by name.
func (m *Manager) Get(name string) (*Session, error) {
	s, ok := m.byName[name]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrSessionNotFound, name)
	}
	return s, nil
}

// Sessions returns a stable snapshot in configuration order.
func (m *Manager) Sessions() []Summary {
	out := make([]Summary, 0, len(m.sessions))
	for _, s := range m.sessions {
		out = append(out, Summary{
			Name:   s.Name,
			Config: s.ConfigPath,
			Status: s.Ctrl.Status(),
		})
	}
	return out
}

// ConnectAll connects every session and returns per-session errors.
func (m *Manager) ConnectAll(ctx context.Context) map[string]error {
	result := make(map[string]error, len(m.sessions))
	for _, s := range m.sessions {
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := s.Ctrl.Connect(cctx, s.Cfg.Logic2.Address)
		cancel()
		result[s.Name] = err
		if err != nil {
			m.log.Errorf("会话 %s 连接失败（%s）: %v", s.Name, s.Cfg.Logic2.Address, err)
			continue
		}
		m.log.Infof("会话 %s 已连接 %s", s.Name, s.Cfg.Logic2.Address)
	}
	return result
}

// Start starts one session.
func (m *Manager) Start(ctx context.Context, name string) error {
	s, err := m.Get(name)
	if err != nil {
		return err
	}
	return s.Ctrl.Start(ctx)
}

// Stop stops and saves one session with the default behavior.
func (m *Manager) Stop(ctx context.Context, name, savePath string) error {
	return m.StopWithOptions(ctx, name, core.StopOptions{SavePath: savePath})
}

// StopWithOptions stops one session with explicit save/discard behavior.
func (m *Manager) StopWithOptions(ctx context.Context, name string, opts core.StopOptions) error {
	s, err := m.Get(name)
	if err != nil {
		return err
	}
	return s.Ctrl.StopWithOptions(ctx, opts)
}

// StartAll starts every session, collecting failures instead of aborting.
func (m *Manager) StartAll(ctx context.Context) []ActionResult {
	out := make([]ActionResult, 0, len(m.sessions))
	for _, s := range m.sessions {
		err := s.Ctrl.Start(ctx)
		r := ActionResult{Name: s.Name, Status: s.Ctrl.Status()}
		if err != nil {
			r.Error = err.Error()
		}
		out = append(out, r)
	}
	return out
}

// StopAll stops and saves every session with the default behavior.
func (m *Manager) StopAll(ctx context.Context) []ActionResult {
	return m.StopAllWithOptions(ctx, core.StopOptions{})
}

// StopAllWithOptions stops every session with explicit save/discard behavior,
// collecting failures instead of aborting. Idle sessions are reported without
// an error.
func (m *Manager) StopAllWithOptions(ctx context.Context, opts core.StopOptions) []ActionResult {
	out := make([]ActionResult, 0, len(m.sessions))
	for _, s := range m.sessions {
		err := s.Ctrl.StopWithOptions(ctx, opts)
		r := ActionResult{Name: s.Name, Status: s.Ctrl.Status()}
		if err != nil && !errors.Is(err, core.ErrNotCapturing) {
			r.Error = err.Error()
		}
		out = append(out, r)
	}
	return out
}

// Shutdown stops active sessions and closes all backend connections.
func (m *Manager) Shutdown(ctx context.Context) {
	for _, s := range m.sessions {
		s.Ctrl.Shutdown(ctx)
	}
}

// Logf writes one entry to the shared service log.
func (m *Manager) Logf(level logging.Level, format string, args ...any) {
	m.log.Logf(level, format, args...)
}

// Logs returns the shared service log.
func (m *Manager) Logs(since uint64) []logging.Entry { return m.log.Entries(since) }

// LastLogSeq returns the newest shared log sequence.
func (m *Manager) LastLogSeq() uint64 { return m.log.LastSeq() }

// SessionConfig returns the in-memory config of one session.
func (m *Manager) SessionConfig(name string) (config.Config, error) {
	s, err := m.Get(name)
	if err != nil {
		return config.Config{}, err
	}
	return s.Ctrl.Config(), nil
}

// PutSessionConfig applies a config to one session and writes it back to the
// session's YAML file. Applying while a capture is active is rejected by core.
func (m *Manager) PutSessionConfig(ctx context.Context, name string, cfg config.Config) error {
	s, err := m.Get(name)
	if err != nil {
		return err
	}
	previous := s.Ctrl.Config()
	if err = s.Ctrl.ApplyConfig(ctx, cfg); err != nil {
		return err
	}
	if err = config.Save(s.ConfigPath, cfg); err != nil {
		// 请求可能已超时取消；回滚使用独立超时，避免因 ctx 失效而回滚不了。
		rollbackCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if rollbackErr := s.Ctrl.ApplyConfig(rollbackCtx, previous); rollbackErr != nil {
			return fmt.Errorf("保存会话 %q 配置失败: %w；回滚运行时配置也失败: %v", name, err, rollbackErr)
		}
		return fmt.Errorf("保存会话 %q 配置失败，已回滚运行时配置: %w", name, err)
	}
	s.Cfg = cfg
	return nil
}
