package config

import (
	"reflect"
	"strings"
	"testing"
)

func envLookup(values map[string]string) func(string) string {
	return func(key string) string {
		return values[key]
	}
}

// Primary Spec Test for req-user-authorization-allowlist-enforcement (docs/requirements/user-authorization.md).
func TestLoadFunc_ValidMinimal(t *testing.T) {
	t.Parallel()

	cfg, err := LoadFunc(envLookup(map[string]string{
		"TBOT_TELEGRAM_KEY":     "  tg-token  ",
		"TBOT_CHATGPT_KEY":      "  sk-test  ",
		"TBOT_ALLOWED_USER_IDS": " 101 , 202 ",
	}))
	if err != nil {
		t.Fatalf("LoadFunc unexpected error: %v", err)
	}
	if cfg.TelegramKey != "tg-token" {
		t.Fatalf("TelegramKey = %q, want %q", cfg.TelegramKey, "tg-token")
	}
	if cfg.ChatGPTKey != "sk-test" {
		t.Fatalf("ChatGPTKey = %q, want %q", cfg.ChatGPTKey, "sk-test")
	}
	if cfg.AllowAllUsers {
		t.Fatal("AllowAllUsers = true, want false")
	}
	wantUsers := map[int64]bool{101: true, 202: true}
	if !reflect.DeepEqual(cfg.AllowedUsers, wantUsers) {
		t.Fatalf("AllowedUsers = %v, want %v", cfg.AllowedUsers, wantUsers)
	}
	if cfg.DBPath != DefaultDBPath {
		t.Fatalf("DBPath = %q, want %q", cfg.DBPath, DefaultDBPath)
	}
	if cfg.LogLevel != DefaultLogLevel {
		t.Fatalf("LogLevel = %q, want %q", cfg.LogLevel, DefaultLogLevel)
	}
	if cfg.WebSearchLocation != (WebSearchLocation{}) {
		t.Fatalf("WebSearchLocation = %+v, want zero value", cfg.WebSearchLocation)
	}
}

func TestLoadFunc_ValidFull(t *testing.T) {
	t.Parallel()

	cfg, err := LoadFunc(envLookup(map[string]string{
		"TBOT_TELEGRAM_KEY":       "tg-token",
		"TBOT_CHATGPT_KEY":        "sk-test",
		"TBOT_ALLOWED_USER_IDS":   "42",
		"TBOT_ALLOW_ALL_USERS":    "FALSE",
		"TBOT_WEBSEARCH_CITY":     "  Oulu  ",
		"TBOT_WEBSEARCH_COUNTRY":  " FI ",
		"TBOT_WEBSEARCH_TIMEZONE": " Europe/Helsinki ",
		"TBOT_DB_PATH":            " /data/custom.db ",
		"LOG_LEVEL":               " WARN ",
	}))
	if err != nil {
		t.Fatalf("LoadFunc unexpected error: %v", err)
	}
	if cfg.DBPath != "/data/custom.db" {
		t.Fatalf("DBPath = %q, want /data/custom.db", cfg.DBPath)
	}
	if cfg.LogLevel != "warn" {
		t.Fatalf("LogLevel = %q, want warn", cfg.LogLevel)
	}
	wantLoc := WebSearchLocation{City: "Oulu", Country: "FI", Timezone: "Europe/Helsinki"}
	if cfg.WebSearchLocation != wantLoc {
		t.Fatalf("WebSearchLocation = %+v, want %+v", cfg.WebSearchLocation, wantLoc)
	}
}

// Primary Spec Test for req-user-authorization-explicit-open-mode (docs/requirements/user-authorization.md).
func TestLoadFunc_AllowAllUsers(t *testing.T) {
	t.Parallel()

	cfg, err := LoadFunc(envLookup(map[string]string{
		"TBOT_TELEGRAM_KEY":    "tg-token",
		"TBOT_CHATGPT_KEY":     "sk-test",
		"TBOT_ALLOW_ALL_USERS": "TRUE",
	}))
	if err != nil {
		t.Fatalf("LoadFunc unexpected error: %v", err)
	}
	if !cfg.AllowAllUsers {
		t.Fatal("AllowAllUsers = false, want true")
	}
	if len(cfg.AllowedUsers) != 0 {
		t.Fatalf("AllowedUsers = %v, want empty", cfg.AllowedUsers)
	}
}

