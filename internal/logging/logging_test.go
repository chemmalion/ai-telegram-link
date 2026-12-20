package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/rs/zerolog"
)

func setTestLogger(t *testing.T) *bytes.Buffer {
	t.Helper()
	orig := Log
	var buf bytes.Buffer
	Log = zerolog.New(&buf).Level(zerolog.DebugLevel)
	t.Cleanup(func() { Log = orig })
	return &buf
}

func TestInit(t *testing.T) {
	orig := Log
	t.Cleanup(func() { Log = orig })

	cases := []struct {
		name      string
		envLevel  string
		wantLevel zerolog.Level
	}{
		{name: "default info", envLevel: "", wantLevel: zerolog.InfoLevel},
		{name: "valid debug", envLevel: "debug", wantLevel: zerolog.DebugLevel},
		{name: "valid uppercase warn", envLevel: "WARN", wantLevel: zerolog.WarnLevel},
		{name: "invalid falls back to info", envLevel: "not-a-level", wantLevel: zerolog.InfoLevel},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("LOG_LEVEL", tc.envLevel)
			Init()
			if got := Log.GetLevel(); got != tc.wantLevel {
				t.Fatalf("Log.GetLevel() = %v, want %v", got, tc.wantLevel)
			}
		})
	}
}

func TestContextAndWithUser(t *testing.T) {
	t.Run("Ctx fallback logs via base logger", func(t *testing.T) {
		buf := setTestLogger(t)
		Ctx(context.Background()).Info().Msg("hello")
		var entry map[string]any
		if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
			t.Fatalf("unmarshal log %q: %v", buf.String(), err)
		}
		if entry["message"] != "hello" {
			t.Fatalf("message = %v, want hello", entry["message"])
		}
	})

	t.Run("Context attaches trace_id and WithUser attaches user_id", func(t *testing.T) {
		buf := setTestLogger(t)
		ctx := Context(context.Background())
		ctx = WithUser(ctx, 42)
		Ctx(ctx).Info().Msg("traced")

		var entry map[string]any
		if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
			t.Fatalf("unmarshal log %q: %v", buf.String(), err)
		}
		if entry["trace_id"] == "" || entry["trace_id"] == nil {
			t.Fatalf("expected non-empty trace_id, got %v", entry["trace_id"])
		}
		if entry["user_id"] != float64(42) {
			t.Fatalf("user_id = %v, want 42", entry["user_id"])
		}
	})

	t.Run("WithUser works without prior Context", func(t *testing.T) {
		buf := setTestLogger(t)
		ctx := WithUser(context.Background(), 99)
		Ctx(ctx).Info().Msg("direct")

		var entry map[string]any
		if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
			t.Fatalf("unmarshal log %q: %v", buf.String(), err)
		}
		if entry["user_id"] != float64(99) {
			t.Fatalf("user_id = %v, want 99", entry["user_id"])
		}
	})
}

func TestSnippet(t *testing.T) {
	cases := []struct {
		name string
		in   string
		n    int
		want string
	}{
		{name: "ascii shorter", in: "hello", n: 10, want: "hello"},
		{name: "ascii exact", in: "hello", n: 5, want: "hello"},
		{name: "ascii truncated", in: "hello world", n: 5, want: "hello"},
		{name: "cyrillic rune safe", in: "Привет мир", n: 6, want: "Привет"},
		{name: "emoji rune safe", in: "🤖🔥✅hello", n: 3, want: "🤖🔥✅"},
		{name: "zero limit", in: "hello", n: 0, want: ""},
		{name: "negative limit", in: "hello", n: -3, want: ""},
		{name: "empty input", in: "", n: 5, want: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Snippet(tc.in, tc.n); got != tc.want {
				t.Fatalf("Snippet(%q, %d) = %q, want %q", tc.in, tc.n, got, tc.want)
			}
		})
	}
}
