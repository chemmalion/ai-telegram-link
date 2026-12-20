package bot

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	tg "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"telegram-chatgpt-bot/internal/handler"
	"telegram-chatgpt-bot/internal/logging"
	"telegram-chatgpt-bot/internal/storage"
)

// Run starts the Telegram bot and listens for updates.
func Run() {
	logging.Init()
	if err := handler.Init(); err != nil {
		logging.Log.Fatal().Err(err).Msg("handler init")
	}
	logging.Log.Info().Msg("starting bot")

	// initialize storage
	if err := storage.Init("bot.db"); err != nil {
		logging.Log.Fatal().Err(err).Msg("storage init")
	}
	defer func() {
		if err := storage.Close(); err != nil {
			logging.Log.Error().Err(err).Msg("failed to close storage")
		}
	}()

	// create Telegram API client
	botToken := os.Getenv("TBOT_TELEGRAM_KEY")
	if botToken == "" {
		logging.Log.Fatal().Msg("TBOT_TELEGRAM_KEY env var is required")
	}

	dispatcher := handler.NewDispatcher()
	b, err := tg.New(
		botToken,
		tg.WithWorkers(1),
		tg.WithNotAsyncHandlers(),
		tg.WithDefaultHandler(func(ctx context.Context, b *tg.Bot, upd *models.Update) {
			dispatcher.Dispatch(ctx, b, upd)
		}),
	)
	if err != nil {
		logging.Log.Fatal().Err(err).Msg("failed to create bot")
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	me, err := b.GetMe(ctx)
	if err != nil {
		logging.Log.Fatal().Err(err).Msg("failed to get bot info")
	}
	handler.SetBotUsername(me.Username)
	logging.Log.Info().Str("event", "bot_start").Str("username", me.Username).Msg("bot started")

	b.Start(ctx)
	dispatcher.Wait()
}
