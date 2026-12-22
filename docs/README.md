# Documentation

Navigation index for maintaining, reviewing, and evolving `ai-telegram-link`. User setup, Telegram commands, and Docker/AWS runbook instructions live in the repository root [README.md](../README.md).

## Core Contracts & Standards

- [System Invariants](invariants.md) — Hard, falsifiable runtime, data, security, and boundary invariants (single source of truth).
- [Requirements](requirements/README.md) — Living functional/non-functional specifications with rationale, Given-When-Then matrices, and linked Primary Spec Tests.
- [Go Design & Implementation Guidelines](guidelines.md) — Idiomatic Go conventions for errors, concurrency, logging, HTTP clients, and testing.
- [Benchmark References](references.md) — Curated Go, documentation, and AI-workflow reference repositories with explicit curation rules.

## System Design & Decisions

- [Architecture & Software Design](architecture/README.md) — Living overview of the current system design, package codemap, data flows, and boundaries.
- [Architecture Decision Records (ADRs)](adr/README.md) — Formalized snapshots of current architectural and engineering-governance decisions (evolvable and supersedable).

## Engineering Workflow & Tracked Work

- [TDD, API Formalization & 4-Stage Lifecycle](workflow/tdd-and-api.md) — 4-stage change lifecycle (`Planning & Requirements -> TDD/API -> Implementation -> Design Review`), fast-track rules, Go Classic TDD, and drift governance.
- [Issues & Backlog Index](issues/README.md) — Severity-sorted index of open design review findings and deferred enhancements. **Start here when picking up next work.**
