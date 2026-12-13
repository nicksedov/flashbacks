# Design

## Context

See [`proposal.md`](proposal.md) for motivation. Current state that shapes the
approach:

- Tailwind CSS 4 utility classes are the styling source; several existing tests
  assert rendered classes through `hasClass` (`webapp/src/test/dom.ts`), so the
  shared primitives must keep the exact class strings they replace.
- `EmptyState`, `ErrorBanner`, `Skeleton`, `PaginationFooter`, `ConfirmDialog`,
  `Dialog`, `Button` already exist under `webapp/src/components/ui/` — the work
  is composition, not new visual language.
- `useIntersectionObserver` (`webapp/src/hooks/useIntersectionObserver.ts`)
  already wraps a sentinel observer; four views bypass it.
- `useInfiniteScroll` (page-based) and `useCursorInfiniteScroll` (cursor-based)
  stay separate: they encode two different API pagination contracts, and merging
  them is not required to remove the duplication this change targets.
- Gallery/lightbox e2e specs (`tests/e2e`) target `data-slot`/`data-testid`
  hooks; those hooks must survive the refactor unchanged.

No Go service, OpenAPI contract or database is involved, so the clean-architecture
and Wire rules in `docs/agent/go-services.md` do not apply here.

## Goals / Non-Goals

**Goals:**

- One implementation per shared concern: collection-state composition, grouped
  section grid, destructive-confirmation dialog structure, delete workflow,
  selection-action registration, HTTP request wrapper, image-URL builder,
  folder grouping, IntersectionObserver wiring.
- Delete all confirmed dead modules and unused helpers.
- Keep every user-visible string, class token and `data-*` hook used by tests and
  e2e specs unchanged.

**Non-Goals:**

- Splitting `UnifiedLightbox.tsx` into per-mode containers (separate change).
- Migrating hand-written DTOs to generated `components["schemas"]` types.
- Merging the page-based and cursor-based infinite-scroll hooks.
- Any visual redesign, i18n copy change, dependency change or `package.json`
  edit.

## Decisions

### D1. `CollectionState` composition primitive

Add `webapp/src/components/ui/collection-state.tsx` exporting one component that
renders, in order, the initial skeletons, the error banner, the empty state, the
content children, the sentinel `<div ref>` and the shared `PaginationFooter`.
Props: `initialized`, `isLoading`, `error`, `isEmpty`, `skeletonCount`,
`skeletonClassName`, `empty` (`{ icon, title, description?, hint?, bordered? }`),
`sentinelRef`, `hasMore`, `totalCount`, `children`.

- Used by `GalleryAllImagesView`, `ExifFoldersView`, `GalleryFoldersView`,
  `GalleryGeolocationView` (images branch), `OcrTab`, and `TrashTab` where the
  structure matches.
- Rationale: the repeated block is identical in six screens today; a hook alone
  would not remove the markup duplication.
- Alternative rejected: a CSS-only fix — the duplication is JSX structure, not
  styling.
- Views whose state machine genuinely differs (calendar date seek loop) keep
  their own effects and use the primitive only for the rendering portion.

### D2. `GridSection` + `GRID_COLUMNS` token

Add `webapp/src/components/gallery/GridSection.tsx` (header slot: icon, label,
count, optional action; body: the responsive grid) and one exported constant
`GRID_COLUMNS` in `webapp/src/lib/constants.ts` holding the exact existing class
string `grid grid-cols-3 sm:grid-cols-4 md:grid-cols-6 lg:grid-cols-7
xl:grid-cols-8 gap-1.5`.

- Consumers: `GalleryImageGrid`, `ExifImageGrid`, `CalendarImageGrid`,
  `TrashTileGrid`, and the grid blocks inside `GalleryFoldersView`.
- `data-slot` values currently on tiles (`gallery-tile`) are preserved.
- Rationale: one breakpoint source satisfies
  `design-system.section-grid-same-columns` and removes seven copies.
- Alternative rejected: extending `EmptyState`-style variants — headers differ
  in icon/label/action only, the grid body is the shared part.

### D3. `groupImagesByDirPath` helper

Move the duplicated `Map`/`order` grouping loop out of `GalleryImageGrid` and
`ExifImageGrid` into `webapp/src/lib/paths.ts` as
`groupImagesByDirPath<T>(images, dirPathOf)` returning ordered groups. The caller
keeps its own display-name strategy (`getRelativeFolderName` vs `getBaseName`).

### D4. One bulk-delete dialog, one delete workflow hook

- Merge `BulkDeleteDialog` and `DeleteFilesModal` into
  `webapp/src/components/delete/DeleteFilesDialog.tsx`: presentational contract
  (title, description, warning, trash checkbox, trash-not-configured hint,
  footer) plus an optional `onConfirm`; the modal keeps its own submit state
  through a `pending` prop.
- Add `useDeleteFiles()` in `webapp/src/hooks/useDeleteFiles.ts` owning: single
  and bulk selection state, `useTrash` toggle, `isDeleting`, permanent-delete
  confirmation state, the `deleteFiles` call, success/failure toasts with the
  existing keys and cleanup callbacks.
