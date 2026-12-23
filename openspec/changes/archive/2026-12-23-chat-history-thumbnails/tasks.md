# Tasks

## 1. Backend — merge tool results in conversation history

- [x] 1.1 In `handleGetMessages` (`backend/core/internal/interfaces/handler/handlers_chat.go`), merge each assistant message's `ToolCallsJSON` entries with the following `role: "tool"` rows (match by `ToolCallID` == call `id`, positional fallback; unmatched tool rows returned as-is) so `ToolCallInfo.Result` is populated and merged tool rows are folded into the assistant DTO. Verify with a new Go handler/unit test asserting the merged DTO shape, then run `go test ./internal/application/... -count=1` and the handler package tests in `backend/core`.

## 2. API contract

- [x] 2.1 Update the `GET /api/chat/conversations/:id/messages` response description in `docs/api-contracts/core.yaml` (tool calls carry merged `result`; tool rows folded into assistant messages) and run `make generate-types`; verify `webapp/src/types/api.ts` still compiles (`npx tsc -b`).

## 3. Webapp — no empty bubbles, thumbnails for resolvable files

- [x] 3.1 In `webapp/src/components/gallery/lightbox/ChatPanel.tsx`: suppress the assistant bubble when content is empty and there is no tool call with a result (streaming placeholder keeps its indicator); skip `ToolCallItem` rows with empty results. Add Vitest cases in `ChatPanel.test.tsx` for both. Verify `npm run lint && npx tsc -b && npm test`.
- [x] 3.2 Add a thumbnail-resolution signal to `LazyThumbnail` (success/failure event) and use it in `ImageThumbnails` to drop tiles whose thumbnail cannot be resolved, keeping the 8-tile cap and +N overflow for the remaining files. Add Vitest cases for kept/dropped tiles. Verify `npm run lint && npx tsc -b && npm test`.

## 4. Evidence and integration check

- [x] 4.1 Bind the three delta-spec scenarios to runnable evidence (`focused-spec` validate + run per scope, mutation check per scenario), and run the full webapp + core check suites (`npm run lint && npx tsc -b && npm test && npm run build`; `go test ./internal/application/... -count=1`).

## Workflow follow-up

- Validate stage (§7) on the final diff, sync delta into main specs, then archive the change.