# Go Design & Implementation Guidelines

Idiomatic Go conventions for implementing and reviewing code in `ai-telegram-link`. These practices adapt patterns from the benchmark repositories cataloged in [references.md](references.md) to this repository's stack and scope.

> **Hard invariants live separately:** For non-negotiable runtime, schema, security, and boundary contracts, see [invariants.md](invariants.md). For architectural and governance rationale, see [adr/README.md](adr/README.md).

---

## 1. Package Layout & Interfaces

- **Stay flat and pragmatic (`benbjohnson/wtf`):** Keep packages cohesive under `internal/` rather than introducing multi-layer DDD or Clean Architecture boilerplate. Split a growing package into sibling files before adding new packages.
- **Composition roots live in `cmd/`:** Binaries under `cmd/<name>/main.go` own configuration loading, dependency wiring, OS signal handling, and process exit.
- **Small, consumer-owned interfaces:** Define narrow interfaces where they are consumed rather than mirroring provider structs 1-to-1. Isolate third-party wire SDKs behind clean domain types at the interface boundary so callers and unit tests stay decoupled. Do not introduce interfaces prematurely—add them where test boundaries or multiple backends genuinely justify them.

---

## 2. Configuration & Startup

- **Centralized, validated configuration:** Parse environment variables in `internal/config` into a typed `Config` struct and validate required settings before opening storage or starting network loops.
- **Keep domain packages env-agnostic:** Environment variable names (`TBOT_*`, `LOG_LEVEL`) belong in `internal/config`, not inside `internal/handler` error messages or domain logic.
- **No hardcoded environment assumptions:** Keep database paths, timeouts, and optional settings (such as web-search location/timezone) configurable with clear defaults.

---

## 3. Error Handling & Outbound HTTP

- **Handle errors once (`uber-go/guide`):** Either wrap and return an error with context (`fmt.Errorf("load project %q: %w", name, err)`) or log/handle it at the boundary—do not log and re-return the same error, and do not silently discard errors with `_` on storage, I/O, or Telegram API calls.
- **Sentinel and typed errors:** Define sentinel errors (e.g., `storage.ErrNotFound`) or typed error structs (e.g., `*HTTPStatusError`) so callers inspect them with `errors.Is` / `errors.As` instead of string matching.
- **Separate internal errors from user-facing replies:** Log full internal errors with structured fields; send clear, actionable messages to Telegram users without leaking raw internal paths or misleading zero-value success messages when a read fails.
- **Defensive HTTP & API clients (`google/go-github`):** Never use package-level `http.Get` or `http.DefaultClient` (which has no timeout). Use explicit timeouts on HTTP and OpenAI clients, construct requests with `http.NewRequestWithContext`, check `resp.StatusCode`, always close `resp.Body`, and bound untrusted reads with `io.LimitReader`.

---

## 4. Storage (`go.etcd.io/bbolt`)

- **Use maintained `go.etcd.io/bbolt`:** Prefer `go.etcd.io/bbolt` over archived `github.com/boltdb/bolt`.
- **Keep multi-step operations atomic:** Group related reads or mutations inside a single `View` or `Update` transaction where practical.
- **Watch `bbolt` `Stats().KeyN` inside dirty transactions:** `Bucket.Stats().KeyN` walks committed pages only—if combining inserts and trimming in a single `Update` transaction, count keys via cursor rather than `Stats().KeyN`.
- **Own domain defaults in one layer:** Keep `internal/storage` focused on persistence and schema compatibility; keep domain defaults and valid enum values in one authoritative place rather than splitting them across storage and handlers.

---

## 5. Structured Logging (`zerolog`)

- **Explicit logger injection (`prometheus/prometheus`, `tailscale/tailscale`, `benbjohnson/wtf`):** Construct `zerolog.Logger` via `logging.New(level, w)` (defaulting `nil` writer to `io.Discard`) and inject it through constructors rather than hiding loggers in `context.Context` or globals.
- **Pass `zerolog.Logger` by value:** `zerolog.Logger` is a lightweight value type; prefer passing `zerolog.Logger` by value over `*zerolog.Logger` to eliminate nil-pointer hazards.
- **Consistent request fields:** Derive a child logger with `logging.WithTrace(logger)` at update entry and attach `user_id`, `event`, `chat_id`, `topic_id`, and `project` consistently. Route third-party library error callbacks (such as `go-telegram/bot`'s `WithErrorsHandler`) through `zerolog` so logs stay uniformly JSON-structured.

---

## 6. Testing, Duplication & Static Analysis

- **Idiomatic `testing` (`quii/learn-go-with-tests`, `uber-go/guide`):** Prefer table-driven tests with `t.Run` subtests, hand-written fakes over heavy auto-generated mocks, `t.TempDir()` for temporary BoltDB files, and `t.Cleanup` for teardown. See [workflow/tdd-and-api.md](workflow/tdd-and-api.md) for the full Go Classic-TDD and Primary Spec Tests approach.
- **Parallel-safe tests:** Inject test doubles through constructors so tests stay isolated and call `t.Parallel()`.
- **Compile-time interface checks:** Assert interface satisfaction at compile time (`var _ Bot = (*tg.Bot)(nil)`).
- **Duplication vs. coupling:** Follow Go's proverb (*"A little copying is better than a little dependency"*) and tie unavoidable lockstep sites with shared tests first, falling back to plain `// Must stay in sync with <file/symbol>.` comments only when a test is impractical. See [ADR-0007](adr/0007-single-source-of-truth-and-go-pragmatic-deduplication.md).
- **Required verification checks:**
  - Always run `go vet ./...`, `go test -race -count=1 ./...`, and `golangci-lint run`.
  - Let `.golangci.yml` and CI enforce mechanical lint rules (`govet`, `staticcheck`, `ineffassign`, `unused`, `errcheck`, `revive`) rather than repeating them in prose.
