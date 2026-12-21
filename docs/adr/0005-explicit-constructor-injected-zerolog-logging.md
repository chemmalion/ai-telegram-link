# ADR-0005: Explicit Constructor-Injected `zerolog` Logging

- **Status:** Accepted
- **Category:** Architecture
- **Date:** 2026-12-22
- **References:** `prometheus/prometheus`, `tailscale/tailscale`, `benbjohnson/wtf` ([docs/references.md](../references.md)), [Issue 0012](../issues/0012-telegram-bot-errors-bypass-zerolog-and-getme-timeout.md), [Issue 0014](../issues/0014-ops-scripts-readme-and-logger-value-hygiene.md)

> Note: This ADR is a snapshot of current rationale, not an eternal constraint. Supersede it whenever evolving service reality favors a better design.

## Context

Production runs in Docker with the AWS CloudWatch `awslogs` driver, where structured JSON logs with per-update correlation (`trace_id`, `user_id`, `event`, `project`) are essential for debugging. Earlier iterations used a global `logging.Log` singleton and a buggy `logging.Ctx(ctx)` fallback that silently returned a disabled logger when unset.

## Decision

- Construct `zerolog.Logger` explicitly via `logging.New(level, w)` in `cmd/tgptbot/main.go` (defaulting `nil` writer safely to `io.Discard` and formatting timestamps as `RFC3339`).
- Inject `zerolog.Logger` through constructors (`bot.Run`, `handler.Deps`) rather than storing loggers in package globals or hiding them inside `context.Context`.
- Derive request-scoped child loggers with `logging.WithTrace(logger)` at update entry and pass them explicitly to helpers.

## Consequences

- **Positive:** Eliminates global state and silent noop-logger bugs, keeps tests clean (`zerolog.Nop()` or per-test `bytes.Buffer` under `t.Parallel()`), and makes structured log ownership explicit.
- **Negative / Trade-offs:** Internal helper functions accept an extra logger parameter; remaining polish items include passing `zerolog.Logger` by value instead of `*zerolog.Logger` ([Issue 0014](../issues/0014-ops-scripts-readme-and-logger-value-hygiene.md)) and routing `go-telegram/bot` errors through `zerolog` ([Issue 0012](../issues/0012-telegram-bot-errors-bypass-zerolog-and-getme-timeout.md)).

## Revisit Triggers

- Adopting OpenTelemetry (`log/slog` + OTel bridge) or migrating off `zerolog` to Go's standard `log/slog`.
