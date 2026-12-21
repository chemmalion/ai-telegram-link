# Issue 0018: Optional Photo Download + Base64 Data URI Instead of Bot-Token `FileDownloadLink`

- **Severity:** Backlog
- **Status:** Open
- **Area:** `internal/handler` (security & media handling)
- **Source:** Migrated Backlog (originally in `docs/README.md`)
- **Discovery Anchor:** `4bd6002`

## Locations

- `internal/handler/chat.go` (`handleChat` photo handling)
- `internal/handler/openai.go` (`HTTPMediaFetcher`)
- `README.md` (`Security Notes`)

## Problem & Impact

Photo attachments currently pass `h.bot.FileDownloadLink(file)`—which embeds the Telegram bot token directly in the URL path—to OpenAI's Responses API `ImageURL`. While accepted as a low-memory trade-off for a personal trusted OpenAI account, any outbound URL logging or third-party fetch retains the Telegram bot token.

## Direction / Fix Sketch

- Reuse the existing bounded `h.media.Fetch(ctx, url, maxImageBytes)` (`HTTPMediaFetcher`) to download the photo locally, detect its MIME type (`http.DetectContentType`), and pass a `data:<mime>;base64,...` data URI to OpenAI instead of the raw Telegram token URL.
- Enforce a clear image byte cap and update `README.md` Security Notes once enabled.

## References

- [System Invariants](../invariants.md#3-secrets--credential-hygiene)
- `README.md` (`Security Notes`)
- `internal/handler/openai.go` (`HTTPMediaFetcher`)

## Acceptance Criteria

- [ ] Telegram bot token URLs are not sent to OpenAI when photo download mode is active.
- [ ] Photo downloads enforce timeout, HTTP 200 status check, and strict byte size limits via `MediaFetcher`.
- [ ] Unit tests cover valid photo encoding, oversized photos, and download failures.
