// Package logging provides a small leveled logger with an in-memory ring
// buffer (served to the GUI over HTTP) and a per-day log file.
package logging

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Level is the severity of a log entry.
type Level int

const (
	Debug Level = iota
	Info
	Warn
	Error
)

// ParseLevel maps configuration strings to levels.
func ParseLevel(s string) Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return Debug
	case "warn", "warning":
		return Warn
	case "error":
		return Error
	default:
		return Info
	}
}

func (l Level) String() string {
	switch l {
	case Debug:
		return "DEBUG"
	case Warn:
		return "WARN"
	case Error:
		return "ERROR"
	default:
		return "INFO"
	}
}

// Entry is a single log record.
type Entry struct {
	Seq     uint64 `json:"seq"`
	Time    string `json:"time"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

// Logger is safe for concurrent use.
type Logger struct {
	mu       sync.Mutex
	minLevel Level
	entries  []Entry
	seq      uint64
	max      int
	dir      string
	file     *os.File
	fileDay  string
}

// New creates a logger. An empty directory disables file logging.
func New(dir, level string) *Logger {
	l := &Logger{
		minLevel: ParseLevel(level),
		max:      2000,
		dir:      dir,
	}
	if dir != "" {
		l.openFileLocked(time.Now())
	}
	return l
}

// Close closes the log file.
func (l *Logger) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closeFileLocked()
}

// SetLevel changes the minimum level.
func (l *Logger) SetLevel(level string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.minLevel = ParseLevel(level)
}

// Logf records a formatted message.
func (l *Logger) Logf(level Level, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if level < l.minLevel {
		return
	}
	l.seq++
	entry := Entry{
		Seq:     l.seq,
		Time:    now.Format("2006-01-02 15:04:05.000"),
		Level:   level.String(),
		Message: msg,
	}
	l.entries = append(l.entries, entry)
	if len(l.entries) > l.max {
		l.entries = append([]Entry(nil), l.entries[len(l.entries)-l.max:]...)
	}
	if l.dir != "" {
		day := now.Format("20060102")
		if l.file == nil || day != l.fileDay {
			l.closeFileLocked()
			l.openFileLocked(now)
		}
		if l.file != nil {
			_, _ = fmt.Fprintf(l.file, "%s %-5s %s\n", entry.Time, entry.Level, entry.Message)
		}
	}
}

// Debugf logs at debug level.
func (l *Logger) Debugf(format string, args ...any) { l.Logf(Debug, format, args...) }

// Infof logs at info level.
func (l *Logger) Infof(format string, args ...any) { l.Logf(Info, format, args...) }

// Warnf logs at warning level.
func (l *Logger) Warnf(format string, args ...any) { l.Logf(Warn, format, args...) }

// Errorf logs at error level.
func (l *Logger) Errorf(format string, args ...any) { l.Logf(Error, format, args...) }

// Entries returns all buffered entries with Seq greater than since.
func (l *Logger) Entries(since uint64) []Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]Entry, 0, len(l.entries))
	for _, e := range l.entries {
		if e.Seq > since {
			out = append(out, e)
		}
	}
	return out
}

// LastSeq returns the sequence number of the newest entry.
func (l *Logger) LastSeq() uint64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.seq
}

func (l *Logger) openFileLocked(now time.Time) {
	if l.dir == "" {
		return
	}
	if err := os.MkdirAll(l.dir, 0o755); err != nil {
		return
	}
	l.fileDay = now.Format("20060102")
	name := filepath.Join(l.dir, "capture-controller-"+l.fileDay+".log")
	f, err := os.OpenFile(name, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		l.file = nil
		return
	}
	l.file = f
}

func (l *Logger) closeFileLocked() {
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
}
