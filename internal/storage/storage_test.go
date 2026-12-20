package storage

import (
	"path/filepath"
	"reflect"
	"testing"
)

func initTestDB(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	if err := Init(path); err != nil {
		t.Fatalf("Init(%q): %v", path, err)
	}
	t.Cleanup(func() {
		if err := Close(); err != nil {
			t.Errorf("Close(): %v", err)
		}
	})
	return path
}

func TestInitCloseAndReopen(t *testing.T) {
	// Closing when uninitialized must be a no-op.
	if err := Close(); err != nil {
		t.Fatalf("Close() when nil: %v", err)
	}

	path := filepath.Join(t.TempDir(), "persist.db")
	if err := Init(path); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := SaveProject("alpha"); err != nil {
		t.Fatalf("SaveProject: %v", err)
	}
	if err := Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}

	// Reopen and confirm data persisted.
	if err := Init(path); err != nil {
		t.Fatalf("reopen Init: %v", err)
	}
	t.Cleanup(func() {
		if err := Close(); err != nil {
			t.Errorf("cleanup Close: %v", err)
		}
	})

	exists, err := ProjectExists("alpha")
	if err != nil {
		t.Fatalf("ProjectExists: %v", err)
	}
	if !exists {
		t.Fatal("expected project alpha to persist across reopen")
	}
}

func TestProjectsCRUD(t *testing.T) {
	initTestDB(t)

	exists, err := ProjectExists("demo")
	if err != nil {
		t.Fatalf("ProjectExists(missing): %v", err)
	}
	if exists {
		t.Fatal("expected demo not to exist initially")
	}

	for _, name := range []string{"beta", "alpha"} {
		if err := SaveProject(name); err != nil {
			t.Fatalf("SaveProject(%q): %v", name, err)
		}
	}

	exists, err = ProjectExists("alpha")
	if err != nil || !exists {
		t.Fatalf("ProjectExists(alpha) = (%v, %v), want (true, nil)", exists, err)
	}

	got, err := ListProjects()
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	want := []string{"alpha", "beta"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ListProjects() = %v, want %v", got, want)
	}
}

func TestProjectSettingsDefaultsAndPersistence(t *testing.T) {
	initTestDB(t)

	t.Run("model", func(t *testing.T) {
		if _, err := LoadProjectModel("demo"); err == nil {
			t.Fatal("expected error for missing model")
		}
		if err := SaveProjectModel("demo", "gpt-5-mini"); err != nil {
			t.Fatalf("SaveProjectModel: %v", err)
		}
		got, err := LoadProjectModel("demo")
		if err != nil || got != "gpt-5-mini" {
			t.Fatalf("LoadProjectModel = (%q, %v), want (%q, nil)", got, err, "gpt-5-mini")
		}
	})

	t.Run("instruction", func(t *testing.T) {
		if _, err := LoadProjectInstruction("demo"); err == nil {
			t.Fatal("expected error for missing instruction")
		}
		if err := SaveProjectInstruction("demo", "Be concise."); err != nil {
			t.Fatalf("SaveProjectInstruction: %v", err)
		}
		got, err := LoadProjectInstruction("demo")
		if err != nil || got != "Be concise." {
			t.Fatalf("LoadProjectInstruction = (%q, %v), want (%q, nil)", got, err, "Be concise.")
		}
	})

	t.Run("websearch", func(t *testing.T) {
		got, err := LoadProjectWebSearch("demo")
		if err != nil || got != "off" {
			t.Fatalf("default LoadProjectWebSearch = (%q, %v), want (off, nil)", got, err)
		}
		if err := SaveProjectWebSearch("demo", "high"); err != nil {
			t.Fatalf("SaveProjectWebSearch: %v", err)
		}
		got, err = LoadProjectWebSearch("demo")
		if err != nil || got != "high" {
			t.Fatalf("LoadProjectWebSearch = (%q, %v), want (high, nil)", got, err)
		}
	})

	t.Run("reasoning", func(t *testing.T) {
		got, err := LoadProjectReasoning("demo")
		if err != nil || got != "medium" {
			t.Fatalf("default LoadProjectReasoning = (%q, %v), want (medium, nil)", got, err)
		}
		if err := SaveProjectReasoning("demo", "minimal"); err != nil {
			t.Fatalf("SaveProjectReasoning: %v", err)
		}
		got, err = LoadProjectReasoning("demo")
		if err != nil || got != "minimal" {
			t.Fatalf("LoadProjectReasoning = (%q, %v), want (minimal, nil)", got, err)
		}
	})

	t.Run("transcribe", func(t *testing.T) {
		got, err := LoadProjectTranscribe("demo")
		if err != nil || got != "off" {
			t.Fatalf("default LoadProjectTranscribe = (%q, %v), want (off, nil)", got, err)
		}
		if err := SaveProjectTranscribe("demo", "on"); err != nil {
			t.Fatalf("SaveProjectTranscribe: %v", err)
		}
		got, err = LoadProjectTranscribe("demo")
		if err != nil || got != "on" {
			t.Fatalf("LoadProjectTranscribe = (%q, %v), want (on, nil)", got, err)
		}
	})
}

