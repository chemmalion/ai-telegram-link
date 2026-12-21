package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	tg "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	openai "github.com/openai/openai-go/v2"
	"github.com/openai/openai-go/v2/responses"

	"telegram-chatgpt-bot/internal/storage"
)

func TestHandleUpdate_EmptyMessageNoMedia(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	called := false
	env.ai.createResponse = func(_ context.Context, _ responses.ResponseNewParams) (string, error) {
		called = true
		return "", nil
	}

	upd := &models.Update{Message: &models.Message{Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
	env.h.HandleUpdate(context.Background(), upd)
	if called {
		t.Fatal("CreateResponse should not be called")
	}
	if sent := env.bot.snapshotSent(); len(sent) != 0 {
		t.Fatalf("unexpected messages: %v", sent)
	}
}

func TestHandleUpdate_ProjectRetrievalFails(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	called := false
	env.ai.createResponse = func(_ context.Context, _ responses.ResponseNewParams) (string, error) {
		called = true
		return "", nil
	}

	upd := &models.Update{Message: &models.Message{Text: "hi", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
	env.h.HandleUpdate(context.Background(), upd)
	if called {
		t.Fatal("CreateResponse should not be called")
	}
	if sent := env.bot.snapshotSent(); len(sent) != 0 {
		t.Fatalf("unexpected messages: %v", sent)
	}
}

func TestHandleUpdate_DefaultModel(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := newTestEnv(t)
	if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := env.rawStore.MapTopic(ctx, 1, 0, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}

	var model string
	env.ai.createResponse = func(_ context.Context, params responses.ResponseNewParams) (string, error) {
		model = string(params.Model)
		return "ok", nil
	}

	upd := &models.Update{Message: &models.Message{Text: "hi", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
	env.h.HandleUpdate(ctx, upd)
	if model != defaultModel {
		t.Fatalf("model = %s, want %s", model, defaultModel)
	}
}

func TestHandleUpdate_SystemInstruction(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := newTestEnv(t)
	if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := env.rawStore.MapTopic(ctx, 1, 0, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}
	if err := env.rawStore.SaveProjectInstruction(ctx, "demo", "sys"); err != nil {
		t.Fatalf("save instruction: %v", err)
	}

	var paramsCapture responses.ResponseNewParams
	env.ai.createResponse = func(_ context.Context, params responses.ResponseNewParams) (string, error) {
		paramsCapture = params
		return "ok", nil
	}

	upd := &models.Update{Message: &models.Message{Text: "hello", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
	env.h.HandleUpdate(ctx, upd)

	inputs := paramsCapture.Input.OfInputItemList
	if len(inputs) < 2 {
		t.Fatalf("expected at least 2 inputs, got %d", len(inputs))
	}
	sys := inputs[0].OfMessage
	if sys == nil || sys.Role != responses.EasyInputMessageRoleSystem {
		t.Fatalf("first input not system: %+v", sys)
	}
	if txt := sys.Content.OfString.Value; txt != "sys" {
		t.Fatalf("system text = %q", txt)
	}
	user := inputs[1].OfMessage
	if user == nil || user.Role != responses.EasyInputMessageRoleUser {
		t.Fatalf("second input not user: %+v", user)
	}
	cont := user.Content.OfInputItemContentList
	if len(cont) == 0 || cont[0].OfInputText.Text != "hello" {
		t.Fatalf("user text missing: %v", cont)
	}
}

func TestHandleUpdate_AudioTranscription(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		if err := env.rawStore.MapTopic(ctx, 1, 0, "demo"); err != nil {
			t.Fatalf("map topic: %v", err)
		}
		if err := env.rawStore.SaveProjectTranscribe(ctx, "demo", "on"); err != nil {
			t.Fatalf("save transcribe: %v", err)
		}

		var transcribed bool
		var paramsCapture responses.ResponseNewParams
		env.ai.createResponse = func(_ context.Context, params responses.ResponseNewParams) (string, error) {
			paramsCapture = params
			return "ok", nil
		}
		env.ai.transcribeAudio = func(_ context.Context, _ io.Reader) (string, error) {
			transcribed = true
			return "voice text", nil
		}
		env.media.fetch = func(_ context.Context, _ string, _ int64) ([]byte, error) {
			return []byte("audio"), nil
		}

		upd := &models.Update{Message: &models.Message{
			Text:  "hello",
			Voice: &models.Voice{FileID: "v1"},
			Chat:  models.Chat{ID: 1},
			From:  &models.User{ID: 1},
		}}
		env.h.HandleUpdate(ctx, upd)
		if !transcribed {
			t.Fatal("transcription not called")
		}
		user := paramsCapture.Input.OfInputItemList[len(paramsCapture.Input.OfInputItemList)-1].OfMessage
		cont := user.Content.OfInputItemContentList
		if len(cont) < 2 {
			t.Fatalf("expected transcription in content, got %v", cont)
		}
		if txt := cont[1].OfInputText.Text; !strings.Contains(txt, "voice text") {
			t.Fatalf("transcription text missing: %q", txt)
		}
	})

	t.Run("download error", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		if err := env.rawStore.MapTopic(ctx, 1, 0, "demo"); err != nil {
			t.Fatalf("map topic: %v", err)
		}
		if err := env.rawStore.SaveProjectTranscribe(ctx, "demo", "on"); err != nil {
			t.Fatalf("save transcribe: %v", err)
		}

		var transcribed bool
		env.ai.createResponse = func(_ context.Context, _ responses.ResponseNewParams) (string, error) {
			return "ok", nil
		}
		env.ai.transcribeAudio = func(_ context.Context, _ io.Reader) (string, error) {
			transcribed = true
			return "voice text", nil
		}
		env.media.fetch = func(_ context.Context, _ string, _ int64) ([]byte, error) {
			return nil, io.EOF
		}

		upd := &models.Update{Message: &models.Message{
			Text:  "hello",
			Voice: &models.Voice{FileID: "v1"},
			Chat:  models.Chat{ID: 1},
			From:  &models.User{ID: 1},
		}}
		env.h.HandleUpdate(ctx, upd)
		if transcribed {
			t.Fatal("transcription should not be called on download error")
		}
		edits := env.bot.snapshotEdits()
		if len(edits) == 0 || !strings.Contains(edits[0].Text, "Audio transcription failed") || !strings.Contains(edits[0].Text, "ok") {
			t.Fatalf("expected reply prefixed with audio failure notice, got edits=%v", edits)
		}
	})
}

func TestHandleUpdate_AudioFailure(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		getFileErr   error
		httpResp     func() (*http.Response, error)
		whisperErr   error
		wantReasonIn string
	}{
		{
			name:         "getFile error",
			getFileErr:   errors.New("tg down"),
			wantReasonIn: "retrieve audio file",
		},
		{
			name: "http timeout",
			httpResp: func() (*http.Response, error) {
				return nil, fmt.Errorf("download: %w", context.DeadlineExceeded)
			},
			wantReasonIn: "timed out",
		},
		{
			name: "http 500",
			httpResp: func() (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusInternalServerError,
					Body:       io.NopCloser(strings.NewReader("err")),
				}, nil
			},
			wantReasonIn: "HTTP 500",
		},
		{
			name: "oversized content length",
			httpResp: func() (*http.Response, error) {
				return &http.Response{
					StatusCode:    http.StatusOK,
					ContentLength: maxAudioBytes + 10,
					Body:          io.NopCloser(strings.NewReader("")),
				}, nil
			},
			wantReasonIn: "25 MiB",
		},
		{
			name: "oversized chunked stream",
			httpResp: func() (*http.Response, error) {
				return &http.Response{
					StatusCode:    http.StatusOK,
					ContentLength: -1,
					Body:          io.NopCloser(&oversizedReader{remaining: maxAudioBytes + 1}),
				}, nil
			},
			wantReasonIn: "25 MiB",
		},
		{
			name: "whisper error",
			httpResp: func() (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader("audio")),
				}, nil
			},
			whisperErr:   errors.New("whisper failed"),
			wantReasonIn: "transcription request failed",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name+"/audio_only_skips_chatgpt", func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			fetcher := NewHTTPMediaFetcher(&http.Client{
				Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
					if tc.httpResp != nil {
						return tc.httpResp()
					}
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("a"))}, nil
				}),
			})
			env := newTestEnv(t, func(d *Deps) {
				d.Media = fetcher
			})
			if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
				t.Fatalf("save project: %v", err)
			}
			if err := env.rawStore.MapTopic(ctx, 1, 0, "demo"); err != nil {
				t.Fatalf("map topic: %v", err)
			}
			if err := env.rawStore.SaveProjectTranscribe(ctx, "demo", "on"); err != nil {
				t.Fatalf("save transcribe: %v", err)
			}

			openAICalled := false
			env.ai.createResponse = func(_ context.Context, _ responses.ResponseNewParams) (string, error) {
				openAICalled = true
				return "should not happen", nil
			}
			env.ai.transcribeAudio = func(_ context.Context, _ io.Reader) (string, error) {
				if tc.whisperErr != nil {
					return "", tc.whisperErr
				}
				return "ok", nil
			}
			if tc.getFileErr != nil {
				env.bot.getFile = func(_ context.Context, _ *tg.GetFileParams) (*models.File, error) {
					return nil, tc.getFileErr
				}
			}

			upd := &models.Update{Message: &models.Message{
				ID:    7,
				Voice: &models.Voice{FileID: "v1"},
				Chat:  models.Chat{ID: 1},
				From:  &models.User{ID: 1},
			}}
			env.h.HandleUpdate(ctx, upd)
			if openAICalled {
				t.Fatal("CreateResponse should not be called on audio-only failure")
			}
			sent := env.bot.snapshotSent()
			if len(sent) != 1 || !strings.Contains(sent[0], tc.wantReasonIn) {
				t.Fatalf("expected direct failure message containing %q, got %v", tc.wantReasonIn, sent)
			}
		})

		t.Run(tc.name+"/audio_with_text_prepends_notice_and_saves_history", func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			fetcher := NewHTTPMediaFetcher(&http.Client{
				Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
					if tc.httpResp != nil {
						return tc.httpResp()
					}
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("a"))}, nil
				}),
			})
			env := newTestEnv(t, func(d *Deps) {
				d.Media = fetcher
			})
			if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
				t.Fatalf("save project: %v", err)
			}
			if err := env.rawStore.MapTopic(ctx, 1, 0, "demo"); err != nil {
				t.Fatalf("map topic: %v", err)
			}
			if err := env.rawStore.SaveProjectTranscribe(ctx, "demo", "on"); err != nil {
				t.Fatalf("save transcribe: %v", err)
			}
			if err := env.rawStore.SaveHistoryLimit(ctx, "demo", 10); err != nil {
				t.Fatalf("save history limit: %v", err)
			}

			openAICalled := false
			env.ai.createResponse = func(_ context.Context, _ responses.ResponseNewParams) (string, error) {
				openAICalled = true
				return "gpt answer", nil
			}
			env.ai.transcribeAudio = func(_ context.Context, _ io.Reader) (string, error) {
				if tc.whisperErr != nil {
					return "", tc.whisperErr
				}
				return "ok", nil
			}
			if tc.getFileErr != nil {
				env.bot.getFile = func(_ context.Context, _ *tg.GetFileParams) (*models.File, error) {
					return nil, tc.getFileErr
				}
			}

			upd := &models.Update{Message: &models.Message{
				ID:      8,
				Caption: "caption text",
				Voice:   &models.Voice{FileID: "v1"},
				Chat:    models.Chat{ID: 1},
				From:    &models.User{ID: 1},
			}}
			env.h.HandleUpdate(ctx, upd)
			if !openAICalled {
				t.Fatal("CreateResponse should be called when caption text is present")
			}
			edits := env.bot.snapshotEdits()
			if len(edits) != 1 || !strings.Contains(edits[0].Text, tc.wantReasonIn) || !strings.HasSuffix(edits[0].Text, "gpt answer") {
				t.Fatalf("expected prefixed reply containing %q and answer, got %v", tc.wantReasonIn, edits)
			}
			hist, err := env.rawStore.LoadProjectHistory(ctx, "demo")
			if err != nil {
				t.Fatalf("load history: %v", err)
			}
			if len(hist) != 2 || !strings.Contains(hist[1].Content, tc.wantReasonIn) || !strings.HasSuffix(hist[1].Content, "gpt answer") {
				t.Fatalf("expected prefixed assistant reply saved in history, got %+v", hist)
			}
		})
	}
}

