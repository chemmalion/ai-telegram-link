package handler

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/rs/zerolog"
)

// PendingKind identifies which two-step interactive command is awaiting a reply.
type PendingKind uint8

// Supported interactive pending command kinds.
const (
	PendingKindModel PendingKind = iota + 1
	PendingKindRule
	PendingKindWebSearch
	PendingKindReasoning
	PendingKindTranscribe
	PendingKindHistLimit
	PendingKindClearHist
)

// PendingKey scopes pending interactive command state to one user in one chat thread.
type PendingKey struct {
	ChatID  int64
	TopicID int
	UserID  int64
}

// PendingAction holds the pending command kind and target project name.
type PendingAction struct {
	Kind    PendingKind
	Project string
}

// PendingStore persists per-(chat, topic, user) pending interactive command state.
// Context and error returns allow external or TTL-enforcing implementations.
type PendingStore interface {
	Set(ctx context.Context, key PendingKey, action PendingAction) error
	Take(ctx context.Context, key PendingKey) (PendingAction, bool, error)
	Has(ctx context.Context, key PendingKey) (bool, error)
}

// MemoryPendingStore is an in-memory, concurrency-safe PendingStore.
type MemoryPendingStore struct {
	mu      sync.Mutex
	actions map[PendingKey]PendingAction
}

var _ PendingStore = (*MemoryPendingStore)(nil)

// NewMemoryPendingStore constructs an empty in-memory PendingStore.
func NewMemoryPendingStore() *MemoryPendingStore {
	return &MemoryPendingStore{
		actions: make(map[PendingKey]PendingAction),
	}
}

// Set stores or overwrites the pending action for key.
func (s *MemoryPendingStore) Set(ctx context.Context, key PendingKey, action PendingAction) error {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	s.mu.Lock()
	if s.actions == nil {
		s.actions = make(map[PendingKey]PendingAction)
	}
	s.actions[key] = action
	s.mu.Unlock()
	return nil
}

// Take atomically retrieves and deletes the pending action for key.
func (s *MemoryPendingStore) Take(ctx context.Context, key PendingKey) (PendingAction, bool, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return PendingAction{}, false, err
		}
	}
	s.mu.Lock()
	act, ok := s.actions[key]
	if ok {
		delete(s.actions, key)
	}
	s.mu.Unlock()
	return act, ok, nil
}

// Has reports whether a pending action exists for key without consuming it.
func (s *MemoryPendingStore) Has(ctx context.Context, key PendingKey) (bool, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return false, err
		}
	}
	s.mu.Lock()
	_, ok := s.actions[key]
	s.mu.Unlock()
	return ok, nil
}

func (h *Handler) handlePending(
	ctx context.Context,
	log *zerolog.Logger,
	chatID int64,
	topicID int,
	pKey PendingKey,
	text string,
) bool {
	act, ok, err := h.pending.Take(ctx, pKey)
	if err != nil {
		log.Error().Err(err).Int64("chat_id", chatID).Int("topic_id", topicID).Msg("failed to read pending action")
		h.sendText(ctx, log, chatID, topicID, "Failed to process pending action: "+err.Error())
		return true
	}
	if !ok {
		return false
	}

	proj := act.Project
	switch act.Kind {
	case PendingKindModel:
		model := strings.TrimSpace(text)
		if err := h.store.SaveProjectModel(ctx, proj, model); err != nil {
			h.sendText(ctx, log, chatID, topicID, "Save error: "+err.Error())
			return true
		}
		h.sendText(ctx, log, chatID, topicID, fmt.Sprintf("Project '%s' uses model '%s'.", proj, model))
		log.Info().Str("event", "set_model").Str("project", proj).Str("model", model).Msg("model set")
		return true

	case PendingKindRule:
		instr := strings.TrimSpace(text)
		if err := h.store.SaveProjectInstruction(ctx, proj, instr); err != nil {
			h.sendText(ctx, log, chatID, topicID, "Save error: "+err.Error())
			return true
		}
		h.sendText(ctx, log, chatID, topicID, "Instruction saved.")
		log.Info().Str("event", "set_rule").Str("project", proj).Msg("instruction saved")
		return true

	case PendingKindWebSearch:
		val := strings.ToLower(strings.TrimSpace(text))
		switch val {
		case "high", "medium", "low", "off":
			if err := h.store.SaveProjectWebSearch(ctx, proj, val); err != nil {
				h.sendText(ctx, log, chatID, topicID, "Save error: "+err.Error())
				return true
			}
			h.sendText(ctx, log, chatID, topicID, fmt.Sprintf("Web search for project '%s' set to %s.", proj, val))
			log.Info().Str("event", "set_websearch").Str("project", proj).Str("setting", val).Msg("websearch set")
		default:
			h.sendText(ctx, log, chatID, topicID, "Please enter one of: high, medium, low, off.")
		}
		return true

	case PendingKindReasoning:
		val := strings.ToLower(strings.TrimSpace(text))
		switch val {
		case "minimal", "low", "medium", "high":
			if err := h.store.SaveProjectReasoning(ctx, proj, val); err != nil {
				h.sendText(ctx, log, chatID, topicID, "Save error: "+err.Error())
				return true
			}
			h.sendText(ctx, log, chatID, topicID, fmt.Sprintf("Reasoning effort for project '%s' set to %s.", proj, val))
			log.Info().Str("event", "set_reasoning").Str("project", proj).Str("effort", val).Msg("reasoning set")
		default:
			h.sendText(ctx, log, chatID, topicID, "Please enter one of: minimal, low, medium, high.")
		}
		return true

	case PendingKindTranscribe:
		val := strings.ToLower(strings.TrimSpace(text))
		switch val {
		case "on", "off":
			if err := h.store.SaveProjectTranscribe(ctx, proj, val); err != nil {
				h.sendText(ctx, log, chatID, topicID, "Save error: "+err.Error())
				return true
			}
			h.sendText(ctx, log, chatID, topicID, fmt.Sprintf("Audio transcription for project '%s' set to %s.", proj, val))
			log.Info().Str("event", "set_transcribe").Str("project", proj).Str("setting", val).Msg("transcribe set")
		default:
			h.sendText(ctx, log, chatID, topicID, "Please enter one of: on, off.")
		}
		return true

	case PendingKindHistLimit:
		limitStr := strings.TrimSpace(text)
		limit, err := strconv.Atoi(limitStr)
		if err != nil || limit < 0 {
			h.sendText(ctx, log, chatID, topicID, "Please enter a non-negative integer.")
			return true
		}
		if err := h.store.SaveHistoryLimit(ctx, proj, limit); err != nil {
			h.sendText(ctx, log, chatID, topicID, "Save error: "+err.Error())
			return true
		}
		h.sendText(ctx, log, chatID, topicID, fmt.Sprintf("History limit for project '%s' set to %d.", proj, limit))
		log.Info().Str("event", "set_history_limit").Str("project", proj).Int("limit", limit).Msg("history limit set")
		return true

	case PendingKindClearHist:
		resp := strings.ToLower(strings.TrimSpace(text))
		if resp != "confirm" {
			h.sendText(ctx, log, chatID, topicID, "Cancelled.")
			return true
		}
		removed, err := h.store.ClearProjectHistory(ctx, proj)
		if err != nil {
			h.sendText(ctx, log, chatID, topicID, "Clear error: "+err.Error())
			return true
		}
		h.sendText(ctx, log, chatID, topicID, fmt.Sprintf("Cleared %d messages from project '%s'.", removed, proj))
		log.Info().Str("event", "clear_history").Str("project", proj).Int("removed", removed).Msg("history cleared")
		return true

	default:
		return false
	}
}
