// Package handler processes incoming Telegram updates, commands, interactive prompts, and OpenAI requests.
package handler

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	tg "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	openai "github.com/openai/openai-go/v2"
	"github.com/openai/openai-go/v2/option"
	"github.com/openai/openai-go/v2/packages/param"
	"github.com/openai/openai-go/v2/responses"
	"github.com/openai/openai-go/v2/shared/constant"
	"github.com/rs/zerolog"

	"telegram-chatgpt-bot/internal/logging"
	"telegram-chatgpt-bot/internal/storage"
)

const (
	defaultModel     = "gpt-5"
	audioHTTPTimeout = 30 * time.Second
	maxAudioBytes    = 25 << 20 // 25 MiB (OpenAI Whisper limit)
)

type pendingKind uint8

const (
	pendingKindModel pendingKind = iota + 1
	pendingKindRule
	pendingKindWebSearch
	pendingKindReasoning
	pendingKindTranscribe
	pendingKindHistLimit
	pendingKindClearHist
)

type pendingKey struct {
	chatID  int64
	topicID int
	userID  int64
}

type pendingAction struct {
	kind    pendingKind
	project string
}

type threadKey struct {
	chatID  int64
	topicID int
}

type threadTicket struct {
	key      threadKey
	ready    chan struct{}
	released bool // guarded by threadQueuesMu
}

type threadQueue struct {
	busy    bool
	waiters []*threadTicket
}

var (
	pendingMu      sync.Mutex
	pendingActions = map[pendingKey]pendingAction{}

	threadQueuesMu sync.Mutex
	threadQueues   = map[threadKey]*threadQueue{}

	botUsernameMu sync.RWMutex
	botUsername   string

	allowedUsers      map[int64]bool
	allowAllUsers     bool
	chatGPTKey        string
	webSearchCity     string
	webSearchCountry  string
	webSearchTimezone string

	audioHTTPClient = &http.Client{Timeout: audioHTTPTimeout}

	// wrappers around storage functions for easier testing
	saveProject            = storage.SaveProject
	projectExists          = storage.ProjectExists
	mapTopic               = storage.MapTopic
	unmapTopic             = storage.UnmapTopic
	saveProjectModel       = storage.SaveProjectModel
	saveProjectInstruction = storage.SaveProjectInstruction
	saveProjectWebSearch   = storage.SaveProjectWebSearch
	saveProjectReasoning   = storage.SaveProjectReasoning
	saveProjectTranscribe  = storage.SaveProjectTranscribe
	saveHistoryLimit       = storage.SaveHistoryLimit
	clearProjectHistory    = storage.ClearProjectHistory

	// wrappers around OpenAI and HTTP functions for easier testing
	newOpenAIClient = func() *openai.Client {
		c := openai.NewClient(option.WithAPIKey(chatGPTKey))
		return &c
	}
	openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
		resp, err := client.Responses.New(ctx, params)
		if err != nil {
			return "", err
		}
		return resp.OutputText(), nil
	}
	openAITranscribe = func(ctx context.Context, client *openai.Client, r io.Reader) (string, error) {
		tResp, err := client.Audio.Transcriptions.New(ctx, openai.AudioTranscriptionNewParams{
			File:  r,
			Model: openai.AudioModelWhisper1,
		})
		if err != nil {
			return "", err
		}
		return tResp.Text, nil
	}
	httpGetFunc = func(ctx context.Context, url string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		return audioHTTPClient.Do(req)
	}
	newTicker = time.NewTicker
)

// LegacyConfig carries validated runtime settings into the handler package during Phase 3A.
// Transitional: LegacyConfig, Configure, and Init are removed in Phase 3B once
// handler.Handler replaces package-level globals.
type LegacyConfig struct {
	ChatGPTKey        string
	AllowedUsers      map[int64]bool
	AllowAllUsers     bool
	WebSearchCity     string
	WebSearchCountry  string
	WebSearchTimezone string
}

// Configure sets package-level handler settings from an already-validated configuration.
// Transitional: removed in Phase 3B once handler.Handler injects dependencies via constructor.
func Configure(cfg LegacyConfig) error {
	allowedUsers = nil
	allowAllUsers = false
	chatGPTKey = ""
	webSearchCity = ""
	webSearchCountry = ""
	webSearchTimezone = ""

	key := strings.TrimSpace(cfg.ChatGPTKey)
	if key == "" {
		return errors.New("TBOT_CHATGPT_KEY env var is required")
	}
	if cfg.AllowAllUsers && len(cfg.AllowedUsers) > 0 {
		return errors.New("TBOT_ALLOW_ALL_USERS=true cannot be combined with TBOT_ALLOWED_USER_IDS")
	}

	var cloned map[int64]bool
	if !cfg.AllowAllUsers {
		cloned = make(map[int64]bool, len(cfg.AllowedUsers))
		for id, ok := range cfg.AllowedUsers {
			if id <= 0 {
				return fmt.Errorf("invalid user id %d in allowed users", id)
			}
			if ok {
				cloned[id] = true
			}
		}
		if len(cloned) == 0 {
			return errors.New("TBOT_ALLOWED_USER_IDS must contain at least one numeric user ID (or set TBOT_ALLOW_ALL_USERS=true)")
		}
	}

	chatGPTKey = key
	allowedUsers = cloned
	allowAllUsers = cfg.AllowAllUsers
	webSearchCity = strings.TrimSpace(cfg.WebSearchCity)
	webSearchCountry = strings.TrimSpace(cfg.WebSearchCountry)
	webSearchTimezone = strings.TrimSpace(cfg.WebSearchTimezone)
	return nil
}

// Init loads and validates handler configuration from environment variables.
// Transitional: removed in Phase 3B once handler.Handler replaces package-level globals.
func Init() error {
	allowedUsers = nil
	allowAllUsers = false
	chatGPTKey = ""
	webSearchCity = ""
	webSearchCountry = ""
	webSearchTimezone = ""

	key := strings.TrimSpace(os.Getenv("TBOT_CHATGPT_KEY"))
	if key == "" {
		return errors.New("TBOT_CHATGPT_KEY env var is required")
	}

	users, allowAll, err := parseAllowedUsers()
	if err != nil {
		return err
	}

	chatGPTKey = key
	allowedUsers = users
	allowAllUsers = allowAll
	webSearchCity = strings.TrimSpace(os.Getenv("TBOT_WEBSEARCH_CITY"))
	webSearchCountry = strings.TrimSpace(os.Getenv("TBOT_WEBSEARCH_COUNTRY"))
	webSearchTimezone = strings.TrimSpace(os.Getenv("TBOT_WEBSEARCH_TIMEZONE"))
	return nil
}

