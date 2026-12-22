package handler

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	tg "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/openai/openai-go/v2/responses"
	"github.com/rs/zerolog"

	"telegram-chatgpt-bot/internal/storage"
)

// fakeBot is a concurrency-safe Bot test double shared across handler tests.
type fakeBot struct {
	mu         sync.Mutex
	sent       []string
	sentParams []tg.SendMessageParams
	edits      []tg.EditMessageTextParams
	events     []string
	send       func(ctx context.Context, params *tg.SendMessageParams) (*models.Message, error)
	getFile    func(ctx context.Context, params *tg.GetFileParams) (*models.File, error)
	fileLink   func(file *models.File) string
	edit       func(ctx context.Context, params *tg.EditMessageTextParams) (*models.Message, error)
}

var _ Bot = (*fakeBot)(nil)

func (b *fakeBot) SendMessage(ctx context.Context, params *tg.SendMessageParams) (*models.Message, error) {
	b.mu.Lock()
	b.sent = append(b.sent, params.Text)
	b.sentParams = append(b.sentParams, *params)
	b.events = append(b.events, "send:"+params.Text)
	sendFn := b.send
	b.mu.Unlock()
	if sendFn != nil {
		return sendFn(ctx, params)
	}
	id := 1
	if params.ReplyParameters != nil {
		id = params.ReplyParameters.MessageID + 1
	}
	return &models.Message{ID: id}, nil
}

func (b *fakeBot) GetFile(ctx context.Context, params *tg.GetFileParams) (*models.File, error) {
	b.mu.Lock()
	getFileFn := b.getFile
	b.mu.Unlock()
	if getFileFn != nil {
		return getFileFn(ctx, params)
	}
	return &models.File{FilePath: "file"}, nil
}

func (b *fakeBot) FileDownloadLink(file *models.File) string {
	b.mu.Lock()
	fileLinkFn := b.fileLink
	b.mu.Unlock()
	if fileLinkFn != nil {
		return fileLinkFn(file)
	}
	return "http://example.com/file"
}

func (b *fakeBot) EditMessageText(ctx context.Context, params *tg.EditMessageTextParams) (*models.Message, error) {
	b.mu.Lock()
	b.edits = append(b.edits, *params)
	b.events = append(b.events, "edit:"+params.Text)
	editFn := b.edit
	b.mu.Unlock()
	if editFn != nil {
		return editFn(ctx, params)
	}
	return &models.Message{ID: params.MessageID}, nil
}

func (b *fakeBot) snapshotSent() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.sent...)
}

func (b *fakeBot) snapshotSentParams() []tg.SendMessageParams {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]tg.SendMessageParams(nil), b.sentParams...)
}

func (b *fakeBot) snapshotEdits() []tg.EditMessageTextParams {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]tg.EditMessageTextParams(nil), b.edits...)
}

func (b *fakeBot) snapshotEvents() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.events...)
}

// stubStore embeds a real *storage.Store and allows per-method test overrides.
type stubStore struct {
	*storage.Store
	saveProject            func(ctx context.Context, name string) error
	projectExists          func(ctx context.Context, name string) (bool, error)
	mapTopic               func(ctx context.Context, chatID int64, topicID int, project string) error
	unmapTopic             func(ctx context.Context, chatID int64, topicID int) error
	getMappedProject       func(ctx context.Context, chatID int64, topicID int) (string, error)
	saveProjectModel       func(ctx context.Context, name, model string) error
	saveProjectInstruction func(ctx context.Context, name, instr string) error
	loadProjectInstruction func(ctx context.Context, name string) (string, error)
	saveProjectWebSearch   func(ctx context.Context, name, setting string) error
	saveProjectReasoning   func(ctx context.Context, name, effort string) error
	saveProjectTranscribe  func(ctx context.Context, name, setting string) error
	loadProjectConfig      func(ctx context.Context, project string) (storage.ProjectConfig, error)
	saveHistoryLimit       func(ctx context.Context, project string, limit int) error
	clearProjectHistory    func(ctx context.Context, project string) (int, error)
}

var _ Store = (*stubStore)(nil)

