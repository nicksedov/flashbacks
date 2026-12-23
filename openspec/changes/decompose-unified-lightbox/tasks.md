# Tasks

## 1. Extract hooks

- [x] 1.1 Create `webapp/src/components/gallery/hooks/useChatImagePreview.ts` with preview state, `isPreviewing`, `handlePreviewImage`, `handleReturnToOriginal`, `handlePreviewImageError` (thumbnail fallback); verify with `npx tsc -b` in `webapp/`
- [x] 1.2 Create `webapp/src/components/gallery/hooks/useEnhancement.ts` with enhancement state, cache-busting version, tool-call dedupe effect, replace/save-copy/reject handlers; verify with `npx tsc -b`
- [x] 1.3 Create `webapp/src/components/gallery/hooks/useLightboxPeopleCatalog.ts` with catalog/dialog state and all people handlers (assign, detach, create, rename, merge, conflict handling) plus the people-mode catalog-loading effect; verify with `npx tsc -b`

## 2. Extract EXIF panel

- [x] 2.1 Create `webapp/src/components/gallery/lightbox/MetadataPanel.tsx` containing `ExifPanelContent` (exported) plus module-private `MetadataContent`, `MetadataSection`, `MetadataSkeleton`, `buildFields`; verify with `npx tsc -b`

## 3. Rewrite orchestrator

- [x] 3.1 Rewrite `UnifiedLightbox.tsx` to consume the three hooks and `MetadataPanel`, keeping the per-image render-phase reset in the orchestrator and preserving the props API and rendering exactly; verify `UnifiedLightbox.tsx` is ≤ ~450 lines
- [x] 3.3 Extract the image-stage rendering (four branches: people/ocr overlay panels, chat preview with return-to-original, enhancement compare slider, default stage) into `lightbox/LightboxImageStage.tsx`; verify `UnifiedLightbox.tsx` is ≤ ~450 lines and `npx tsc -b` passes
- [x] 3.2 Run `npm run lint && npx tsc -b` in `webapp/` and fix all errors (`noUnusedLocals`/`noUnusedParameters`, `import type` for type-only imports)

## 4. Integration verification

- [x] 4.1 Run `npm test` (Vitest) in `webapp/` and confirm existing tests pass with no behavior changes
- [ ] 4.2 Manually verify the lightbox in the dev app (open image, switch tabs, people actions, chat preview, EXIF panel) to confirm behavior is unchanged

## Workflow follow-up

- Archive the change after the project's review requirements are satisfied.
- Verify the archived result.