func parseAllowedUsers() (map[int64]bool, bool, error) {
	allowAllRaw := strings.TrimSpace(os.Getenv("TBOT_ALLOW_ALL_USERS"))
	var allowAll bool
	switch strings.ToLower(allowAllRaw) {
	case "", "false":
		allowAll = false
	case "true":
		allowAll = true
	default:
		return nil, false, fmt.Errorf("invalid TBOT_ALLOW_ALL_USERS value %q (expected true or false)", allowAllRaw)
	}

	idsEnv := strings.TrimSpace(os.Getenv("TBOT_ALLOWED_USER_IDS"))
	if allowAll && idsEnv != "" {
		return nil, false, errors.New("TBOT_ALLOW_ALL_USERS=true cannot be combined with TBOT_ALLOWED_USER_IDS")
	}
	if allowAll {
		return nil, true, nil
	}
	if idsEnv == "" {
		return nil, false, errors.New("TBOT_ALLOWED_USER_IDS must contain at least one numeric user ID (or set TBOT_ALLOW_ALL_USERS=true)")
	}

	parsed := make(map[int64]bool)
	for _, p := range strings.Split(idsEnv, ",") {
		s := strings.TrimSpace(p)
		if s == "" {
			return nil, false, errors.New("empty entry in TBOT_ALLOWED_USER_IDS")
		}
		id, err := strconv.ParseInt(s, 10, 64)
		if err != nil || id <= 0 {
			return nil, false, fmt.Errorf("invalid user id %q in TBOT_ALLOWED_USER_IDS", s)
		}
		parsed[id] = true
	}
	if len(parsed) == 0 {
		return nil, false, errors.New("TBOT_ALLOWED_USER_IDS must contain at least one numeric user ID (or set TBOT_ALLOW_ALL_USERS=true)")
	}
	return parsed, false, nil
}

// SetBotUsername sets the bot's Telegram username (used for group command matching).
func SetBotUsername(username string) {
	clean := strings.TrimPrefix(strings.TrimSpace(username), "@")
	botUsernameMu.Lock()
	botUsername = clean
	botUsernameMu.Unlock()
}

func getBotUsername() string {
	botUsernameMu.RLock()
	u := botUsername
	botUsernameMu.RUnlock()
	return u
}

func isAuthorized(userID int64) bool {
	return allowAllUsers || allowedUsers[userID]
}

func setPending(key pendingKey, action pendingAction) {
	pendingMu.Lock()
	pendingActions[key] = action
	pendingMu.Unlock()
}

func takePending(key pendingKey) (pendingAction, bool) {
	pendingMu.Lock()
	act, ok := pendingActions[key]
	if ok {
		delete(pendingActions, key)
	}
	pendingMu.Unlock()
	return act, ok
}

func hasPending(key pendingKey) bool {
	pendingMu.Lock()
	_, ok := pendingActions[key]
	pendingMu.Unlock()
	return ok
}

func reserveThread(key threadKey) *threadTicket {
	threadQueuesMu.Lock()
	defer threadQueuesMu.Unlock()

	q := threadQueues[key]
	if q == nil {
		q = &threadQueue{}
		threadQueues[key] = q
	}
	t := &threadTicket{
		key:   key,
		ready: make(chan struct{}),
	}
	if !q.busy {
		q.busy = true
		close(t.ready)
	} else {
		q.waiters = append(q.waiters, t)
	}
	return t
}

func waitTicket(ctx context.Context, t *threadTicket) bool {
	if ctx.Err() != nil {
		cancelOrReleaseTicket(t)
		return false
	}
	select {
	case <-t.ready:
		return true
	default:
	}
	select {
	case <-t.ready:
		return true
	case <-ctx.Done():
		cancelOrReleaseTicket(t)
		return false
	}
}

func cancelOrReleaseTicket(t *threadTicket) {
	threadQueuesMu.Lock()
	defer threadQueuesMu.Unlock()

	if t.released {
		return
	}
	q := threadQueues[t.key]
	if q == nil {
		t.released = true
		return
	}
	for i, w := range q.waiters {
		if w == t {
			copy(q.waiters[i:], q.waiters[i+1:])
			q.waiters[len(q.waiters)-1] = nil
			q.waiters = q.waiters[:len(q.waiters)-1]
			t.released = true
			return
		}
	}
	// Ownership was already transferred to t concurrently; pass it on.
	releaseTicketLocked(t)
}

func releaseTicket(t *threadTicket) {
	threadQueuesMu.Lock()
	defer threadQueuesMu.Unlock()
	releaseTicketLocked(t)
}

func releaseTicketLocked(t *threadTicket) {
	if t.released {
		return
	}
	t.released = true
	q := threadQueues[t.key]
	if q == nil {
		return
	}
	if len(q.waiters) > 0 {
		next := q.waiters[0]
		q.waiters[0] = nil
		q.waiters = q.waiters[1:]
		close(next.ready)
		return
	}
	q.busy = false
	delete(threadQueues, t.key)
}

// Dispatcher schedules incoming Telegram updates while preserving per-thread FIFO order
// for ChatGPT requests and allowing graceful drain on shutdown.
type Dispatcher struct {
	wg sync.WaitGroup
}

// NewDispatcher creates a Dispatcher for long-polling update delivery.
func NewDispatcher() *Dispatcher {
	return &Dispatcher{}
}

// Dispatch reserves per-thread FIFO slots synchronously for ChatGPT requests and
// runs update handling asynchronously in a tracked goroutine.
func (d *Dispatcher) Dispatch(ctx context.Context, b Bot, upd *models.Update) {
	var ticket *threadTicket
	if shouldReserveChatTicket(upd) {
		ticket = reserveThread(threadKey{
			chatID:  upd.Message.Chat.ID,
			topicID: upd.Message.MessageThreadID,
		})
	}
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		handleUpdate(ctx, b, upd, ticket)
	}()
}

// Wait blocks until all dispatched update goroutines finish.
func (d *Dispatcher) Wait() {
	d.wg.Wait()
}

