## ADDED Requirements

### Requirement: Face recognition status reports the schedule window and the next run

`GET /api/faces/status` SHALL report whether the current local time is inside
the job's schedule window (`windowOpen`) and the next window opening on a
selected weekday (`nextRunAt`, RFC 3339), as the tag scanning status does.
While the running job waits outside its window for the next opening, the
response SHALL report the number of photos still awaiting analysis as `total`.

<!-- focused-spec:id=face-recognition.status-window-closed -->
#### Scenario: Status outside the window reports a closed window

- **WHEN** the face recognition job is running and the current local time is outside its schedule window
- **THEN** the status response reports `windowOpen` false

<!-- focused-spec:id=face-recognition.status-window-open -->
#### Scenario: Status inside the window reports an open window

- **WHEN** the face recognition job is running and the current local time is inside its schedule window
- **THEN** the status response reports `windowOpen` true

<!-- focused-spec:id=face-recognition.status-next-run -->
#### Scenario: Status reports the next window opening

- **WHEN** the face recognition job is running on a schedule that selects at least one weekday
- **THEN** the status response reports `nextRunAt` equal to the next window opening on a selected weekday

<!-- focused-spec:id=face-recognition.status-next-run-omitted -->
#### Scenario: No next run is reported when the job cannot run

- **WHEN** the face recognition job is stopped or its schedule selects no weekday
- **THEN** the status response omits `nextRunAt`

<!-- focused-spec:id=face-recognition.status-pending-total -->
#### Scenario: Waiting status reports the pending photo count

- **WHEN** the face recognition job is running outside its schedule window and N photos are still awaiting analysis
- **THEN** the status response reports `total` equal to N
