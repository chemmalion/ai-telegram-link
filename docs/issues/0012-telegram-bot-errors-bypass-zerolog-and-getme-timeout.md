# Issue 0012: `go-telegram/bot` Errors Bypass `zerolog` JSON Logs & No `GetMe` Startup Timeout

- **Severity:** Low
- **Status:** Open
- **Area:** `internal/bot` (runtime observability & startup)
- **Source:** Round 2 Design Review (2026-12-22)
- **Discovery Anchor:** `4bd6002`

## Locations

- `internal/bot/bot.go` (`run`, `tg.New`, `b.GetMe`)

## Problem & Impact

1. `tg.New` does not pass `tg.WithErrorsHandler(...)`, so Telegram polling and transport errors fall back to `go-telegram/bot`'s `defaultErrorsHandler`, which writes plain text via stdlib `log.Printf("[TGBOT] [ERROR] %v", err)` instead of structured `zerolog` JSON—breaking CloudWatch `awslogs` JSON uniformity.
2. `b.GetMe(ctx)` relies on the root `ctx` with no bounded startup timeout beyond `go-telegram/bot`'s 60-second default poll HTTP timeout.

## Direction / Fix Sketch

- Pass `tg.WithErrorsHandler(func(err error) { logger.Error().Err(err).Str("event", "telegram_poll_error").Msg("telegram bot error") })` to `tg.New`.
- Wrap `b.GetMe` with a bounded startup timeout (e.g., `15 * time.Second`) derived from `ctx`.

## References

- [ADR-0005: Explicit Constructor-Injected `zerolog` Logging](../adr/0005-explicit-constructor-injected-zerolog-logging.md)
- [Go Guidelines](../guidelines.md#5-structured-logging-zerolog)

## Acceptance Criteria

- [ ] Telegram polling errors are emitted as structured JSON via the injected `zerolog.Logger`.
- [ ] `GetMe` fails fast within a bounded startup timeout when Telegram API stalls.
- [ ] Covered by unit tests in `internal/bot/bot_test.go`.
