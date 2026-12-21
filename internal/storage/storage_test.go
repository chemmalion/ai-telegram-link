package storage

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	bbolt "go.etcd.io/bbolt"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open(%q): %v", path, err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("Close(): %v", err)
		}
	})
	return s
}

func TestOpenCloseAndReopen(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// Closing a nil store must be a no-op.
	var nilStore *Store
	if err := nilStore.Close(); err != nil {
		t.Fatalf("nilStore.Close(): %v", err)
	}

	// Empty path and missing parent directory must fail fast.
	if _, err := Open("   "); err == nil {
		t.Fatal("Open(blank) expected error, got nil")
	}
	missingDirPath := filepath.Join(t.TempDir(), "does-not-exist", "bot.db")
	if _, err := Open(missingDirPath); err == nil {
		t.Fatalf("Open(%q) expected error for missing parent dir, got nil", missingDirPath)
	}

	path := filepath.Join(t.TempDir(), "persist.db")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := s.SaveProject(ctx, "alpha"); err != nil {
		t.Fatalf("SaveProject: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}

	// Reopen and confirm data persisted.
	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen Open: %v", err)
	}
	t.Cleanup(func() {
		if err := reopened.Close(); err != nil {
			t.Errorf("cleanup Close: %v", err)
		}
	})

	exists, err := reopened.ProjectExists(ctx, "alpha")
	if err != nil {
		t.Fatalf("ProjectExists: %v", err)
	}
	if !exists {
		t.Fatal("expected project alpha to persist across reopen")
	}
}

func TestProjectsCRUD(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := openTestStore(t)

	exists, err := s.ProjectExists(ctx, "demo")
	if err != nil {
		t.Fatalf("ProjectExists(missing): %v", err)
	}
	if exists {
		t.Fatal("expected demo not to exist initially")
	}

	for _, name := range []string{"beta", "alpha"} {
		if err := s.SaveProject(ctx, name); err != nil {
			t.Fatalf("SaveProject(%q): %v", name, err)
		}
	}

	exists, err = s.ProjectExists(ctx, "alpha")
	if err != nil || !exists {
		t.Fatalf("ProjectExists(alpha) = (%v, %v), want (true, nil)", exists, err)
	}

	got, err := s.ListProjects(ctx)
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	want := []string{"alpha", "beta"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ListProjects() = %v, want %v", got, want)
	}
}

func TestProjectSettingsDefaultsAndPersistence(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := openTestStore(t)

	t.Run("model", func(t *testing.T) {
		if _, err := s.LoadProjectModel(ctx, "demo"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("LoadProjectModel(missing) err = %v, want ErrNotFound", err)
		}
		if err := s.SaveProjectModel(ctx, "demo", "gpt-5-mini"); err != nil {
			t.Fatalf("SaveProjectModel: %v", err)
		}
		got, err := s.LoadProjectModel(ctx, "demo")
		if err != nil || got != "gpt-5-mini" {
			t.Fatalf("LoadProjectModel = (%q, %v), want (%q, nil)", got, err, "gpt-5-mini")
		}
	})

	t.Run("instruction", func(t *testing.T) {
		if _, err := s.LoadProjectInstruction(ctx, "demo"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("LoadProjectInstruction(missing) err = %v, want ErrNotFound", err)
		}
		if err := s.SaveProjectInstruction(ctx, "demo", "Be concise."); err != nil {
			t.Fatalf("SaveProjectInstruction: %v", err)
		}
		got, err := s.LoadProjectInstruction(ctx, "demo")
		if err != nil || got != "Be concise." {
			t.Fatalf("LoadProjectInstruction = (%q, %v), want (%q, nil)", got, err, "Be concise.")
		}
	})

	t.Run("websearch", func(t *testing.T) {
		got, err := s.LoadProjectWebSearch(ctx, "demo")
		if err != nil || got != "off" {
			t.Fatalf("default LoadProjectWebSearch = (%q, %v), want (off, nil)", got, err)
		}
		if err := s.SaveProjectWebSearch(ctx, "demo", "high"); err != nil {
			t.Fatalf("SaveProjectWebSearch: %v", err)
		}
		got, err = s.LoadProjectWebSearch(ctx, "demo")
		if err != nil || got != "high" {
			t.Fatalf("LoadProjectWebSearch = (%q, %v), want (high, nil)", got, err)
		}
	})

	t.Run("reasoning", func(t *testing.T) {
		got, err := s.LoadProjectReasoning(ctx, "demo")
		if err != nil || got != "medium" {
			t.Fatalf("default LoadProjectReasoning = (%q, %v), want (medium, nil)", got, err)
		}
		if err := s.SaveProjectReasoning(ctx, "demo", "minimal"); err != nil {
			t.Fatalf("SaveProjectReasoning: %v", err)
		}
		got, err = s.LoadProjectReasoning(ctx, "demo")
		if err != nil || got != "minimal" {
			t.Fatalf("LoadProjectReasoning = (%q, %v), want (minimal, nil)", got, err)
		}
	})

	t.Run("transcribe", func(t *testing.T) {
		got, err := s.LoadProjectTranscribe(ctx, "demo")
		if err != nil || got != "off" {
			t.Fatalf("default LoadProjectTranscribe = (%q, %v), want (off, nil)", got, err)
		}
		if err := s.SaveProjectTranscribe(ctx, "demo", "on"); err != nil {
			t.Fatalf("SaveProjectTranscribe: %v", err)
		}
		got, err = s.LoadProjectTranscribe(ctx, "demo")
		if err != nil || got != "on" {
			t.Fatalf("LoadProjectTranscribe = (%q, %v), want (on, nil)", got, err)
		}
	})
}

func TestLoadProjectConfig_MatchesIndividualLoaders(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := openTestStore(t)

	assertMatches := func(t *testing.T, proj string) ProjectConfig {
		t.Helper()
		cfg, err := s.LoadProjectConfig(ctx, proj)
		if err != nil {
			t.Fatalf("LoadProjectConfig(%q): %v", proj, err)
		}
		wantModel, err := s.LoadProjectModel(ctx, proj)
		if err != nil && !errors.Is(err, ErrNotFound) {
			t.Fatalf("LoadProjectModel: %v", err)
		}
		wantInstr, err := s.LoadProjectInstruction(ctx, proj)
		if err != nil && !errors.Is(err, ErrNotFound) {
			t.Fatalf("LoadProjectInstruction: %v", err)
		}
		wantLimit, err := s.LoadHistoryLimit(ctx, proj)
		if err != nil {
			t.Fatalf("LoadHistoryLimit: %v", err)
		}
		wantWS, err := s.LoadProjectWebSearch(ctx, proj)
		if err != nil {
			t.Fatalf("LoadProjectWebSearch: %v", err)
		}
		wantReason, err := s.LoadProjectReasoning(ctx, proj)
		if err != nil {
			t.Fatalf("LoadProjectReasoning: %v", err)
		}
		wantTranscribe, err := s.LoadProjectTranscribe(ctx, proj)
		if err != nil {
			t.Fatalf("LoadProjectTranscribe: %v", err)
		}
		want := ProjectConfig{
			Model:        wantModel,
			Instruction:  wantInstr,
			HistoryLimit: wantLimit,
			WebSearch:    wantWS,
			Reasoning:    wantReason,
			Transcribe:   wantTranscribe,
		}
		if cfg != want {
			t.Fatalf("LoadProjectConfig(%q) = %+v, want %+v", proj, cfg, want)
		}
		return cfg
	}

	// Empty project returns exact defaults matching individual loaders.
	defCfg := assertMatches(t, "empty")
	if defCfg.Model != "" || defCfg.Instruction != "" || defCfg.HistoryLimit != 0 ||
		defCfg.WebSearch != "off" || defCfg.Reasoning != "medium" || defCfg.Transcribe != "off" {
		t.Fatalf("unexpected default config: %+v", defCfg)
	}

	// Fully populated project matches individual loaders.
	if err := s.SaveProject(ctx, "full"); err != nil {
		t.Fatalf("SaveProject: %v", err)
	}
	if err := s.SaveProjectModel(ctx, "full", "gpt-5.2"); err != nil {
		t.Fatalf("SaveProjectModel: %v", err)
	}
	if err := s.SaveProjectInstruction(ctx, "full", "Answer briefly."); err != nil {
		t.Fatalf("SaveProjectInstruction: %v", err)
	}
	if err := s.SaveHistoryLimit(ctx, "full", 12); err != nil {
		t.Fatalf("SaveHistoryLimit: %v", err)
	}
	if err := s.SaveProjectWebSearch(ctx, "full", "low"); err != nil {
		t.Fatalf("SaveProjectWebSearch: %v", err)
	}
	if err := s.SaveProjectReasoning(ctx, "full", "high"); err != nil {
		t.Fatalf("SaveProjectReasoning: %v", err)
	}
	if err := s.SaveProjectTranscribe(ctx, "full", "on"); err != nil {
		t.Fatalf("SaveProjectTranscribe: %v", err)
	}
	fullCfg := assertMatches(t, "full")
	if fullCfg.Model != "gpt-5.2" || fullCfg.Instruction != "Answer briefly." || fullCfg.HistoryLimit != 12 ||
		fullCfg.WebSearch != "low" || fullCfg.Reasoning != "high" || fullCfg.Transcribe != "on" {
		t.Fatalf("unexpected populated config: %+v", fullCfg)
	}

	// Corrupted history_limits value returns an error.
	if err := s.withUpdate(ctx, func(tx *bbolt.Tx) error {
		return tx.Bucket([]byte(bucketHistoryLimits)).Put([]byte("corrupt"), []byte("not-a-number"))
	}); err != nil {
		t.Fatalf("seed corrupt history limit: %v", err)
	}
	if _, err := s.LoadProjectConfig(ctx, "corrupt"); err == nil {
		t.Fatal("expected error for corrupted history_limits value")
	}
}

func TestTopicMapping(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := openTestStore(t)

	if _, err := s.GetMappedProject(ctx, -1001, 42); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetMappedProject(unmapped) err = %v, want ErrNotFound", err)
	}

	if err := s.MapTopic(ctx, -1001, 42, "demo"); err != nil {
		t.Fatalf("MapTopic: %v", err)
	}
	got, err := s.GetMappedProject(ctx, -1001, 42)
	if err != nil || got != "demo" {
		t.Fatalf("GetMappedProject = (%q, %v), want (demo, nil)", got, err)
	}

	if err := s.UnmapTopic(ctx, -1001, 42); err != nil {
		t.Fatalf("UnmapTopic: %v", err)
	}
	if _, err := s.GetMappedProject(ctx, -1001, 42); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetMappedProject(after unmap) err = %v, want ErrNotFound", err)
	}
}

