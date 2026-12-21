# Go Design & Implementation Guidelines

Engineering conventions for designing, implementing, and reviewing Go code in `ai-telegram-link`. These rules adapt practices from the benchmark Go projects cataloged in [go-design-references.md](go-design-references.md) (`benbjohnson/wtf`, `etcd-io/bbolt`, `google/go-github`, `tailscale/tailscale`, `ardanlabs/service`, `uber-go/guide`, `teivah/100-go-mistakes`, and the Go standard library) to this repository's actual stack and deployment footprint.

> **Transition note:** `internal/config`, `internal/storage`, `internal/logging`, and `internal/bot` now use explicit constructor injection (Phase 3A). Legacy package-level globals, test-stub vars in `internal/handler`, and small Phase 3A transitional bridges (`internal/storage/legacy.go`, `internal/logging/legacy.go`) remain targeted for removal in Phase 3B. Apply these guidelines to all new code and incrementally when refactoring existing packages.

---

## 1. Architecture & Serverless-Ready Boundaries

- **Stay flat and pragmatic (`benbjohnson/wtf`):** Keep packages cohesive under `internal/` rather than introducing multi-layer DDD or Clean Architecture boilerplate. Split a growing package (such as `internal/handler`) into sibling files within the same package before creating new packages.
- **Composition roots live in `cmd/`:** Binaries under `cmd/<name>/main.go` own configuration loading, dependency wiring, OS signal handling (`os.Interrupt` + `syscall.SIGTERM`), and graceful teardown (`defer store.Close()`).
- **Transport-agnostic core (`internal/handler`):** Update handling must accept `(ctx context.Context, upd *models.Update)` without embedding long-polling loops, HTTP server handlers, or process-lifecycle logic. Keeping transport cleanly outside `internal/handler` lets long-polling (`cmd/tgptbot`) and future serverless transports (e.g., Google Cloud Run HTTP webhooks + Pub/Sub) share the same core logic without duplicating behavior.
- **Small, consumer-owned interfaces:** Define narrow interfaces where they are consumed (`Bot`, `Store`, `PendingStore`, `AIClient`, `MediaFetcher`) rather than wide provider-side interfaces. Do not introduce interfaces prematurely—add them where testing boundaries or multiple backends (e.g., BoltDB + in-memory map vs. external serverless store) justify them.
- **No speculative cloud code:** Keep boundaries portable in pure Go, but do not add Cloud Run, Pub/Sub, Firestore, or WASM SDKs until a specific migration design is approved.
- **Avoid package-level mutable state:** Construct stateful components (`Store`, `Handler`, `Config`, HTTP/AI clients) explicitly and pass dependencies through constructors. Do not introduce new package globals or mutable function-variable test stubs.

---

## 2. Configuration & Startup

- **Centralized, validated configuration:** Parse environment variables in one place into a typed `Config` struct and validate required settings before starting network loops or opening resources.
- **Return errors to `main()`:** Never call `os.Exit` or `log.Fatal` inside `internal/*` packages. Return wrapped errors to `cmd/` so `defer` cleanups run and startup logic remains unit-testable.
- **Fail closed on security settings:** Authorization controls such as `TBOT_ALLOWED_USER_IDS` must never silently fall open when misconfigured or populated with placeholder strings (e.g., `--ABSENT--`). Reject invalid entries explicitly at startup.
- **No hardcoded environment assumptions:** Keep database paths, timeouts, and optional settings (such as web-search location/timezone) configurable with clear defaults rather than hardcoded inside handler logic.

---

## 3. Error Handling

- **Handle errors once (`uber-go/guide`):** Either wrap and return an error with context (`fmt.Errorf("load project %q: %w", name, err)`) or log/handle it at the boundary—do not log and re-return the same error, and do not silently discard errors with `_` on storage, I/O, or Telegram API calls.
- **Sentinel and typed errors:** Define package-level sentinel errors (e.g., `var ErrNotFound = errors.New("not found")`) or typed error structs for expected conditions so callers inspect them with `errors.Is` / `errors.As` instead of matching error strings.
- **Defensive HTTP client calls (`google/go-github`):** Never use package-level `http.Get` or `http.DefaultClient` (which has no timeout). Use an injected `*http.Client` with explicit timeouts, construct requests with `http.NewRequestWithContext`, check `resp.StatusCode`, always close `resp.Body`, and bound untrusted reads with `io.LimitReader`.

---

## 4. Concurrency, Context & Lifecycles

