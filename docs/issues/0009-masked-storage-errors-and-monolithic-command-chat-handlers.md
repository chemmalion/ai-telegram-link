# Issue 0009: Masked Storage Errors, Misleading Zero-Value Replies & Monolithic Handlers

- **Severity:** Medium
- **Status:** Open
- **Area:** `internal/handler` (`commands.go`, `pending.go`, `chat.go`)
- **Source:** Round 2 Design Review (2026-12-22)
- **Discovery Anchor:** `4bd6002`

## Locations

- `internal/handler/commands.go` (`handleCommand` — 325 LOC)
- `internal/handler/chat.go` (`handleChat` — 393 LOC)
- `internal/handler/pending.go` (`handlePending`)

## Problem & Impact

1. **Swallowed storage errors on `ProjectExists`:** 13 command branches treat any storage or context error identically to a missing project (`err != nil || !exists` -> `"Project not found."`) without logging the error.
2. **Misleading zero-value replies on read failure:** 6 read commands (`/websearch`, `/reasoning`, `/transcribe`, `/history`, `/clearhistory`, `/listprojects`) log a warning on store error and continue to send zero-value output (e.g., `"Web search for project 'x' is ."`, or arming `/clearhistory` with `"The 0 messages will be removed..."`). `/historymessages` silently reports `"No stored messages."` without logging the error.
3. **Inconsistent error boundary:** Write failures in `commands.go` and `pending.go` leak raw `err.Error()` (internal `bbolt` details) directly to Telegram while `chat.go` sends generic user messages.
4. **Monolithic procedural functions:** `handleCommand` (325 lines) and `handleChat` (393 lines) repeat boilerplate across branches and mix many responsibilities, making changes error-prone.

## Direction / Fix Sketch

- Extract a small `requireProject(ctx, log, chatID, topicID, cmd, args) (string, bool)` helper in `commands.go` that separates storage errors (logged + generic user error) from `!exists` (`"Project not found."`).
- Abort read commands cleanly on store error instead of replying with empty/zero values; log internal errors once and send consistent, non-leaky user messages.
- Decompose `handleChat` into focused unexported helpers (media/audio prep, prompt assembly, OpenAI + progress polling, chunked reply + history persistence).

## References

- [Go Guidelines](../guidelines.md#3-error-handling--outbound-http)
- `uber-go/guide`, `tailscale/tailscale` ([Benchmark References](../references.md))

## Acceptance Criteria

- [ ] Store errors in `ProjectExists` and read commands are logged and produce a clear failure reply rather than `"Project not found."` or zero-value output.
- [ ] Raw internal storage error strings are not leaked to Telegram replies (consistent across commands, pending handlers, and chat).
- [ ] Unit tests cover store error paths on read/write commands and `ProjectExists`.
