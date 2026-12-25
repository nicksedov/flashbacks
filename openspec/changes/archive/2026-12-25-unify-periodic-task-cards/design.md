# Design

## Context

See [`proposal.md`](proposal.md) for motivation and the delta specs for the
required behavior. Current state that shapes the approach:

- Two periodic jobs live in the core service: `imaging.TagScanManager`
  (`GET /api/tag-scan/status` → `TagScanStatusResponse`) and
  `faces.Manager` (`GET /api/faces/status` → `FaceStatusResponse`). Both are
  started at boot and loop over a `domain.Schedule` (weekday set + start–end
  window + JS-convention timezone offset). `Schedule.IsWindowOpenAt` and
  `Schedule.NextWindowOpenAt` already exist in the domain layer.
- `TagScanManager.GetStatus` already reports `windowOpen`, `paused`, `enabled`
  and `schedule`, and backfills `total` from the DB while a running loop has not
  counted yet (`needsTotalQuery`). `faces.Manager.GetStatus` reports only
  `running`, `processed`, `total` — so outside the window it says "running"
  (the loop is alive while it sleeps) and has `total: 0`.
- The Analysis-tab cards live in
  `webapp/src/components/tabs/admin-analysis/`. The tagging card derives
  `paused`/`waiting`/`running`/`stopped` through
  `webapp/src/lib/tag-scan-status.ts` and `TagScanStatusBadge`, shows progress
  through `TagScanProgress` → `ProgressIndicator`, and no card shows the next
  run. The face card hand-rolls a green/gray badge and text-only progress.
- The evidence registry (`.focused-spec/evidence.yaml`) already binds the
  design-system and tag-scan/face-recognition scenario ids with the `vitest`
  and `go` runners (`.focused-spec/config.yaml`).

## Goals / Non-Goals

**Goals:**

- One source of truth for schedule-derived status: the core service computes
  `windowOpen` and `nextRunAt` from the same `domain.Schedule` the loops read,
  so the cards only render.
- One shared webapp status model and one status section layout used by both
  cards, with a single status-badge primitive and the existing
  `ProgressIndicator`.
- Deterministic evidence: pure derivation tests plus component tests that
  target `data-slot` hooks, and core unit tests that inject `now`.

**Non-Goals:**

- No new HTTP endpoint and no change to pause/resume or start/stop APIs.
- No change to the wire DI graph (no new constructor dependencies), so
  `wire_gen.go` is untouched.
- No change to core → faces-service REST calls; the status fields are computed
  in core from the local schedule.
- No schedule-editor change; both cards keep `ScheduleEditor` as is.

## Decisions

1. **Core computes `windowOpen` and `nextRunAt`; the webapp only renders.**
   Alternative: compute both from the `fetchLlmSettings` schedule payload in
   TypeScript. Rejected — it duplicates the schedule semantics (overnight
   window, equal start/end = 24 h, weekday set, timezone offset) that
   `domain.Schedule` owns and tests, and it would have to guess whether to use
   the saved schedule or the edited form state.

2. **`nextRunAt` is `*time.Time` (RFC 3339, `omitempty`) and is present only
   while the job is running and the schedule is enabled with at least one
   selected weekday.** A new `domain.Schedule.NextWindowOpeningAt(now)`
   returns `nil` for a disabled or weekday-less schedule and otherwise
   `NextWindowOpenAt(now)`. `faces.Manager.GetStatus` and
   `TagScanManager.GetStatus` call it from their live schedule (`m.schedule` /
   `tsm.schedule`). Alternative: let the webapp hide the line for stopped jobs —
   rejected because "no next run" is part of the status payload contract and
   keeps the two cards symmetric.

