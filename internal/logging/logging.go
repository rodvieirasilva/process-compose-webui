// Package logging is a small structured JSON logger with levels and
// automatic secret scrubbing. Logs go to stderr; primary output stays
// on stdout for the CLI contract.
package logging

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

type Level int

const (
	Silent Level = iota
	Error
	Warn
	Info
	Debug
	Trace
)

// ParseLevel maps a config string to a Level.
func ParseLevel(s string) Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "silent":
		return Silent
	case "error":
		return Error
	case "warn", "warning":
		return Warn
	case "debug":
		return Debug
	case "trace":
		return Trace
	case "", "info":
		return Info
	default:
		return Info
	}
}

var secrets = []string{"token", "secret", "password", "passwd", "auth", "credential", "api_key", "apikey"}

func scrub(s string) string {
	lower := strings.ToLower(s)
	for _, k := range secrets {
		if strings.Contains(lower, k) {
			return "[redacted]"
		}
	}
	return s
}

// Logger writes one JSON object per line.
type Logger struct {
	mu    sync.Mutex
	out   io.Writer
	level Level
}

// New returns a logger writing to stderr.
func New(level Level) *Logger { return &Logger{out: os.Stderr, level: level} }

func (l *Logger) log(level Level, levelName, msg string, fields map[string]any) {
	if level > l.level || l.level == Silent {
		return
	}
	rec := map[string]any{
		"ts":    time.Now().UTC().Format(time.RFC3339),
		"level": levelName,
		"msg":   msg,
	}
	for k, v := range fields {
		if s, ok := v.(string); ok {
			rec[k] = scrub(s)
		} else {
			rec[k] = v
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	b, err := json.Marshal(rec)
	if err != nil {
		fmt.Fprintf(l.out, `{"level":"error","msg":"log marshal failed"}`+"\n")
		return
	}
	_, _ = l.out.Write(append(b, '\n'))
}

// Info logs at info level.
func (l *Logger) Info(msg string, fields map[string]any) { l.log(Info, "info", msg, fields) }

// Warn logs at warn level.
func (l *Logger) Warn(msg string, fields map[string]any) { l.log(Warn, "warn", msg, fields) }

// Error logs at error level.
func (l *Logger) Error(msg string, fields map[string]any) { l.log(Error, "error", msg, fields) }

// Debug logs at debug level.
func (l *Logger) Debug(msg string, fields map[string]any) { l.log(Debug, "debug", msg, fields) }
