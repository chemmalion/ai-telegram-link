package handler

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	tg "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	openai "github.com/openai/openai-go/v2"

	"telegram-chatgpt-bot/internal/logging"
	"telegram-chatgpt-bot/internal/storage"
)

func allowAllForTest(t *testing.T) {
	t.Helper()
	origUsers := allowedUsers
	origAllowAll := allowAllUsers
	allowedUsers = nil
	allowAllUsers = true
	t.Cleanup(func() {
		allowedUsers = origUsers
		allowAllUsers = origAllowAll
	})
}

func resetPendingForTest(t *testing.T) {
	t.Helper()
	clear := func() {
		pendingMu.Lock()
		pendingActions = map[pendingKey]pendingAction{}
		pendingMu.Unlock()
	}
	clear()
	t.Cleanup(clear)
}

func peekPending(key pendingKey) (pendingAction, bool) {
	pendingMu.Lock()
	defer pendingMu.Unlock()
	act, ok := pendingActions[key]
	return act, ok
}

func setBotUsernameForTest(t *testing.T, name string) {
	t.Helper()
	orig := getBotUsername()
	SetBotUsername(name)
	t.Cleanup(func() { SetBotUsername(orig) })
}

func TestSplitMessage(t *testing.T) {
	parts := splitMessage("abcdef", 2)
	expected := []string{"ab", "cd", "ef"}
	if !reflect.DeepEqual(parts, expected) {
		t.Fatalf("splitMessage got %v want %v", parts, expected)
	}
}

func TestParseCommand(t *testing.T) {
	msg := &models.Message{
		Text: "/newproject proj",
		Entities: []models.MessageEntity{{
			Type:   models.MessageEntityTypeBotCommand,
			Offset: 0,
			Length: len("/newproject"),
		}},
	}
	cmd, args, ok := parseCommand(msg)
	if !ok || cmd != "newproject" || args != "proj" {
		t.Fatalf("parseCommand = %q %q %v", cmd, args, ok)
	}
}

func TestParseCommand_OffsetNotZero(t *testing.T) {
	msg := &models.Message{
		Text: "/cmd",
		Entities: []models.MessageEntity{{
			Type:   models.MessageEntityTypeBotCommand,
			Offset: 1,
			Length: len("/cmd"),
		}},
	}
	_, _, ok := parseCommand(msg)
	if ok {
		t.Fatal("parseCommand should fail when command not at offset 0")
	}
}

func TestParseCommand_UTF16AndGroupSyntax(t *testing.T) {
	cases := []struct {
		name        string
		botUsername string
		msg         *models.Message
		wantCmd     string
		wantArgs    string
		wantOK      bool
	}{
		{
			name:        "native command with matching bot suffix",
			botUsername: "chem_ai_bot",
			msg: &models.Message{
				Text: "/settopic@chem_ai_bot demo",
				Entities: []models.MessageEntity{{
					Type:   models.MessageEntityTypeBotCommand,
					Offset: 0,
					Length: len("/settopic@chem_ai_bot"),
				}},
			},
			wantCmd:  "settopic",
			wantArgs: "demo",
			wantOK:   true,
		},
		{
			name:        "native command case-insensitive bot suffix",
			botUsername: "chem_ai_bot",
			msg: &models.Message{
				Text: "/SetTopic@CHEM_AI_BOT demo",
				Entities: []models.MessageEntity{{
					Type:   models.MessageEntityTypeBotCommand,
					Offset: 0,
					Length: len("/SetTopic@CHEM_AI_BOT"),
				}},
			},
			wantCmd:  "settopic",
			wantArgs: "demo",
			wantOK:   true,
		},
		{
			name:        "native command addressed to other bot ignored",
			botUsername: "chem_ai_bot",
			msg: &models.Message{
				Text: "/settopic@other_bot demo",
				Entities: []models.MessageEntity{{
					Type:   models.MessageEntityTypeBotCommand,
					Offset: 0,
					Length: len("/settopic@other_bot"),
				}},
			},
			wantOK: false,
		},
		{
			name:        "native command strips suffix when bot username unset",
			botUsername: "",
			msg: &models.Message{
				Text: "/settopic@any_bot demo",
				Entities: []models.MessageEntity{{
					Type:   models.MessageEntityTypeBotCommand,
					Offset: 0,
					Length: len("/settopic@any_bot"),
				}},
			},
			wantCmd:  "settopic",
			wantArgs: "demo",
			wantOK:   true,
		},
		{
			name:        "leading mention prefix matches bot username",
			botUsername: "chem_ai_bot",
			msg: &models.Message{
				Text: "@chem_ai_bot /settopic demo",
				Entities: []models.MessageEntity{
					{Type: models.MessageEntityTypeMention, Offset: 0, Length: len("@chem_ai_bot")},
					{Type: models.MessageEntityTypeBotCommand, Offset: len("@chem_ai_bot "), Length: len("/settopic")},
				},
			},
			wantCmd:  "settopic",
			wantArgs: "demo",
			wantOK:   true,
		},
		{
			name:        "leading mention with extra spaces and bot suffix",
			botUsername: "chem_ai_bot",
			msg: &models.Message{
				Text: "@CHEM_AI_BOT   /settopic@chem_ai_bot demo",
				Entities: []models.MessageEntity{
					{Type: models.MessageEntityTypeMention, Offset: 0, Length: len("@CHEM_AI_BOT")},
					{Type: models.MessageEntityTypeBotCommand, Offset: len("@CHEM_AI_BOT   "), Length: len("/settopic@chem_ai_bot")},
				},
			},
			wantCmd:  "settopic",
			wantArgs: "demo",
			wantOK:   true,
		},
		{
			name:        "leading mention for other bot ignored",
			botUsername: "chem_ai_bot",
			msg: &models.Message{
				Text: "@other_bot /settopic demo",
				Entities: []models.MessageEntity{
					{Type: models.MessageEntityTypeMention, Offset: 0, Length: len("@other_bot")},
					{Type: models.MessageEntityTypeBotCommand, Offset: len("@other_bot "), Length: len("/settopic")},
				},
			},
			wantOK: false,
		},
		{
			name:        "leading mention with command targeting other bot ignored",
			botUsername: "chem_ai_bot",
			msg: &models.Message{
				Text: "@chem_ai_bot /settopic@other_bot demo",
				Entities: []models.MessageEntity{
					{Type: models.MessageEntityTypeMention, Offset: 0, Length: len("@chem_ai_bot")},
					{Type: models.MessageEntityTypeBotCommand, Offset: len("@chem_ai_bot "), Length: len("/settopic@other_bot")},
				},
			},
			wantOK: false,
		},
		{
			name:        "leading mention with non-whitespace gap ignored",
			botUsername: "chem_ai_bot",
			msg: &models.Message{
				Text: "@chem_ai_bot hi /settopic demo",
				Entities: []models.MessageEntity{
					{Type: models.MessageEntityTypeMention, Offset: 0, Length: len("@chem_ai_bot")},
					{Type: models.MessageEntityTypeBotCommand, Offset: len("@chem_ai_bot hi "), Length: len("/settopic")},
				},
			},
			wantOK: false,
		},
		{
			name:        "leading mention ignored when bot username unset",
			botUsername: "",
			msg: &models.Message{
				Text: "@chem_ai_bot /settopic demo",
				Entities: []models.MessageEntity{
					{Type: models.MessageEntityTypeMention, Offset: 0, Length: len("@chem_ai_bot")},
					{Type: models.MessageEntityTypeBotCommand, Offset: len("@chem_ai_bot "), Length: len("/settopic")},
				},
			},
			wantOK: false,
		},
		{
			name:        "non-ASCII and emoji args preserved",
			botUsername: "chem_ai_bot",
			msg: &models.Message{
				Text: "/newproject 🚀 проект",
				Entities: []models.MessageEntity{{
					Type:   models.MessageEntityTypeBotCommand,
					Offset: 0,
					Length: len("/newproject"),
				}},
			},
			wantCmd:  "newproject",
			wantArgs: "🚀 проект",
			wantOK:   true,
		},
		{
			name:        "out of bounds entity length does not panic",
			botUsername: "chem_ai_bot",
			msg: &models.Message{
				Text: "/cmd",
				Entities: []models.MessageEntity{{
					Type:   models.MessageEntityTypeBotCommand,
					Offset: 0,
					Length: 99,
				}},
			},
			wantOK: false,
		},
		{
			name:        "mid-surrogate UTF-16 length does not panic",
			botUsername: "chem_ai_bot",
			msg: &models.Message{
				Text: "😀/cmd",
				Entities: []models.MessageEntity{{
					Type:   models.MessageEntityTypeBotCommand,
					Offset: 0,
					Length: 1,
				}},
			},
			wantOK: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setBotUsernameForTest(t, tc.botUsername)
			cmd, args, ok := parseCommand(tc.msg)
			if ok != tc.wantOK || cmd != tc.wantCmd || args != tc.wantArgs {
				t.Fatalf("parseCommand() = (%q, %q, %v), want (%q, %q, %v)", cmd, args, ok, tc.wantCmd, tc.wantArgs, tc.wantOK)
			}
		})
	}
}

