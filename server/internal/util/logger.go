package util

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Logger writes structured one-line logs and rotates at 5 MB with 3 files.
type Logger struct {
	mu     sync.Mutex
	file   *os.File
	path   string
	level  string
	stderr bool
}

var levelRank = map[string]int{"debug": 10, "info": 20, "warn": 30, "error": 40}

func NewLogger(dir, level string) (*Logger, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	l := &Logger{path: filepath.Join(dir, "app.log"), level: level, stderr: true}
	if err := l.open(); err != nil {
		return nil, err
	}
	return l, nil
}

func (l *Logger) open() error {
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	l.file = f
	return nil
}

func (l *Logger) SetLevel(level string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.level = strings.ToLower(level)
}

// Clear closes the current file, removes the active log and rotations, then
// reopens a fresh file so writes do not continue into a deleted inode.
func (l *Logger) Clear() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
	for _, p := range []string{l.path, l.path + ".1", l.path + ".2", l.path + ".3"} {
		_ = os.Remove(p)
	}
	return l.open()
}

func (l *Logger) Path() string {
	return l.path
}

func (l *Logger) rotateIfNeeded() {
	if l.file == nil {
		_ = l.open()
		return
	}
	st, err := l.file.Stat()
	if err != nil || st.Size() < 5*1024*1024 {
		return
	}
	_ = l.file.Close()
	_ = os.Remove(l.path + ".3")
	_ = os.Rename(l.path+".2", l.path+".3")
	_ = os.Rename(l.path+".1", l.path+".2")
	_ = os.Rename(l.path, l.path+".1")
	_ = l.open()
}

func (l *Logger) logf(level, format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if levelRank[level] < levelRank[l.level] {
		return
	}
	l.rotateIfNeeded()
	line := fmt.Sprintf("%s [%s] %s\n", NowString(), strings.ToUpper(level), fmt.Sprintf(format, args...))
	if l.file != nil {
		_, _ = l.file.WriteString(line)
	}
	if l.stderr {
		_, _ = io.WriteString(os.Stderr, line)
	}
}

func (l *Logger) Debugf(format string, args ...any) { l.logf("debug", format, args...) }
func (l *Logger) Infof(format string, args ...any)  { l.logf("info", format, args...) }
func (l *Logger) Warnf(format string, args ...any)  { l.logf("warn", format, args...) }
func (l *Logger) Errorf(format string, args ...any) { l.logf("error", format, args...) }

func (l *Logger) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
}

func (l *Logger) Tail(n int) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, err := os.ReadFile(l.path)
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if n > 0 && len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}

// DiscardLogger is useful in tests.
func DiscardLogger() *Logger {
	return &Logger{level: "error", stderr: false, file: nil}
}

func init() {
	log.SetFlags(log.LstdFlags)
}
