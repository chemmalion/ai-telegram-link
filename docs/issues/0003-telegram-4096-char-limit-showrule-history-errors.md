# Issue 0003: `/showrule`, `/historymessages`, and Error Replies Bypass 4096-Char Limit

- **Severity:** High
- **Status:** Open
- **Area:** `internal/handler` (Telegram message chunking)
- **Source:** Round 2 Design Review (2026-12-22)
- **Discovery Anchor:** `4bd6002`

## Locations

- `internal/handler/commands.go` (`handleCommand`: `showrule`, `historymessages`)
- `internal/handler/chat.go` (`handleChat` error-reply path, `splitMessage`)
- `internal/handler/handler.go` (`sendText`, `sendReplyText`)

## Problem & Impact

`splitMessage` is currently used only for successful ChatGPT responses. Unbounded outputs sent via `sendText`, `sendReplyText`, or `EditMessageText` fail against Telegram's 4096-character limit:

- `/showrule <project>` sends the entire stored instruction in a single `SendMessage` call. Live production already stores a ~10.8 KB instruction (`rules/filearn`), so `/showrule` fails on real production data.
- `/historymessages <project>` formats all stored history entries into one message and fails once history grows (~80+ messages).
- Long `errReply` payloads (`audioWarningPrefix + res.reply`) can exceed 4096 characters on `EditMessageText` / `sendReplyText`.
- `splitMessage` splits by `[]rune` at `maxMessageLen = 4000`; messages heavy in surrogate-pair characters (emoji) can exceed Telegram's 4096 UTF-16 code-unit limit.

## Direction / Fix Sketch

- Route `sendText` and `sendReplyText` (and error replies after progress edit) through chunked delivery using `splitMessage`.
- Make `splitMessage` account for UTF-16 code-unit length (bounded to <= 4000 UTF-16 units per chunk) so emoji-rich text never breaches Telegram's 4096-unit limit.

## References

- [System Invariants](../invariants.md#8-utf-8--telegram-utf-16-safety)
- `internal/handler/chat.go` (`splitMessage`)

## Acceptance Criteria

- [ ] `/showrule` splits instructions >4096 characters into sequential chunks (tested with an >10 KB instruction).
- [ ] `/historymessages` and long OpenAI error replies chunk cleanly without exceeding Telegram's 4096 UTF-16 unit limit.
- [ ] `splitMessage` unit tests cover multi-byte UTF-8 and UTF-16 surrogate pairs (emoji).