func shouldReserveChatTicket(upd *models.Update) bool {
	if upd == nil || upd.CallbackQuery != nil || upd.Message == nil || upd.Message.From == nil {
		return false
	}
	msg := upd.Message
	if !isAuthorized(msg.From.ID) {
		return false
	}
	if _, _, ok := parseCommand(msg); ok {
		return false
	}
	if msg.Text != "" && hasPending(pendingKey{
		chatID:  msg.Chat.ID,
		topicID: msg.MessageThreadID,
		userID:  msg.From.ID,
	}) {
		return false
	}
	text := msg.Text
	if text == "" {
		text = msg.Caption
	}
	if text == "" && len(msg.Photo) == 0 && msg.Voice == nil && msg.Audio == nil {
		return false
	}
	if _, err := storage.GetMappedProject(msg.Chat.ID, msg.MessageThreadID); err != nil {
		return false
	}
	return true
}

// Bot wraps the telegram bot methods used by the handler.
type Bot interface {
	SendMessage(ctx context.Context, params *tg.SendMessageParams) (*models.Message, error)
	GetFile(ctx context.Context, params *tg.GetFileParams) (*models.File, error)
	FileDownloadLink(file *models.File) string
	EditMessageText(ctx context.Context, params *tg.EditMessageTextParams) (*models.Message, error)
}

func sendText(ctx context.Context, b Bot, log *zerolog.Logger, chatID int64, topicID int, text string) {
	if _, err := b.SendMessage(ctx, &tg.SendMessageParams{
		ChatID:          chatID,
		MessageThreadID: topicID,
		Text:            text,
	}); err != nil {
		log.Error().Err(err).Int64("chat_id", chatID).Int("topic_id", topicID).Msg("failed to send message")
	}
}

func sendReplyText(ctx context.Context, b Bot, log *zerolog.Logger, chatID int64, topicID int, replyToID int, text string) {
	params := &tg.SendMessageParams{
		ChatID:          chatID,
		MessageThreadID: topicID,
		Text:            text,
	}
	if replyToID != 0 {
		params.ReplyParameters = &models.ReplyParameters{MessageID: replyToID}
	}
	if _, err := b.SendMessage(ctx, params); err != nil {
		log.Error().Err(err).Int64("chat_id", chatID).Int("topic_id", topicID).Msg("failed to send reply message")
	}
}

func downloadAudio(ctx context.Context, log *zerolog.Logger, url string) ([]byte, string) {
	resp, err := httpGetFunc(ctx, url)
	if err != nil {
		log.Error().Err(err).Msg("failed to download audio")
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, "audio download timed out"
		}
		return nil, "failed to download audio file"
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			log.Warn().Err(closeErr).Msg("failed to close audio response body")
		}
	}()
	if resp.StatusCode != http.StatusOK {
		log.Warn().Int("status_code", resp.StatusCode).Msg("unexpected HTTP status downloading audio")
		return nil, fmt.Sprintf("audio download returned HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > maxAudioBytes {
		log.Warn().Int64("content_length", resp.ContentLength).Msg("audio file exceeds max size")
		return nil, "audio file exceeds 25 MiB limit"
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAudioBytes+1))
	if err != nil {
		log.Error().Err(err).Msg("failed to read audio response")
		return nil, "failed to read audio file"
	}
	if int64(len(data)) > maxAudioBytes {
		log.Warn().Int("bytes_read", len(data)).Msg("audio file exceeds max size")
		return nil, "audio file exceeds 25 MiB limit"
	}
	return data, ""
}

// HandleUpdate processes a Telegram update synchronously.
func HandleUpdate(ctx context.Context, b Bot, upd *models.Update) {
	handleUpdate(ctx, b, upd, nil)
}

