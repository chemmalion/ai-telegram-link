# Issue 0014: Ops Script Guards, `README.md` Admin Wording & `zerolog.Logger` Value Passing

- **Severity:** Low
- **Status:** Open
- **Area:** Deployment scripts, `README.md`, `internal/handler` idioms
- **Source:** Round 2 Design Review (2026-12-22)
- **Discovery Anchor:** `4bd6002`

## Locations

- `start-compose.sh` (`jq -r` secret extraction)
- `docker-compose.yml` (`${TBOT_DATA_PATH}:/data`)
- `README.md` (`In a group with topics enabled` — `"As group admin, run ... /settopic"`)
- `internal/handler/handler.go`, `commands.go`, `pending.go`, `chat.go` (`*zerolog.Logger` parameter passing)

## Problem & Impact

Small operational and code-hygiene sharp edges:

1. **`start-compose.sh` (`jq -r`):** If a key is missing or `null` in AWS Secrets Manager JSON, `jq -r` outputs the literal string `"null"` instead of failing fast. For `TBOT_TELEGRAM_KEY` / `TBOT_CHATGPT_KEY`, `"null"` passes non-empty config validation and fails later with an opaque API error.
2. **`docker-compose.yml` (`${TBOT_DATA_PATH}:/data`):** Without `:?`, an unset `TBOT_DATA_PATH` silently expands to `:/data`.
3. **`README.md` group-admin claim:** `README.md` states *"As group admin, run `@YourBot /settopic projectName`"*, but the code authorizes strictly via `TBOT_ALLOWED_USER_IDS` with no Telegram chat-admin API check.
4. **`*zerolog.Logger` pointers in `internal/handler`:** Passing `*zerolog.Logger` instead of value `zerolog.Logger` introduces avoidable nil-pointer surface compared to `zerolog` idioms.

## Direction / Fix Sketch

- Change `jq -r` to `jq -er` in `start-compose.sh` so missing/null secret fields abort before launching Docker Compose.
- Change `${TBOT_DATA_PATH}:/data` to `${TBOT_DATA_PATH:?TBOT_DATA_PATH must be set}:/data` in `docker-compose.yml`.
- Clarify `README.md` to match actual authorization behavior (or add an explicit Telegram admin check if desired).
- Pass `zerolog.Logger` by value in internal handler helpers.

## References

- [Go Guidelines](../guidelines.md#5-structured-logging-zerolog)
- [ADR-0003](../adr/0003-fail-closed-user-allowlist-authorization.md), [ADR-0005](../adr/0005-explicit-constructor-injected-zerolog-logging.md)

## Acceptance Criteria

- [ ] `start-compose.sh` fails fast on missing/null secret fields (`jq -er`).
- [ ] `docker-compose.yml` fails fast if `TBOT_DATA_PATH` is unset.
- [ ] `README.md` accurately reflects topic-mapping authorization rules.
- [ ] Internal handler helpers accept `zerolog.Logger` by value; `go test -race ./...` and `golangci-lint run` pass.
