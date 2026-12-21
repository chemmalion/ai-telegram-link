# AGENTS.md

Repository instructions for AI coding agents working on `ai-telegram-link` (module `telegram-chatgpt-bot`).

## Commands

Run from the repository root:

- Build binary: `go build -o tgptbot ./cmd/tgptbot`
- Run unit tests (with race detector): `go test -race ./...`
- Run single test: `go test -race -run TestName ./internal/handler`
- Static vet: `go vet ./...`
- Lint (golangci-lint v2): `golangci-lint run`
- Verify linter config: `golangci-lint config verify`

## Architecture & Package Map

- `cmd/tgptbot/` — Thin binary entrypoint (`main()`). Composition roots, signal handling, and process exit belong here.
- `internal/config/` — Centralized environment-variable loading and fail-closed startup validation (`Config`).
- `internal/bot/` — Long-polling runtime bootstrap (`bot.Run`, `tg.New`, startup wiring, error propagation).
- `internal/handler/` — Constructor-injected `*handler.Handler` with narrow consumer-owned interfaces (`Bot`, `Store`, `PendingStore`, `AIClient`, `MediaFetcher`) for Telegram update routing, commands, pending state, per-thread FIFO queuing, OpenAI Responses/Whisper calls, and message chunking.
- `internal/storage/` — BoltDB persistence (`*storage.Store`, `bot.db`) for projects, topic mappings, per-project settings, and message history.
- `internal/logging/` — Constructor-based `zerolog` logger creation (`logging.New`), request child helpers (`logging.WithTrace`), and UTF-8-safe snippets.
- `docs/` — Engineering guidelines and Go design reference material.

## Non-Negotiable Invariants

- **Live DB compatibility:** Existing BoltDB (`bot.db`) bucket/key layouts (`projects`, `mapping`, `models`, `rules`, `history_limits`, `history`, `websearch`, `reasoning`, `transcribe`) are live production contracts. Do not break them without an explicit, tested migration plan.
- **Security & secrets:** Never commit or log secrets, Telegram tokens, API keys, `.env` values, or raw AWS credentials. Access control (`TBOT_ALLOWED_USER_IDS`) must fail closed on invalid/placeholder values.
- **No new global state or deep `Fatal` calls:** Do not add package-level mutable singletons, global test-stub vars, or `log.Fatal`/`os.Exit` calls inside `internal/*`. Return errors to `cmd/`.
- **Serverless-ready boundaries:** Keep `internal/handler` transport-agnostic (processes `ctx` + Telegram update; no polling loop) and storage-pluggable via small consumer-owned interfaces so long-polling + BoltDB and future serverless transports (e.g., Cloud Run + Pub/Sub) can coexist cleanly.
- **Minimal churn:** Prefer small, focused edits; do not introduce speculative cloud SDKs or heavy Clean Architecture/DDD layers.

## Sources of Truth & Skills

Load these on demand rather than duplicating them:

- `README.md` — Setup, Telegram commands, Docker, AWS Secrets Manager, and release flow.
- `docs/guidelines.md` — Go design, error, concurrency, storage, testing, and boundary guidelines.
- `docs/go-design-references.md` — Curated Go reference repositories for design reviews.
- `.agents/skills/planning/SKILL.md` — Workflow for planning, clarifying requirements, phasing, and producing self-contained plans before editing code.
- `.agents/skills/go-review/SKILL.md` — Workflow for Go code/PR reviews and design audits.
