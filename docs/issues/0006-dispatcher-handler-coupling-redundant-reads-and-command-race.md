# Issue 0006: `Dispatcher`/`Handler` Coupling, 3× `GetMappedProject` Reads, Command-vs-Reply Race & Unbounded Goroutines

- **Severity:** Medium
- **Status:** Open
- **Area:** `internal/handler` (`queue.go`, `handler.go`, `chat.go`)
- **Source:** Round 2 Design Review (2026-12-22)
- **Discovery Anchor:** `4bd6002`

## Locations

- `internal/handler/queue.go` (`Dispatcher.Dispatch`, `Handler.shouldReserveChatTicket`, `threadQueue`)
- `internal/handler/handler.go` (`Handler.handleUpdate`)
- `internal/handler/chat.go` (`Handler.handleChat`)

## Problem & Impact

1. **Redundant work:** `Dispatcher.Dispatch` runs `isAuthorized`, `parseCommand`, `pending.Has`, and `store.GetMappedProject` synchronously on the single polling worker, then spawns a goroutine that immediately repeats `isAuthorized`, `parseCommand`, `handlePending`, and `GetMappedProject` **twice more** (3 `bbolt` read transactions per chat turn before `LoadProjectConfig`).
2. **Command-vs-reply race:** Commands (e.g., `/setmodel demo`) run in an async goroutine without reserving ordering. A quick follow-up reply (`gpt-5-mini`) in a mapped topic can hit `shouldReserveChatTicket` before the command goroutine executes `pending.Set`, routing `gpt-5-mini` to ChatGPT instead of setting the model.
3. **Unbounded goroutines:** Every incoming update spawns an unbounded goroutine with no concurrency cap or per-thread queue bound.
4. **Blurred transport boundary:** Long-polling's `preReservedTicket` and `threadQueues` state live inside `Handler` and leak into `handleUpdate`/`handleChat`, contradicting the clean transport-agnostic core goal ([ADR-0004](../adr/0004-transport-agnostic-handler-core.md)).

## Direction / Fix Sketch

- Execute fast local actions (auth, command handling, pending-reply consumption) deterministically in arrival order or via a bounded per-thread worker/mailbox owned by the runtime/dispatcher layer, offloading only slow AI chat work concurrently.
- Remove `preReservedTicket` from `Handler.handleUpdate`/`handleChat` so `Handler.HandleUpdate(ctx, upd)` is genuinely transport-agnostic, and avoid redundant `GetMappedProject` lookups.
- Add sensible bounds on concurrent workers / per-thread queue depth.

## References

- [ADR-0004: Transport-Agnostic Handler Core](../adr/0004-transport-agnostic-handler-core.md)
- `golang/pkgsite`, `uber-go/guide` ([Benchmark References](../references.md))

## Acceptance Criteria

- [ ] Rapid `/setmodel <proj>` followed immediately by `<model>` in a mapped topic is deterministic under `-race` with zero race to ChatGPT.
- [ ] Normal chat turns do not perform 3 separate `GetMappedProject` reads.
- [ ] `Handler` does not require `preReservedTicket` plumbing; goroutine concurrency is bounded.
