---
name: planning
description: >-
  Stage 1 structured planning, requirement formalization, stage-routing, and
  phasing workflow for ai-telegram-link before modifying repository code.
  Activate when asked to plan, design, scope, critique architecture, split work
  into phases, or prepare an implementation-ready plan.
---

# Stage 1: Planning & Requirements Workflow

Use this skill during **Stage 1 (Planning & Requirements)** of the 4-stage change lifecycle (`docs/workflow/tdd-and-api.md`) before editing repository files. Keep the repository read-only while planning (writing temporary analysis, plans, or memory notes to external cache/scratch directories is allowed per workspace instructions).

---

## 1. Navigate Sources of Truth First

Before forming proposals or asking questions, inspect relevant repository sources in order:

1. `AGENTS.md` — Commands, package map, and hard-invariant summary.
2. `docs/invariants.md` — Authoritative runtime, data (`bot.db`), security, and boundary invariants.
3. `docs/architecture/README.md` & `docs/adr/README.md` — Living system design and current architecture/governance ADRs.
4. `docs/guidelines.md` & `docs/references.md` — Go implementation conventions and curated benchmark repositories.
5. `docs/requirements/README.md` & `docs/workflow/tdd-and-api.md` — Existing requirements, Primary Spec Tests conventions, and 4-stage lifecycle rules.
6. `docs/issues/README.md` — Severity-sorted index of open review findings and backlog items.
7. `README.md` — User-facing setup, Telegram commands, Docker, and AWS deployment runbook.
8. Target source/test files under `cmd/` and `internal/`, build/CI configs (`go.mod`, `.golangci.yml`, `.github/workflows/test.yml`, `Dockerfile`, `docker-compose.yml`, `start-compose.sh`), and workspace memory documents (when configured).

---

## 2. Requirements Formalization & Downstream Stage Routing

Because `ai-telegram-link` supports both the **full 4-stage flow** and **pragmatic fast-track flows** (`docs/workflow/tdd-and-api.md`), Stage 1 must decide two things explicitly before locking the plan:

1. **Requirements impact (apply `.agents/skills/requirements/SKILL.md`):**
   - For any behavioral change, new feature, or invariant/API bug fix, identify the target `docs/requirements/<capability>.md` document (new or existing), draft semantic requirement IDs (`req-<capability>-<aspect>`), Problem & Rationale, and the Go-pragmatic Given-When-Then behavior matrix inside the plan so Stage 2 (`tdd-api`) can bind Primary Spec Tests directly to them.
   - For pure docs/chore/refactor work with zero behavioral change, state `Requirements impact: N/A (<reason>)` explicitly.
2. **Exact downstream execution stages (Stage Routing):**
   - Explicitly decide and state in the plan **which further stages are needed and whether any stages are combined or skipped**, so the next session/agent knows unambiguously what to run next:
     - **Full 4-stage flow (default for features, behavioral changes, API/invariant fixes, refactors):** `Stage 1 (Planning & Requirements) -> Stage 2 (tdd-api, separate session) -> Stage 3 (implementation) -> Stage 4 (go-review)`.
     - **Combined Stage 2+3 fast-track (small, isolated single-function bug fix when explicitly agreed):** `Stage 1 -> Stage 2+3 (failing regression Primary Spec Test first, then implementation + local commit in one session) -> Stage 4 (go-review)`.
     - **Docs / chore / lint fast-track (no behavioral change):** `Stage 1 -> Stage 3 (implementation direct edits + local commit) -> Stage 4 (lightweight review)` — skipping Stage 2 (`tdd-api`).

---

## 3. Clarify Instead of Guessing

- **Exhaust evidence first:** Never ask about facts that can be verified directly from code, tests, git history, configs, or docs.
- **Ask all material unknowns:** Ask whenever an answer would materially change scope, requirements, downstream stage routing (when non-obvious), UX/commands, security posture, data/DB schema, architecture, or implementation direction. There is no arbitrary cap on questions—keep clarifying until the plan is unambiguous.
- **Surface conflicts and edge cases:** Actively flag contradictions between docs, requirements, and code, deployment constraints (such as live `bot.db` compatibility or AWS/serverless differences), and tricky edge cases rather than silently picking an assumption.
- **Skip trivia:** Do not burden the requester with minor implementation details (such as local variable names or unexported helper layout) that do not materially affect design or behavior.

### Shaping Questions & Handling Non-Interactive Sessions

- **Batch related questions** (typically 3–6 per round) after sharing a brief summary of what you discovered.
- **Offer concrete options** for each question and mark your **recommended** choice with a short rationale.
- **Interactive tool available:** Use the interactive question tool/API to collect answers.
- **Interactive tool unavailable:** **Stop the planning session**, state clearly that interactive clarification is unavailable while material unknowns remain, and present the batched questions for the requester to answer before continuing.

---

## 4. Tool or Access Impediments

- If a required tool, binary, permission, or resource is missing or denied (for example, missing `go`/`gcc`/`golangci-lint` or inaccessible live deployment state):
  - **Interactive session:** Ask the requester about it, explain *why* it is needed, and state the **fallback plan** if it cannot be provided.
  - **Non-interactive session:** **Stop the planning session** and report the impediment clearly—never silently degrade to a fallback plan.

---

## 5. Session-Size Estimation & Phasing Gate

Evaluate whether the requested work fits comfortably in **one reliable implementation session** for the current model and session resources at **three checkpoints**:

