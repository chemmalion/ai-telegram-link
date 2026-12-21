package handler

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/go-telegram/bot/models"
	openai "github.com/openai/openai-go/v2"
	"github.com/openai/openai-go/v2/responses"

	"telegram-chatgpt-bot/internal/storage"
)

func TestSplitMessage(t *testing.T) {
	t.Parallel()
	parts := splitMessage("abcdef", 2)
	expected := []string{"ab", "cd", "ef"}
	if !reflect.DeepEqual(parts, expected) {
		t.Fatalf("splitMessage got %v want %v", parts, expected)
	}
}

func TestSplitMessage_EmptyAndRunes(t *testing.T) {
	t.Parallel()
	if parts := splitMessage("", 10); parts != nil {
		t.Fatalf("expected nil for empty input, got %v", parts)
	}
	parts := splitMessage("αβγ", 2)
	expected := []string{"αβ", "γ"}
	if !reflect.DeepEqual(parts, expected) {
		t.Fatalf("rune split got %v want %v", parts, expected)
	}
}

func TestParseCommand(t *testing.T) {
	t.Parallel()
	msg := &models.Message{
		Text: "/newproject proj",
		Entities: []models.MessageEntity{{
			Type:   models.MessageEntityTypeBotCommand,
			Offset: 0,
			Length: len("/newproject"),
		}},
	}
	cmd, args, ok := parseCommandForBot(msg, "")
	if !ok || cmd != "newproject" || args != "proj" {
		t.Fatalf("parseCommand = %q %q %v", cmd, args, ok)
	}
}

func TestParseCommand_OffsetNotZero(t *testing.T) {
	t.Parallel()
	msg := &models.Message{
		Text: "/cmd",
		Entities: []models.MessageEntity{{
			Type:   models.MessageEntityTypeBotCommand,
			Offset: 1,
			Length: len("/cmd"),
		}},
	}
	_, _, ok := parseCommandForBot(msg, "")
	if ok {
		t.Fatal("parseCommand should fail when command not at offset 0")
	}
}

func TestParseCommand_UTF16AndGroupSyntax(t *testing.T) {
	t.Parallel()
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
			t.Parallel()
			env := newTestEnv(t, func(d *Deps) {
				d.BotUsername = tc.botUsername
			})
			cmd, args, ok := env.h.parseCommand(tc.msg)
			if ok != tc.wantOK || cmd != tc.wantCmd || args != tc.wantArgs {
				t.Fatalf("parseCommand() = (%q, %q, %v), want (%q, %q, %v)", cmd, args, ok, tc.wantCmd, tc.wantArgs, tc.wantOK)
			}
		})
	}
}

func TestReasoningEffortToConst(t *testing.T) {
	t.Parallel()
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

// Primary Spec Test for req-user-authorization-fail-closed-startup and req-user-authorization-immutable-allowlist (docs/requirements/user-authorization.md).
func TestNew_Validation(t *testing.T) {
	t.Parallel()

	t.Run("validation errors", func(t *testing.T) {
		t.Parallel()
		baseStore := &stubStore{}
		cases := []struct {
			name    string
			deps    Deps
			wantErr string
		}{
			{
				name:    "missing bot",
				deps:    Deps{Store: baseStore, AI: &fakeAI{}, AllowAllUsers: true},
				wantErr: "Bot is required",
			},
			{
				name:    "missing store",
				deps:    Deps{Bot: &fakeBot{}, AI: &fakeAI{}, AllowAllUsers: true},
				wantErr: "Store is required",
			},
			{
				name:    "missing ai",
				deps:    Deps{Bot: &fakeBot{}, Store: baseStore, AllowAllUsers: true},
				wantErr: "AI client is required",
			},
			{
				name:    "empty auth fails closed",
				deps:    Deps{Bot: &fakeBot{}, Store: baseStore, AI: &fakeAI{}},
				wantErr: "TBOT_ALLOWED_USER_IDS",
			},
			{
				name:    "only false allowed entries fails closed",
				deps:    Deps{Bot: &fakeBot{}, Store: baseStore, AI: &fakeAI{}, AllowedUsers: map[int64]bool{1: false}},
				wantErr: "TBOT_ALLOWED_USER_IDS",
			},
			{
				name:    "allow all combined with allowed users",
				deps:    Deps{Bot: &fakeBot{}, Store: baseStore, AI: &fakeAI{}, AllowAllUsers: true, AllowedUsers: map[int64]bool{1: true}},
				wantErr: "cannot be combined",
			},
			{
				name:    "non-positive user id",
				deps:    Deps{Bot: &fakeBot{}, Store: baseStore, AI: &fakeAI{}, AllowedUsers: map[int64]bool{0: true}},
				wantErr: "invalid user id",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				_, err := New(tc.deps)
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("New() err = %v, want substring %q", err, tc.wantErr)
				}
			})
		}
	})

	t.Run("clones allowed users and trims username", func(t *testing.T) {
		t.Parallel()
		users := map[int64]bool{100: true}
		h, err := New(Deps{
			Bot:          &fakeBot{},
			Store:        &stubStore{},
			AI:           &fakeAI{},
			BotUsername:  "  @MyBot  ",
			AllowedUsers: users,
		})
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		if h.botUsername != "MyBot" {
			t.Fatalf("botUsername = %q, want %q", h.botUsername, "MyBot")
		}
		users[200] = true
		delete(users, 100)
		if !h.isAuthorized(100) || h.isAuthorized(200) {
			t.Fatalf("handler allowedUsers was not defensively cloned")
		}
	})
}

