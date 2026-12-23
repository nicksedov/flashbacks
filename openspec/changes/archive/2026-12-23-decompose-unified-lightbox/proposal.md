# Proposal

## Why

[`UnifiedLightbox.tsx`](webapp/src/components/gallery/UnifiedLightbox.tsx:1) is the largest hand-written file in the webapp (1165 lines) and concentrates five unrelated responsibilities: lightbox orchestration, people catalog management, AI image enhancement, chat search preview, and EXIF metadata display. This makes the component hard to read, review, and test; any change in one concern (e.g. enhancement approval flow) requires navigating a file dominated by others.

## What Changes

- Extract the people catalog logic (face selection, assign/create/rename/merge handlers, name-conflict state) into a new hook `useLightboxPeopleCatalog`.
- Extract the image enhancement logic (enhanced-path state, cache-busting version, replace/save-copy/reject actions, tool-call dedupe ref) into a new hook `useEnhancement`.
- Extract the chat search preview logic (preview state with thumbnail fallback) into a new hook `useChatImagePreview`.
- Extract the EXIF panel presentational components (`ExifPanelContent`, `MetadataContent`, `MetadataSection`, `MetadataSkeleton`, `buildFields`) into a new file `lightbox/MetadataPanel.tsx`.
- Rewrite `UnifiedLightbox.tsx` as a thin orchestrator that composes the extracted hooks and panels.
- No external behavior changes: same props API, same rendering, same i18n keys, same API calls.

## Capabilities

### New Capabilities

- None: this is a pure internal refactor. The lightbox's externally observable behavior (UI, i18n keys, API interactions) is unchanged, so no spec-level behavior changes.

### Modified Capabilities

- None.

## Non-goals

- No changes to the lightbox props API or public exports.
- No changes to hooks that already exist (`useOcrState`, `useTagsState`, `useImageFaces`, `useChatAgent`, `useImageMetadata`, etc.).
- No UI/UX changes, no new features, no performance optimizations.
- No changes to `webapp/src/types/api.ts` (generated) or other files outside the gallery lightbox scope.
- No OpenAPI/MCP contract changes.

## Impact

- Affected code: `webapp/src/components/gallery/UnifiedLightbox.tsx` (rewritten), new files under `webapp/src/components/gallery/hooks/` and `webapp/src/components/gallery/lightbox/MetadataPanel.tsx`.
- No API, dependency, or contract changes.
- Verification: `npm run lint && npx tsc -b` plus existing webapp tests must pass.