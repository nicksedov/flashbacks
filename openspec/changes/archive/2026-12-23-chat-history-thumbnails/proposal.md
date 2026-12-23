# Proposal

## Why

When a conversation is reloaded from history after closing and reopening the
lightbox, assistant messages that invoked tools render as empty bubbles and the
inline result thumbnails are missing. The server stores tool invocations and
their results as separate messages (`role: "assistant"` with a tool-call list
plus `role: "tool"` result messages), and the history endpoint never merges
them into the merged `toolCalls[].result` shape the streaming path builds —
so a reloaded message has no result data to render (thumbnails) and its empty
content still produces a visible bubble. This makes every reloaded conversation
with tool calls look broken, including the result thumbnails the user opened
earlier.

## What Changes

- Merge tool results into assistant tool-call entries when serving
  conversation history: `GET /api/chat/conversations/:id/messages` pairs each
  `role: "tool"` message with the assistant message that requested the call
  (by tool-call id / order) and returns the merged `toolCalls[]` shape, the
  same shape the streaming path builds on the client. Tool-result messages
  remain stored as-is for the LLM context; only the DTO rendering changes.
- Do not render an empty assistant bubble: an assistant message with no text
  content and no renderable tool-call entries is not shown (streaming
  "thinking" indicator unaffected).
- Render result thumbnails for every referenced file whose thumbnail can be
  resolved (cached thumbnail is enough); files that no longer exist and have
  no cached thumbnail are omitted from the thumbnail row.
- API response of `GET /api/chat/conversations/:id/messages` changes shape for
  assistant tool-call messages (`toolCalls[].result` now populated, tool
  messages folded into the assistant message); the OpenAPI contract
  `docs/api-contracts/core.yaml` is updated and `make generate-types` re-run.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `ai-chat-image-navigation`: a reloaded conversation renders the same tool
  summaries and result thumbnails as the live streaming session; assistant
  messages without renderable content are not shown; thumbnails are rendered
  for every result file that still resolves to a thumbnail.

## Impact

- Backend: `backend/core/internal/interfaces/handler/handlers_chat.go`
  (history merge logic), `backend/core/internal/interfaces/dto/chat.go`
  (DTO documentation only; field names unchanged).
- Contract: `docs/api-contracts/core.yaml` — messages endpoint response
  description; regenerate `webapp/src/types/api.ts` via `make generate-types`.
- Webapp: `webapp/src/components/gallery/lightbox/ChatPanel.tsx`
  (`MessageBubble`/`ToolCallItem`/`ImageThumbnails` rendering guards,
  thumbnail presence check); `webapp/src/types/index.ts` unchanged
  (field names already match).
- Tests: Go handler/agent tests for the merge; Vitest for `ChatPanel`
  rendering and `useChatAgent` reload path.