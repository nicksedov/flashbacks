# Tasks

## 1. Per-thumbnail placeholder frame

- [x] 1.1 Extend `TileThumbnail` in `webapp/src/components/gallery/TileFrame.tsx` to render a placeholder frame (`bg-muted animate-pulse`, `aspect-square`, `data-slot="thumbnail-placeholder"`) while the `<img>` `onLoad`/`onError` has not fired, hiding the image with `opacity-0` until loaded. Preserve the existing "no preview" fallback for a missing `src`. Verify: `npm run lint && npx tsc -b` passes.
- [x] 1.2 Add `TileFrame.test.tsx` covering placeholder behavior: placeholder shown before load, image shown after `load`, placeholder cleared on `error`, and the no-preview fallback for a missing `src`. Verify: `npm test` passes.

## 2. Integration verification

- [x] 2.1 Run the full webapp check suite (`npm run lint && npx tsc -b && npm test`) and confirm no regressions across existing gallery, EXIF, and trash tile tests. Verify: all suites green.

## Workflow follow-up

- Archive the change after the project's review requirements are satisfied (`openspec archive gallery-thumbnail-placeholder`).
- Verify the archived result reflects the synced `gallery-thumbnail-placeholder` capability under `openspec/specs/`.