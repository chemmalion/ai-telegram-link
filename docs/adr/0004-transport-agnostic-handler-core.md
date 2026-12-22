# ADR-0004: Transport-Agnostic Handler Core for Dual-Mode Portability

- **Status:** Accepted
- **Category:** Architecture
- **Date:** 2026-12-22
- **References:** `golang/pkgsite`, `prometheus/prometheus` ([docs/references.md](../references.md)), [System Invariants](../invariants.md#5-transport-agnostic-core-boundary), [Issue 0006](../issues/0006-dispatcher-handler-coupling-redundant-reads-and-command-race.md), [Issue 0017](../issues/0017-dual-mode-serverless-transport.md)

> Note: This ADR is a snapshot of current rationale, not an eternal constraint. Supersede it whenever evolving service reality favors a better design.

## Context

Today the bot runs via Telegram long-polling on a single EC2 instance (`cmd/tgptbot` + `internal/bot`). In the future, the service may also support a serverless transport (for example, Cloud Run HTTP webhooks + ordered Pub/Sub + external persistence) without maintaining two divergent bot implementations or adding premature cloud SDK dependencies today.

## Decision

- Keep `internal/handler` free of long-polling loops, HTTP server lifecycles, signal handling, and speculative cloud SDKs.
- Express core update processing around `HandleUpdate(ctx context.Context, upd *models.Update)` backed by injected persistence (`Store`, `PendingStore`) and outbound clients (`Bot`, `AIClient`, `MediaFetcher`).
- Keep long-polling startup and shutdown wiring in `internal/bot` and `cmd/tgptbot`.

## Consequences

- **Positive:** A future serverless binary (`cmd/tgptbot-cloudrun`) can reuse the exact same command, pending-state, and chat logic while swapping only transport and storage adapters.
- **Negative / Trade-offs:** Long-polling's per-thread FIFO pre-reservation (`handler.Dispatcher` + `preReservedTicket`) currently still lives inside `internal/handler/queue.go`, partially blurring this boundary until decoupled ([Issue 0006](../issues/0006-dispatcher-handler-coupling-redundant-reads-and-command-race.md)).

## Revisit Triggers

- Adopting an actual serverless deployment (which will validate and refine the transport/queue/pending boundaries in practice).
- Deciding permanently to remain single-node EC2-only, which would allow simplifying transport-portability abstractions.