func TestHandleUpdate_PhotoAttachment(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		if err := env.rawStore.MapTopic(ctx, 1, 0, "demo"); err != nil {
			t.Fatalf("map topic: %v", err)
		}

		var paramsCapture responses.ResponseNewParams
		env.ai.createResponse = func(_ context.Context, params responses.ResponseNewParams) (string, error) {
			paramsCapture = params
			return "ok", nil
		}

		upd := &models.Update{Message: &models.Message{
			Photo: []models.PhotoSize{{FileID: "p1"}},
			Chat:  models.Chat{ID: 1},
			From:  &models.User{ID: 1},
		}}
		env.h.HandleUpdate(ctx, upd)
		user := paramsCapture.Input.OfInputItemList[len(paramsCapture.Input.OfInputItemList)-1].OfMessage
		cont := user.Content.OfInputItemContentList
		hasImg := false
		for _, c := range cont {
			if c.OfInputImage != nil {
				hasImg = true
			}
		}
		if !hasImg {
			t.Fatal("expected image content")
		}
	})

	t.Run("getfile error", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		if err := env.rawStore.MapTopic(ctx, 1, 0, "demo"); err != nil {
			t.Fatalf("map topic: %v", err)
		}

		var paramsCapture responses.ResponseNewParams
		env.ai.createResponse = func(_ context.Context, params responses.ResponseNewParams) (string, error) {
			paramsCapture = params
			return "ok", nil
		}
		env.bot.getFile = func(_ context.Context, _ *tg.GetFileParams) (*models.File, error) {
			return nil, io.EOF
		}

		upd := &models.Update{Message: &models.Message{
			Photo: []models.PhotoSize{{FileID: "p1"}},
			Chat:  models.Chat{ID: 1},
			From:  &models.User{ID: 1},
		}}
		env.h.HandleUpdate(ctx, upd)
		user := paramsCapture.Input.OfInputItemList[len(paramsCapture.Input.OfInputItemList)-1].OfMessage
		cont := user.Content.OfInputItemContentList
		for _, c := range cont {
			if c.OfInputImage != nil {
				t.Fatal("image should not be included on error")
			}
		}
	})
}

