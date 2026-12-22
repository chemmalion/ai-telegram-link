# Architecture Decision Records (ADRs)

> **Living-snapshot policy:** Recording a decision as an ADR captures *why* the repository currently works the way it does—it does **not** lock the project into that choice forever. Any ADR here may be critically challenged, revised, or superseded (`Status: Superseded by ADR-XXXX`) whenever new requirements, operational experience, or better benchmark designs justify a change.

Use [TEMPLATE.md](TEMPLATE.md) (lightweight MADR style) when adding or superseding a decision.

---

## Index

| ID | Title | Category | Status | Date |
| --- | --- | --- | --- | --- |
| [ADR-0001](0001-flat-internal-layout-and-consumer-interfaces.md) | Flat `internal/` Package Layout & Consumer-Owned Interfaces | Architecture | Accepted | 2026-12-22 |
| [ADR-0002](0002-embedded-bbolt-and-live-schema-compatibility.md) | Embedded `go.etcd.io/bbolt` & Live `bot.db` Schema Compatibility | Architecture | Accepted | 2026-12-22 |
| [ADR-0003](0003-fail-closed-user-allowlist-authorization.md) | Fail-Closed User-ID Allowlist Authorization | Architecture | Accepted | 2026-12-22 |
| [ADR-0004](0004-transport-agnostic-handler-core.md) | Transport-Agnostic Handler Core for Dual-Mode Portability | Architecture | Accepted | 2026-12-22 |
| [ADR-0005](0005-explicit-constructor-injected-zerolog-logging.md) | Explicit Constructor-Injected `zerolog` Logging | Architecture | Accepted | 2026-12-22 |
| [ADR-0006](0006-three-factor-verification-requirements-tests-code.md) | Three-Factor Verification (Requirements ↔ Primary Spec Tests ↔ Code) | Governance | Accepted | 2026-12-22 |
| [ADR-0007](0007-single-source-of-truth-and-go-pragmatic-deduplication.md) | Single Source of Truth & Go-Pragmatic Deduplication | Governance | Accepted | 2026-12-22 |
| [ADR-0008](0008-living-architecture-and-curated-reference-repos.md) | Living Architecture & Curated Reference Repository Index | Governance | Accepted | 2026-12-22 |
