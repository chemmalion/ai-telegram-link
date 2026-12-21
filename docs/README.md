# Documentation

Reference documentation for maintaining, reviewing, and evolving `ai-telegram-link`.

- [Go Design & Implementation Guidelines](guidelines.md) — Repo-specific Go conventions for architecture, serverless-ready boundaries, errors, concurrency, storage, and testing.
- [Go Design & Architecture References](go-design-references.md) — Curated Go repositories, standards, and guides to consult during design reviews and future refactoring, mapped to this repository's packages.

## Planned Enhancements (Backlog)

Deferred improvements tracked here rather than in scattered code `TODO` comments:

- **`PendingStore` expiration TTL:** Auto-expire abandoned 2-step `/set*` interactive prompts (using the `context.Context`- and error-aware `PendingStore` interface in `internal/handler`).
- **Telegram `setMyCommands` startup registration:** Register bot commands with Telegram at startup so group chats get native `/cmd@YourBot` command autocomplete.
- **Dual-mode serverless transport:** Add an optional serverless entrypoint (for example, `cmd/tgptbot-cloudrun` using HTTP webhooks, Pub/Sub ordering, and an external store) reusing the transport-agnostic `internal/handler` core.
- **Photo download + base64 data URI:** Optionally download Telegram photo attachments locally and pass base64 data URIs to OpenAI instead of Telegram's `FileDownloadLink` (which embeds the bot token).