func TestHandleUpdate_HistoryRecording(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := newTestEnv(t)
	if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := env.rawStore.MapTopic(ctx, 1, 0, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}
	if err := env.rawStore.SaveHistoryLimit(ctx, "demo", 10); err != nil {
		t.Fatalf("save history limit: %v", err)
	}
	if err := env.rawStore.SaveProjectTranscribe(ctx, "demo", "on"); err != nil {
		t.Fatalf("save transcribe: %v", err)
	}

	env.ai.createResponse = func(_ context.Context, _ responses.ResponseNewParams) (string, error) {
		return "reply", nil
	}
	env.ai.transcribeAudio = func(_ context.Context, _ io.Reader) (string, error) {
		return "voice text", nil
	}
	env.media.fetch = func(_ context.Context, _ string, _ int64) ([]byte, error) {
		return []byte("audio"), nil
	}

	upd := &models.Update{Message: &models.Message{
		Text:  "hi",
		Voice: &models.Voice{FileID: "v"},
		Photo: []models.PhotoSize{{FileID: "p"}},
		Chat:  models.Chat{ID: 1},
		From:  &models.User{ID: 1},
	}}
	env.h.HandleUpdate(ctx, upd)
	hist, err := env.rawStore.LoadProjectHistory(ctx, "demo")
	if err != nil {
		t.Fatalf("load history: %v", err)
	}
	if len(hist) != 4 {
		t.Fatalf("expected 4 history messages, got %d", len(hist))
	}
}

