# Go Design & Architecture References

This document collects well-known Go repositories, style guides, and learning references to consult when performing design reviews or planning structural improvements for `ai-telegram-link`.

## Philosophy: What to Follow (and What Not to Copy)

There is no single Go repository that experienced engineers treat as *the* universal blueprint. Go favors pragmatic simplicity, explicit data flow, and incremental refactoring as needs grow—rather than heavy upfront templates.

A few well-known caveats when browsing popular Go repos:

- **Massive distributed systems (`kubernetes/kubernetes`, `GoogleContainerTools/skaffold`):** Frequently cited as *not* idiomatic templates for typical services because of scale-driven abstractions, code generation, and deep layering.
- **`golang-standards/project-layout`:** Despite its organization name, it is **not** an official Go standard (as noted in its own issue tracker). Treat it as one opinion among many, not a mandate.
- **Premature interfaces:** Even authors of widely copied Go service blueprints (notably Ben Johnson in `benbjohnson/wtf`) caution against introducing interfaces before multiple implementations or real test boundaries warrant them.

Instead, pick specific benchmark repos for the **specific design dimension** you are reviewing.

---

## Quick Reference Matrix

| Category | Repository | Primary Strength to Study | Relevance to `ai-telegram-link` |
| --- | --- | --- | --- |
| **Web / Service Reference** | [`benbjohnson/wtf`](https://github.com/benbjohnson/wtf) | Domain-at-root layout, small interfaces, clear app errors, `cmd/` wiring | Service wiring, replacing package-level globals, app-level error types |
| **DDD / Clean Architecture** | [`ThreeDotsLabs/wild-workouts-go-ddd-example`](https://github.com/ThreeDotsLabs/wild-workouts-go-ddd-example) | Step-by-step refactoring into DDD, CQRS, and integration tests | Evaluating whether/when domain logic justifies stronger separation |
| **Production Service Starter** | [`ardanlabs/service`](https://github.com/ardanlabs/service) | Minimal-dependency, Kubernetes-ready service structure | Config, graceful shutdown, error propagation from startup |
| **Go Team Web App** | [`golang/pkgsite`](https://github.com/golang/pkgsite) | Real-world frontend + worker architecture powering `pkg.go.dev` | Separating transport/handler logic from background work and storage |
| **Embedded Backend** | [PocketBase](https://ganigeorgiev.com/pocketbase) *(migrated off GitHub Oct 2026)* | Standalone binary + importable library with embedded DB | Designing a clean single-binary Go app backed by embedded storage |
| **Large-Scale Production System** | [`tailscale/tailscale`](https://github.com/tailscale/tailscale) | Clean package boundaries, disciplined types, invariant comments | Keeping package boundaries crisp as features and handlers grow |
| **Storage & Rigorous Testing** | [`etcd-io/bbolt`](https://github.com/etcd-io/bbolt) & [`cockroachdb/pebble`](https://github.com/cockroachdb/pebble) | API stability, transaction design, randomized/property testing | Embedded Bolt DB maintenance, migration, and storage test coverage |
| **Subsystems & Single-Module Layout** | [`prometheus/prometheus`](https://github.com/prometheus/prometheus) | Separating CLI/server binaries from reusable core packages | Splitting a growing `internal/handler` into cohesive subpackages |
| **Modular Server Platform** | [`caddyserver/caddy`](https://github.com/caddyserver/caddy) | Extensible module design and unified configuration | Optional inspiration if bot commands/providers ever become pluggable |
| **API Client / SDK** | [`google/go-github`](https://github.com/google/go-github) | Client structuring, `context`, auth delegation, typed errors | Wrapping Telegram / OpenAI / HTTP calls cleanly with `context.Context` |
| **High-Performance Library** | [`uber-go/zap`](https://github.com/uber-go/zap) | Zero-allocation design, ergonomic vs. hot-path API split | Structured logging conventions (this repo currently uses `zerolog`) |
| **Foundational Idioms** | Go Standard Library (`context`, `io`, `strings`) | Minimalist interfaces, testable `Example*` docs | Context propagation, small interfaces, documentation tests |
| **Standards & Pitfalls** | [`uber-go/guide`](https://github.com/uber-go/guide), [`teivah/100-go-mistakes`](https://github.com/teivah/100-go-mistakes) | Practical rules, goroutine safety, testing & linter checklist | Code review checklist, concurrency safety, `-race` testing |

---

## Mapping References to `ai-telegram-link`

When reviewing or improving specific parts of this repository, use the table below to jump straight to the most relevant reference:

| Area in This Repo | Current Snapshot | Best References to Inspect | What to Look For |
| --- | --- | --- | --- |
| **`cmd/tgptbot/main.go` & `internal/bot/bot.go`** | Minimal `main()` calls `bot.Run()`; startup helpers call `logging.Log.Fatal()` directly; DB path `"bot.db"` is hardcoded in `bot.Run()`. | `benbjohnson/wtf`, `ardanlabs/service` | Returning errors to `main()` instead of calling `Fatal` deep in packages; explicit configuration struct and dependency wiring; clean graceful shutdown. |
| **`internal/handler/handler.go`** (~840 lines) | Combines command routing, per-user pending-state maps (`pending*`), OpenAI client calls, HTTP audio download, and storage calls; uses package-level function variables for test stubbing. | `benbjohnson/wtf`, `tailscale/tailscale`, `prometheus/prometheus` | Grouping state & dependencies onto a handler/service struct (replacing package globals); protecting shared maps from concurrent update access; splitting cohesive responsibilities only where it improves clarity. |
| **OpenAI & HTTP calls in `internal/handler`** | `openAIResponses` and `openAITranscribe` currently call `context.Background()` instead of accepting caller `ctx`; `httpGetFunc` defaults to `http.Get`. | `google/go-github`, Go stdlib `context` | Propagating `context.Context` for cancellation/deadlines; configuring HTTP client timeouts; returning/inspecting typed errors where retry or user-facing mapping differs. |
| **`internal/storage/storage.go`** | Uses package-level `var db *bolt.DB` and archived `github.com/boltdb/bolt v1.3.1`; returns ad-hoc `errors.New(...)` strings; no dedicated `storage_test.go`. | `etcd-io/bbolt`, `benbjohnson/wtf` | Evaluating migration to maintained `go.etcd.io/bbolt`; encapsulating `*bbolt.DB` in a `Store` struct; defining sentinel/typed errors (`ErrNotFound`, etc.); adding transaction/edge-case tests with `t.TempDir()`. |
| **`internal/crypt/crypt.go`** | Package-level `aesGCM` initialized via env var with `Fatal` on error; no unit tests yet. | Go stdlib, `uber-go/guide` | Encapsulating cipher state in a small struct returned from a constructor (`New(key []byte) (*Cipher, error)`); round-trip, invalid-key, and tampered-ciphertext tests. |
| **`internal/logging/logging.go`** | Global `Log zerolog.Logger` with context helpers (`Context`, `WithUser`, `Ctx`). | `uber-go/guide`, `uber-go/zap` | Explicit logger ownership vs. context propagation; avoiding accidental nil/noop logger edge cases; consistent structured fields (`trace_id`, `user_id`, `event`). |
| **Tests (`internal/handler/*_test.go`)** | Good handler test coverage exists, while `storage`, `crypt`, `logging`, and `bot` currently have no unit tests; handler tests swap package-level function variables. | `quii/learn-go-with-tests`, `uber-go/guide`, `etcd-io/bbolt` | Constructor-injected fakes/interfaces instead of mutating globals; table-driven `t.Run` subtests; running `go test -race ./...`; avoiding shared state across tests. |
| **Concurrency & Error Review** | In-memory `pending*` maps and long-running Telegram update handling. | `uber-go/guide`, `teivah/100-go-mistakes` | Race checks on map access, goroutine lifecycle/cancellation, handling errors once (log or return, avoid duplicating), and static checks (`go vet`, `staticcheck`, `revive`, `errcheck`). |

> **Scope note:** The snapshot above reflects the repository state when this guide was added (December 2026). Re-check the current code before acting on any specific item.

---

## Detailed Reference Notes

### 1. Application Services & Architecture

- **[`benbjohnson/wtf`](https://github.com/benbjohnson/wtf) (WTF Dial):** One of the clearest blueprints for a pragmatic Go web/application service. Domain models and service interfaces live in the root package (`User`, `UserService`, `Dial`), concrete implementations sit in sibling subpackages (`sqlite`, `http`), and binaries in `cmd/wtf` and `cmd/wtfd` handle configuration, flags, and dependency wiring. It also demonstrates structured app-level error mapping (`ErrorCode`, `ErrorMessage`) and context helpers. Caveat: Ben Johnson himself advises against creating interfaces prematurely—import concrete types until mocking or multiple implementations genuinely justify an abstraction.
- **[`ThreeDotsLabs/wild-workouts-go-ddd-example`](https://github.com/ThreeDotsLabs/wild-workouts-go-ddd-example):** Best reference when domain complexity warrants heavier structure. Its tagged releases step through refactoring a Go service into DDD Lite, the repository pattern, Clean Architecture, basic CQRS, and Docker-based database integration tests—useful to study *when* extra layers pay off.
- **[`ardanlabs/service`](https://github.com/ardanlabs/service):** Actively maintained starter focused on production-grade Go services for Kubernetes with minimal external dependencies and idiomatic conventions.
- **[`golang/pkgsite`](https://github.com/golang/pkgsite):** The real codebase behind `pkg.go.dev`, maintained directly by the Go team. Useful for seeing idiomatic separation between a web frontend, background worker, PostgreSQL storage, and Redis cache.
- **[PocketBase](https://ganigeorgiev.com/pocketbase):** Studied for how cleanly a complete backend (embedded SQLite split into `data.db` and `auxiliary.db`, realtime SSE subscriptions, auth, and REST-ish API) doubles as both a standalone binary and an importable Go library. *(Note: GitHub repository was archived on October 26, 2026; active development and Go imports moved to `ganigeorgiev.com/pocketbase` with no official GitHub mirror.)*

### 2. Systems, Infrastructure & Multi-Package Scale

- **[`tailscale/tailscale`](https://github.com/tailscale/tailscale):** Widely recommended for seeing idiomatic Go hold up at scale. Houses `tailscaled`, the `tailscale` CLI, and shared packages (`tailcfg`, `apitype`, `controlclient`) that cleanly isolate protocol types, control-plane clients, and platform wrappers—with notably clear, invariant-focused comments.
- **[`etcd-io/bbolt`](https://github.com/etcd-io/bbolt):** Compact embedded key-value database (the actively maintained fork of `boltdb/bolt`, which this repo currently imports). Praised for disciplined API stability, semantic versioning, explicit read/write transaction boundaries, thorough unit tests, and randomized black-box testing for consistency and thread safety.
- **[`prometheus/prometheus`](https://github.com/prometheus/prometheus):** Strong example of a large single-module repository producing multiple binaries (`cmd/prometheus`, `cmd/promtool`) while isolating major subsystems into clear packages (`tsdb/`, `promql/`, `storage/remote/`), plugin-based discovery (`discovery/`), and HTTP test utilities.
- **[`caddyserver/caddy`](https://github.com/caddyserver/caddy):** Standout example of modular, extensible Go architecture. Models server components as pluggable modules ("Caddy apps") driven by a unified JSON config with pluggable adapters and no external runtime dependencies.
- **[`upspin/upspin`](https://github.com/upspin/upspin):** Experimental global naming and data-sharing framework often cited by Go veterans for clean, standard-library-feeling multi-package design.
- **[`cockroachdb/pebble`](https://github.com/cockroachdb/pebble) & [`cockroachdb/cockroach`](https://github.com/cockroachdb/cockroach):** Cited for high-rigor storage engineering and layered design. *(License note: since CockroachDB v24.3 in November 2024, self-hosted releases use the source-available CockroachDB Software License rather than an OSI-approved open-source license.)*

### 3. Libraries, SDKs & Idiomatic APIs

- **Go Standard Library ([`context`](https://pkg.go.dev/context), [`io`](https://pkg.go.dev/io), [`strings`](https://pkg.go.dev/strings)):** Go engineers consistently point back to the standard library for small, composable interfaces. Packages like `context` are compact enough to read end-to-end, and `strings` illustrates testable `Example*` functions (`// Output:` comments) verified directly by `go test`.
- **[`google/go-github`](https://github.com/google/go-github):** Textbook Go API client design: groups endpoints into logical services on the client, accepts `context.Context` for cancellation and deadlines, delegates auth to an injected `*http.Client` (e.g., `oauth2.TokenSource`), uses pointer fields for optional values where zero is meaningful, and returns typed errors (e.g., `*RateLimitError`, `*AcceptedError`).
- **[`uber-go/zap`](https://github.com/uber-go/zap):** Benchmark for performance-conscious library design, splitting ergonomics and hot-path performance (`SugaredLogger` vs. typed `Logger`) with a reflection-free JSON encoder and a stable `v1` public API.

### 4. Companion Standards & Testing References

- **[`uber-go/guide`](https://github.com/uber-go/guide):** Practical team conventions covering compile-time interface compliance checks (`var _ Interface = (*Impl)(nil)`), bounded goroutine lifecycles, channel sizing (unbuffered or size 1), zero-value mutexes, handling errors once, table-driven tests, and recommended linters (`go vet`, `staticcheck`, `revive`, `errcheck`).
- **[`teivah/100-go-mistakes`](https://github.com/teivah/100-go-mistakes):** Focused catalog of subtle Go bugs and anti-patterns (context misuse, concurrency traps, map/slice gotchas, error handling, testing pitfalls).
- **[`quii/learn-go-with-tests`](https://github.com/quii/learn-go-with-tests):** Practical TDD guide built around Go's standard `testing` package (`t.Run` subtests, table-driven tests, dependency injection, and `-race`).

---

## Suggested Reading Order for a Design Review

If you only have time for a few references before reviewing or refactoring `ai-telegram-link`:

1. **`uber-go/guide`** — Fast checklist for globals, error handling, concurrency, and test style.
2. **`benbjohnson/wtf`** — Cleanest model for a small-to-medium Go service with explicit wiring and app-level errors.
3. **`google/go-github`** — Idiomatic `context.Context`, `*http.Client`, and typed-error patterns for outbound API calls.
4. **`etcd-io/bbolt`** — Directly relevant to this repository's Bolt DB dependency and storage testing.
5. **`tailscale/tailscale`** — Reference for keeping package boundaries and comments crisp as the codebase grows.