func TestSplitMessage_EmptyAndRunes(t *testing.T) {
	if parts := splitMessage("", 10); parts != nil {
		t.Fatalf("expected nil for empty input, got %v", parts)
	}
	parts := splitMessage("αβγ", 2)
	expected := []string{"αβ", "γ"}
	if !reflect.DeepEqual(parts, expected) {
		t.Fatalf("rune split got %v want %v", parts, expected)
	}
}

func TestReasoningEffortToConst(t *testing.T) {
	cases := []struct {
		in   string
		want openai.ReasoningEffort
	}{
		{"minimal", openai.ReasoningEffortMinimal},
		{"low", openai.ReasoningEffortLow},
		{"high", openai.ReasoningEffortHigh},
		{"other", openai.ReasoningEffortMedium},
	}
	for _, tc := range cases {
		if got := reasoningEffortToConst(tc.in); got != tc.want {
			t.Fatalf("reasoningEffortToConst(%q) = %v want %v", tc.in, got, tc.want)
		}
	}
}

func TestInit_AuthValidation(t *testing.T) {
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

	cases := []struct {
		name         string
		key          string
		allowedIDs   string
		allowAll     string
		city         string
		country      string
		tz           string
		wantErr      string
		wantAllowAll bool
		wantIDs      []int64
	}{
		{
			name:    "missing chatgpt key",
			key:     "",
			wantErr: "TBOT_CHATGPT_KEY",
		},
		{
			name:       "empty allowed users fails closed",
			key:        "sk-test",
			allowedIDs: "",
			allowAll:   "",
			wantErr:    "TBOT_ALLOWED_USER_IDS",
		},
		{
			name:       "absent placeholder rejected",
			key:        "sk-test",
			allowedIDs: "--ABSENT--",
			wantErr:    "invalid user id",
		},
		{
			name:       "mixed valid and invalid ids rejected",
			key:        "sk-test",
			allowedIDs: "123,abc",
			wantErr:    "invalid user id",
		},
		{
			name:       "empty comma segment rejected",
			key:        "sk-test",
			allowedIDs: "123,,456",
			wantErr:    "empty entry",
		},
		{
			name:       "zero user id rejected",
			key:        "sk-test",
			allowedIDs: "0",
			wantErr:    "invalid user id",
		},
		{
			name:       "negative user id rejected",
			key:        "sk-test",
			allowedIDs: "-5",
			wantErr:    "invalid user id",
		},
		{
			name:       "invalid allow all value rejected",
			key:        "sk-test",
			allowedIDs: "",
			allowAll:   "yes",
			wantErr:    "TBOT_ALLOW_ALL_USERS",
		},
		{
			name:       "both allow all and allowed ids rejected",
			key:        "sk-test",
			allowedIDs: "123",
			allowAll:   "true",
			wantErr:    "cannot be combined",
		},
		{
			name:       "valid multiple user ids and websearch location",
			key:        "sk-test",
			allowedIDs: "123, 456",
			city:       " Oulu ",
			country:    " FI ",
			tz:         " Europe/Helsinki ",
			wantIDs:    []int64{123, 456},
		},
		{
			name:         "valid explicit allow all users",
			key:          "sk-test",
			allowedIDs:   "",
			allowAll:     "true",
			wantAllowAll: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TBOT_CHATGPT_KEY", tc.key)
			t.Setenv("TBOT_ALLOWED_USER_IDS", tc.allowedIDs)
			t.Setenv("TBOT_ALLOW_ALL_USERS", tc.allowAll)
			t.Setenv("TBOT_WEBSEARCH_CITY", tc.city)
			t.Setenv("TBOT_WEBSEARCH_COUNTRY", tc.country)
			t.Setenv("TBOT_WEBSEARCH_TIMEZONE", tc.tz)

			err := Init()
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("Init() err = %v, want substring %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Init() unexpected error: %v", err)
			}
			if allowAllUsers != tc.wantAllowAll {
				t.Fatalf("allowAllUsers = %v, want %v", allowAllUsers, tc.wantAllowAll)
			}
			for _, id := range tc.wantIDs {
				if !allowedUsers[id] {
					t.Fatalf("expected user %d in allowedUsers", id)
				}
			}
			if tc.city != "" && (webSearchCity != "Oulu" || webSearchCountry != "FI" || webSearchTimezone != "Europe/Helsinki") {
				t.Fatalf("unexpected websearch config: %q %q %q", webSearchCity, webSearchCountry, webSearchTimezone)
			}
		})
	}
}

