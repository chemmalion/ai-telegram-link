# TDD, API Formalization & 4-Stage Change Lifecycle

Engineering workflow for introducing features, behavioral changes, and bug fixes in `ai-telegram-link` while maintaining **Three-Factor Verification** ([ADR-0006](../adr/0006-three-factor-verification-requirements-tests-code.md)):

**Requirements (`docs/requirements/`) ↔ Primary Spec Tests (`*_test.go`) ↔ Production Code**

---

## 1. The 4-Stage Change Lifecycle

```mermaid
flowchart LR
    S1["Stage 1: Planning & Requirements (planning + requirements)"] --> S2["Stage 2: TDD & API Formalization (tdd-api, separate session)"]
    S2 --> S3["Stage 3: Implementation (implementation, Green phase + local commit)"]
    S3 --> S4["Stage 4: Design Review (go-review)"]
    S4 --> Issues["docs/issues/ (new findings)"]
    Issues -.-> S1
```

| Stage | Primary Skill(s) | Session Scope | Output & Exit Gate |
| --- | --- | --- | --- |
| **Stage 1: Planning & Requirements** | `planning`, `requirements` | Read-only repo (plan saved in cache) | Clarified scope, explicit **execution stage plan** (full 4-stage vs. fast-track), drafted/updated `docs/requirements/<capability>.md` specification, and self-contained implementation plan. |
| **Stage 2: TDD & API Formalization** | `tdd-api`, `requirements` | **Separate session or agent** (on feature branch) | Compilable Go API signatures/types/stubs + failing **Primary Spec Tests** + bidirectional links in `docs/requirements/` and `*_test.go`. `go vet ./...` passes; `go test -race -count=1 ./...` fails *only* on the new unimplemented Primary Spec Tests (Red phase). |
| **Stage 3: Implementation** | `implementation` *(+ `requirements` if drift occurs)* | Separate session (on same feature branch; or active branch for fast-track) | Production code/docs implemented until Primary Spec Tests and full `go test -race -count=1 ./...`, `go vet ./...`, and `golangci-lint run` pass cleanly (Green phase), followed by an **automatic local Git commit** (never auto-pushed). |
| **Stage 4: Design Review** | `go-review` | Review session / PR check | Audits code, invariants, and 3-factor `Requirements ↔ Primary Spec Tests ↔ Code` alignment; registers durable follow-up findings in [docs/issues/README.md](../issues/README.md). |

### Pragmatic Fast-Track & Stage-Routing Rule

Not every change needs four separate sessions. **During Stage 1 (Planning), explicitly decide and state in the plan which downstream stages will run and whether any stages are combined or skipped:**

- **Full 4-stage flow (default):** New features, behavioral changes, bug fixes touching invariants/APIs/concurrency, and structural refactors run Stage 1 -> Stage 2 -> Stage 3 -> Stage 4 as distinct stages.
- **Combined Stage 2+3 fast-track:** Small, isolated bug fixes (for example, a single-function fix with no new exported API) may combine Stage 2 and Stage 3 in one session when explicitly agreed in the Stage 1 plan—**still writing the failing regression Primary Spec Test first** before implementing the fix.
- **Docs / chore / lint fast-track:** Pure documentation edits, typo fixes, or mechanical lint/dependency chores with zero behavioral change may skip Stage 2 (`tdd-api`) and proceed directly from Stage 1 -> Stage 3 (`implementation`) -> Stage 4 (lightweight review).

---

## 2. Go Classic-TDD Philosophy

Flagship Go codebases (Go standard library, Kubernetes, Prometheus, `etcd-io/bbolt`) cultivate an obsessive testing culture without dogmatic ceremony. `ai-telegram-link` adopts these Go-native TDD practices:

- **Classic (Detroit-school) TDD over Mockist (London-school) TDD:** Assert observable behavior, return values, stored state, and emitted messages rather than brittle mock expectations over exact internal call sequences.
- **Fakes and real boundaries over auto-generated mocks:** Prefer hand-written concurrency-safe fakes (`fakeBot`, `fakeAI`, `fakeMedia`), `net/http/httptest` servers, and real ephemeral `bbolt` instances in `t.TempDir()` over code-generated mock frameworks that couple tests to implementation details.
- **Pragmatic, not religious:** Use strict test-first workflows for bug fixes (write a failing regression test first so the bug can never return), parsers/validators, state machines, and boundary APIs. Exploratory prototyping or thin wrappers may settle their signature first before backfilling exhaustive edge-case tests.
- **Executable docs & fuzzing:** Where parsers or untrusted inputs warrant it, complement unit tests with Go `Example*` functions (which compile and run via `go test`) and Go `Fuzz*` targets.
- **AI-agent test-suite governance:** With AI coding agents, the biggest risk is silent logic drift ("vibe coding") or "fixing" a failing test by weakening an assertion, changing an expected value to match buggy output, or adding `t.Skip`.
  - Treat **Primary Spec Tests** as fenced, requirement-bound specifications.
  - Always run **`go test -race -count=1 ./...`** locally and in CI so cached test results never mask flakiness or race regressions.

