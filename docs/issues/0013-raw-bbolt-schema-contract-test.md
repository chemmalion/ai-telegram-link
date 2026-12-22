# Issue 0013: Missing Raw-`bbolt` On-Disk Schema Contract Test for Live `bot.db` Invariant

- **Severity:** Low
- **Status:** Open
- **Area:** `internal/storage` (test coverage)
- **Source:** Round 2 Design Review (2026-12-22)
- **Discovery Anchor:** `4bd6002`

## Locations

- `internal/storage/storage_test.go`
- `internal/storage/storage.go`

## Problem & Impact

Live `bot.db` schema compatibility is a non-negotiable system invariant ([System Invariants](../invariants.md#1-live-botdb-schema-compatibility)), yet all current tests in `internal/storage/storage_test.go` both write and read through `*storage.Store` methods. If someone accidentally renames a bucket constant, alters the `chatID:topicID` key format, changes the 8-byte BigEndian `uint64` history sequence encoding, or renames a `HistoryMessage` JSON struct tag, every existing unit test would still pass while silently breaking production `bot.db`.

## Direction / Fix Sketch

- Add a dedicated raw-`bbolt` contract test in `internal/storage/storage_test.go` that opens the database file directly with `bbolt.Open` and asserts exact raw bucket names (`projects`, `mapping`, `models`, `rules`, `history_limits`, `history`, `websearch`, `reasoning`, `transcribe`), raw key bytes (`chatID:topicID`, 8-byte BigEndian sequence), and raw JSON keys (`role`, `who_id`, `who_name`, `when`, `content`), both reading pre-seeded raw `bbolt` fixtures through `Store` and inspecting `Store` writes via raw `bbolt`.

## References

- [System Invariants](../invariants.md#1-live-botdb-schema-compatibility)
- [ADR-0002: Embedded `go.etcd.io/bbolt` & Live `bot.db` Schema Compatibility](../adr/0002-embedded-bbolt-and-live-schema-compatibility.md)
- `etcd-io/bbolt` ([Benchmark References](../references.md))

## Acceptance Criteria

- [ ] Raw-`bbolt` bidirectional contract test fails immediately if any bucket name, key encoding, or `HistoryMessage` JSON field tag drifts.
- [ ] Passes under `go test -race ./internal/storage`.