func TestHistoryOperations(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := openTestStore(t)

	// Defaults & empty project behavior.
	limit, err := s.LoadHistoryLimit(ctx, "demo")
	if err != nil || limit != 0 {
		t.Fatalf("default LoadHistoryLimit = (%d, %v), want (0, nil)", limit, err)
	}
	if err := s.SaveHistoryLimit(ctx, "demo", 10); err != nil {
		t.Fatalf("SaveHistoryLimit: %v", err)
	}
	limit, err = s.LoadHistoryLimit(ctx, "demo")
	if err != nil || limit != 10 {
		t.Fatalf("LoadHistoryLimit = (%d, %v), want (10, nil)", limit, err)
	}

	count, err := s.CountProjectHistory(ctx, "demo")
	if err != nil || count != 0 {
		t.Fatalf("empty CountProjectHistory = (%d, %v), want (0, nil)", count, err)
	}
	items, err := s.LoadProjectHistory(ctx, "demo")
	if err != nil || len(items) != 0 {
		t.Fatalf("empty LoadProjectHistory = (%v, %v), want empty", items, err)
	}
	// ClearProjectHistory on a project without a history subbucket must be idempotent.
	removed, err := s.ClearProjectHistory(ctx, "demo")
	if err != nil || removed != 0 {
		t.Fatalf("ClearProjectHistory(empty) = (%d, %v), want (0, nil)", removed, err)
	}
	// TrimProjectHistory on empty bucket or limit <= 0 must be a no-op.
	if err := s.TrimProjectHistory(ctx, "demo", 0); err != nil {
		t.Fatalf("TrimProjectHistory(0): %v", err)
	}
	if err := s.TrimProjectHistory(ctx, "demo", 5); err != nil {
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
		if err := s.AddHistoryMessage(ctx, "demo", m); err != nil {
			t.Fatalf("AddHistoryMessage(%q): %v", m.Content, err)
		}
	}

	count, err = s.CountProjectHistory(ctx, "demo")
	if err != nil || count != 4 {
		t.Fatalf("CountProjectHistory = (%d, %v), want (4, nil)", count, err)
	}
	items, err = s.LoadProjectHistory(ctx, "demo")
	if err != nil {
		t.Fatalf("LoadProjectHistory: %v", err)
	}
	if !reflect.DeepEqual(items, msgs) {
		t.Fatalf("LoadProjectHistory = %+v, want %+v", items, msgs)
	}

	// Trim to limit >= count is a no-op; trim to 2 drops the two oldest.
	if err := s.TrimProjectHistory(ctx, "demo", 4); err != nil {
		t.Fatalf("TrimProjectHistory(4): %v", err)
	}
	if err := s.TrimProjectHistory(ctx, "demo", 2); err != nil {
		t.Fatalf("TrimProjectHistory(2): %v", err)
	}
	items, err = s.LoadProjectHistory(ctx, "demo")
	if err != nil {
		t.Fatalf("LoadProjectHistory after trim: %v", err)
	}
	if !reflect.DeepEqual(items, msgs[2:]) {
		t.Fatalf("after trim = %+v, want %+v", items, msgs[2:])
	}

	// Clear deletes remaining messages atomically and returns count.
	removed, err = s.ClearProjectHistory(ctx, "demo")
	if err != nil || removed != 2 {
		t.Fatalf("ClearProjectHistory = (%d, %v), want (2, nil)", removed, err)
	}
	count, err = s.CountProjectHistory(ctx, "demo")
	if err != nil || count != 0 {
		t.Fatalf("CountProjectHistory after clear = (%d, %v), want (0, nil)", count, err)
	}
	// Second clear must remain idempotent.
	removed, err = s.ClearProjectHistory(ctx, "demo")
	if err != nil || removed != 0 {
		t.Fatalf("second ClearProjectHistory = (%d, %v), want (0, nil)", removed, err)
	}
}

func TestStore_ContextCancelledAndClosedStore(t *testing.T) {
	t.Parallel()
	s := openTestStore(t)

	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := s.SaveProject(cancelledCtx, "demo"); !errors.Is(err, context.Canceled) {
		t.Fatalf("SaveProject(cancelled) err = %v, want context.Canceled", err)
	}
	if _, err := s.LoadProjectConfig(cancelledCtx, "demo"); !errors.Is(err, context.Canceled) {
		t.Fatalf("LoadProjectConfig(cancelled) err = %v, want context.Canceled", err)
	}

	// Concurrent reads racing with Close must not trigger -race or panic.
	if err := s.SaveProject(context.Background(), "demo"); err != nil {
		t.Fatalf("SaveProject: %v", err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				_, _ = s.LoadProjectConfig(context.Background(), "demo")
			}
		}()
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	wg.Wait()

	if _, err := s.ListProjects(context.Background()); !errors.Is(err, errStoreClosed) {
		t.Fatalf("ListProjects(closed) err = %v, want errStoreClosed", err)
	}
	if err := s.SaveProject(context.Background(), "after-close"); !errors.Is(err, errStoreClosed) {
		t.Fatalf("SaveProject(closed) err = %v, want errStoreClosed", err)
	}
}
