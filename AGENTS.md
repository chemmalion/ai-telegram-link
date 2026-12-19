# AGENTS.md

Repository instructions for AI coding agents working on `ai-telegram-link` (module `telegram-chatgpt-bot`).

## Commands

Run from the repository root:

- Build binary: `go build -o tgptbot ./cmd/tgptbot`
- Run unit tests: `go test ./...`
- Run single test: `go test -run TestName ./internal/handler`
- Static vet: `go vet ./...`
- Lint (golangci-lint v2): `golangci-lint run`
- Verify linter config: `golangci-lint config verify`

> **Race detector note:** `go test -race ./...` currently crashes inside archived `github.com/boltdb/bolt@v1.3.1` (`Bucket.write`, `checkptr` fatal error). Race testing becomes mandatory once storage migrates to `go.etcd.io/bbolt`.

## Architecture & Package Map

- `cmd/tgptbot/` — Thin binary entrypoint (`main()`). Composition roots belong here.
- `internal/bot/` — Long-polling runtime bootstrap (`tg.New`, signal handling, startup wiring).
- `internal/handler/` — Telegram update routing, commands, interactive pending state, OpenAI Responses/Whisper calls, and message chunking.
- `internal/storage/` — BoltDB persistence (`bot.db`) for projects, topic mappings, per-project settings, and message history.
- `internal/logging/` — `zerolog` structured logger and request-context helpers (`trace_id`, `user_id`).
- `internal/crypt/` — AES-GCM helper (initialized at startup; currently unused at runtime).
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
