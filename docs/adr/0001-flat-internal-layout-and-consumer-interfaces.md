# ADR-0001: Flat `internal/` Package Layout & Consumer-Owned Interfaces

- **Status:** Accepted
- **Category:** Architecture
- **Date:** 2026-12-22
- **References:** `benbjohnson/wtf`, `tailscale/tailscale` ([docs/references.md](../references.md)), [Issue 0007](../issues/0007-oversized-store-interface-and-leaky-openai-sdk-types.md)

> Note: This ADR is a snapshot of current rationale, not an eternal constraint. Supersede it whenever evolving service reality favors a better design.

## Context

`ai-telegram-link` is a compact single-binary Go service (~2k non-test LOC across 6 packages). Early iterations suffered from package-level global state and a single monolithic handler file, while multi-layer DDD/Clean Architecture templates (domain/usecase/repository/delivery directories) would introduce excessive indirection and churn for a codebase of this size.

## Decision

- Keep a flat, pragmatic package layout under `internal/` (`config`, `bot`, `handler`, `storage`, `logging`) with a thin composition root in `cmd/tgptbot`.
- Split growing packages (such as `internal/handler`) into cohesive sibling files (`handler.go`, `commands.go`, `pending.go`, `chat.go`, `queue.go`, `openai.go`) before creating new subpackages.
- Wire stateful dependencies explicitly via constructors (`handler.New`, `storage.Open`, `logging.New`) and define interfaces on the consumer side (`handler.Bot`, `handler.Store`, `handler.PendingStore`, `handler.AIClient`, `handler.MediaFetcher`) rather than provider-side interfaces or global mutable stubs.

## Consequences

- **Positive:** Fast navigation for humans and AI agents, zero global mutable state, parallel-safe unit tests, and minimal boilerplate.
- **Negative / Trade-offs:** Consumer interfaces can drift into wide 1:1 mirrors or leak third-party SDK types if left unchecked (actively tracked in [Issue 0007](../issues/0007-oversized-store-interface-and-leaky-openai-sdk-types.md) to slim `Store` and isolate `openai-go/v2` behind domain request structs).

## Revisit Triggers

- Multiple distinct business domains emerge with independent lifecycles or teams, justifying dedicated domain subpackages.
- A second binary (`cmd/tgptbot-cloudrun`) requires shared domain types extracted outside `internal/handler`.
