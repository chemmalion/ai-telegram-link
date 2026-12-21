# Benchmark References

Curated index of recognized Go repositories, documentation frameworks, and AI-workflow standards consulted when designing, reviewing, or evolving `ai-telegram-link`.

> **Curation policy (see [ADR-0008](adr/0008-living-architecture-and-curated-reference-repos.md)):**
> - Every entry must name the **specific aspect(s)** for which it is referenced (or may prospectively be referenced) by `ai-telegram-link`.
> - When a new respected repository proves valuable during design or architecture evolution, add it here with its referenced aspects.
> - Remove entries that no longer fit `ai-telegram-link`'s trajectory rather than letting the list accumulate dead weight.
> - **Never embed volatile code snapshots here:** Current system structure lives in [architecture/README.md](architecture/README.md), and current design gaps live in [issues/README.md](issues/README.md).

---

## 1. Philosophy: What to Follow (and What Not to Copy)

There is no single repository that experienced engineers treat as a universal template. Go favors pragmatic simplicity, explicit data flow, and incremental refactoring over upfront framework ceremonies.

Common anti-templates to avoid copying blindly for a service of this size:

- **Massive distributed systems (`kubernetes/kubernetes`, `GoogleContainerTools/skaffold`):** Scale-driven abstractions, code generation, and deep layering add unnecessary indirection for a small single-binary service.
- **`golang-standards/project-layout`:** Not an official Go standard; treat as one opinion among many, not a mandate.
- **Heavy DDD / Clean Architecture templates (e.g., `ThreeDotsLabs/wild-workouts-go-ddd-example`):** Useful only as a counter-reference to recognize *when* multi-layer DDD/CQRS boilerplate is overkill relative to domain complexity.
- **Premature interfaces:** Even authors of widely respected Go blueprints (`benbjohnson/wtf`) caution against defining interfaces before test boundaries or multiple implementations genuinely warrant them.

Pick a specific benchmark repository for the **specific design dimension** under review.

---

## 2. Go Engineering & Architecture References

