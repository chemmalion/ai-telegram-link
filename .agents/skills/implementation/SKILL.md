---
name: implementation
description: >-
  Stage 3 implementation and local Git commit workflow for ai-telegram-link.
  Activate when implementing code, documentation, or workflow changes (following
  Stage 2 tdd-api, combined Stage 2+3 fast-track, or docs/chore fast-track) to
  turn Primary Spec Tests green, run verification gates, and automatically
  commit locally without pushing to remote.
---

# Stage 3: Implementation Workflow

Use this skill during **Stage 3 (Implementation)** of the 4-stage change lifecycle (`docs/workflow/tdd-and-api.md`)—including combined Stage 2+3 and docs/chore fast-tracks—to implement changes cleanly, satisfy Green-phase verification gates, and create the local Git commit automatically without pushing to the remote server.

---

## 1. Load Grounding Context

Read before modifying repository files:

1. `AGENTS.md` — Commands, package map, hard-invariant summary, and Git commit/push policy.
2. `docs/invariants.md` — Authoritative runtime, data (`bot.db`), security, and boundary invariants.
3. `docs/guidelines.md` — Repo-specific Go error, concurrency, storage, logging, and testing idioms.
4. `docs/workflow/tdd-and-api.md` — 4-stage lifecycle, fast-track rules, drift governance, and Git commit/push policy.
5. Target `docs/requirements/<capability>.md` (and `.agents/skills/requirements/SKILL.md` if requirement updates or drift arise).
6. The approved Stage 1 plan and Stage 2 (`tdd-api`) hand-off (when applicable), plus target files under `cmd/`, `internal/`, or `docs/`.

---

## 2. Stage 3 Execution Steps

### Step 1: Confirm Scope, Stage Routing & Working Tree
- Confirm the execution mode from the Stage 1 plan or requester instructions:
  - **Full 4-stage flow:** Start from the Stage 2 feature branch containing formalized Go APIs, stubs, and failing Primary Spec Tests.
  - **Combined Stage 2+3 fast-track:** Write the failing regression Primary Spec Test first (per `.agents/skills/tdd-api/SKILL.md`) before implementing the fix.
  - **Docs / chore / lint fast-track:** Apply focused documentation, workflow, or chore edits directly.
- Inspect `git status --short --branch` before editing so any pre-existing unrelated local edits are recognized and preserved.

### Step 2: Implement Changes (Minimal Churn & Invariants)
- Implement production code or documentation changes with minimal churn—avoid unrelated refactors, renames, or formatting noise outside the task scope.
- Uphold all hard invariants in `docs/invariants.md` (live `bot.db` compatibility, fail-closed auth, no secrets in code/logs, no package globals or deep `Fatal`/`os.Exit`, transport-agnostic `internal/handler`).
- **Protect Primary Spec Tests:** Never silently weaken assertions, change expected values to match buggy output, or add `t.Skip` to make tests pass.

### Step 3: Handle Unforeseen Requirement Drift (If Any)
- Requirement drift is normally **not expected** during Stage 3.
- If an unforeseen technical constraint forces a late behavioral change, follow `.agents/skills/requirements/SKILL.md`:
  1. Update the affected requirement in `docs/requirements/<capability>.md`.
  2. Document *why* the drift happened in both the requirement's **Rationale** and the **Revision & Drift Log**.
  3. Call out the drift prominently in the Stage 3 -> Stage 4 hand-off for requester and reviewer sign-off.

### Step 4: Run Verification Gates (Green Phase)
Run applicable checks from the repository root:

- For Go code, test, or build changes:
  ```bash
  go vet ./...
  go test -race -count=1 ./...
  golangci-lint run
  ```
- Confirm all Primary Spec Tests and pre-existing tests pass cleanly with zero linter issues.
- For pure docs/workflow/README edits with no Go code changes, verify diffs, links, and formatting (and run Go checks too if any code or config changed).

### Step 5: Automatic Local Git Commit (Never Auto-Push)
Once implementation and verification gates succeed, **commit the completed changes locally automatically** so the requester does not have to commit manually:

1. Inspect `git status --short --branch` and `git diff` to verify only the intended files for this task are modified or added.
2. Confirm no secrets, tokens, `.env` files, build binaries (`tgptbot`), database files (`bot.db`), or unrelated user changes are included.
3. Stage **only** the files belonging to the completed task (`git add <paths>`) and review `git diff --cached --stat`.
4. Create a local commit with a clear, concise commit message summarizing the change (`git commit -m "..."`).
5. **Never push to the remote server automatically.** Do **not** run `git push` (for branches or tags) unless the requester explicitly asks to push. Pushing to the remote server remains the requester's responsibility.
6. If unrelated dirty changes cannot be safely isolated from the task's files, or if `git commit` fails, stop and report the exact state rather than discarding changes or forcing anything.

---

## 3. Stage 3 -> Stage 4 Hand-Off Output

End Stage 3 with a concise summary containing:

1. **Implemented changes** (files modified/added and key behavioral or documentation updates).
2. **Verification results** (`go vet ./...`, `go test -race -count=1 ./...`, `golangci-lint run`, or docs diff checks).
3. **Primary Spec Test & drift confirmation** (confirmation that no Primary Spec Tests were weakened and *"No Stage 3 requirement drift"*, or explicit details + rationale of any documented drift).
4. **Local Git commit** (branch name, short commit SHA, and commit subject) plus an explicit note that changes are committed **locally only and not pushed** to remote.