func TestHandleUpdate_HistoryTrim(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := newTestEnv(t)
	if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := env.rawStore.MapTopic(ctx, 1, 0, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}
	if err := env.rawStore.SaveHistoryLimit(ctx, "demo", 3); err != nil {
		t.Fatalf("save history limit: %v", err)
	}

	count := 0
	env.ai.createResponse = func(_ context.Context, _ responses.ResponseNewParams) (string, error) {
		count++
		return "r" + strconv.Itoa(count), nil
	}

	upd1 := &models.Update{Message: &models.Message{Text: "first", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
	env.h.HandleUpdate(ctx, upd1)
	upd2 := &models.Update{Message: &models.Message{Text: "second", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
	env.h.HandleUpdate(ctx, upd2)

	hist, err := env.rawStore.LoadProjectHistory(ctx, "demo")
	if err != nil {
		t.Fatalf("load history: %v", err)
	}
	if len(hist) != 3 {
		t.Fatalf("expected 3 messages after trim, got %d", len(hist))
	}
	if hist[0].Content == "first" {
		t.Fatalf("oldest message was not trimmed: %v", hist)
	}
}

func TestChatGPTRequest_ProgressTickerSuccess(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := newTestEnv(t, func(d *Deps) {
		d.ProgressInterval = time.Millisecond
	})
	if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := env.rawStore.MapTopic(ctx, 1, 0, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}

	env.ai.createResponse = func(_ context.Context, _ responses.ResponseNewParams) (string, error) {
		time.Sleep(10 * time.Millisecond)
		return "final reply", nil
	}

	upd := &models.Update{Message: &models.Message{ID: 10, Text: "hi", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
	env.h.HandleUpdate(ctx, upd)

	sent := env.bot.snapshotSent()
	if len(sent) == 0 || sent[0] != "Sending to ChatGPT..." {
		t.Fatalf("progress message not sent: %v", sent)
	}
	edits := env.bot.snapshotEdits()
	if len(edits) < 2 {
		t.Fatalf("expected at least 2 edits, got %d", len(edits))
	}
	if !strings.HasPrefix(edits[0].Text, "Waiting") {
		t.Fatalf("first edit = %q, want waiting message", edits[0].Text)
	}
	if got := edits[len(edits)-1].Text; got != "final reply" {
		t.Fatalf("final edit = %q, want %q", got, "final reply")
	}
	wantID := upd.Message.ID + 1
	for i, e := range edits {
		if e.MessageID != wantID {
			t.Fatalf("edit %d used id %d want %d", i, e.MessageID, wantID)
		}
	}
}

func TestChatGPTRequest_ProgressSendFailureNoPanic(t *testing.T) {
	t.Parallel()

	t.Run("success multi-chunk fallback", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t, func(d *Deps) {
			d.ProgressInterval = time.Millisecond
		})
		if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		if err := env.rawStore.MapTopic(ctx, 1, 0, "demo"); err != nil {
			t.Fatalf("map topic: %v", err)
		}

		longReply := strings.Repeat("x", 4500)
		env.ai.createResponse = func(_ context.Context, _ responses.ResponseNewParams) (string, error) {
			time.Sleep(5 * time.Millisecond)
			return longReply, nil
		}

		callNum := 0
		env.bot.send = func(_ context.Context, _ *tg.SendMessageParams) (*models.Message, error) {
			callNum++
			if callNum == 1 {
				return nil, errors.New("telegram temporary failure")
			}
			return &models.Message{ID: 100 + callNum}, nil
		}

		upd := &models.Update{Message: &models.Message{ID: 10, Text: "hi", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		env.h.HandleUpdate(ctx, upd)

		if edits := env.bot.snapshotEdits(); len(edits) != 0 {
			t.Fatalf("expected zero edits when progressMsg failed, got %d", len(edits))
		}
		sent := env.bot.snapshotSent()
		if len(sent) != 3 || sent[1] != longReply[:4000] || sent[2] != longReply[4000:] {
			t.Fatalf("expected fallback SendMessage chunks, got len=%d", len(sent))
		}
	})

	t.Run("error fallback", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		if err := env.rawStore.MapTopic(ctx, 1, 0, "demo"); err != nil {
			t.Fatalf("map topic: %v", err)
		}

		env.ai.createResponse = func(_ context.Context, _ responses.ResponseNewParams) (string, error) {
			return "", errors.New("upstream error")
		}
		callNum := 0
		env.bot.send = func(_ context.Context, _ *tg.SendMessageParams) (*models.Message, error) {
			callNum++
			if callNum == 1 {
				return nil, errors.New("telegram temporary failure")
			}
			return &models.Message{ID: 200}, nil
		}

		upd := &models.Update{Message: &models.Message{ID: 10, Text: "hi", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		env.h.HandleUpdate(ctx, upd)

		if edits := env.bot.snapshotEdits(); len(edits) != 0 {
			t.Fatalf("expected zero edits when progressMsg failed, got %d", len(edits))
		}
		sent := env.bot.snapshotSent()
		if len(sent) != 2 || sent[1] != "OpenAI error: upstream error" {
			t.Fatalf("expected fallback SendMessage error, got %v", sent)
		}
	})
}

func TestChatGPTRequest_ContextCancelledDuringWait(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	baseCtx := context.Background()
	if err := env.rawStore.SaveProject(baseCtx, "demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := env.rawStore.MapTopic(baseCtx, 1, 0, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}

	ctx, cancel := context.WithCancel(baseCtx)
	started := make(chan struct{})
	env.ai.createResponse = func(reqCtx context.Context, _ responses.ResponseNewParams) (string, error) {
		close(started)
		<-reqCtx.Done()
		return "", reqCtx.Err()
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		upd := &models.Update{Message: &models.Message{ID: 10, Text: "hi", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		env.h.HandleUpdate(ctx, upd)
	}()

	<-started
	cancel()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("HandleUpdate did not exit promptly after context cancellation")
	}
}

func TestChatGPTRequest_ErrorHandling(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := newTestEnv(t)
	if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := env.rawStore.MapTopic(ctx, 1, 0, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}
	if err := env.rawStore.SaveHistoryLimit(ctx, "demo", 5); err != nil {
		t.Fatalf("save history limit: %v", err)
	}

	env.ai.createResponse = func(_ context.Context, _ responses.ResponseNewParams) (string, error) {
		return "", fmt.Errorf("boom")
	}

	upd := &models.Update{Message: &models.Message{ID: 5, Text: "hi", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
	env.h.HandleUpdate(ctx, upd)

	if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Sending to ChatGPT..." {
		t.Fatalf("sent messages: %v", sent)
	}
	if edits := env.bot.snapshotEdits(); len(edits) != 1 || edits[0].Text != "OpenAI error: boom" {
		t.Fatalf("edits: %v", edits)
	}
	hist, err := env.rawStore.LoadProjectHistory(ctx, "demo")
	if err != nil {
		t.Fatalf("load history: %v", err)
	}
	if len(hist) != 2 || hist[1].Content != "OpenAI error: boom" {
		t.Fatalf("history: %v", hist)
	}
}

func TestChatGPTRequest_WebSearchTool(t *testing.T) {
	t.Parallel()
	cases := []struct {
		setting  string
		wantTool bool
		size     responses.WebSearchToolSearchContextSize
	}{
		{"off", false, responses.WebSearchToolSearchContextSizeHigh},
		{"low", true, responses.WebSearchToolSearchContextSizeLow},
		{"medium", true, responses.WebSearchToolSearchContextSizeMedium},
		{"high", true, responses.WebSearchToolSearchContextSizeHigh},
		{"other", true, responses.WebSearchToolSearchContextSizeHigh},
	}

	for _, tc := range cases {
		t.Run(tc.setting, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			env := newTestEnv(t)
			if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
				t.Fatalf("save project: %v", err)
			}
			if err := env.rawStore.MapTopic(ctx, 1, 0, "demo"); err != nil {
				t.Fatalf("map topic: %v", err)
			}
			if err := env.rawStore.SaveProjectWebSearch(ctx, "demo", tc.setting); err != nil {
				t.Fatalf("save web search: %v", err)
			}

			var paramsCap responses.ResponseNewParams
			env.ai.createResponse = func(_ context.Context, params responses.ResponseNewParams) (string, error) {
				paramsCap = params
				return "ok", nil
			}

			upd := &models.Update{Message: &models.Message{ID: 1, Text: "hi", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
			env.h.HandleUpdate(ctx, upd)
			if tc.wantTool {
				if len(paramsCap.Tools) != 1 {
					t.Fatalf("expected one tool, got %v", paramsCap.Tools)
				}
				tool := paramsCap.Tools[0].OfWebSearchPreview
				if tool == nil || tool.SearchContextSize != tc.size {
					t.Fatalf("tool size = %v, want %v", tool, tc.size)
				}
			} else if len(paramsCap.Tools) != 0 {
				t.Fatalf("expected no tools, got %v", paramsCap.Tools)
			}
		})
	}
}

func TestChatGPTRequest_WebSearchLocation(t *testing.T) {
	t.Parallel()

	runCapture := func(t *testing.T, loc WebSearchLocation) responses.WebSearchToolParam {
		t.Helper()
		ctx := context.Background()
		env := newTestEnv(t, func(d *Deps) {
			d.WebSearchLocation = loc
		})
		if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		if err := env.rawStore.MapTopic(ctx, 1, 0, "demo"); err != nil {
			t.Fatalf("map topic: %v", err)
		}
		if err := env.rawStore.SaveProjectWebSearch(ctx, "demo", "high"); err != nil {
			t.Fatalf("save web search: %v", err)
		}

		var toolCap responses.WebSearchToolParam
		env.ai.createResponse = func(_ context.Context, params responses.ResponseNewParams) (string, error) {
			if len(params.Tools) != 1 || params.Tools[0].OfWebSearchPreview == nil {
				t.Fatalf("expected web search tool, got %+v", params.Tools)
			}
			toolCap = *params.Tools[0].OfWebSearchPreview
			return "ok", nil
		}

		upd := &models.Update{Message: &models.Message{ID: 1, Text: "hi", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		env.h.HandleUpdate(ctx, upd)
		return toolCap
	}

	t.Run("omitted when unset", func(t *testing.T) {
		t.Parallel()
		tool := runCapture(t, WebSearchLocation{})
		raw, err := json.Marshal(tool)
		if err != nil {
			t.Fatalf("marshal tool: %v", err)
		}
		if strings.Contains(string(raw), "user_location") {
			t.Fatalf("expected user_location to be omitted when unset, got %s", string(raw))
		}
	})

	t.Run("included when configured", func(t *testing.T) {
		t.Parallel()
		tool := runCapture(t, WebSearchLocation{
			City:     "Oulu",
			Country:  "FI",
			Timezone: "Europe/Helsinki",
		})
		raw, err := json.Marshal(tool)
		if err != nil {
			t.Fatalf("marshal tool: %v", err)
		}
		s := string(raw)
		for _, want := range []string{`"user_location"`, `"city":"Oulu"`, `"country":"FI"`, `"timezone":"Europe/Helsinki"`, `"type":"approximate"`} {
			if !strings.Contains(s, want) {
				t.Fatalf("expected %s in %s", want, s)
			}
		}
	})
}

func TestChatGPTRequest_ReasoningEffort(t *testing.T) {
	t.Parallel()
	cases := []struct {
		effort string
		want   openai.ReasoningEffort
	}{
		{"minimal", openai.ReasoningEffortMinimal},
		{"low", openai.ReasoningEffortLow},
		{"high", openai.ReasoningEffortHigh},
		{"", openai.ReasoningEffortMedium},
	}

	for _, tc := range cases {
		t.Run(tc.effort, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			env := newTestEnv(t)
			if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
				t.Fatalf("save project: %v", err)
			}
			if err := env.rawStore.MapTopic(ctx, 1, 0, "demo"); err != nil {
				t.Fatalf("map topic: %v", err)
			}
			if err := env.rawStore.SaveProjectReasoning(ctx, "demo", tc.effort); err != nil {
				t.Fatalf("save reasoning: %v", err)
			}

			var paramsCap responses.ResponseNewParams
			env.ai.createResponse = func(_ context.Context, params responses.ResponseNewParams) (string, error) {
				paramsCap = params
				return "ok", nil
			}

			upd := &models.Update{Message: &models.Message{ID: 2, Text: "hi", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
			env.h.HandleUpdate(ctx, upd)
			if paramsCap.Reasoning.Effort != tc.want {
				t.Fatalf("effort = %v, want %v", paramsCap.Reasoning.Effort, tc.want)
			}
		})
	}
}

func TestResponseHandling_LongMessageSplit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := newTestEnv(t)
	if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := env.rawStore.MapTopic(ctx, 1, 0, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}
	if err := env.rawStore.SaveHistoryLimit(ctx, "demo", 5); err != nil {
		t.Fatalf("save history: %v", err)
	}

	longReply := strings.Repeat("a", 9001)
	env.ai.createResponse = func(_ context.Context, _ responses.ResponseNewParams) (string, error) {
		return longReply, nil
	}

	upd := &models.Update{Message: &models.Message{ID: 3, Text: "hi", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
	env.h.HandleUpdate(ctx, upd)

	sent := env.bot.snapshotSent()
	if len(sent) != 3 {
		t.Fatalf("sent = %v", sent)
	}
	if sent[0] != "Sending to ChatGPT..." {
		t.Fatalf("first sent = %q", sent[0])
	}
	edits := env.bot.snapshotEdits()
	if len(edits) != 1 || edits[0].Text != longReply[:4000] {
		t.Fatalf("edits = %v", edits)
	}
	if sent[1] != longReply[4000:8000] || sent[2] != longReply[8000:] {
		t.Fatalf("chunk send mismatch")
	}
	sentParams := env.bot.snapshotSentParams()
	if sentParams[1].ReplyParameters == nil || sentParams[1].ReplyParameters.MessageID != edits[0].MessageID {
		t.Fatalf("second chunk reply id = %v", sentParams[1].ReplyParameters)
	}
	if sentParams[2].ReplyParameters == nil || sentParams[2].ReplyParameters.MessageID != edits[0].MessageID+1 {
		t.Fatalf("third chunk reply id = %v", sentParams[2].ReplyParameters)
	}
	hist, err := env.rawStore.LoadProjectHistory(ctx, "demo")
	if err != nil {
		t.Fatalf("load history: %v", err)
	}
	if len(hist) != 2 || hist[1].Content != longReply {
		t.Fatalf("history: %v", hist)
	}
}

func TestHandleUpdate_FIFOQueueSameThread(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := newTestEnv(t)
	if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := env.rawStore.MapTopic(ctx, 10, 5, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}
	if err := env.rawStore.SaveHistoryLimit(ctx, "demo", 10); err != nil {
		t.Fatalf("save history limit: %v", err)
	}

	req1InOpenAI := make(chan struct{})
	releaseReq1 := make(chan struct{})
	var req2InputCount int
	var req2SawReq1Reply bool
	var mu sync.Mutex
	callIdx := 0

	env.ai.createResponse = func(_ context.Context, params responses.ResponseNewParams) (string, error) {
		mu.Lock()
		callIdx++
		myIdx := callIdx
		mu.Unlock()
		if myIdx == 1 {
			close(req1InOpenAI)
			<-releaseReq1
			return strings.Repeat("A", 4500), nil // 2 chunks
		}
		mu.Lock()
		req2InputCount = len(params.Input.OfInputItemList)
		for _, item := range params.Input.OfInputItemList {
			if item.OfMessage != nil && strings.Contains(item.OfMessage.Content.OfString.Value, strings.Repeat("A", 100)) {
				req2SawReq1Reply = true
			}
		}
		mu.Unlock()
		return "reply-two", nil
	}

	upd1 := &models.Update{Message: &models.Message{
		ID: 1, Text: "first-q", Chat: models.Chat{ID: 10}, MessageThreadID: 5, From: &models.User{ID: 100, Username: "alice"},
	}}
	upd2 := &models.Update{Message: &models.Message{
		ID: 2, Text: "second-q", Chat: models.Chat{ID: 10}, MessageThreadID: 5, From: &models.User{ID: 200, Username: "bob"},
	}}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		env.h.HandleUpdate(ctx, upd1)
	}()

	<-req1InOpenAI

	wg.Add(1)
	go func() {
		defer wg.Done()
		env.h.HandleUpdate(ctx, upd2)
	}()

	time.Sleep(25 * time.Millisecond)
	if evs := env.bot.snapshotEvents(); len(evs) != 1 || evs[0] != "send:Sending to ChatGPT..." {
		t.Fatalf("request #2 should wait before sending progress banner; got events: %v", evs)
	}

	close(releaseReq1)
	wg.Wait()

	evs := env.bot.snapshotEvents()
	if len(evs) != 5 {
		t.Fatalf("expected 5 ordered events, got %d: %v", len(evs), evs)
	}
	if evs[0] != "send:Sending to ChatGPT..." ||
		!strings.HasPrefix(evs[1], "edit:"+strings.Repeat("A", 10)) ||
		!strings.HasPrefix(evs[2], "send:"+strings.Repeat("A", 10)) ||
		evs[3] != "send:Sending to ChatGPT..." ||
		evs[4] != "edit:reply-two" {
		t.Fatalf("events interleaved or out of order: %v", evs)
	}
	if req2InputCount < 3 || !req2SawReq1Reply {
		t.Fatalf("expected request #2 to see request #1 history (inputs=%d, sawReply=%v)", req2InputCount, req2SawReq1Reply)
	}
}

func TestHandleUpdate_ConcurrentDifferentThreads(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := newTestEnv(t)
	if err := env.rawStore.SaveProject(ctx, "p1"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := env.rawStore.SaveProject(ctx, "p2"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := env.rawStore.MapTopic(ctx, 10, 1, "p1"); err != nil {
		t.Fatalf("map topic: %v", err)
	}
	if err := env.rawStore.MapTopic(ctx, 10, 2, "p2"); err != nil {
		t.Fatalf("map topic: %v", err)
	}

	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	env.ai.createResponse = func(_ context.Context, _ responses.ResponseNewParams) (string, error) {
		entered <- struct{}{}
		<-release
		return "ok", nil
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		env.h.HandleUpdate(ctx, &models.Update{Message: &models.Message{
			ID: 1, Text: "a", Chat: models.Chat{ID: 10}, MessageThreadID: 1, From: &models.User{ID: 1},
		}})
	}()
	go func() {
		defer wg.Done()
		env.h.HandleUpdate(ctx, &models.Update{Message: &models.Message{
			ID: 2, Text: "b", Chat: models.Chat{ID: 10}, MessageThreadID: 2, From: &models.User{ID: 2},
		}})
	}()

	for i := 0; i < 2; i++ {
		select {
		case <-entered:
		case <-time.After(2 * time.Second):
			close(release)
			t.Fatal("different threads did not execute concurrently")
		}
	}
	close(release)
	wg.Wait()
}

func TestHandleUpdate_CommandNotBlockedByInFlightChatGPT(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := newTestEnv(t)
	if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := env.rawStore.MapTopic(ctx, 10, 5, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}

	inOpenAI := make(chan struct{})
	release := make(chan struct{})
	env.ai.createResponse = func(_ context.Context, _ responses.ResponseNewParams) (string, error) {
		close(inOpenAI)
		<-release
		return "done", nil
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		env.h.HandleUpdate(ctx, &models.Update{Message: &models.Message{
			ID: 1, Text: "slow", Chat: models.Chat{ID: 10}, MessageThreadID: 5, From: &models.User{ID: 1},
		}})
	}()
	<-inOpenAI

	cmdDone := make(chan struct{})
	go func() {
		defer close(cmdDone)
		env.h.HandleUpdate(ctx, &models.Update{Message: &models.Message{
			Text:            "/listprojects",
			Entities:        []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Offset: 0, Length: len("/listprojects")}},
			Chat:            models.Chat{ID: 10},
			MessageThreadID: 5,
			From:            &models.User{ID: 1},
		}})
	}()

	select {
	case <-cmdDone:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("command blocked behind in-flight ChatGPT request")
	}

	foundCmdReply := false
	for _, msg := range env.bot.snapshotSent() {
		if msg == "Projects: demo" {
			foundCmdReply = true
			break
		}
	}
	if !foundCmdReply {
		t.Fatalf("expected command response 'Projects: demo', got %v", env.bot.snapshotSent())
	}

	close(release)
	wg.Wait()
}

func TestHandleUpdate_QueuedRequestCancelledByContext(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := newTestEnv(t)
	if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := env.rawStore.MapTopic(ctx, 10, 5, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}

	req1Started := make(chan struct{})
	releaseReq1 := make(chan struct{})
	var mu sync.Mutex
	var processed []string

	env.ai.createResponse = func(_ context.Context, params responses.ResponseNewParams) (string, error) {
		txt := params.Input.OfInputItemList[len(params.Input.OfInputItemList)-1].OfMessage.Content.OfInputItemContentList[0].OfInputText.Text
		mu.Lock()
		processed = append(processed, txt)
		mu.Unlock()
		if txt == "req1" {
			close(req1Started)
			<-releaseReq1
		}
		return "ok:" + txt, nil
	}

	disp := NewDispatcher(env.h)
	ctx2, cancel2 := context.WithCancel(ctx)

	disp.Dispatch(ctx, &models.Update{Message: &models.Message{
		ID: 1, Text: "req1", Chat: models.Chat{ID: 10}, MessageThreadID: 5, From: &models.User{ID: 1},
	}})
	<-req1Started

	disp.Dispatch(ctx2, &models.Update{Message: &models.Message{
		ID: 2, Text: "req2-cancelled", Chat: models.Chat{ID: 10}, MessageThreadID: 5, From: &models.User{ID: 2},
	}})
	disp.Dispatch(ctx, &models.Update{Message: &models.Message{
		ID: 3, Text: "req3-after", Chat: models.Chat{ID: 10}, MessageThreadID: 5, From: &models.User{ID: 3},
	}})

	cancel2()
	time.Sleep(15 * time.Millisecond)
	close(releaseReq1)
	disp.Wait()

	mu.Lock()
	got := append([]string(nil), processed...)
	mu.Unlock()
	if len(got) != 2 || got[0] != "req1" || got[1] != "req3-after" {
		t.Fatalf("expected [req1 req3-after], got %v", got)
	}
}

func TestDispatcher_PreservesArrivalOrderAndWaitsOnShutdown(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := newTestEnv(t)
	if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := env.rawStore.MapTopic(ctx, 77, 9, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}

	var mu sync.Mutex
	var order []string
	env.ai.createResponse = func(_ context.Context, params responses.ResponseNewParams) (string, error) {
		txt := params.Input.OfInputItemList[len(params.Input.OfInputItemList)-1].OfMessage.Content.OfInputItemContentList[0].OfInputText.Text
		time.Sleep(2 * time.Millisecond)
		mu.Lock()
		order = append(order, txt)
		mu.Unlock()
		return "ok:" + txt, nil
	}

	disp := NewDispatcher(env.h)
	for i := 1; i <= 5; i++ {
		disp.Dispatch(ctx, &models.Update{Message: &models.Message{
			ID:              i,
			Text:            fmt.Sprintf("m%d", i),
			Chat:            models.Chat{ID: 77},
			MessageThreadID: 9,
			From:            &models.User{ID: int64(i)},
		}})
	}
	disp.Wait()

	want := []string{"m1", "m2", "m3", "m4", "m5"}
	mu.Lock()
	got := append([]string(nil), order...)
	mu.Unlock()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("FIFO order = %v, want %v", got, want)
	}
}

func TestHTTPMediaFetcher(t *testing.T) {
	t.Parallel()

	t.Run("200 within limit", func(t *testing.T) {
		t.Parallel()
		f := NewHTTPMediaFetcher(&http.Client{
			Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode:    http.StatusOK,
					ContentLength: 5,
					Body:          io.NopCloser(strings.NewReader("hello")),
				}, nil
			}),
		})
		data, err := f.Fetch(context.Background(), "http://example.com/a.ogg", 10)
		if err != nil || string(data) != "hello" {
			t.Fatalf("Fetch = (%q, %v), want (\"hello\", nil)", string(data), err)
		}
	})

	t.Run("non-200 returns HTTPStatusError", func(t *testing.T) {
		t.Parallel()
		f := NewHTTPMediaFetcher(&http.Client{
			Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusBadGateway,
					Body:       io.NopCloser(strings.NewReader("bad")),
				}, nil
			}),
		})
		_, err := f.Fetch(context.Background(), "http://example.com/a.ogg", 10)
		var statusErr *HTTPStatusError
		if !errors.As(err, &statusErr) || statusErr.StatusCode != http.StatusBadGateway {
			t.Fatalf("Fetch err = %v, want HTTPStatusError(502)", err)
		}
	})

	t.Run("ContentLength exceeds maxBytes", func(t *testing.T) {
		t.Parallel()
		f := NewHTTPMediaFetcher(&http.Client{
			Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode:    http.StatusOK,
					ContentLength: 100,
					Body:          io.NopCloser(strings.NewReader("")),
				}, nil
			}),
		})
		_, err := f.Fetch(context.Background(), "http://example.com/a.ogg", 10)
		if !errors.Is(err, ErrMediaTooLarge) {
			t.Fatalf("Fetch err = %v, want ErrMediaTooLarge", err)
		}
	})

	t.Run("streaming body exceeds maxBytes", func(t *testing.T) {
		t.Parallel()
		f := NewHTTPMediaFetcher(&http.Client{
			Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode:    http.StatusOK,
					ContentLength: -1,
					Body:          io.NopCloser(&oversizedReader{remaining: 11}),
				}, nil
			}),
		})
		_, err := f.Fetch(context.Background(), "http://example.com/a.ogg", 10)
		if !errors.Is(err, ErrMediaTooLarge) {
			t.Fatalf("Fetch err = %v, want ErrMediaTooLarge", err)
		}
	})

	t.Run("context timeout propagated", func(t *testing.T) {
		t.Parallel()
		f := NewHTTPMediaFetcher(&http.Client{
			Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				return nil, context.DeadlineExceeded
			}),
		})
		_, err := f.Fetch(context.Background(), "http://example.com/a.ogg", 10)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Fetch err = %v, want context.DeadlineExceeded", err)
		}
	})
}