func handleUpdate(ctx context.Context, b Bot, upd *models.Update, preReservedTicket *threadTicket) {
	if preReservedTicket != nil {
		defer cancelOrReleaseTicket(preReservedTicket)
	}

	ctx = logging.Context(ctx)

	if upd == nil || upd.CallbackQuery != nil {
		return
	}

	if upd.Message == nil {
		return
	}
	msg := upd.Message
	chatID := msg.Chat.ID
	topicID := msg.MessageThreadID
	if msg.From == nil {
		logging.Ctx(ctx).Warn().Str("event", "ignored_no_sender").Int64("chat_id", chatID).Int("topic_id", topicID).Msg("ignoring message without sender")
		return
	}
	ctx = logging.WithUser(ctx, msg.From.ID)

	text := msg.Text
	if text == "" {
		text = msg.Caption
	}
	log := logging.Ctx(ctx)
	log.Info().Str("event", "telegram_request").Int64("chat_id", chatID).Int("topic_id", topicID).Str("snippet", logging.Snippet(text, 30)).Msg("incoming message")

	if !isAuthorized(msg.From.ID) {
		sendText(ctx, b, log, chatID, topicID, "This bot is configured to work only with specific users in Telegram. But the bot source is open so that you can setup your own bot.")
		return
	}

	pKey := pendingKey{chatID: chatID, topicID: topicID, userID: msg.From.ID}

	// Command handlers (run immediately without waiting behind in-flight ChatGPT calls)
	if cmd, args, ok := parseCommand(msg); ok {
		switch cmd {
		case "newproject":
			if args == "" {
				sendText(ctx, b, log, chatID, topicID, "Usage: /newproject <projectName>")
				return
			}
			if err := saveProject(args); err != nil {
				sendText(ctx, b, log, chatID, topicID, "Save failed: "+err.Error())
				return
			}
			sendText(ctx, b, log, chatID, topicID, "Project '"+args+"' registered.")
			log.Info().Str("event", "new_project").Str("project", args).Msg("project registered")
			return

		case "settopic":
			proj := args
			if proj == "" {
				sendText(ctx, b, log, chatID, topicID, "Usage: /settopic <projectName>")
				return
			}
			if exists, err := projectExists(proj); err != nil || !exists {
				sendText(ctx, b, log, chatID, topicID, "Project not found.")
				return
			}
			if err := mapTopic(chatID, topicID, proj); err != nil {
				sendText(ctx, b, log, chatID, topicID, "Failed to map topic: "+err.Error())
				return
			}
			sendText(ctx, b, log, chatID, topicID, "Topic mapped to project '"+proj+"'.")
			log.Info().Str("event", "map_topic").Int64("chat_id", chatID).Int("topic_id", topicID).Str("project", proj).Msg("topic mapped")
			return

		case "unsettopic":
			if topicID == 0 {
				sendText(ctx, b, log, chatID, topicID, "Must be in a topic thread.")
				return
			}
			if err := unmapTopic(chatID, topicID); err != nil {
				sendText(ctx, b, log, chatID, topicID, "Failed to unmap: "+err.Error())
				return
			}
			sendText(ctx, b, log, chatID, topicID, "Topic unmapped.")
			log.Info().Str("event", "unmap_topic").Int64("chat_id", chatID).Int("topic_id", topicID).Msg("topic unmapped")
			return

		case "setmodel":
			proj := args
			if proj == "" {
				sendText(ctx, b, log, chatID, topicID, "Usage: /setmodel <projectName>")
				return
			}
			if exists, err := storage.ProjectExists(proj); err != nil || !exists {
				sendText(ctx, b, log, chatID, topicID, "Project not found.")
				return
			}
			setPending(pKey, pendingAction{kind: pendingKindModel, project: proj})
			sendText(ctx, b, log, chatID, topicID, "Enter model name")
			log.Info().Str("event", "model_request").Str("project", proj).Msg("model requested")
			return

		case "setrule":
			proj := args
			if proj == "" {
				sendText(ctx, b, log, chatID, topicID, "Usage: /setrule <projectName>")
				return
			}
			if exists, err := storage.ProjectExists(proj); err != nil || !exists {
				sendText(ctx, b, log, chatID, topicID, "Project not found.")
				return
			}
			setPending(pKey, pendingAction{kind: pendingKindRule, project: proj})
			sendText(ctx, b, log, chatID, topicID, "Enter your custom instruction")
			log.Info().Str("event", "rule_request").Str("project", proj).Msg("rule requested")
			return

		case "showrule":
			proj := args
			if proj == "" {
				sendText(ctx, b, log, chatID, topicID, "Usage: /showrule <projectName>")
				return
			}
			instr, err := storage.LoadProjectInstruction(proj)
			if err != nil || instr == "" {
				sendText(ctx, b, log, chatID, topicID, fmt.Sprintf("No instruction set for project '%s'.", proj))
			} else {
				sendText(ctx, b, log, chatID, topicID, fmt.Sprintf("Instruction for project '%s':\n%s", proj, instr))
			}
			return

		case "websearch":
			proj := args
			if proj == "" {
				sendText(ctx, b, log, chatID, topicID, "Usage: /websearch <projectName>")
				return
			}
			if exists, err := storage.ProjectExists(proj); err != nil || !exists {
				sendText(ctx, b, log, chatID, topicID, "Project not found.")
				return
			}
			setting, err := storage.LoadProjectWebSearch(proj)
			if err != nil {
				log.Warn().Err(err).Str("project", proj).Msg("failed to load websearch setting")
			}
			sendText(ctx, b, log, chatID, topicID, fmt.Sprintf("Web search for project '%s' is %s.", proj, setting))
			return

		case "setwebsearch":
			proj := args
			if proj == "" {
				sendText(ctx, b, log, chatID, topicID, "Usage: /setwebsearch <projectName>")
				return
			}
			if exists, err := storage.ProjectExists(proj); err != nil || !exists {
				sendText(ctx, b, log, chatID, topicID, "Project not found.")
				return
			}
			setPending(pKey, pendingAction{kind: pendingKindWebSearch, project: proj})
			sendText(ctx, b, log, chatID, topicID, "Enter web search setting (high, medium, low, off).")
			log.Info().Str("event", "websearch_request").Str("project", proj).Msg("websearch requested")
			return

		case "reasoning":
			proj := args
			if proj == "" {
				sendText(ctx, b, log, chatID, topicID, "Usage: /reasoning <projectName>")
				return
			}
			if exists, err := storage.ProjectExists(proj); err != nil || !exists {
				sendText(ctx, b, log, chatID, topicID, "Project not found.")
				return
			}
			effort, err := storage.LoadProjectReasoning(proj)
			if err != nil {
				log.Warn().Err(err).Str("project", proj).Msg("failed to load reasoning effort")
			}
			sendText(ctx, b, log, chatID, topicID, fmt.Sprintf("Reasoning effort for project '%s' is %s.", proj, effort))
			return

		case "setreasoning":
			proj := args
			if proj == "" {
				sendText(ctx, b, log, chatID, topicID, "Usage: /setreasoning <projectName>")
				return
			}
			if exists, err := storage.ProjectExists(proj); err != nil || !exists {
				sendText(ctx, b, log, chatID, topicID, "Project not found.")
				return
			}
			setPending(pKey, pendingAction{kind: pendingKindReasoning, project: proj})
			sendText(ctx, b, log, chatID, topicID, "Enter reasoning effort (minimal, low, medium, high).")
			log.Info().Str("event", "reasoning_request").Str("project", proj).Msg("reasoning requested")
			return

		case "transcribe":
			proj := args
			if proj == "" {
				sendText(ctx, b, log, chatID, topicID, "Usage: /transcribe <projectName>")
				return
			}
			if exists, err := storage.ProjectExists(proj); err != nil || !exists {
				sendText(ctx, b, log, chatID, topicID, "Project not found.")
				return
			}
			setting, err := storage.LoadProjectTranscribe(proj)
			if err != nil {
				log.Warn().Err(err).Str("project", proj).Msg("failed to load transcribe setting")
			}
			sendText(ctx, b, log, chatID, topicID, fmt.Sprintf("Audio transcription for project '%s' is %s.", proj, setting))
			return

		case "settranscribe":
			proj := args
			if proj == "" {
				sendText(ctx, b, log, chatID, topicID, "Usage: /settranscribe <projectName>")
				return
			}
			if exists, err := storage.ProjectExists(proj); err != nil || !exists {
				sendText(ctx, b, log, chatID, topicID, "Project not found.")
				return
			}
			setPending(pKey, pendingAction{kind: pendingKindTranscribe, project: proj})
			sendText(ctx, b, log, chatID, topicID, "Enable audio transcription? (on, off)")
			log.Info().Str("event", "transcribe_request").Str("project", proj).Msg("transcribe requested")
			return

		case "history":
			proj := args
			if proj == "" {
				sendText(ctx, b, log, chatID, topicID, "Usage: /history <projectName>")
				return
			}
			if exists, err := storage.ProjectExists(proj); err != nil || !exists {
				sendText(ctx, b, log, chatID, topicID, "Project not found.")
				return
			}
			limit, err := storage.LoadHistoryLimit(proj)
			if err != nil {
				log.Warn().Err(err).Str("project", proj).Msg("failed to load history limit")
			}
			count, err := storage.CountProjectHistory(proj)
			if err != nil {
				log.Warn().Err(err).Str("project", proj).Msg("failed to count project history")
			}
			sendText(ctx, b, log, chatID, topicID, fmt.Sprintf("For project '%s' history limit is %d and there are %d stored messages.", proj, limit, count))
			return

		case "historymessages":
			proj := args
			if proj == "" {
				sendText(ctx, b, log, chatID, topicID, "Usage: /historymessages <projectName>")
				return
			}
			if exists, err := storage.ProjectExists(proj); err != nil || !exists {
				sendText(ctx, b, log, chatID, topicID, "Project not found.")
				return
			}
			hist, err := storage.LoadProjectHistory(proj)
			if err != nil || len(hist) == 0 {
				sendText(ctx, b, log, chatID, topicID, "No stored messages.")
				return
			}
			var sb strings.Builder
			for _, h := range hist {
				when := time.Unix(h.When, 0).Format("15:04:05 02.01.2006")
				snippet := []rune(h.Content)
				if len(snippet) > 30 {
					snippet = snippet[:30]
				}
				fmt.Fprintf(&sb, "%s %s:\n%s\n\n", when, h.WhoName, string(snippet))
			}
			out := strings.TrimSpace(sb.String())
			sendText(ctx, b, log, chatID, topicID, out)
			return

		case "sethistorylimit":
			proj := args
			if proj == "" {
				sendText(ctx, b, log, chatID, topicID, "Usage: /sethistorylimit <projectName>")
				return
			}
			if exists, err := storage.ProjectExists(proj); err != nil || !exists {
				sendText(ctx, b, log, chatID, topicID, "Project not found.")
				return
			}
			setPending(pKey, pendingAction{kind: pendingKindHistLimit, project: proj})
			sendText(ctx, b, log, chatID, topicID, "Enter new history limit (0 to disable).")
			log.Info().Str("event", "history_limit_request").Str("project", proj).Msg("history limit requested")
			return

		case "clearhistory":
			proj := args
			if proj == "" {
				sendText(ctx, b, log, chatID, topicID, "Usage: /clearhistory <projectName>")
				return
			}
			if exists, err := storage.ProjectExists(proj); err != nil || !exists {
				sendText(ctx, b, log, chatID, topicID, "Project not found.")
				return
			}
			count, err := storage.CountProjectHistory(proj)
			if err != nil {
				log.Warn().Err(err).Str("project", proj).Msg("failed to count project history")
			}
			setPending(pKey, pendingAction{kind: pendingKindClearHist, project: proj})
			sendText(ctx, b, log, chatID, topicID, fmt.Sprintf("The %d messages will be removed from the '%s' project. Please type the word 'confirm' to continue.", count, proj))
			log.Info().Str("event", "clear_history_request").Str("project", proj).Int("count", count).Msg("clear history requested")
			return

		case "listprojects":
			projs, err := storage.ListProjects()
			if err != nil {
				log.Warn().Err(err).Msg("failed to list projects")
			}
			sendText(ctx, b, log, chatID, topicID, "Projects: "+strings.Join(projs, ", "))
			return
		}
	}

	// Interactive /set* pending prompt replies (run immediately without waiting on ChatGPT queue)
	if msg.Text != "" {
		if act, ok := takePending(pKey); ok {
			proj := act.project
			switch act.kind {
			case pendingKindModel:
				model := strings.TrimSpace(msg.Text)
				if err := saveProjectModel(proj, model); err != nil {
					sendText(ctx, b, log, chatID, topicID, "Save error: "+err.Error())
					return
				}
				sendText(ctx, b, log, chatID, topicID, fmt.Sprintf("Project '%s' uses model '%s'.", proj, model))
				log.Info().Str("event", "set_model").Str("project", proj).Str("model", model).Msg("model set")
				return

			case pendingKindRule:
				instr := strings.TrimSpace(msg.Text)
				if err := saveProjectInstruction(proj, instr); err != nil {
					sendText(ctx, b, log, chatID, topicID, "Save error: "+err.Error())
					return
				}
				sendText(ctx, b, log, chatID, topicID, "Instruction saved.")
				log.Info().Str("event", "set_rule").Str("project", proj).Msg("instruction saved")
				return

			case pendingKindWebSearch:
				val := strings.ToLower(strings.TrimSpace(msg.Text))
				switch val {
				case "high", "medium", "low", "off":
					if err := saveProjectWebSearch(proj, val); err != nil {
						sendText(ctx, b, log, chatID, topicID, "Save error: "+err.Error())
						return
					}
					sendText(ctx, b, log, chatID, topicID, fmt.Sprintf("Web search for project '%s' set to %s.", proj, val))
					log.Info().Str("event", "set_websearch").Str("project", proj).Str("setting", val).Msg("websearch set")
				default:
					sendText(ctx, b, log, chatID, topicID, "Please enter one of: high, medium, low, off.")
				}
				return

			case pendingKindReasoning:
				val := strings.ToLower(strings.TrimSpace(msg.Text))
				switch val {
				case "minimal", "low", "medium", "high":
					if err := saveProjectReasoning(proj, val); err != nil {
						sendText(ctx, b, log, chatID, topicID, "Save error: "+err.Error())
						return
					}
					sendText(ctx, b, log, chatID, topicID, fmt.Sprintf("Reasoning effort for project '%s' set to %s.", proj, val))
					log.Info().Str("event", "set_reasoning").Str("project", proj).Str("effort", val).Msg("reasoning set")
				default:
					sendText(ctx, b, log, chatID, topicID, "Please enter one of: minimal, low, medium, high.")
				}
				return

			case pendingKindTranscribe:
				val := strings.ToLower(strings.TrimSpace(msg.Text))
				switch val {
				case "on", "off":
					if err := saveProjectTranscribe(proj, val); err != nil {
						sendText(ctx, b, log, chatID, topicID, "Save error: "+err.Error())
						return
					}
					sendText(ctx, b, log, chatID, topicID, fmt.Sprintf("Audio transcription for project '%s' set to %s.", proj, val))
					log.Info().Str("event", "set_transcribe").Str("project", proj).Str("setting", val).Msg("transcribe set")
				default:
					sendText(ctx, b, log, chatID, topicID, "Please enter one of: on, off.")
				}
				return

			case pendingKindHistLimit:
				limitStr := strings.TrimSpace(msg.Text)
				limit, err := strconv.Atoi(limitStr)
				if err != nil || limit < 0 {
					sendText(ctx, b, log, chatID, topicID, "Please enter a non-negative integer.")
					return
				}
				if err := saveHistoryLimit(proj, limit); err != nil {
					sendText(ctx, b, log, chatID, topicID, "Save error: "+err.Error())
					return
				}
				sendText(ctx, b, log, chatID, topicID, fmt.Sprintf("History limit for project '%s' set to %d.", proj, limit))
				log.Info().Str("event", "set_history_limit").Str("project", proj).Int("limit", limit).Msg("history limit set")
				return

			case pendingKindClearHist:
				resp := strings.ToLower(strings.TrimSpace(msg.Text))
				if resp != "confirm" {
					sendText(ctx, b, log, chatID, topicID, "Cancelled.")
					return
				}
				removed, err := clearProjectHistory(proj)
				if err != nil {
					sendText(ctx, b, log, chatID, topicID, "Clear error: "+err.Error())
					return
				}
				sendText(ctx, b, log, chatID, topicID, fmt.Sprintf("Cleared %d messages from project '%s'.", removed, proj))
				log.Info().Str("event", "clear_history").Str("project", proj).Int("removed", removed).Msg("history cleared")
				return
			}
		}
	}

	if text == "" && len(msg.Photo) == 0 && msg.Voice == nil && msg.Audio == nil {
		return
	}

	if _, err := storage.GetMappedProject(chatID, topicID); err != nil {
		return
	}

	// Acquire per-(chatID, topicID) FIFO lock before reading history, sending progress, or calling OpenAI.
	ticket := preReservedTicket
	if ticket == nil {
		ticket = reserveThread(threadKey{chatID: chatID, topicID: topicID})
	}
	if !waitTicket(ctx, ticket) {
		log.Warn().Err(ctx.Err()).Int64("chat_id", chatID).Int("topic_id", topicID).Msg("queued chatgpt request cancelled")
		return
	}
	defer releaseTicket(ticket)

	// Re-check mapping after acquiring the lock (handles /unsettopic while queued).
	proj, err := storage.GetMappedProject(chatID, topicID)
	if err != nil {
		return
	}
	model, err := storage.LoadProjectModel(proj)
	if err != nil || model == "" {
		model = defaultModel
	}
	instr, _ := storage.LoadProjectInstruction(proj)
	inputs := responses.ResponseInputParam{}
	if instr != "" {
		inputs = append(inputs, responses.ResponseInputItemParamOfMessage(instr, responses.EasyInputMessageRoleSystem))
	}
	limit, err := storage.LoadHistoryLimit(proj)
	if err != nil {
		log.Warn().Err(err).Str("project", proj).Msg("failed to load history limit")
	}
	hist, err := storage.LoadProjectHistory(proj)
	if err != nil {
		log.Warn().Err(err).Str("project", proj).Msg("failed to load project history")
	}
	webSearchSetting, err := storage.LoadProjectWebSearch(proj)
	if err != nil {
		log.Warn().Err(err).Str("project", proj).Msg("failed to load websearch setting")
	}
	reasoningEffort, err := storage.LoadProjectReasoning(proj)
	if err != nil {
		log.Warn().Err(err).Str("project", proj).Msg("failed to load reasoning effort")
	}
	transcribeSetting, err := storage.LoadProjectTranscribe(proj)
	if err != nil {
		log.Warn().Err(err).Str("project", proj).Msg("failed to load transcribe setting")
	}
	client := newOpenAIClient()
	if limit > 0 && len(hist) > 0 {
		for _, h := range hist {
			if h.Content == "" {
				continue
			}
			when := time.Unix(h.When, 0).Format("2006-01-02 15:04:05")
			prefix := fmt.Sprintf("%s %s:\n", when, h.WhoName)
			inputs = append(inputs, responses.ResponseInputItemParamOfMessage(prefix+h.Content, responses.EasyInputMessageRole(h.Role)))
		}
	}
	userName := msg.From.Username
	if userName == "" {
		userName = msg.From.FirstName
	}
	now := time.Now()
	var transcribed string
	var audioFailureReason string
	if transcribeSetting == "on" && (msg.Voice != nil || msg.Audio != nil) {
		fileID := ""
		if msg.Voice != nil {
			fileID = msg.Voice.FileID
		} else if msg.Audio != nil {
			fileID = msg.Audio.FileID
		}
		file, err := b.GetFile(ctx, &tg.GetFileParams{FileID: fileID})
		if err != nil {
			log.Error().Err(err).Msg("failed to get audio file")
			audioFailureReason = "failed to retrieve audio file from Telegram"
		} else {
			url := b.FileDownloadLink(file)
			audioData, failReason := downloadAudio(ctx, log, url)
			if failReason != "" {
				audioFailureReason = failReason
			} else {
				tText, err := openAITranscribe(ctx, client, bytes.NewReader(audioData))
				if err != nil {
					log.Error().Err(err).Msg("transcription failed")
					audioFailureReason = "transcription request failed"
				} else {
					transcribed = tText
				}
			}
		}
	}
	if audioFailureReason != "" && text == "" && len(msg.Photo) == 0 && transcribed == "" {
		sendReplyText(ctx, b, log, chatID, topicID, msg.ID, fmt.Sprintf("Audio transcription failed (%s). No text or image to send to ChatGPT.", audioFailureReason))
		return
	}
	var audioWarningPrefix string
	if audioFailureReason != "" {
		audioWarningPrefix = fmt.Sprintf("Note: Audio transcription failed (%s). Continuing with the remaining message content.\n\n", audioFailureReason)
	}

	var parts responses.ResponseInputMessageContentListParam
	if limit > 0 {
		meta := fmt.Sprintf("%s %s:", now.Format("2006-01-02 15:04:05"), userName)
		if text != "" {
			meta += "\n" + text
		}
		if transcribed != "" {
			meta += "\n(Audio transcription)\n" + transcribed
		}
		parts = append(parts, responses.ResponseInputContentParamOfInputText(meta))
	} else {
		if text != "" {
			parts = append(parts, responses.ResponseInputContentParamOfInputText(text))
		}
		if transcribed != "" {
			parts = append(parts, responses.ResponseInputContentParamOfInputText("(Audio transcription)\n"+transcribed))
		}
	}
	if len(msg.Photo) > 0 {
		fileID := msg.Photo[len(msg.Photo)-1].FileID
		file, err := b.GetFile(ctx, &tg.GetFileParams{FileID: fileID})
		if err != nil {
			log.Error().Err(err).Msg("failed to get file")
		} else {
			url := b.FileDownloadLink(file)
			img := responses.ResponseInputImageParam{
				Detail:   responses.ResponseInputImageDetailAuto,
				ImageURL: openai.String(url),
			}
			parts = append(parts, responses.ResponseInputContentUnionParam{OfInputImage: &img})
		}
	}
	inputs = append(inputs, responses.ResponseInputItemParamOfMessage(parts, responses.EasyInputMessageRoleUser))
	if limit > 0 {
		whenUnix := now.Unix()
		if text != "" {
			if err := storage.AddHistoryMessage(proj, storage.HistoryMessage{
				Role:    string(responses.EasyInputMessageRoleUser),
				WhoID:   msg.From.ID,
				WhoName: userName,
				When:    whenUnix,
				Content: text,
			}); err != nil {
				log.Error().Err(err).Str("project", proj).Msg("failed to save user text history")
			}
		}
		if transcribed != "" {
			if err := storage.AddHistoryMessage(proj, storage.HistoryMessage{
				Role:    string(responses.EasyInputMessageRoleUser),
				WhoID:   msg.From.ID,
				WhoName: userName,
				When:    whenUnix,
				Content: "(Transcribed audio) " + transcribed,
			}); err != nil {
				log.Error().Err(err).Str("project", proj).Msg("failed to save transcribed audio history")
			}
		}
		if len(msg.Photo) > 0 {
			if err := storage.AddHistoryMessage(proj, storage.HistoryMessage{
				Role:    string(responses.EasyInputMessageRoleUser),
				WhoID:   msg.From.ID,
				WhoName: userName,
				When:    whenUnix,
				Content: "(User has attached some image)",
			}); err != nil {
				log.Error().Err(err).Str("project", proj).Msg("failed to save photo history")
			}
		}
	}
	log.Info().Str("event", "chatgpt_request").Str("project", proj).Str("model", model).Str("snippet", logging.Snippet(text, 30)).Msg("sending to ChatGPT")

	// send initial progress message and keep its ID for further edits
	progressMsg, err := b.SendMessage(ctx, &tg.SendMessageParams{
		ChatID:          chatID,
		MessageThreadID: topicID,
		Text:            "Sending to ChatGPT...",
		ReplyParameters: &models.ReplyParameters{MessageID: msg.ID},
	})
	if err != nil {
		log.Error().Err(err).Msg("failed to send progress message")
		progressMsg = nil
	}

	type gptResult struct {
		reply string
		err   error
	}
	resultCh := make(chan gptResult, 1)

	// run ChatGPT request asynchronously
	go func() {
		var tools []responses.ToolUnionParam
		if webSearchSetting != "off" {
			size := responses.WebSearchToolSearchContextSizeHigh
			switch webSearchSetting {
			case "medium":
				size = responses.WebSearchToolSearchContextSizeMedium
			case "low":
				size = responses.WebSearchToolSearchContextSizeLow
			case "high":
				size = responses.WebSearchToolSearchContextSizeHigh
			}
			wsTool := &responses.WebSearchToolParam{
				Type:              responses.WebSearchToolTypeWebSearchPreview,
				SearchContextSize: size,
			}
			if webSearchCity != "" || webSearchCountry != "" || webSearchTimezone != "" {
				loc := responses.WebSearchToolUserLocationParam{
					Type: constant.ValueOf[constant.Approximate](),
				}
				if webSearchCity != "" {
					loc.City = param.NewOpt(webSearchCity)
				}
				if webSearchCountry != "" {
					loc.Country = param.NewOpt(webSearchCountry)
				}
				if webSearchTimezone != "" {
					loc.Timezone = param.NewOpt(webSearchTimezone)
				}
				wsTool.UserLocation = loc
			}
			tools = append(tools, responses.ToolUnionParam{
				OfWebSearchPreview: wsTool,
			})
		}
		params := responses.ResponseNewParams{
			Model:     openai.ResponsesModel(model),
			Input:     responses.ResponseNewParamsInputUnion{OfInputItemList: inputs},
			Tools:     tools,
			Reasoning: openai.ReasoningParam{Effort: reasoningEffortToConst(reasoningEffort)},
		}
		reply, err := openAIResponses(ctx, client, params)
		if err != nil {
			resultCh <- gptResult{reply: "OpenAI error: " + err.Error(), err: err}
			return
		}
		resultCh <- gptResult{reply: reply}
	}()

	ticker := newTicker(10 * time.Second)
	defer ticker.Stop()
	start := time.Now()
	var res gptResult
	for {
		select {
		case res = <-resultCh:
			goto done
		case <-ctx.Done():
			log.Warn().Err(ctx.Err()).Str("project", proj).Msg("chatgpt request cancelled")
			return
		case <-ticker.C:
			if progressMsg == nil {
				continue
			}
			elapsed := int(time.Since(start).Seconds())
			_, err := b.EditMessageText(ctx, &tg.EditMessageTextParams{
				ChatID:    chatID,
				MessageID: progressMsg.ID,
				Text:      fmt.Sprintf("Waiting %d seconds for ChatGPT answer...", elapsed),
			})
			if err != nil {
				log.Error().Err(err).Msg("failed to edit progress message")
			}
		}
	}

done:
	if res.err != nil {
		errReply := audioWarningPrefix + res.reply
		if progressMsg != nil {
			if _, err := b.EditMessageText(ctx, &tg.EditMessageTextParams{
				ChatID:    chatID,
				MessageID: progressMsg.ID,
				Text:      errReply,
			}); err != nil {
				log.Error().Err(err).Msg("failed to edit progress message with error")
			}
		} else {
			sendReplyText(ctx, b, log, chatID, topicID, msg.ID, errReply)
		}
		if limit > 0 {
			if err := storage.AddHistoryMessage(proj, storage.HistoryMessage{
				Role:    string(responses.EasyInputMessageRoleAssistant),
				WhoID:   0,
				WhoName: "ChatGPT " + model,
				When:    time.Now().Unix(),
				Content: errReply,
			}); err != nil {
				log.Error().Err(err).Str("project", proj).Msg("failed to save error history")
			}
			if err := storage.TrimProjectHistory(proj, limit); err != nil {
				log.Error().Err(err).Str("project", proj).Msg("failed to trim project history")
			}
		}
		log.Error().Err(res.err).Msg("chatgpt request failed")
		return
	}

	reply := audioWarningPrefix + res.reply
	log.Info().Str("event", "chatgpt_response").Str("project", proj).Str("snippet", logging.Snippet(reply, 30)).Msg("received from ChatGPT")

	const maxMessageLen = 4000
	chunks := splitMessage(reply, maxMessageLen)
	if len(chunks) == 0 {
		return
	}
	var lastID int
	if progressMsg != nil {
		firstMsg, err := b.EditMessageText(ctx, &tg.EditMessageTextParams{
			ChatID:    chatID,
			MessageID: progressMsg.ID,
			Text:      chunks[0],
		})
		if err != nil {
			log.Error().Err(err).Msg("failed to send first chunk")
			return
		}
		lastID = progressMsg.ID
		if firstMsg != nil && firstMsg.ID != 0 {
			lastID = firstMsg.ID
		}
	} else {
		firstParams := &tg.SendMessageParams{
			ChatID:          chatID,
			MessageThreadID: topicID,
			Text:            chunks[0],
		}
		if msg.ID != 0 {
			firstParams.ReplyParameters = &models.ReplyParameters{MessageID: msg.ID}
		}
		firstMsg, err := b.SendMessage(ctx, firstParams)
		if err != nil {
			log.Error().Err(err).Msg("failed to send first chunk")
			return
		}
		if firstMsg != nil {
			lastID = firstMsg.ID
		}
	}
	for _, chunk := range chunks[1:] {
		params := &tg.SendMessageParams{
			ChatID:          chatID,
			MessageThreadID: topicID,
			Text:            chunk,
		}
		if lastID != 0 {
			params.ReplyParameters = &models.ReplyParameters{MessageID: lastID}
		}
		sentMsg, err := b.SendMessage(ctx, params)
		if err != nil {
			log.Error().Err(err).Msg("failed to send chunk")
			return
		}
		if sentMsg != nil && sentMsg.ID != 0 {
			lastID = sentMsg.ID
		}
	}
	if limit > 0 {
		if err := storage.AddHistoryMessage(proj, storage.HistoryMessage{
			Role:    string(responses.EasyInputMessageRoleAssistant),
			WhoID:   0,
			WhoName: "ChatGPT " + model,
			When:    time.Now().Unix(),
			Content: reply,
		}); err != nil {
			log.Error().Err(err).Str("project", proj).Msg("failed to save assistant history")
		}
		if err := storage.TrimProjectHistory(proj, limit); err != nil {
			log.Error().Err(err).Str("project", proj).Msg("failed to trim project history")
		}
	}
}

