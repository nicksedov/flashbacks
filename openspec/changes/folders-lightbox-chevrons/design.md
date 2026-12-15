# Design

## Context

See [`proposal.md`](proposal.md) — Why.

The shared lightbox (`webapp/src/components/gallery/UnifiedLightbox.tsx`) already
renders chevrons through `LightboxNavigation` and handles arrow keys, but only
when it receives a non-empty `imagePaths` prop plus `onNavigatePrev` /
`onNavigateNext`. `GalleryTab` owns that state: it keeps the last clicked image
list in `currentImages` and derives `imagePaths` from it, but it only updates
`currentImages` when the click handler receives a third argument.

`ImageTile`'s `onClick` passes `(image, index)` — no list. `GalleryAllImagesView`
adapts it to `onImageClick(image, index, imagesRef.current)`; `GalleryCalendarView`,
`GalleryGeolocationView` and `GalleryFoldersView` hand `onImageClick` to `ImageTile`
directly, so the list is `undefined` and `currentImages` keeps whatever a previous
view left behind (or stays empty on a fresh mount). Consequently the Folders view
never gets chevrons.

Constraints worth recording:

- `GalleryFoldersView` renders images through an infinite-scroll paginated hook
  (`useGalleryImages("folders", "newest", undefined, currentPath)`), so at any
  moment it only holds the pages loaded so far, in newest-first order, with the
  folder's subfolders rendered above the image grid.
- `GalleryTab` is reused by every gallery mode; a fix must not change the other
  views' behavior.
- `UnifiedLightbox` is also used by the People, Exif, OCR and Smart Search tabs,
  which pass no list at all and must keep showing no chevrons.

## Goals / Non-Goals

**Goals:**

- The Folders view supplies the ordered image list on click so the shared
  lightbox navigates within the folder.
- The list passed to the lightbox is always the one of the click that opened it.
- No behavioral change for the other gallery modes or the other lightbox hosts.

**Non-Goals:**

- No pre-fetching of the folder's not-yet-loaded pages while navigating in the
  lightbox; navigation covers the loaded list.
- No refactor of the gallery views' click contracts beyond the Folders view.
- No new lightbox components, styling, or i18n keys.

## Decisions

**Decision 1: Folders view wraps `onImageClick` to forward the rendered list.**
`GalleryFoldersView` builds the click handler next to the image grid, closing over
the `images` array it renders:

```tsx
const handleImageClick = useCallback(
  (image: GalleryImageDTO) => onImageClick(image, undefined, images),
  [onImageClick, images],
)
```

and passes it to `ImageTile`. The `index` stays `undefined` because the lightbox
only needs the ordered list, not the position (it re-derives the position from
`imagePaths.indexOf(imagePath)`).

- *Alternative:* change `ImageTile` to pass the full list — rejected: it would
  push a view-specific concern into a shared presentational tile and force every
  host to change.
- *Alternative:* give `GalleryFoldersView` its own `UnifiedLightbox`. Rejected:
  duplicates the lightbox host logic (delete flow, geo form, mode reset) that
  `GalleryTab` already owns.

**Decision 2: Navigation order is the rendered order (folders are not images).**
The forwarded list is exactly the `images` array, so order matches what the user
sees in the grid. Subfolders are not part of it: they are navigable by opening a
folder, not by photo chevrons (see proposal Non-goals).

**Decision 3: `GalleryTab` keeps the existing re-derivation, so `currentImages`
always tracks the last click.** Because every click from a list-aware view sets
`currentImages`, the Folders view now participates too and a later click without a
list cannot inherit the folder's images — `handleImageClick` only assigns when
`images` is provided, so the stale-list scenario needs an explicit clearing. The
change therefore makes the Folders view the last list-aware view and leaves the
existing guard intact; the "no stale list" spec scenario is covered by keeping
that guard as-is and covered by a regression test asserting a list-less click
does not reuse a previous list.

**Decision 4: Keep `LightboxNavigation` and the keyboard effect untouched.** They
already hide boundary chevrons, hide both when `imagePaths.length <= 1`, and
implement arrow-key navigation. Reusing them gives identical UX across views and
keeps the change to the data flow only.

## Risks / Trade-offs

- **Stale `currentImages` across views** → `GalleryTab` only updates the list when
  a click supplies one, so a view that never supplies a list can inherit a
  previous view's list. Mitigation: keep the `if (images)` guard semantics but
  reset the stored list at the start of every click and assign only when provided,
  so `imagePaths` is `[]` for list-less views; cover it with a unit test.
- **Navigation limited to loaded pages** → the folder list grows while the user
  scrolls; opening the lightbox before the folder's later pages load stops the
  chevrons at the loaded edge. Mitigation: acceptable and documented; matches how
  the "all images" view already behaves with its paginated list.
- **Folder switch while the lightbox is open** → not possible: entering a folder
  is blocked by the open modal, and closing the lightbox after changing folders
  always produces a fresh click with the new list.
- **Sort order** → the forwarded order is whatever the hook returns ("newest"
  today); if the folders view later gains a sort control, the list follows it
  automatically because it is read from the same render.

## Migration Plan

No migration. Webapp-only change shipped with a normal frontend deploy; rollback
is reverting the two files. No API, storage, or config changes.