func TestNewOpenAIClient_Validation(t *testing.T) {
	t.Parallel()
	if _, err := NewOpenAIClient("   "); err == nil {
		t.Fatal("expected error for empty API key")
	}
	client, err := NewOpenAIClient("sk-test")
	if err != nil || client == nil {
		t.Fatalf("NewOpenAIClient = (%v, %v), want non-nil client", client, err)
	}
}

func TestHandleUpdate_LoadProjectConfigErrorFailsSafe(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := newTestEnv(t)
	if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := env.rawStore.MapTopic(ctx, 1, 0, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}
	env.store.loadProjectConfig = func(_ context.Context, _ string) (storage.ProjectConfig, error) {
		return storage.ProjectConfig{}, errors.New("corrupt history_limits")
	}

	aiCalled := false
	env.ai.createResponse = func(_ context.Context, _ responses.ResponseNewParams) (string, error) {
		aiCalled = true
		return "should not happen", nil
	}

	upd := &models.Update{Message: &models.Message{
		ID:   11,
		Text: "hello",
		Chat: models.Chat{ID: 1},
		From: &models.User{ID: 1},
	}}
	env.h.HandleUpdate(ctx, upd)
	if aiCalled {
		t.Fatal("AI client should not be called when LoadProjectConfig fails")
	}
	sent := env.bot.snapshotSent()
	if len(sent) != 1 || sent[0] != "Failed to load project configuration." {
		t.Fatalf("unexpected messages: %v", sent)
	}
}

func TestHandleUpdate_GetMappedProjectRealErrorDoesNotCallAI(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := newTestEnv(t)
	env.store.getMappedProject = func(_ context.Context, _ int64, _ int) (string, error) {
		return "", errors.New("storage closed")
	}
	aiCalled := false
	env.ai.createResponse = func(_ context.Context, _ responses.ResponseNewParams) (string, error) {
		aiCalled = true
		return "should not happen", nil
	}

	upd := &models.Update{Message: &models.Message{
		ID:   12,
		Text: "hello",
		Chat: models.Chat{ID: 1},
		From: &models.User{ID: 1},
	}}
	env.h.HandleUpdate(ctx, upd)
	if aiCalled {
		t.Fatal("AI client should not be called on real GetMappedProject error")
	}
	if sent := env.bot.snapshotSent(); len(sent) != 0 {
		t.Fatalf("expected no messages sent on GetMappedProject error, got %v", sent)
	}
}
