# Proposal

## Why

The Analysis tab shows two cards for recurring background jobs — Automatic Image
Tagging and Face Recognition — with different status models and layouts, so the
same situation reads differently depending on the card. Outside the active
window the tagging card shows "Waiting" and a progress bar ("0 of NN images"),
while the face card says "Running" (its loop is alive while it sleeps until the
next window) and shows no progress bar at all. Neither card tells the
administrator when the next run will happen. The cards drifted apart because
each one hand-rolls its own status derivation and status markup instead of
sharing one contract for periodic background tasks.

## What Changes

- Unify the job status model of periodic background-task cards: one shared
  derivation maps the job status payload to `paused` / `stopped` / `waiting` /
  `running` with the same precedence in every card, and one shared status badge
  renders it.
- Bring the Face Recognition card to the tagging card's layout: status badge,
  counter line, lifecycle actions, the shared progress indicator, next-run line
  and last-error line in the same status section.
- Extend `GET /api/faces/status` (`FaceStatusResponse`) with the schedule state
  the card needs: `windowOpen` and `nextRunAt`; while the job is armed and
  waiting outside its window, report the pending photo count as `total` so the
  card shows real progress like the tagging card does.
- Extend `GET /api/tag-scan/status` (`TagScanStatusResponse`) with `nextRunAt`.
- Show the date and time of the next scheduled run in both cards, formatted in
  the interface language, whenever the status reports it.
- Extend the design-system contract with the periodic background-task card
  contract (status model, shared badge, progress, next-run line, status section
  layout) and record it in `docs/design-system.md`.
- Add every new user-facing string to both locales (en, ru).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `design-system`: adds the periodic background-task card contract — one status
  model, one status badge, the shared progress indicator, the next-run line and
  the status section layout shared by the tagging and face recognition cards.
- `face-recognition`: the face recognition status reports the schedule window
  state (`windowOpen`), the next run (`nextRunAt`) and the pending photo count as
  `total` while the armed job waits outside its window.
- `tag-scan-schedule`: the tag scan status reports the next window opening
  (`nextRunAt`) on a selected weekday.

## Non-goals

- Adding pause/resume to face recognition: the face job keeps its start/stop
  lifecycle; pausing remains a tagging-only control.
- Changing schedule semantics (weekday set, start–end window, timezone) or the
  shared schedule editor.
- Changing the gallery sync banner or its schedule card.
- Changing what tagging or face clustering does, or how progress counters are
  produced while a pass is actually running.

## Impact

- Backend (core): `dto.FaceStatusResponse`, `dto.TagScanStatusResponse`,
  `recognition.Manager.GetStatus` (schedule-derived state and pending total),
  `imaging.TagScanManager.GetStatus` (`nextRunAt`), a `domain.Schedule` helper
  for the next run of an armed schedule, and their unit tests.
- API: `docs/api-contracts/core.yaml` (`FaceStatusResponse`,
  `TagScanStatusResponse` gain fields); `make generate-types` refreshes
  `webapp/src/types/api.ts`.
- Webapp: shared periodic-job status derivation, status badge, progress
  primitive and status-section layout under
  `webapp/src/components/tabs/admin-analysis/`; `TagScanCard`,
  `FaceRecognitionCard`, `useFaceRecognition`, `useTagScan`;
  `webapp/src/types/index.ts`; `translations.en.ts` + `translations.ru.ts`.
- Docs: `openspec/specs/design-system/spec.md` (merged through this change's
  delta) and `docs/design-system.md` (drift row + contract note).
