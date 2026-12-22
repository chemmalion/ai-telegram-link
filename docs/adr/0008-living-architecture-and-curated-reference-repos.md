# ADR-0008: Living Architecture & Curated Reference Repository Index

- **Status:** Accepted
- **Category:** Governance
- **Date:** 2026-12-22
- **References:** `rust-lang/rust-analyzer` (`ARCHITECTURE.md`), `thanos-io/thanos`, `cockroachdb/cockroach` (`docs/RFCS/`), `adr/madr` ([docs/references.md](../references.md))

> Note: This ADR is a snapshot of current governance rationale, not an eternal constraint. Supersede it whenever evolving workflow experience favors a better practice.

## Context

Architecture docs, ADRs, and benchmark reference lists often fail in two opposite ways: either teams treat early design documents as immutable dogma that resists necessary refactoring, or reference lists accumulate stale snapshots and irrelevant repositories that mislead future contributors and AI coding agents.

## Decision

- **Evolution-open snapshots:** Explicitly treat `docs/architecture/README.md`, `docs/adr/`, and future `docs/requirements/` as **living snapshots** of current repository reality. Every design choice remains open to critique and replacement as the service evolves.
- **Actively curated reference index (`docs/references.md`):**
  - Benchmark `ai-telegram-link`'s architecture, Go code, docs layout, and AI workflows against recognized, respectable repositories listed in `docs/references.md`.
  - Every listed repository must state the **specific aspect(s)** for which it is referenced (or prospectively relevant).
  - Add newly discovered high-value reference repos when used in reviews/design; **prune** repositories that no longer fit the service's direction.
  - Keep volatile codebase state out of `docs/references.md` (current structure belongs in `docs/architecture/README.md`, gaps in `docs/issues/`).

## Consequences

- **Positive:** Keeps AI-agent context accurate, grounded in proven real-world engineering experience, and free from stale advice or cargo-culted templates.
- **Negative / Trade-offs:** Requires light periodic curation during design reviews (`go-review`) when adding new references or retiring superseded ADRs.

## Revisit Triggers

- The repository splits into multiple independent services or modules that warrant separate architecture/reference catalogs per service.