// utf16Slice extracts a substring specified by Telegram UTF-16 code-unit offset and length,
// returning the slice, the trailing substring after the slice, and whether the range is valid.
func utf16Slice(s string, offset, length int) (slice, rest string, ok bool) {
	if offset < 0 || length <= 0 {
		return "", "", false
	}
	targetEnd := offset + length
	startByte := -1
	endByte := -1
	pos := 0
	for i, r := range s {
		if pos == offset {
			startByte = i
		}
		if pos == targetEnd {
			endByte = i
			break
		}
		rl := utf16.RuneLen(r)
		if rl < 0 {
			rl = 1
		}
		pos += rl
	}
	if pos == offset && startByte == -1 {
		startByte = len(s)
	}
	if pos == targetEnd && endByte == -1 {
		endByte = len(s)
	}
	if startByte < 0 || endByte < 0 || endByte < startByte {
		return "", "", false
	}
	return s[startByte:endByte], s[endByte:], true
}

func extractBotCommand(rawCmd, rest, me string) (cmd, args string, ok bool) {
	if !strings.HasPrefix(rawCmd, "/") {
		return "", "", false
	}
	trimmed := strings.TrimPrefix(rawCmd, "/")
	cmdName, target, hasTarget := strings.Cut(trimmed, "@")
	if cmdName == "" {
		return "", "", false
	}
	if hasTarget && me != "" && !strings.EqualFold(target, me) {
		return "", "", false
	}
	return strings.ToLower(cmdName), strings.TrimSpace(rest), true
}

