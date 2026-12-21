# ADR-0003: Fail-Closed User-ID Allowlist Authorization

- **Status:** Accepted
- **Category:** Architecture
- **Date:** 2026-12-22
- **References:** `ardanlabs/service` ([docs/references.md](../references.md)), [System Invariants](../invariants.md#2-fail-closed-authorization)

> Note: This ADR is a snapshot of current rationale, not an eternal constraint. Supersede it whenever evolving service reality favors a better design.

## Context

Because the bot forwards messages to a billed OpenAI API key, an accidental misconfiguration (such as an unset variable or a placeholder string like `--ABSENT--` in container config) previously caused authorization to fall open and allow any Telegram user to spend API quota.

## Decision

- Centralize access-control parsing and validation in `internal/config` (`ParseAllowedUsers`, `Config.Validate`).
- Fail closed at startup unless `TBOT_ALLOWED_USER_IDS` contains at least one valid positive 64-bit integer Telegram user ID with zero empty, non-numeric, or non-positive entries.
- Require an explicit opt-in (`TBOT_ALLOW_ALL_USERS=true`) to run an open bot, and reject startup if `TBOT_ALLOW_ALL_USERS=true` is combined with `TBOT_ALLOWED_USER_IDS`.
- Enforce the allowlist on every incoming Telegram message before command routing, pending-state consumption, or OpenAI calls.

## Consequences

- **Positive:** Eliminates silent fail-open misconfigurations in Docker, AWS Secrets Manager, and local development.
- **Negative / Trade-offs:** Updating the allowed-user list currently requires restarting the process (or updating Secrets Manager + container restart); there is no runtime per-chat Telegram admin role check yet (see [Issue 0014](../issues/0014-ops-scripts-readme-and-logger-value-hygiene.md)).

## Revisit Triggers

- Requirement for dynamic user/admin management without restarting the service, or multi-tenant billing/quotas per group or user.