---

## 3. Stage 2 (TDD & API Formalization) Contract

Stage 2 bridges prose plans and production implementation by turning intent into executable Go contracts:

1. **API formalization:** Define exported/boundary types, consumer-owned interfaces, constructor signatures, sentinel/typed errors, compile-time checks (`var _ Interface = (*Impl)(nil)`), and minimal compilable stubs (e.g., returning an explicit `errors.New("not implemented")` sentinel).
2. **Primary Spec Tests:** Translate the requirement's Given-When-Then behavior matrix into clean, parallel-safe table-driven `t.Run` tests using fakes/real boundaries.
3. **Bidirectional links:**
   - Place a plain fence comment above each Primary Spec Test:
     ```go
     // Primary Spec Test for req-<capability>-<aspect> (docs/requirements/<capability>.md).
     ```
   - Record every Primary Spec Test function and file path in the `Linked Primary Spec Tests` table of `docs/requirements/<capability>.md`.
4. **True Red-phase exit gate (feature branch only):**
   - `go vet ./...` passes with zero errors (new APIs and tests compile cleanly).
   - `go test -race -count=1 ./...` fails **only** on the newly added unimplemented Primary Spec Tests—all pre-existing tests remain green.
   - Never merge a Red-phase commit directly to `main`; Stage 3 turns the feature branch green before review/merge.

---

## 4. Requirement Drift Governance by Stage

Requirements are living snapshots, not immutable stone—but **silent drift is forbidden**:

- **Stage 1 (Planning & Requirements):** Requirements are freely drafted and clarified with the requester.
- **Stage 2 (TDD & API Formalization):** Minor refinements discovered while shaping Go APIs or edge-case test tables are normal. If any adjustment **drifts from the requester's original intent**, either **ask the requester interactively** before finalizing Stage 2 or **call out the drift explicitly in the Stage 2 -> Stage 3 hand-off**.
- **Stage 3 (Implementation):** Requirement drift is normally **not expected**. If an unforeseen technical constraint forces a late behavioral change:
  1. Never silently weaken a Primary Spec Test.
  2. Call out the drift explicitly in the **Stage 3 -> Stage 4 hand-off**.
  3. Update the affected requirement in `docs/requirements/<capability>.md` **and** record the explanation in its **Rationale** and **Revision & Drift Log** so Stage 4 review and the requester can validate it.

---

## 5. Git Commit & Remote Push Policy

- **Automatic local commit on completion:** When Stage 3 implementation (including combined Stage 2+3 or docs/chore fast-track edits) finishes and all applicable verification gates pass, the agent **automatically creates a local Git commit** (following `.agents/skills/implementation/SKILL.md`) so the requester does not have to commit manually.
- **Scoped staging & hygiene:** Stage only the files belonging to the completed task; preserve unrelated local changes and never commit secrets, `.env` files, build binaries (`tgptbot`), or database files (`bot.db`). Never merge a Stage 2 Red-phase commit directly to `main`.
- **No automatic remote push:** The agent must **never** push commits, branches, or tags (`git push`) to the remote server automatically. Pushing to remote remains strictly the requester's action unless explicitly requested.

---

## 6. Stage Hand-Off Checklist

Keep hand-offs between separate sessions/agents concise and explicit:

- **Stage 1 -> Stage 2:** Link to self-contained plan, exact execution stage map (full vs. fast-track), target `docs/requirements/<capability>.md` (or drafted requirement IDs), and invariants/constraints.
- **Stage 2 -> Stage 3:** List of added/modified API files, exact list of failing Primary Spec Tests (and `go test -race -count=1 ./...` Red-phase summary), updated `docs/requirements/` links, and any Stage 2 requirement refinements or drift notes.
- **Stage 3 -> Stage 4:** Summary of implemented changes, passing `go vet ./...` / `go test -race -count=1 ./...` / `golangci-lint run` results (or docs verification), any modified Primary Spec Tests (with justification), explicit confirmation of zero (or documented) Stage 3 requirement drift, and the created **local Git commit** (branch, SHA, subject) confirming nothing was pushed to remote.
