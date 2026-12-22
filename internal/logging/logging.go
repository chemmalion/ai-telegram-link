// Package logging constructs structured zerolog loggers and helper utilities.
package logging

import (
	"io"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog"
)

var timeFormatOnce sync.Once

// New constructs a structured zerolog.Logger writing to w at the given level.
// Unknown or empty levels fall back defensively to InfoLevel; a nil writer
// falls back safely to io.Discard.
func New(level string, w io.Writer) zerolog.Logger {
	timeFormatOnce.Do(func() {
		zerolog.TimeFieldFormat = time.RFC3339
	})
	if w == nil {
		w = io.Discard
	}
	lvl := zerolog.InfoLevel
	if raw := strings.ToLower(strings.TrimSpace(level)); raw != "" {
		if parsed, err := zerolog.ParseLevel(raw); err == nil {
			lvl = parsed
		}
	}
	return zerolog.New(w).Level(lvl).With().Timestamp().Logger()
}

// WithTrace returns a request-scoped child logger carrying a generated trace_id field.
func WithTrace(base zerolog.Logger) zerolog.Logger {
	return base.With().Str("trace_id", uuid.NewString()).Logger()
}

// Snippet returns the first n runes of s.
func Snippet(s string, n int) string {
	if n <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n])
}
