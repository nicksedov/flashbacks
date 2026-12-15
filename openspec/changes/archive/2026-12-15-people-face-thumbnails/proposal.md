# Proposal

## Why

The People grid tile for a person currently shows the full cover photo taken from
the shared thumbnail cache. On group photos the person's face is a tiny part of
the tile, so the catalog is hard to scan and two people photographed together can
end up with nearly identical covers. Showing a square crop centered on the
person's own face makes each person recognizable at a glance.

## What Changes

- Add a face-focused thumbnail mode to the core thumbnail pipeline: the crop is
  the person's face bounding box expanded by a configurable padding of roughly
  30-40% of its largest side, fitted into a 1:1 square and clipped to the image
  bounds.
- Generate face thumbnails from the EXIF-orientation-corrected image, mapping
  the raw stored face box through the image orientation first (the same rule the
  People lightbox uses), so the crop matches what the user sees.
- Add a dedicated on-disk cache for face thumbnails, separate from the shared
  photo thumbnail cache, keyed by face and crop parameters so the shared cache
  files and their invalidation lifecycle stay untouched.
- Expose the person's cover face reference in the people listing and serve the
  face-focused cover through a dedicated authenticated thumbnail endpoint.
- Update the webapp People grid to load the face-focused thumbnail for each
  person tile, falling back to the existing full-photo thumbnail when a person
  has no cover face or the crop cannot be produced.
- Update the OpenAPI core contract and generated webapp API types for the new
  field and endpoint.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `thumbnails`: add face-bounded square crop thumbnails with their own cache,
  including orientation mapping, square padding geometry and fallback behavior.
- `face-recognition`: the people listing exposes the person's cover face so the
  People grid can render the face-focused cover thumbnail.

## Impact

- Backend core: `internal/application/thumbnail` (crop generation and dedicated
  cache), `internal/interfaces/handler` (people DTO and new endpoint),
  `internal/interfaces/dto`, `cmd/server/wire*.go` if new wiring is needed.
- API contract: `docs/api-contracts/core.yaml` — `PersonDTO` gains a cover face
  reference and a face thumbnail endpoint is added; regenerate
  `webapp/src/types/api.ts` with `make generate-types`.
- Webapp: `PeopleTab` grid tile, `LazyThumbnail`/thumbnail API helper, `types`.
- Existing full-photo thumbnail cache and `/api/thumbnail` behavior are
  unchanged.

## Non-goals

- Changing the person detail photo grid (`/api/people/:id/photos`), which still
  shows full photos.
- Changing the Unassigned faces view or the lightbox face overlay.
- A settings UI for the crop padding ratio; the ratio is a code-level constant
  (with a reasonable default) until a product need for tuning appears.
- Backfilling or migrating the existing shared thumbnail cache.
