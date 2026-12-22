---
name: requirements
description: >-
  Requirements authoring, Primary Spec Test linking, and requirement drift
  governance workflow for ai-telegram-link. Activate during Stage 1 planning,
  Stage 2 TDD/API formalization, or Stage 3 implementation whenever functional
  or non-functional requirements are created, updated, inferred, or drifted.
---

# Requirements Handling Workflow

Use this skill to formalize, link, and maintain living requirements in `docs/requirements/` under **Three-Factor Verification** (`Requirements ↔ Primary Spec Tests ↔ Code`; see `docs/adr/0006-three-factor-verification-requirements-tests-code.md`).

---

## 1. Load Grounding Context

Read before authoring or modifying requirements:

1. `docs/requirements/README.md` — Conventions, semantic ID format, and bidirectional linking rules.
2. `docs/requirements/TEMPLATE.md` — Standard structure (Rationale, FR/NFR, Given-When-Then table, Primary Spec Tests, Revision & Drift Log).
3. `docs/invariants.md` — Hard system, data, security, and boundary invariants that requirements must not violate silently.
4. `docs/workflow/tdd-and-api.md` — 4-stage lifecycle and drift rules by stage.
5. Target `docs/requirements/<capability>.md` (if updating an existing capability).

---

## 2. Core Principles

- **Living snapshots, not eternal stone:** Requirements reflect current intent and repository reality. They may evolve freely when product needs or architecture change—as long as changes are explicit and backed by clear rationale.
- **Rationale is mandatory:** Never list bare requirements without explaining the underlying problem, risk, or user need they solve.
- **Semantic IDs (no cryptic numbers):**
  - Filename: domain slug (`docs/requirements/<capability>.md`, e.g., `user-authorization.md`).
  - Capability ID: `req-<capability>` (e.g., `req-user-authorization`).
  - Requirement IDs: descriptive kebab-case `req-<capability>-<specific-behavior>` (e.g., `req-user-authorization-fail-closed-startup`) so any reference communicates intent immediately.
- **Go-pragmatic Given-When-Then:** Include a concise Markdown `Scenario | Req ID | Given | When | Then` table covering the key behaviors and edge cases—aligned with Go table-driven `t.Run` subtests rather than heavy Gherkin boilerplate.
- **No volatile line numbers:** Reference Go test function names and file paths (e.g., `TestHandleUpdate_AllowedUsers` in `internal/handler/handler_test.go`), not line numbers.

---

## 3. Stage-by-Stage Responsibilities

### Stage 1: Planning & Requirements (with `planning` skill)
- Identify whether the requested change creates a new capability doc or updates an existing one in `docs/requirements/`.
- Clarify ambiguous behavior with the requester before freezing Stage 1.
- Draft or specify the **Problem & Rationale**, **Functional / Non-Functional Requirements** with semantic IDs, and the **Given-When-Then** behavior matrix so Stage 2 (`tdd-api`) can bind tests directly to them.
- Keep the repository read-only if still in a read-only planning session (capture the drafted requirement spec in the plan so Stage 2 writes it into `docs/requirements/`).

### Stage 2: TDD & API Formalization (with `tdd-api` skill)
- Materialize or update `docs/requirements/<capability>.md` and add it to `docs/requirements/README.md` if new.
- Populate the **Linked Primary Spec Tests** table with exact Go test function names and file paths, and verify each linked Go test has a matching fence comment:
  ```go
  // Primary Spec Test for req-<capability>-<aspect> (docs/requirements/<capability>.md).
  ```
- **Stage 2 drift rule:** Minor refinements discovered while designing APIs or edge cases are normal. If any refinement **drifts from the requester's initial intent**, either **ask the requester interactively** before finalizing Stage 2 or **state the drift explicitly in the Stage 2 -> Stage 3 hand-off** and record it in the `Revision & Drift Log`.

### Stage 3: Implementation (with `implementation` skill)
- Requirement drift is normally **not expected** during Stage 3.
- Never silently weaken or rewrite a Primary Spec Test to make buggy code pass.
- If an unforeseen technical constraint makes late-stage drift unavoidable:
  1. Update the affected requirement in `docs/requirements/<capability>.md`.
  2. Document *why* the drift happened at this late stage in both the **Problem & Rationale** (or requirement rationale) and the **Revision & Drift Log**.
  3. Call out the drift prominently in the **Stage 3 -> Stage 4 hand-off** for explicit requester and reviewer sign-off.

---

## 4. Verification Checklist

- [ ] Capability uses a domain-slug filename and descriptive semantic IDs (`req-<capability>-<aspect>`).
- [ ] Problem & Rationale explain *why* the requirement exists.
- [ ] Key scenarios are captured in a Go-pragmatic Given-When-Then table.
- [ ] Every linked Primary Spec Test exists in its cited `*_test.go` file with a matching `// Primary Spec Test for req-...` fence comment (once Stage 2 has run).
- [ ] `docs/requirements/README.md` index includes the document.
- [ ] Any Stage 2 or Stage 3 drift is recorded in the `Revision & Drift Log` and called out in hand-off.
