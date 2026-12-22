# Issues & Backlog Index

Severity-sorted registry of design review findings, correctness bugs, architectural debt, and deferred enhancements for `ai-telegram-link`.

## How to Pick Up Work (for Agents & Maintainers)

1. Start from the top of the table (**High** -> **Medium** -> **Low** -> **Backlog**) and pick an `Open` issue (or a coherent small batch of related issues).
2. Read the linked issue file alongside [System Invariants](../invariants.md), [Architecture](../architecture/README.md), and relevant [ADRs](../adr/README.md).
3. Follow the repository's planning, testing, and review workflows before changing production code.
4. When closing an issue, update its `Status` in both the issue file and this index table (and add any newly discovered issues from design review using [TEMPLATE.md](TEMPLATE.md)).

---

## Tracked Issues (Sorted by Severity / Priority)

### High (Must-Fix)

| ID | Area | Title | Status | Source |
| --- | --- | --- | --- | --- |
| [0001](0001-whisper-audio-upload-missing-filename.md) | `handler` / OpenAI | Whisper audio upload omits filename/extension (`anonymous_file`) | Open | Round 2 Review (2026-12-22) |
| [0002](0002-unbounded-openai-timeout-fifo-deadlock.md) | `handler` / OpenAI | Missing OpenAI request timeout can deadlock per-thread FIFO queue | Open | Round 2 Review (2026-12-22) |
| [0003](0003-telegram-4096-char-limit-showrule-history-errors.md) | `handler` / Telegram | `/showrule`, `/historymessages`, and error replies bypass 4096-char limit | Open | Round 2 Review (2026-12-22) |
| [0004](0004-empty-openai-prompt-on-untranscribed-audio-and-failed-photo.md) | `handler` / Chat | Untranscribed voice notes (`transcribe=off`) and failed photos send empty prompts to OpenAI | Open | Round 2 Review (2026-12-22) |
| [0005](0005-graceful-shutdown-aborts-inflight-and-unbounded-wait.md) | `bot` / Lifecycle | Graceful shutdown aborts in-flight OpenAI calls immediately and has unbounded `Wait()` | Open | Round 2 Review (2026-12-22) |

### Medium (Design & Correctness Debt)

| ID | Area | Title | Status | Source |
| --- | --- | --- | --- | --- |
| [0006](0006-dispatcher-handler-coupling-redundant-reads-and-command-race.md) | `handler` / Queue | `Dispatcher`/`Handler` coupling, 3× `GetMappedProject` reads, command-vs-reply race, unbounded goroutines | Open | Round 2 Review (2026-12-22) |
| [0007](0007-oversized-store-interface-and-leaky-openai-sdk-types.md) | `handler` / Interfaces | Oversized 23-method `Store` interface and leaky `openai-go/v2` SDK types on `AIClient` | Open | Round 2 Review (2026-12-22) |
| [0008](0008-history-error-pollution-non-atomic-writes-and-stale-limit.md) | `handler` / `storage` | History error pollution, non-atomic writes, missing edit fallback, and stale history after lowering limit | Open | Round 2 Review (2026-12-22) |
| [0009](0009-masked-storage-errors-and-monolithic-command-chat-handlers.md) | `handler` / Commands | Masked storage errors, misleading zero-value replies, raw error leaks, and monolithic handlers | Open | Round 2 Review (2026-12-22) |
| [0010](0010-pending-take-before-validation-and-unsettopic-asymmetry.md) | `handler` / UX | Destructive `pending.Take` before validation, `/unsettopic` asymmetry (`topicID == 0`), missing `/cancel` | Open | Round 2 Review (2026-12-22) |
| [0011](0011-split-domain-defaults-and-env-var-leakage-in-handler.md) | `storage` / `handler` | Split domain defaults across layers, `TBOT_*` env var leakage in `handler.New`, duplicated `WebSearchLocation` | Open | Round 2 Review (2026-12-22) |

### Low (Hardening & Hygiene)

| ID | Area | Title | Status | Source |
| --- | --- | --- | --- | --- |
| [0012](0012-telegram-bot-errors-bypass-zerolog-and-getme-timeout.md) | `bot` / Logging | `go-telegram/bot` errors bypass `zerolog` JSON logs; no startup timeout on `GetMe` | Open | Round 2 Review (2026-12-22) |
| [0013](0013-raw-bbolt-schema-contract-test.md) | `storage` / Tests | Missing raw-`bbolt` on-disk schema contract test for live `bot.db` invariant | Open | Round 2 Review (2026-12-22) |
| [0014](0014-ops-scripts-readme-and-logger-value-hygiene.md) | Ops / Docs / Idioms | Ops script guards (`jq -er`, `TBOT_DATA_PATH:?`), `README.md` group-admin wording, `zerolog.Logger` by value | Open | Round 2 Review (2026-12-22) |

### Backlog (Planned Enhancements)

| ID | Area | Title | Status | Source |
| --- | --- | --- | --- | --- |
| [0015](0015-pending-store-expiration-ttl.md) | `handler` / Pending | `PendingStore` expiration TTL for abandoned 2-step prompts | Open | Migrated Backlog |
| [0016](0016-telegram-setmycommands-startup-registration.md) | `bot` / Telegram | Telegram `setMyCommands` startup registration for group autocomplete | Open | Migrated Backlog |
| [0017](0017-dual-mode-serverless-transport.md) | Architecture / Transport | Optional dual-mode serverless transport (`cmd/tgptbot-cloudrun`) | Open | Migrated Backlog |
| [0018](0018-photo-download-base64-data-uri.md) | `handler` / Security | Optional photo download + base64 data URI instead of bot-token `FileDownloadLink` | Open | Migrated Backlog |