- **Propagate `context.Context` everywhere:** Pass the caller's `ctx` into every Telegram, OpenAI, and HTTP request. Never hardcode `context.Background()` inside request or update handlers.
- **Assume concurrent update execution:** `github.com/go-telegram/bot` dispatches updates concurrently. Protect any in-memory shared mutable state (such as interactive pending-prompt maps) with a zero-value `sync.Mutex` or `sync.RWMutex`, and never expose internal map references outside the lock.
- **Bound every goroutine (`uber-go/guide`):** Know how every spawned goroutine terminates. Select on `<-ctx.Done()` in loops, always `defer ticker.Stop()`, and prefer unbuffered or size-1 buffered channels (`make(chan T, 1)`) so worker goroutines cannot leak if the receiver exits early.
- **Guard nullable Telegram fields:** Validate `upd.Message`, `msg.From`, and API response structs (e.g., the `*models.Message` returned by `SendMessage`) before dereferencing fields. Channel posts, anonymous group admins, and failed API calls can yield `nil` pointers.
- **Graceful shutdown:** Catch both `os.Interrupt` (`SIGINT`) and `syscall.SIGTERM` (sent by Docker/Kubernetes/Cloud Run), cancel the root context, let in-flight updates finish within shutdown deadlines, and close storage cleanly.

---

## 5. Storage & Schema Compatibility (BoltDB / `bbolt`)

- **Use maintained `go.etcd.io/bbolt`:** Prefer `go.etcd.io/bbolt` over archived `github.com/boltdb/bolt` (which fails Go's `-race` / `checkptr` checks).
- **Copy slices out of transactions:** Byte slices returned by `b.Get` inside `db.View` are only valid for the lifetime of the transaction. Always copy (`append([]byte(nil), v...)`) or unmarshal before leaving the transaction callback.
- **Keep multi-step operations atomic:** Perform related reads or count+delete mutations inside a single `View` or `Update` transaction rather than splitting them across separate transactions. Batch per-message config reads where practical.
- **Preserve live production schema:** The existing buckets (`projects`, `mapping`, `models`, `rules`, `history_limits`, `history`, `websearch`, `reasoning`, `transcribe`) and key formats (`chatID:topicID`, BigEndian `uint64` history sequences) are live data contracts on production `bot.db`. Any schema change requires an explicit, reversible migration plan and backup verification.

---

## 6. Logging, Secrets & Telegram/UTF-8 Hygiene

- **Structured `zerolog` fields & explicit logger injection (`prometheus/prometheus`, `caddyserver/caddy`, `tailscale/tailscale`, `benbjohnson/wtf`):** Construct `zerolog.Logger` via `logging.New(level, w)` (defaulting a `nil` writer safely to `io.Discard`) and inject it through constructors instead of keeping a global `logging.Log` singleton or hiding loggers inside `context.Context`. At request entry, derive a local child logger with `logging.WithTrace(logger)` and attach `user_id`, `event`, and `project` fields explicitly as you pass the logger to helpers.
- **Protect secrets and user privacy:** Never log API keys, bot tokens, master keys, or full raw credentials. Keep message snippets short and treat application logs as sensitive. Be mindful when passing Telegram file download links (which contain the bot token) to third-party APIs.
- **UTF-8 and Telegram UTF-16 awareness:** Truncate or split strings by `[]rune`, never raw byte offsets (`s[:n]` splits multi-byte UTF-8 characters). When parsing Telegram message entities (`MessageEntityTypeBotCommand`), account for Telegram's UTF-16 code-unit offsets/lengths and strip optional `@BotUsername` suffixes from group commands.

---

## 7. Testing, Duplication & Static Analysis

- **Idiomatic `testing` (`quii/learn-go-with-tests`, `uber-go/guide`):** Prefer table-driven tests with `t.Run` subtests, `t.TempDir()` for temporary BoltDB files, and `t.Cleanup` for resource teardown.
- **Parallel-safe tests:** Inject fakes/doubles via constructors rather than mutating package-level globals so tests are isolated and can call `t.Parallel()`.
- **Compile-time interface checks:** Where a struct is intended to satisfy an interface, assert it at compile time (`var _ Bot = (*tg.Bot)(nil)`).
- **Duplication vs. coupling (Go Proverbs):** *"A little copying is better than a little dependency."* Reuse shared helpers when code shares the same domain invariant; accept small local copying when decoupling is cleaner. When two sites must stay in lockstep (e.g., command definitions, config keys, schema constants), enforce consistency with a **shared unit test** first, and fall back to a plain comment (`// Must stay in sync with <file/symbol>.`) only when a test is impractical.
- **Required verification checks:**
  - Always run `go vet ./...`, `go test -race ./...`, and `golangci-lint run`.
  - Let `.golangci.yml` and CI enforce mechanical rules (`govet`, `staticcheck`, `ineffassign`, `unused`, `errcheck`, and staged `revive`) rather than repeating lint rules in prose.
