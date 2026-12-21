package bot

// Note: tests in this file run sequentially during Phase 3A because bot.run
// configures transitional package-level bridges in storage, logging, and handler.
// t.Parallel() will be enabled in Phase 3B once those bridges are removed.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tg "github.com/go-telegram/bot"
	"github.com/rs/zerolog"

	"telegram-chatgpt-bot/internal/config"
	"telegram-chatgpt-bot/internal/storage"
)

func validTestConfig(dbPath string) config.Config {
	return config.Config{
		TelegramKey:  "test-token",
		ChatGPTKey:   "sk-test",
		AllowedUsers: map[int64]bool{12345: true},
		DBPath:       dbPath,
		LogLevel:     config.DefaultLogLevel,
	}
}

func TestRun_InvalidConfigAndMissingDBDir(t *testing.T) {
	ctx := context.Background()
	logger := zerolog.Nop()

	badCfg := validTestConfig(filepath.Join(t.TempDir(), "bot.db"))
	badCfg.TelegramKey = ""
	if err := run(ctx, badCfg, logger); err == nil {
		t.Fatal("expected error for missing TelegramKey")
	}

	missingDirCfg := validTestConfig(filepath.Join(t.TempDir(), "no-such-dir", "bot.db"))
	if err := run(ctx, missingDirCfg, logger); err == nil {
		t.Fatal("expected error for missing DB parent directory")
	}
}

func TestRun_GetMeErrorClosesStore(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"ok":false,"error_code":401,"description":"Unauthorized"}`))
	}))
	defer srv.Close()

	dbPath := filepath.Join(t.TempDir(), "bot.db")
	cfg := validTestConfig(dbPath)

	err := run(
		context.Background(),
		cfg,
		zerolog.Nop(),
		tg.WithServerURL(srv.URL),
		tg.WithHTTPClient(200*time.Millisecond, srv.Client()),
	)
	if err == nil {
		t.Fatal("expected error when getMe fails")
	}
	if !strings.Contains(err.Error(), "get bot info") {
		t.Fatalf("error = %q, want substring %q", err.Error(), "get bot info")
	}

	// Verify the database was closed cleanly by reopening it immediately.
	store, openErr := storage.Open(dbPath)
	if openErr != nil {
		t.Fatalf("expected DB to be closed and reopenable, got: %v", openErr)
	}
	if closeErr := store.Close(); closeErr != nil {
		t.Fatalf("close reopened store: %v", closeErr)
	}
}

func TestRun_StartAndGracefulShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var getMeCalls atomic.Int32
	updatesReady := make(chan struct{})
	var readyOnce atomic.Bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/getMe"):
			getMeCalls.Add(1)
			_, _ = w.Write([]byte(`{"ok":true,"result":{"id":123,"is_bot":true,"first_name":"Test","username":"test_bot"}}`))
		case strings.HasSuffix(r.URL.Path, "/getUpdates"):
			if readyOnce.CompareAndSwap(false, true) {
				close(updatesReady)
			}
			select {
			case <-r.Context().Done():
			case <-ctx.Done():
			}
			_, _ = w.Write([]byte(`{"ok":true,"result":[]}`))
		default:
			_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
		}
	}))
	defer srv.Close()

	dbPath := filepath.Join(t.TempDir(), "bot.db")
	cfg := validTestConfig(dbPath)

	done := make(chan error, 1)
	go func() {
		done <- run(
			ctx,
			cfg,
			zerolog.Nop(),
			tg.WithServerURL(srv.URL),
			tg.WithHTTPClient(200*time.Millisecond, srv.Client()),
		)
	}()

	select {
	case <-updatesReady:
	case <-time.After(3 * time.Second):
		cancel()
		t.Fatal("timed out waiting for getUpdates polling to start")
	}

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run returned unexpected error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for run to shut down gracefully")
	}

	if got := getMeCalls.Load(); got != 1 {
		t.Fatalf("getMe called %d times, want 1", got)
	}

	// Verify the database was closed cleanly after graceful shutdown.
	store, openErr := storage.Open(dbPath)
	if openErr != nil {
		t.Fatalf("expected DB to be closed after shutdown, got: %v", openErr)
	}
	if closeErr := store.Close(); closeErr != nil {
		t.Fatalf("close reopened store: %v", closeErr)
	}
}
