## ADDED Requirements

### Requirement: Periodic background-task cards share one status model

Cards that configure and monitor a recurring background job SHALL derive the
job state from the job status payload with the same precedence in every card —
`paused`, `stopped`, `waiting`, `running` — and SHALL render that state through
one shared status badge.

<!-- focused-spec:id=design-system.periodic-card-waiting-outside-window -->
#### Scenario: A running job outside its window shows as waiting

- **WHEN** a periodic background-task card renders a job whose loop is running while the current local time is outside its schedule window
- **THEN** the card shows the status badge in the waiting state instead of the running state

<!-- focused-spec:id=design-system.periodic-card-stopped -->
#### Scenario: A job that is not running shows as stopped in any window

- **WHEN** a periodic background-task card renders a job that is not running
- **THEN** the card shows the status badge in the stopped state regardless of the schedule window

<!-- focused-spec:id=design-system.periodic-card-shared-badge -->
#### Scenario: Both periodic cards render the same status badge

- **WHEN** the Automatic Image Tagging card and the Face Recognition card both render a job status
- **THEN** both render the same shared periodic-job status-badge primitive

### Requirement: Periodic background-task cards share one status section layout

The status section of a periodic background-task card SHALL place the shared
status badge, the job counter line and the lifecycle actions in one inset status
row, SHALL render job progress through the shared progress indicator when the
status reports a total, and SHALL show the next scheduled run date and time
when the status reports one.

<!-- focused-spec:id=design-system.periodic-card-status-row -->
#### Scenario: The status section uses one inset row layout

- **WHEN** either periodic background-task card renders the job status section
- **THEN** the status badge, the counter line and the lifecycle actions share one inset status row, with the progress indicator and the next-run line stacked below it

<!-- focused-spec:id=design-system.periodic-card-progress -->
#### Scenario: Job progress renders through the shared progress indicator

- **WHEN** a periodic background-task card renders a job that reports a known total
- **THEN** the card renders the job progress through the shared progress indicator

<!-- focused-spec:id=design-system.periodic-card-next-run -->
#### Scenario: The next scheduled run is shown with its date and time

- **WHEN** a periodic background-task card renders a job status that reports the next run
- **THEN** the card shows the next-run line with the date and time of that run

<!-- focused-spec:id=design-system.periodic-card-labels-localized -->
#### Scenario: Status vocabulary and next-run labels follow the interface language

- **WHEN** either periodic background-task card renders its status labels while the interface language is Russian
- **THEN** the status badge and the next-run line are shown in Russian rather than English
