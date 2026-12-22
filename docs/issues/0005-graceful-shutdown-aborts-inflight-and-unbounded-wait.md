# Issue 0005: Graceful Shutdown Aborts In-Flight OpenAI Calls Immediately and Has Unbounded `Wait()`

- **Severity:** High
- **Status:** Open
- **Area:** `internal/bot` (runtime lifecycle & graceful shutdown)
- **Source:** Round 2 Design Review (2026-12-22)
- **Discovery Anchor:** `4bd6002`

## Locations

- `internal/bot/bot.go` (`run`, `b.Start(ctx)`, `dispatcher.Wait()`)
- `cmd/tgptbot/main.go` (`signal.NotifyContext`)

## Problem & Impact

`bot.Run` passes the same `ctx` from `signal.NotifyContext` to both `b.Start(ctx)` (Telegram long-polling) and every handler call dispatched by `Dispatcher.Dispatch(ctx, upd)`:

1. When `SIGTERM` arrives (Docker stop / redeploy), polling stops and **all in-flight OpenAI calls and Telegram replies are cancelled at the exact same millisecond**, leaving orphaned `"Waiting Xs for ChatGPT answer..."` messages in Telegram and unpaired user history.
2. `dispatcher.Wait()` has no upper-bound drain timeout or shutdown logging. If any worker blocks past Docker's stop grace period (default 10s), `SIGKILL` kills the process before `defer store.Close()` runs.

## Direction / Fix Sketch

- Separate the **polling context** (cancelled immediately on `SIGINT`/`SIGTERM` so no new updates are fetched) from the **worker/drain context** (derived from `context.Background()` with a configurable bounded shutdown grace timeout started once `b.Start` exits, e.g., 8s or configurable via `Config`).
- Wait for `dispatcher.Wait()` with a `select` on the drain deadline, log shutdown start/completion/timeout cleanly, and ensure `defer store.Close()` always runs before exit.

## References

- [System Invariants](../invariants.md#7-context-propagation-concurrency-safety--nullable-telegram-guards)
- `ardanlabs/service`, `golang/pkgsite` ([Benchmark References](../references.md))

## Acceptance Criteria

- [ ] On `SIGTERM`, long-polling stops immediately while already-dispatched handlers receive a bounded grace window to finish replying and persist history.
- [ ] Once the grace window expires, remaining handlers are cancelled and `bot.Run` exits cleanly after closing `bbolt`.
- [ ] Unit test in `internal/bot/bot_test.go` verifies in-flight update completion during graceful shutdown and bounded timeout behavior when a handler hangs.