func TestHandleUpdate_IgnoresCallback(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	upd := &models.Update{CallbackQuery: &models.CallbackQuery{}, Message: &models.Message{Text: "hi"}}
	env.h.HandleUpdate(context.Background(), upd)
	if sent := env.bot.snapshotSent(); len(sent) != 0 {
		t.Fatalf("expected no messages, got %v", sent)
	}
}

func TestHandleUpdate_NoMessage(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	env.h.HandleUpdate(context.Background(), &models.Update{})
	if sent := env.bot.snapshotSent(); len(sent) != 0 {
		t.Fatalf("expected no messages, got %v", sent)
	}
}

// Primary Spec Test for req-user-authorization-nil-sender-ignored (docs/requirements/user-authorization.md).
func TestHandleUpdate_NilFromIgnored(t *testing.T) {
	t.Parallel()
	for _, allowAll := range []bool{false, true} {
		name := "fail-closed"
		if allowAll {
			name = "allow-all"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			env := newTestEnv(t, func(d *Deps) {
				d.AllowAllUsers = allowAll
				if !allowAll {
					d.AllowedUsers = map[int64]bool{1: true}
				}
			})
			upd := &models.Update{Message: &models.Message{
				Text: "channel post",
				Chat: models.Chat{ID: 1},
				From: nil,
			}}
			env.h.HandleUpdate(context.Background(), upd)
			if sent := env.bot.snapshotSent(); len(sent) != 0 {
				t.Fatalf("expected nil-sender message to be ignored, got %v", sent)
			}
		})
	}
}

func TestHandleUpdate_FailClosedByDefault(t *testing.T) {
	t.Parallel()
	// Defense-in-depth: even a zero-auth Handler struct denies access by default.
	b := &fakeBot{}
	called := false
	h := &Handler{
		bot: b,
		store: &stubStore{
			saveProject: func(_ context.Context, _ string) error {
				called = true
				return nil
			},
		},
		pending: NewMemoryPendingStore(),
	}

	h.HandleUpdate(context.Background(), cmdUpdate("/newproject demo"))
	if called {
		t.Fatal("SaveProject should not be called when auth is unconfigured")
	}
	sent := b.snapshotSent()
	if len(sent) != 1 || !strings.Contains(sent[0], "configured to work only") {
		t.Fatalf("unexpected messages: %v", sent)
	}
}

// Primary Spec Test for req-user-authorization-allowlist-enforcement (docs/requirements/user-authorization.md).
func TestHandleUpdate_AllowedUsers(t *testing.T) {
	t.Parallel()

	t.Run("unauthorized", func(t *testing.T) {
		t.Parallel()
		called := false
		env := newTestEnv(t, func(d *Deps) {
			d.AllowAllUsers = false
			d.AllowedUsers = map[int64]bool{1: true}
		})
		env.store.saveProject = func(_ context.Context, _ string) error {
			called = true
			return nil
		}
		upd := &models.Update{Message: &models.Message{
			Text:     "/newproject demo",
			Entities: []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Offset: 0, Length: len("/newproject")}},
			Chat:     models.Chat{ID: 1},
			From:     &models.User{ID: 2},
		}}
		env.h.HandleUpdate(context.Background(), upd)
		if called {
			t.Fatal("SaveProject should not be called")
		}
		sent := env.bot.snapshotSent()
		if len(sent) != 1 || !strings.Contains(sent[0], "configured to work only") {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("authorized", func(t *testing.T) {
		t.Parallel()
		called := false
		env := newTestEnv(t, func(d *Deps) {
			d.AllowAllUsers = false
			d.AllowedUsers = map[int64]bool{1: true}
		})
		env.store.saveProject = func(_ context.Context, _ string) error {
			called = true
			return nil
		}
		upd := &models.Update{Message: &models.Message{
			Text:     "/newproject ok",
			Entities: []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Offset: 0, Length: len("/newproject")}},
			Chat:     models.Chat{ID: 1},
			From:     &models.User{ID: 1},
		}}
		env.h.HandleUpdate(context.Background(), upd)
		if !called {
			t.Fatal("SaveProject should be called")
		}
		sent := env.bot.snapshotSent()
		if len(sent) != 1 || sent[0] != "Project 'ok' registered." {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})
}

func TestHandleUpdateNewProject_MissingName(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	env.h.HandleUpdate(context.Background(), cmdUpdate("/newproject"))
	sent := env.bot.snapshotSent()
	if len(sent) != 1 || sent[0] != "Usage: /newproject <projectName>" {
		t.Fatalf("unexpected messages: %v", sent)
	}
}

func TestHandleUpdateNewProject_SaveError(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	env.store.saveProject = func(_ context.Context, _ string) error { return fmt.Errorf("boom") }
	env.h.HandleUpdate(context.Background(), cmdUpdate("/newproject demo"))
	sent := env.bot.snapshotSent()
	if len(sent) != 1 || !strings.Contains(sent[0], "Save failed: boom") {
		t.Fatalf("unexpected messages: %v", sent)
	}
}

func TestHandleUpdateNewProject_Success(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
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
	env.h.HandleUpdate(context.Background(), upd)
	sent := env.bot.snapshotSent()
	if len(sent) != 1 || sent[0] != "Project 'demo' registered." {
		t.Fatalf("unexpected messages: %v", sent)
	}
	exists, err := env.rawStore.ProjectExists(context.Background(), "demo")
	if err != nil || !exists {
		t.Fatalf("project not saved: %v %v", exists, err)
	}
}

