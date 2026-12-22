# Requirement: <Capability Title>

- **Capability ID:** `req-<domain-slug>`
- **Status:** Living Snapshot | Draft | Deprecated
- **Last Updated:** YYYY-MM-DD
- **Related Invariants / ADRs:** *(links to [invariants.md](../invariants.md) or [ADRs](../adr/README.md))*

> **Living-snapshot note:** This document represents the current understanding of intended behavior and rationale—not an evolution-closed decree. Update it openly (with rationale) as the service evolves.

## Problem & Rationale

Describe the underlying problem, user need, failure mode, or security risk that motivates these requirements.

## Functional Requirements

- **`req-<domain-slug>-<behavior-a>`:** Clear, falsifiable statement of required behavior. *(Rationale: brief why if distinct from above.)*
- **`req-<domain-slug>-<behavior-b>`:** Clear, falsifiable statement of required behavior.

## Non-Functional Requirements

- **`req-<domain-slug>-<constraint-a>`:** Security, concurrency, latency, compatibility, or operational requirement.

## Behavior Matrix (Given-When-Then)

Relaxed, Go-pragmatic scenario table matching table-driven `t.Run` thinking:

| Scenario | Req ID | Given | When | Then |
| --- | --- | --- | --- | --- |
| `<short scenario>` | `req-<domain-slug>-<behavior-a>` | `<precondition>` | `<trigger / input>` | `<observable outcome>` |

## Linked Primary Spec Tests

Authoritative Go tests forming the 3-factor contract with these requirements (each test function carries a matching `// Primary Spec Test for req-...` fence comment):

| Req ID | Test Function | File | What It Verifies |
| --- | --- | --- | --- |
| `req-<domain-slug>-<behavior-a>` | `TestExample` | `internal/<pkg>/<file>_test.go` | `<concise verification scope>` |

## Revision & Drift Log

Record deliberate behavioral evolutions and any unavoidable late-stage drift (see [TDD, API & 4-Stage Workflow](../workflow/tdd-and-api.md)):

| Date | Stage | Change | Rationale |
| --- | --- | --- | --- |
| YYYY-MM-DD | Stage 1 | Initial snapshot | `<why created>` |
