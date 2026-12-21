package logging

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/rs/zerolog"
)

func TestNew_LevelsAndWriter(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		level     string
		wantLevel zerolog.Level
	}{
		{name: "default info", level: "", wantLevel: zerolog.InfoLevel},
		{name: "valid debug", level: "debug", wantLevel: zerolog.DebugLevel},
		{name: "valid uppercase warn", level: " WARN ", wantLevel: zerolog.WarnLevel},
		{name: "valid disabled", level: "disabled", wantLevel: zerolog.Disabled},
		{name: "invalid falls back to info", level: "not-a-level", wantLevel: zerolog.InfoLevel},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			l := New(tc.level, &buf)
			if got := l.GetLevel(); got != tc.wantLevel {
				t.Fatalf("New(%q).GetLevel() = %v, want %v", tc.level, got, tc.wantLevel)
			}
		})
	}

	t.Run("nil writer uses safe discard without panic", func(t *testing.T) {
		t.Parallel()
		l := New("info", nil)
		l.Info().Msg("discarded safely")
	})

	t.Run("emits structured JSON with timestamp", func(t *testing.T) {
		t.Parallel()
		var buf bytes.Buffer
		l := New("info", &buf)
		l.Info().Str("event", "startup").Msg("ready")

		var entry map[string]any
		if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
			t.Fatalf("unmarshal log %q: %v", buf.String(), err)
		}
		if entry["message"] != "ready" || entry["event"] != "startup" {
			t.Fatalf("unexpected log entry: %v", entry)
		}
		if entry["time"] == nil || entry["time"] == "" {
			t.Fatalf("expected non-empty timestamp, got %v", entry["time"])
		}
	})
}

func TestWithTrace(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	base := New("debug", &buf)
	reqLog := WithTrace(base).With().Int64("user_id", 42).Logger()
	reqLog.Info().Msg("traced")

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
	if entry["message"] != "traced" {
		t.Fatalf("message = %v, want traced", entry["message"])
	}
}

func TestSnippet(t *testing.T) {
	t.Parallel()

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
			t.Parallel()
			if got := Snippet(tc.in, tc.n); got != tc.want {
				t.Fatalf("Snippet(%q, %d) = %q, want %q", tc.in, tc.n, got, tc.want)
			}
		})
	}
}
