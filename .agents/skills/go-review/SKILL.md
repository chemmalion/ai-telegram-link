---
name: go-review
description: >-
  Go code review, design critique, PR review, and architecture audit workflow
  for ai-telegram-link. Activate when reviewing diffs, pull requests, packages,
  or proposed Go refactors against repository guidelines and Go idioms.
---

# Go Code & Design Review Workflow

Use this skill when reviewing changes, auditing packages, or challenging software design in `ai-telegram-link`.

---

## 1. Load Grounding Context

Read before reviewing:

1. `AGENTS.md` — Repo invariants and verification commands.
2. `docs/guidelines.md` — Repo-specific Go conventions.
3. `docs/go-design-references.md` — Consult relevant benchmark repositories when evaluating structural or API tradeoffs.

---

## 2. Run Baseline Checks (When Available)

From the repository root, run the checks supported by the current repository state:

```bash
go vet ./...
go test ./...
golangci-lint run
```

- Once storage uses `go.etcd.io/bbolt` (instead of archived `github.com/boltdb/bolt`), also run `go test -race ./...`.
- If a check cannot be run locally, state that explicitly in the review summary.

---

## 3. Review Checklist by Risk Bucket

Inspect the diff or target package against these concrete repo risk areas:

1. **Correctness & Defensive Safety**
   - Nullable Telegram fields (`upd.Message`, `msg.From`, `*models.Message` returned by `SendMessage`) checked before dereferencing.
   - UTF-8 safety (`[]rune` slicing instead of byte slicing) and Telegram UTF-16 entity handling / `@BotUsername` command stripping.
   - Errors handled once and not silently discarded with `_` on storage, HTTP, or Telegram API calls.
   - Sentinel or typed errors (`errors.Is` / `errors.As`) rather than brittle error-string matching.
2. **Concurrency, Context & Lifecycle**
   - `context.Context` propagated into all Telegram, OpenAI, and HTTP calls (no `context.Background()` inside handlers).
   - Shared mutable state (such as pending-interaction maps) protected by `sync.Mutex` under concurrent update dispatch.
   - Bounded goroutines: `<-ctx.Done()` handled, `defer ticker.Stop()`, buffered size-1 result channels where appropriate.
   - Graceful shutdown handles both `SIGINT` and `SIGTERM` and closes storage cleanly.
3. **Security & Operations**
   - Authorization (`TBOT_ALLOWED_USER_IDS`) fails closed on invalid or placeholder inputs.
   - No secrets, tokens, or raw credentials logged or committed; HTTP downloads have timeouts, status checks, closed bodies, and `io.LimitReader` bounds.
   - No `log.Fatal` or `os.Exit` inside `internal/*` packages.
4. **Storage & Live Compatibility**
   - Byte slices copied out of BoltDB/bbolt `View` transactions before returning.
   - Multi-step operations kept atomic within a single transaction.
   - Live `bot.db` bucket and key schemas preserved unless an explicit migration plan exists.
5. **Boundaries, Idioms & Testability**
   - `internal/handler` remains transport-agnostic and storage-pluggable via small consumer-owned interfaces (no speculative cloud SDKs, no unnecessary DDD layers, no new package globals).
   - Minimal churn; no unnecessary parallel code paths or premature interfaces.
   - Table-driven `t.Run` tests, `t.TempDir()`, no global mutation blocking `t.Parallel()`.

---

## 4. Review Output Format

Report findings ordered by severity (**Critical**, **High**, **Medium**, **Low**):

- For each finding, include:
  1. Exact location (`file:line` or symbol).
  2. Concrete bug, risk, or guideline violation and its real impact.
  3. Minimal idiomatic fix direction (citing `docs/guidelines.md` or a benchmark repo in `docs/go-design-references.md` when helpful).
- Call out what is done well briefly, and distinguish **must-fix** issues from optional follow-up improvements.
- If no defects are found, state what was reviewed, which checks ran, and any residual risks or untested areas.
