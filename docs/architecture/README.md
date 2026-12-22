# Architecture & Software Design

> **Living-document policy:** No architectural statement in this document is eternal or written in stone. This overview is a **current snapshot** of `ai-telegram-link`'s design. As the service evolves, its architecture, package boundaries, and decisions should be critically reviewed and refined—consulting the curated benchmark repositories in [references.md](../references.md) and recording major shifts via [ADRs](../adr/README.md).

---

## 1. Purpose & Scope

`ai-telegram-link` (Go module `telegram-chatgpt-bot`) is a single-binary Go service that bridges Telegram private chats and group forum topics to OpenAI's Responses and Whisper transcription APIs.

- **Current deployment footprint:** Single static binary (`tgptbot`) running in Docker on an EC2 host, backed by an embedded single-file `go.etcd.io/bbolt` database (`bot.db`) and structured JSON logs to stdout (collected by CloudWatch `awslogs`).
- **Design target:** Pragmatic, low-overhead Go service with explicit dependency injection, fail-closed access control, and a transport-agnostic handler core so the current long-polling + `bbolt` runtime can later coexist with an optional serverless transport (e.g., webhook + external store) without speculative cloud SDK coupling today.

---

## 2. Runtime & Data Flow

```mermaid
flowchart LR
    Main["cmd/tgptbot (main)"] --> Config["internal/config (Config)"]
    Main --> Log["internal/logging (zerolog)"]
    Main --> BotRun["internal/bot (bot.Run)"]
    BotRun --> Store["internal/storage (bbolt Store)"]
    BotRun --> TG["Telegram Bot API (long-polling)"]
    TG --> Disp["handler.Dispatcher"]
    Disp --> Handler["handler.Handler"]
    Handler --> Store
    Handler --> Pending["handler.PendingStore (in-memory)"]
    Handler --> AI["handler.AIClient (OpenAI Responses / Whisper)"]
    Handler --> Media["handler.MediaFetcher (bounded HTTP)"]
    Handler --> TG
```

### Update Processing Path

1. **Ingress & Authorization:** `internal/bot` runs `go-telegram/bot` long-polling (`WithWorkers(1)`, `WithNotAsyncHandlers()`) into `handler.Dispatcher`. `Handler` derives a per-update `trace_id` child logger, drops updates without a valid message/sender, and enforces the fail-closed user allowlist.
2. **Command Fast-Path (`commands.go`):** Slash commands (`/newproject`, `/settopic`, `/setmodel`, `/setrule`, `/showrule`, etc.) are parsed using Telegram UTF-16 entity offsets (supporting `/cmd@BotUsername` and `@BotUsername /cmd`) and execute without waiting behind in-flight OpenAI calls.
3. **Interactive Pending Replies (`pending.go`):** Two-step `/set*` commands store scoped `PendingAction` state under `PendingKey{ChatID, TopicID, UserID}`. Subsequent text messages from that user in that chat/topic consume the pending action before chat routing.
4. **Topic-Mapped Chat & Media Path (`chat.go`):** Plain text, photo, or voice/audio messages in a mapped `(chatID, topicID)` acquire a per-thread FIFO ticket, load project configuration atomically (`LoadProjectConfig`), optionally load history and transcribe audio, call OpenAI asynchronously while periodically editing a Telegram progress message, send chunked replies, and append/trim project history.

---

## 3. Package Codemap

| Package | Role & Responsibilities |
| --- | --- |
| `cmd/tgptbot` | Thin composition root: loads validated `config.Config`, constructs `zerolog.Logger`, installs `SIGINT`/`SIGTERM` signal context, runs `bot.Run`, and maps returned errors to exit status `1`. |
| `internal/config` | Centralized environment-variable loading (`Load`, `LoadFunc`), fail-closed authorization parsing (`ParseAllowedUsers`), and `Config.Validate`. |
| `internal/bot` | Long-polling runtime bootstrap (`bot.Run`): validates config, opens/closes `*storage.Store`, constructs `OpenAIClient`, `tg.Bot`, `*handler.Handler`, and `*handler.Dispatcher`, calls `GetMe`, runs `b.Start(ctx)`, and waits for dispatched work. |
| `internal/handler` | Core update processor split into cohesive sibling files: `handler.go` (constructor DI, consumer interfaces, auth, update entrypoint), `commands.go` (slash commands + UTF-16 command parser), `pending.go` (`PendingStore` + 2-step flows), `chat.go` (topic chat pipeline, media/history assembly, progress ticker, chunked replies), `queue.go` (per-thread FIFO tickets + `Dispatcher`), `openai.go` (`AIClient` / `OpenAIClient` + bounded `HTTPMediaFetcher`). |
| `internal/storage` | Embedded `go.etcd.io/bbolt` persistence (`*storage.Store`) guarded by `sync.RWMutex` for race-safe `Close()`, exposing project, topic mapping, settings (`LoadProjectConfig`), and history operations over the 9 live `bot.db` buckets. |
| `internal/logging` | Constructor-based `zerolog.Logger` factory (`logging.New`), per-request `trace_id` helper (`logging.WithTrace`), and rune-safe `logging.Snippet`. |

---

## 4. Persistence Schema (`bot.db`)

`*storage.Store` persists state in 9 top-level `bbolt` buckets whose layout is a live production contract (see [System Invariants](../invariants.md#1-live-botdb-schema-compatibility)):

- `projects`: `<projectName>` -> empty value (existence set)
- `mapping`: `<chatID>:<topicID>` -> `<projectName>`
- `models`, `rules`, `history_limits`, `websearch`, `reasoning`, `transcribe`: `<projectName>` -> string value
- `history`: nested sub-bucket `<projectName>` -> 8-byte BigEndian `uint64` key -> JSON `HistoryMessage`

---

## 5. Known Architectural Tensions & Evolution Path

Design documentation stays honest by pointing directly to active tensions rather than pretending the current state is final. Known structural gaps currently tracked in [issues/README.md](../issues/README.md) include:

- **Dispatcher/Handler boundary & concurrency:** `Dispatcher` pre-reservation (`preReservedTicket`) currently leaks long-polling scheduling into `Handler` and performs redundant DB lookups ([Issue 0006](../issues/0006-dispatcher-handler-coupling-redundant-reads-and-command-race.md)).
- **Interface width & SDK leakage:** `handler.Store` mirrors 23 storage methods and `handler.AIClient` exposes `openai-go/v2` request types directly to `chat.go` ([Issue 0007](../issues/0007-oversized-store-interface-and-leaky-openai-sdk-types.md)).
- **Outbound timeouts & shutdown draining:** `OpenAIClient` lacks per-request timeouts ([Issue 0002](../issues/0002-unbounded-openai-timeout-fifo-deadlock.md)), and `bot.Run` shares one cancellation context for both polling and in-flight handlers ([Issue 0005](../issues/0005-graceful-shutdown-aborts-inflight-and-unbounded-wait.md)).
- **Domain defaults ownership:** Project defaults are currently split between `internal/storage` and `internal/handler` ([Issue 0011](../issues/0011-split-domain-defaults-and-env-var-leakage-in-handler.md)).

---

## Related Documents

- [System Invariants](../invariants.md) — Hard, falsifiable runtime/data/security contracts.
- [Architecture Decision Records](../adr/README.md) — Rationale behind current architecture and governance decisions.
- [Issues & Backlog Index](../issues/README.md) — Severity-sorted list of active findings and future enhancements.
- [Benchmark References](../references.md) — Respected repos consulted when evolving this architecture.
