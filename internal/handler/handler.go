// Package handler processes incoming Telegram updates, commands, interactive prompts, and OpenAI requests.
package handler

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	tg "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/rs/zerolog"

	"telegram-chatgpt-bot/internal/logging"
	"telegram-chatgpt-bot/internal/storage"
)

const (
	defaultModel            = "gpt-5"
	defaultProgressInterval = 10 * time.Second
	audioHTTPTimeout        = 30 * time.Second
	maxAudioBytes           = 25 << 20 // 25 MiB (OpenAI Whisper limit)
	maxMessageLen           = 4000
)

// Bot wraps the Telegram bot methods used by the handler.
type Bot interface {
	SendMessage(ctx context.Context, params *tg.SendMessageParams) (*models.Message, error)
	GetFile(ctx context.Context, params *tg.GetFileParams) (*models.File, error)
	FileDownloadLink(file *models.File) string
	EditMessageText(ctx context.Context, params *tg.EditMessageTextParams) (*models.Message, error)
}

var _ Bot = (*tg.Bot)(nil)

// Store defines the persistence operations required by Handler.
type Store interface {
	SaveProject(ctx context.Context, name string) error
	ProjectExists(ctx context.Context, name string) (bool, error)
	ListProjects(ctx context.Context) ([]string, error)
	SaveProjectModel(ctx context.Context, name, model string) error
	SaveProjectInstruction(ctx context.Context, name, instr string) error
	LoadProjectInstruction(ctx context.Context, name string) (string, error)
	SaveProjectWebSearch(ctx context.Context, name, setting string) error
	LoadProjectWebSearch(ctx context.Context, name string) (string, error)
	SaveProjectReasoning(ctx context.Context, name, effort string) error
	LoadProjectReasoning(ctx context.Context, name string) (string, error)
	SaveProjectTranscribe(ctx context.Context, name, setting string) error
	LoadProjectTranscribe(ctx context.Context, name string) (string, error)
	LoadProjectConfig(ctx context.Context, project string) (storage.ProjectConfig, error)
	MapTopic(ctx context.Context, chatID int64, topicID int, project string) error
	UnmapTopic(ctx context.Context, chatID int64, topicID int) error
	GetMappedProject(ctx context.Context, chatID int64, topicID int) (string, error)
	SaveHistoryLimit(ctx context.Context, project string, limit int) error
	LoadHistoryLimit(ctx context.Context, project string) (int, error)
	AddHistoryMessage(ctx context.Context, project string, msg storage.HistoryMessage) error
	LoadProjectHistory(ctx context.Context, project string) ([]storage.HistoryMessage, error)
	CountProjectHistory(ctx context.Context, project string) (int, error)
	TrimProjectHistory(ctx context.Context, project string, limit int) error
	ClearProjectHistory(ctx context.Context, project string) (int, error)
}

var _ Store = (*storage.Store)(nil)

// WebSearchLocation holds optional approximate user location fields passed to OpenAI web search.
type WebSearchLocation struct {
	City     string
	Country  string
	Timezone string
}

// Deps supplies dependencies and runtime settings to construct a Handler.
type Deps struct {
	Bot               Bot
	Store             Store
	AI                AIClient
	Pending           PendingStore      // optional; defaults to NewMemoryPendingStore()
	Media             MediaFetcher      // optional; defaults to NewHTTPMediaFetcher(nil)
	Logger            zerolog.Logger    // optional; zero-value safely discards logs
	BotUsername       string            // optional; leading "@" is trimmed
	AllowedUsers      map[int64]bool    // defensively cloned; required unless AllowAllUsers is true
	AllowAllUsers     bool
	WebSearchLocation WebSearchLocation
	ProgressInterval  time.Duration // optional; defaults to 10s
}

// Handler processes Telegram updates using injected dependencies and instance-scoped concurrency state.
type Handler struct {
	bot              Bot
	store            Store
	ai               AIClient
	pending          PendingStore
	media            MediaFetcher
	logger           zerolog.Logger
	botUsername      string
	allowedUsers     map[int64]bool
	allowAllUsers    bool
	webSearch        WebSearchLocation
	progressInterval time.Duration

	threadQueuesMu sync.Mutex
	threadQueues   map[threadKey]*threadQueue
}

