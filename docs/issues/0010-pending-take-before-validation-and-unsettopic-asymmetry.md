# Issue 0010: Destructive `pending.Take` Before Validation & `/unsettopic` Asymmetry

- **Severity:** Medium
- **Status:** Open
- **Area:** `internal/handler` (`pending.go`, `commands.go`)
- **Source:** Round 2 Design Review (2026-12-22)
- **Discovery Anchor:** `4bd6002`

## Locations

- `internal/handler/pending.go` (`Handler.handlePending`, `PendingStore`)
- `internal/handler/commands.go` (`handleCommand`: `settopic`, `unsettopic`)

## Problem & Impact

1. **Typo destroys pending state:** `handlePending` calls `h.pending.Take(ctx, pKey)` (destructive delete) *before* validating user input. If a user enters an invalid value for `/setwebsearch`, `/setreasoning`, `/settranscribe`, or `/sethistorylimit`, the bot prompts `"Please enter one of: ..."`, but the pending state is already gone—so their corrected follow-up message gets routed to ChatGPT instead of saving the setting.
2. **`/unsettopic` vs `/settopic` asymmetry:** `/settopic` allows mapping `topicID == 0` (the General topic or a non-topic chat/DM), whereas `/unsettopic` rejects `topicID == 0` with `"Must be in a topic thread."`, making a `topicID == 0` mapping impossible to unmap via command.
3. **No `/cancel` command:** Users have no explicit way to abort an abandoned 2-step `/set*` prompt other than sending an arbitrary reply (complements [Issue 0015](0015-pending-store-expiration-ttl.md)).

## Direction / Fix Sketch

- Keep pending state intact on validation error (either re-`Set` on invalid input, or check/validate before deleting) and add a `/cancel` command that clears any pending action for `pKey`.
- Align `/unsettopic` with `/settopic`: allow unmapping `topicID == 0` when a mapping exists (or consistently enforce topic-only rules if intended; check compatibility with existing DM/General-topic usage).

## References

- [Issue 0015: `PendingStore` Expiration TTL](0015-pending-store-expiration-ttl.md)
- `internal/handler/pending.go`, `internal/handler/commands.go`

## Acceptance Criteria

- [ ] Sending an invalid value during `/setwebsearch`, `/setreasoning`, `/settranscribe`, or `/sethistorylimit` keeps the pending prompt active so the next valid reply succeeds.
- [ ] `/cancel` clears an active pending prompt and reports when none is active.
- [ ] Any chat/topic that can be mapped via `/settopic` can also be unmapped via `/unsettopic`.
