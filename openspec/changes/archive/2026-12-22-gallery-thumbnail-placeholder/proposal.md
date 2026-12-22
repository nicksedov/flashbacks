# Proposal

## Why

Gallery thumbnail tiles render a blank or broken `<img>` while their source streams in, so the grid pops in all at once after the fetch resolves instead of filling in tile by tile. Adding a placeholder frame while each thumbnail loads makes the gallery feel progressively responsive and matches the structural preview the rest of the gallery already provides.

## What Changes

- Extend `TileThumbnail` (the shared thumbnail body used by gallery, EXIF and trash tiles) to render a shimmering placeholder frame (`bg-muted` + `animate-pulse`, matching the tile's `aspect-square` frame) while the `<img>` source is still loading, replacing it with the loaded image once `onLoad` fires.
- Keep the existing "no preview" fallback for a tile with no `src`.
- Clear the placeholder on `onError` so a failing thumbnail does not stay stuck shimmering.

## Capabilities

### New Capabilities
- `gallery-thumbnail-placeholder`: a per-tile placeholder frame shown while a gallery thumbnail image streams in, so the grid fills in progressively rather than appearing all at once.

### Modified Capabilities
<!-- None. gallery-browsing and design-system requirements are unchanged; the placeholder reuses the existing tile frame and the shared Skeleton styling tokens. -->

## Non-goals

- No gallery-tab-level skeleton loader: the initial-load skeleton is already provided by the shared collection-state primitive, so no per-screen skeleton is added here.
- No deletion-flow changes; deletion behavior is unchanged by this change.
- No changes to the gallery data hooks, the API client, or any backend/API contract.
- No new npm dependencies; the placeholder uses existing Tailwind utilities.
- No i18n changes — the placeholder is non-textual.

## Impact

- **Components**: `webapp/src/components/gallery/TileFrame.tsx` (`TileThumbnail` gains a placeholder state). This component is shared by `ImageTile`, `ExifImageTile` and `TrashTile`, so all of them benefit.
- **Styles**: none — reuses Tailwind `animate-pulse` + `bg-muted`.
- **i18n**: none.
- **Tests**: new `webapp/src/components/gallery/TileFrame.test.tsx`.
- **APIs/Contracts**: none.