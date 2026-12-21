package logging

// Transitional Phase 3A bridge keeping legacy context-based logging helpers
// available for internal/handler until Phase 3B injects zerolog.Logger directly
// into handler.Handler and deletes this file.

import (
	"context"
	"os"
	"sync"

	"github.com/rs/zerolog"
)

type legacyLoggerKey struct{}

var (
	defaultLogMu sync.RWMutex
	defaultLog   = zerolog.Nop()
)

// SetDefault binds logger as the transitional default logger used by Context and Ctx.
// Removed in Phase 3B once internal/handler injects zerolog.Logger via constructor.
func SetDefault(logger zerolog.Logger) {
	defaultLogMu.Lock()
	defaultLog = logger
	defaultLogMu.Unlock()
}

func getDefault() zerolog.Logger {
	defaultLogMu.RLock()
	l := defaultLog
	defaultLogMu.RUnlock()
	return l
}

// Init configures the transitional default logger from LOG_LEVEL.
// Removed in Phase 3B once handler tests inject loggers directly.
func Init() {
	SetDefault(New(os.Getenv("LOG_LEVEL"), os.Stdout))
}

// Context returns a new context carrying a trace-scoped child of the transitional default logger.
func Context(ctx context.Context) context.Context {
	logger := WithTrace(getDefault())
	return context.WithValue(ctx, legacyLoggerKey{}, &logger)
}

// WithUser attaches user_id to the transitional context-scoped logger.
func WithUser(ctx context.Context, userID int64) context.Context {
	logger := Ctx(ctx).With().Int64("user_id", userID).Logger()
	return context.WithValue(ctx, legacyLoggerKey{}, &logger)
}

// Ctx extracts the transitional logger from ctx or falls back to a copy of the default logger.
func Ctx(ctx context.Context) *zerolog.Logger {
	if ctx != nil {
		if l, ok := ctx.Value(legacyLoggerKey{}).(*zerolog.Logger); ok && l != nil {
			return l
		}
	}
	l := getDefault()
	return &l
}
