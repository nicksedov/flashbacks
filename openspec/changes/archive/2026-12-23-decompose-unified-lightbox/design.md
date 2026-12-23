# Design

## Context

See proposal.md — Why. [`UnifiedLightbox.tsx`](webapp/src/components/gallery/UnifiedLightbox.tsx:1) (1165 lines) is the largest hand-written webapp file. The project already uses the "logic in hooks, presentation in components" pattern (`useOcrState`, `useTagsState`, `useImageFaces`, `useChatAgent`, `useImageMetadata`), and gallery subcomponents already live in `webapp/src/components/gallery/lightbox/`. Constraints: strict TypeScript (`verbatimModuleSyntax`, `noUnusedLocals`), i18n en/ru must stay in sync, and the lightbox's props API is consumed by multiple hosts (`GalleryView`, people tab, chat flow) so it cannot change.

## Goals / Non-Goals

**Goals:**
- Reduce `UnifiedLightbox.tsx` to a thin orchestrator (~350–400 lines) that wires hooks to panels.
- Each extracted unit has a single cohesive responsibility and can be unit-tested in isolation.
- Zero behavior changes: identical props, rendering, API calls, and i18n keys.

**Non-Goals:**
- No new hooks beyond the three named below; existing hooks stay untouched.
- No changes to `lightbox/` subcomponents (`ChatPanel`, `PeoplePanel`, `OcrResultPanel`, etc.).
- No performance work, no prop drilling reductions beyond what extraction naturally produces.

## Decisions

### D1: Extract logic into three hooks under `gallery/hooks/`

New files:
- `webapp/src/components/gallery/hooks/useLightboxPeopleCatalog.ts` — owns `selectedFaceId`, `catalog`, `suggestionCatalog`, `catalogBusy`, `nameConflict`, `renameTarget`, dialog-open flags; handlers `openFaceActions`, `closeFaceActions`, `openAssignPicker`, `handleAssignToPerson`, `handleDetachFace`, `handleCreateFromFace`, `handleRenamePerson`, `handleNameConflictMerge`, `handleNameConflictChangeName`, `handleNameConflictCancel`; the catalog-loading effect on `activeMode === "people"`. Inputs: `{ imagePath, activeMode, selectedFace, people, refreshFaces, onPeopleChanged, t }`. Rationale: largest cohesive block (~350 lines) with its own API surface (`fetchPeople`, `assignFaceToPerson`, `createPerson`, `renamePerson`, `mergePeople`, `fetchPersonSuggestions`).
- `webapp/src/components/gallery/hooks/useEnhancement.ts` — owns `standardImageVersion`, `enhancedPath`, `isReplacing`, `isSavingCopy`, `isRejecting`, the `processedEnhanceRef` dedupe ref, the effect scanning `messages` for `enhance_image_quality` tool calls, and `handleReplaceEnhancement` / `handleSaveCopyEnhancement` / `handleRejectEnhancement`. Inputs: `{ imagePath, messages }`.
- `webapp/src/components/gallery/hooks/useChatImagePreview.ts` — owns `preview` state, `isPreviewing`, `handlePreviewImage`, `handleReturnToOriginal`, `handlePreviewImageError` (with `fetchThumbnail` fallback). Inputs: `{ imagePath }`.

Alternative considered: a single `useLightboxState` mega-hook — rejected, it would recreate the same monolith problem inside one file.

### D2: Extract EXIF presentation into `gallery/lightbox/MetadataPanel.tsx`

Move `ExifPanelContent`, `MetadataContent`, `MetadataSection`, `MetadataSkeleton`, and `buildFields` verbatim. `MetadataPanel.tsx` exports `ExifPanelContent` (the only thing `UnifiedLightbox` uses); the rest stay module-private. This file has no lightbox-specific state — pure props in, JSX out — so it moves without logic risk.

Alternative considered: leaving the EXIF block inline — rejected, it is ~240 lines of unrelated presentational code and the main source of file size.

### D2b: Extract the image stage into `lightbox/LightboxImageStage.tsx` (scope extension, approved)

The orchestrator's JSX is dominated by the left image panel: four mutually exclusive branches (people overlay, OCR overlay, chat preview with the return-to-original floating panel, enhancement compare slider, default stage). These are presentational: they consume URLs, dimensions, and callbacks that the orchestrator already has. Move them into `LightboxImageStage` with an explicit props interface (`activeMode`, `imageUrl`, `displayedImageUrl`, `standardImageLoaded`, `onImageLoad`, `onPreviewImageError`, preview handlers, enhancement handlers/state, navigation props, and the people/ocr panel inputs). Rationale: brings the orchestrator to ~450 lines and isolates stage rendering from orchestration. Alternative considered: leaving the branches inline — rejected, they are ~120 lines of pure JSX that dominate the file.

### D3: Keep per-image reset semantics in the orchestrator

The "reset per-image state during render" block (prevImagePath/prevInitialMode pattern) stays in `UnifiedLightbox` because it resets state owned by both the orchestrator and the hooks. Hooks expose a `reset()` (or accept reset via the existing per-image effect inputs) so the orchestrator remains the single place that knows about image changes. This preserves the current render-phase reset behavior exactly.

### D4: File placement follows existing conventions

Hooks go in `webapp/src/components/gallery/hooks/` (gallery-specific, not global `src/hooks/`) because they are only used by the lightbox. `MetadataPanel.tsx` goes in `webapp/src/components/gallery/lightbox/` alongside its siblings. `import type` is used for all type-only imports; `ChatMessage`/`Conversation` inline `import("@/types")` annotations in the `ChatPanelContent` wrapper are converted to top-level `import type` statements.

## Risks / Trade-offs

- [Behavior drift during extraction] → Keep extraction mechanical (move code verbatim, rename only where required); verify with `npm run lint && npx tsc -b` and existing Vitest suites; no new tests required since behavior is unchanged, but hooks are written to be testable.
- [Hook boundary cuts through shared state (e.g. `selectedFace` derived from `faces`)] → Hooks receive derived values as inputs rather than fetching them; ownership stays with the existing `useImageFaces` hook.
- [More files to navigate] → Mitigated by consistent naming and the existing `lightbox/` directory convention.

## Migration Plan

Single in-place refactor, no deployment concerns beyond the normal frontend build. Rollback = revert the commit.