func parseCommand(msg *models.Message) (cmd, args string, ok bool) {
	if msg == nil || msg.Text == "" {
		return "", "", false
	}
	me := getBotUsername()

	// Case 1: Native Telegram /cmd or /cmd@BotUsername at offset 0.
	for _, e := range msg.Entities {
		if e.Type == models.MessageEntityTypeBotCommand && e.Offset == 0 {
			rawCmd, rest, valid := utf16Slice(msg.Text, e.Offset, e.Length)
			if !valid {
				return "", "", false
			}
			return extractBotCommand(rawCmd, rest, me)
		}
	}

	// Case 2: Group mention prefix "@OurBot /cmd args" (requires configured bot username).
	if me == "" {
		return "", "", false
	}
	var mentionEnt *models.MessageEntity
	for i := range msg.Entities {
		e := &msg.Entities[i]
		if e.Type == models.MessageEntityTypeMention && e.Offset == 0 {
			mentionEnt = e
			break
		}
	}
	if mentionEnt == nil {
		return "", "", false
	}
	mentionText, _, valid := utf16Slice(msg.Text, mentionEnt.Offset, mentionEnt.Length)
	if !valid {
		return "", "", false
	}
	if !strings.EqualFold(strings.TrimPrefix(mentionText, "@"), me) {
		return "", "", false
	}
	mentionEnd := mentionEnt.Offset + mentionEnt.Length
	for _, e := range msg.Entities {
		if e.Type == models.MessageEntityTypeBotCommand && e.Offset > mentionEnd {
			gap, _, gapOK := utf16Slice(msg.Text, mentionEnd, e.Offset-mentionEnd)
			if !gapOK || strings.TrimSpace(gap) != "" {
				continue
			}
			rawCmd, rest, cmdOK := utf16Slice(msg.Text, e.Offset, e.Length)
			if !cmdOK {
				return "", "", false
			}
			return extractBotCommand(rawCmd, rest, me)
		}
	}
	return "", "", false
}

func splitMessage(text string, size int) []string {
	runes := []rune(text)
	if len(runes) == 0 {
		return nil
	}
	var chunks []string
	for len(runes) > 0 {
		end := size
		if len(runes) < end {
			end = len(runes)
		}
		chunks = append(chunks, string(runes[:end]))
		runes = runes[end:]
	}
	return chunks
}

func reasoningEffortToConst(val string) openai.ReasoningEffort {
	switch val {
	case "minimal":
		return openai.ReasoningEffortMinimal
	case "low":
		return openai.ReasoningEffortLow
	case "high":
		return openai.ReasoningEffortHigh
	default:
		return openai.ReasoningEffortMedium
	}
}
