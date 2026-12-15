# Tasks

## 1. Shared gallery grid primitives

- [x] 1.1 Add `GRID_COLUMNS` to `webapp/src/lib/constants.ts` and create `webapp/src/components/gallery/GridSection.tsx` (icon + label + count + optional action header, responsive grid body); verify with a new `GridSection.test.tsx` asserting the column classes and header structure, and `cd webapp && npm run lint && npx tsc -b && npm test -- src/components/gallery/GridSection.test.tsx`
- [x] 1.2 Add `groupImagesByDirPath` to `webapp/src/lib/paths.ts` with a unit test, and adopt both `GRID_COLUMNS` and the helper in `GalleryImageGrid.tsx` and `ExifImageGrid.tsx`; verify `cd webapp && npm run lint && npx tsc -b && npm test -- src/lib/paths.test.ts src/components/gallery`
- [x] 1.3 Adopt `GridSection` in `CalendarImageGrid.tsx`, `TrashTileGrid.tsx` and the grid blocks of `GalleryFoldersView.tsx`, keeping every `data-slot` hook unchanged; verify `cd webapp && npm run lint && npx tsc -b && npm test -- src/components/trash src/components/gallery`
- [x] 1.4 Assert the section-grid requirement with Vitest: a test proving folder-grouped and trash grids render identical column classes and header structure at the same breakpoint; verify `cd webapp && npm test -- src/components/gallery/GridSection.test.tsx src/components/trash`

## 2. Collection-state composition and shared list primitives

- [x] 2.1 Create `webapp/src/components/ui/collection-state.tsx` composing skeleton, `ErrorBanner`, `EmptyState`, sentinel slot and `PaginationFooter`; verify with `CollectionState.test.tsx` covering loading, error, empty and content states, and `cd webapp && npm run lint && npx tsc -b && npm test -- src/components/ui/collection-state.test.tsx`
- [x] 2.2 Adopt `CollectionState` in `GalleryAllImagesView.tsx`, `ExifFoldersView.tsx`, `GalleryFoldersView.tsx` and the images branch of `GalleryGeolocationView.tsx`; verify the existing `GalleryAllImagesView.test.tsx` stays green with `cd webapp && npm run lint && npx tsc -b && npm test -- src/components/gallery`
- [x] 2.3 Adopt `CollectionState` in `OcrTab.tsx` and `TrashTab.tsx`; verify `cd webapp && npm run lint && npx tsc -b && npm test -- src/components/tabs/OcrTab.test.tsx src/components/tabs/TrashTab.test.tsx` (add tests if absent)
- [x] 2.4 Replace the inline empty blocks in `SmartSearchTab.tsx` (two blocks) and `OcrTab.tsx` with `EmptyState`; verify `cd webapp && npm run lint && npx tsc -b && npm test -- src/components/tabs/SmartSearchTab.test.tsx src/components/tabs/OcrTab.test.tsx`
- [x] 2.5 Switch `LazyThumbnail.tsx`, `OcrTab.tsx`, `TrashTab.tsx` and `GalleryCalendarView.tsx` from local `new IntersectionObserver` to `useIntersectionObserver` (extend its options for threshold/rootMargin/enabled), removing the now-unneeded `eslint-disable`; verify `cd webapp && npm run lint && npx tsc -b && npm test -- src/hooks src/components/gallery src/components/tabs`
- [x] 2.6 Assert the list-state requirement with Vitest: a test proving an empty gallery view and an empty OCR view render the same shared empty-state structure, and that initial load renders skeletons rather than a spinner; verify `cd webapp && npm test -- src/components/gallery/GalleryAllImagesView.test.tsx src/components/tabs/OcrTab.test.tsx`

## 3. One destructive-confirmation contract and one delete workflow

- [x] 3.1 Merge `BulkDeleteDialog.tsx` and `modals/DeleteFilesModal.tsx` into `webapp/src/components/delete/DeleteFilesDialog.tsx` preserving labels, the `idSuffix` checkbox id and the trash-not-configured hint; verify with a new test covering both entry points (`cd webapp && npm run lint && npx tsc -b && npm test -- src/components/delete src/components/tabs/DeduplicationTab.test.tsx`)
- [x] 3.2 Replace the inline dialog in `ExifTab.tsx` with `DeleteConfirmDialog` and the inline permanent-delete dialog in `GalleryTab.tsx` with `ConfirmDialog`; verify `cd webapp && npm run lint && npx tsc -b && npm test -- src/components/tabs`
- [x] 3.3 Add `useDeleteFiles()` (`webapp/src/hooks/useDeleteFiles.ts`) owning selection, trash toggle, in-flight state, permanent confirmation and the `deleteFiles` call plus toasts; adopt it in `GalleryTab.tsx`, `SmartSearchTab.tsx`, `ExifTab.tsx` and `DeleteFilesDialog`; verify `cd webapp && npm run lint && npx tsc -b && npm test -- src/hooks/useDeleteFiles.test.ts src/components/tabs`
- [x] 3.4 Assert the destructive-confirmation requirement with Vitest: a test proving EXIF and gallery single-delete render the shared dialog contract, permanent delete shows the warning before removal, and both actions are disabled while in flight; verify `cd webapp && npm test -- src/components/tabs/ExifTab.test.tsx src/components/tabs/GalleryTab.test.tsx` (create the tests if absent)

