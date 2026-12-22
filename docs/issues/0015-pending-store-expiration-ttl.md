# Issue 0015: `PendingStore` Expiration TTL for Abandoned 2-Step Prompts

- **Severity:** Backlog
- **Status:** Open
- **Area:** `internal/handler` (`pending.go`)
- **Source:** Migrated Backlog (originally in `docs/README.md`)
- **Discovery Anchor:** `4bd6002`

## Locations

- `internal/handler/pending.go` (`PendingStore`, `MemoryPendingStore`)

## Problem & Impact

Two-step interactive `/set*` commands (`/setmodel`, `/setrule`, `/setwebsearch`, `/setreasoning`, `/settranscribe`, `/sethistorylimit`, `/clearhistory`) store pending state in `MemoryPendingStore` with no expiration. If a user starts a command and walks away, a normal message sent hours or days later will unexpectedly be consumed as the reply to the stale pending action.

## Direction / Fix Sketch

- Add configurable TTL expiration (and an injectable clock for deterministic tests) to `MemoryPendingStore` so expired entries are ignored/cleaned up on `Has` and `Take`.
- Pairs naturally with [Issue 0010](0010-pending-take-before-validation-and-unsettopic-asymmetry.md) (`/cancel` and non-destructive validation).

## References

- [Issue 0010](0010-pending-take-before-validation-and-unsettopic-asymmetry.md)
- `internal/handler/pending.go`

## Acceptance Criteria

- [ ] Pending actions expire cleanly after the configured TTL without leaking memory.
- [ ] Deterministic unit tests verify active vs. expired behavior using an injected clock (no `time.Sleep`).