func TestHandleUpdateSetTopic(t *testing.T) {
	t.Parallel()

	t.Run("usage", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/settopic"))
		sent := env.bot.snapshotSent()
		if len(sent) != 1 || sent[0] != "Usage: /settopic <projectName>" {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.store.projectExists = func(_ context.Context, _ string) (bool, error) { return false, nil }
		env.h.HandleUpdate(context.Background(), cmdUpdate("/settopic demo"))
		sent := env.bot.snapshotSent()
		if len(sent) != 1 || sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("map error", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.store.projectExists = func(_ context.Context, _ string) (bool, error) { return true, nil }
		env.store.mapTopic = func(_ context.Context, _ int64, _ int, _ string) error { return fmt.Errorf("boom") }
		env.h.HandleUpdate(context.Background(), cmdUpdate("/settopic demo"))
		sent := env.bot.snapshotSent()
		if len(sent) != 1 || !strings.Contains(sent[0], "Failed to map topic: boom") {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.store.projectExists = func(_ context.Context, _ string) (bool, error) { return true, nil }
		env.store.mapTopic = func(_ context.Context, _ int64, _ int, _ string) error { return nil }
		upd := &models.Update{Message: &models.Message{
			Text:            "/settopic demo",
			Entities:        []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Offset: 0, Length: len("/settopic")}},
			Chat:            models.Chat{ID: 1},
			MessageThreadID: 2,
			From:            &models.User{ID: 1},
		}}
		env.h.HandleUpdate(context.Background(), upd)
		sent := env.bot.snapshotSent()
		if len(sent) != 1 || sent[0] != "Topic mapped to project 'demo'." {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})
}

func TestHandleUpdateUnsetTopic(t *testing.T) {
	t.Parallel()

	t.Run("usage", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/unsettopic"))
		sent := env.bot.snapshotSent()
		if len(sent) != 1 || sent[0] != "Must be in a topic thread." {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("unmap error", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.store.unmapTopic = func(_ context.Context, _ int64, _ int) error { return fmt.Errorf("boom") }
		upd := &models.Update{Message: &models.Message{
			Text:            "/unsettopic",
			Entities:        []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Offset: 0, Length: len("/unsettopic")}},
			Chat:            models.Chat{ID: 1},
			MessageThreadID: 2,
			From:            &models.User{ID: 1},
		}}
		env.h.HandleUpdate(context.Background(), upd)
		sent := env.bot.snapshotSent()
		if len(sent) != 1 || !strings.Contains(sent[0], "Failed to unmap: boom") {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.store.unmapTopic = func(_ context.Context, _ int64, _ int) error { return nil }
		upd := &models.Update{Message: &models.Message{
			Text:            "/unsettopic",
			Entities:        []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Offset: 0, Length: len("/unsettopic")}},
			Chat:            models.Chat{ID: 1},
			MessageThreadID: 2,
			From:            &models.User{ID: 1},
		}}
		env.h.HandleUpdate(context.Background(), upd)
		sent := env.bot.snapshotSent()
		if len(sent) != 1 || sent[0] != "Topic unmapped." {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})
}