func TestTopicMapping(t *testing.T) {
	initTestDB(t)

	if _, err := GetMappedProject(-1001, 42); err == nil {
		t.Fatal("expected error for unmapped topic")
	}

	if err := MapTopic(-1001, 42, "demo"); err != nil {
		t.Fatalf("MapTopic: %v", err)
	}
	got, err := GetMappedProject(-1001, 42)
	if err != nil || got != "demo" {
		t.Fatalf("GetMappedProject = (%q, %v), want (demo, nil)", got, err)
	}

	if err := UnmapTopic(-1001, 42); err != nil {
		t.Fatalf("UnmapTopic: %v", err)
	}
	if _, err := GetMappedProject(-1001, 42); err == nil {
		t.Fatal("expected error after UnmapTopic")
	}
}

func TestHistoryOperations(t *testing.T) {
	initTestDB(t)

	// Defaults & empty project behavior.
	limit, err := LoadHistoryLimit("demo")
	if err != nil || limit != 0 {
		t.Fatalf("default LoadHistoryLimit = (%d, %v), want (0, nil)", limit, err)
	}
	if err := SaveHistoryLimit("demo", 10); err != nil {
		t.Fatalf("SaveHistoryLimit: %v", err)
	}
	limit, err = LoadHistoryLimit("demo")
	if err != nil || limit != 10 {
		t.Fatalf("LoadHistoryLimit = (%d, %v), want (10, nil)", limit, err)
	}

	count, err := CountProjectHistory("demo")
	if err != nil || count != 0 {
		t.Fatalf("empty CountProjectHistory = (%d, %v), want (0, nil)", count, err)
	}
	items, err := LoadProjectHistory("demo")
	if err != nil || len(items) != 0 {
		t.Fatalf("empty LoadProjectHistory = (%v, %v), want empty", items, err)
	}
	// ClearProjectHistory on a project without a history subbucket must be idempotent.
	removed, err := ClearProjectHistory("demo")
	if err != nil || removed != 0 {
		t.Fatalf("ClearProjectHistory(empty) = (%d, %v), want (0, nil)", removed, err)
	}
	// TrimProjectHistory on empty bucket or limit <= 0 must be a no-op.
	if err := TrimProjectHistory("demo", 0); err != nil {
		t.Fatalf("TrimProjectHistory(0): %v", err)
	}
	if err := TrimProjectHistory("demo", 5); err != nil {
		t.Fatalf("TrimProjectHistory(empty): %v", err)
	}

	// Add messages and verify insertion order and field preservation.
	msgs := []HistoryMessage{
		{Role: "user", WhoID: 1, WhoName: "alice", When: 100, Content: "first"},
		{Role: "assistant", WhoID: 0, WhoName: "ChatGPT", When: 101, Content: "second"},
		{Role: "user", WhoID: 2, WhoName: "bob", When: 102, Content: "third"},
		{Role: "assistant", WhoID: 0, WhoName: "ChatGPT", When: 103, Content: "fourth"},
	}
	for _, m := range msgs {
		if err := AddHistoryMessage("demo", m); err != nil {
			t.Fatalf("AddHistoryMessage(%q): %v", m.Content, err)
		}
	}

	count, err = CountProjectHistory("demo")
	if err != nil || count != 4 {
		t.Fatalf("CountProjectHistory = (%d, %v), want (4, nil)", count, err)
	}
	items, err = LoadProjectHistory("demo")
	if err != nil {
		t.Fatalf("LoadProjectHistory: %v", err)
	}
	if !reflect.DeepEqual(items, msgs) {
		t.Fatalf("LoadProjectHistory = %+v, want %+v", items, msgs)
	}

	// Trim to limit >= count is a no-op; trim to 2 drops the two oldest.
	if err := TrimProjectHistory("demo", 4); err != nil {
		t.Fatalf("TrimProjectHistory(4): %v", err)
	}
	if err := TrimProjectHistory("demo", 2); err != nil {
		t.Fatalf("TrimProjectHistory(2): %v", err)
	}
	items, err = LoadProjectHistory("demo")
	if err != nil {
		t.Fatalf("LoadProjectHistory after trim: %v", err)
	}
	if !reflect.DeepEqual(items, msgs[2:]) {
		t.Fatalf("after trim = %+v, want %+v", items, msgs[2:])
	}

	// Clear deletes remaining messages atomically and returns count.
	removed, err = ClearProjectHistory("demo")
	if err != nil || removed != 2 {
		t.Fatalf("ClearProjectHistory = (%d, %v), want (2, nil)", removed, err)
	}
	count, err = CountProjectHistory("demo")
	if err != nil || count != 0 {
		t.Fatalf("CountProjectHistory after clear = (%d, %v), want (0, nil)", count, err)
	}
	// Second clear must remain idempotent.
	removed, err = ClearProjectHistory("demo")
	if err != nil || removed != 0 {
		t.Fatalf("second ClearProjectHistory = (%d, %v), want (0, nil)", removed, err)
	}
}
