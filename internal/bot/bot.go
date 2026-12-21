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

	logger.Info().Msg("starting bot")

	store, err := storage.Open(cfg.DBPath)
	if err != nil {
		return fmt.Errorf("open storage %q: %w", cfg.DBPath, err)
	}
	defer func() {
		if closeErr := store.Close(); closeErr != nil {
			logger.Error().Err(closeErr).Msg("failed to close storage")
		}
	}()

	aiClient, err := handler.NewOpenAIClient(cfg.ChatGPTKey)
	if err != nil {
		return fmt.Errorf("create openai client: %w", err)
	}

	var dispatcher *handler.Dispatcher
	opts := []tg.Option{
		tg.WithSkipGetMe(),
		tg.WithWorkers(1),
		tg.WithNotAsyncHandlers(),
		tg.WithDefaultHandler(func(ctx context.Context, _ *tg.Bot, upd *models.Update) {
			dispatcher.Dispatch(ctx, upd)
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

	h, err := handler.New(handler.Deps{
		Bot:           b,
		Store:         store,
		AI:            aiClient,
		Logger:        logger,
		BotUsername:   me.Username,
		AllowedUsers:  cfg.AllowedUsers,
		AllowAllUsers: cfg.AllowAllUsers,
		WebSearchLocation: handler.WebSearchLocation{
			City:     cfg.WebSearchLocation.City,
			Country:  cfg.WebSearchLocation.Country,
			Timezone: cfg.WebSearchLocation.Timezone,
		},
	})
	if err != nil {
		return fmt.Errorf("create handler: %w", err)
	}
	dispatcher = handler.NewDispatcher(h)

	logger.Info().Str("event", "bot_start").Str("username", me.Username).Msg("bot started")

	b.Start(ctx)
	dispatcher.Wait()
	return nil
}
