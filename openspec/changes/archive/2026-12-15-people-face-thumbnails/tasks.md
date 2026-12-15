# Tasks

## 1. Face crop geometry and orientation

- [x] 1.1 Extract the EXIF orientation box-mapping math into an exported helper in `backend/core/internal/application/thumbnail` and make `faces.ImageFrame.NormalizeBox` delegate to it; verify with `cd backend/core && go test ./internal/application/faces/... ./internal/application/thumbnail/... -count=1`
- [x] 1.2 Implement the square face crop geometry helper (35% padding from the largest side, 1:1 centering, inward shift at edges, shrink only for small images) with unit tests for square, edge, non-square and tiny-image cases; verify with `cd backend/core && go test ./internal/application/thumbnail/... -count=1`
- [x] 1.3 Implement face thumbnail rendering (decode, apply orientation, map box to upright frame, crop square, resize to `MaxSize`, encode) with unit tests including an EXIF Orientation 6 image; verify with `cd backend/core && go test ./internal/application/thumbnail/... -count=1`

## 2. Dedicated face thumbnail cache and wiring

- [x] 2.1 Implement the face thumbnail service with a dedicated sibling cache root (`<cache dir>-faces`), key material including face id, image path, image mtime, box geometry, padding and output config, cache reuse, cache-disabled generation, and invalidation/clear helpers; add tests in temp cache dirs and verify with `cd backend/core && go test ./internal/application/thumbnail/... -count=1`
- [x] 2.2 Add the Wire provider and `ServerDeps` entry for the face thumbnail service, wire cache-path updates and invalidate-all to cover the face cache, regenerate `wire.go`/`wire_gen.go`; verify with `cd backend/core && go generate ./... && go test ./internal/application/thumbnail/... ./internal/interfaces/handler/... -count=1`

## 3. API endpoint and people listing contract

- [x] 3.1 Add `coverFaceId` (`coverFaceId`, omitempty) to `dto.PersonDTO`, populate it from `Person.CoverFaceID` in both people listing paths, and extend the people handler tests; verify with `cd backend/core && go test ./internal/interfaces/handler/... -count=1`
- [x] 3.2 Add the authenticated `GET /api/face-thumbnail?faceId=` handler and route, returning a face crop data URL and 400/404/500 for invalid, unknown and unrenderable faces, with handler tests; verify with `cd backend/core && go test ./internal/interfaces/handler/... -count=1`
- [x] 3.3 Update `docs/api-contracts/core.yaml` with `PersonDTO.coverFaceId` and `/api/face-thumbnail` and run `make generate-types`; verify `webapp/src/types/api.ts` contains `coverFaceId` and the face-thumbnail operation

## 4. Webapp People grid

- [x] 4.1 Add `fetchFaceThumbnail(faceId)` to `webapp/src/api/endpoints.ts` and add `coverFaceId` to the webapp `PersonDTO` type; verify with `cd webapp && npm run lint && npx tsc -b`
- [x] 4.2 Add `PersonCoverThumbnail` that lazily loads the face thumbnail when `coverFaceId` exists and falls back to the full-photo `LazyThumbnail` on a failed request, use it in the `PeopleTab` grid tile, and add Vitest tests for the face request and fallback; verify with `cd webapp && npm test -- --run PersonCoverThumbnail PeopleTab && npm run lint && npx tsc -b`

## 5. Integration verification

- [x] 5.1 Run the full core test suite and the webapp checks to confirm no regressions: `cd backend/core && go test ./... -count=1` and `cd webapp && npm run lint && npx tsc -b && npm test -- --run`

## Workflow follow-up

- Archive the change after the project's review requirements are satisfied.
- Verify the archived result.
