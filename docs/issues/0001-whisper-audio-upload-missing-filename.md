# Issue 0001: Whisper Audio Upload Omits Filename/Extension (`anonymous_file`)

- **Severity:** High
- **Status:** Open
- **Area:** `internal/handler` (OpenAI Whisper transcription)
- **Source:** Round 2 Design Review (2026-12-22)
- **Discovery Anchor:** `4bd6002`

## Locations

- `internal/handler/chat.go` (`Handler.handleChat` audio transcription flow)
- `internal/handler/openai.go` (`AIClient.TranscribeAudio`, `OpenAIClient.TranscribeAudio`)

## Problem & Impact

`handleChat` downloads Telegram audio bytes and passes a bare `bytes.NewReader(audioData)` into `h.ai.TranscribeAudio(ctx, r)`. Because `*bytes.Reader` does not implement `Filename() string` or `Name() string`, `openai-go/v2`'s multipart form encoder (`internal/apiform/encoder.go`) serializes the upload as `filename="anonymous_file"`.

OpenAI's Whisper transcription endpoint relies on the file extension (`.ogg`, `.mp3`, `.m4a`, `.wav`, etc.) to identify the audio format and rejects extensionless uploads. Additionally, Telegram voice messages commonly arrive with `.oga` paths, which Whisper expects as `.ogg`.

## Direction / Fix Sketch

- Pass filename and optional MIME content type alongside the audio payload (e.g., an `AudioInput` struct or `(ctx, r, filename, contentType)`), derived from `msg.Audio.FileName` / `msg.Audio.MimeType`, `msg.Voice.MimeType`, and `file.FilePath`.
- Normalize `.oga` extensions to `.ogg` (and provide a sensible `.ogg` fallback for Telegram voice notes when no filename is present).
- Wrap the reader with `openai.File(r, filename, contentType)` inside `OpenAIClient.TranscribeAudio`.

## References

- [Go Guidelines](../guidelines.md#3-error-handling--outbound-http)
- `google/go-github` ([Benchmark References](../references.md))

## Acceptance Criteria

- [ ] `OpenAIClient.TranscribeAudio` sends a multipart filename with a valid audio extension (normalizing `.oga` -> `.ogg`) verified via `httptest.Server` inspecting the multipart form header.
- [ ] Existing handler transcription unit tests pass under `go test -race ./...`.
