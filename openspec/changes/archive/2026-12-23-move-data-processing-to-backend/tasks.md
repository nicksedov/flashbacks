# Tasks

## 1. Batch GPS job (backend)

- [x] 1.1 Extract per-path GPS processing logic from `handleBatchUpdateGps` in `backend/core/internal/interfaces/handler/handlers_geo.go` into a reusable application service function (geolocation resolve, EXIF write, DB update, skipped counting). Verify: existing handler still works; new unit test `go test ./internal/application/... -count=1` covers the extracted function on in-memory SQLite including the `skipped` case when `existingMeta.GeolocationRef != nil`.
- [x] 1.2 Add batch GPS job application service in `backend/core/internal/application/imaging/` (or metadata package) that accepts a path list + coordinates, resolves location names once, processes in chunks via the extracted service function from 1.1, tracks `total/processed/success/failed/skipped` and supports cancellation; register it with the background job manager. The job does **not** return `failedFiles` — only counters. Verify: new unit test `go test ./internal/application/... -count=1` covers success/failed/skipped counting on in-memory SQLite, single name resolution, cancel stopping progress, and concurrent independent jobs.
- [x] 1.3 Add DTOs and handlers for `POST /api/image-metadata/gps/batch-job`, `GET /api/image-metadata/gps/batch-job/:id`, `DELETE /api/image-metadata/gps/batch-job/:id` in `backend/core/internal/interfaces/` with session auth + CSRF like existing GPS mutations; add i18n `Msg*` constants and en/ru locale entries for any new error strings (e.g. empty path list, id cap exceeded). Verify: handler tests assert 401 without session, 400 on empty list, and the documented status/counter shape (no `failedFiles` field); `go test ./internal/... -count=1` passes.
- [x] 1.4 Update `docs/api-contracts/core.yaml` with the three batch-job endpoints and their schemas (camelCase fields matching Go JSON tags); run `make generate-types` and verify `webapp/src/types/api.ts` contains the new types.
- [x] 1.5 If the Wire DI graph changed (new job service dependency), run `go generate ./...` in `backend/core` and verify `wire.go` + `wire_gen.go` compile with `go build ./...`.

## 2. Batch GPS job (webapp)

- [x] 2.1 Rewrite `webapp/src/hooks/useBatchGps.ts` to submit the job, poll status, and drive the existing `BatchGpsProgress` interface (so `GeoSearchForm.tsx` stays untouched); delete the chunk loop and first-batch name capture; map a vanished job (server restart) to an error state. Verify: updated Vitest tests for the hook pass (`npm test`), plus `npm run lint && npx tsc -b`.
- [x] 2.2 Update/extend Vitest coverage for the new progress/cancel/error behavior and verify `npm test` passes; keep en/ru i18n keys in sync if new user-facing strings are introduced (`translations.en.ts` + `translations.ru.ts`, `translations.test.ts` green).

## 3. Chat result image paths (backend)

- [x] 3.1 Change `ToolProvider.ExecuteTool` interface in `backend/core/internal/application/agent/agent.go` to return `(ToolExecutionResult, error)` where `ToolExecutionResult` contains `Output string` + `ImagePaths []string`. Update `FlashbacksMCPServer.ExecuteTool` in `backend/core/internal/infrastructure/mcpserver/server.go` to extract `imagePaths` from search-tool results (`ImageSearchOutput.Images[].Path`, `SemanticSearchOutput.Images[].Path`) at the point where the result is produced; non-search tools return `ImagePaths: nil`. Verify: unit tests in `mcpserver` package cover path extraction per result shape and non-search tools producing none; `go test ./internal/... -count=1` passes.
- [x] 3.2 Update agent in `backend/core/internal/application/agent/agent.go` to use the new `ToolExecutionResult`: add `ImagePaths []string` to `ToolEvent` (SSE `tool_result` event), store `imagePaths` in tool-call persistence (fold into `ToolCallsJSON` as an additive field), and include `imagePaths` in `ToolCallInfo` DTOs for history. Verify: unit tests in `agent_test.go`/`conversation_service_test.go` cover `imagePaths` flowing through SSE events and history; `MergeToolResults` correctly preserves `imagePaths`; `go test ./internal/application/... -count=1` passes.
- [x] 3.3 Add `imagePaths` to the `tool_result` SSE event payload and to the history message DTO schemas in `docs/api-contracts/core.yaml`; run `make generate-types` and verify the new fields exist in `webapp/src/types/api.ts`.

