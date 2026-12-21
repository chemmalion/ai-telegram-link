# Issue 0016: Telegram `setMyCommands` Startup Registration

- **Severity:** Backlog
- **Status:** Open
- **Area:** `internal/bot` & `internal/handler` (Telegram command discovery)
- **Source:** Migrated Backlog (originally in `docs/README.md`)
- **Discovery Anchor:** `4bd6002`

## Locations

- `internal/bot/bot.go` (`run`)
- `internal/handler/commands.go` (command list)

## Problem & Impact

Bot commands are not currently registered with Telegram via `setMyCommands` at startup, so Telegram clients (especially in group chats with multiple bots) do not provide native `/cmd@YourBot` autocomplete hints automatically.

## Direction / Fix Sketch

- Define a single authoritative command metadata table (name + short description) and register it via `b.SetMyCommands(ctx, ...)` on startup (logging a non-fatal warning on failure so transient Telegram API issues do not block startup).
- Tie the registered command list to `handleCommand` with a shared unit test per [ADR-0007](../adr/0007-single-source-of-truth-and-go-pragmatic-deduplication.md).

## References

- [ADR-0007: Single Source of Truth & Go-Pragmatic Deduplication](../adr/0007-single-source-of-truth-and-go-pragmatic-deduplication.md)
- `README.md` (Usage command list)

## Acceptance Criteria

- [ ] Startup calls `SetMyCommands` with the authoritative command list (non-fatal warning on error).
- [ ] Shared unit test ensures the registered command list stays in lockstep with supported commands in `internal/handler/commands.go`.
