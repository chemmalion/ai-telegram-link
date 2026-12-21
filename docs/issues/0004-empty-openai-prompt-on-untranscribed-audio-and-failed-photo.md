# Issue 0004: Untranscribed Voice Notes (`transcribe=off`) and Failed Photos Send Empty Prompts to OpenAI

- **Severity:** High
- **Status:** Open
- **Area:** `internal/handler` (`handleChat`)
- **Source:** Round 2 Design Review (2026-12-22)
- **Discovery Anchor:** `4bd6002`

## Locations

- `internal/handler/chat.go` (`Handler.handleChat`)

## Problem & Impact

Two media edge cases cause `handleChat` to invoke OpenAI Responses API with an empty (or timestamp-only) user message:

1. **Voice/audio message when `transcribe` is `"off"` (the default):** The initial empty-message guard passes because `msg.Voice != nil || msg.Audio != nil`. Transcription is skipped with `audioFailureReason == ""`, so the audio-failure return guard does not trigger, and `handleChat` sends `"Sending to ChatGPT..."` and calls OpenAI with zero content.
2. **Photo-only message when `h.bot.GetFile` fails:** The error is logged, no image part is appended, yet `handleChat` still appends an empty/timestamp-only user turn, records `(User has attached some image)` in project history, and sends an empty prompt to OpenAI.

## Direction / Fix Sketch

- Track explicitly whether a photo attachment succeeded (`photoAttached bool`).
- Before writing user history or sending `"Sending to ChatGPT..."` / calling OpenAI, verify there is at least one actual payload (`text != "" || transcribed != "" || photoAttached`).
- If a photo-only message failed `GetFile`, reply with a clear error message and return without writing history or calling OpenAI; if a voice/audio-only message arrived with `transcribe=off`, ignore it cleanly (or reply if desired, matching product intent) without calling OpenAI.

## References

- `internal/handler/chat.go` (`Handler.handleChat`)
- `internal/handler/handler_processing_test.go`

## Acceptance Criteria

- [ ] Voice/audio-only update in a mapped topic with `transcribe=off` does not call `AIClient.CreateResponse` or write history.
- [ ] Photo-only update whose `GetFile` fails notifies the user, does not call `AIClient.CreateResponse`, and does not append `(User has attached some image)` to history.
- [ ] Photo + caption update whose `GetFile` fails still behaves cleanly (e.g., warns and omits bogus photo history entry).
