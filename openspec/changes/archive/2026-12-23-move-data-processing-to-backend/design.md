# Design

## Context

See proposal.md — Why. Four client-side processing hot spots move to the core
service. Current state:

- **Batch GPS**: `PUT /api/image-metadata/gps/batch` exists in core
  (`docs/api-contracts/core.yaml`, `batchUpdateGps`). The webapp
  (`webapp/src/hooks/useBatchGps.ts`) chunks a path list into groups of 10,
  calls it sequentially, aggregates counters, captures `nameLocal`/`nameEng`
  from the first response only, and aborts via a client flag. Core already has
  a background job pattern (`backend/core/internal/application/background/
  manager.go`, used by scanning/OCR) with status polling.
- **Chat tool results**: agent tools return JSON strings; the webapp
  (`ChatPanel.tsx` `extractImagePaths`) parses them and matches tool names
  (`search_*`, `semantic_search`). `useChatAgent.ts` avoids reloading messages
  after `done` because persisted tool-call rows lose merged results. SSE
  events are typed in `webapp/src/types`; the conversation service persists
  messages and tool calls (`backend/core/internal/application/agent/
  conversation_service.go`).
- **People merge count**: `PeopleDialogs.tsx` `useDistinctPhotoCount` fetches
  up to 200 photos per person and unions paths in a `Set`. The people catalog
  and `person_ref_repo` already exist in core.
- **Calendar aggregates**: `CalendarWidget.tsx` derives active months from the
  min/max date span; the calendar endpoint family exists in core
  (`/api/gallery/calendar*`).

## Goals / Non-Goals

**Goals:**

- Server owns long-running batch GPS work: durable across tab close, single
  location-name resolution, determinate progress.
- One typed data path for chat result image paths in streaming and history.
- Exact distinct photo counts from the database for merge preview.
- Calendar aggregates computed from real photo dates server-side.

**Non-Goals:**

- No change to the GPS batch primitive's semantics or to calendar pagination.
- No SSE migration for GPS progress (polling reuses the established pattern).
- No schema migration beyond additive columns/tables if strictly needed.

## Decisions

### D1. Batch GPS job: async job with polling (reuse background manager)

New endpoints in core:

- `POST /api/image-metadata/gps/batch-job` → `{ jobId, total }` (202-style;
  accepts `paths[]`, `lat`, `lng`; validates non-empty, size cap e.g. 5000).
- `GET /api/image-metadata/gps/batch-job/:id` → `{ status, total, processed,
  success, failed, skipped, nameLocal, nameEng, error? }`.
- `DELETE /api/image-metadata/gps/batch-job/:id` → cancel.

The job runs in the existing background job manager. **Note**: the current
`handleBatchUpdateGps` in `handlers_geo.go` contains all logic inline (no
separate application service). Task 1.1 must extract the per-path processing
logic (geolocation resolve, EXIF write, DB update, skipped counting) into a
reusable application service function before the job service can call it.
Location names resolve once at job start via the same `geolocationService`
the handler already uses. The job does **not** return `failedFiles` — only
counters — to avoid unbounded response sizes for large path lists (the
existing batch primitive keeps `failedFiles` for backward compatibility).

Job state is in-memory with TTL, mirroring the in-memory-ttl-cache capability;
a server restart loses running jobs, which matches current client-side
fragility (a reload already loses progress) and avoids a persistence
migration. **Concurrent jobs**: the job manager supports multiple concurrent
jobs; no deduplication is needed since each job has a unique ID. **Duplicate
submissions**: the client is responsible for not submitting the same job
twice; the server treats each POST as a new independent job.

**Alternative considered**: SSE progress like chat streaming — rejected;
polling matches the established status-endpoint pattern
(`/api/llm-recognize/status`) and is simpler for a bounded job. **Alternative
considered**: synchronous big request — rejected; multi-thousand-path updates
would exceed request timeouts.

Wire: new job service dependency may change the DI graph → run
`go generate ./...` and commit `wire.go` + `wire_gen.go`.

Webapp: `useBatchGps.ts` keeps its `BatchGpsProgress` interface (so
`GeoSearchForm.tsx` is untouched) but drives the three endpoints; the
sequential chunk loop and first-batch name hack are deleted.

### D2. Chat result paths: structured `imagePaths` on tool results

**Key constraint**: `ToolProvider.ExecuteTool` currently returns `(string,
error)` — a raw JSON string. The agent in `agent.go:249` calls it and gets
the string back; it does not know which tools return image paths or what the
result schema is. The `mcpserver` package (`server.go:111`) dispatches to
individual tool implementations and knows the result types
(`ImageSearchOutput`, `SemanticSearchOutput`).

**Decision**: Change `ToolProvider.ExecuteTool` to return a structured result:

