# Design

## Context

See [`proposal.md`](proposal.md) for motivation and the delta specs for the
behavior contract.

Current state that shapes the approach:

- `Face` stores `X`, `Y`, `Width`, `Height` in the image's **raw** pixel frame.
  The browser renders the untouched file upright using EXIF Orientation, so
  boxes are mapped into the upright frame by `faces.ImageFrame.NormalizeBox`
  (`backend/core/internal/application/faces/framing.go`) before the People
  lightbox draws them.
- The shared photo thumbnail pipeline (`internal/application/thumbnail`)
  decodes an image, applies EXIF orientation, resizes to `MaxSize` and caches
  bytes keyed by file path hash in a 256-bucket directory layout. `/api/thumbnail`
  exposes it as an on-demand JSON data URL.
- `PersonDTO.coverThumbnail` is currently
  `/api/thumbnail?path=<imagePath>`; the webapp extracts `path` and
  `LazyThumbnail` requests the full photo thumbnail. The `PeopleTab` grid tile
  therefore shows the whole cover photo.
- `coverThumbnail` resolves the person's `CoverFaceID` to the face and its image
  in `handlers_faces.go`. The face box is already loaded there, so no new data
  model is required.

## Goals / Non-Goals

**Goals:**

- Produce a square, face-centered crop in the core thumbnail domain, reusable
  by any caller that has a face box and image path.
- Keep the shared photo thumbnail cache and `/api/thumbnail` behavior unchanged.
- Keep the People grid working when a person has no cover face or the crop
  cannot be generated.

**Non-Goals:**

- No changes to face detection, clustering, or stored box coordinates.
- No changes to person detail photos, unassigned faces, or the lightbox.
- No settings UI for the padding ratio.

## Decisions

### 1. Face thumbnail generation lives in the thumbnail application package

Add a face-thumbnail generator alongside the existing `Service` rather than in
the faces package. It reuses the existing decode → orient → resize → encode
pipeline and the bucket cache storage. The faces package currently imports
`thumbnail` for `ReadExifOrientation`; putting face crop code in `thumbnail`
avoids a package cycle.

The upright-frame box mapping is extracted into an exported helper in the
`thumbnail` package (same EXIF Orientation math as `ImageFrame.NormalizeBox`).
`faces.ImageFrame.NormalizeBox` delegates to it so there is one implementation
of orientation mapping.

### 2. Crop geometry

With the box mapped into the upright frame `(x, y, w, h)`:

- `largest = max(w, h)`
- `side = ceil(largest * (1 + FaceCropPadding))`, `FaceCropPadding = 0.35`
- center `(cx, cy) = (x + w/2, y + h/2)`
- `side = min(side, imageWidth, imageHeight)`
- `left = clamp(round(cx - side/2), 0, imageWidth - side)`
- `top = clamp(round(cy - side/2), 0, imageHeight - side)`

The crop rectangle is always square; near an edge it slides inward instead of
truncating (truncation would break 1:1). The crop is then resized to
`MaxSize × MaxSize` with `imaging.Lanczos` and encoded with the configured
format/quality.

### 3. Dedicated cache directory and key

Reuse `ThumbnailCacheStorage` (same 256-bucket layout) rooted at a sibling
directory derived from the configured thumbnail cache path: `<thumbnail cache
dir>-faces` (for example `/var/cache/flashbacks/thumbnails-faces`). It is a
different root from the photo cache, so `Invalidate`/file-path operations on the
shared cache never collide with face entries. `InvalidateAll` on the admin
thumbnail-cache endpoint also clears the face cache, and a configured cache
path change re-derives both roots.

The cache key hashes: face id, image path, image modification time (Unix nanos),
face box `x,y,w,h`, padding ratio, and thumbnail `MaxSize`/format. Including
modification time and geometry makes a cached crop stale-proof when the source
file or box changes without requiring per-image invalidation hooks. When the
thumbnail cache is disabled, the face service generates the crop without
reading or writing the cache.

### 4. API surface

Add `coverFaceId` (`uint`, `omitempty`, camelCase `coverFaceId`) to
`PersonDTO`; keep `coverThumbnail` unchanged as the full-photo fallback for
clients and older webapp builds. Add:

`GET /api/face-thumbnail?faceId=<id>` → `{"thumbnail": "<data URL>"}`

The handler resolves the face and its image through the existing repositories
and delegates to the face thumbnail provider behind an application-layer
interface. Errors: 400 for a missing/non-numeric `faceId`, 404 when the face does
not exist, 500 when the face exists but its image cannot be rendered. The route
sits behind the existing authenticated `protected` group; no new i18n text is
introduced (existing `MsgImageThumbnailFailed` is reused for 500).

### 5. Webapp loading with fallback

Add `fetchFaceThumbnail(faceId)` to `api/endpoints.ts` and a small
`PersonCoverThumbnail` component used by the People grid tile. It lazy-loads the
face thumbnail when `coverFaceId` is present; on a failed request it renders the
existing `LazyThumbnail` with the `coverThumbnail` path. `LazyThumbnail` stays
unchanged so other consumers (SmartSearch, ChatPanel) are unaffected.

### 6. DI and contracts

Add a Wire provider for the face thumbnail service in
`internal/infrastructure/di/providers.go` and add it to `ServerDeps`; because
the DI graph changes, regenerate `wire_gen.go` with `go generate ./...` and
commit `wire.go` and `wire_gen.go` together. Update
`docs/api-contracts/core.yaml` for `PersonDTO.coverFaceId` and
`/api/face-thumbnail`, then run `make generate-types` to refresh
`webapp/src/types/api.ts`.

## Risks / Trade-offs

- **Cache growth from face entries** → same bucket layout and max-size output as
  photo thumbnails; one entry per face, entries are cleared by invalidate-all
  and recomputed on demand.
- **Population of the cache keys by file mtime** → an image rewritten in place
  gets a new key and a fresh crop instead of stale pixels; old entries linger
  until invalidate-all, acceptable for a cache.
- **Face near the frame edge loses centering** → sliding the square inward keeps
  the crop 1:1 and includes the face; tests pin the edge behavior.
- **Tiny faces upscale softly** → accepted for a 320 px catalog tile; face-size
  floors already restrict which faces can become covers.
- **Orientation regressions** → one shared orientation-mapping helper with unit
  tests for orientation 6/8; existing `faces/framing_test.go` covers the
  mirrored/rotated box cases.

## Migration Plan

Additive and backward compatible: existing `coverThumbnail` and `/api/thumbnail`
keep working. The face cache directory is created on first use; no data
migration or backfill is needed. Rolling back removes the new endpoint/field and
the grid falls back to the existing full-photo cover.
