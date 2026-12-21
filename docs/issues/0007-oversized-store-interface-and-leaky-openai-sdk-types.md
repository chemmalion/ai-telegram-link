# Issue 0007: Oversized 23-Method `Store` Interface and Leaky `openai-go/v2` SDK Types on `AIClient`

- **Severity:** Medium
- **Status:** Open
- **Area:** `internal/handler` (consumer interfaces & OpenAI adapter)
- **Source:** Round 2 Design Review (2026-12-22)
- **Discovery Anchor:** `4bd6002`

## Locations

- `internal/handler/handler.go` (`Store` interface)
- `internal/handler/openai.go` (`AIClient` interface)
- `internal/handler/chat.go` (4 `github.com/openai/openai-go/v2/...` imports)
- `internal/handler/test_helpers_test.go` (116-line `stubStore` boilerplate)

## Problem & Impact

1. **`handler.Store` is a 23-method 1:1 mirror of `*storage.Store`:** Several individual `LoadProject*` methods (`Instruction`, `WebSearch`, `Reasoning`, `Transcribe`, `HistoryLimit`) duplicate `LoadProjectConfig`, forcing verbose test doubles (`stubStore`) and raising the cost of adding any second persistence backend (e.g., serverless Firestore).
2. **`handler.AIClient` leaks third-party SDK wire types:** `CreateResponse(ctx, params responses.ResponseNewParams)` pulls 4 `openai-go/v2` packages (`openai`, `packages/param`, `responses`, `shared/constant`) into `chat.go` and `handler_processing_test.go`. Tests must inspect deeply nested Stainless union structs (`OfInputItemList`, `OfInputItemContentList`, `OfInputText`), and upgrading `openai-go` touches core business logic rather than one adapter file.

## Direction / Fix Sketch

- Define a small domain `ChatRequest` struct owned by `internal/handler` (containing `Model`, `SystemInstruction`, `History`, `UserText`, `TranscribedAudio`, `ImageURL`, `WebSearch`, `WebSearchLocation`, `ReasoningEffort`) and pass it to `AIClient.CreateResponse(ctx, req ChatRequest)`. Move all `openai-go/v2` translation exclusively into `internal/handler/openai.go`.
- Slim `handler.Store` by using `LoadProjectConfig` in read commands (`/showrule`, `/websearch`, `/reasoning`, `/transcribe`, `/history`) and consider grouping cohesive sub-interfaces if a second store backend is introduced.

## References

- [ADR-0001: Flat `internal/` Package Layout & Consumer-Owned Interfaces](../adr/0001-flat-internal-layout-and-consumer-interfaces.md)
- [Go Guidelines](../guidelines.md#1-package-layout--interfaces)
- `benbjohnson/wtf`, `tailscale/tailscale` ([Benchmark References](../references.md))

## Acceptance Criteria

- [ ] `internal/handler/chat.go` has zero imports from `github.com/openai/openai-go/v2/...`; OpenAI SDK translation is isolated in `internal/handler/openai.go` with focused unit tests.
- [ ] Redundant `LoadProject*` methods are removed from `handler.Store` in favor of `LoadProjectConfig` (preserving `*storage.Store` backwards compatibility if needed).
- [ ] All tests pass under `go test -race ./...`.