func (s *stubStore) SaveProject(ctx context.Context, name string) error {
	if s.saveProject != nil {
		return s.saveProject(ctx, name)
	}
	return s.Store.SaveProject(ctx, name)
}

func (s *stubStore) ProjectExists(ctx context.Context, name string) (bool, error) {
	if s.projectExists != nil {
		return s.projectExists(ctx, name)
	}
	return s.Store.ProjectExists(ctx, name)
}

func (s *stubStore) MapTopic(ctx context.Context, chatID int64, topicID int, project string) error {
	if s.mapTopic != nil {
		return s.mapTopic(ctx, chatID, topicID, project)
	}
	return s.Store.MapTopic(ctx, chatID, topicID, project)
}

func (s *stubStore) UnmapTopic(ctx context.Context, chatID int64, topicID int) error {
	if s.unmapTopic != nil {
		return s.unmapTopic(ctx, chatID, topicID)
	}
	return s.Store.UnmapTopic(ctx, chatID, topicID)
}

func (s *stubStore) GetMappedProject(ctx context.Context, chatID int64, topicID int) (string, error) {
	if s.getMappedProject != nil {
		return s.getMappedProject(ctx, chatID, topicID)
	}
	return s.Store.GetMappedProject(ctx, chatID, topicID)
}

func (s *stubStore) SaveProjectModel(ctx context.Context, name, model string) error {
	if s.saveProjectModel != nil {
		return s.saveProjectModel(ctx, name, model)
	}
	return s.Store.SaveProjectModel(ctx, name, model)
}

func (s *stubStore) SaveProjectInstruction(ctx context.Context, name, instr string) error {
	if s.saveProjectInstruction != nil {
		return s.saveProjectInstruction(ctx, name, instr)
	}
	return s.Store.SaveProjectInstruction(ctx, name, instr)
}

func (s *stubStore) LoadProjectInstruction(ctx context.Context, name string) (string, error) {
	if s.loadProjectInstruction != nil {
		return s.loadProjectInstruction(ctx, name)
	}
	return s.Store.LoadProjectInstruction(ctx, name)
}

func (s *stubStore) SaveProjectWebSearch(ctx context.Context, name, setting string) error {
	if s.saveProjectWebSearch != nil {
		return s.saveProjectWebSearch(ctx, name, setting)
	}
	return s.Store.SaveProjectWebSearch(ctx, name, setting)
}

func (s *stubStore) SaveProjectReasoning(ctx context.Context, name, effort string) error {
	if s.saveProjectReasoning != nil {
		return s.saveProjectReasoning(ctx, name, effort)
	}
	return s.Store.SaveProjectReasoning(ctx, name, effort)
}

func (s *stubStore) SaveProjectTranscribe(ctx context.Context, name, setting string) error {
	if s.saveProjectTranscribe != nil {
		return s.saveProjectTranscribe(ctx, name, setting)
	}
	return s.Store.SaveProjectTranscribe(ctx, name, setting)
}

func (s *stubStore) LoadProjectConfig(ctx context.Context, project string) (storage.ProjectConfig, error) {
	if s.loadProjectConfig != nil {
		return s.loadProjectConfig(ctx, project)
	}
	return s.Store.LoadProjectConfig(ctx, project)
}

func (s *stubStore) SaveHistoryLimit(ctx context.Context, project string, limit int) error {
	if s.saveHistoryLimit != nil {
		return s.saveHistoryLimit(ctx, project, limit)
	}
	return s.Store.SaveHistoryLimit(ctx, project, limit)
}

func (s *stubStore) ClearProjectHistory(ctx context.Context, project string) (int, error) {
	if s.clearProjectHistory != nil {
		return s.clearProjectHistory(ctx, project)
	}
	return s.Store.ClearProjectHistory(ctx, project)
}

// stubPendingStore embeds MemoryPendingStore with error-injection hooks and non-destructive peek.
type stubPendingStore struct {
	*MemoryPendingStore
	setErr  error
	takeErr error
	hasErr  error
}

var _ PendingStore = (*stubPendingStore)(nil)

func newStubPendingStore() *stubPendingStore {
	return &stubPendingStore{MemoryPendingStore: NewMemoryPendingStore()}
}

