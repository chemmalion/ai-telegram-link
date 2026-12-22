# ADR-0006: Three-Factor Verification (Requirements ↔ Primary Spec Tests ↔ Code)

- **Status:** Accepted
- **Category:** Governance
- **Date:** 2026-12-22
- **References:** `quii/learn-go-with-tests`, `agents.md` ([docs/references.md](../references.md))

> Note: This ADR is a snapshot of current governance rationale, not an eternal constraint. Supersede it whenever evolving workflow experience favors a better practice.

## Context

In AI-assisted software development, relying solely on code and unit tests creates a subtle failure mode: an agent can introduce a logic bug and simultaneously "fix" a failing unit test by weakening an assertion or changing an expected value. Without a third, human-readable anchor capturing *what* the service must do and *why* (rationale), reviewers cannot easily distinguish an intentional behavioral change from silent requirement drift.

## Decision

Adopt **Three-Factor Verification** across the service's 4-stage change lifecycle:

1. **Three linked artifacts:** **Requirements** (`docs/requirements/`, with rationale and Go-pragmatic Given-When-Then tables) ↔ **Primary Spec Tests** (authoritative Go tests verifying those requirements) ↔ **Production Code**.
2. **Alignment rule:** Changing code or a Primary Spec Test in a way that contradicts its linked requirement is invalid unless the requirement itself is intentionally updated with updated rationale.
3. **Stage-gated workflow & drift discipline:**
   - **Stage 1 (Planning & Requirements):** Formalize or update requirements and rationale first.
   - **Stage 2 (TDD & API Formalization — separate session/agent):** Define Go API contracts and failing Primary Spec Tests linked back to the requirement doc. Minor requirement refinement is allowed; any drift from requester intent must be confirmed interactively or called out explicitly in the hand-off.
   - **Stage 3 (Implementation):** Implement production code until Primary Spec Tests and full `go test -race -count=1 ./...` pass. Requirement drift is normally not expected; if unavoidable, it must be highlighted in the hand-off and documented in the requirement's rationale.
   - **Stage 4 (Design Review):** Audit alignment across all three factors and register newly discovered findings in `docs/issues/`.

Operationalized in [docs/requirements/README.md](../requirements/README.md), [docs/workflow/tdd-and-api.md](../workflow/tdd-and-api.md), and `.agents/skills/` (`planning`, `requirements`, `tdd-api`, `implementation`, `go-review`).

## Consequences

- **Positive:** Prevents silent assertion weakening and "vibe-coding" drift; turns requirements and Go tests into mutually reinforcing, executable specifications.
- **Negative / Trade-offs:** Adds modest upfront documentation discipline for new features and behavioral changes; requirements must be kept concise and treated as living snapshots rather than bloated waterfall specs.

## Revisit Triggers

- Workflow overhead proves disproportionate for trivial fixes (in which case define an explicit lightweight fast-track threshold while keeping 3-factor checks for behavioral/security changes).
