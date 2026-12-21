# Issue 0008: History Error Pollution, Non-Atomic Writes, Missing Edit Fallback & Stale Limit

- **Severity:** Medium
- **Status:** Open
- **Area:** `internal/handler` & `internal/storage` (history lifecycle)
- **Source:** Round 2 Design Review (2026-12-22)
- **Discovery Anchor:** `4bd6002`

## Locations

- `internal/handler/chat.go` (`handleChat` history load, save, error path, and progress-edit reply path)
- `internal/handler/pending.go` (`PendingKindHistLimit`)
- `internal/storage/storage.go` (`AddHistoryMessage`, `TrimProjectHistory`)

## Problem & Impact

1. **Polluting LLM history with API errors:** On OpenAI error, `handleChat` persists `"OpenAI error: ..."` as an `assistant` message in project history, feeding transient error text back into future prompts as assistant dialogue.
2. **Stale history after lowering limit:** `/sethistorylimit` saves a lower limit without trimming existing entries, and `handleChat` sends *all* stored messages from `LoadProjectHistory` on the next turn regardless of `limit`.
3. **Non-atomic multi-tx writes & aborted delivery:** User history writes up to 3 separate `bbolt.Update` transactions (`fsync`s) *before* OpenAI responds and without trimming. If `ctx` cancels or `EditMessageText` fails on chunk 0, `handleChat` returns without falling back to `SendMessage` and without saving assistant history or trimming.

## Direction / Fix Sketch

- Stop saving OpenAI transport/API errors as assistant dialogue in history.
- Clamp loaded history in `handleChat` to the most recent `limit` entries (and optionally trim in `SaveHistoryLimit` when lowering to a positive limit).
- Fall back to `SendMessage` if editing the initial progress message fails.
- Combine batch history append + trim into one atomic `bbolt.Update` method (e.g., `AppendAndTrimHistory`). **Important `bbolt` nuance:** inside a dirty write transaction, count keys via cursor rather than `Bucket.Stats().KeyN` (which walks committed pages only).

## References

- [Go Guidelines](../guidelines.md#4-storage-goetcdiobbolt)
- `etcd-io/bbolt` ([Benchmark References](../references.md))

## Acceptance Criteria

- [ ] OpenAI errors are returned to Telegram without being saved as assistant history.
- [ ] Lowering `/sethistorylimit` never sends more than `limit` prior messages to OpenAI on the next turn.
- [ ] Failing `EditMessageText` on chunk 0 falls back cleanly to `SendMessage`.
- [ ] Batch append+trim is atomic and verified with a unit test covering dirty-tx trimming in `storage_test.go`.