func (s *stubPendingStore) Set(ctx context.Context, key PendingKey, action PendingAction) error {
	if s.setErr != nil {
		return s.setErr
	}
	return s.MemoryPendingStore.Set(ctx, key, action)
}

func (s *stubPendingStore) Take(ctx context.Context, key PendingKey) (PendingAction, bool, error) {
	if s.takeErr != nil {
		return PendingAction{}, false, s.takeErr
	}
	return s.MemoryPendingStore.Take(ctx, key)
}

func (s *stubPendingStore) Has(ctx context.Context, key PendingKey) (bool, error) {
	if s.hasErr != nil {
		return false, s.hasErr
	}
	return s.MemoryPendingStore.Has(ctx, key)
}

func (s *stubPendingStore) peek(key PendingKey) (PendingAction, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	act, ok := s.actions[key]
	return act, ok
}

// fakeAI is an AIClient test double.
type fakeAI struct {
	createResponse  func(ctx context.Context, params responses.ResponseNewParams) (string, error)
	transcribeAudio func(ctx context.Context, r io.Reader) (string, error)
}

var _ AIClient = (*fakeAI)(nil)

func (a *fakeAI) CreateResponse(ctx context.Context, params responses.ResponseNewParams) (string, error) {
	if a.createResponse != nil {
		return a.createResponse(ctx, params)
	}
	return "ok", nil
}

func (a *fakeAI) TranscribeAudio(ctx context.Context, r io.Reader) (string, error) {
	if a.transcribeAudio != nil {
		return a.transcribeAudio(ctx, r)
	}
	return "ok", nil
}

// fakeMedia is a MediaFetcher test double.
type fakeMedia struct {
	fetch func(ctx context.Context, url string, maxBytes int64) ([]byte, error)
}

var _ MediaFetcher = (*fakeMedia)(nil)

func (m *fakeMedia) Fetch(ctx context.Context, url string, maxBytes int64) ([]byte, error) {
	if m.fetch != nil {
		return m.fetch(ctx, url, maxBytes)
	}
	return []byte("audio"), nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

type oversizedReader struct {
	remaining int64
}

func (r *oversizedReader) Read(p []byte) (int, error) {
	if r.remaining <= 0 {
		return 0, io.EOF
	}
	n := int64(len(p))
	if n > r.remaining {
		n = r.remaining
	}
	r.remaining -= n
	return int(n), nil
}

// testEnv bundles an isolated Handler and all its test doubles for parallel-safe tests.
type testEnv struct {
	h        *Handler
	bot      *fakeBot
	store    *stubStore
	rawStore *storage.Store
	pending  *stubPendingStore
	ai       *fakeAI
	media    *fakeMedia
}

func newTestEnv(t *testing.T, modify ...func(*Deps)) *testEnv {
	t.Helper()
	raw, err := storage.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := raw.Close(); closeErr != nil {
			t.Errorf("storage.Close: %v", closeErr)
		}
	})

	env := &testEnv{
		bot:      &fakeBot{},
		store:    &stubStore{Store: raw},
		rawStore: raw,
		pending:  newStubPendingStore(),
		ai:       &fakeAI{},
		media:    &fakeMedia{},
	}

	deps := Deps{
		Bot:              env.bot,
		Store:            env.store,
		AI:               env.ai,
		Pending:          env.pending,
		Media:            env.media,
		Logger:           zerolog.Nop(),
		AllowAllUsers:    true,
		ProgressInterval: time.Hour,
	}
	for _, fn := range modify {
		fn(&deps)
	}

	h, err := New(deps)
	if err != nil {
		t.Fatalf("handler.New: %v", err)
	}
	env.h = h
	return env
}

func cmdUpdate(text string) *models.Update {
	parts := strings.SplitN(text, " ", 2)
	cmdLen := len(parts[0])
	return &models.Update{Message: &models.Message{
		Text: text,
		Entities: []models.MessageEntity{{
			Type:   models.MessageEntityTypeBotCommand,
			Offset: 0,
			Length: cmdLen,
		}},
		Chat: models.Chat{ID: 1},
		From: &models.User{ID: 1},
	}}
}
