# Tasks

## 1. Core — schedule-derived status and next run

- [x] 1.1 Add `Schedule.NextWindowOpeningAt(now time.Time) *time.Time` to `backend/core/internal/domain/schedule.go` — the next opening on a selected weekday, `nil` when the schedule is disabled or selects no weekday — with unit tests for armed, disabled and no-weekday schedules; verify with `cd backend/core && go test ./internal/domain/... -count=1`.
- [x] 1.2 Add `nextRunAt` (`*time.Time`, `json:"nextRunAt,omitempty"`) to `dto.TagScanStatusResponse` and populate it from `TagScanManager.GetStatus` while the scan loop is running; add `TestTagScanStatusNextRun` and `TestTagScanStatusNextRunOmitted` (`tag-scan-schedule.status-next-run`, `tag-scan-schedule.status-next-run-omitted`); verify with `cd backend/core && go test ./internal/application/... -count=1`.
- [x] 1.3 Extend `faces.Manager.GetStatus` and `dto.FaceStatusResponse` with `windowOpen` and `nextRunAt` (while running), and backfill `total` with the pending photo count when the running loop is outside its window (same predicate as `runPass`); add `TestFaceRecognitionStatusWindowClosed`, `TestFaceRecognitionStatusWindowOpen`, `TestFaceRecognitionStatusNextRun`, `TestFaceRecognitionStatusNextRunOmitted`, `TestFaceRecognitionStatusPendingTotal`; verify with `cd backend/core && go test ./internal/application/faces/... -count=1`.
- [x] 1.4 Update `docs/api-contracts/core.yaml` (`TagScanStatusResponse.nextRunAt`, `FaceStatusResponse.windowOpen`, `FaceStatusResponse.nextRunAt`), run `make generate-types`, and update the handler tests for the new response fields; verify `git diff --stat webapp/src/types/api.ts` shows the regenerated fields and `cd backend/core && go test ./internal/interfaces/handler/... -count=1`.

## 2. Webapp — shared periodic-job status model and card layout

- [x] 2.1 Add `webapp/src/lib/periodic-job-status.ts` with `PeriodicJobState` and `derivePeriodicJobState({ paused?, running, windowOpen })` (precedence paused → stopped → waiting → running); port the derivation tests into `periodic-job-status.test.ts` and add a stopped-outside-window case; remove `tag-scan-status.ts` and its test; verify `cd webapp && npm test -- src/lib/periodic-job-status.test.ts` and `npm run lint && npx tsc -b`.
- [x] 2.2 Add the shared `periodicJob.*` i18n keys (state vocabulary + `nextRun` label) to `translations.en.ts` and `translations.ru.ts` together and drop the tagging-only duplicates; verify `cd webapp && npm test -- src/i18n/translations.test.ts` and `npm run lint && npx tsc -b`.
- [x] 2.3 Extract `PeriodicJobStatusBadge` (`data-slot="periodic-job-status-badge"`), `PeriodicJobStatusSection` (`data-slot="periodic-job-status-row"`, next-run line `data-slot="periodic-job-next-run"`) and `PeriodicJobProgress`; render `TagScanCard` and `FaceRecognitionCard` through them (same inset status row, shared progress indicator, next-run line, last-error line; the face card drops its hand-rolled badge) and format `nextRunAt` with `Intl.DateTimeFormat` in the interface language; verify `cd webapp && npm run lint && npx tsc -b && npm test`.
- [x] 2.4 Add `nextRunAt?`/`windowOpen` to `webapp/src/types/index.ts` (`TagScanStatusResponse`, `FaceStatusResponse`) to match the regenerated contract; verify `cd webapp && npx tsc -b`.
- [x] 2.5 Add the component tests in `AdminAnalysisTab.test.tsx` for the seven `design-system.periodic-card-*` scenarios (waiting outside window, stopped in any window, shared badge on both cards, inset status row layout, shared progress indicator, next-run date and time, Russian labels); verify `cd webapp && npm test -- src/components/tabs/admin-analysis/AdminAnalysisTab.test.tsx`.

## 3. Docs — design-system contract

- [x] 3.1 Update `docs/design-system.md` with the periodic background-task card contract note (status precedence, shared badge, progress indicator, next-run line, status row layout) and a drift row recording the faces-card inconsistency as fixed; verify the note matches `specs/design-system/spec.md` and `git diff docs/design-system.md`.

## 4. Evidence binding and checks

- [x] 4.1 Bind every new scenario id in `.focused-spec/evidence.yaml` using the selectors from `design.md`'s evidence plan; verify `npx --no-install focused-spec validate --scope current --strict` passes.
- [x] 4.2 Run `npx --no-install focused-spec run --scope current` and observe all evidence PASS; for every new or changed evidence entry perform the mutation check (revert the behavior under test → `focused-spec run --scenario <id>` FAILS on its assertion → restore → PASS).
- [x] 4.3 Run the component check suites: `cd backend/core && go test ./internal/application/... -count=1` and `cd webapp && npm run lint && npx tsc -b && npm test && npm run build`.

## Workflow follow-up

- Validate the diff per `docs/agent/sdd-workflow.md` §7 (findings report, no edits).
- Sync the delta specs into the main specs with `openspec-sync-specs` (merge `design-system`, `face-recognition`, `tag-scan-schedule`).
- Archive the change with `openspec-archive-change` after the verdict passes.
