# System Invariants

Single source of truth for **hard, falsifiable runtime, data, security, and architectural-boundary invariants** in `ai-telegram-link`.

> **Scope distinction:** Violating an invariant in this document is a bug, data-corruption risk, security breach, or broken deployment contract. Idiomatic Go conventions live in [guidelines.md](guidelines.md), and engineering/governance principles live in [ADRs](adr/README.md) (see [ADR-0006](adr/0006-three-factor-verification-requirements-tests-code.md) through [ADR-0008](adr/0008-living-architecture-and-curated-reference-repos.md)).

---

## 1. Live `bot.db` Schema Compatibility

Existing production BoltDB (`bot.db`) bucket names, key encodings, and JSON payload schemas are live data contracts:

- **Top-level buckets:** `projects`, `mapping`, `models`, `rules`, `history_limits`, `history`, `websearch`, `reasoning`, `transcribe`.
- **Key encodings:**
  - `mapping`: `<chatID>:<topicID>` (decimal string).
  - `history/<project>`: 8-byte BigEndian `uint64` monotonic sequence keys.
  - All other per-project buckets: `<projectName>` UTF-8 bytes.
- **`HistoryMessage` JSON fields:** `role`, `who_id`, `who_name`, `when`, `content`.

Do not break or rename any bucket, key format, or JSON field without an explicit, tested, reversible migration plan and production backup verification.

## 2. Fail-Closed Authorization

Access control must never silently fall open on misconfigured or placeholder input:

- Startup must reject empty, non-numeric, non-positive (`<= 0`), or placeholder (e.g., `--ABSENT--`) values in `TBOT_ALLOWED_USER_IDS`.
- Open access requires explicit `TBOT_ALLOW_ALL_USERS=true` and must fail startup if combined with `TBOT_ALLOWED_USER_IDS`.

## 3. Secrets & Credential Hygiene

- Never commit or log Telegram bot tokens, OpenAI API keys, `.env` values, master keys, or raw AWS credentials.
- Keep user/AI message log snippets short and treat application logs as sensitive.
- *(Known trade-off: photo attachments currently pass Telegram's `FileDownloadLink` to OpenAI's Responses API; see [README.md](../README.md#security-notes) and [Issue 0018](issues/0018-photo-download-base64-data-uri.md).)*

## 4. No Process-Terminating Calls or Package Globals in `internal/*`

- Never call `os.Exit`, `log.Fatal`, or `zerolog.Logger.Fatal` inside `internal/*`. Return wrapped errors up to `cmd/` so `defer` cleanups (such as `store.Close()`) execute and startup logic stays unit-testable.
- Do not introduce package-level mutable singletons or mutable function-variable test stubs; inject dependencies through constructors.

## 5. Transport-Agnostic Core Boundary

- `internal/handler` must process `(ctx context.Context, upd *models.Update)` without embedding long-polling loops, HTTP server lifecycles, or process signal handling.
- Do not add speculative cloud SDKs (Cloud Run, Pub/Sub, Firestore, etc.) until a specific transport migration design is approved.

## 6. `bbolt` Transaction Memory Safety

- Byte slices returned by `bbolt` `Bucket.Get` inside `db.View` / `db.Update` are only valid for the lifetime of that transaction. Always copy (`append([]byte(nil), v...)`), convert to `string`, or unmarshal before leaving the transaction callback.

## 7. Context Propagation, Concurrency Safety & Nullable Telegram Guards

- Propagate caller `context.Context` into every Telegram, OpenAI, storage, and HTTP call; never hardcode `context.Background()` inside request or update handlers.
- Assume concurrent update execution: guard shared mutable in-memory state with mutexes, and never leak internal map/slice references outside a lock.
- Bound every spawned goroutine: observe `<-ctx.Done()`, always `defer ticker.Stop()`, and size result channels appropriately (`make(chan T, 1)`) so workers cannot leak on early return.
- Nil-check nullable Telegram pointers (`upd.Message`, `msg.From`, and `*models.Message` returned by Telegram API calls) before dereferencing.
- Catch both `os.Interrupt` (`SIGINT`) and `syscall.SIGTERM` in `cmd/` and close storage cleanly on exit.

## 8. UTF-8 & Telegram UTF-16 Safety

- Never truncate or split UTF-8 strings by raw byte index (`s[:n]`); slice by `[]rune` (or UTF-16 code units where Telegram limits apply).
- Interpret Telegram message entity offsets and lengths (`MessageEntityTypeBotCommand`, `MessageEntityTypeMention`) in UTF-16 code units, and handle optional `@BotUsername` suffixes in group commands.
