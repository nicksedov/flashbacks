# Tasks

## 1. i18n

- [x] 1.1 Add `chat.return_to_original` ("Back to original" / "Вернуться к исходному") and `chat.previewing_hint` ("Viewing a search result. The chat still refers to the original image." / "Показан результат поиска. Чат по-прежнему относится к исходному изображению.") to `webapp/src/i18n/translations.en.ts` and `webapp/src/i18n/translations.ru.ts`; verify `cd webapp && npm test -- src/i18n/translations.test.ts` passes with both locales in sync

## 2. ChatPanel preview controls

- [x] 2.1 Thread `onPreviewImage` from `ChatPanel` through `MessageBubble` to `ImageThumbnails` and render each of the up-to-eight result tiles as the shared `Button` primitive (`variant="ghost"`, `size="icon"`, `p-0 w-14 h-14 rounded overflow-hidden border border-border/50 bg-muted/30`), `title` = file name, `data-slot="chat-result-thumbnail"`, accessible name from the thumbnail `alt`; keep the `+N` overflow chip non-interactive; create `webapp/src/components/gallery/lightbox/ChatPanel.test.tsx` (stub `Element.prototype.scrollIntoView`, mock `@/i18n` like `UnifiedLightbox.test.tsx`); verify `cd webapp && npm run lint && npx tsc -b` and the test `ChatPanel > activating a result thumbnail calls onPreviewImage with its path` passes
- [x] 2.2 Add optional `isPreviewing`, `onPreviewImage`, `onReturnToOriginal` props to `ChatPanel`; render the banner between the header and the message list with the hint (`t("chat.previewing_hint")`) and the return control (`t("chat.return_to_original")` label as `hidden md:inline`, always-present `aria-label`, `min-h-11 min-w-11` touch target below `md`, `data-slot="chat-return-original"`); disable the composer textarea, send/stop buttons and suggestion chips while `isPreviewing`; give the message list container `tabIndex={-1}` and focus it after calling `onReturnToOriginal()`; verify `ChatPanel.test.tsx` cases `shows the return control while a result is previewed`, `shows no return control while the original image is displayed`, `activating the return control removes it`, `disables the composer and suggestion chips while a result is previewed`, `shows the preview hint while a result is previewed` pass, plus `npm run lint && npx tsc -b`

## 3. UnifiedLightbox preview state

- [x] 3.1 Add `previewedPath` state and `isPreviewing = previewedPath !== null && previewedPath !== imagePath`; ignore a thumbnail path equal to `imagePath`; clear `previewedPath` in the render-phase reset block and explicitly in `handleClose`; collapse the detail panel (`setPanelOpen(false)`) when a preview opens; thread the three props through `ChatPanelContent`; add `fetchThumbnail` to the `@/api/endpoints` mock in `webapp/src/components/gallery/UnifiedLightbox.test.tsx` so rendered tiles resolve; verify `UnifiedLightbox.test.tsx` cases in the new `UnifiedLightbox chat result preview` describe block — `activating a result thumbnail shows its image in the stage`, `activating the original image's own thumbnail shows no return control`, `the return control restores the original image`, `returning moves focus into the message list`, `opening a result image does not invoke host navigation`, `opening a result image keeps the conversation messages rendered`, `changing the host image discards the preview`, `reopening the lightbox after closing during a preview shows the original image` — pass, plus `npm run lint && npx tsc -b`
- [x] 3.2 Resolve `displayedImageUrl` only for the default stage (`isPreviewing ? buildImageUrl(previewedPath, "/api/image") : standardImageUrl`, without the `standardImageVersion` cache param), keep `standardImageUrl` bound to `imagePath` for `ImageCompareSlider` and `PeopleImagePanel`, reset `standardImageLoaded` when the displayed path changes, and discard the preview from the stage `<img>` `onError`; render the preview branch ahead of the `enhancedPath` comparison branch while leaving `enhancedPath` state untouched; hide `LightboxNavigation` and return early in the arrow-key effect while `isPreviewing`; verify `UnifiedLightbox.test.tsx` cases `a failing preview image falls back to the original image`, `hides the host chevrons while a result is previewed`, `arrow keys do not navigate the host while a result is previewed`, `a result image replaces a pending enhancement comparison`, `returning from a preview restores the pending enhancement comparison` pass, plus `npm run lint && npx tsc -b`

