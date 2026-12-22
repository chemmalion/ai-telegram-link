// Package config loads and validates runtime configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	// DefaultDBPath is the default BoltDB file path when TBOT_DB_PATH is unset.
	DefaultDBPath = "bot.db"
	// DefaultLogLevel is the default structured log level when LOG_LEVEL is unset.
	DefaultLogLevel = "info"
)

// Environment variable names read by LoadFunc.
// Must stay in sync with env.example and docker-compose.yml.
const (
	envTelegramKey       = "TBOT_TELEGRAM_KEY"
	envChatGPTKey        = "TBOT_CHATGPT_KEY"
	envAllowedUserIDs    = "TBOT_ALLOWED_USER_IDS"
	envAllowAllUsers     = "TBOT_ALLOW_ALL_USERS"
	envWebSearchCity     = "TBOT_WEBSEARCH_CITY"
	envWebSearchCountry  = "TBOT_WEBSEARCH_COUNTRY"
	envWebSearchTimezone = "TBOT_WEBSEARCH_TIMEZONE"
	envDBPath            = "TBOT_DB_PATH"
	envLogLevel          = "LOG_LEVEL"
)

// WebSearchLocation holds optional approximate user location fields passed to OpenAI web search.
type WebSearchLocation struct {
	City     string
	Country  string
	Timezone string
}

// Config holds validated runtime configuration for the bot.
type Config struct {
	TelegramKey       string
	ChatGPTKey        string
	AllowedUsers      map[int64]bool
	AllowAllUsers     bool
	WebSearchLocation WebSearchLocation
	DBPath            string
	LogLevel          string
}

// Load reads and validates configuration from process environment variables.
func Load() (Config, error) {
	return LoadFunc(os.Getenv)
}

// LoadFunc reads and validates configuration using the supplied lookup function.
func LoadFunc(getenv func(string) string) (Config, error) {
	if getenv == nil {
		getenv = os.Getenv
	}

	telegramKey := strings.TrimSpace(getenv(envTelegramKey))
	if telegramKey == "" {
		return Config{}, errors.New("TBOT_TELEGRAM_KEY env var is required")
	}

	chatGPTKey := strings.TrimSpace(getenv(envChatGPTKey))
	if chatGPTKey == "" {
		return Config{}, errors.New("TBOT_CHATGPT_KEY env var is required")
	}

	allowedUsers, allowAll, err := ParseAllowedUsers(
		getenv(envAllowedUserIDs),
		getenv(envAllowAllUsers),
	)
	if err != nil {
		return Config{}, err
	}

	dbPath := strings.TrimSpace(getenv(envDBPath))
	if dbPath == "" {
		dbPath = DefaultDBPath
	}

	logLevel := strings.ToLower(strings.TrimSpace(getenv(envLogLevel)))
	if logLevel == "" {
		logLevel = DefaultLogLevel
	}

	cfg := Config{
		TelegramKey:   telegramKey,
		ChatGPTKey:    chatGPTKey,
		AllowedUsers:  allowedUsers,
		AllowAllUsers: allowAll,
		WebSearchLocation: WebSearchLocation{
			City:     strings.TrimSpace(getenv(envWebSearchCity)),
			Country:  strings.TrimSpace(getenv(envWebSearchCountry)),
			Timezone: strings.TrimSpace(getenv(envWebSearchTimezone)),
		},
		DBPath:   dbPath,
		LogLevel: logLevel,
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// ParseAllowedUsers parses TBOT_ALLOWED_USER_IDS and TBOT_ALLOW_ALL_USERS with fail-closed validation.
func ParseAllowedUsers(idsRaw, allowAllRaw string) (map[int64]bool, bool, error) {
	allowAllTrim := strings.TrimSpace(allowAllRaw)
	var allowAll bool
	switch strings.ToLower(allowAllTrim) {
	case "", "false":
		allowAll = false
	case "true":
		allowAll = true
	default:
		return nil, false, fmt.Errorf("invalid TBOT_ALLOW_ALL_USERS value %q (expected true or false)", allowAllTrim)
	}

	idsEnv := strings.TrimSpace(idsRaw)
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

// Validate checks that all required fields and invariants on Config are satisfied.
func (c Config) Validate() error {
	if strings.TrimSpace(c.TelegramKey) == "" {
		return errors.New("TBOT_TELEGRAM_KEY env var is required")
	}
	if strings.TrimSpace(c.ChatGPTKey) == "" {
		return errors.New("TBOT_CHATGPT_KEY env var is required")
	}
	if c.AllowAllUsers && len(c.AllowedUsers) > 0 {
		return errors.New("TBOT_ALLOW_ALL_USERS=true cannot be combined with TBOT_ALLOWED_USER_IDS")
	}
	if !c.AllowAllUsers {
		active := 0
		for id, allowed := range c.AllowedUsers {
			if id <= 0 {
				return fmt.Errorf("invalid user id %d in allowed users", id)
			}
			if allowed {
				active++
			}
		}
		if active == 0 {
			return errors.New("TBOT_ALLOWED_USER_IDS must contain at least one numeric user ID (or set TBOT_ALLOW_ALL_USERS=true)")
		}
	}
	if strings.TrimSpace(c.DBPath) == "" {
		return errors.New("TBOT_DB_PATH must not be empty")
	}
	if !isValidLogLevel(c.LogLevel) {
		return fmt.Errorf("invalid LOG_LEVEL %q (expected trace, debug, info, warn, error, fatal, panic, or disabled)", c.LogLevel)
	}
	return nil
}

func isValidLogLevel(level string) bool {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "trace", "debug", "info", "warn", "error", "fatal", "panic", "disabled":
		return true
	default:
		return false
	}
}
