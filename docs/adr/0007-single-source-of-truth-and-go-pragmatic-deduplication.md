# ADR-0007: Single Source of Truth & Go-Pragmatic Deduplication

- **Status:** Accepted
- **Category:** Governance
- **Date:** 2026-12-22
- **References:** Go Proverbs, `benbjohnson/wtf`, `agents.md` ([docs/references.md](../references.md))

> Note: This ADR is a snapshot of current governance rationale, not an eternal constraint. Supersede it whenever evolving workflow experience favors a better practice.

## Context

Both documentation and Go code degrade quickly when facts or domain invariants are copied across multiple files—e.g., duplicating system invariants across `AGENTS.md` and `docs/guidelines.md`, duplicating backlog lists, or splitting domain defaults between `internal/storage` and `internal/handler`. At the same time, over-aggressive DRY in Go creates leaky shared abstractions and fragile cross-package coupling.

## Decision

- **Single Source of Truth for contracts & documentation:** Each authoritative concept has **one** canonical home (e.g., hard invariants in `docs/invariants.md`, tracked work in `docs/issues/README.md`, config env parsing in `internal/config`, domain defaults in one owner). Other files link to the source rather than copying paragraphs.
- **Go-pragmatic deduplication in code:** Follow Go's proverb (*"A little copying is better than a little dependency"*). Consolidate code when two sites enforce the **same domain invariant** or state contract; tolerate small local copying when extracting a shared abstraction would blur package boundaries or increase coupling.
- **Lockstep enforcement:** Whenever two sites genuinely must stay in sync (such as env var lists, command tables, schema constants, or docs indices), prefer a **shared unit/invariant test** first; fall back to a plain comment (`// Must stay in sync with <file/symbol>.`) only when a test is impractical.

## Consequences

- **Positive:** Eliminates doc drift and split domain ownership while keeping Go packages decoupled and idiomatic.
- **Negative / Trade-offs:** Requires judgment during design review to distinguish true invariant duplication (fix it) from harmless local Go repetition (leave it).

## Revisit Triggers

- Growth of shared schema/command definitions makes code generation or automated doc/index lint checks worthwhile.