| Category | Reference | Referenced Aspects for `ai-telegram-link` |
| --- | --- | --- |
| **Pragmatic Service Blueprint** | [`benbjohnson/wtf`](https://github.com/benbjohnson/wtf) | Flat package layout, thin `cmd/` composition root, small consumer-owned interfaces, clean domain types isolating third-party SDKs, sentinel/app errors. |
| **Production Service Lifecycle** | [`ardanlabs/service`](https://github.com/ardanlabs/service) | Typed validated startup config, returning errors to `main()`, graceful shutdown with bounded worker drain windows. |
| **Transport vs. Core Separation** | [`golang/pkgsite`](https://github.com/golang/pkgsite) | Decoupling transport/runtime delivery from request handlers, background workers, and pluggable storage (directly relevant to long-polling + future serverless modes). |
| **Single-Binary Embedded Backend** | [PocketBase](https://ganigeorgiev.com/pocketbase) *(moved off GitHub Oct 2026)* | Designing a clean standalone binary backed by embedded storage without unnecessary operational moving parts. |
| **Package Boundaries & Invariants** | [`tailscale/tailscale`](https://github.com/tailscale/tailscale) | Crisp package boundaries, disciplined types, explicit logger injection, and invariant-focused comments that hold up as features grow. |
| **Embedded KV Storage & Testing** | [`etcd-io/bbolt`](https://github.com/etcd-io/bbolt) | Safe `bbolt` transaction lifetimes, byte-slice copying, dirty-tx semantics (`Stats().KeyN` vs cursor), API stability, and raw on-disk schema contract testing. |
| **Multi-Binary Single-Module Layout** | [`prometheus/prometheus`](https://github.com/prometheus/prometheus) | Structuring one Go module to support multiple `cmd/` entrypoints (e.g., future `cmd/tgptbot-cloudrun` alongside `cmd/tgptbot`), explicit logger injection, and cohesive subsystem decomposition. |
| **Outbound API & HTTP Clients** | [`google/go-github`](https://github.com/google/go-github) | `context.Context` propagation, explicit `*http.Client` / per-request timeouts, typed errors, and clean client adapters around external HTTP APIs (Telegram, OpenAI). |
| **Foundational Go Idioms** | Go Standard Library (`context`, `io`, `strings`) | Minimalist interfaces, composition over inheritance, testable `Example*` documentation, and standard-library-first solutions. |
| **Style, Pitfalls & Classic TDD** | [`uber-go/guide`](https://github.com/uber-go/guide), [`teivah/100-go-mistakes`](https://github.com/teivah/100-go-mistakes), [`quii/learn-go-with-tests`](https://github.com/quii/learn-go-with-tests) | Handling errors once, bounded goroutines, zero-value mutexes, compile-time interface checks, Classic TDD with fakes, table-driven `t.Run`, and `-race` testing. |

---

## 3. Documentation, Architecture & AI-Workflow References

| Category | Reference | Referenced Aspects for `ai-telegram-link` |
| --- | --- | --- |
| **Go Engineering Docs Layout** | [`thanos-io/thanos`](https://github.com/thanos-io/thanos) (`docs/`) | Clean separation under `docs/` into architecture/components, decisions/proposals, and engineering guides while keeping repository root minimal. |
| **Living Architecture Map** | [`rust-lang/rust-analyzer`](https://github.com/rust-lang/rust-analyzer) (`ARCHITECTURE.md` / `matklad`) | Coarse, low-rot architecture overview: bird's-eye problem map, package codemap ("where does X live?"), and cross-cutting invariants without brittle line-level duplication. |
| **Lightweight ADRs** | [`adr/madr`](https://github.com/adr/madr) | Standardized Markdown Architectural Decision Records (`Status`, `Context`, `Decision`, `Consequences`) supporting `Superseded by` evolution. |
| **Evolution-Friendly Design Records** | [`cockroachdb/cockroach`](https://github.com/cockroachdb/cockroach) (`docs/RFCS/`) | Recording design rationale, trade-offs, and invariants in Git as evolving engineering history rather than static decrees. |
| **Documentation Separation** | [Diátaxis](https://diataxis.fr/) *(used by HashiCorp, Django, Canonical)* | Separating user/operator runbooks (`README.md`) from reference specs (`architecture/`, `requirements/`), hard rules (`invariants.md`, `guidelines.md`), and task workflows. |
| **AI-Adapted Repo & Skills** | [`agents.md`](https://agents.md/) & [`agentskills.io`](https://agentskills.io/) | **Progressive disclosure**: lean root `AGENTS.md` (commands, hard rails, pointers), deep docs loaded on demand from `docs/`, and task-triggered workflows in `.agents/skills/<name>/SKILL.md`. |

---

## 4. Suggested Reading Order for a Design Review

1. **[`uber-go/guide`](https://github.com/uber-go/guide)** & **[`teivah/100-go-mistakes`](https://github.com/teivah/100-go-mistakes)** — Fast checklist for error handling, concurrency, goroutine lifetimes, and test hygiene.
2. **[`benbjohnson/wtf`](https://github.com/benbjohnson/wtf)** & **[`ardanlabs/service`](https://github.com/ardanlabs/service)** — Service wiring, small interfaces, domain boundaries, and graceful shutdown.
3. **[`google/go-github`](https://github.com/google/go-github)** — Timeouts, `context.Context`, and typed errors for Telegram/OpenAI/HTTP calls.
4. **[`etcd-io/bbolt`](https://github.com/etcd-io/bbolt)** — Transaction safety, schema compatibility, and storage testing.
5. **[`thanos-io/thanos`](https://github.com/thanos-io/thanos)** & **[`adr/madr`](https://github.com/adr/madr)** — Keeping architecture docs, ADRs, and issues crisp as the repo evolves.
