# Proposal

## Why

Opening a photo from the gallery **Folders** view gives a lightbox with no
previous/next chevrons: the folder view calls its `onImageClick` handler with
just the image, so the shared lightbox receives no ordered image list and cannot
navigate. Every other gallery view (all images, calendar, geolocation) already
supplies that list, so navigation is inconsistent and users must close and reopen
the lightbox to move between photos in the same folder.

## What Changes

- The Folders view supplies the ordered list of its currently rendered images when
  a thumbnail is opened, so the unified lightbox knows its navigation sequence.
- The lightbox shows the previous/next chevrons and supports the left/right arrow
  keys for photos opened from the Folders view, in the on-screen order (folders
  first, then images in the view's active sort order).
- Chevrons stay hidden on the boundary sides (first/last photo of the list) and
  when the folder has a single image, matching the existing behaviour in the other
  views.
- Opening a photo without a supplied list clears any stale list from a previously
  visited view, so chevrons never navigate across view boundaries.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `gallery-browsing`: the folder browse journey now specifies that a photo opened
  from the Folders view is navigable with prev/next chevrons across the images of
  the folder currently displayed.

## Impact

- `webapp/src/components/gallery/GalleryFoldersView.tsx` — pass image index and the
  rendered image list to `onImageClick`.
- `webapp/src/components/tabs/GalleryTab.tsx` — reset the shared image list when no
  list is supplied; navigation handlers already exist.
- No API, contract, backend, or dependency changes.
- Tests: webapp unit tests for the folder click payload and the lightbox
  chevrons; existing `UnifiedLightbox` tests cover the navigation component.

## Non-goals

- No navigation across folder boundaries (a folder's first/last image stops
  there).
- No changes to the lightbox layout, panel tabs, or chevron styling.
- No navigation from the root folder list (folders are not images).
