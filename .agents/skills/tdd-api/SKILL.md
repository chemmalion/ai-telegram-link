---
name: tdd-api
description: >-
  Stage 2 TDD and API formalization workflow for ai-telegram-link. Activate
  after Stage 1 planning and before Stage 3 implementation (ideally in a
  separate session/agent) to define Go API contracts, minimal compilable stubs,
  and failing Primary Spec Tests linked bidirectionally to docs/requirements/.
---

# Stage 2: TDD & API Formalization Workflow

Use this skill to execute **Stage 2** of the 4-stage change lifecycle before production implementation begins. Always follow the principles and contracts documented in `docs/workflow/tdd-and-api.md`.

---

## 1. Load Grounding Context

Read before editing repository files:

1. `docs/workflow/tdd-and-api.md` — Authoritative Go Classic-TDD rules, Stage 2 Red-phase exit gate, drift rules, and hand-off checklist.
2. `docs/invariants.md` — Hard system, schema, security, and boundary invariants.
3. `docs/guidelines.md` — Go interface, error, logging, and testing idioms.
4. `docs/requirements/README.md` and the target `docs/requirements/<capability>.md` (plus `.agents/skills/requirements/SKILL.md` rules).
5. The approved Stage 1 plan (from cache or user hand-off) and target packages under `internal/` or `cmd/`.

---

## 2. Stage 2 Execution Steps

### Step 1: Confirm Inputs & Requirement Snapshot
- Verify the Stage 1 plan explicitly calls for Stage 2 (`tdd-api`) and specifies the behavioral requirements.
- Create or update `docs/requirements/<capability>.md` (and index it in `docs/requirements/README.md`) if Stage 1 was read-only and drafted the requirement text in the plan.

### Step 2: Formalize Go API Contracts & Minimal Stubs
- Define or refine the Go API surface required by the plan:
  - Exported/boundary structs, small consumer-owned interfaces, constructor signatures, and sentinel/typed errors.
  - Compile-time interface assertions (`var _ Interface = (*Impl)(nil)`).
  - Minimal compilable stubs for new/changed methods (for example, returning a clear `errors.New("not implemented")` sentinel) so all packages compile cleanly without implementing full Stage 3 logic yet.
- Do **not** prematurely implement the full production feature in Stage 2 (unless the Stage 1 plan explicitly approved a combined Stage 2+3 fast-track for a small isolated bug fix).

### Step 3: Write Primary Spec Tests (Go Classic TDD)
- Translate every key row of the requirement's Given-When-Then behavior matrix into clean, parallel-safe Go tests:
  - Prefer **Classic (Detroit-school) TDD**: assert observable outputs, returned errors (`errors.Is`/`errors.As`), Telegram messages sent, or `bbolt` state—not brittle internal mock call counts.
  - Prefer hand-written fakes (`fakeBot`, `fakeAI`, `fakeMedia`), `net/http/httptest`, and `t.TempDir()` over auto-generated mocks.
  - Use table-driven `t.Run` subtests and `t.Parallel()`.
  - Add Go `Example*` or `Fuzz*` tests where parsers or untrusted inputs warrant them.
- Add a plain bidirectional fence comment immediately above each Primary Spec Test:
  ```go
  // Primary Spec Test for req-<capability>-<aspect> (docs/requirements/<capability>.md).
  ```

### Step 4: Bind Bidirectional Links in `docs/requirements/`
- Update the **Linked Primary Spec Tests** table in `docs/requirements/<capability>.md` with the exact test function name, file path, and verification scope for every Primary Spec Test written or reused.
- **Drift check:** If shaping the Go API or test table requires refining a requirement:
  - Minor clarifications that preserve requester intent may be updated directly and noted in the `Revision & Drift Log`.
  - Any adjustment that **drifts from the requester's initial intent** must be **asked interactively** (if in an interactive session) or **highlighted prominently in the Stage 2 -> Stage 3 hand-off** and recorded in the `Revision & Drift Log`.

### Step 5: Verify True Red-Phase Exit Gate (Feature Branch Only)
Run from repository root:

```bash
go vet ./...
go test -race -count=1 ./...
```

Confirm:
1. All packages and test files **compile cleanly** and `go vet ./...` passes with 0 errors.
2. All **pre-existing** tests remain **green**.
3. Failures in `go test -race -count=1 ./...` occur **only** in the newly added unimplemented Primary Spec Tests—and fail for the right behavioral reason (not syntax errors, nil panics from broken test setup, or unrelated regressions).
4. Never merge a Red-phase commit to `main`; keep it on the feature branch for Stage 3.

---

## 3. Stage 2 -> Stage 3 Hand-Off Output

End Stage 2 with a concise hand-off report containing:

1. **API files added/updated** (exact paths and key exported/boundary symbols).
2. **Primary Spec Tests added/updated** (exact test function names, files, and linked `req-...` IDs).
3. **Requirement doc updated** (`docs/requirements/<capability>.md`) and **explicit drift statement** (*"No intent drift"* or exact description + rationale of any Stage 2 adjustments).
4. **Red-phase verification output** confirming `go vet ./...` passed and listing the exact failing Primary Spec Tests that Stage 3 must turn green (without weakening assertions).
