# Issue 0002: Missing OpenAI Request Timeout Can Deadlock Per-Thread FIFO Queue

- **Severity:** High
- **Status:** Open
- **Area:** `internal/handler` (OpenAI client & FIFO chat queue)
- **Source:** Round 2 Design Review (2026-12-22)
- **Discovery Anchor:** `4bd6002`

## Locations

- `internal/handler/openai.go` (`NewOpenAIClient`, `OpenAIClient.CreateResponse`, `OpenAIClient.TranscribeAudio`)
- `internal/handler/chat.go` (`Handler.handleChat`)

## Problem & Impact

`NewOpenAIClient` initializes `openai.NewClient(option.WithAPIKey(...))` without a custom `*http.Client` or `option.WithRequestTimeout`, so `openai-go/v2` defaults to `http.DefaultClient` (no timeout) and `RequestTimeout: 0`. `handleChat` passes the long-lived process root `ctx` directly into `CreateResponse` and `TranscribeAudio`.

Because each `(chatID, topicID)` holds a FIFO ticket until `handleChat` returns, a single stalled OpenAI TCP connection deadlocks that entire Telegram topic indefinitely while the progress ticker keeps editing Telegram every 10 seconds forever.

## Direction / Fix Sketch

- Configure explicit, bounded per-operation timeouts (for example, `option.WithRequestTimeout` / an injected `*http.Client` with dial/TLS/header timeouts, plus distinct per-call `context.WithTimeout` budgets for Responses vs. Whisper transcription).
- Ensure timeout errors surface cleanly to the user and release the thread FIFO ticket.

## References

- [System Invariants](../invariants.md#7-context-propagation-concurrency-safety--nullable-telegram-guards)
- [Go Guidelines](../guidelines.md#3-error-handling--outbound-http)
- `google/go-github`, `ardanlabs/service` ([Benchmark References](../references.md))

## Acceptance Criteria

- [ ] OpenAI Responses and Whisper calls enforce explicit bounded timeouts (no unbounded `http.DefaultClient` wait).
- [ ] Unit test verifies that a hung OpenAI call times out, notifies the user, and unblocks subsequent queued messages in the same topic thread.