1. **Early:** When the request already looks broad or multi-track.
2. **Mid-discovery:** Whenever codebase inspection expands the real scope.
3. **Pre-finalization:** Right before locking the plan, when scope is clearest.

**Rules:**
- If the change fits comfortably in one session, **do not suggest phases**.
- If it exceeds one session, **pause and ask the requester** to split it into phases: present 1–3 high-level split options (with a recommendation) and get explicit approval or rejection before locking a phased plan.
- With approved phasing:
  - Make **only Phase 1** implementation-ready.
  - Place all later phases in a `Follow-up` section kept strictly **high level** (goals, dependencies, sequencing, and context a future planning session needs). Never present later phases as implementation-ready.

---

## 6. Duplication Search, Minimal Churn & Lockstep Tying

- **Search before proposing new code:** Search the repository for similar, related, or indirectly tied functionality (same concept, BoltDB buckets/keys, helpers, command parsers, config env vars, test fakes). Record what was searched and what was found in the plan.
- **Reuse vs. Go pragmatism (`docs/adr/0007-single-source-of-truth-and-go-pragmatic-deduplication.md`):** Prefer extending or reusing existing code over adding parallel paths when code shares the same domain invariant. However, follow Go's proverb (*"a little copying is better than a little dependency"*): do not force leaky abstractions or premature interfaces just to eliminate a few lines of local repetition.
- **Minimal churn:** Keep diffs focused. Any broad move, rename, refactor, or wide signature change requires an explicit rationale or requester confirmation.
- **Tying unavoidable lockstep sites:** When two or more places genuinely must stay in sync (such as command lists, config keys, schema constants, or Primary Spec Test links), tie them with a **shared unit/invariant test** first. Only when a test is impractical, add a plain human-readable comment (`// Must stay in sync with <file/symbol>.`)—do not invent a custom comment-tag DSL.

---

## 7. Self-Contained Plan Format (Weaker-Model Ready)

The final plan must be self-contained so a weaker AI model can execute the next stage without redoing discovery:

- Carry every confirmed decision (with its reason), **exact execution stage map** (which stages run next and how any stages are joined/skipped), guardrail, limitation, compatibility constraint, drafted requirements (when applicable), and resolved edge case. Never hand-wave open points.
- Specify direction, constraints, and exact **anchors** (file paths, symbols, buckets, env vars, requirement IDs to reuse); leave routine implementation details to the implementer.
- Include exact step-by-step sequences **only** when ordering is semantically required (e.g., migrations, protocol sequences, staged rollouts).
- For tiny bugfixes, keep every required section heading and write a concise `N/A (<reason>)` where a section does not apply rather than inventing filler.

### Required Sections

1. **TL;DR** — Crisp summary of goal, scope, **exact downstream execution stages** (full 4-stage vs. combined Stage 2+3 vs. docs/chore fast-track), and phasing (if any).
2. **Decisions (with reasons)** — Every resolved design/scope/stage-routing choice and why it was chosen.
3. **Implementation direction by area** — Grouped by file/package, naming exact files, symbols, and drafted requirement IDs/Given-When-Then specs (when applicable) to reuse or add.
4. **Guardrails and nuances** — Constraints, invariants (`docs/invariants.md`), data/schema/deployment compatibility (live `bot.db`, Docker, AWS Secrets Manager, serverless-ready boundaries), and concurrency/lifecycle invariants (`ctx`, mutexes, shutdown).
5. **Docs impact** — Explicit coverage of every relevant doc category (`README.md`, `docs/` including `requirements/`, `architecture/`, `adr/`, `issues/`, `AGENTS.md`, `CLAUDE.md`, skills, operational notes).
6. **Test coverage** — Named Primary Spec Tests and supporting unit/integration/race test cases to add or update, or explicit gaps and why.
7. **Churn and duplication statement** — What was searched, what was found, churn justification, and any lockstep test/comment ties.
8. **Verification** — Exact runnable commands (`go vet ./...`, `go test -race -count=1 ./...`, `golangci-lint run`, etc.) and any known environment caveats.
9. **Follow-up** *(when phased)* — High-level later phases only (goals, dependencies, sequencing, future planning context).
10. **Out of scope** — Every excluded item or direction with the explicit reason it was excluded.

---

## 8. Pre-Present Checklist

Before presenting the final plan, verify every item:

- [ ] `AGENTS.md`, `docs/invariants.md`, `docs/guidelines.md`, `docs/workflow/tdd-and-api.md`, and relevant skills (`requirements`, `tdd-api`, `implementation`) were consulted.
- [ ] Downstream execution stage routing (full 4-stage vs. combined Stage 2+3 vs. fast-track) is explicitly decided and stated in `TL;DR` and `Decisions`.
- [ ] Requirements impact is explicitly addressed (drafted semantic IDs, rationale, and Given-When-Then specs for behavioral changes, or explicit `N/A`).
- [ ] No material unknown was guessed; open questions were asked and resolved.
- [ ] Tool/access impediments were surfaced rather than silently bypassed.
- [ ] Session-size estimate was re-checked (and phasing approved if split; only Phase 1 is implementation-ready).
- [ ] Duplication search was performed and recorded; churn is justified; lockstep ties are listed.
- [ ] Docs impact covers every relevant category.
- [ ] Test cases (including Primary Spec Tests where applicable) are named, or gaps explicitly stated.
- [ ] Verification commands are exact (using `go test -race -count=1 ./...`) and verified against the current toolchain/repo state.
- [ ] Out-of-scope list is present with reasons.