3. **Faces `total` backfills the pending photo count like tagging does.** In
   `faces.Manager.GetStatus`, when the loop is running and `progress.Total == 0`,
   count `image_files` with `faces_scan_version <> facesScanVersion` outside the
   lock (the same predicate `runPass` uses) and report it as `total`. This
   gives the waiting card the same "0 of NN" progress the tagging card shows.
   Alternative: report only the last pass's numbers — rejected, it shows `0 of
   0` outside the window and no progress bar.

4. **One webapp status derivation with the precedence paused → stopped →
   waiting → running.** New shared `derivePeriodicJobState({ paused?, running,
   windowOpen })` in `webapp/src/lib/periodic-job-status.ts` replaces
   `deriveTagScanState` (which checked the window before `running` and would
   label a stopped job outside its window as waiting). The existing
   `tag-scan-status.test.ts` cases stay valid; one case is added for stopped
   outside the window.

5. **One shared badge and one shared status section component.** Rename
   `TagScanStatusBadge` to `PeriodicJobStatusBadge` (driven by the derived
   state; `data-slot="periodic-job-status-badge"`) and extract the status row +
   progress + next-run + current-item/last-error stack into
   `PeriodicJobStatusSection` (`data-slot="periodic-job-status-row"`, next-run
   line `data-slot="periodic-job-next-run"`). `TagScanCard` and
   `FaceRecognitionCard` both render it; `TagScanProgress` is generalized into
   `PeriodicJobProgress` (same `ProgressIndicator` contract, stats text passed
   in). The state labels move to a shared `periodicJob.*` i18n namespace with
   both `en` and `ru` entries.

6. **Next-run formatting belongs to the webapp.** `nextRunAt` is rendered with
   `Intl.DateTimeFormat(language === "ru" ? "ru-RU" : "en-US", { weekday:
   "short", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" })`
   behind the localized `periodicJob.nextRun` label. Alternative: return a
   preformatted string from core — rejected; UI text belongs to the webapp
   i18n layer.

7. **Card-lifecycle actions stay job-specific** (Pause/Resume for tagging;
   Start/Stop for face recognition) while the badge vocabulary, progress and
   layout are shared. Adding pause to the face job is out of scope (see
   proposal Non-goals).

## Evidence plan (planned at propose time)

Runner ids from `.focused-spec/config.yaml`: `vitest` (cwd `webapp`, selectors
`file::describe > test name`) and `go` (cwd `backend/core`).

| Scenario id | Planned evidence |
|---|---|
| `design-system.periodic-card-waiting-outside-window` | `vitest::webapp/src/components/tabs/admin-analysis/AdminAnalysisTab.test.tsx::periodic task cards > renders a running job outside its window as waiting` |
| `design-system.periodic-card-stopped` | `vitest::webapp/src/components/tabs/admin-analysis/AdminAnalysisTab.test.tsx::periodic task cards > renders a stopped job as stopped inside and outside its window` |
| `design-system.periodic-card-shared-badge` | `vitest::webapp/src/components/tabs/admin-analysis/AdminAnalysisTab.test.tsx::periodic task cards > renders the same status badge primitive on both cards` |
| `design-system.periodic-card-status-row` | `vitest::webapp/src/components/tabs/admin-analysis/AdminAnalysisTab.test.tsx::periodic task cards > keeps badge, counters and actions in one inset status row` |
| `design-system.periodic-card-progress` | `vitest::webapp/src/components/tabs/admin-analysis/AdminAnalysisTab.test.tsx::periodic task cards > renders the face progress through the shared progress indicator` |
| `design-system.periodic-card-next-run` | `vitest::webapp/src/components/tabs/admin-analysis/AdminAnalysisTab.test.tsx::periodic task cards > shows the next run date and time from the status` |
| `design-system.periodic-card-labels-localized` | `vitest::webapp/src/components/tabs/admin-analysis/AdminAnalysisTab.test.tsx::periodic task cards > shows status and next-run labels in Russian` |
| `face-recognition.status-window-closed` | `go::./internal/application/faces::TestFaceRecognitionStatusWindowClosed` |
| `face-recognition.status-window-open` | `go::./internal/application/faces::TestFaceRecognitionStatusWindowOpen` |
| `face-recognition.status-next-run` | `go::./internal/application/faces::TestFaceRecognitionStatusNextRun` |
| `face-recognition.status-next-run-omitted` | `go::./internal/application/faces::TestFaceRecognitionStatusNextRunOmitted` |
| `face-recognition.status-pending-total` | `go::./internal/application/faces::TestFaceRecognitionStatusPendingTotal` |
| `tag-scan-schedule.status-next-run` | `go::./internal/application/imaging::TestTagScanStatusNextRun` |
| `tag-scan-schedule.status-next-run-omitted` | `go::./internal/application/imaging::TestTagScanStatusNextRunOmitted` |

The registry entries themselves are deferred to the apply phase per the
focused-spec workflow.

## Risks / Trade-offs

- **Faces `GetStatus` now touches the DB when `total` is 0** → the query runs
  outside the mutex (same pattern as `TagScanManager.GetStatus`, index on
  `faces_scan_version` exists for the scan cursor), and only while running and
  uncounted.
- **Precedence change (stopped before waiting) alters the tagging card for a
  stopped loop outside its window** → the tag scan loop is started at boot and
  never stopped via API, so the visible behavior is unchanged; a stopped job is
  now honestly shown as stopped.
- **The status schedule is the manager's live schedule, not the saved row** →
  it matches the schedule the loop actually follows; a stopped face job keeps
  the last started schedule until restarted, which is fine because the stopped
  state outranks the window in the derivation and `nextRunAt` is omitted while
  stopped.
- **Intl output differs by ICU build** → tests assert the presence of the
  next-run line and the day/time fields via the same `Intl.DateTimeFormat` call,
  not a hard-coded literal.
- **Additive JSON fields** → older webapp builds ignore unknown fields; the
  updated OpenAPI spec and regenerated `api.ts` keep the contract aligned.

## Migration Plan

1. Core: extend `domain.Schedule`, `dto.FaceStatusResponse`,
   `dto.TagScanStatusResponse`, both managers' `GetStatus`, and unit tests.
2. API: update `docs/api-contracts/core.yaml`; run `make generate-types`.
3. Webapp: shared status lib/components, card updates, `types/index.ts`,
   `translations.en.ts` + `translations.ru.ts`, tests; update
   `docs/design-system.md`.
4. Evidence: bind the selectors above in `.focused-spec/evidence.yaml`, run
   `focused-spec validate` and `focused-spec run`, and perform the mutation
   check for each new/changed entry.
5. Rollback: redeploy the previous core images and webapp bundle; the new JSON
   fields are additive.