// New validates deps and constructs an isolated Handler instance.
func New(deps Deps) (*Handler, error) {
	if deps.Bot == nil {
		return nil, errors.New("handler: Bot is required")
	}
	if deps.Store == nil {
		return nil, errors.New("handler: Store is required")
	}
	if deps.AI == nil {
		return nil, errors.New("handler: AI client is required")
	}
	if deps.AllowAllUsers && len(deps.AllowedUsers) > 0 {
		return nil, errors.New("TBOT_ALLOW_ALL_USERS=true cannot be combined with TBOT_ALLOWED_USER_IDS")
	}

	var clonedUsers map[int64]bool
	if !deps.AllowAllUsers {
		clonedUsers = make(map[int64]bool, len(deps.AllowedUsers))
		for id, allowed := range deps.AllowedUsers {
			if id <= 0 {
				return nil, fmt.Errorf("invalid user id %d in allowed users", id)
			}
			if allowed {
				clonedUsers[id] = true
			}
		}
		if len(clonedUsers) == 0 {
			return nil, errors.New("TBOT_ALLOWED_USER_IDS must contain at least one numeric user ID (or set TBOT_ALLOW_ALL_USERS=true)")
		}
	}

	pending := deps.Pending
	if pending == nil {
		pending = NewMemoryPendingStore()
	}
	media := deps.Media
	if media == nil {
		media = NewHTTPMediaFetcher(nil)
	}
	progressInterval := deps.ProgressInterval
	if progressInterval <= 0 {
		progressInterval = defaultProgressInterval
	}

	return &Handler{
		bot:           deps.Bot,
		store:         deps.Store,
		ai:            deps.AI,
		pending:       pending,
		media:         media,
		logger:        deps.Logger,
		botUsername:   strings.TrimPrefix(strings.TrimSpace(deps.BotUsername), "@"),
		allowedUsers:  clonedUsers,
		allowAllUsers: deps.AllowAllUsers,
		webSearch: WebSearchLocation{
			City:     strings.TrimSpace(deps.WebSearchLocation.City),
			Country:  strings.TrimSpace(deps.WebSearchLocation.Country),
			Timezone: strings.TrimSpace(deps.WebSearchLocation.Timezone),
		},
		progressInterval: progressInterval,
		threadQueues:     make(map[threadKey]*threadQueue),
	}, nil
}

// HandleUpdate processes a Telegram update synchronously.
func (h *Handler) HandleUpdate(ctx context.Context, upd *models.Update) {
	if h == nil {
		return
	}
	h.handleUpdate(ctx, upd, nil)
}

func (h *Handler) handleUpdate(ctx context.Context, upd *models.Update, preReservedTicket *threadTicket) {
	if preReservedTicket != nil {
		defer h.cancelOrReleaseTicket(preReservedTicket)
	}

	if upd == nil || upd.CallbackQuery != nil || upd.Message == nil {
		return
	}

	msg := upd.Message
	chatID := msg.Chat.ID
	topicID := msg.MessageThreadID
	reqLog := logging.WithTrace(h.logger)

	if msg.From == nil {
		reqLog.Warn().Str("event", "ignored_no_sender").Int64("chat_id", chatID).Int("topic_id", topicID).Msg("ignoring message without sender")
		return
	}
	userLog := reqLog.With().Int64("user_id", msg.From.ID).Logger()
	log := &userLog

	text := msg.Text
	if text == "" {
		text = msg.Caption
	}
	log.Info().Str("event", "telegram_request").Int64("chat_id", chatID).Int("topic_id", topicID).Str("snippet", logging.Snippet(text, 30)).Msg("incoming message")

	if !h.isAuthorized(msg.From.ID) {
		h.sendText(ctx, log, chatID, topicID, "This bot is configured to work only with specific users in Telegram. But the bot source is open so that you can setup your own bot.")
		return
	}

	pKey := PendingKey{ChatID: chatID, TopicID: topicID, UserID: msg.From.ID}

	// Command handlers (run immediately without waiting behind in-flight ChatGPT calls).
	if cmd, args, ok := h.parseCommand(msg); ok {
		if h.handleCommand(ctx, log, chatID, topicID, pKey, cmd, args) {
			return
		}
	}

	// Interactive /set* pending prompt replies (run immediately without waiting on ChatGPT queue).
	if msg.Text != "" {
		if h.handlePending(ctx, log, chatID, topicID, pKey, msg.Text) {
			return
		}
	}

	h.handleChat(ctx, log, msg, text, preReservedTicket)
}

func (h *Handler) isAuthorized(userID int64) bool {
	return h.allowAllUsers || h.allowedUsers[userID]
}

func (h *Handler) sendText(ctx context.Context, log *zerolog.Logger, chatID int64, topicID int, text string) {
	if _, err := h.bot.SendMessage(ctx, &tg.SendMessageParams{
		ChatID:          chatID,
		MessageThreadID: topicID,
		Text:            text,
	}); err != nil {
		log.Error().Err(err).Int64("chat_id", chatID).Int("topic_id", topicID).Msg("failed to send message")
	}
}

func (h *Handler) sendReplyText(ctx context.Context, log *zerolog.Logger, chatID int64, topicID int, replyToID int, text string) {
	params := &tg.SendMessageParams{
		ChatID:          chatID,
		MessageThreadID: topicID,
		Text:            text,
	}
	if replyToID != 0 {
		params.ReplyParameters = &models.ReplyParameters{MessageID: replyToID}
	}
	if _, err := h.bot.SendMessage(ctx, params); err != nil {
		log.Error().Err(err).Int64("chat_id", chatID).Int("topic_id", topicID).Msg("failed to send reply message")
	}
}