```go
type ToolExecutionResult struct {
    Output     string   // the JSON string (unchanged, sent to LLM)
    ImagePaths []string // extracted image paths (nil for non-search tools)
}
```

The `mcpserver` implementation extracts `imagePaths` from search-tool results
at the point where the result is produced (it already has typed outputs like
`ImageSearchOutput.Images[].Path`). Non-search tools return `ImagePaths: nil`.

The agent then:
- Adds `ImagePaths []string` to `ToolEvent` (SSE `tool_result` event).
- Stores `imagePaths` in the tool-call persistence (additive column on
  `conversation_messages` or folded into `ToolCallsJSON`).
- Returns `imagePaths` in `ToolCallInfo` DTOs for history.

Webapp changes:
- `useChatAgent.ts`: `toolCallStates` type gains `imagePaths?: string[]`;
  `tool_result` event handler stores `event.imagePaths`.
- `ChatPanel.tsx`: `extractImagePaths` deleted; renders from `tc.imagePaths`
  directly.

**Alternative considered**: Agent parses the result string after `ExecuteTool`
returns — rejected; this moves the same fragile name-matching and JSON-parsing
logic from frontend to backend without fixing the contract leak. **Alternative
considered**: Keep `ExecuteTool` signature and have `mcpserver` write paths to
a side-channel — rejected; adds complexity for no benefit.

Existing conversations without `imagePaths` simply render no thumbnails
(matches "files that resolve to no thumbnail are omitted").

### D3. Distinct photo count: single aggregate query

New endpoint `GET /api/people/photo-count?ids=1,2,3` (GET with bounded id
list is fine for merge dialogs of a handful of people). Application layer in
`backend/core/internal/application/people/` runs one query over
person→face→image references counting `COUNT(DISTINCT image_id)` (GORM),
which works on both SQLite (tests) and Postgres.

**Existing code**: `face_repo.go:79` already has `CountImageFilesByPersonID`
which does `COUNT(DISTINCT image_files.id)` via JOIN on `faces.person_id`.
Task 5.1 adds `CountDistinctImageFilesByPersonIDs(personIDs []uint) (int64,
error)` — a trivial variant using `WHERE faces.person_id IN (?)`.

**Unknown ids**: 400 validation error with i18n `Msg*` constant + en/ru
entries. This is stricter than ignoring unknown ids and makes testing
deterministic.

Webapp: `useDistinctPhotoCount` replaced by one fetch; the sum fallback and
the 200-cap bug disappear. OpenAPI updated, `make generate-types` run.

### D4. Calendar aggregates: extend the existing date-range payload

The calendar response that already carries `dateRange { minDate, maxDate,
totalWithDate }` gains `activeMonths: number[]` (1–12, respecting any date
filter) and `activeYears: number[]`, computed with two grouped SQL aggregates
over `image_metadata.date_taken` — the same source the existing min/max query
uses (`handlers_gallery.go:397`). Images with `date_taken = NULL` are
excluded from the aggregates (they are already excluded from min/max).
`CalendarWidget.tsx` consumes them; the min/max span loops and the hardcoded
±5 year window logic are deleted (year list becomes `activeYears` plus
current-year fallback when no data).

**Alternative considered**: derive from `/api/gallery/calendar/dates` — the
dates endpoint returns all date markers; reusing it would move the aggregation
back to the client.

## Risks / Trade-offs

- [In-memory GPS job state lost on core restart] → Job is short-lived
  (minutes); UI treats a vanished job as an error and the client re-submits;
  acceptable because today's client-side loop is strictly more fragile.
- [`imagePaths` column drift with old conversations] → Old messages render
  without thumbnails; no backfill in this change (documented in the spec
  scenarios).
- [Distinct-count query performance on huge person sets] → Merge dialogs select
  a handful of people; id-list cap enforced in the endpoint; index on
  person_ref exists via the repo.
- [Contract churn: three new/changed endpoint groups at once] → Each is
  additive; the webapp changes are isolated per hook; OpenAPI +
  `make generate-types` keeps TS types authoritative.
- [Wire DI regeneration mistakes] → Explicit task to run `go generate ./...`
  and commit both wire files.

## Migration Plan

1. Deploy core with additive endpoints/fields (old webapp unaffected).
2. Regenerate TS types, update webapp hooks/components.
3. No data migration; rollback = revert webapp deploy (old hooks still work
   against the unchanged batch primitive and old chat payloads).

## Open Questions

- Exact JSON column vs relational table for persisted `imagePaths` — decide
  during implementation against existing tool-call persistence shape; does
  not change any spec. Recommend folding into the existing `ToolCallsJSON`
  text column as an additive field on each tool-call entry.