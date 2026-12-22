# Requirements

Living repository specifications describing *what* `ai-telegram-link` must do, *why* (rationale), and which **Primary Spec Tests** verify each behavior.

> **Living-snapshot policy:** Requirements in this directory are **not written in stone** and are never evolution-closed. They capture the current snapshot of intended behavior and its rationale, and should evolve openly whenever product needs or system design change.

---

## Three-Factor Verification Contract

Per [ADR-0006](../adr/0006-three-factor-verification-requirements-tests-code.md), behavioral integrity relies on three linked factors:

**Requirements (`docs/requirements/`) ↔ Primary Spec Tests (`*_test.go`) ↔ Production Code**

- **Primary Spec Tests** (shorthand: *Primary Tests*) are the authoritative Go tests bound to a requirement ID.
- Changing production code or weakening/editing a Primary Spec Test in a way that contradicts its linked requirement is invalid unless the requirement itself is intentionally updated with clear rationale.
- See [TDD, API & 4-Stage Workflow](../workflow/tdd-and-api.md) for how requirements are authored, refined, and protected against silent drift across stages.

---

## Conventions

- **Domain-slug filenames:** Name each document after its durable capability (e.g., `user-authorization.md`), not a chronological number.
- **Semantic kebab-case IDs (no cryptic numbers):**
  - Capability ID: `req-<domain-slug>` (e.g., `req-user-authorization`).
  - Individual requirement IDs: `req-<domain-slug>-<specific-behavior>` (e.g., `req-user-authorization-fail-closed-startup`). The ID itself should convey intent wherever it appears in tests, plans, or diffs.
- **Bidirectional linking:**
  1. Each requirement file maps every requirement ID to exact Go test function names and file paths (no fragile line numbers).
  2. Each linked Go test carries a plain fence comment immediately above `func Test...`:
     ```go
     // Primary Spec Test for req-<capability>-<aspect> (docs/requirements/<capability>.md).
     ```
- **Template:** Use [TEMPLATE.md](TEMPLATE.md) when adding a new capability document. Requirements for existing areas are added incrementally as features or fixes touch them rather than via an upfront full-codebase backfill.

---

## Index

| Capability ID | Document | Status | Linked Primary Spec Tests |
| --- | --- | --- | --- |
| `req-user-authorization` | [user-authorization.md](user-authorization.md) | Living Snapshot | `internal/config/config_test.go`, `internal/handler/handler_test.go`, `internal/bot/bot_test.go` |