type fakeBot struct {
	mu   sync.Mutex
	sent []string
}

func (f *fakeBot) SendMessage(ctx context.Context, params *tg.SendMessageParams) (*models.Message, error) {
	f.mu.Lock()
	f.sent = append(f.sent, params.Text)
	f.mu.Unlock()
	return &models.Message{ID: 1}, nil
}

func (f *fakeBot) GetFile(ctx context.Context, params *tg.GetFileParams) (*models.File, error) {
	return &models.File{}, nil
}

func (f *fakeBot) FileDownloadLink(file *models.File) string { return "" }

func (f *fakeBot) EditMessageText(ctx context.Context, params *tg.EditMessageTextParams) (*models.Message, error) {
	return &models.Message{ID: params.MessageID}, nil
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

func initStore(t *testing.T) {
	t.Helper()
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

func TestHandleUpdate_IgnoresCallback(t *testing.T) {
	b := &fakeBot{}
	upd := &models.Update{CallbackQuery: &models.CallbackQuery{}, Message: &models.Message{Text: "hi"}}
	HandleUpdate(context.Background(), b, upd)
	if len(b.sent) != 0 {
		t.Fatalf("expected no messages, got %v", b.sent)
	}
}

func TestHandleUpdate_NoMessage(t *testing.T) {
	b := &fakeBot{}
	upd := &models.Update{}
	HandleUpdate(context.Background(), b, upd)
	if len(b.sent) != 0 {
		t.Fatalf("expected no messages, got %v", b.sent)
	}
}

func TestHandleUpdate_NilFromIgnored(t *testing.T) {
	logging.Init()
	for _, allowAll := range []bool{false, true} {
		name := "fail-closed"
		if allowAll {
			name = "allow-all"
		}
		t.Run(name, func(t *testing.T) {
			origUsers := allowedUsers
			origAllowAll := allowAllUsers
			allowedUsers = nil
			allowAllUsers = allowAll
			t.Cleanup(func() {
				allowedUsers = origUsers
				allowAllUsers = origAllowAll
			})

			b := &fakeBot{}
			upd := &models.Update{Message: &models.Message{
				Text: "channel post",
				Chat: models.Chat{ID: 1},
				From: nil,
			}}
			HandleUpdate(context.Background(), b, upd)
			if len(b.sent) != 0 {
				t.Fatalf("expected nil-sender message to be ignored, got %v", b.sent)
			}
		})
	}
}

func TestHandleUpdate_FailClosedByDefault(t *testing.T) {
	logging.Init()
	origUsers := allowedUsers
	origAllowAll := allowAllUsers
	allowedUsers = nil
	allowAllUsers = false
	t.Cleanup(func() {
		allowedUsers = origUsers
		allowAllUsers = origAllowAll
	})

	b := &fakeBot{}
	called := false
	orig := saveProject
	saveProject = func(name string) error { called = true; return nil }
	defer func() { saveProject = orig }()

	HandleUpdate(context.Background(), b, cmdUpdate("/newproject demo"))
	if called {
		t.Fatal("saveProject should not be called when auth is unconfigured")
	}
	if len(b.sent) != 1 || !strings.Contains(b.sent[0], "configured to work only") {
		t.Fatalf("unexpected messages: %v", b.sent)
	}
}

func TestHandleUpdate_AllowedUsers(t *testing.T) {
	logging.Init()
	origUsers := allowedUsers
	origAllowAll := allowAllUsers
	allowedUsers = map[int64]bool{1: true}
	allowAllUsers = false
	t.Cleanup(func() {
		allowedUsers = origUsers
		allowAllUsers = origAllowAll
	})

	t.Run("unauthorized", func(t *testing.T) {
		b := &fakeBot{}
		called := false
		orig := saveProject
		saveProject = func(name string) error { called = true; return nil }
		defer func() { saveProject = orig }()
		upd := &models.Update{Message: &models.Message{
			Text:     "/newproject demo",
			Entities: []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Offset: 0, Length: len("/newproject")}},
			Chat:     models.Chat{ID: 1},
			From:     &models.User{ID: 2},
		}}
		HandleUpdate(context.Background(), b, upd)
		if called {
			t.Fatal("saveProject should not be called")
		}
		if len(b.sent) != 1 || !strings.Contains(b.sent[0], "configured to work only") {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("authorized", func(t *testing.T) {
		b := &fakeBot{}
		called := false
		orig := saveProject
		saveProject = func(name string) error { called = true; return nil }
		defer func() { saveProject = orig }()
		upd := &models.Update{Message: &models.Message{
			Text:     "/newproject ok",
			Entities: []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Offset: 0, Length: len("/newproject")}},
			Chat:     models.Chat{ID: 1},
			From:     &models.User{ID: 1},
		}}
		HandleUpdate(context.Background(), b, upd)
		if !called {
			t.Fatal("saveProject should be called")
		}
		if len(b.sent) != 1 || b.sent[0] != "Project 'ok' registered." {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})
}

func TestHandleUpdateNewProject_MissingName(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	b := &fakeBot{}
	upd := &models.Update{Message: &models.Message{
		Text:     "/newproject",
		Entities: []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Offset: 0, Length: len("/newproject")}},
		Chat:     models.Chat{ID: 1},
		From:     &models.User{ID: 1},
	}}
	HandleUpdate(context.Background(), b, upd)
	if len(b.sent) != 1 || b.sent[0] != "Usage: /newproject <projectName>" {
		t.Fatalf("unexpected messages: %v", b.sent)
	}
}

func TestHandleUpdateNewProject_SaveError(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	b := &fakeBot{}
	orig := saveProject
	saveProject = func(name string) error { return fmt.Errorf("boom") }
	defer func() { saveProject = orig }()
	upd := &models.Update{Message: &models.Message{
		Text:     "/newproject demo",
		Entities: []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Offset: 0, Length: len("/newproject")}},
		Chat:     models.Chat{ID: 1},
		From:     &models.User{ID: 1},
	}}
	HandleUpdate(context.Background(), b, upd)
	if len(b.sent) != 1 || !strings.Contains(b.sent[0], "Save failed: boom") {
		t.Fatalf("unexpected messages: %v", b.sent)
	}
}

