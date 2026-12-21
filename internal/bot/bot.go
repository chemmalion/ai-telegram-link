// Package bot wires and runs the long-polling Telegram bot runtime.
package bot

import (
	"context"
	"fmt"

	tg "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/rs/zerolog"

	"telegram-chatgpt-bot/internal/config"
	"telegram-chatgpt-bot/internal/handler"
	"telegram-chatgpt-bot/internal/logging"
	"telegram-chatgpt-bot/internal/storage"
)

// Run wires dependencies and runs the long-polling Telegram bot until ctx is cancelled
// or startup fails.
func Run(ctx context.Context, cfg config.Config, logger zerolog.Logger) error {
	return run(ctx, cfg, logger)
}

func run(ctx context.Context, cfg config.Config, logger zerolog.Logger, extraOpts ...tg.Option) error {
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("invalid config: %w", err)
	}

	// Transitional Phase 3A bridges (removed in Phase 3B when handler.Handler injects deps).
	logging.SetDefault(logger)
	if err := handler.Configure(handler.LegacyConfig{
		ChatGPTKey:        cfg.ChatGPTKey,
		AllowedUsers:      cfg.AllowedUsers,
		AllowAllUsers:     cfg.AllowAllUsers,
		WebSearchCity:     cfg.WebSearchLocation.City,
		WebSearchCountry:  cfg.WebSearchLocation.Country,
		WebSearchTimezone: cfg.WebSearchLocation.Timezone,
	}); err != nil {
		return fmt.Errorf("configure handler: %w", err)
	}

	logger.Info().Msg("starting bot")

	store, err := storage.Open(cfg.DBPath)
	if err != nil {
		return fmt.Errorf("open storage %q: %w", cfg.DBPath, err)
	}
	storage.SetDefault(store)
	defer func() {
		storage.SetDefault(nil)
		if closeErr := store.Close(); closeErr != nil {
			logger.Error().Err(closeErr).Msg("failed to close storage")
		}
	}()

	dispatcher := handler.NewDispatcher()
	opts := []tg.Option{
		tg.WithSkipGetMe(),
		tg.WithWorkers(1),
		tg.WithNotAsyncHandlers(),
		tg.WithDefaultHandler(func(ctx context.Context, b *tg.Bot, upd *models.Update) {
			dispatcher.Dispatch(ctx, b, upd)
		}),
	}
	opts = append(opts, extraOpts...)

	b, err := tg.New(cfg.TelegramKey, opts...)
	if err != nil {
		return fmt.Errorf("create telegram bot: %w", err)
	}

	me, err := b.GetMe(ctx)
	if err != nil {
		return fmt.Errorf("get bot info: %w", err)
	}
	handler.SetBotUsername(me.Username)
	logger.Info().Str("event", "bot_start").Str("username", me.Username).Msg("bot started")

	b.Start(ctx)
	dispatcher.Wait()
	return nil
}
