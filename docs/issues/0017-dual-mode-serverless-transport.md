# Issue 0017: Optional Dual-Mode Serverless Transport (`cmd/tgptbot-cloudrun`)

- **Severity:** Backlog
- **Status:** Open
- **Area:** Architecture / Transport (`cmd/`, `internal/handler`)
- **Source:** Migrated Backlog (originally in `docs/README.md`)
- **Discovery Anchor:** `4bd6002`

## Locations

- `cmd/` (future sibling entrypoint, e.g. `cmd/tgptbot-cloudrun`)
- `internal/handler/` (transport-agnostic core)

## Problem & Impact

The service currently supports only long-polling + embedded `bbolt` on a single host (`cmd/tgptbot`). Adding a serverless mode (such as Google Cloud Run HTTP webhooks + ordered Pub/Sub + external store/pending store) should reuse the same core `internal/handler` logic without duplicating bot behavior or breaking the EC2 single-binary deployment.

## Direction / Fix Sketch

- Complete prerequisite decoupling ([Issue 0006](0006-dispatcher-handler-coupling-redundant-reads-and-command-race.md), [Issue 0007](0007-oversized-store-interface-and-leaky-openai-sdk-types.md), [Issue 0011](0011-split-domain-defaults-and-env-var-leakage-in-handler.md)) first so `Handler.HandleUpdate`, `Store`, and `PendingStore` are cleanly portable.
- Introduce a separate entrypoint under `cmd/` and external-store adapters only when an explicit serverless deployment design is approved (per [System Invariants](../invariants.md#5-transport-agnostic-core-boundary)).

## References

- [System Invariants](../invariants.md#5-transport-agnostic-core-boundary)
- [ADR-0004: Transport-Agnostic Handler Core](../adr/0004-transport-agnostic-handler-core.md)
- `golang/pkgsite`, `prometheus/prometheus` ([Benchmark References](../references.md))

## Acceptance Criteria

- [ ] Separate approved design / ADR before introducing any cloud SDK dependencies.
- [ ] Both `cmd/tgptbot` (long-polling + `bbolt`) and any new serverless entrypoint share `internal/handler` without diverging behavior.