func TestHandleUpdateNewProject_Success(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	initStore(t)
	b := &fakeBot{}
	upd := &models.Update{Message: &models.Message{
		Text: "/newproject demo",
		Entities: []models.MessageEntity{{
			Type:   models.MessageEntityTypeBotCommand,
			Offset: 0,
			Length: len("/newproject"),
		}},
		Chat: models.Chat{ID: 1},
		From: &models.User{ID: 42},
	}}
	HandleUpdate(context.Background(), b, upd)
	if len(b.sent) != 1 || b.sent[0] != "Project 'demo' registered." {
		t.Fatalf("unexpected messages: %v", b.sent)
	}
	exists, err := storage.ProjectExists("demo")
	if err != nil || !exists {
		t.Fatalf("project not saved: %v %v", exists, err)
	}
}

func TestHandleUpdateSetTopic(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	t.Run("usage", func(t *testing.T) {
		b := &fakeBot{}
		upd := &models.Update{Message: &models.Message{
			Text:     "/settopic",
			Entities: []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Offset: 0, Length: len("/settopic")}},
			Chat:     models.Chat{ID: 1},
			From:     &models.User{ID: 1},
		}}
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Usage: /settopic <projectName>" {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		b := &fakeBot{}
		origPE := projectExists
		projectExists = func(name string) (bool, error) { return false, nil }
		defer func() { projectExists = origPE }()
		upd := &models.Update{Message: &models.Message{
			Text:     "/settopic demo",
			Entities: []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Offset: 0, Length: len("/settopic")}},
			Chat:     models.Chat{ID: 1},
			From:     &models.User{ID: 1},
		}}
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("map error", func(t *testing.T) {
		b := &fakeBot{}
		origPE := projectExists
		origMT := mapTopic
		projectExists = func(name string) (bool, error) { return true, nil }
		mapTopic = func(chatID int64, topicID int, project string) error { return fmt.Errorf("boom") }
		defer func() { projectExists = origPE; mapTopic = origMT }()
		upd := &models.Update{Message: &models.Message{
			Text:     "/settopic demo",
			Entities: []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Offset: 0, Length: len("/settopic")}},
			Chat:     models.Chat{ID: 1},
			From:     &models.User{ID: 1},
		}}
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || !strings.Contains(b.sent[0], "Failed to map topic: boom") {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		b := &fakeBot{}
		origPE := projectExists
		origMT := mapTopic
		projectExists = func(name string) (bool, error) { return true, nil }
		mapTopic = func(chatID int64, topicID int, project string) error { return nil }
		defer func() { projectExists = origPE; mapTopic = origMT }()
		upd := &models.Update{Message: &models.Message{
			Text:            "/settopic demo",
			Entities:        []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Offset: 0, Length: len("/settopic")}},
			Chat:            models.Chat{ID: 1},
			MessageThreadID: 2,
			From:            &models.User{ID: 1},
		}}
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Topic mapped to project 'demo'." {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})
}

func TestHandleUpdateUnsetTopic(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	t.Run("usage", func(t *testing.T) {
		b := &fakeBot{}
		upd := &models.Update{Message: &models.Message{
			Text:     "/unsettopic",
			Entities: []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Offset: 0, Length: len("/unsettopic")}},
			Chat:     models.Chat{ID: 1},
			From:     &models.User{ID: 1},
		}}
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Must be in a topic thread." {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("unmap error", func(t *testing.T) {
		b := &fakeBot{}
		orig := unmapTopic
		unmapTopic = func(chatID int64, topicID int) error { return fmt.Errorf("boom") }
		defer func() { unmapTopic = orig }()
		upd := &models.Update{Message: &models.Message{
			Text:            "/unsettopic",
			Entities:        []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Offset: 0, Length: len("/unsettopic")}},
			Chat:            models.Chat{ID: 1},
			MessageThreadID: 2,
			From:            &models.User{ID: 1},
		}}
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || !strings.Contains(b.sent[0], "Failed to unmap: boom") {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		b := &fakeBot{}
		orig := unmapTopic
		unmapTopic = func(chatID int64, topicID int) error { return nil }
		defer func() { unmapTopic = orig }()
		upd := &models.Update{Message: &models.Message{
			Text:            "/unsettopic",
			Entities:        []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Offset: 0, Length: len("/unsettopic")}},
			Chat:            models.Chat{ID: 1},
			MessageThreadID: 2,
			From:            &models.User{ID: 1},
		}}
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Topic unmapped." {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})
}

