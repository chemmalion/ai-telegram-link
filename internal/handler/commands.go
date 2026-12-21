package handler

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/go-telegram/bot/models"
	"github.com/rs/zerolog"

	"telegram-chatgpt-bot/internal/storage"
)

func (h *Handler) handleCommand(
	ctx context.Context,
	log *zerolog.Logger,
	chatID int64,
	topicID int,
	pKey PendingKey,
	cmd, args string,
) bool {
	switch cmd {
	case "newproject":
		if args == "" {
			h.sendText(ctx, log, chatID, topicID, "Usage: /newproject <projectName>")
			return true
		}
		if err := h.store.SaveProject(ctx, args); err != nil {
			h.sendText(ctx, log, chatID, topicID, "Save failed: "+err.Error())
			return true
		}
		h.sendText(ctx, log, chatID, topicID, "Project '"+args+"' registered.")
		log.Info().Str("event", "new_project").Str("project", args).Msg("project registered")
		return true

	case "settopic":
		proj := args
		if proj == "" {
			h.sendText(ctx, log, chatID, topicID, "Usage: /settopic <projectName>")
			return true
		}
		if exists, err := h.store.ProjectExists(ctx, proj); err != nil || !exists {
			h.sendText(ctx, log, chatID, topicID, "Project not found.")
			return true
		}
		if err := h.store.MapTopic(ctx, chatID, topicID, proj); err != nil {
			h.sendText(ctx, log, chatID, topicID, "Failed to map topic: "+err.Error())
			return true
		}
		h.sendText(ctx, log, chatID, topicID, "Topic mapped to project '"+proj+"'.")
		log.Info().Str("event", "map_topic").Int64("chat_id", chatID).Int("topic_id", topicID).Str("project", proj).Msg("topic mapped")
		return true

	case "unsettopic":
		if topicID == 0 {
			h.sendText(ctx, log, chatID, topicID, "Must be in a topic thread.")
			return true
		}
		if err := h.store.UnmapTopic(ctx, chatID, topicID); err != nil {
			h.sendText(ctx, log, chatID, topicID, "Failed to unmap: "+err.Error())
			return true
		}
		h.sendText(ctx, log, chatID, topicID, "Topic unmapped.")
		log.Info().Str("event", "unmap_topic").Int64("chat_id", chatID).Int("topic_id", topicID).Msg("topic unmapped")
		return true

	case "setmodel":
		proj := args
		if proj == "" {
			h.sendText(ctx, log, chatID, topicID, "Usage: /setmodel <projectName>")
			return true
		}
		if exists, err := h.store.ProjectExists(ctx, proj); err != nil || !exists {
			h.sendText(ctx, log, chatID, topicID, "Project not found.")
			return true
		}
		if err := h.pending.Set(ctx, pKey, PendingAction{Kind: PendingKindModel, Project: proj}); err != nil {
			log.Error().Err(err).Str("project", proj).Msg("failed to save pending action")
			h.sendText(ctx, log, chatID, topicID, "Failed to start action: "+err.Error())
			return true
		}
		h.sendText(ctx, log, chatID, topicID, "Enter model name")
		log.Info().Str("event", "model_request").Str("project", proj).Msg("model requested")
		return true

	case "setrule":
		proj := args
		if proj == "" {
			h.sendText(ctx, log, chatID, topicID, "Usage: /setrule <projectName>")
			return true
		}
		if exists, err := h.store.ProjectExists(ctx, proj); err != nil || !exists {
			h.sendText(ctx, log, chatID, topicID, "Project not found.")
			return true
		}
		if err := h.pending.Set(ctx, pKey, PendingAction{Kind: PendingKindRule, Project: proj}); err != nil {
			log.Error().Err(err).Str("project", proj).Msg("failed to save pending action")
			h.sendText(ctx, log, chatID, topicID, "Failed to start action: "+err.Error())
			return true
		}
		h.sendText(ctx, log, chatID, topicID, "Enter your custom instruction")
		log.Info().Str("event", "rule_request").Str("project", proj).Msg("rule requested")
		return true

	case "showrule":
		proj := args
		if proj == "" {
			h.sendText(ctx, log, chatID, topicID, "Usage: /showrule <projectName>")
			return true
		}
		instr, err := h.store.LoadProjectInstruction(ctx, proj)
		if err != nil {
			if errors.Is(err, storage.ErrNotFound) {
				h.sendText(ctx, log, chatID, topicID, fmt.Sprintf("No instruction set for project '%s'.", proj))
				return true
			}
			log.Error().Err(err).Str("project", proj).Msg("failed to load project instruction")
			h.sendText(ctx, log, chatID, topicID, "Failed to load instruction: "+err.Error())
			return true
		}
		if instr == "" {
			h.sendText(ctx, log, chatID, topicID, fmt.Sprintf("No instruction set for project '%s'.", proj))
		} else {
			h.sendText(ctx, log, chatID, topicID, fmt.Sprintf("Instruction for project '%s':\n%s", proj, instr))
		}
		return true

	case "websearch":
		proj := args
		if proj == "" {
			h.sendText(ctx, log, chatID, topicID, "Usage: /websearch <projectName>")
			return true
		}
		if exists, err := h.store.ProjectExists(ctx, proj); err != nil || !exists {
			h.sendText(ctx, log, chatID, topicID, "Project not found.")
			return true
		}
		setting, err := h.store.LoadProjectWebSearch(ctx, proj)
		if err != nil {
			log.Warn().Err(err).Str("project", proj).Msg("failed to load websearch setting")
		}
		h.sendText(ctx, log, chatID, topicID, fmt.Sprintf("Web search for project '%s' is %s.", proj, setting))
		return true

	case "setwebsearch":
		proj := args
		if proj == "" {
			h.sendText(ctx, log, chatID, topicID, "Usage: /setwebsearch <projectName>")
			return true
		}
		if exists, err := h.store.ProjectExists(ctx, proj); err != nil || !exists {
			h.sendText(ctx, log, chatID, topicID, "Project not found.")
			return true
		}
		if err := h.pending.Set(ctx, pKey, PendingAction{Kind: PendingKindWebSearch, Project: proj}); err != nil {
			log.Error().Err(err).Str("project", proj).Msg("failed to save pending action")
			h.sendText(ctx, log, chatID, topicID, "Failed to start action: "+err.Error())
			return true
		}
		h.sendText(ctx, log, chatID, topicID, "Enter web search setting (high, medium, low, off).")
		log.Info().Str("event", "websearch_request").Str("project", proj).Msg("websearch requested")
		return true

	case "reasoning":
		proj := args
		if proj == "" {
			h.sendText(ctx, log, chatID, topicID, "Usage: /reasoning <projectName>")
			return true
		}
		if exists, err := h.store.ProjectExists(ctx, proj); err != nil || !exists {
			h.sendText(ctx, log, chatID, topicID, "Project not found.")
			return true
		}
		effort, err := h.store.LoadProjectReasoning(ctx, proj)
		if err != nil {
			log.Warn().Err(err).Str("project", proj).Msg("failed to load reasoning effort")
		}
		h.sendText(ctx, log, chatID, topicID, fmt.Sprintf("Reasoning effort for project '%s' is %s.", proj, effort))
		return true

	case "setreasoning":
		proj := args
		if proj == "" {
			h.sendText(ctx, log, chatID, topicID, "Usage: /setreasoning <projectName>")
			return true
		}
		if exists, err := h.store.ProjectExists(ctx, proj); err != nil || !exists {
			h.sendText(ctx, log, chatID, topicID, "Project not found.")
			return true
		}
		if err := h.pending.Set(ctx, pKey, PendingAction{Kind: PendingKindReasoning, Project: proj}); err != nil {
			log.Error().Err(err).Str("project", proj).Msg("failed to save pending action")
			h.sendText(ctx, log, chatID, topicID, "Failed to start action: "+err.Error())
			return true
		}
		h.sendText(ctx, log, chatID, topicID, "Enter reasoning effort (minimal, low, medium, high).")
		log.Info().Str("event", "reasoning_request").Str("project", proj).Msg("reasoning requested")
		return true

	case "transcribe":
		proj := args
		if proj == "" {
			h.sendText(ctx, log, chatID, topicID, "Usage: /transcribe <projectName>")
			return true
		}
		if exists, err := h.store.ProjectExists(ctx, proj); err != nil || !exists {
			h.sendText(ctx, log, chatID, topicID, "Project not found.")
			return true
		}
		setting, err := h.store.LoadProjectTranscribe(ctx, proj)
		if err != nil {
			log.Warn().Err(err).Str("project", proj).Msg("failed to load transcribe setting")
		}
		h.sendText(ctx, log, chatID, topicID, fmt.Sprintf("Audio transcription for project '%s' is %s.", proj, setting))
		return true

	case "settranscribe":
		proj := args
		if proj == "" {
			h.sendText(ctx, log, chatID, topicID, "Usage: /settranscribe <projectName>")
			return true
		}
		if exists, err := h.store.ProjectExists(ctx, proj); err != nil || !exists {
			h.sendText(ctx, log, chatID, topicID, "Project not found.")
			return true
		}
		if err := h.pending.Set(ctx, pKey, PendingAction{Kind: PendingKindTranscribe, Project: proj}); err != nil {
			log.Error().Err(err).Str("project", proj).Msg("failed to save pending action")
			h.sendText(ctx, log, chatID, topicID, "Failed to start action: "+err.Error())
			return true
		}
		h.sendText(ctx, log, chatID, topicID, "Enable audio transcription? (on, off)")
		log.Info().Str("event", "transcribe_request").Str("project", proj).Msg("transcribe requested")
		return true

	case "history":
		proj := args
		if proj == "" {
			h.sendText(ctx, log, chatID, topicID, "Usage: /history <projectName>")
			return true
		}
		if exists, err := h.store.ProjectExists(ctx, proj); err != nil || !exists {
			h.sendText(ctx, log, chatID, topicID, "Project not found.")
			return true
		}
		limit, err := h.store.LoadHistoryLimit(ctx, proj)
		if err != nil {
			log.Warn().Err(err).Str("project", proj).Msg("failed to load history limit")
		}
		count, err := h.store.CountProjectHistory(ctx, proj)
		if err != nil {
			log.Warn().Err(err).Str("project", proj).Msg("failed to count project history")
		}
		h.sendText(ctx, log, chatID, topicID, fmt.Sprintf("For project '%s' history limit is %d and there are %d stored messages.", proj, limit, count))
		return true

	case "historymessages":
		proj := args
		if proj == "" {
			h.sendText(ctx, log, chatID, topicID, "Usage: /historymessages <projectName>")
			return true
		}
		if exists, err := h.store.ProjectExists(ctx, proj); err != nil || !exists {
			h.sendText(ctx, log, chatID, topicID, "Project not found.")
			return true
		}
		hist, err := h.store.LoadProjectHistory(ctx, proj)
		if err != nil || len(hist) == 0 {
			h.sendText(ctx, log, chatID, topicID, "No stored messages.")
			return true
		}
		var sb strings.Builder
		for _, item := range hist {
			when := time.Unix(item.When, 0).Format("15:04:05 02.01.2006")
			snippet := []rune(item.Content)
			if len(snippet) > 30 {
				snippet = snippet[:30]
			}
			fmt.Fprintf(&sb, "%s %s:\n%s\n\n", when, item.WhoName, string(snippet))
		}
		out := strings.TrimSpace(sb.String())
		h.sendText(ctx, log, chatID, topicID, out)
		return true

	case "sethistorylimit":
		proj := args
		if proj == "" {
			h.sendText(ctx, log, chatID, topicID, "Usage: /sethistorylimit <projectName>")
			return true
		}
		if exists, err := h.store.ProjectExists(ctx, proj); err != nil || !exists {
			h.sendText(ctx, log, chatID, topicID, "Project not found.")
			return true
		}
		if err := h.pending.Set(ctx, pKey, PendingAction{Kind: PendingKindHistLimit, Project: proj}); err != nil {
			log.Error().Err(err).Str("project", proj).Msg("failed to save pending action")
			h.sendText(ctx, log, chatID, topicID, "Failed to start action: "+err.Error())
			return true
		}
		h.sendText(ctx, log, chatID, topicID, "Enter new history limit (0 to disable).")
		log.Info().Str("event", "history_limit_request").Str("project", proj).Msg("history limit requested")
		return true

	case "clearhistory":
		proj := args
		if proj == "" {
			h.sendText(ctx, log, chatID, topicID, "Usage: /clearhistory <projectName>")
			return true
		}
		if exists, err := h.store.ProjectExists(ctx, proj); err != nil || !exists {
			h.sendText(ctx, log, chatID, topicID, "Project not found.")
			return true
		}
		count, err := h.store.CountProjectHistory(ctx, proj)
		if err != nil {
			log.Warn().Err(err).Str("project", proj).Msg("failed to count project history")
		}
		if err := h.pending.Set(ctx, pKey, PendingAction{Kind: PendingKindClearHist, Project: proj}); err != nil {
			log.Error().Err(err).Str("project", proj).Msg("failed to save pending action")
			h.sendText(ctx, log, chatID, topicID, "Failed to start action: "+err.Error())
			return true
		}
		h.sendText(ctx, log, chatID, topicID, fmt.Sprintf("The %d messages will be removed from the '%s' project. Please type the word 'confirm' to continue.", count, proj))
		log.Info().Str("event", "clear_history_request").Str("project", proj).Int("count", count).Msg("clear history requested")
		return true

	case "listprojects":
		projs, err := h.store.ListProjects(ctx)
		if err != nil {
			log.Warn().Err(err).Msg("failed to list projects")
		}
		h.sendText(ctx, log, chatID, topicID, "Projects: "+strings.Join(projs, ", "))
		return true

	default:
		return false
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

func (h *Handler) parseCommand(msg *models.Message) (cmd, args string, ok bool) {
	return parseCommandForBot(msg, h.botUsername)
}

func parseCommandForBot(msg *models.Message, me string) (cmd, args string, ok bool) {
	if msg == nil || msg.Text == "" {
		return "", "", false
	}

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
