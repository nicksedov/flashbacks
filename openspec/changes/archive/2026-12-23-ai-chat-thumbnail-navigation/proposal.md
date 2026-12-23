# Proposal

## Why

In the unified lightbox's AI assistant, search results (e.g. "Find similar images"
via `semantic_search`) are rendered as non-interactive thumbnails inside the chat
bubble. The user cannot inspect a result without leaving the conversation and
re-opening the lightbox on a different photo, which breaks the dialog flow and
loses context about which image the result refers to.

## What Changes

- Chat-result thumbnails (`ImageThumbnails` in `ChatPanel`) become interactive
  controls rendered with the shared `Button` primitive: activating one previews
  that image in the lightbox's left image stage.
- While a result image is previewed, the chat panel shows a hint plus a
  clickable "back to original image" control; activating it restores the
  conversation's original image, removes the control, and moves keyboard focus
  into the message list.
- The chat stays bound to the original image: while a result is previewed the
  composer and suggestion chips are disabled, so no message is sent about the
  image the user is looking at.
- Host image navigation is suspended while a result is previewed (chevrons
  hidden, arrow keys ignored); a preview takes precedence over a pending
  enhancement comparison and is discarded when the host image changes, the
  lightbox closes, or the preview image fails to load.
- On mobile, activating a thumbnail collapses the detail panel so the result
  is visible; the return control stays in the chat panel.
- The "+N" overflow chip after the eight result thumbnails becomes a
  clickable control: activating it reveals the remaining result thumbnails
  inline, and the expanded view offers a collapse control that returns to the
  first eight tiles.
- New user-facing strings are added to both `en` and `ru` locales: labels for
  the return control, the preview hint, and the overflow expand/collapse
  control.

No API changes: the image paths are already present in the tool-call results
that `ChatPanel` parses.

## Capabilities

### New Capabilities

- `ai-chat-image-navigation`: Activating an assistant-result thumbnail in the
  lightbox chat previews that image in the lightbox image stage, the chat
  offers a return path to the conversation's original image, and the preview
  stays local to the lightbox session without changing the host's selection,
  host navigation, or the conversation history.

### Modified Capabilities

<!-- None: no existing spec's requirements change. The AI-chat image thumbnails
     are currently unspecified behavior; design-system rules for interactive
     controls are followed as-is. -->

## Impact

- `webapp/src/components/gallery/lightbox/ChatPanel.tsx` — interactive
  thumbnail tiles (shared `Button` primitive), preview banner (hint + return
  control), disabled composer and suggestions while previewing, message-list
  focus target, new optional props.
- `webapp/src/components/gallery/lightbox/ChatPanel.test.tsx` — new unit test
  file for the thumbnail activation, banner, disabled composer and focus.
- `webapp/src/components/gallery/UnifiedLightbox.tsx` — local preview state
  (`previewedPath`), reset on host image change and on close, load-error
  fallback, preview-vs-comparison precedence, suspended host navigation,
  mobile panel collapse, wiring to `ChatPanel`.
- `webapp/src/components/gallery/UnifiedLightbox.test.tsx` — new preview
  describe block plus `fetchThumbnail` in the endpoints mock.
- `webapp/src/i18n/translations.en.ts` / `translations.ru.ts` — new label
  pairs (both locales together): the return control, the preview hint, and the
  overflow expand/collapse labels.
- `.focused-spec/evidence.yaml` — 18 new evidence entries for the
  `ai-chat-image-navigation.*` focused-spec IDs (implementation phase).
- No backend, OpenAPI, or MCP contract changes; no `make generate-types` needed.

## Non-goals

- No changes to how search tools produce results on the backend, to
  `extractImagePaths`, or to the eight-tile initial display cap.
- No persistence of the viewed image across lightbox close/open, host image
  changes, or conversation switches; the preview is discarded on host image
  change, lightbox close, or a preview image load error.
- No keyboard navigation order changes for the host gallery: arrow keys keep
  following the host view's `imagePaths` and are suppressed only while a result
  is previewed.
- No floating return control on the image stage; the control stays in the chat
  panel (on mobile the sheet is reopened to reach it).
- No changes to other lightbox tabs (OCR, People, Tags, EXIF) or their data
  hooks, which stay bound to the original image.
