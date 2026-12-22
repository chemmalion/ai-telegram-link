# Requirement: Fail-Closed User Authorization

- **Capability ID:** `req-user-authorization`
- **Status:** Living Snapshot
- **Last Updated:** 2026-12-22
- **Related Invariants / ADRs:** [System Invariants §2](../invariants.md#2-fail-closed-authorization), [ADR-0003](../adr/0003-fail-closed-user-allowlist-authorization.md)

> **Living-snapshot note:** This document represents the current understanding of user authorization behavior and rationale—not an evolution-closed decree. Update it openly (with rationale) if authorization evolves (for example, to support dynamic admin lists or per-group roles).

## Problem & Rationale

`ai-telegram-link` forwards user messages to a billed OpenAI API key. Historically, container defaults using placeholder strings (such as `--ABSENT--`) caused allowlist parsing to skip invalid entries, leaving the allowlist empty and silently falling open to any Telegram user on the internet. Additionally, Telegram channel posts or anonymous group admin updates can arrive with `msg.From == nil`, risking nil-pointer panics if unchecked.

Authorization must therefore fail closed at startup on any invalid configuration, require an explicit opt-in for open-bot mode, safely ignore senderless updates, and block unauthorized users before any storage or OpenAI side effects occur.

## Functional Requirements

- **`req-user-authorization-allowlist-enforcement`:** When configured with an allowlist (`AllowedUsers`), only listed Telegram user IDs may execute commands, consume pending prompts, or trigger OpenAI requests. Unauthorized users receive the refusal notice (`"This bot is configured to work only with specific users in Telegram. But the bot source is open so that you can setup your own bot."`) with zero storage writes or AI calls.
- **`req-user-authorization-explicit-open-mode`:** Running an open bot that accepts any valid Telegram sender requires explicitly setting `TBOT_ALLOW_ALL_USERS=true` while leaving `TBOT_ALLOWED_USER_IDS` unset/empty.
- **`req-user-authorization-nil-sender-ignored`:** Incoming messages with `msg.From == nil` (such as channel posts or anonymous admins) are safely ignored without replying, panicking, or triggering side effects in both allowlist mode and open mode.

## Non-Functional Requirements

- **`req-user-authorization-fail-closed-startup`:** Startup configuration loading and constructor validation (`config.Load`, `config.LoadFunc`, `Config.Validate`, `bot.Run`, `handler.New`) must fail closed with an error whenever:
  - neither a valid allowlist nor `TBOT_ALLOW_ALL_USERS=true` is configured,
  - `TBOT_ALLOWED_USER_IDS` contains placeholders (`--ABSENT--`), non-numeric entries, zero/negative IDs, or empty comma segments (`123,,456`, `123,`),
  - `TBOT_ALLOW_ALL_USERS` has a value other than empty/`false`/`true` (case-insensitive),
  - `TBOT_ALLOW_ALL_USERS=true` is combined with non-empty `TBOT_ALLOWED_USER_IDS`, or
  - `AllowedUsers` contains only `false` entries or non-positive user IDs.
- **`req-user-authorization-immutable-allowlist`:** `handler.New` defensively clones the supplied `Deps.AllowedUsers` map so post-construction mutations by callers cannot alter runtime access control.

## Behavior Matrix (Given-When-Then)

| Scenario | Req ID | Given | When | Then |
| --- | --- | --- | --- | --- |
| Valid allowlist startup | `req-user-authorization-allowlist-enforcement` | `TBOT_ALLOWED_USER_IDS="101, 202"` and `TBOT_ALLOW_ALL_USERS=""` | `config.LoadFunc` runs | Config loads with `AllowedUsers={101:true, 202:true}` and `AllowAllUsers=false`. |
| Placeholder or malformed IDs | `req-user-authorization-fail-closed-startup` | `TBOT_ALLOWED_USER_IDS="--ABSENT--"` (or `0`, `-42`, `123,abc`, `123,`) | `config.LoadFunc` runs | Returns error; bot refuses to start. |
| Empty auth configuration | `req-user-authorization-fail-closed-startup` | Both `TBOT_ALLOWED_USER_IDS` and `TBOT_ALLOW_ALL_USERS` empty | `config.LoadFunc` / `handler.New` / `bot.Run` runs | Returns error; bot refuses to start. |
| Conflicting open + allowlist | `req-user-authorization-fail-closed-startup` | `TBOT_ALLOW_ALL_USERS="true"` and `TBOT_ALLOWED_USER_IDS="123"` | `config.LoadFunc` / `Config.Validate` / `handler.New` runs | Returns error rejecting conflicting modes. |
| Explicit open mode | `req-user-authorization-explicit-open-mode` | `TBOT_ALLOW_ALL_USERS="TRUE"` and `TBOT_ALLOWED_USER_IDS=""` | `config.LoadFunc` runs | Config loads with `AllowAllUsers=true` and empty `AllowedUsers`. |
| Unauthorized user command | `req-user-authorization-allowlist-enforcement` | Handler allows only user `1` | User `2` sends `/newproject demo` | Refusal message is sent; `SaveProject` is not called. |
| Authorized user command | `req-user-authorization-allowlist-enforcement` | Handler allows user `1` | User `1` sends `/newproject ok` | `SaveProject` is called and confirmation is sent. |
| Senderless update (`msg.From == nil`) | `req-user-authorization-nil-sender-ignored` | Handler in either allowlist or allow-all mode | Update arrives with `msg.From == nil` | Ignored cleanly; no panic and zero messages sent. |
| Post-construction map mutation | `req-user-authorization-immutable-allowlist` | Handler constructed with `users := map[int64]bool{100: true}` | Caller deletes `100` and adds `200` to `users` | Handler still authorizes `100` and rejects `200`. |

## Linked Primary Spec Tests

Each test below carries a matching `// Primary Spec Test for req-user-authorization...` comment in source:

| Req ID | Test Function | File | What It Verifies |
| --- | --- | --- | --- |
| `req-user-authorization-allowlist-enforcement` | `TestLoadFunc_ValidMinimal` | `internal/config/config_test.go` | Parses comma-separated allowlist with `AllowAllUsers=false`. |
| `req-user-authorization-explicit-open-mode` | `TestLoadFunc_AllowAllUsers` | `internal/config/config_test.go` | Accepts explicit `TBOT_ALLOW_ALL_USERS=TRUE` when IDs are unset. |
| `req-user-authorization-fail-closed-startup` | `TestLoadFunc_ValidationErrors` | `internal/config/config_test.go` | Rejects missing IDs, `--ABSENT--`, non-numeric, `<=0`, empty segments, bad boolean, and allow-all + IDs conflict. |
| `req-user-authorization-fail-closed-startup` | `TestConfig_Validate` | `internal/config/config_test.go` | Rejects `Config` with conflicting flags, all-false map entries, or non-positive IDs. |
| `req-user-authorization-fail-closed-startup` | `TestRun_InvalidConfigAndMissingDBDir` | `internal/bot/bot_test.go` | Confirms `bot.Run` refuses invalid config before opening resources. |
| `req-user-authorization-fail-closed-startup` | `TestNew_Validation` | `internal/handler/handler_test.go` | Enforces fail-closed auth invariants on `handler.New`. |
| `req-user-authorization-immutable-allowlist` | `TestNew_Validation` | `internal/handler/handler_test.go` | Verifies defensive cloning of `Deps.AllowedUsers` (`clones allowed users and trims username` subtest). |
| `req-user-authorization-nil-sender-ignored` | `TestHandleUpdate_NilFromIgnored` | `internal/handler/handler_test.go` | Verifies `msg.From == nil` is ignored in both fail-closed and allow-all modes. |
| `req-user-authorization-allowlist-enforcement` | `TestHandleUpdate_AllowedUsers` | `internal/handler/handler_test.go` | Verifies unauthorized refusal with zero storage side effects and authorized execution. |

## Revision & Drift Log

| Date | Stage | Change | Rationale |
| --- | --- | --- | --- |
| 2026-12-22 | Stage 1 | Initial living snapshot (worked example) | Formalized existing fail-closed authorization contract and linked existing Primary Spec Tests per [ADR-0006](../adr/0006-three-factor-verification-requirements-tests-code.md). |
