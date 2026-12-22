# AGENTS.md

Repository instructions for AI coding agents working on `ai-telegram-link` (module `telegram-chatgpt-bot`).

## Commands

Run from the repository root:

- Build binary: `go build -o tgptbot ./cmd/tgptbot`
- Run unit tests (uncached, with race detector): `go test -race -count=1 ./...`
- Run single test: `go test -race -count=1 -run TestName ./internal/handler`
- Static vet: `go vet ./...`
- Lint (golangci-lint v2): `golangci-lint run`
- Verify linter config: `golangci-lint config verify`

## Git Workflow

- **Auto-commit locally when implementation finishes:** After completing Stage 3 implementation (including fast-track docs/chore edits) and passing applicable verification gates, automatically stage only the task's intended files and create a clean local Git commit (see `.agents/skills/implementation/SKILL.md`).
- **Never push automatically:** Do not run `git push` (branches or tags) unless the requester explicitly asks to push; pushing to the remote server is the requester's responsibility.

## Package Map

- `cmd/tgptbot/` — Thin binary entrypoint (`main()`, signal handling, exit codes).
- `internal/config/` — Environment loading and fail-closed startup validation (`Config`).
- `internal/bot/` — Long-polling runtime bootstrap (`bot.Run`, `tg.New`, shutdown wiring).
- `internal/handler/` — Constructor-injected `*handler.Handler` for updates, commands, pending state, per-thread FIFO queuing, OpenAI calls, and media fetching.
- `internal/storage/` — `go.etcd.io/bbolt` persistence (`*storage.Store`, `bot.db`).
- `internal/logging/` — Constructor-based `zerolog` logger creation (`logging.New`), `WithTrace`, and rune-safe `Snippet`.
- `docs/` — Architecture, invariants, requirements, ADRs, workflow guides, guidelines, references, and tracked issues.

## Hard System Invariants (Summary)

Authoritative definitions live in [`docs/invariants.md`](docs/invariants.md) (single source of truth):

- **Live `bot.db` compatibility:** Preserve existing 9 BoltDB buckets, key formats, and `HistoryMessage` JSON fields unless an explicit, tested migration plan exists.
- **Fail-closed security & secrets:** Reject invalid/placeholder `TBOT_ALLOWED_USER_IDS`; never commit or log tokens, API keys, or raw credentials.
- **No globals or deep `Fatal`:** No package-level mutable singletons, global test-stub vars, or `os.Exit`/`log.Fatal` inside `internal/*`.
- **Transport-agnostic core:** Keep `internal/handler` free of polling loops and speculative cloud SDKs.

## Sources of Truth & Skills (Load on Demand)

- `README.md` — Setup, Telegram commands, Docker, AWS Secrets Manager, and release runbook.
- `docs/README.md` — Top-level documentation map.
- `docs/invariants.md` — Hard, falsifiable runtime, data, security, and boundary invariants.
- `docs/requirements/README.md` — Living requirements specifications and Primary Spec Tests links.
- `docs/workflow/tdd-and-api.md` — 4-stage lifecycle, fast-track rules, Go Classic TDD, and drift governance.
- `docs/guidelines.md` — Go implementation, error, concurrency, storage, logging, and testing conventions.
- `docs/references.md` — Curated Go, documentation, and AI-workflow benchmark repositories.
- `docs/architecture/README.md` — Living architecture and software design overview.
- `docs/adr/README.md` — Formalized architecture and governance ADRs (evolvable snapshots).
- `docs/issues/README.md` — Severity-sorted index of open review findings and backlog work (**start here when picking up next work**).
- `.agents/skills/planning/SKILL.md` — Stage 1: planning, requirements scoping, stage routing, and phasing.
- `.agents/skills/requirements/SKILL.md` — Stage 1–3: authoring requirements, linking Primary Spec Tests, and handling drift.
- `.agents/skills/tdd-api/SKILL.md` — Stage 2: Go API contracts, minimal stubs, and failing Primary Spec Tests.
- `.agents/skills/implementation/SKILL.md` — Stage 3: implementation, Green-phase verification, and automatic local Git commit (never auto-push).
- `.agents/skills/go-review/SKILL.md` — Stage 4: Go code/PR review, 3-factor audit, and registering findings in `docs/issues/`.
