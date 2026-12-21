---
name: go-review
description: >-
  Stage 4 Go code review, design critique, PR review, 3-factor alignment audit,
  and architecture review workflow for ai-telegram-link. Activate when reviewing
  diffs, pull requests, packages, or proposed Go refactors against repository
  invariants, requirements, guidelines, and benchmark repos.
---

# Stage 4: Go Code & Design Review Workflow

Use this skill during **Stage 4 (Design Review)** of the 4-stage change lifecycle (`docs/workflow/tdd-and-api.md`) when reviewing PRs/diffs, auditing packages, or challenging software design in `ai-telegram-link`.

---

## 1. Load Grounding Context

Read before reviewing:

1. `AGENTS.md` — Commands, package map, and hard-invariant summary.
2. `docs/invariants.md` — Authoritative runtime, data (`bot.db`), security, and boundary invariants.
3. `docs/guidelines.md` — Repo-specific Go conventions.
4. `docs/references.md` — Curated Go, documentation, and AI-workflow benchmark repositories for evaluating structural or API tradeoffs.
5. `docs/architecture/README.md` & `docs/adr/README.md` — Living system design and current architecture/governance ADRs (especially `ADR-0006` Three-Factor Verification).
6. `docs/requirements/README.md` (and any relevant `docs/requirements/<capability>.md`) — Requirements and linked Primary Spec Tests for the reviewed area.
7. `docs/issues/README.md` — Currently tracked open issues so reviews avoid duplicating known findings or can mark resolved ones.

---

## 2. Run Baseline Checks (When Available)

From the repository root, run the checks supported by the current repository state:

```bash
go vet ./...
go test -race -count=1 ./...
golangci-lint run
```

- If a check cannot be run locally, state that explicitly in the review summary.

---

## 3. Review Checklist by Risk Bucket

Inspect the diff or target package against these concrete repo risk areas:

1. **Three-Factor Alignment & Test Governance (`ADR-0006`, `docs/workflow/tdd-and-api.md`)**
   - Verify **Requirements ↔ Primary Spec Tests ↔ Code** agree: code and Primary Spec Tests match their linked `docs/requirements/<capability>.md` scenarios and rationale.
   - Flag any **silent test weakening**: removed/loosened assertions, edited expected values matching buggy output, `t.Skip`, or unrecorded Stage 3 requirement drift.
   - Verify bidirectional links exist (exact test function names in `docs/requirements/` and matching `// Primary Spec Test for req-...` fence comments in `*_test.go`).
2. **Correctness & Defensive Safety**
   - Nullable Telegram fields (`upd.Message`, `msg.From`, `*models.Message` returned by `SendMessage`) checked before dereferencing.
   - UTF-8 safety (`[]rune` slicing instead of byte slicing) and Telegram UTF-16 entity handling / `@BotUsername` command stripping / 4096-unit chunking.
   - Errors handled once and not silently discarded with `_` or masked as misleading zero-value replies on storage, HTTP, or Telegram API calls.
   - Sentinel or typed errors (`errors.Is` / `errors.As`) rather than brittle error-string matching.
3. **Concurrency, Context & Lifecycle**
   - `context.Context` propagated into all Telegram, OpenAI, storage, and HTTP calls (no `context.Background()` inside handlers).
   - Shared mutable state protected by `sync.Mutex`/`sync.RWMutex` under concurrent update dispatch.
   - Bounded goroutines and outbound timeouts: `<-ctx.Done()` handled, `defer ticker.Stop()`, buffered size-1 result channels where appropriate, explicit HTTP/OpenAI timeouts.
   - Graceful shutdown handles both `SIGINT` and `SIGTERM`, drains in-flight work cleanly within bounds, and closes storage cleanly.
4. **Security & Operations**
   - Authorization (`TBOT_ALLOWED_USER_IDS`) fails closed on invalid or placeholder inputs.
   - No secrets, tokens, or raw credentials logged or committed; HTTP downloads have timeouts, status checks, closed bodies, and `io.LimitReader` bounds.
   - No `log.Fatal` or `os.Exit` inside `internal/*` packages.
5. **Storage & Live Compatibility**
   - Byte slices copied out of `bbolt` `View` transactions before returning.
   - Multi-step operations kept atomic within a single transaction (watching `bbolt`'s `Stats().KeyN` dirty-tx caveat).
   - Live `bot.db` bucket, key, and `HistoryMessage` JSON schemas preserved unless an explicit migration plan exists.
6. **Boundaries, Idioms & Testability**
   - `internal/handler` remains transport-agnostic and storage-pluggable via small consumer-owned interfaces isolating third-party wire SDKs (no speculative cloud SDKs, no unnecessary DDD layers, no new package globals).
   - Classic Go TDD with hand-written fakes/`httptest`/`t.TempDir()`, table-driven `t.Run` tests, and `t.Parallel()`.

---

## 4. Review Output Format & Issue Registration

Report findings ordered by severity (**Critical**, **High**, **Medium**, **Low**):

- For each finding, include:
  1. Exact location (`file:line` or symbol).
  2. Concrete bug, risk, invariant/requirement violation, or design gap and its real impact.
  3. Minimal idiomatic fix direction (citing `docs/invariants.md`, `docs/guidelines.md`, or a benchmark repo in `docs/references.md` when helpful).
- Call out what is done well briefly, and distinguish **must-fix** issues from optional follow-up improvements.
- **Registering durable findings (`docs/issues/`):** When a review is allowed to edit docs (or after review sign-off), register newly discovered durable findings not fixed immediately in the PR as individual files under `docs/issues/` using `docs/issues/TEMPLATE.md` and add them to the severity-sorted pickup table in `docs/issues/README.md`. Mark any resolved issues as `Resolved`.
- **Curating references & living docs:** If a review draws on a newly valuable recognized reference repo (or finds an outdated entry), note or apply the update in `docs/references.md` per `ADR-0008`.
- If no defects are found, state what was reviewed, which checks ran, and any residual risks or untested areas.
