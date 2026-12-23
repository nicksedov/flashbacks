# Design

## Context

See [proposal.md](proposal.md) — Why. The storage model keeps three message
rows per tool round-trip: an assistant row with `ToolCallsJSON`
(`[{id,name,arguments}]`, no results), one `role: "tool"` row per executed
call (content = result, `ToolCallID` = call id), and finally an assistant row
with the text answer. The streaming client merges name+result into one
assistant message; `GET /api/chat/conversations/:id/messages` returns the raw
rows, so a reloaded conversation has no merged `toolCalls[].result` data
(`webapp/src/hooks/useChatAgent.ts` documents this in its `done` handler).

Constraints:
- Storage and the LLM context path (`MessagesToChatMessages`) must stay
  unchanged — only the history DTO rendering changes.
- The webapp `ChatMessage`/`ChatToolCallInfo` types (`webapp/src/types/index.ts`)
  already match the DTO field names; the fix must keep them stable.
- `LazyThumbnail` fetches `/api/thumbnail` and leaves the tile blank on
  error; there is currently no per-tile success/failure signal.

## Goals / Non-Goals

Goals:
- History reload produces the same rendered output as the live session
  (tool summaries + result thumbnails), with no empty assistant bubbles.
- Thumbnails render for every result file that still resolves to a thumbnail;
  unresolvable files are omitted, not shown as empty tiles.

Non-Goals:
- No change to message storage, summarization, or the LLM context path.
- No change to the streaming SSE path or its client-side merge.
- No new API endpoints; the messages endpoint keeps its shape and field names.
- No bulk "does file X exist" endpoint; resolution piggybacks on the existing
  `/api/thumbnail` JSON endpoint.

## Decisions

1. **Merge in the handler, not in a new endpoint.** `handleGetMessages`
   (`backend/core/internal/interfaces/handler/handlers_chat.go`) walks the
   chronologically ordered messages once: for an assistant message with
   `ToolCallsJSON`, it collects the following `role: "tool"` rows (matched by
   `ToolCallID` == tool-call `id`, falling back to position) and populates
   `ToolCallInfo.Result`; the tool rows are then omitted from the DTO list.
   Unmatched tool rows are still returned as-is so no stored data is hidden.
   Alternative considered: merge client-side in `loadConversation` — rejected,
   the same pairing logic would have to be duplicated in TS and would keep the
   API contract lying about what history contains.

2. **DTO shape stays `toolCalls[].result`.** `dto.ToolCallInfo` already has
   `Result string`; the handler currently unmarshals `ToolCallsJSON` (which
   lacks `result`) directly into it, yielding empty results. The merge fills
   that field. No TS type change, no `make generate-types` shape change —
   only the OpenAPI description of the messages response is updated.

3. **Empty-bubble guard in `MessageBubble`.** An assistant message renders no
   bubble when `content` is empty, it has no tool call with a non-empty
   result, and it is not the live streaming placeholder (`isStreaming` with
   empty content keeps the existing "thinking" indicator). Tool entries with
   empty results render no `ToolCallItem` row.

4. **Thumbnail resolution through `LazyThumbnail` state.** `LazyThumbnail`
   gains an optional `onLoadChange(path, ok)` callback (or equivalent
   success/failure event) so `ImageThumbnails` can drop tiles whose thumbnail
   cannot be resolved. The existing `/api/thumbnail` endpoint already serves
   from cache when the source file is gone, satisfying "not deleted since"
   without a new endpoint. The thumbnail row keeps its eight-tile cap and
   +N overflow behavior; dropped tiles do not count toward the cap.

5. **Evidence binding.** Vitest covers `ChatPanel` rendering (empty bubble
   suppressed, thumbnails after merge, unresolvable tile dropped) and a Go
   handler test covers the history merge. `focused-spec` scopes bind to these
   tests via the vitest runner.

## Risks / Trade-offs

- [Tool rows matched by ID fail if `ToolCallsJSON` predates the `id` field]
  → Fall back to positional pairing of consecutive tool rows; unmatched tool
  rows are returned untouched, never dropped.
- [Dropping unresolvable tiles hides transient fetch failures (offline)]
  → The thumbnail request failure path in `LazyThumbnail` only fires on a
  resolved HTTP error, not on network blips of already-visible tiles; tiles
  start as loading placeholders and are dropped only after an explicit
  resolution failure.
- [Older conversations stored before this change also benefit; no migration]
  → None needed; the merge reads whatever is stored.

## Migration Plan

Single deploy of `core` + webapp; the endpoint response is a superset of the
current one (populated `toolCalls[].result`, folded tool rows). Rollback is a
revert: the client tolerates empty results as it does today.