- `DeleteConfirmDialog` (single file) and `ConfirmDialog` (permanent delete) stay
  as the two dialog primitives; every inline copy is replaced by them.
- Rationale: `design-system.confirm-*` scenarios require one dialog contract, and
  the six duplicated `deleteFiles` call sites share one failure path.
- Alternative rejected: a single component for all three dialogs — the single-file
  copy semantically differs (one name vs count vs permanent wording).

### D5. `useRegisteredSelectionActions`

Extract the `callbacksRef` + `registerActions` effect from
`GalleryAllImagesView` and `SmartSearchTab` into
`webapp/src/hooks/useRegisteredSelectionActions.ts` with the
`(count, { clear, del, move })` contract. Both views keep their own selection
state.

### D6. Single HTTP request helper

`webapp/src/api/client.ts` keeps `apiGet/apiPost/apiPut/apiPatch/apiDelete/
apiUpload` as thin named wrappers over one internal `request<T>(method, path,
options)`, preserving the `ApiError`, abort and `translateNetworkError`
behaviour and the existing per-helper signatures (no caller changes).

### D7. Reuse existing primitives instead of local copies

- `LazyThumbnail`, `OcrTab`, `TrashTab`, `GalleryCalendarView` use
  `useIntersectionObserver` (options: threshold/rootMargin/enabled) instead of
  local `new IntersectionObserver`.
- `SmartSearchTab` (two blocks) and `OcrTab` (one block) use `EmptyState`.
- `lib/download.ts#downloadImage` builds its URL through
  `utils/buildImageUrl`; `GalleryGeolocationView` imports the exported
  `GeoBounds` from `api/endpoints` instead of re-declaring it.
- `DuplicateGroupCard`'s `ThumbnailImage` reuses `TileThumbnail`'s fallback
  markup while keeping its fixed `h-32 w-32` container.

### D8. Dead code and renames

- Delete `webapp/src/components/settings/ProviderConfigForm.tsx` (superseded by
  `AdminLlmProvidersTab`).
- Delete `webapp/src/api/deepseek.ts` (no importers, no runtime use).
- Trim `lib/toast-utils.ts` to `showToastSuccess`/`showToastError`.
- Delete `components/auth/AdminPanel.tsx` shim; `App.tsx` imports
  `@/components/auth/admin/AdminPanel`.
- Rename `providers/GallerySelectionContext.tsx` → `providers/GallerySelectionProvider.tsx`
  (mirrors `AuthProvider.tsx`; the context keeps living in the lowercase
  `gallerySelectionContext.ts`, so the two paths no longer differ only by case).
- Rename `components/gallery/ExifFoldersView.tsx` → `ExifMissingImagesView.tsx`
  and update `ExifTab`.
- Remove redundant `export` from symbol used only inside its own module where
  touched by this change (`numberPeople` stays exported for its test).

### D9. Evidence strategy

The three ADDED design-system requirements get Vitest evidence in existing or
new test files under `webapp/src/components/**`:

- list-state: extend `GalleryAllImagesView.test.tsx` and add an OCR/trash state
  test asserting the shared empty/skeleton/error structures;
- section-grid: assert folder-grouped and trash grids render the same column
  classes and header structure;
- destructive confirmations: assert the EXIF/gallery delete confirmations render
  the shared dialog contract and disable actions while pending.

Evidence scope IDs are registered in `.focused-spec/evidence.yaml` during apply
and executed with `focused-spec validate`/`run` before tasks are checked off.

## Risks / Trade-offs

- **Visual regression from moved markup** → the primitives must emit byte-identical
  class strings for surfaces they own; existing `hasClass`-based tests and e2e
  `data-slot` assertions stay green without edits.
- **Behaviour drift from merged delete dialog** → keep both current copies' labels,
  checkbox ids (`idSuffix`), and trash-not-configured hint; cover with a test that
  asserts both entry points render the same structure.
- **`useIntersectionObserver` semantics differ per view** (threshold 0.1 vs
  rootMargin 200px, enabled gating) → extend the hook's options rather than
  changing call sites' behaviour; verify with the existing calendar/trash tests.
- **Dead-code deletion surprise** → verified by repository-wide grep, `npx tsc -b`
  and `npm run build`; the branch is revertible as a unit.
- **SSR/no-DOM test environment** for `LazyThumbnail` → hook already falls back to
  "visible" when `IntersectionObserver` is missing.

## Migration Plan

No data or deployment migration. The change ships as one branch
(`feature/webapp-dedup-cleanup`); rollback is a revert of that branch. Frontend
build and unit tests are the gate; e2e suites are read-only consumers of the
preserved `data-slot`/`data-testid` hooks.

## Open Questions

None — the deferred items (lightbox split, DTO migration, infinite-scroll merge)
are recorded as non-goals and do not affect the specs or the task breakdown.
