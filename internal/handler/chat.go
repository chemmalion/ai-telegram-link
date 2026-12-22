package handler

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"

	tg "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	openai "github.com/openai/openai-go/v2"
	"github.com/openai/openai-go/v2/packages/param"
	"github.com/openai/openai-go/v2/responses"
	"github.com/openai/openai-go/v2/shared/constant"
	"github.com/rs/zerolog"

	"telegram-chatgpt-bot/internal/logging"
	"telegram-chatgpt-bot/internal/storage"
)

func (h *Handler) handleChat(
	ctx context.Context,
	log *zerolog.Logger,
	msg *models.Message,
	text string,
	preReservedTicket *threadTicket,
) {
	chatID := msg.Chat.ID
	topicID := msg.MessageThreadID

	if text == "" && len(msg.Photo) == 0 && msg.Voice == nil && msg.Audio == nil {
		return
	}

	if _, err := h.store.GetMappedProject(ctx, chatID, topicID); err != nil {
		if !errors.Is(err, storage.ErrNotFound) {
			log.Error().Err(err).Int64("chat_id", chatID).Int("topic_id", topicID).Msg("failed to check topic mapping")
		}
		return
	}

	// Acquire per-(chatID, topicID) FIFO lock before reading history, sending progress, or calling OpenAI.
	ticket := preReservedTicket
	if ticket == nil {
		ticket = h.reserveThread(threadKey{chatID: chatID, topicID: topicID})
	}
	if !h.waitTicket(ctx, ticket) {
		log.Warn().Err(ctx.Err()).Int64("chat_id", chatID).Int("topic_id", topicID).Msg("queued chatgpt request cancelled")
		return
	}
	defer h.releaseTicket(ticket)

	// Re-check mapping after acquiring the lock (handles /unsettopic while queued).
	proj, err := h.store.GetMappedProject(ctx, chatID, topicID)
	if err != nil {
		if !errors.Is(err, storage.ErrNotFound) {
			log.Error().Err(err).Int64("chat_id", chatID).Int("topic_id", topicID).Msg("failed to reload topic mapping")
		}
		return
	}

	projCfg, err := h.store.LoadProjectConfig(ctx, proj)
	if err != nil {
		log.Error().Err(err).Str("project", proj).Msg("failed to load project config")
		if ctx.Err() == nil {
			h.sendReplyText(ctx, log, chatID, topicID, msg.ID, "Failed to load project configuration.")
		}
		return
	}

	model := projCfg.Model
	if model == "" {
		model = defaultModel
	}
	limit := projCfg.HistoryLimit

	inputs := responses.ResponseInputParam{}
	if projCfg.Instruction != "" {
		inputs = append(inputs, responses.ResponseInputItemParamOfMessage(projCfg.Instruction, responses.EasyInputMessageRoleSystem))
	}
	if limit > 0 {
		hist, histErr := h.store.LoadProjectHistory(ctx, proj)
		if histErr != nil {
			log.Warn().Err(histErr).Str("project", proj).Msg("failed to load project history")
		}
		for _, item := range hist {
			if item.Content == "" {
				continue
			}
			when := time.Unix(item.When, 0).Format("2006-01-02 15:04:05")
			prefix := fmt.Sprintf("%s %s:\n", when, item.WhoName)
			inputs = append(inputs, responses.ResponseInputItemParamOfMessage(prefix+item.Content, responses.EasyInputMessageRole(item.Role)))
		}
	}

	userName := msg.From.Username
	if userName == "" {
		userName = msg.From.FirstName
	}
	now := time.Now()
	var transcribed string
	var audioFailureReason string
	if projCfg.Transcribe == "on" && (msg.Voice != nil || msg.Audio != nil) {
		fileID := ""
		if msg.Voice != nil {
			fileID = msg.Voice.FileID
		} else if msg.Audio != nil {
			fileID = msg.Audio.FileID
		}
		file, fileErr := h.bot.GetFile(ctx, &tg.GetFileParams{FileID: fileID})
		if fileErr != nil {
			log.Error().Err(fileErr).Msg("failed to get audio file")
			audioFailureReason = "failed to retrieve audio file from Telegram"
		} else {
			url := h.bot.FileDownloadLink(file)
			audioData, failReason := h.downloadAudio(ctx, log, url)
			if failReason != "" {
				audioFailureReason = failReason
			} else {
				tText, tErr := h.ai.TranscribeAudio(ctx, bytes.NewReader(audioData))
				if tErr != nil {
					log.Error().Err(tErr).Msg("transcription failed")
					audioFailureReason = "transcription request failed"
				} else {
					transcribed = tText
				}
			}
		}
	}
	if audioFailureReason != "" && text == "" && len(msg.Photo) == 0 && transcribed == "" {
		h.sendReplyText(ctx, log, chatID, topicID, msg.ID, fmt.Sprintf("Audio transcription failed (%s). No text or image to send to ChatGPT.", audioFailureReason))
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
		file, fileErr := h.bot.GetFile(ctx, &tg.GetFileParams{FileID: fileID})
		if fileErr != nil {
			log.Error().Err(fileErr).Msg("failed to get file")
		} else {
			url := h.bot.FileDownloadLink(file)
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
			if err := h.store.AddHistoryMessage(ctx, proj, storage.HistoryMessage{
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
			if err := h.store.AddHistoryMessage(ctx, proj, storage.HistoryMessage{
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
			if err := h.store.AddHistoryMessage(ctx, proj, storage.HistoryMessage{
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

	// Send initial progress message and keep its ID for further edits.
	progressMsg, err := h.bot.SendMessage(ctx, &tg.SendMessageParams{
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

	// Run ChatGPT request asynchronously so the progress ticker can update Telegram.
	go func() {
		var tools []responses.ToolUnionParam
		if projCfg.WebSearch != "off" {
			size := responses.WebSearchToolSearchContextSizeHigh
			switch projCfg.WebSearch {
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
			if h.webSearch.City != "" || h.webSearch.Country != "" || h.webSearch.Timezone != "" {
				loc := responses.WebSearchToolUserLocationParam{
					Type: constant.ValueOf[constant.Approximate](),
				}
				if h.webSearch.City != "" {
					loc.City = param.NewOpt(h.webSearch.City)
				}
				if h.webSearch.Country != "" {
					loc.Country = param.NewOpt(h.webSearch.Country)
				}
				if h.webSearch.Timezone != "" {
					loc.Timezone = param.NewOpt(h.webSearch.Timezone)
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
			Reasoning: openai.ReasoningParam{Effort: reasoningEffortToConst(projCfg.Reasoning)},
		}
		reply, respErr := h.ai.CreateResponse(ctx, params)
		if respErr != nil {
			resultCh <- gptResult{reply: "OpenAI error: " + respErr.Error(), err: respErr}
			return
		}
		resultCh <- gptResult{reply: reply}
	}()

	interval := h.progressInterval
	if interval <= 0 {
		interval = defaultProgressInterval
	}
	ticker := time.NewTicker(interval)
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
			if _, editErr := h.bot.EditMessageText(ctx, &tg.EditMessageTextParams{
				ChatID:    chatID,
				MessageID: progressMsg.ID,
				Text:      fmt.Sprintf("Waiting %d seconds for ChatGPT answer...", elapsed),
			}); editErr != nil {
				log.Error().Err(editErr).Msg("failed to edit progress message")
			}
		}
	}

done:
	if res.err != nil {
		errReply := audioWarningPrefix + res.reply
		if progressMsg != nil {
			if _, editErr := h.bot.EditMessageText(ctx, &tg.EditMessageTextParams{
				ChatID:    chatID,
				MessageID: progressMsg.ID,
				Text:      errReply,
			}); editErr != nil {
				log.Error().Err(editErr).Msg("failed to edit progress message with error")
			}
		} else {
			h.sendReplyText(ctx, log, chatID, topicID, msg.ID, errReply)
		}
		if limit > 0 {
			if err := h.store.AddHistoryMessage(ctx, proj, storage.HistoryMessage{
				Role:    string(responses.EasyInputMessageRoleAssistant),
				WhoID:   0,
				WhoName: "ChatGPT " + model,
				When:    time.Now().Unix(),
				Content: errReply,
			}); err != nil {
				log.Error().Err(err).Str("project", proj).Msg("failed to save error history")
			}
			if err := h.store.TrimProjectHistory(ctx, proj, limit); err != nil {
				log.Error().Err(err).Str("project", proj).Msg("failed to trim project history")
			}
		}
		log.Error().Err(res.err).Msg("chatgpt request failed")
		return
	}

	reply := audioWarningPrefix + res.reply
	log.Info().Str("event", "chatgpt_response").Str("project", proj).Str("snippet", logging.Snippet(reply, 30)).Msg("received from ChatGPT")

	chunks := splitMessage(reply, maxMessageLen)
	if len(chunks) == 0 {
		return
	}
	var lastID int
	if progressMsg != nil {
		firstMsg, editErr := h.bot.EditMessageText(ctx, &tg.EditMessageTextParams{
			ChatID:    chatID,
			MessageID: progressMsg.ID,
			Text:      chunks[0],
		})
		if editErr != nil {
			log.Error().Err(editErr).Msg("failed to send first chunk")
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
		firstMsg, sendErr := h.bot.SendMessage(ctx, firstParams)
		if sendErr != nil {
			log.Error().Err(sendErr).Msg("failed to send first chunk")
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
		sentMsg, sendErr := h.bot.SendMessage(ctx, params)
		if sendErr != nil {
			log.Error().Err(sendErr).Msg("failed to send chunk")
			return
		}
		if sentMsg != nil && sentMsg.ID != 0 {
			lastID = sentMsg.ID
		}
	}
	if limit > 0 {
		if err := h.store.AddHistoryMessage(ctx, proj, storage.HistoryMessage{
			Role:    string(responses.EasyInputMessageRoleAssistant),
			WhoID:   0,
			WhoName: "ChatGPT " + model,
			When:    time.Now().Unix(),
			Content: reply,
		}); err != nil {
			log.Error().Err(err).Str("project", proj).Msg("failed to save assistant history")
		}
		if err := h.store.TrimProjectHistory(ctx, proj, limit); err != nil {
			log.Error().Err(err).Str("project", proj).Msg("failed to trim project history")
		}
	}
}

func (h *Handler) downloadAudio(ctx context.Context, log *zerolog.Logger, url string) ([]byte, string) {
	data, err := h.media.Fetch(ctx, url, maxAudioBytes)
	if err == nil {
		return data, ""
	}
	var statusErr *HTTPStatusError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		log.Error().Err(err).Msg("failed to download audio")
		return nil, "audio download timed out"
	case errors.As(err, &statusErr):
		log.Warn().Int("status_code", statusErr.StatusCode).Msg("unexpected HTTP status downloading audio")
		return nil, fmt.Sprintf("audio download returned HTTP %d", statusErr.StatusCode)
	case errors.Is(err, ErrMediaTooLarge):
		log.Warn().Err(err).Msg("audio file exceeds max size")
		return nil, "audio file exceeds 25 MiB limit"
	case errors.Is(err, errMediaRead):
		log.Error().Err(err).Msg("failed to read audio response")
		return nil, "failed to read audio file"
	default:
		log.Error().Err(err).Msg("failed to download audio")
		return nil, "failed to download audio file"
	}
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
