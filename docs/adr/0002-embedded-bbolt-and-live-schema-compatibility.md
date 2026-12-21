# ADR-0002: Embedded `go.etcd.io/bbolt` & Live `bot.db` Schema Compatibility

- **Status:** Accepted
- **Category:** Architecture
- **Date:** 2026-12-22
- **References:** `etcd-io/bbolt`, `PocketBase` ([docs/references.md](../references.md)), [System Invariants](../invariants.md#1-live-botdb-schema-compatibility), [Issue 0013](../issues/0013-raw-bbolt-schema-contract-test.md)

> Note: This ADR is a snapshot of current rationale, not an eternal constraint. Supersede it whenever evolving service reality favors a better design.

## Context

The bot runs as a single container on an AWS EC2 instance with a mounted host volume holding `bot.db`. Originally it used the archived `github.com/boltdb/bolt v1.3.1` library (which failed Go's `-race` / `checkptr` checks). Live production state—projects, topic mappings, multi-kilobyte custom instructions, settings, and chat history—already exists on disk in `bot.db`.

## Decision

- Use the actively maintained `go.etcd.io/bbolt` fork wrapped in an explicit `*storage.Store` struct guarded by `sync.RWMutex` for race-safe `Close()`.
- Preserve 100% backward compatibility with the existing 9 live top-level buckets (`projects`, `mapping`, `models`, `rules`, `history_limits`, `history`, `websearch`, `reasoning`, `transcribe`), key encodings (`chatID:topicID`, 8-byte BigEndian `uint64` history sequence), and `HistoryMessage` JSON fields.
- Keep `internal/storage` behind consumer-owned interfaces so an external store can be added later without breaking the embedded `bbolt` deployment.

## Consequences

- **Positive:** Zero external database ops overhead, instant local backups via filesystem reflink clones, full `-race` test compatibility, and zero-downtime upgrades for live `bot.db`.
- **Negative / Trade-offs:** Single-writer local file lock prevents multi-instance horizontal scaling on the same `bot.db`; live schema stability constrains ad-hoc bucket refactors unless a tested migration is provided.

## Revisit Triggers

- Deploying horizontally scaled or serverless instances (e.g., Cloud Run) requiring shared remote persistence (Firestore, Postgres, etc.).
- Need for complex cross-project querying, full-text history search, or relational migrations that outgrow embedded key-value storage.
