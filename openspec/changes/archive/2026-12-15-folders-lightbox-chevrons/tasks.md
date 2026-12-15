# Tasks

## 1. Forward the folder's rendered image list on click

- [x] 1.1 In [`GalleryFoldersView.tsx`](../../webapp/src/components/gallery/GalleryFoldersView.tsx), add a click handler that forwards the currently rendered `images` array through `onImageClick(image, undefined, images)` and pass it to `ImageTile`, then add a webapp unit test asserting a thumbnail click forwards the full rendered list in grid order (and that subfolders are not included); verify with `npm test -- GalleryFoldersView`.
- [x] 1.2 Keep the level/root behavior intact: clicking inside a folder forwards that folder's list, while the root folder tiles still only navigate — verify with the same unit test file covering the root view has no image tiles.

## 2. Guarantee a fresh list per click in the gallery host

- [x] 2.1 In [`GalleryTab.tsx`](../../webapp/src/components/tabs/GalleryTab.tsx), reset `currentImages` on every click and assign it only when the click supplies a list, so `imagePaths` is empty for list-less views; verify with a unit test that a list-less click after a list-aware one leaves the lightbox without chevrons.
- [x] 2.2 Verify the Folders mode renders chevrons end to end: open a photo from a multi-image folder and check both chevrons plus arrow keys navigate, the first/last image shows only the inner chevron, and a single-image folder shows none — cover in [`UnifiedLightbox.test.tsx`](../../webapp/src/components/gallery/UnifiedLightbox.test.tsx) with a folder-style multi-image list and a single-image list.

## 3. Checks and registration

- [x] 3.1 Run `npm run lint && npx tsc -b` in `webapp/` and confirm no errors.
- [x] 3.2 Register focused-spec evidence for the five new `gallery-browsing.folders-lightbox-*` scenarios in [`.focused-spec/evidence.yaml`](../../.focused-spec/evidence.yaml) pointing at the new vitest cases, then run `node node_modules/focused-spec/dist/cli.js validate --scope current --strict` and `node node_modules/focused-spec/dist/cli.js run --scope current` and confirm the new entries pass.

## Workflow follow-up

- Archive the change after validation, syncing the `gallery-browsing` delta into the main spec.