func TestHandleUpdateSetModel(t *testing.T) {
	t.Parallel()

	t.Run("usage", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/setmodel"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Usage: /setmodel <projectName>" {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/setmodel demo"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		if err := env.rawStore.SaveProject(context.Background(), "demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		env.h.HandleUpdate(context.Background(), cmdUpdate("/setmodel demo"))
		act, ok := env.pending.peek(PendingKey{ChatID: 1, TopicID: 0, UserID: 1})
		if !ok || act.Kind != PendingKindModel || act.Project != "demo" {
			t.Fatalf("pending model not set: %+v %v", act, ok)
		}
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Enter model name" {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})
}

func TestHandleUpdateSetRule(t *testing.T) {
	t.Parallel()

	t.Run("usage", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/setrule"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Usage: /setrule <projectName>" {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/setrule demo"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		if err := env.rawStore.SaveProject(context.Background(), "demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		env.h.HandleUpdate(context.Background(), cmdUpdate("/setrule demo"))
		act, ok := env.pending.peek(PendingKey{ChatID: 1, TopicID: 0, UserID: 1})
		if !ok || act.Kind != PendingKindRule || act.Project != "demo" {
			t.Fatalf("pending rule not set: %+v %v", act, ok)
		}
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Enter your custom instruction" {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})
}

func TestHandleUpdateShowRule(t *testing.T) {
	t.Parallel()

	t.Run("usage", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/showrule"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Usage: /showrule <projectName>" {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("no rule", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		if err := env.rawStore.SaveProject(context.Background(), "demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		env.h.HandleUpdate(context.Background(), cmdUpdate("/showrule demo"))
		want := "No instruction set for project 'demo'."
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != want {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("rule present", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		if err := env.rawStore.SaveProject(context.Background(), "demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		if err := env.rawStore.SaveProjectInstruction(context.Background(), "demo", "be nice"); err != nil {
			t.Fatalf("save rule: %v", err)
		}
		env.h.HandleUpdate(context.Background(), cmdUpdate("/showrule demo"))
		want := "Instruction for project 'demo':\nbe nice"
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != want {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("store error distinguished from not found", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.store.loadProjectInstruction = func(_ context.Context, _ string) (string, error) {
			return "", errors.New("disk failure")
		}
		env.h.HandleUpdate(context.Background(), cmdUpdate("/showrule demo"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || !strings.Contains(sent[0], "Failed to load instruction: disk failure") {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})
}

func TestHandleUpdateWebSearch(t *testing.T) {
	t.Parallel()

	t.Run("usage", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/websearch"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Usage: /websearch <projectName>" {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/websearch demo"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		if err := env.rawStore.SaveProject(context.Background(), "demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		env.h.HandleUpdate(context.Background(), cmdUpdate("/websearch demo"))
		want := "Web search for project 'demo' is off."
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != want {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})
}

func TestHandleUpdateSetWebSearch(t *testing.T) {
	t.Parallel()

	t.Run("usage", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/setwebsearch"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Usage: /setwebsearch <projectName>" {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/setwebsearch demo"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		if err := env.rawStore.SaveProject(context.Background(), "demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		env.h.HandleUpdate(context.Background(), cmdUpdate("/setwebsearch demo"))
		act, ok := env.pending.peek(PendingKey{ChatID: 1, TopicID: 0, UserID: 1})
		if !ok || act.Kind != PendingKindWebSearch || act.Project != "demo" {
			t.Fatalf("pending websearch not set: %+v %v", act, ok)
		}
		want := "Enter web search setting (high, medium, low, off)."
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != want {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})
}

func TestHandleUpdateReasoning(t *testing.T) {
	t.Parallel()

	t.Run("usage", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/reasoning"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Usage: /reasoning <projectName>" {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/reasoning demo"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		if err := env.rawStore.SaveProject(context.Background(), "demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		env.h.HandleUpdate(context.Background(), cmdUpdate("/reasoning demo"))
		want := "Reasoning effort for project 'demo' is medium."
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != want {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})
}

func TestHandleUpdateSetReasoning(t *testing.T) {
	t.Parallel()

	t.Run("usage", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/setreasoning"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Usage: /setreasoning <projectName>" {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/setreasoning demo"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		if err := env.rawStore.SaveProject(context.Background(), "demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		env.h.HandleUpdate(context.Background(), cmdUpdate("/setreasoning demo"))
		act, ok := env.pending.peek(PendingKey{ChatID: 1, TopicID: 0, UserID: 1})
		if !ok || act.Kind != PendingKindReasoning || act.Project != "demo" {
			t.Fatalf("pending reasoning not set: %+v %v", act, ok)
		}
		want := "Enter reasoning effort (minimal, low, medium, high)."
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != want {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})
}

func TestHandleUpdateTranscribe(t *testing.T) {
	t.Parallel()

	t.Run("usage", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/transcribe"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Usage: /transcribe <projectName>" {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/transcribe demo"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		if err := env.rawStore.SaveProject(context.Background(), "demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		env.h.HandleUpdate(context.Background(), cmdUpdate("/transcribe demo"))
		want := "Audio transcription for project 'demo' is off."
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != want {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})
}

func TestHandleUpdateSetTranscribe(t *testing.T) {
	t.Parallel()

	t.Run("usage", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/settranscribe"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Usage: /settranscribe <projectName>" {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/settranscribe demo"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		if err := env.rawStore.SaveProject(context.Background(), "demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		env.h.HandleUpdate(context.Background(), cmdUpdate("/settranscribe demo"))
		act, ok := env.pending.peek(PendingKey{ChatID: 1, TopicID: 0, UserID: 1})
		if !ok || act.Kind != PendingKindTranscribe || act.Project != "demo" {
			t.Fatalf("pending transcribe not set: %+v %v", act, ok)
		}
		want := "Enable audio transcription? (on, off)"
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != want {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})
}

func TestHandleUpdateHistory(t *testing.T) {
	t.Parallel()

	t.Run("usage", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/history"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Usage: /history <projectName>" {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/history demo"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		if err := env.rawStore.SaveHistoryLimit(ctx, "demo", 5); err != nil {
			t.Fatalf("save limit: %v", err)
		}
		if err := env.rawStore.AddHistoryMessage(ctx, "demo", storage.HistoryMessage{When: 1, Content: "hi"}); err != nil {
			t.Fatalf("add history: %v", err)
		}
		if err := env.rawStore.AddHistoryMessage(ctx, "demo", storage.HistoryMessage{When: 2, Content: "there"}); err != nil {
			t.Fatalf("add history: %v", err)
		}
		env.h.HandleUpdate(ctx, cmdUpdate("/history demo"))
		want := "For project 'demo' history limit is 5 and there are 2 stored messages."
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != want {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})
}

func TestHandleUpdateHistoryMessages(t *testing.T) {
	t.Parallel()

	t.Run("usage", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/historymessages"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Usage: /historymessages <projectName>" {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/historymessages demo"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("no messages", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		if err := env.rawStore.SaveProject(context.Background(), "demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		env.h.HandleUpdate(context.Background(), cmdUpdate("/historymessages demo"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "No stored messages." {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("some messages", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		if err := env.rawStore.AddHistoryMessage(ctx, "demo", storage.HistoryMessage{When: 0, WhoName: "Alice", Content: "hello"}); err != nil {
			t.Fatalf("add history: %v", err)
		}
		if err := env.rawStore.AddHistoryMessage(ctx, "demo", storage.HistoryMessage{When: 1, WhoName: "Bob", Content: "world"}); err != nil {
			t.Fatalf("add history: %v", err)
		}
		env.h.HandleUpdate(ctx, cmdUpdate("/historymessages demo"))
		sent := env.bot.snapshotSent()
		if len(sent) != 1 || !strings.Contains(sent[0], "Alice") || !strings.Contains(sent[0], "Bob") {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})
}

func TestHandleUpdateSetHistoryLimit(t *testing.T) {
	t.Parallel()

	t.Run("usage", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/sethistorylimit"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Usage: /sethistorylimit <projectName>" {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/sethistorylimit demo"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		if err := env.rawStore.SaveProject(context.Background(), "demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		env.h.HandleUpdate(context.Background(), cmdUpdate("/sethistorylimit demo"))
		act, ok := env.pending.peek(PendingKey{ChatID: 1, TopicID: 0, UserID: 1})
		if !ok || act.Kind != PendingKindHistLimit || act.Project != "demo" {
			t.Fatalf("pending history limit not set: %+v %v", act, ok)
		}
		want := "Enter new history limit (0 to disable)."
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != want {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})
}

func TestHandleUpdateClearHistory(t *testing.T) {
	t.Parallel()

	t.Run("usage", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/clearhistory"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Usage: /clearhistory <projectName>" {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("project not found", func(t *testing.T) {
		t.Parallel()
		env := newTestEnv(t)
		env.h.HandleUpdate(context.Background(), cmdUpdate("/clearhistory demo"))
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Project not found." {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		if err := env.rawStore.AddHistoryMessage(ctx, "demo", storage.HistoryMessage{When: 1, Content: "hi"}); err != nil {
			t.Fatalf("add history: %v", err)
		}
		if err := env.rawStore.AddHistoryMessage(ctx, "demo", storage.HistoryMessage{When: 2, Content: "there"}); err != nil {
			t.Fatalf("add history: %v", err)
		}
		env.h.HandleUpdate(ctx, cmdUpdate("/clearhistory demo"))
		act, ok := env.pending.peek(PendingKey{ChatID: 1, TopicID: 0, UserID: 1})
		if !ok || act.Kind != PendingKindClearHist || act.Project != "demo" {
			t.Fatalf("pending clear history not set: %+v %v", act, ok)
		}
		if sent := env.bot.snapshotSent(); len(sent) != 1 || !strings.Contains(sent[0], "The 2 messages will be removed") {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})
}

func TestHandleUpdateListProjects(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := newTestEnv(t)
	if err := env.rawStore.SaveProject(ctx, "a"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	if err := env.rawStore.SaveProject(ctx, "b"); err != nil {
		t.Fatalf("save project: %v", err)
	}
	env.h.HandleUpdate(ctx, cmdUpdate("/listprojects"))
	if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Projects: a, b" {
		t.Fatalf("unexpected messages: %v", sent)
	}
}

func TestPendingModel(t *testing.T) {
	t.Parallel()
	key := PendingKey{ChatID: 1, TopicID: 0, UserID: 1}

	t.Run("other user ignored", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.pending.Set(ctx, key, PendingAction{Kind: PendingKindModel, Project: "demo"}); err != nil {
			t.Fatalf("pending.Set: %v", err)
		}
		upd := &models.Update{Message: &models.Message{Text: "gpt", Chat: models.Chat{ID: 1}, From: &models.User{ID: 2}}}
		env.h.HandleUpdate(ctx, upd)
		if sent := env.bot.snapshotSent(); len(sent) != 0 {
			t.Fatalf("unexpected messages: %v", sent)
		}
		if act, ok := env.pending.peek(key); !ok || act.Project != "demo" {
			t.Fatalf("pendingModel modified: %+v %v", act, ok)
		}
	})

	t.Run("save error", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.pending.Set(ctx, key, PendingAction{Kind: PendingKindModel, Project: "demo"}); err != nil {
			t.Fatalf("pending.Set: %v", err)
		}
		env.store.saveProjectModel = func(_ context.Context, _, _ string) error { return fmt.Errorf("boom") }
		upd := &models.Update{Message: &models.Message{Text: "gpt", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		env.h.HandleUpdate(ctx, upd)
		if sent := env.bot.snapshotSent(); len(sent) != 1 || !strings.Contains(sent[0], "Save error: boom") {
			t.Fatalf("unexpected messages: %v", sent)
		}
		if _, ok := env.pending.peek(key); ok {
			t.Fatal("pendingModel not cleared")
		}
	})

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.pending.Set(ctx, key, PendingAction{Kind: PendingKindModel, Project: "demo"}); err != nil {
			t.Fatalf("pending.Set: %v", err)
		}
		called := false
		env.store.saveProjectModel = func(_ context.Context, name, model string) error {
			called = true
			if name != "demo" || model != "gpt" {
				t.Fatalf("unexpected args: %s %s", name, model)
			}
			return nil
		}
		upd := &models.Update{Message: &models.Message{Text: "gpt", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		env.h.HandleUpdate(ctx, upd)
		if !called {
			t.Fatal("SaveProjectModel not called")
		}
		want := "Project 'demo' uses model 'gpt'."
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != want {
			t.Fatalf("unexpected messages: %v", sent)
		}
		if _, ok := env.pending.peek(key); ok {
			t.Fatal("pendingModel not cleared")
		}
	})
}

func TestPendingRule(t *testing.T) {
	t.Parallel()
	key := PendingKey{ChatID: 1, TopicID: 0, UserID: 1}

	t.Run("save error", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.pending.Set(ctx, key, PendingAction{Kind: PendingKindRule, Project: "demo"}); err != nil {
			t.Fatalf("pending.Set: %v", err)
		}
		env.store.saveProjectInstruction = func(_ context.Context, _, _ string) error { return fmt.Errorf("boom") }
		upd := &models.Update{Message: &models.Message{Text: "be nice", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		env.h.HandleUpdate(ctx, upd)
		if sent := env.bot.snapshotSent(); len(sent) != 1 || !strings.Contains(sent[0], "Save error: boom") {
			t.Fatalf("unexpected messages: %v", sent)
		}
		if _, ok := env.pending.peek(key); ok {
			t.Fatal("pendingRule not cleared")
		}
	})

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.pending.Set(ctx, key, PendingAction{Kind: PendingKindRule, Project: "demo"}); err != nil {
			t.Fatalf("pending.Set: %v", err)
		}
		called := false
		env.store.saveProjectInstruction = func(_ context.Context, name, instr string) error {
			called = true
			if name != "demo" || instr != "be nice" {
				t.Fatalf("unexpected args: %s %s", name, instr)
			}
			return nil
		}
		upd := &models.Update{Message: &models.Message{Text: "be nice", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		env.h.HandleUpdate(ctx, upd)
		if !called {
			t.Fatal("SaveProjectInstruction not called")
		}
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Instruction saved." {
			t.Fatalf("unexpected messages: %v", sent)
		}
		if _, ok := env.pending.peek(key); ok {
			t.Fatal("pendingRule not cleared")
		}
	})
}

func TestPendingWebSearch(t *testing.T) {
	t.Parallel()
	key := PendingKey{ChatID: 1, TopicID: 0, UserID: 1}

	t.Run("invalid option", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.pending.Set(ctx, key, PendingAction{Kind: PendingKindWebSearch, Project: "demo"}); err != nil {
			t.Fatalf("pending.Set: %v", err)
		}
		called := false
		env.store.saveProjectWebSearch = func(_ context.Context, _, _ string) error { called = true; return nil }
		upd := &models.Update{Message: &models.Message{Text: "unknown", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		env.h.HandleUpdate(ctx, upd)
		if called {
			t.Fatal("SaveProjectWebSearch should not be called")
		}
		want := "Please enter one of: high, medium, low, off."
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != want {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("valid option", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.pending.Set(ctx, key, PendingAction{Kind: PendingKindWebSearch, Project: "demo"}); err != nil {
			t.Fatalf("pending.Set: %v", err)
		}
		var gotName, gotSetting string
		env.store.saveProjectWebSearch = func(_ context.Context, name, setting string) error {
			gotName, gotSetting = name, setting
			return nil
		}
		upd := &models.Update{Message: &models.Message{Text: "high", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		env.h.HandleUpdate(ctx, upd)
		if gotName != "demo" || gotSetting != "high" {
			t.Fatalf("unexpected args: %s %s", gotName, gotSetting)
		}
		want := "Web search for project 'demo' set to high."
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != want {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})
}

func TestPendingReasoning(t *testing.T) {
	t.Parallel()
	key := PendingKey{ChatID: 1, TopicID: 0, UserID: 1}

	t.Run("invalid option", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.pending.Set(ctx, key, PendingAction{Kind: PendingKindReasoning, Project: "demo"}); err != nil {
			t.Fatalf("pending.Set: %v", err)
		}
		called := false
		env.store.saveProjectReasoning = func(_ context.Context, _, _ string) error { called = true; return nil }
		upd := &models.Update{Message: &models.Message{Text: "extreme", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		env.h.HandleUpdate(ctx, upd)
		if called {
			t.Fatal("SaveProjectReasoning should not be called")
		}
		want := "Please enter one of: minimal, low, medium, high."
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != want {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("valid option", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.pending.Set(ctx, key, PendingAction{Kind: PendingKindReasoning, Project: "demo"}); err != nil {
			t.Fatalf("pending.Set: %v", err)
		}
		var gotName, gotEffort string
		env.store.saveProjectReasoning = func(_ context.Context, name, effort string) error {
			gotName, gotEffort = name, effort
			return nil
		}
		upd := &models.Update{Message: &models.Message{Text: "minimal", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		env.h.HandleUpdate(ctx, upd)
		if gotName != "demo" || gotEffort != "minimal" {
			t.Fatalf("unexpected args: %s %s", gotName, gotEffort)
		}
		want := "Reasoning effort for project 'demo' set to minimal."
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != want {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})
}

func TestPendingTranscribe(t *testing.T) {
	t.Parallel()
	key := PendingKey{ChatID: 1, TopicID: 0, UserID: 1}

	t.Run("invalid option", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.pending.Set(ctx, key, PendingAction{Kind: PendingKindTranscribe, Project: "demo"}); err != nil {
			t.Fatalf("pending.Set: %v", err)
		}
		called := false
		env.store.saveProjectTranscribe = func(_ context.Context, _, _ string) error { called = true; return nil }
		upd := &models.Update{Message: &models.Message{Text: "maybe", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		env.h.HandleUpdate(ctx, upd)
		if called {
			t.Fatal("SaveProjectTranscribe should not be called")
		}
		want := "Please enter one of: on, off."
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != want {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("valid option", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.pending.Set(ctx, key, PendingAction{Kind: PendingKindTranscribe, Project: "demo"}); err != nil {
			t.Fatalf("pending.Set: %v", err)
		}
		var gotName, gotSetting string
		env.store.saveProjectTranscribe = func(_ context.Context, name, setting string) error {
			gotName, gotSetting = name, setting
			return nil
		}
		upd := &models.Update{Message: &models.Message{Text: "on", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		env.h.HandleUpdate(ctx, upd)
		if gotName != "demo" || gotSetting != "on" {
			t.Fatalf("unexpected args: %s %s", gotName, gotSetting)
		}
		want := "Audio transcription for project 'demo' set to on."
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != want {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})
}

func TestPendingHistoryLimit(t *testing.T) {
	t.Parallel()
	key := PendingKey{ChatID: 1, TopicID: 0, UserID: 1}

	t.Run("non-numeric", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.pending.Set(ctx, key, PendingAction{Kind: PendingKindHistLimit, Project: "demo"}); err != nil {
			t.Fatalf("pending.Set: %v", err)
		}
		called := false
		env.store.saveHistoryLimit = func(_ context.Context, _ string, _ int) error { called = true; return nil }
		upd := &models.Update{Message: &models.Message{Text: "abc", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		env.h.HandleUpdate(ctx, upd)
		if called {
			t.Fatal("SaveHistoryLimit should not be called")
		}
		want := "Please enter a non-negative integer."
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != want {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("negative", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.pending.Set(ctx, key, PendingAction{Kind: PendingKindHistLimit, Project: "demo"}); err != nil {
			t.Fatalf("pending.Set: %v", err)
		}
		called := false
		env.store.saveHistoryLimit = func(_ context.Context, _ string, _ int) error { called = true; return nil }
		upd := &models.Update{Message: &models.Message{Text: "-5", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		env.h.HandleUpdate(ctx, upd)
		if called {
			t.Fatal("SaveHistoryLimit should not be called")
		}
		want := "Please enter a non-negative integer."
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != want {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("save error", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.pending.Set(ctx, key, PendingAction{Kind: PendingKindHistLimit, Project: "demo"}); err != nil {
			t.Fatalf("pending.Set: %v", err)
		}
		env.store.saveHistoryLimit = func(_ context.Context, _ string, _ int) error { return fmt.Errorf("boom") }
		upd := &models.Update{Message: &models.Message{Text: "5", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		env.h.HandleUpdate(ctx, upd)
		if sent := env.bot.snapshotSent(); len(sent) != 1 || !strings.Contains(sent[0], "Save error: boom") {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.pending.Set(ctx, key, PendingAction{Kind: PendingKindHistLimit, Project: "demo"}); err != nil {
			t.Fatalf("pending.Set: %v", err)
		}
		var gotName string
		var gotLimit int
		env.store.saveHistoryLimit = func(_ context.Context, name string, limit int) error {
			gotName, gotLimit = name, limit
			return nil
		}
		upd := &models.Update{Message: &models.Message{Text: "7", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		env.h.HandleUpdate(ctx, upd)
		if gotName != "demo" || gotLimit != 7 {
			t.Fatalf("unexpected args: %s %d", gotName, gotLimit)
		}
		want := "History limit for project 'demo' set to 7."
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != want {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})
}

func TestPendingClearHistory(t *testing.T) {
	t.Parallel()
	key := PendingKey{ChatID: 1, TopicID: 0, UserID: 1}

	t.Run("cancel", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.pending.Set(ctx, key, PendingAction{Kind: PendingKindClearHist, Project: "demo"}); err != nil {
			t.Fatalf("pending.Set: %v", err)
		}
		called := false
		env.store.clearProjectHistory = func(_ context.Context, _ string) (int, error) { called = true; return 0, nil }
		upd := &models.Update{Message: &models.Message{Text: "no", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		env.h.HandleUpdate(ctx, upd)
		if called {
			t.Fatal("ClearProjectHistory should not be called")
		}
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != "Cancelled." {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("error", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.pending.Set(ctx, key, PendingAction{Kind: PendingKindClearHist, Project: "demo"}); err != nil {
			t.Fatalf("pending.Set: %v", err)
		}
		env.store.clearProjectHistory = func(_ context.Context, _ string) (int, error) { return 0, fmt.Errorf("boom") }
		upd := &models.Update{Message: &models.Message{Text: "confirm", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		env.h.HandleUpdate(ctx, upd)
		if sent := env.bot.snapshotSent(); len(sent) != 1 || !strings.Contains(sent[0], "Clear error: boom") {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.pending.Set(ctx, key, PendingAction{Kind: PendingKindClearHist, Project: "demo"}); err != nil {
			t.Fatalf("pending.Set: %v", err)
		}
		var gotName string
		env.store.clearProjectHistory = func(_ context.Context, name string) (int, error) {
			gotName = name
			return 3, nil
		}
		upd := &models.Update{Message: &models.Message{Text: "confirm", Chat: models.Chat{ID: 1}, From: &models.User{ID: 1}}}
		env.h.HandleUpdate(ctx, upd)
		if gotName != "demo" {
			t.Fatalf("unexpected name: %s", gotName)
		}
		want := "Cleared 3 messages from project 'demo'."
		if sent := env.bot.snapshotSent(); len(sent) != 1 || sent[0] != want {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})
}

func TestPendingState_ScopedByThreadAndUserAndOverwrites(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := newTestEnv(t)
	if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
		t.Fatalf("save project: %v", err)
	}

	// Private chat pending prompt does not swallow message in another chat/topic.
	privateCmd := &models.Update{Message: &models.Message{
		Text:     "/setmodel demo",
		Entities: []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Offset: 0, Length: len("/setmodel")}},
		Chat:     models.Chat{ID: 10},
		From:     &models.User{ID: 1},
	}}
	env.h.HandleUpdate(ctx, privateCmd)

	groupMsg := &models.Update{Message: &models.Message{
		Text:            "not-a-model",
		Chat:            models.Chat{ID: 20},
		MessageThreadID: 5,
		From:            &models.User{ID: 1},
	}}
	env.h.HandleUpdate(ctx, groupMsg)
	if act, ok := env.pending.peek(PendingKey{ChatID: 10, TopicID: 0, UserID: 1}); !ok || act.Kind != PendingKindModel {
		t.Fatalf("private pending prompt should remain untouched, got %+v %v", act, ok)
	}

	// Second /set* command in the same (chatID, topicID, userID) replaces the first cleanly.
	privateRuleCmd := &models.Update{Message: &models.Message{
		Text:     "/setrule demo",
		Entities: []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Offset: 0, Length: len("/setrule")}},
		Chat:     models.Chat{ID: 10},
		From:     &models.User{ID: 1},
	}}
	env.h.HandleUpdate(ctx, privateRuleCmd)

	reply := &models.Update{Message: &models.Message{
		Text: "be concise",
		Chat: models.Chat{ID: 10},
		From: &models.User{ID: 1},
	}}
	env.h.HandleUpdate(ctx, reply)

	instr, err := env.rawStore.LoadProjectInstruction(ctx, "demo")
	if err != nil || instr != "be concise" {
		t.Fatalf("expected instruction 'be concise', got %q (err=%v)", instr, err)
	}
	if _, err := env.rawStore.LoadProjectModel(ctx, "demo"); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for model when /setrule replaced /setmodel, got %v", err)
	}

	// Concurrent /set* commands across users pass -race cleanly.
	var wg sync.WaitGroup
	for uid := int64(1); uid <= 10; uid++ {
		wg.Add(1)
		go func(id int64) {
			defer wg.Done()
			u := &models.Update{Message: &models.Message{
				Text:     "/setmodel demo",
				Entities: []models.MessageEntity{{Type: models.MessageEntityTypeBotCommand, Offset: 0, Length: len("/setmodel")}},
				Chat:     models.Chat{ID: 100},
				From:     &models.User{ID: id},
			}}
			env.h.HandleUpdate(ctx, u)
		}(uid)
	}
	wg.Wait()
}

func TestMemoryPendingStore_CRUDAndCancelledContext(t *testing.T) {
	t.Parallel()
	// Zero-value MemoryPendingStore must be usable without panic.
	var store MemoryPendingStore
	ctx := context.Background()
	key := PendingKey{ChatID: 1, TopicID: 2, UserID: 3}

	has, err := store.Has(ctx, key)
	if err != nil || has {
		t.Fatalf("Has on empty = (%v, %v), want (false, nil)", has, err)
	}
	if err := store.Set(ctx, key, PendingAction{Kind: PendingKindModel, Project: "p1"}); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := store.Set(ctx, key, PendingAction{Kind: PendingKindRule, Project: "p2"}); err != nil {
		t.Fatalf("Set overwrite: %v", err)
	}
	has, err = store.Has(ctx, key)
	if err != nil || !has {
		t.Fatalf("Has after Set = (%v, %v), want (true, nil)", has, err)
	}
	act, ok, err := store.Take(ctx, key)
	if err != nil || !ok || act.Kind != PendingKindRule || act.Project != "p2" {
		t.Fatalf("Take = (%+v, %v, %v), want rule/p2", act, ok, err)
	}
	_, ok, err = store.Take(ctx, key)
	if err != nil || ok {
		t.Fatalf("second Take = (%v, %v), want (false, nil)", ok, err)
	}

	cancelledCtx, cancel := context.WithCancel(ctx)
	cancel()
	if err := store.Set(cancelledCtx, key, PendingAction{Kind: PendingKindModel, Project: "p1"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Set(cancelled) = %v, want context.Canceled", err)
	}
	if _, err := store.Has(cancelledCtx, key); !errors.Is(err, context.Canceled) {
		t.Fatalf("Has(cancelled) = %v, want context.Canceled", err)
	}
	if _, _, err := store.Take(cancelledCtx, key); !errors.Is(err, context.Canceled) {
		t.Fatalf("Take(cancelled) = %v, want context.Canceled", err)
	}
}

func TestPendingStore_ErrorPathsFailSafe(t *testing.T) {
	t.Parallel()

	t.Run("Set error reports failure and does not prompt", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		env.pending.setErr = errors.New("redis down")

		env.h.HandleUpdate(ctx, cmdUpdate("/setmodel demo"))
		sent := env.bot.snapshotSent()
		if len(sent) != 1 || !strings.Contains(sent[0], "Failed to start action: redis down") {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})

	t.Run("Take error fails safe without forwarding to ChatGPT", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		env := newTestEnv(t)
		if err := env.rawStore.SaveProject(ctx, "demo"); err != nil {
			t.Fatalf("save project: %v", err)
		}
		if err := env.rawStore.MapTopic(ctx, 1, 0, "demo"); err != nil {
			t.Fatalf("map topic: %v", err)
		}
		env.pending.takeErr = errors.New("redis timeout")
		aiCalled := false
		env.ai.createResponse = func(_ context.Context, _ responses.ResponseNewParams) (string, error) {
			aiCalled = true
			return "should not happen", nil
		}

		upd := &models.Update{Message: &models.Message{
			Text: "confirm",
			Chat: models.Chat{ID: 1},
			From: &models.User{ID: 1},
		}}
		env.h.HandleUpdate(ctx, upd)
		if aiCalled {
			t.Fatal("AI client should not be called when PendingStore.Take fails")
		}
		sent := env.bot.snapshotSent()
		if len(sent) != 1 || !strings.Contains(sent[0], "Failed to process pending action: redis timeout") {
			t.Fatalf("unexpected messages: %v", sent)
		}
	})
}
