package storage

// Transitional Phase 3A bridge keeping package-level storage functions available
// for internal/handler until Phase 3B injects Store into handler.Handler and
// deletes this file.

import (
	"context"
	"sync"
)

var (
	defaultStoreMu sync.RWMutex
	defaultStore   *Store
)

// SetDefault binds s as the transitional default store used by package-level helpers.
// Removed in Phase 3B once internal/handler injects Store via constructor.
func SetDefault(s *Store) {
	defaultStoreMu.Lock()
	defaultStore = s
	defaultStoreMu.Unlock()
}

func getDefault() *Store {
	defaultStoreMu.RLock()
	s := defaultStore
	defaultStoreMu.RUnlock()
	return s
}

// Init opens the database at path and sets it as the transitional default store.
func Init(path string) error {
	s, err := Open(path)
	if err != nil {
		return err
	}
	SetDefault(s)
	return nil
}

// Close closes and clears the transitional default store.
func Close() error {
	defaultStoreMu.Lock()
	s := defaultStore
	defaultStore = nil
	defaultStoreMu.Unlock()
	if s == nil {
		return nil
	}
	return s.Close()
}

// SaveProject registers a project name using the transitional default store.
func SaveProject(name string) error {
	return getDefault().SaveProject(context.Background(), name)
}

// ProjectExists checks if a project exists using the transitional default store.
func ProjectExists(name string) (bool, error) {
	return getDefault().ProjectExists(context.Background(), name)
}

// SaveProjectModel stores the selected model using the transitional default store.
func SaveProjectModel(name, model string) error {
	return getDefault().SaveProjectModel(context.Background(), name, model)
}

// LoadProjectModel loads the stored model using the transitional default store.
func LoadProjectModel(name string) (string, error) {
	return getDefault().LoadProjectModel(context.Background(), name)
}

// SaveProjectWebSearch stores web search setting using the transitional default store.
func SaveProjectWebSearch(name, setting string) error {
	return getDefault().SaveProjectWebSearch(context.Background(), name, setting)
}

// LoadProjectWebSearch loads web search setting using the transitional default store.
func LoadProjectWebSearch(name string) (string, error) {
	return getDefault().LoadProjectWebSearch(context.Background(), name)
}

// SaveProjectReasoning stores reasoning effort using the transitional default store.
func SaveProjectReasoning(name, effort string) error {
	return getDefault().SaveProjectReasoning(context.Background(), name, effort)
}

// LoadProjectReasoning loads reasoning effort using the transitional default store.
func LoadProjectReasoning(name string) (string, error) {
	return getDefault().LoadProjectReasoning(context.Background(), name)
}

// SaveProjectTranscribe stores transcription setting using the transitional default store.
func SaveProjectTranscribe(name, setting string) error {
	return getDefault().SaveProjectTranscribe(context.Background(), name, setting)
}

// LoadProjectTranscribe loads transcription setting using the transitional default store.
func LoadProjectTranscribe(name string) (string, error) {
	return getDefault().LoadProjectTranscribe(context.Background(), name)
}

// SaveProjectInstruction stores custom instruction using the transitional default store.
func SaveProjectInstruction(name, instr string) error {
	return getDefault().SaveProjectInstruction(context.Background(), name, instr)
}

// LoadProjectInstruction loads custom instruction using the transitional default store.
func LoadProjectInstruction(name string) (string, error) {
	return getDefault().LoadProjectInstruction(context.Background(), name)
}

// MapTopic maps a chat topic to a project using the transitional default store.
func MapTopic(chatID int64, topicID int, project string) error {
	return getDefault().MapTopic(context.Background(), chatID, topicID, project)
}

// UnmapTopic removes a topic mapping using the transitional default store.
func UnmapTopic(chatID int64, topicID int) error {
	return getDefault().UnmapTopic(context.Background(), chatID, topicID)
}

// GetMappedProject loads the mapped project using the transitional default store.
func GetMappedProject(chatID int64, topicID int) (string, error) {
	return getDefault().GetMappedProject(context.Background(), chatID, topicID)
}

// ListProjects lists stored project names using the transitional default store.
func ListProjects() ([]string, error) {
	return getDefault().ListProjects(context.Background())
}

// SaveHistoryLimit sets the history limit using the transitional default store.
func SaveHistoryLimit(project string, limit int) error {
	return getDefault().SaveHistoryLimit(context.Background(), project, limit)
}

// LoadHistoryLimit loads the history limit using the transitional default store.
func LoadHistoryLimit(project string) (int, error) {
	return getDefault().LoadHistoryLimit(context.Background(), project)
}

// AddHistoryMessage adds a message using the transitional default store.
func AddHistoryMessage(project string, msg HistoryMessage) error {
	return getDefault().AddHistoryMessage(context.Background(), project, msg)
}

// LoadProjectHistory loads history messages using the transitional default store.
func LoadProjectHistory(project string) ([]HistoryMessage, error) {
	return getDefault().LoadProjectHistory(context.Background(), project)
}

// CountProjectHistory counts stored messages using the transitional default store.
func CountProjectHistory(project string) (int, error) {
	return getDefault().CountProjectHistory(context.Background(), project)
}

// TrimProjectHistory trims stored messages using the transitional default store.
func TrimProjectHistory(project string, limit int) error {
	return getDefault().TrimProjectHistory(context.Background(), project, limit)
}

// ClearProjectHistory clears stored messages using the transitional default store.
func ClearProjectHistory(project string) (int, error) {
	return getDefault().ClearProjectHistory(context.Background(), project)
}