## 4. Evidence

- [x] 4.1 Add `ai-chat-image-navigation.*` evidence entries (all 18 IDs, scope `current`) to `.focused-spec/evidence.yaml` using the `vitest::…` selectors recorded in `design.md` § Evidence plan; verify `node_modules/.bin/focused-spec validate --scope current --strict` reports no missing evidence for the change's spec (pre-existing unbound markers in other specs are out of scope)
- [x] 4.2 Run `node_modules/.bin/focused-spec run --scope current` and observe `PASS` for every `ai-chat-image-navigation.*` entry; for each new entry run the mutation check (revert the protected behavior hunk, observe a failure on the behavioral assertion, restore, observe `PASS`) and record the fail → restore → pass pairs

## 5. Integration checks

- [x] 5.1 Run `cd webapp && npm run lint && npx tsc -b && npm test && npm run build` and confirm every command passes
- [x] 5.2 Run `npm run test:e2e` for the gallery/lightbox flow or record the explicit SKIP reason when `E2E_LOGIN`/`E2E_PASSWORD` are absent; no new e2e test is required (the new `data-slot` hooks exist if one is added later). SKIP: `E2E_LOGIN`/`E2E_PASSWORD` are not set in this environment, so the Playwright suite skips with its explicit "requires E2E_LOGIN/E2E_PASSWORD" reason; the gallery/lightbox behavior is covered by the `UnifiedLightbox chat result preview` unit tests and the new `data-slot` hooks (`chat-result-thumbnail`, `chat-return-original`) are in place for a future e2e test.

## 6. Full-size preview load-failure fallback

- [x] 6.1 Keep the preview open when the full-size `/api/image` request fails by showing the result's cached thumbnail (`fetchThumbnail`), preserving the hint and return control; discard the preview only when the thumbnail is unavailable or fails. Update `UnifiedLightbox.test.tsx`, the spec delta requirement/scenarios (`ai-chat-image-navigation.preview-falls-back-to-thumbnail`, revised `ai-chat-image-navigation.preview-discarded-on-load-error`), design D1/D2/risks, and `.focused-spec/evidence.yaml` to match.

## 7. Search results exclude the conversation image

- [x] 7.1 Exclude the conversation's own image from semantic-search results: the agent binds `conv.ImagePath` to the `ToolProvider` before each tool round (`SetCurrentImagePath`), `FlashbacksMCPServer` stores it under a mutex, and `querySemanticSearch` drops that path while over-fetching one row so the limit is kept. Add Go unit tests (`agent_test.go` binding assertion, `server_test.go` path binding), update the spec delta (`ai-chat-image-navigation.search-excludes-conversation-image`), design evidence plan/migration, `docs/mcp-contracts/core-mcp-tools.yaml`, and `.focused-spec/evidence.yaml`; run `go test ./internal/application/... ./internal/infrastructure/mcpserver/... -count=1`, `go vet ./...`, `go build ./...`.

## 8. Result overflow expansion (follow-up)

- [x] 8.1 Make the `+N` overflow chip in `ImageThumbnails` a clickable
  expand/collapse control: local `expanded` state, collapsed view shows the
  first eight tiles plus a `+N` chip (`data-slot="chat-result-more"`, shared
  `Button` primitive, `aria-label` from `chat.show_more_results`), expanded
  view renders every result tile and shows a `ChevronUp` collapse button
  (`aria-label` from `chat.show_less_results`). Add `chat.show_more_results`
  / `chat.show_less_results` to both locales; verify
  `cd webapp && npm run lint && npx tsc -b && npm test` pass
- [x] 8.2 Extend `ChatPanel.test.tsx` with a `ChatPanel result overflow
  expansion` describe block: the eight-tile cap with the `+N` chip, expansion
  reveals the remaining result thumbnails inline, expanded tiles preview via
  `onPreviewImage`, and the expanded control collapses back to eight

## Workflow follow-up

- Run the SDD validate stage (diff audit per docs/agent/sdd-workflow.md §7).
- Sync delta specs into main specs and archive the change.