func TestHandleUpdateSetModel(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	t.Run("usage", func(t *testing.T) {
		b := &fakeBot{}
		upd := cmdUpdate("/setmodel")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Usage: /setmodel <projectName>" {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		initStore(t)
		b := &fakeBot{}
		upd := cmdUpdate("/setmodel demo")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		initStore(t)
		resetPendingForTest(t)
		if err := storage.SaveProject("demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		b := &fakeBot{}
		upd := cmdUpdate("/setmodel demo")
		HandleUpdate(context.Background(), b, upd)
		act, ok := peekPending(pendingKey{chatID: 1, topicID: 0, userID: 1})
		if !ok || act.kind != pendingKindModel || act.project != "demo" {
			t.Fatalf("pending model not set: %+v %v", act, ok)
		}
		if len(b.sent) != 1 || b.sent[0] != "Enter model name" {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})
}

func TestHandleUpdateSetRule(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	t.Run("usage", func(t *testing.T) {
		b := &fakeBot{}
		upd := cmdUpdate("/setrule")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Usage: /setrule <projectName>" {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		initStore(t)
		b := &fakeBot{}
		upd := cmdUpdate("/setrule demo")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		initStore(t)
		resetPendingForTest(t)
		if err := storage.SaveProject("demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		b := &fakeBot{}
		upd := cmdUpdate("/setrule demo")
		HandleUpdate(context.Background(), b, upd)
		act, ok := peekPending(pendingKey{chatID: 1, topicID: 0, userID: 1})
		if !ok || act.kind != pendingKindRule || act.project != "demo" {
			t.Fatalf("pending rule not set: %+v %v", act, ok)
		}
		if len(b.sent) != 1 || b.sent[0] != "Enter your custom instruction" {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})
}

func TestHandleUpdateShowRule(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	t.Run("usage", func(t *testing.T) {
		b := &fakeBot{}
		upd := cmdUpdate("/showrule")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Usage: /showrule <projectName>" {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("no rule", func(t *testing.T) {
		initStore(t)
		if err := storage.SaveProject("demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		b := &fakeBot{}
		upd := cmdUpdate("/showrule demo")
		HandleUpdate(context.Background(), b, upd)
		want := "No instruction set for project 'demo'."
		if len(b.sent) != 1 || b.sent[0] != want {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("rule present", func(t *testing.T) {
		initStore(t)
		if err := storage.SaveProject("demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		if err := storage.SaveProjectInstruction("demo", "be nice"); err != nil {
			t.Fatalf("save rule: %v", err)
		}
		b := &fakeBot{}
		upd := cmdUpdate("/showrule demo")
		HandleUpdate(context.Background(), b, upd)
		want := "Instruction for project 'demo':\nbe nice"
		if len(b.sent) != 1 || b.sent[0] != want {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})
}

func TestHandleUpdateWebSearch(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	t.Run("usage", func(t *testing.T) {
		b := &fakeBot{}
		upd := cmdUpdate("/websearch")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Usage: /websearch <projectName>" {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		initStore(t)
		b := &fakeBot{}
		upd := cmdUpdate("/websearch demo")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		initStore(t)
		if err := storage.SaveProject("demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		b := &fakeBot{}
		upd := cmdUpdate("/websearch demo")
		HandleUpdate(context.Background(), b, upd)
		want := "Web search for project 'demo' is off."
		if len(b.sent) != 1 || b.sent[0] != want {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})
}

func TestHandleUpdateSetWebSearch(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	t.Run("usage", func(t *testing.T) {
		b := &fakeBot{}
		upd := cmdUpdate("/setwebsearch")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Usage: /setwebsearch <projectName>" {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		initStore(t)
		b := &fakeBot{}
		upd := cmdUpdate("/setwebsearch demo")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		initStore(t)
		resetPendingForTest(t)
		if err := storage.SaveProject("demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		b := &fakeBot{}
		upd := cmdUpdate("/setwebsearch demo")
		HandleUpdate(context.Background(), b, upd)
		act, ok := peekPending(pendingKey{chatID: 1, topicID: 0, userID: 1})
		if !ok || act.kind != pendingKindWebSearch || act.project != "demo" {
			t.Fatalf("pending websearch not set: %+v %v", act, ok)
		}
		want := "Enter web search setting (high, medium, low, off)."
		if len(b.sent) != 1 || b.sent[0] != want {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})
}

func TestHandleUpdateReasoning(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	t.Run("usage", func(t *testing.T) {
		b := &fakeBot{}
		upd := cmdUpdate("/reasoning")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Usage: /reasoning <projectName>" {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		initStore(t)
		b := &fakeBot{}
		upd := cmdUpdate("/reasoning demo")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		initStore(t)
		if err := storage.SaveProject("demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		b := &fakeBot{}
		upd := cmdUpdate("/reasoning demo")
		HandleUpdate(context.Background(), b, upd)
		want := "Reasoning effort for project 'demo' is medium."
		if len(b.sent) != 1 || b.sent[0] != want {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})
}

func TestHandleUpdateSetReasoning(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	t.Run("usage", func(t *testing.T) {
		b := &fakeBot{}
		upd := cmdUpdate("/setreasoning")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Usage: /setreasoning <projectName>" {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		initStore(t)
		b := &fakeBot{}
		upd := cmdUpdate("/setreasoning demo")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		initStore(t)
		resetPendingForTest(t)
		if err := storage.SaveProject("demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		b := &fakeBot{}
		upd := cmdUpdate("/setreasoning demo")
		HandleUpdate(context.Background(), b, upd)
		act, ok := peekPending(pendingKey{chatID: 1, topicID: 0, userID: 1})
		if !ok || act.kind != pendingKindReasoning || act.project != "demo" {
			t.Fatalf("pending reasoning not set: %+v %v", act, ok)
		}
		want := "Enter reasoning effort (minimal, low, medium, high)."
		if len(b.sent) != 1 || b.sent[0] != want {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})
}

func TestHandleUpdateTranscribe(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	t.Run("usage", func(t *testing.T) {
		b := &fakeBot{}
		upd := cmdUpdate("/transcribe")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Usage: /transcribe <projectName>" {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		initStore(t)
		b := &fakeBot{}
		upd := cmdUpdate("/transcribe demo")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		initStore(t)
		if err := storage.SaveProject("demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		b := &fakeBot{}
		upd := cmdUpdate("/transcribe demo")
		HandleUpdate(context.Background(), b, upd)
		want := "Audio transcription for project 'demo' is off."
		if len(b.sent) != 1 || b.sent[0] != want {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})
}

func TestHandleUpdateSetTranscribe(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	t.Run("usage", func(t *testing.T) {
		b := &fakeBot{}
		upd := cmdUpdate("/settranscribe")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Usage: /settranscribe <projectName>" {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		initStore(t)
		b := &fakeBot{}
		upd := cmdUpdate("/settranscribe demo")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		initStore(t)
		resetPendingForTest(t)
		if err := storage.SaveProject("demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		b := &fakeBot{}
		upd := cmdUpdate("/settranscribe demo")
		HandleUpdate(context.Background(), b, upd)
		act, ok := peekPending(pendingKey{chatID: 1, topicID: 0, userID: 1})
		if !ok || act.kind != pendingKindTranscribe || act.project != "demo" {
			t.Fatalf("pending transcribe not set: %+v %v", act, ok)
		}
		want := "Enable audio transcription? (on, off)"
		if len(b.sent) != 1 || b.sent[0] != want {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})
}

func TestHandleUpdateHistory(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	t.Run("usage", func(t *testing.T) {
		b := &fakeBot{}
		upd := cmdUpdate("/history")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Usage: /history <projectName>" {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		initStore(t)
		b := &fakeBot{}
		upd := cmdUpdate("/history demo")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		initStore(t)
		if err := storage.SaveProject("demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		if err := storage.SaveHistoryLimit("demo", 5); err != nil {
			t.Fatalf("save limit: %v", err)
		}
		if err := storage.AddHistoryMessage("demo", storage.HistoryMessage{When: 1, Content: "hi"}); err != nil {
			t.Fatalf("add history: %v", err)
		}
		if err := storage.AddHistoryMessage("demo", storage.HistoryMessage{When: 2, Content: "there"}); err != nil {
			t.Fatalf("add history: %v", err)
		}
		b := &fakeBot{}
		upd := cmdUpdate("/history demo")
		HandleUpdate(context.Background(), b, upd)
		want := "For project 'demo' history limit is 5 and there are 2 stored messages."
		if len(b.sent) != 1 || b.sent[0] != want {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})
}

func TestHandleUpdateHistoryMessages(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	t.Run("usage", func(t *testing.T) {
		b := &fakeBot{}
		upd := cmdUpdate("/historymessages")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Usage: /historymessages <projectName>" {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		initStore(t)
		b := &fakeBot{}
		upd := cmdUpdate("/historymessages demo")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("no messages", func(t *testing.T) {
		initStore(t)
		if err := storage.SaveProject("demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		b := &fakeBot{}
		upd := cmdUpdate("/historymessages demo")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "No stored messages." {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("some messages", func(t *testing.T) {
		initStore(t)
		if err := storage.SaveProject("demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		if err := storage.AddHistoryMessage("demo", storage.HistoryMessage{When: 0, WhoName: "Alice", Content: "hello"}); err != nil {
			t.Fatalf("add history: %v", err)
		}
		if err := storage.AddHistoryMessage("demo", storage.HistoryMessage{When: 1, WhoName: "Bob", Content: "world"}); err != nil {
			t.Fatalf("add history: %v", err)
		}
		b := &fakeBot{}
		upd := cmdUpdate("/historymessages demo")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || !strings.Contains(b.sent[0], "Alice") || !strings.Contains(b.sent[0], "Bob") {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})
}

func TestHandleUpdateSetHistoryLimit(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	t.Run("usage", func(t *testing.T) {
		b := &fakeBot{}
		upd := cmdUpdate("/sethistorylimit")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Usage: /sethistorylimit <projectName>" {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		initStore(t)
		b := &fakeBot{}
		upd := cmdUpdate("/sethistorylimit demo")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		initStore(t)
		resetPendingForTest(t)
		if err := storage.SaveProject("demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		b := &fakeBot{}
		upd := cmdUpdate("/sethistorylimit demo")
		HandleUpdate(context.Background(), b, upd)
		act, ok := peekPending(pendingKey{chatID: 1, topicID: 0, userID: 1})
		if !ok || act.kind != pendingKindHistLimit || act.project != "demo" {
			t.Fatalf("pending history limit not set: %+v %v", act, ok)
		}
		want := "Enter new history limit (0 to disable)."
		if len(b.sent) != 1 || b.sent[0] != want {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})
}

func TestHandleUpdateClearHistory(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	t.Run("usage", func(t *testing.T) {
		b := &fakeBot{}
		upd := cmdUpdate("/clearhistory")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Usage: /clearhistory <projectName>" {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		initStore(t)
		b := &fakeBot{}
		upd := cmdUpdate("/clearhistory demo")
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || b.sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		initStore(t)
		resetPendingForTest(t)
		if err := storage.SaveProject("demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		if err := storage.AddHistoryMessage("demo", storage.HistoryMessage{When: 1, Content: "hi"}); err != nil {
			t.Fatalf("add history: %v", err)
		}
		if err := storage.AddHistoryMessage("demo", storage.HistoryMessage{When: 2, Content: "there"}); err != nil {
			t.Fatalf("add history: %v", err)
		}
		b := &fakeBot{}
		upd := cmdUpdate("/clearhistory demo")
		HandleUpdate(context.Background(), b, upd)
		act, ok := peekPending(pendingKey{chatID: 1, topicID: 0, userID: 1})
		if !ok || act.kind != pendingKindClearHist || act.project != "demo" {
			t.Fatalf("pending clear history not set: %+v %v", act, ok)
		}
		if len(b.sent) != 1 || !strings.Contains(b.sent[0], "The 2 messages will be removed") {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})
}

func TestHandleUpdateListProjects(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	initStore(t)
	if err := storage.SaveProject("a"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := storage.SaveProject("b"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	b := &fakeBot{}
	upd := cmdUpdate("/listprojects")
	HandleUpdate(context.Background(), b, upd)
	if len(b.sent) != 1 || b.sent[0] != "Projects: a, b" {
		t.Fatalf("unexpected messages: %v", b.sent)
	}
}

func TestPendingModel(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	key := pendingKey{chatID: 1, topicID: 0, userID: 1}

	t.Run("other user ignored", func(t *testing.T) {
		initStore(t)
		resetPendingForTest(t)
		setPending(key, pendingAction{kind: pendingKindModel, project: "demo"})
		b := &fakeBot{}
		upd := &models.Update{Message: &models.Message{Text: "gpt", Chat: models.Chat{ID: 1}, From: &models.User{ID: 2}}}
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 0 {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
		if act, ok := peekPending(key); !ok || act.project != "demo" {
			t.Fatalf("pendingModel modified: %+v %v", act, ok)
		}
	})

	t.Run("save error", func(t *testing.T) {
		resetPendingForTest(t)
		setPending(key, pendingAction{kind: pendingKindModel, project: "demo"})
		orig := saveProjectModel
		saveProjectModel = func(name, model string) error { return fmt.Errorf("boom") }
		defer func() { saveProjectModel = orig }()
		b := &fakeBot{}
		upd := &models.Update{Message: &models.Message{Text: "gpt", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || !strings.Contains(b.sent[0], "Save error: boom") {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
		if _, ok := peekPending(key); ok {
			t.Fatal("pendingModel not cleared")
		}
	})

	t.Run("success", func(t *testing.T) {
		resetPendingForTest(t)
		setPending(key, pendingAction{kind: pendingKindModel, project: "demo"})
		called := false
		orig := saveProjectModel
		saveProjectModel = func(name, model string) error {
			called = true
			if name != "demo" || model != "gpt" {
				t.Fatalf("unexpected args: %s %s", name, model)
			}
			return nil
		}
		defer func() { saveProjectModel = orig }()
		b := &fakeBot{}
		upd := &models.Update{Message: &models.Message{Text: "gpt", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		HandleUpdate(context.Background(), b, upd)
		if !called {
			t.Fatal("saveProjectModel not called")
		}
		want := "Project 'demo' uses model 'gpt'."
		if len(b.sent) != 1 || b.sent[0] != want {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
		if _, ok := peekPending(key); ok {
			t.Fatal("pendingModel not cleared")
		}
	})
}

func TestPendingRule(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	key := pendingKey{chatID: 1, topicID: 0, userID: 1}

	t.Run("save error", func(t *testing.T) {
		resetPendingForTest(t)
		setPending(key, pendingAction{kind: pendingKindRule, project: "demo"})
		orig := saveProjectInstruction
		saveProjectInstruction = func(name, instr string) error { return fmt.Errorf("boom") }
		defer func() { saveProjectInstruction = orig }()
		b := &fakeBot{}
		upd := &models.Update{Message: &models.Message{Text: "be nice", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || !strings.Contains(b.sent[0], "Save error: boom") {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
		if _, ok := peekPending(key); ok {
			t.Fatal("pendingRule not cleared")
		}
	})

	t.Run("success", func(t *testing.T) {
		resetPendingForTest(t)
		setPending(key, pendingAction{kind: pendingKindRule, project: "demo"})
		called := false
		orig := saveProjectInstruction
		saveProjectInstruction = func(name, instr string) error {
			called = true
			if name != "demo" || instr != "be nice" {
				t.Fatalf("unexpected args: %s %s", name, instr)
			}
			return nil
		}
		defer func() { saveProjectInstruction = orig }()
		b := &fakeBot{}
		upd := &models.Update{Message: &models.Message{Text: "be nice", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		HandleUpdate(context.Background(), b, upd)
		if !called {
			t.Fatal("saveProjectInstruction not called")
		}
		if len(b.sent) != 1 || b.sent[0] != "Instruction saved." {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
		if _, ok := peekPending(key); ok {
			t.Fatal("pendingRule not cleared")
		}
	})
}

func TestPendingWebSearch(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	key := pendingKey{chatID: 1, topicID: 0, userID: 1}

	t.Run("invalid option", func(t *testing.T) {
		resetPendingForTest(t)
		setPending(key, pendingAction{kind: pendingKindWebSearch, project: "demo"})
		called := false
		orig := saveProjectWebSearch
		saveProjectWebSearch = func(name, setting string) error { called = true; return nil }
		defer func() { saveProjectWebSearch = orig }()
		b := &fakeBot{}
		upd := &models.Update{Message: &models.Message{Text: "unknown", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		HandleUpdate(context.Background(), b, upd)
		if called {
			t.Fatal("saveProjectWebSearch should not be called")
		}
		want := "Please enter one of: high, medium, low, off."
		if len(b.sent) != 1 || b.sent[0] != want {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("valid option", func(t *testing.T) {
		resetPendingForTest(t)
		setPending(key, pendingAction{kind: pendingKindWebSearch, project: "demo"})
		var gotName, gotSetting string
		orig := saveProjectWebSearch
		saveProjectWebSearch = func(name, setting string) error { gotName, gotSetting = name, setting; return nil }
		defer func() { saveProjectWebSearch = orig }()
		b := &fakeBot{}
		upd := &models.Update{Message: &models.Message{Text: "high", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		HandleUpdate(context.Background(), b, upd)
		if gotName != "demo" || gotSetting != "high" {
			t.Fatalf("unexpected args: %s %s", gotName, gotSetting)
		}
		want := "Web search for project 'demo' set to high."
		if len(b.sent) != 1 || b.sent[0] != want {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})
}

func TestPendingReasoning(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	key := pendingKey{chatID: 1, topicID: 0, userID: 1}

	t.Run("invalid option", func(t *testing.T) {
		resetPendingForTest(t)
		setPending(key, pendingAction{kind: pendingKindReasoning, project: "demo"})
		called := false
		orig := saveProjectReasoning
		saveProjectReasoning = func(name, effort string) error { called = true; return nil }
		defer func() { saveProjectReasoning = orig }()
		b := &fakeBot{}
		upd := &models.Update{Message: &models.Message{Text: "extreme", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		HandleUpdate(context.Background(), b, upd)
		if called {
			t.Fatal("saveProjectReasoning should not be called")
		}
		want := "Please enter one of: minimal, low, medium, high."
		if len(b.sent) != 1 || b.sent[0] != want {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("valid option", func(t *testing.T) {
		resetPendingForTest(t)
		setPending(key, pendingAction{kind: pendingKindReasoning, project: "demo"})
		var gotName, gotEffort string
		orig := saveProjectReasoning
		saveProjectReasoning = func(name, effort string) error { gotName, gotEffort = name, effort; return nil }
		defer func() { saveProjectReasoning = orig }()
		b := &fakeBot{}
		upd := &models.Update{Message: &models.Message{Text: "minimal", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		HandleUpdate(context.Background(), b, upd)
		if gotName != "demo" || gotEffort != "minimal" {
			t.Fatalf("unexpected args: %s %s", gotName, gotEffort)
		}
		want := "Reasoning effort for project 'demo' set to minimal."
		if len(b.sent) != 1 || b.sent[0] != want {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})
}

func TestPendingTranscribe(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	key := pendingKey{chatID: 1, topicID: 0, userID: 1}

	t.Run("invalid option", func(t *testing.T) {
		resetPendingForTest(t)
		setPending(key, pendingAction{kind: pendingKindTranscribe, project: "demo"})
		called := false
		orig := saveProjectTranscribe
		saveProjectTranscribe = func(name, setting string) error { called = true; return nil }
		defer func() { saveProjectTranscribe = orig }()
		b := &fakeBot{}
		upd := &models.Update{Message: &models.Message{Text: "maybe", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		HandleUpdate(context.Background(), b, upd)
		if called {
			t.Fatal("saveProjectTranscribe should not be called")
		}
		want := "Please enter one of: on, off."
		if len(b.sent) != 1 || b.sent[0] != want {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("valid option", func(t *testing.T) {
		resetPendingForTest(t)
		setPending(key, pendingAction{kind: pendingKindTranscribe, project: "demo"})
		var gotName, gotSetting string
		orig := saveProjectTranscribe
		saveProjectTranscribe = func(name, setting string) error { gotName, gotSetting = name, setting; return nil }
		defer func() { saveProjectTranscribe = orig }()
		b := &fakeBot{}
		upd := &models.Update{Message: &models.Message{Text: "on", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		HandleUpdate(context.Background(), b, upd)
		if gotName != "demo" || gotSetting != "on" {
			t.Fatalf("unexpected args: %s %s", gotName, gotSetting)
		}
		want := "Audio transcription for project 'demo' set to on."
		if len(b.sent) != 1 || b.sent[0] != want {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})
}

func TestPendingHistoryLimit(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	key := pendingKey{chatID: 1, topicID: 0, userID: 1}

	t.Run("non-numeric", func(t *testing.T) {
		resetPendingForTest(t)
		setPending(key, pendingAction{kind: pendingKindHistLimit, project: "demo"})
		called := false
		orig := saveHistoryLimit
		saveHistoryLimit = func(name string, limit int) error { called = true; return nil }
		defer func() { saveHistoryLimit = orig }()
		b := &fakeBot{}
		upd := &models.Update{Message: &models.Message{Text: "abc", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		HandleUpdate(context.Background(), b, upd)
		if called {
			t.Fatal("saveHistoryLimit should not be called")
		}
		want := "Please enter a non-negative integer."
		if len(b.sent) != 1 || b.sent[0] != want {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("negative", func(t *testing.T) {
		resetPendingForTest(t)
		setPending(key, pendingAction{kind: pendingKindHistLimit, project: "demo"})
		called := false
		orig := saveHistoryLimit
		saveHistoryLimit = func(name string, limit int) error { called = true; return nil }
		defer func() { saveHistoryLimit = orig }()
		b := &fakeBot{}
		upd := &models.Update{Message: &models.Message{Text: "-5", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		HandleUpdate(context.Background(), b, upd)
		if called {
			t.Fatal("saveHistoryLimit should not be called")
		}
		want := "Please enter a non-negative integer."
		if len(b.sent) != 1 || b.sent[0] != want {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("save error", func(t *testing.T) {
		resetPendingForTest(t)
		setPending(key, pendingAction{kind: pendingKindHistLimit, project: "demo"})
		orig := saveHistoryLimit
		saveHistoryLimit = func(name string, limit int) error { return fmt.Errorf("boom") }
		defer func() { saveHistoryLimit = orig }()
		b := &fakeBot{}
		upd := &models.Update{Message: &models.Message{Text: "5", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || !strings.Contains(b.sent[0], "Save error: boom") {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		resetPendingForTest(t)
		setPending(key, pendingAction{kind: pendingKindHistLimit, project: "demo"})
		var gotName string
		var gotLimit int
		orig := saveHistoryLimit
		saveHistoryLimit = func(name string, limit int) error { gotName, gotLimit = name, limit; return nil }
		defer func() { saveHistoryLimit = orig }()
		b := &fakeBot{}
		upd := &models.Update{Message: &models.Message{Text: "7", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		HandleUpdate(context.Background(), b, upd)
		if gotName != "demo" || gotLimit != 7 {
			t.Fatalf("unexpected args: %s %d", gotName, gotLimit)
		}
		want := "History limit for project 'demo' set to 7."
		if len(b.sent) != 1 || b.sent[0] != want {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})
}

func TestPendingClearHistory(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	key := pendingKey{chatID: 1, topicID: 0, userID: 1}

	t.Run("cancel", func(t *testing.T) {
		resetPendingForTest(t)
		setPending(key, pendingAction{kind: pendingKindClearHist, project: "demo"})
		called := false
		orig := clearProjectHistory
		clearProjectHistory = func(name string) (int, error) { called = true; return 0, nil }
		defer func() { clearProjectHistory = orig }()
		b := &fakeBot{}
		upd := &models.Update{Message: &models.Message{Text: "no", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		HandleUpdate(context.Background(), b, upd)
		if called {
			t.Fatal("clearProjectHistory should not be called")
		}
		if len(b.sent) != 1 || b.sent[0] != "Cancelled." {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("error", func(t *testing.T) {
		resetPendingForTest(t)
		setPending(key, pendingAction{kind: pendingKindClearHist, project: "demo"})
		orig := clearProjectHistory
		clearProjectHistory = func(name string) (int, error) { return 0, fmt.Errorf("boom") }
		defer func() { clearProjectHistory = orig }()
		b := &fakeBot{}
		upd := &models.Update{Message: &models.Message{Text: "confirm", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		HandleUpdate(context.Background(), b, upd)
		if len(b.sent) != 1 || !strings.Contains(b.sent[0], "Clear error: boom") {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		resetPendingForTest(t)
		setPending(key, pendingAction{kind: pendingKindClearHist, project: "demo"})
		var gotName string
		orig := clearProjectHistory
		clearProjectHistory = func(name string) (int, error) { gotName = name; return 3, nil }
		defer func() { clearProjectHistory = orig }()
		b := &fakeBot{}
		upd := &models.Update{Message: &models.Message{Text: "confirm", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		HandleUpdate(context.Background(), b, upd)
		if gotName != "demo" {
			t.Fatalf("unexpected name: %s", gotName)
		}
		want := "Cleared 3 messages from project 'demo'."
		if len(b.sent) != 1 || b.sent[0] != want {
			t.Fatalf("unexpected messages: %v", b.sent)
		}
	})
}

func TestPendingState_ScopedByThreadAndUserAndOverwrites(t *testing.T) {
	logging.Init()
	allowAllForTest(t)
	initStore(t)
	resetPendingForTest(t)
	if err := storage.SaveProject("demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}

	// Private chat pending prompt does not swallow message in another chat/topic.
	b := &fakeBot{}
	privateCmd := &models.Update{Message: &models.Message{
		Text:     "/setmodel demo",
		Entities: []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Offset: 0, Length: len("/setmodel")}},
		Chat:     models.Chat{ID: 10},
		From:     &models.User{ID: 1},
	}}
	HandleUpdate(context.Background(), b, privateCmd)

	groupMsg := &models.Update{Message: &models.Message{
		Text:            "not-a-model",
		Chat:            models.Chat{ID: 20},
		MessageThreadID: 5,
		From:            &models.User{ID: 1},
	}}
	HandleUpdate(context.Background(), b, groupMsg)
	if act, ok := peekPending(pendingKey{chatID: 10, topicID: 0, userID: 1}); !ok || act.kind != pendingKindModel {
		t.Fatalf("private pending prompt should remain untouched, got %+v %v", act, ok)
	}

	// Second /set* command in the same (chatID, topicID, userID) replaces the first cleanly.
	privateRuleCmd := &models.Update{Message: &models.Message{
		Text:     "/setrule demo",
		Entities: []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Offset: 0, Length: len("/setrule")}},
		Chat:     models.Chat{ID: 10},
		From:     &models.User{ID: 1},
	}}
	HandleUpdate(context.Background(), b, privateRuleCmd)

	reply := &models.Update{Message: &models.Message{
		Text: "be concise",
		Chat: models.Chat{ID: 10},
		From: &models.User{ID: 1},
	}}
	HandleUpdate(context.Background(), b, reply)

	instr, err := storage.LoadProjectInstruction("demo")
	if err != nil || instr != "be concise" {
		t.Fatalf("expected instruction 'be concise', got %q (err=%v)", instr, err)
	}
	if _, err := storage.LoadProjectModel("demo"); err == nil {
		t.Fatal("model should not have been set when /setrule replaced /setmodel")
	}

	// Concurrent /set* commands across users pass -race cleanly.
	var wg sync.WaitGroup
	for uid := int64(1); uid <= 10; uid++ {
		wg.Add(1)
		go func(id int64) {
			defer wg.Done()
			bot := &fakeBot{}
			u := &models.Update{Message: &models.Message{
				Text:     "/setmodel demo",
				Entities: []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Offset: 0, Length: len("/setmodel")}},
				Chat:     models.Chat{ID: 100},
				From:     &models.User{ID: id},
			}}
			HandleUpdate(context.Background(), bot, u)
		}(uid)
	}
	wg.Wait()
}
