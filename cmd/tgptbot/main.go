// Package main is the entrypoint for the long-polling Telegram ChatGPT bot binary.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"telegram-chatgpt-bot/internal/bot"
	"telegram-chatgpt-bot/internal/config"
	"telegram-chatgpt-bot/internal/logging"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		logger := logging.New(config.DefaultLogLevel, os.Stderr)
		logger.Error().Err(err).Msg("load config")
		os.Exit(1)
	}

	logger := logging.New(cfg.LogLevel, os.Stdout)
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if err := bot.Run(ctx, cfg, logger); err != nil {
		logger.Error().Err(err).Msg("bot stopped with error")
		os.Exit(1)
	}
}