// Primary Spec Test for req-user-authorization-fail-closed-startup (docs/requirements/user-authorization.md).
func TestLoadFunc_ValidationErrors(t *testing.T) {
	t.Parallel()

	base := func(overrides map[string]string) map[string]string {
		m := map[string]string{
			"TBOT_TELEGRAM_KEY":     "tg-token",
			"TBOT_CHATGPT_KEY":      "sk-test",
			"TBOT_ALLOWED_USER_IDS": "123",
		}
		for k, v := range overrides {
			m[k] = v
		}
		return m
	}

	cases := []struct {
		name    string
		env     map[string]string
		wantErr string
	}{
		{
			name:    "missing telegram key",
			env:     base(map[string]string{"TBOT_TELEGRAM_KEY": ""}),
			wantErr: "TBOT_TELEGRAM_KEY",
		},
		{
			name:    "missing chatgpt key",
			env:     base(map[string]string{"TBOT_CHATGPT_KEY": "   "}),
			wantErr: "TBOT_CHATGPT_KEY",
		},
		{
			name:    "missing allowed user ids",
			env:     base(map[string]string{"TBOT_ALLOWED_USER_IDS": ""}),
			wantErr: "TBOT_ALLOWED_USER_IDS",
		},
		{
			name:    "placeholder absent value",
			env:     base(map[string]string{"TBOT_ALLOWED_USER_IDS": "--ABSENT--"}),
			wantErr: "invalid user id",
		},
		{
			name:    "non-numeric user id",
			env:     base(map[string]string{"TBOT_ALLOWED_USER_IDS": "123,abc"}),
			wantErr: "invalid user id",
		},
		{
			name:    "zero user id",
			env:     base(map[string]string{"TBOT_ALLOWED_USER_IDS": "0"}),
			wantErr: "invalid user id",
		},
		{
			name:    "negative user id",
			env:     base(map[string]string{"TBOT_ALLOWED_USER_IDS": "-42"}),
			wantErr: "invalid user id",
		},
		{
			name:    "empty comma segment",
			env:     base(map[string]string{"TBOT_ALLOWED_USER_IDS": "123,,456"}),
			wantErr: "empty entry",
		},
		{
			name:    "trailing comma",
			env:     base(map[string]string{"TBOT_ALLOWED_USER_IDS": "123,"}),
			wantErr: "empty entry",
		},
		{
			name:    "invalid allow all users value",
			env:     base(map[string]string{"TBOT_ALLOW_ALL_USERS": "yes"}),
			wantErr: "TBOT_ALLOW_ALL_USERS",
		},
		{
			name:    "combining allow all and allowed user ids",
			env:     base(map[string]string{"TBOT_ALLOW_ALL_USERS": "true", "TBOT_ALLOWED_USER_IDS": "123"}),
			wantErr: "cannot be combined",
		},
		{
			name:    "invalid log level",
			env:     base(map[string]string{"LOG_LEVEL": "deubg"}),
			wantErr: "LOG_LEVEL",
		},
		{
			name:    "placeholder log level",
			env:     base(map[string]string{"LOG_LEVEL": "--ABSENT--"}),
			wantErr: "LOG_LEVEL",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := LoadFunc(envLookup(tc.env))
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.wantErr)
			}
		})
	}
}

// Primary Spec Test for req-user-authorization-fail-closed-startup (docs/requirements/user-authorization.md).
func TestConfig_Validate(t *testing.T) {
	t.Parallel()

	valid := func() Config {
		return Config{
			TelegramKey:  "tg-token",
			ChatGPTKey:   "sk-test",
			AllowedUsers: map[int64]bool{7: true},
			DBPath:       DefaultDBPath,
			LogLevel:     DefaultLogLevel,
		}
	}

	if err := valid().Validate(); err != nil {
		t.Fatalf("valid config failed Validate(): %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*Config)
	}{
		{name: "empty telegram key", mutate: func(c *Config) { c.TelegramKey = "" }},
		{name: "empty chatgpt key", mutate: func(c *Config) { c.ChatGPTKey = "" }},
		{name: "empty db path", mutate: func(c *Config) { c.DBPath = "  " }},
		{name: "empty log level", mutate: func(c *Config) { c.LogLevel = "" }},
		{name: "invalid log level", mutate: func(c *Config) { c.LogLevel = "verbose" }},
		{name: "allow all with users", mutate: func(c *Config) { c.AllowAllUsers = true }},
		{name: "no active users", mutate: func(c *Config) { c.AllowedUsers = map[int64]bool{7: false} }},
		{name: "non-positive user id", mutate: func(c *Config) { c.AllowedUsers = map[int64]bool{0: true} }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := valid()
			tc.mutate(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatalf("expected Validate() error for %s", tc.name)
			}
		})
	}
}

func TestLoad_FromEnv(t *testing.T) {
	t.Setenv("TBOT_TELEGRAM_KEY", "env-tg")
	t.Setenv("TBOT_CHATGPT_KEY", "env-gpt")
	t.Setenv("TBOT_ALLOWED_USER_IDS", "555")
	t.Setenv("TBOT_ALLOW_ALL_USERS", "")
	t.Setenv("TBOT_DB_PATH", "/tmp/env.db")
	t.Setenv("LOG_LEVEL", "debug")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if cfg.TelegramKey != "env-tg" || cfg.ChatGPTKey != "env-gpt" || !cfg.AllowedUsers[555] || cfg.DBPath != "/tmp/env.db" || cfg.LogLevel != "debug" {
		t.Fatalf("unexpected cfg: %+v", cfg)
	}
}