## 4. Chat result image paths (webapp)

- [x] 4.1 Update `webapp/src/hooks/useChatAgent.ts`: add `imagePaths?: string[]` to the `toolCallStates` type; store `event.imagePaths` from `tool_result` SSE events; carry `imagePaths` from loaded history into the streaming assistant message state; keep the merged tool-call shape used by the UI. Verify: updated Vitest tests for streaming and history load (including `imagePaths` preservation); `npm test` and `npm run lint && npx tsc -b` pass.
- [x] 4.2 Delete `extractImagePaths` from `webapp/src/components/gallery/lightbox/ChatPanel.tsx` and render thumbnails from `tc.imagePaths` only; a tool result without structured paths renders no thumbnail row. Verify: `ChatPanel.test.tsx` updated (structured paths render, tool result without `imagePaths` renders no row, no parse errors); `npm test`, `npm run lint && npx tsc -b` pass.

## 5. People distinct photo count (backend)

- [x] 5.1 Add `CountDistinctImageFilesByPersonIDs(personIDs []uint) (int64, error)` to `backend/core/internal/domain/repository/face_repo.go` — a variant of the existing `CountImageFilesByPersonID` using `WHERE faces.person_id IN (?)` with `COUNT(DISTINCT image_files.id)`. Verify: repository tests on in-memory SQLite cover overlapping photo sets, a person with no photos, and >200 distinct photos counted exactly; `go test ./internal/domain/... -count=1` passes.
- [x] 5.2 Expose the count via a new endpoint `GET /api/people/photo-count?ids=1,2,3` with an id-list cap; unknown ids → 400 validation error with i18n `Msg*` constant + en/ru entries; auth required. Verify: handler tests cover 401, 400 on unknown id, and the exact count response; `go test ./internal/... -count=1` passes.
- [x] 5.3 Add the endpoint to `docs/api-contracts/core.yaml`; run `make generate-types` and verify the new types in `webapp/src/types/api.ts`.

## 6. People distinct photo count (webapp)

- [x] 6.1 Replace `useDistinctPhotoCount` in `webapp/src/components/people/PeopleDialogs.tsx` with a single fetch of the server count; delete the per-person `fetchPersonPhotos` fan-out, the Set union and the 200-cap fallback. Verify: updated `PeopleDialogs.test.tsx` asserts the dialog shows the server count; `npm test`, `npm run lint && npx tsc -b` pass.

## 7. Calendar date aggregates (backend)

- [x] 7.1 Extend the calendar date-range query/service to compute `activeMonths` (1–12) and `activeYears` from `image_metadata.date_taken` (the same source as min/max), respecting the applied date filter; exclude images with `date_taken = NULL`; add the fields to the response DTO with camelCase JSON tags. Verify: application-layer tests on in-memory SQLite cover gap months (photos in Jan/Mar → months {1,3}), filtered ranges narrowing aggregates, consistency with min/max bounds, and NULL `date_taken` exclusion; `go test ./internal/application/... -count=1` passes.
- [x] 7.2 Document the extended date-range schema in `docs/api-contracts/core.yaml`; run `make generate-types` and verify `activeMonths`/`activeYears` in `webapp/src/types/api.ts`.

## 8. Calendar date aggregates (webapp)

- [x] 8.1 Update `webapp/src/components/gallery/CalendarWidget.tsx` to consume `activeMonths`/`activeYears` from the calendar response; delete the min/max span month loops and the hardcoded ±5 year window derivation (year list falls back to the current year when no data). Verify: updated Vitest tests for `CalendarWidget`/`GalleryCalendarView` (gap month not highlighted, filtered aggregates honored); `npm test`, `npm run lint && npx tsc -b` pass.

## 9. Integration verification

- [x] 9.1 Run the full check suites: `go test ./internal/application/... -count=1` (core), `npm run lint && npx tsc -b` and `npm test` (webapp); fix all findings.
- [ ] 9.2 Manual smoke via `scripts/dev.sh`: submit a large batch GPS job and observe determinate progress + final counters in the calendar bulk-geo dialog; run a chat search and verify streamed and reloaded thumbnails render from structured paths; merge two people with overlapping photos and verify the exact count; open the calendar and verify a month without photos is not highlighted.

## Workflow follow-up

- Bind focused-spec evidence for the new/changed native requirement scenarios in `.focused-spec/evidence.yaml` (runner selectors per design D1–D4) during or after implementation.
- Archive the change after the project's review requirements are satisfied.
- Verify the archived result.