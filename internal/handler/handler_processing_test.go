package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	tg "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	openai "github.com/openai/openai-go/v2"
	"github.com/openai/openai-go/v2/responses"

	"telegram-chatgpt-bot/internal/logging"
	"telegram-chatgpt-bot/internal/storage"
)

// testBot allows customizing bot behaviour for tests safely across goroutines.
type testBot struct {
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

func (b *testBot) SendMessage(ctx context.Context, params *tg.SendMessageParams) (*models.Message, error) {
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

func (b *testBot) GetFile(ctx context.Context, params *tg.GetFileParams) (*models.File, error) {
	b.mu.Lock()
	getFileFn := b.getFile
	b.mu.Unlock()
	if getFileFn != nil {
		return getFileFn(ctx, params)
	}
	return &models.File{FilePath: "file"}, nil
}

func (b *testBot) FileDownloadLink(file *models.File) string {
	b.mu.Lock()
	fileLinkFn := b.fileLink
	b.mu.Unlock()
	if fileLinkFn != nil {
		return fileLinkFn(file)
	}
	return "http://example.com/file"
}

func (b *testBot) EditMessageText(ctx context.Context, params *tg.EditMessageTextParams) (*models.Message, error) {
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

func (b *testBot) snapshotEvents() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	cp := make([]string, len(b.events))
	copy(cp, b.events)
	return cp
}

// helper to initialize storage
func initStore2(t *testing.T) {
	t.Helper()
	allowAllForTest(t)
	dir := t.TempDir()
	if err := storage.Init(filepath.Join(dir, "test.db")); err != nil {
		t.Fatalf("storage init: %v", err)
	}
	t.Cleanup(func() {
		if err := storage.Close(); err != nil {
			t.Errorf("storage close: %v", err)
		}
	})
}

func TestHandleUpdate_EmptyMessageNoMedia(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	b := &testBot{}
	called := false
	origResp := openAIResponses
	openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
		called = true
		return "", nil
	}
	defer func() { openAIResponses = origResp }()

	upd := &models.Update{Message: &models.Message{Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
	HandleUpdate(context.Background(), b, upd)
	if called {
		t.Fatal("openAIResponses should not be called")
	}
	if len(b.sent) != 0 {
		t.Fatalf("unexpected messages: %v", b.sent)
	}
}

func TestHandleUpdate_ProjectRetrievalFails(t *testing.T) {
	logging.Init()
	initStore2(t)
	b := &testBot{}
	called := false
	origResp := openAIResponses
	openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
		called = true
		return "", nil
	}
	defer func() { openAIResponses = origResp }()

	upd := &models.Update{Message: &models.Message{Text: "hi", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
	HandleUpdate(context.Background(), b, upd)
	if called {
		t.Fatal("openAIResponses should not be called")
	}
	if len(b.sent) != 0 {
		t.Fatalf("unexpected messages: %v", b.sent)
	}
}

func TestHandleUpdate_DefaultModel(t *testing.T) {
	logging.Init()
	initStore2(t)
	chatGPTKey = "x"
	if err := storage.SaveProject("demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := storage.MapTopic(1, 0, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}

	var model string
	origNew := newOpenAIClient
	origResp := openAIResponses
	newOpenAIClient = func() *openai.Client { return &openai.Client{} }
	openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
		model = string(params.Model)
		return "ok", nil
	}
	defer func() { newOpenAIClient = origNew; openAIResponses = origResp }()

	upd := &models.Update{Message: &models.Message{Text: "hi", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
	HandleUpdate(context.Background(), &testBot{}, upd)
	if model != defaultModel {
		t.Fatalf("model = %s, want %s", model, defaultModel)
	}
}

func TestHandleUpdate_SystemInstruction(t *testing.T) {
	logging.Init()
	initStore2(t)
	chatGPTKey = "x"
	if err := storage.SaveProject("demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := storage.MapTopic(1, 0, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}
	if err := storage.SaveProjectInstruction("demo", "sys"); err != nil {
		t.Fatalf("save instruction: %v", err)
	}

	var paramsCapture responses.ResponseNewParams
	origNew := newOpenAIClient
	origResp := openAIResponses
	newOpenAIClient = func() *openai.Client { return &openai.Client{} }
	openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
		paramsCapture = params
		return "ok", nil
	}
	defer func() { newOpenAIClient = origNew; openAIResponses = origResp }()

	upd := &models.Update{Message: &models.Message{Text: "hello", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
	HandleUpdate(context.Background(), &testBot{}, upd)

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
	logging.Init()
	initStore2(t)
	chatGPTKey = "x"
	if err := storage.SaveProject("demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := storage.MapTopic(1, 0, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}
	if err := storage.SaveProjectTranscribe("demo", "on"); err != nil {
		t.Fatalf("save transcribe: %v", err)
	}

	t.Run("success", func(t *testing.T) {
		var transcribed bool
		var paramsCapture responses.ResponseNewParams
		origNew := newOpenAIClient
		origResp := openAIResponses
		origTrans := openAITranscribe
		origHTTP := httpGetFunc
		newOpenAIClient = func() *openai.Client { return &openai.Client{} }
		openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
			paramsCapture = params
			return "ok", nil
		}
		openAITranscribe = func(ctx context.Context, client *openai.Client, r io.Reader) (string, error) {
			transcribed = true
			return "voice text", nil
		}
		httpGetFunc = func(ctx context.Context, url string) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader("audio")),
			}, nil
		}
		defer func() {
			newOpenAIClient = origNew
			openAIResponses = origResp
			openAITranscribe = origTrans
			httpGetFunc = origHTTP
		}()

		upd := &models.Update{Message: &models.Message{
			Text:  "hello",
			Voice: &models.Voice{FileID: "v1"},
			Chat:  models.Chat{ID: 1},
			From:  &models.User{ID: 1},
		}}
		HandleUpdate(context.Background(), &testBot{}, upd)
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
		var transcribed bool
		origNew := newOpenAIClient
		origResp := openAIResponses
		origTrans := openAITranscribe
		origHTTP := httpGetFunc
		newOpenAIClient = func() *openai.Client { return &openai.Client{} }
		openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
			return "ok", nil
		}
		openAITranscribe = func(ctx context.Context, client *openai.Client, r io.Reader) (string, error) {
			transcribed = true
			return "voice text", nil
		}
		httpGetFunc = func(ctx context.Context, url string) (*http.Response, error) {
			return nil, io.EOF
		}
		defer func() {
			newOpenAIClient = origNew
			openAIResponses = origResp
			openAITranscribe = origTrans
			httpGetFunc = origHTTP
		}()

		b := &testBot{}
		upd := &models.Update{Message: &models.Message{
			Text:  "hello",
			Voice: &models.Voice{FileID: "v1"},
			Chat:  models.Chat{ID: 1},
			From:  &models.User{ID: 1},
		}}
		HandleUpdate(context.Background(), b, upd)
		if transcribed {
			t.Fatal("transcription should not be called on download error")
		}
		if len(b.edits) == 0 || !strings.Contains(b.edits[0].Text, "Audio transcription failed") || !strings.Contains(b.edits[0].Text, "ok") {
			t.Fatalf("expected reply prefixed with audio failure notice, got edits=%v", b.edits)
		}
	})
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

func TestHandleUpdate_AudioFailure(t *testing.T) {
	logging.Init()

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
			initStore2(t)
			chatGPTKey = "x"
			if err := storage.SaveProject("demo"); err != nil {
				t.Fatalf("save project: %v", err)
			}
			if err := storage.MapTopic(1, 0, "demo"); err != nil {
				t.Fatalf("map topic: %v", err)
			}
			if err := storage.SaveProjectTranscribe("demo", "on"); err != nil {
				t.Fatalf("save transcribe: %v", err)
			}

			origNew := newOpenAIClient
			origResp := openAIResponses
			origTrans := openAITranscribe
			origHTTP := httpGetFunc
			openAICalled := false
			newOpenAIClient = func() *openai.Client { return &openai.Client{} }
			openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
				openAICalled = true
				return "should not happen", nil
			}
			openAITranscribe = func(ctx context.Context, client *openai.Client, r io.Reader) (string, error) {
				if tc.whisperErr != nil {
					return "", tc.whisperErr
				}
				return "ok", nil
			}
			httpGetFunc = func(ctx context.Context, url string) (*http.Response, error) {
				if tc.httpResp != nil {
					return tc.httpResp()
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("a"))}, nil
			}
			defer func() {
				newOpenAIClient = origNew
				openAIResponses = origResp
				openAITranscribe = origTrans
				httpGetFunc = origHTTP
			}()

			b := &testBot{}
			if tc.getFileErr != nil {
				b.getFile = func(ctx context.Context, params *tg.GetFileParams) (*models.File, error) {
					return nil, tc.getFileErr
				}
			}
			upd := &models.Update{Message: &models.Message{
				ID:    7,
				Voice: &models.Voice{FileID: "v1"},
				Chat:  models.Chat{ID: 1},
				From:  &models.User{ID: 1},
			}}
			HandleUpdate(context.Background(), b, upd)
			if openAICalled {
				t.Fatal("openAIResponses should not be called on audio-only failure")
			}
			if len(b.sent) != 1 || !strings.Contains(b.sent[0], tc.wantReasonIn) {
				t.Fatalf("expected direct failure message containing %q, got %v", tc.wantReasonIn, b.sent)
			}
		})

		t.Run(tc.name+"/audio_with_text_prepends_notice_and_saves_history", func(t *testing.T) {
			initStore2(t)
			chatGPTKey = "x"
			if err := storage.SaveProject("demo"); err != nil {
				t.Fatalf("save project: %v", err)
			}
			if err := storage.MapTopic(1, 0, "demo"); err != nil {
				t.Fatalf("map topic: %v", err)
			}
			if err := storage.SaveProjectTranscribe("demo", "on"); err != nil {
				t.Fatalf("save transcribe: %v", err)
			}
			if err := storage.SaveHistoryLimit("demo", 10); err != nil {
				t.Fatalf("save history limit: %v", err)
			}

			origNew := newOpenAIClient
			origResp := openAIResponses
			origTrans := openAITranscribe
			origHTTP := httpGetFunc
			openAICalled := false
			newOpenAIClient = func() *openai.Client { return &openai.Client{} }
			openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
				openAICalled = true
				return "gpt answer", nil
			}
			openAITranscribe = func(ctx context.Context, client *openai.Client, r io.Reader) (string, error) {
				if tc.whisperErr != nil {
					return "", tc.whisperErr
				}
				return "ok", nil
			}
			httpGetFunc = func(ctx context.Context, url string) (*http.Response, error) {
				if tc.httpResp != nil {
					return tc.httpResp()
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("a"))}, nil
			}
			defer func() {
				newOpenAIClient = origNew
				openAIResponses = origResp
				openAITranscribe = origTrans
				httpGetFunc = origHTTP
			}()

			b := &testBot{}
			if tc.getFileErr != nil {
				b.getFile = func(ctx context.Context, params *tg.GetFileParams) (*models.File, error) {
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
			HandleUpdate(context.Background(), b, upd)
			if !openAICalled {
				t.Fatal("openAIResponses should be called when caption text is present")
			}
			if len(b.edits) != 1 || !strings.Contains(b.edits[0].Text, tc.wantReasonIn) || !strings.HasSuffix(b.edits[0].Text, "gpt answer") {
				t.Fatalf("expected prefixed reply containing %q and answer, got %v", tc.wantReasonIn, b.edits)
			}
			hist, err := storage.LoadProjectHistory("demo")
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
	logging.Init()
	initStore2(t)
	chatGPTKey = "x"
	if err := storage.SaveProject("demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := storage.MapTopic(1, 0, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}

	t.Run("success", func(t *testing.T) {
		var paramsCapture responses.ResponseNewParams
		origNew := newOpenAIClient
		origResp := openAIResponses
		newOpenAIClient = func() *openai.Client { return &openai.Client{} }
		openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
			paramsCapture = params
			return "ok", nil
		}
		defer func() { newOpenAIClient = origNew; openAIResponses = origResp }()

		b := &testBot{}
		upd := &models.Update{Message: &models.Message{
			Photo: []models.PhotoSize{{FileID: "p1"}},
			Chat:  models.Chat{ID: 1},
			From:  &models.User{ID: 1},
		}}
		HandleUpdate(context.Background(), b, upd)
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
		var paramsCapture responses.ResponseNewParams
		origNew := newOpenAIClient
		origResp := openAIResponses
		newOpenAIClient = func() *openai.Client { return &openai.Client{} }
		openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
			paramsCapture = params
			return "ok", nil
		}
		defer func() { newOpenAIClient = origNew; openAIResponses = origResp }()

		b := &testBot{
			getFile: func(ctx context.Context, params *tg.GetFileParams) (*models.File, error) {
				return nil, io.EOF
			},
		}
		upd := &models.Update{Message: &models.Message{
			Photo: []models.PhotoSize{{FileID: "p1"}},
			Chat:  models.Chat{ID: 1},
			From:  &models.User{ID: 1},
		}}
		HandleUpdate(context.Background(), b, upd)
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
	logging.Init()
	initStore2(t)
	chatGPTKey = "x"
	if err := storage.SaveProject("demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := storage.MapTopic(1, 0, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}
	if err := storage.SaveHistoryLimit("demo", 10); err != nil {
		t.Fatalf("save history limit: %v", err)
	}
	if err := storage.SaveProjectTranscribe("demo", "on"); err != nil {
		t.Fatalf("save transcribe: %v", err)
	}

	origNew := newOpenAIClient
	origResp := openAIResponses
	origTrans := openAITranscribe
	origHTTP := httpGetFunc
	newOpenAIClient = func() *openai.Client { return &openai.Client{} }
	openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
		return "reply", nil
	}
	openAITranscribe = func(ctx context.Context, client *openai.Client, r io.Reader) (string, error) {
		return "voice text", nil
	}
	httpGetFunc = func(ctx context.Context, url string) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader("audio")),
		}, nil
	}
	defer func() {
		newOpenAIClient = origNew
		openAIResponses = origResp
		openAITranscribe = origTrans
		httpGetFunc = origHTTP
	}()

	upd := &models.Update{Message: &models.Message{
		Text:  "hi",
		Voice: &models.Voice{FileID: "v"},
		Photo: []models.PhotoSize{{FileID: "p"}},
		Chat:  models.Chat{ID: 1},
		From:  &models.User{ID: 1},
	}}
	HandleUpdate(context.Background(), &testBot{}, upd)
	hist, err := storage.LoadProjectHistory("demo")
	if err != nil {
		t.Fatalf("load history: %v", err)
	}
	if len(hist) != 4 {
		t.Fatalf("expected 4 history messages, got %d", len(hist))
	}
}

func TestHandleUpdate_HistoryTrim(t *testing.T) {
	logging.Init()
	initStore2(t)
	chatGPTKey = "x"
	if err := storage.SaveProject("demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := storage.MapTopic(1, 0, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}
	if err := storage.SaveHistoryLimit("demo", 3); err != nil {
		t.Fatalf("save history limit: %v", err)
	}

	origNew := newOpenAIClient
	origResp := openAIResponses
	newOpenAIClient = func() *openai.Client { return &openai.Client{} }
	count := 0
	openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
		count++
		return "r" + strconv.Itoa(count), nil
	}
	defer func() { newOpenAIClient = origNew; openAIResponses = origResp }()

	b := &testBot{}
	upd1 := &models.Update{Message: &models.Message{Text: "first", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
	HandleUpdate(context.Background(), b, upd1)
	upd2 := &models.Update{Message: &models.Message{Text: "second", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
	HandleUpdate(context.Background(), b, upd2)
	hist, err := storage.LoadProjectHistory("demo")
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
	logging.Init()
	initStore2(t)
	chatGPTKey = "x"
	if err := storage.SaveProject("demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := storage.MapTopic(1, 0, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}

	origNew := newOpenAIClient
	origResp := openAIResponses
	origTicker := newTicker
	newOpenAIClient = func() *openai.Client { return &openai.Client{} }
	openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
		time.Sleep(5 * time.Millisecond)
		return "final reply", nil
	}
	newTicker = func(d time.Duration) *time.Ticker { return time.NewTicker(1 * time.Millisecond) }
	defer func() { newOpenAIClient = origNew; openAIResponses = origResp; newTicker = origTicker }()

	upd := &models.Update{Message: &models.Message{ID: 10, Text: "hi", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
	b := &testBot{}
	HandleUpdate(context.Background(), b, upd)

	if len(b.sent) == 0 || b.sent[0] != "Sending to ChatGPT..." {
		t.Fatalf("progress message not sent: %v", b.sent)
	}
	if len(b.edits) < 2 {
		t.Fatalf("expected at least 2 edits, got %d", len(b.edits))
	}
	if !strings.HasPrefix(b.edits[0].Text, "Waiting") {
		t.Fatalf("first edit = %q, want waiting message", b.edits[0].Text)
	}
	if got := b.edits[len(b.edits)-1].Text; got != "final reply" {
		t.Fatalf("final edit = %q, want %q", got, "final reply")
	}
	wantID := upd.Message.ID + 1
	for i, e := range b.edits {
		if e.MessageID != wantID {
			t.Fatalf("edit %d used id %d want %d", i, e.MessageID, wantID)
		}
	}
}

func TestChatGPTRequest_ProgressSendFailureNoPanic(t *testing.T) {
	logging.Init()

	t.Run("success multi-chunk fallback", func(t *testing.T) {
		initStore2(t)
		chatGPTKey = "x"
		if err := storage.SaveProject("demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		if err := storage.MapTopic(1, 0, "demo"); err != nil {
			t.Fatalf("map topic: %v", err)
		}

		longReply := strings.Repeat("x", 4500)
		origNew := newOpenAIClient
		origResp := openAIResponses
		origTicker := newTicker
		newOpenAIClient = func() *openai.Client { return &openai.Client{} }
		openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
			time.Sleep(5 * time.Millisecond)
			return longReply, nil
		}
		newTicker = func(d time.Duration) *time.Ticker { return time.NewTicker(1 * time.Millisecond) }
		defer func() { newOpenAIClient = origNew; openAIResponses = origResp; newTicker = origTicker }()

		callNum := 0
		b := &testBot{}
		b.send = func(ctx context.Context, params *tg.SendMessageParams) (*models.Message, error) {
			callNum++
			if callNum == 1 {
				return nil, errors.New("telegram temporary failure")
			}
			return &models.Message{ID: 100 + callNum}, nil
		}

		upd := &models.Update{Message: &models.Message{ID: 10, Text: "hi", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		HandleUpdate(context.Background(), b, upd)

		if len(b.edits) != 0 {
			t.Fatalf("expected zero edits when progressMsg failed, got %d", len(b.edits))
		}
		if len(b.sent) != 3 || b.sent[1] != longReply[:4000] || b.sent[2] != longReply[4000:] {
			t.Fatalf("expected fallback SendMessage chunks, got len=%d", len(b.sent))
		}
	})

	t.Run("error fallback", func(t *testing.T) {
		initStore2(t)
		chatGPTKey = "x"
		if err := storage.SaveProject("demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		if err := storage.MapTopic(1, 0, "demo"); err != nil {
			t.Fatalf("map topic: %v", err)
		}

		origNew := newOpenAIClient
		origResp := openAIResponses
		origTicker := newTicker
		newOpenAIClient = func() *openai.Client { return &openai.Client{} }
		openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
			return "", errors.New("upstream error")
		}
		newTicker = func(d time.Duration) *time.Ticker { return time.NewTicker(time.Hour) }
		defer func() { newOpenAIClient = origNew; openAIResponses = origResp; newTicker = origTicker }()

		callNum := 0
		b := &testBot{}
		b.send = func(ctx context.Context, params *tg.SendMessageParams) (*models.Message, error) {
			callNum++
			if callNum == 1 {
				return nil, errors.New("telegram temporary failure")
			}
			return &models.Message{ID: 200}, nil
		}

		upd := &models.Update{Message: &models.Message{ID: 10, Text: "hi", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		HandleUpdate(context.Background(), b, upd)

		if len(b.edits) != 0 {
			t.Fatalf("expected zero edits when progressMsg failed, got %d", len(b.edits))
		}
		if len(b.sent) != 2 || b.sent[1] != "OpenAI error: upstream error" {
			t.Fatalf("expected fallback SendMessage error, got %v", b.sent)
		}
	})
}

func TestChatGPTRequest_ContextCancelledDuringWait(t *testing.T) {
	logging.Init()
	initStore2(t)
	chatGPTKey = "x"
	if err := storage.SaveProject("demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := storage.MapTopic(1, 0, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan struct{})
	origNew := newOpenAIClient
	origResp := openAIResponses
	origTicker := newTicker
	newOpenAIClient = func() *openai.Client { return &openai.Client{} }
	openAIResponses = func(reqCtx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
		close(started)
		<-reqCtx.Done()
		return "", reqCtx.Err()
	}
	newTicker = func(d time.Duration) *time.Ticker { return time.NewTicker(time.Hour) }
	defer func() { newOpenAIClient = origNew; openAIResponses = origResp; newTicker = origTicker }()

	done := make(chan struct{})
	go func() {
		defer close(done)
		upd := &models.Update{Message: &models.Message{ID: 10, Text: "hi", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		HandleUpdate(ctx, &testBot{}, upd)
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
	logging.Init()
	initStore2(t)
	chatGPTKey = "x"
	if err := storage.SaveProject("demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := storage.MapTopic(1, 0, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}
	if err := storage.SaveHistoryLimit("demo", 5); err != nil {
		t.Fatalf("save history limit: %v", err)
	}

	origNew := newOpenAIClient
	origResp := openAIResponses
	origTicker := newTicker
	newOpenAIClient = func() *openai.Client { return &openai.Client{} }
	openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
		return "", fmt.Errorf("boom")
	}
	newTicker = func(d time.Duration) *time.Ticker { return time.NewTicker(time.Hour) }
	defer func() { newOpenAIClient = origNew; openAIResponses = origResp; newTicker = origTicker }()

	upd := &models.Update{Message: &models.Message{ID: 5, Text: "hi", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
	b := &testBot{}
	HandleUpdate(context.Background(), b, upd)

	if len(b.sent) != 1 || b.sent[0] != "Sending to ChatGPT..." {
		t.Fatalf("sent messages: %v", b.sent)
	}
	if len(b.edits) != 1 || b.edits[0].Text != "OpenAI error: boom" {
		t.Fatalf("edits: %v", b.edits)
	}
	hist, err := storage.LoadProjectHistory("demo")
	if err != nil {
		t.Fatalf("load history: %v", err)
	}
	if len(hist) != 2 || hist[1].Content != "OpenAI error: boom" {
		t.Fatalf("history: %v", hist)
	}
}

func TestChatGPTRequest_WebSearchTool(t *testing.T) {
	logging.Init()
	initStore2(t)
	chatGPTKey = "x"
	if err := storage.SaveProject("demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := storage.MapTopic(1, 0, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}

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
			if err := storage.SaveProjectWebSearch("demo", tc.setting); err != nil {
				t.Fatalf("save web search: %v", err)
			}
			origNew := newOpenAIClient
			origResp := openAIResponses
			newOpenAIClient = func() *openai.Client { return &openai.Client{} }
			var paramsCap responses.ResponseNewParams
			openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
				paramsCap = params
				return "ok", nil
			}
			defer func() { newOpenAIClient = origNew; openAIResponses = origResp }()

			upd := &models.Update{Message: &models.Message{ID: 1, Text: "hi", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
			HandleUpdate(context.Background(), &testBot{}, upd)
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
	logging.Init()
	initStore2(t)
	if err := storage.SaveProject("demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := storage.MapTopic(1, 0, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}
	if err := storage.SaveProjectWebSearch("demo", "high"); err != nil {
		t.Fatalf("save web search: %v", err)
	}

	origKey := chatGPTKey
	origUsers := allowedUsers
	origAllowAll := allowAllUsers
	origCity := webSearchCity
	origCountry := webSearchCountry
	origTZ := webSearchTimezone
	t.Cleanup(func() {
		chatGPTKey = origKey
		allowedUsers = origUsers
		allowAllUsers = origAllowAll
		webSearchCity = origCity
		webSearchCountry = origCountry
		webSearchTimezone = origTZ
	})

	runCapture := func(t *testing.T) responses.WebSearchToolParam {
		t.Helper()
		origNew := newOpenAIClient
		origResp := openAIResponses
		newOpenAIClient = func() *openai.Client { return &openai.Client{} }
		var toolCap responses.WebSearchToolParam
		openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
			if len(params.Tools) != 1 || params.Tools[0].OfWebSearchPreview == nil {
				t.Fatalf("expected web search tool, got %+v", params.Tools)
			}
			toolCap = *params.Tools[0].OfWebSearchPreview
			return "ok", nil
		}
		defer func() { newOpenAIClient = origNew; openAIResponses = origResp }()

		upd := &models.Update{Message: &models.Message{ID: 1, Text: "hi", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		HandleUpdate(context.Background(), &testBot{}, upd)
		return toolCap
	}

	t.Run("omitted when unset", func(t *testing.T) {
		t.Setenv("TBOT_CHATGPT_KEY", "sk-test")
		t.Setenv("TBOT_ALLOWED_USER_IDS", "")
		t.Setenv("TBOT_ALLOW_ALL_USERS", "true")
		t.Setenv("TBOT_WEBSEARCH_CITY", "")
		t.Setenv("TBOT_WEBSEARCH_COUNTRY", "")
		t.Setenv("TBOT_WEBSEARCH_TIMEZONE", "")
		if err := Init(); err != nil {
			t.Fatalf("Init: %v", err)
		}

		tool := runCapture(t)
		raw, err := json.Marshal(tool)
		if err != nil {
			t.Fatalf("marshal tool: %v", err)
		}
		if strings.Contains(string(raw), "user_location") {
			t.Fatalf("expected user_location to be omitted when unset, got %s", string(raw))
		}
	})

	t.Run("included when configured", func(t *testing.T) {
		t.Setenv("TBOT_CHATGPT_KEY", "sk-test")
		t.Setenv("TBOT_ALLOWED_USER_IDS", "")
		t.Setenv("TBOT_ALLOW_ALL_USERS", "true")
		t.Setenv("TBOT_WEBSEARCH_CITY", "Oulu")
		t.Setenv("TBOT_WEBSEARCH_COUNTRY", "FI")
		t.Setenv("TBOT_WEBSEARCH_TIMEZONE", "Europe/Helsinki")
		if err := Init(); err != nil {
			t.Fatalf("Init: %v", err)
		}

		tool := runCapture(t)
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
	logging.Init()
	initStore2(t)
	chatGPTKey = "x"
	if err := storage.SaveProject("demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := storage.MapTopic(1, 0, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}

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
			if err := storage.SaveProjectReasoning("demo", tc.effort); err != nil {
				t.Fatalf("save reasoning: %v", err)
			}
			origNew := newOpenAIClient
			origResp := openAIResponses
			newOpenAIClient = func() *openai.Client { return &openai.Client{} }
			var paramsCap responses.ResponseNewParams
			openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
				paramsCap = params
				return "ok", nil
			}
			defer func() { newOpenAIClient = origNew; openAIResponses = origResp }()

			upd := &models.Update{Message: &models.Message{ID: 2, Text: "hi", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
			HandleUpdate(context.Background(), &testBot{}, upd)
			if paramsCap.Reasoning.Effort != tc.want {
				t.Fatalf("effort = %v, want %v", paramsCap.Reasoning.Effort, tc.want)
			}
		})
	}
}

func TestResponseHandling_LongMessageSplit(t *testing.T) {
	logging.Init()
	initStore2(t)
	chatGPTKey = "x"
	if err := storage.SaveProject("demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := storage.MapTopic(1, 0, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}
	if err := storage.SaveHistoryLimit("demo", 5); err != nil {
		t.Fatalf("save history: %v", err)
	}

	longReply := strings.Repeat("a", 9001)

	origNew := newOpenAIClient
	origResp := openAIResponses
	origTicker := newTicker
	newOpenAIClient = func() *openai.Client { return &openai.Client{} }
	openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
		return longReply, nil
	}
	newTicker = func(d time.Duration) *time.Ticker { return time.NewTicker(time.Hour) }
	defer func() { newOpenAIClient = origNew; openAIResponses = origResp; newTicker = origTicker }()

	upd := &models.Update{Message: &models.Message{ID: 3, Text: "hi", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
	b := &testBot{}
	HandleUpdate(context.Background(), b, upd)

	if len(b.sent) != 3 {
		t.Fatalf("sent = %v", b.sent)
	}
	if b.sent[0] != "Sending to ChatGPT..." {
		t.Fatalf("first sent = %q", b.sent[0])
	}
	if len(b.edits) != 1 || b.edits[0].Text != longReply[:4000] {
		t.Fatalf("edits = %v", b.edits)
	}
	if b.sent[1] != longReply[4000:8000] || b.sent[2] != longReply[8000:] {
		t.Fatalf("chunk send mismatch")
	}
	if b.sentParams[1].ReplyParameters == nil || b.sentParams[1].ReplyParameters.MessageID != b.edits[0].MessageID {
		t.Fatalf("second chunk reply id = %v", b.sentParams[1].ReplyParameters)
	}
	if b.sentParams[2].ReplyParameters == nil || b.sentParams[2].ReplyParameters.MessageID != b.edits[0].MessageID+1 {
		t.Fatalf("third chunk reply id = %v", b.sentParams[2].ReplyParameters)
	}
	hist, err := storage.LoadProjectHistory("demo")
	if err != nil {
		t.Fatalf("load history: %v", err)
	}
	if len(hist) != 2 || hist[1].Content != longReply {
		t.Fatalf("history: %v", hist)
	}
}

func TestHandleUpdate_FIFOQueueSameThread(t *testing.T) {
	logging.Init()
	initStore2(t)
	chatGPTKey = "x"
	if err := storage.SaveProject("demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := storage.MapTopic(10, 5, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}
	if err := storage.SaveHistoryLimit("demo", 10); err != nil {
		t.Fatalf("save history limit: %v", err)
	}

	req1InOpenAI := make(chan struct{})
	releaseReq1 := make(chan struct{})
	var req2InputCount int
	var req2SawReq1Reply bool
	var mu sync.Mutex
	callIdx := 0

	origNew := newOpenAIClient
	origResp := openAIResponses
	origTicker := newTicker
	newOpenAIClient = func() *openai.Client { return &openai.Client{} }
	openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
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
	newTicker = func(d time.Duration) *time.Ticker { return time.NewTicker(time.Hour) }
	defer func() { newOpenAIClient = origNew; openAIResponses = origResp; newTicker = origTicker }()

	b := &testBot{}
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
		HandleUpdate(context.Background(), b, upd1)
	}()

	// Wait until request #1 is actively inside OpenAI before starting request #2.
	<-req1InOpenAI

	wg.Add(1)
	go func() {
		defer wg.Done()
		HandleUpdate(context.Background(), b, upd2)
	}()

	// Give request #2 time to block on the per-thread queue, then verify only 1 progress banner was sent.
	time.Sleep(25 * time.Millisecond)
	if evs := b.snapshotEvents(); len(evs) != 1 || evs[0] != "send:Sending to ChatGPT..." {
		t.Fatalf("request #2 should wait before sending progress banner; got events: %v", evs)
	}

	close(releaseReq1)
	wg.Wait()

	evs := b.snapshotEvents()
	// Expected exact sequence:
	// 0: send:Sending to ChatGPT... (req 1)
	// 1: edit:<chunk 1 of req 1>
	// 2: send:<chunk 2 of req 1>
	// 3: send:Sending to ChatGPT... (req 2)
	// 4: edit:reply-two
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
	logging.Init()
	initStore2(t)
	chatGPTKey = "x"
	if err := storage.SaveProject("p1"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := storage.SaveProject("p2"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := storage.MapTopic(10, 1, "p1"); err != nil {
		t.Fatalf("map topic: %v", err)
	}
	if err := storage.MapTopic(10, 2, "p2"); err != nil {
		t.Fatalf("map topic: %v", err)
	}

	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	origNew := newOpenAIClient
	origResp := openAIResponses
	origTicker := newTicker
	newOpenAIClient = func() *openai.Client { return &openai.Client{} }
	openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
		entered <- struct{}{}
		<-release
		return "ok", nil
	}
	newTicker = func(d time.Duration) *time.Ticker { return time.NewTicker(time.Hour) }
	defer func() { newOpenAIClient = origNew; openAIResponses = origResp; newTicker = origTicker }()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		HandleUpdate(context.Background(), &testBot{}, &models.Update{Message: &models.Message{
			ID: 1, Text: "a", Chat: models.Chat{ID: 10}, MessageThreadID: 1, From: &models.User{ID: 1},
		}})
	}()
	go func() {
		defer wg.Done()
		HandleUpdate(context.Background(), &testBot{}, &models.Update{Message: &models.Message{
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
	logging.Init()
	initStore2(t)
	chatGPTKey = "x"
	if err := storage.SaveProject("demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := storage.MapTopic(10, 5, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}

	inOpenAI := make(chan struct{})
	release := make(chan struct{})
	origNew := newOpenAIClient
	origResp := openAIResponses
	origTicker := newTicker
	newOpenAIClient = func() *openai.Client { return &openai.Client{} }
	openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
		close(inOpenAI)
		<-release
		return "done", nil
	}
	newTicker = func(d time.Duration) *time.Ticker { return time.NewTicker(time.Hour) }
	defer func() { newOpenAIClient = origNew; openAIResponses = origResp; newTicker = origTicker }()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		HandleUpdate(context.Background(), &testBot{}, &models.Update{Message: &models.Message{
			ID: 1, Text: "slow", Chat: models.Chat{ID: 10}, MessageThreadID: 5, From: &models.User{ID: 1},
		}})
	}()
	<-inOpenAI

	cmdDone := make(chan struct{})
	cmdBot := &testBot{}
	go func() {
		defer close(cmdDone)
		HandleUpdate(context.Background(), cmdBot, &models.Update{Message: &models.Message{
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
	if len(cmdBot.sent) != 1 || cmdBot.sent[0] != "Projects: demo" {
		t.Fatalf("unexpected command response: %v", cmdBot.sent)
	}

	close(release)
	wg.Wait()
}

func TestHandleUpdate_QueuedRequestCancelledByContext(t *testing.T) {
	logging.Init()
	initStore2(t)
	chatGPTKey = "x"
	if err := storage.SaveProject("demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := storage.MapTopic(10, 5, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}

	req1Started := make(chan struct{})
	releaseReq1 := make(chan struct{})
	var mu sync.Mutex
	var processed []string

	origNew := newOpenAIClient
	origResp := openAIResponses
	origTicker := newTicker
	newOpenAIClient = func() *openai.Client { return &openai.Client{} }
	openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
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
	newTicker = func(d time.Duration) *time.Ticker { return time.NewTicker(time.Hour) }
	defer func() { newOpenAIClient = origNew; openAIResponses = origResp; newTicker = origTicker }()

	disp := NewDispatcher()
	ctx2, cancel2 := context.WithCancel(context.Background())

	disp.Dispatch(context.Background(), &testBot{}, &models.Update{Message: &models.Message{
		ID: 1, Text: "req1", Chat: models.Chat{ID: 10}, MessageThreadID: 5, From: &models.User{ID: 1},
	}})
	<-req1Started

	disp.Dispatch(ctx2, &testBot{}, &models.Update{Message: &models.Message{
		ID: 2, Text: "req2-cancelled", Chat: models.Chat{ID: 10}, MessageThreadID: 5, From: &models.User{ID: 2},
	}})
	disp.Dispatch(context.Background(), &testBot{}, &models.Update{Message: &models.Message{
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
	logging.Init()
	initStore2(t)
	chatGPTKey = "x"
	if err := storage.SaveProject("demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := storage.MapTopic(77, 9, "demo"); err != nil {
		t.Fatalf("map topic: %v", err)
	}

	var mu sync.Mutex
	var order []string
	origNew := newOpenAIClient
	origResp := openAIResponses
	origTicker := newTicker
	newOpenAIClient = func() *openai.Client { return &openai.Client{} }
	openAIResponses = func(ctx context.Context, client *openai.Client, params responses.ResponseNewParams) (string, error) {
		txt := params.Input.OfInputItemList[len(params.Input.OfInputItemList)-1].OfMessage.Content.OfInputItemContentList[0].OfInputText.Text
		time.Sleep(2 * time.Millisecond)
		mu.Lock()
		order = append(order, txt)
		mu.Unlock()
		return "ok:" + txt, nil
	}
	newTicker = func(d time.Duration) *time.Ticker { return time.NewTicker(time.Hour) }
	defer func() { newOpenAIClient = origNew; openAIResponses = origResp; newTicker = origTicker }()

	disp := NewDispatcher()
	b := &testBot{}
	for i := 1; i <= 5; i++ {
		disp.Dispatch(context.Background(), b, &models.Update{Message: &models.Message{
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
