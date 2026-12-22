# Design

## Context

See proposal.md - Why. `TileThumbnail` (`webapp/src/components/gallery/TileFrame.tsx`) is the shared thumbnail body used by `ImageTile`, `ExifImageTile` and `TrashTile`. It currently renders a bare `<img loading="lazy">` with no placeholder, so a tile is blank until its source finishes streaming in. The gallery-tab-level initial-load skeleton is already provided by the shared collection-state primitive and is out of scope here.

## Goals / Non-Goals

**Goals:**
- Give each thumbnail tile a placeholder frame while its image loads, so the grid fills in tile by tile.
- Keep the change confined to `TileThumbnail` and its test.

**Non-Goals:**
- No gallery-tab skeleton (already covered by the shared collection-state primitive).
- No deletion-flow changes; deletion behavior is unchanged.
- No changes to the gallery data hooks, the API client, or any backend/API contract.
- No new npm dependencies.

## Decisions

### Decision: Placeholder driven by component state, cleared on load and error
`TileThumbnail` holds a `loaded` state. While `!loaded` and a `src` is present, it renders an absolutely-positioned placeholder frame (`bg-muted animate-pulse`, `aspect-square`, `data-slot="thumbnail-placeholder"`, `aria-hidden`) over the image, and the `<img>` is hidden with `opacity-0` until loaded. `onLoad` and `onError` both set `loaded`, so a failing thumbnail does not stay stuck shimmering. The existing "no preview" fallback for a missing `src` is preserved unchanged.

**Alternative considered:** CSS-only placeholder (e.g. a background on the `<img>`). Rejected — a CSS background cannot be reliably removed once the image paints across browsers, and the spec requires the placeholder to be gone after load, which state-driven rendering guarantees.

### Decision: Reuse the existing tile frame and Skeleton styling tokens
The placeholder matches `TileFrame`'s `aspect-square` frame and uses Tailwind's `animate-pulse` + `bg-muted`, the same tokens the shared `Skeleton` primitive uses, so no new styling is introduced and the placeholder causes no layout shift when swapped for the real image.

### Decision: Shared component means all tile types benefit
Because `TileThumbnail` is shared by gallery, EXIF and trash tiles, the placeholder applies to all of them without per-tile changes. This is intentional and within scope.

## Risks / Trade-offs

- **Extra state per tile** → Trade-off accepted: `TileThumbnail` is already memoized at the tile level (`memo(ImageTile)` etc.), and the `loaded` flag flips once per tile, so the re-render cost is negligible.
- **Flash of placeholder for cached images** → Images served from cache may fire `onLoad` before paint; the placeholder is removed immediately, so no visible flash occurs.

## Migration Plan

Pure frontend change with no data migration. Deploy via the standard frontend deploy path. Rollback is a revert of the commit.

## Open Questions

None.