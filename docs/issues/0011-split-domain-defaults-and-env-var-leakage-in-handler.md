# Issue 0011: Split Domain Defaults, `TBOT_*` Env Leakage in `handler.New` & Duplicated `WebSearchLocation`

- **Severity:** Medium
- **Status:** Open
- **Area:** `internal/storage`, `internal/handler`, `internal/config`
- **Source:** Round 2 Design Review (2026-12-22)
- **Discovery Anchor:** `4bd6002`

## Locations

- `internal/storage/storage.go` (`defaultWebSearch`, `defaultReasoning`, `defaultTranscribe`)
- `internal/handler/handler.go` (`defaultModel`, `WebSearchLocation`, `New`)
- `internal/config/config.go` (`WebSearchLocation`, `Config.Validate`)
- `internal/bot/bot.go` (field-by-field `WebSearchLocation` copy)

## Problem & Impact

1. **Split domain defaults:** `websearch="off"`, `reasoning="medium"`, and `transcribe="off"` defaults live inside `internal/storage`, whereas `defaultModel="gpt-5"` lives inside `internal/handler` and valid setting enums are scattered across `pending.go`, `chat.go`, and `openai.go`. Any future second `Store` implementation (e.g., serverless Firestore) would silently diverge unless it duplicates `bbolt`'s implicit defaults.
2. **Env-var leakage into domain handler:** `handler.New` duplicates `config.Config.Validate`'s authorization check and returns error strings mentioning environment variables (`TBOT_ALLOW_ALL_USERS`, `TBOT_ALLOWED_USER_IDS`) even though `internal/handler` is supposed to be transport- and config-source-agnostic.
3. **Duplicated `WebSearchLocation` struct:** Defined identically in both `internal/config` and `internal/handler`.

## Direction / Fix Sketch

- Own all domain defaults (`model`, `websearch`, `reasoning`, `transcribe`, `history_limit`) and valid setting values in one authoritative layer (keeping `internal/storage` focused on persistence, returning stored values or `ErrNotFound` / empty strings while preserving existing behavior via a single defaults helper).
- Keep `handler.New`'s validation messages env-agnostic (e.g., `"handler: AllowAllUsers cannot be combined with AllowedUsers"`).
- Decide cleanly whether `config.WebSearchLocation` or `handler.WebSearchLocation` is the single definition (or keep minimal intentional copying if decoupling `config` from `handler` is preferred, documented per [ADR-0007](../adr/0007-single-source-of-truth-and-go-pragmatic-deduplication.md)).

## References

- [ADR-0007: Single Source of Truth & Go-Pragmatic Deduplication](../adr/0007-single-source-of-truth-and-go-pragmatic-deduplication.md)
- [Go Guidelines](../guidelines.md#2-configuration--startup), [Go Guidelines §4](../guidelines.md#4-storage-goetcdiobbolt)

## Acceptance Criteria

- [ ] All project setting defaults and enum validations have a single authoritative definition.
- [ ] `internal/handler` contains zero references to `TBOT_*` environment variable names.
- [ ] Unit tests verify default resolution for unset project keys.
