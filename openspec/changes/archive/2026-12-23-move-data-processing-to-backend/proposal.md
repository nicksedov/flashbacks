# Proposal

## Why

An analysis of the webapp found several pieces of data-processing logic that
belong on the backend: batch GPS updates are orchestrated by the browser (work
is lost when the tab closes, N sequential round-trips, location names captured
from the first batch only), the chat panel re-parses raw tool-result JSON to
find result image paths (leaking the agent's internal result format into the
UI), the merge-people dialog counts distinct photos by fetching up to 200
photos per person client-side (a silent wrong count above the cap), and the
calendar widget derives "active months/years" from a min/max range instead of
real server aggregates (months without photos are shown as active). Moving
these onto the core service makes the behavior correct, durable, and consistent
for every client.

## What Changes

- Add a server-side batch GPS job: the core service accepts a full path list
  with coordinates, processes it internally in batches, reports progress, and
  resolves location names once — the webapp no longer loops `PUT
  /api/image-metadata/gps/batch` in chunks of 10. The existing batch endpoint
  stays (it is a valid low-level primitive); the new job endpoint is additive.
- Emit structured search-result image paths from the agent's tool events over
  SSE, so the chat renders result thumbnails from a typed `imagePaths` field
  instead of `JSON.parse`-ing tool results and matching tool names, and the
  persisted message format keeps result paths so a reloaded conversation needs
  no special-casing.
- Add a distinct photo count endpoint for people so the merge-people dialog
  gets an exact union count from the database instead of a client-side union of
  up to 200 photo listings per person.
- Extend the calendar date-range response with the real set of active months
  and years (derived from actual photo dates), replacing the client-side
  derivation that marks every month between min and max as active.

## Non-goals

- No change to `PUT /api/image-metadata/gps/batch` semantics; the batch
  primitive remains for direct callers.
- No rework of calendar cursor pagination or the client-side boundary-group
  merge (separate cleanup, not a behavior change).
- No change to person-name normalization (the client pre-check intentionally
  mirrors the server; drift risk accepted and out of scope here).
- No change to the schedule weekday wire format.
- No new UI features; all user-visible behavior must stay the same or become
  strictly more correct.

## Capabilities

### New Capabilities

- `batch-gps-job`: Server-side orchestration of a GPS batch update over a full
  image path list — acceptance, internal batching, progress reporting,
  completion counters, location-name resolution, and cancellation.
- `calendar-date-aggregates`: Server-provided aggregates of which months and
  years actually contain indexed photos, used by the calendar view.
- `people-merge-photo-count`: Exact distinct-photo count across a set of
  people, served by the core service from the database.

### Modified Capabilities

- `ai-chat-image-navigation`: The requirements for rendering chat result
  thumbnails and for reloaded conversations change *how* result image paths
  are obtained: the server SHALL deliver structured result image paths with
  tool results (stream and history alike) instead of the client parsing tool
  result payloads. The visible behavior (thumbnails open images, overflow
  control, fallbacks) is unchanged; the data contract underneath it is.

## Impact

- **API contracts**: `docs/api-contracts/core.yaml` — new batch GPS job
  endpoint(s), extended calendar date-range response schema, new people
  photo-count endpoint, chat message/tool-call SSE and history payloads.
  Regenerate `webapp/src/types/api.ts` via `make generate-types`.
- **backend/core**: new handler/DTO for the GPS job (background job manager
  reuse), agent tool events + conversation persistence for result paths,
  people catalog/repository distinct-count query, calendar DTO extension.
  DI graph may change (Wire: `go generate ./...`). i18n message constants if
  any new error strings are introduced (en + ru together).
- **webapp**: `webapp/src/hooks/useBatchGps.ts` rewritten against the job
  endpoint; `webapp/src/components/gallery/lightbox/ChatPanel.tsx`
  (`extractImagePaths`) and `webapp/src/hooks/useChatAgent.ts` simplified;
  `webapp/src/components/people/PeopleDialogs.tsx` (`useDistinctPhotoCount`)
  replaced by one fetch; `webapp/src/components/gallery/CalendarWidget.tsx`
  consumes server aggregates. i18n keys touched in `translations.en.ts` +
  `translations.ru.ts` together.
- **Tests**: Go unit tests for the new job, count query and serialization
  (in-memory SQLite); Vitest updates for the changed hooks/components.