## 4. Shared selection-action registration

- [x] 4.1 Add `useRegisteredSelectionActions.ts` with the `(count, { clear, del, move })` contract and a unit test, then adopt it in `GalleryAllImagesView.tsx` and `SmartSearchTab.tsx`; verify `cd webapp && npm run lint && npx tsc -b && npm test -- src/hooks/useRegisteredSelectionActions.test.tsx src/components/gallery/GalleryAllImagesView.test.tsx src/components/tabs/SmartSearchTab.test.tsx`

## 5. Shared request and URL helpers

- [x] 5.1 Collapse `webapp/src/api/client.ts` to one internal `request` helper with method-parameterised `apiGet/apiPost/apiPut/apiPatch/apiDelete/apiUpload` wrappers, preserving `ApiError`, abort and `translateNetworkError`; verify with a new `client.test.ts` covering status/body retention and network-error translation, plus `cd webapp && npm run lint && npx tsc -b && npm test -- src/api`
- [x] 5.2 Route `lib/download.ts#downloadImage` through `utils/buildImageUrl` and replace the local `GeoBounds` in `GalleryGeolocationView.tsx` with the export from `api/endpoints`; verify `cd webapp && npm run lint && npx tsc -b && npm test -- src/lib src/components/gallery/GalleryGeolocationView.test.tsx`
- [x] 5.3 Trim `lib/toast-utils.ts` to `showToastSuccess`/`showToastError` and confirm no remaining importers of the removed helpers; verify `cd webapp && npm run lint && npx tsc -b && npm test`

## 6. Dead code removal and renames

- [x] 6.1 Delete `webapp/src/components/settings/ProviderConfigForm.tsx` and `webapp/src/api/deepseek.ts`; verify `grep -rn "ProviderConfigForm\|api/deepseek" webapp/src` returns nothing and `cd webapp && npm run lint && npx tsc -b && npm test`
- [x] 6.2 Delete the `components/auth/AdminPanel.tsx` shim and import `@/components/auth/admin/AdminPanel` directly in `App.tsx`; verify `cd webapp && npm run lint && npx tsc -b && npm test -- src/components/auth`
- [x] 6.3 Rename `providers/GallerySelectionContext.tsx` to `GallerySelectionProvider.tsx` and `components/gallery/ExifFoldersView.tsx` to `ExifMissingImagesView.tsx`, updating every import; verify `cd webapp && npm run lint && npx tsc -b && npm test`
- [x] 6.4 Build gate for the whole change: `cd webapp && npm run build` succeeds and the bundle contains no reference to the deleted modules; record the command output in the apply report

## 7. Evidence execution and integration checks

- [x] 7.1 Register the eight scenario IDs (`design-system.list-state-shared`, `list-state-loading-skeleton`, `list-state-error-banner`, `section-grid-same-columns`, `section-grid-same-header`, `confirm-single-delete-shared`, `confirm-permanent-delete-shared`, `confirm-actions-disabled-in-flight`) in `.focused-spec/evidence.yaml` with their concrete Vitest test references; verify `npx --no-install focused-spec validate --scope design-system.list-state-shared` and the same validate for each registered scope
- [x] 7.2 Execute every registered scope with `npx --no-install focused-spec run --scope <scenario-id>` and record the pass output per scope in the apply report
- [x] 7.3 Run the mutation check for each new evidence entry (revert the behaviour hunk, observe the scope fail on its behavioural assertion, restore, observe pass) and record each fail → restore → pass triple
- [x] 7.4 Run the full webapp gate on the final tree (`cd webapp && npm run lint && npx tsc -b && npm test && npm run build`) and record the result; confirm `git diff --stat origin/main...HEAD` touches only webapp sources, tests and `openspec/changes/webapp-ui-dedup/**`
- [x] 7.5 Confirm the preserved test hooks: `grep -rn "data-slot=\"gallery-tile\"\|data-testid=\"lightbox-close\"" webapp/src` still matches the same components as before the change; record the diff of these hooks as unchanged (e2e specs depend on them; `npm run test:e2e` is SKIP without `E2E_LOGIN`/`E2E_PASSWORD`)

## Workflow follow-up

- Run the §7 validate stage on the final diff (`git diff origin/main...HEAD`) and record a PASS verdict before sync.
- [x] Sync the `design-system` delta into `openspec/specs/design-system/spec.md` with the `openspec-sync-specs` workflow, then run `openspec validate --specs`.
- Archive the change to `openspec/changes/archive/YYYY-MM-DD-webapp-ui-dedup/` after the artifacts, tasks and evidence are complete.
