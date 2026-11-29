package daemon

import (
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
)

// logSink is an io.Writer whose destination (stderr or a file) can be
// swapped at runtime, so log.file / log.level apply on config reload without
// rebuilding every component's logger.
type logSink struct {
	mu   sync.Mutex
	w    io.Writer
	f    *os.File
	path string
}

func newLogSink() *logSink { return &logSink{w: os.Stderr} }

func (s *logSink) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}

// setFile switches output to path ("" = stderr). On failure output stays on
// stderr and the error is returned.
func (s *logSink) setFile(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if path == s.path && (path == "" || s.f != nil) {
		return nil
	}
	var f *os.File
	if path != "" {
		var err error
		if f, err = os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err != nil {
			s.closeLocked()
			s.w, s.path = os.Stderr, ""
			return err
		}
	}
	s.closeLocked()
	s.path, s.f = path, f
	if f != nil {
		s.w = f
	} else {
		s.w = os.Stderr
	}
	return nil
}

func (s *logSink) closeLocked() {
	if s.f != nil {
		_ = s.f.Close()
		s.f = nil
	}
}

func (s *logSink) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeLocked()
	s.w = os.Stderr
}

// ParseLevel maps a config level name to a slog level (default info).
func ParseLevel(name string) slog.Level {
	switch strings.ToLower(name) {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	}
	return slog.LevelInfo
}
