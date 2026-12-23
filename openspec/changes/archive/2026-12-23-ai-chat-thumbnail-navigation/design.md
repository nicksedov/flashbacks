# Design

## Context

See [`proposal.md`](proposal.md) — Why. The unified lightbox
([`UnifiedLightbox.tsx`](../../../webapp/src/components/gallery/UnifiedLightbox.tsx))
owns one `imagePath` prop supplied by the host view (Gallery, SmartSearch, OCR,
EXIF, People tabs). Its right panel hosts the AI chat
([`ChatPanel.tsx`](../../../webapp/src/components/gallery/lightbox/ChatPanel.tsx)),
which renders search results returned by assistant tool calls
(`search_*`, `semantic_search`) via `extractImagePaths` → `ImageThumbnails` →
`LazyThumbnail`, initially capped at eight tiles plus a "+N" chip (which the
overflow-expansion decision D9 makes interactive).

Because `imagePath` is controlled by the host view, navigating the host (e.g.
calling the host's state setter) would hit the render-phase reset block in
`UnifiedLightbox`, which clears conversation state, and would break the
arrow-key/host order contract. AI conversations in `useChatAgent` are keyed to
`imagePath`, and the EXIF/OCR/People/Tags tabs and their hooks read it too.

The requirements are defined in
[`specs/ai-chat-image-navigation/spec.md`](specs/ai-chat-image-navigation/spec.md).

## Goals / Non-Goals

**Goals:**

- Result thumbnail tiles are keyboard-accessible controls that swap the image
  stage without touching host state or chat/conversation state.
- One ephemeral "previewed result image" state inside `UnifiedLightbox`, with a
  return control and a hint in the chat panel.
- Reset semantics consistent with the existing per-image reset block.
- Preview behavior fully specified for edge cases: the original image's own
  thumbnail, a pending enhancement comparison, host navigation, load failure,
  lightbox close, and the mobile detail panel.

**Non-Goals:**

- No change to `LazyThumbnail`'s loading/fetching behavior.
- No change to `useChatAgent`, `extractImagePaths`, the eight-tile display cap,
  or any API endpoint.
- No host-view navigation-order changes; host navigation is only suppressed
  while a preview is displayed.
- No floating control on the image stage (the chat panel owns the return
  control; see D8).
- No changes to the EXIF/OCR/People/Tags panels or their data hooks.

## Decisions

### D1: Local overlay state in `UnifiedLightbox`, not host navigation

`UnifiedLightbox` gets one piece of state:

```ts
const [preview, setPreview] = useState<{ path: string; fallbackUrl?: string } | null>(null)
const previewedPath = preview?.path ?? null
const isPreviewing = previewedPath !== null && previewedPath !== imagePath
```

- `standardImageUrl` stays bound to `imagePath`. It feeds the enhancement
  compare slider (`originalUrl`) and `PeopleImagePanel`, so routing it through
  the preview would compare the previewed image against the enhanced original
  and show it beside the original's faces.
- A separate `displayedImageUrl` is used only by the default image stage:
  `isPreviewing ? preview?.fallbackUrl ?? buildImageUrl(previewedPath, "/api/image") : standardImageUrl`.
  No `cacheParam` (`standardImageVersion`) is added to the preview URL — that
  version counter belongs to the original image.
- Render precedence in the left panel: preview (default stage) → pending
  enhancement comparison (`enhancedPath`) → default stage. A preview takes
  precedence over the comparison, and the `enhancedPath` state is left
  untouched so returning restores the comparison.
- Why not host navigation: the host's `imagePaths` order and prev/next contract
  would misbehave, and the reset-on-`imagePath`-change block would reset the
  chat (violating "history preserved"). Alternative rejected.

### D2: Reset semantics

`previewedPath` is cleared in:

- the existing render-phase reset block that runs when `imagePath` or
  `initialMode` changes — which also resets `standardImageLoaded`, so the next
  displayed image shows the loading spinner;
- `handleClose`, explicitly, so closing does not depend on the host passing
  `imagePath = null` back;
- an `onError` handler on the stage `<img>` when the displayed path is the
  preview: it first requests the result's cached thumbnail (`fetchThumbnail`)
  and keeps the preview open with that thumbnail, so a stale search result
  whose file was deleted still shows the selected image with the hint and
  return control. The preview is discarded only when no cached thumbnail can
  be shown either (or the fallback thumbnail itself fails to load).

Opening a second result thumbnail while one is already previewed replaces
`previewedPath` (latest wins); the return control always restores `imagePath`.
Activating a thumbnail whose path equals `imagePath` is ignored (no state
change), so the return control never appears for a no-op.

### D3: Thumbnail activation target uses the shared `Button` primitive

`ImageThumbnails` renders each of the initially-displayed tiles as the shared
`Button` primitive with `variant="ghost"`, `size="icon"` and the existing
`w-14 h-14` tile chrome (`p-0 rounded overflow-hidden border
border-border/50 bg-muted/30`).
A raw `<button>` with inline Tailwind classes is rejected by the design
system's "Single button primitive" requirement; the primitive also supplies
the `focus-visible` ring. `ThumbnailItem` / `LazyThumbnail` are unchanged. The
button takes its accessible name from the thumbnail's `alt` (the file name) and
exposes the same name as `title`. `data-slot="chat-result-thumbnail"` marks the
control.

`onPreviewImage` is threaded from `ChatPanel` through `MessageBubble` to
`ImageThumbnails` (each is a module-level component today).

### D4: Return control and hint banner in the chat panel

The chat panel renders a slim banner between the header and the scrolling
message list whenever `isPreviewing` is true. It contains:

- the hint `t("chat.previewing_hint")` (muted, small);
- the return control: `Button variant="ghost" size="sm"` with a left-arrow
  icon, `aria-label={t("chat.return_to_original")}` always present, and the
  label text rendered as `hidden md:inline` (design-system mobile rule: an
  icon with a text label collapses to the icon below `md`, keeping the
  accessible name). Below `md` it presents at least a 44×44 px touch target
  (`min-h-11 min-w-11`). `data-slot="chat-return-original"`.

The banner sits outside the scrolling message list so it remains reachable
when the messages are scrolled. Because activating the control removes it, the
message list container gets `tabIndex={-1}` and receives focus right after
`onReturnToOriginal()` (the existing `messagesContainerRef`), so focus is not
dropped to `body`.

i18n keys (en + ru together): `chat.return_to_original` ("Back to original" /
"Вернуться к исходному"), `chat.previewing_hint` ("Viewing a search result.
The chat still refers to the original image." / "Показан результат поиска.
Чат по-прежнему относится к исходному изображению."), and the D9 overflow
labels `chat.show_more_results` / `chat.show_less_results`.

### D5: Chat stays bound to the original image

`useChatAgent(imagePath)` and the conversation load/create effects are not
touched: conversations, messages, and tool calls always belong to
`imagePath`. To avoid the user asking about the previewed image while the
back end answers about the original one, the composer (`textarea`, send/stop
buttons) and the suggestion chips are disabled while `isPreviewing` is true,
and the D4 hint states the binding explicitly.

### D6: Host navigation suspended while previewing

While `isPreviewing` is true the default stage does not render
`LightboxNavigation` (the chevrons), and the window `keydown` handler returns
early before matching `ArrowLeft`/`ArrowRight`. The host's own UI can still
change `imagePath` (for example navigating in the gallery grid); that change
hits the reset block and discards the preview (D2).

### D7: Mobile detail panel collapses after a thumbnail activation

Activating a result thumbnail calls `setPanelOpen(false)` in the thumbnails'
handler. `panelOpen` only affects viewports below `md` (`MobileDetailPanel`
stays `md:flex` at `md` and above), so the result image is immediately visible
at full size instead of hidden behind the 80dvh bottom sheet. The return
control and hint stay in the chat panel: on mobile the user reopens the sheet
with the existing details toggle to reach them. A floating stage control was
rejected — it would collide with the mobile panel toggle (top-left) and the
close button (top-right) and duplicate the chat entry point.

### D8: Component props

`ChatPanel` gets three optional props:

```ts
isPreviewing?: boolean
onPreviewImage?: (path: string) => void
onReturnToOriginal?: () => void
```

They are threaded through `ChatPanelContent` in `UnifiedLightbox`. Optional
keeps `ChatPanel` renderable without the preview wiring (existing usages and
tests).

### D9: The "+N" overflow chip becomes an expand/collapse control

`ImageThumbnails` keeps local `expanded` state. The tile cap (`paths.slice(0,
8)`) applies only while collapsed; when `expanded` is true every path is
rendered and the overflow control becomes a `ChevronUp` collapse button. The
control is the shared `Button` primitive (`variant="ghost"`, `size="icon"`,
`data-slot="chat-result-more"`), keeping the same `w-14 h-14` tile chrome;
its `aria-label` is `chat.show_more_results` ("Show {{count}} more result
images" / "Показать ещё {{count}} изображений") while collapsed and
`chat.show_less_results` ("Show fewer results" / "Показать меньше") while
expanded.

Expanded tiles use the same tile markup as collapsed ones, so the D3
activation wiring applies uniformly — revealing more results does not change
what activating a tile does. The expansion is per-message (state lives inside
`ImageThumbnails`) and resets when the message list re-renders with a new
conversation. No lightbox state, host navigation, or API contract changes.

## Evidence plan

Runner `vitest` (configured in [`.focused-spec/config.yaml`](../../../.focused-spec/config.yaml)).
`ChatPanel.test.tsx` is a new file; it stubs `Element.prototype.scrollIntoView`
and mocks `@/i18n` the same way [`UnifiedLightbox.test.tsx`](../../../webapp/src/components/gallery/UnifiedLightbox.test.tsx)
does. `UnifiedLightbox.test.tsx` gains `fetchThumbnail` in its `@/api/endpoints`
mock because `LazyThumbnail` calls it for every rendered tile.

| focused-spec ID | intended selector |
|---|---|
| `ai-chat-image-navigation.thumbnail-opens-image` | `vitest::webapp/src/components/gallery/UnifiedLightbox.test.tsx::UnifiedLightbox chat result preview > activating a result thumbnail shows its image in the stage` |
| `ai-chat-image-navigation.return-control-appears` | `vitest::webapp/src/components/gallery/lightbox/ChatPanel.test.tsx::ChatPanel preview return control > shows the return control while a result is previewed` |
| `ai-chat-image-navigation.return-control-absent` | `vitest::webapp/src/components/gallery/lightbox/ChatPanel.test.tsx::ChatPanel preview return control > shows no return control while the original image is displayed` |
| `ai-chat-image-navigation.return-control-absent-for-original-thumbnail` | `vitest::webapp/src/components/gallery/UnifiedLightbox.test.tsx::UnifiedLightbox chat result preview > activating the original image's own thumbnail shows no return control` |
| `ai-chat-image-navigation.return-restores-original` | `vitest::webapp/src/components/gallery/UnifiedLightbox.test.tsx::UnifiedLightbox chat result preview > the return control restores the original image` |
| `ai-chat-image-navigation.return-control-removed` | `vitest::webapp/src/components/gallery/lightbox/ChatPanel.test.tsx::ChatPanel preview return control > activating the return control removes it` |
| `ai-chat-image-navigation.return-moves-focus` | `vitest::webapp/src/components/gallery/UnifiedLightbox.test.tsx::UnifiedLightbox chat result preview > returning moves focus into the message list` |
| `ai-chat-image-navigation.preview-disables-composer` | `vitest::webapp/src/components/gallery/lightbox/ChatPanel.test.tsx::ChatPanel preview return control > disables the composer and suggestion chips while a result is previewed` |
| `ai-chat-image-navigation.preview-shows-hint` | `vitest::webapp/src/components/gallery/lightbox/ChatPanel.test.tsx::ChatPanel preview return control > shows the preview hint while a result is previewed` |
| `ai-chat-image-navigation.host-selection-unchanged` | `vitest::webapp/src/components/gallery/UnifiedLightbox.test.tsx::UnifiedLightbox chat result preview > opening a result image does not invoke host navigation` |
| `ai-chat-image-navigation.conversation-preserved` | `vitest::webapp/src/components/gallery/UnifiedLightbox.test.tsx::UnifiedLightbox chat result preview > opening a result image keeps the conversation messages rendered` |
| `ai-chat-image-navigation.preview-discarded-on-image-change` | `vitest::webapp/src/components/gallery/UnifiedLightbox.test.tsx::UnifiedLightbox chat result preview > changing the host image discards the preview` |
| `ai-chat-image-navigation.preview-discarded-on-close` | `vitest::webapp/src/components/gallery/UnifiedLightbox.test.tsx::UnifiedLightbox chat result preview > reopening the lightbox after closing during a preview shows the original image` |
| `ai-chat-image-navigation.preview-discarded-on-load-error` | `vitest::webapp/src/components/gallery/UnifiedLightbox.test.tsx::UnifiedLightbox chat result preview > a failing preview image falls back to the original image` |
| `ai-chat-image-navigation.preview-hides-chevrons` | `vitest::webapp/src/components/gallery/UnifiedLightbox.test.tsx::UnifiedLightbox chat result preview > hides the host chevrons while a result is previewed` |
| `ai-chat-image-navigation.preview-ignores-arrow-keys` | `vitest::webapp/src/components/gallery/UnifiedLightbox.test.tsx::UnifiedLightbox chat result preview > arrow keys do not navigate the host while a result is previewed` |
| `ai-chat-image-navigation.preview-precedes-comparison` | `vitest::webapp/src/components/gallery/UnifiedLightbox.test.tsx::UnifiedLightbox chat result preview > a result image replaces a pending enhancement comparison` |
| `ai-chat-image-navigation.return-restores-comparison` | `vitest::webapp/src/components/gallery/UnifiedLightbox.test.tsx::UnifiedLightbox chat result preview > returning from a preview restores the pending enhancement comparison` |
| `ai-chat-image-navigation.search-excludes-conversation-image` | `go::./internal/application/agent::TestAgent_MultipleToolCalls` |
| `ai-chat-image-navigation.overflow-expands-results` | `vitest::webapp/src/components/gallery/lightbox/ChatPanel.test.tsx::ChatPanel result overflow expansion > reveals the remaining result thumbnails when the +N control is activated` |
| `ai-chat-image-navigation.overflow-collapses-results` | `vitest::webapp/src/components/gallery/lightbox/ChatPanel.test.tsx::ChatPanel result overflow expansion > collapses back to the first eight thumbnails when the expanded control is activated` |

The evidence entries live in [`.focused-spec/evidence.yaml`](../../../.focused-spec/evidence.yaml)
under scope `current`, and are written only in the implementation phase.

## Risks / Trade-offs

- [Risk] Previewed image and OCR/people panels both consume `imagePath` →
  Mitigation: `standardImageUrl` stays on `imagePath`, only the default stage
  uses `displayedImageUrl`, and hooks keyed to `imagePath` (OCR, faces, chat)
  are intentionally untouched, so no refetch storms.
- [Risk] Mobile user cannot see the result while the detail sheet is open →
  Mitigation: the sheet collapses on thumbnail activation (D7). Reaching the
  return control then takes one extra tap on the details toggle; accepted.
- [Risk] Stale search result path (file deleted or outside gallery folders) →
  `/api/image` answers 404/403; the stage `onError` keeps the preview open with
  the cached thumbnail (D2), preserving the hint and return control, and falls
  back to the original image only when no thumbnail is available.
- [Risk] User expects the chat to describe the previewed image → Mitigation:
  composer and suggestions are disabled and the banner hint states the
  conversation still refers to the original image (D5).
- [Trade-off] Only one result can be previewed at a time; there is no preview
  history. Accepted — the spec requires only return-to-original.
- [Trade-off] A pending enhancement comparison cannot be viewed while a result
  is previewed; returning restores it. Accepted (D1).

## Migration Plan

Frontend change plus a backend exclusion of the conversation image from
semantic-search results (the agent binds `conv.ImagePath` to the MCP server
before each tool round; `querySemanticSearch` drops that path and over-fetches
one row so the limit is kept). Deploy the webapp bundle and the core image;
rollback = redeploy the previous images. No data or contract migration.
