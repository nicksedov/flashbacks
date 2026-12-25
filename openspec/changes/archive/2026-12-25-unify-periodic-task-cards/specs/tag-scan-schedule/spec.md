## ADDED Requirements

### Requirement: The tagging status reports the next window opening

`GET /api/tag-scan/status` SHALL report the next window opening on a selected
weekday as `nextRunAt` (RFC 3339 timestamp in the schedule's timezone) while
the scan loop is running, and SHALL omit it when automatic tagging is disabled
or selects no weekday.

<!-- focused-spec:id=tag-scan-schedule.status-next-run -->
#### Scenario: Status reports the next opening on a selected weekday

- **WHEN** the tag scan status is requested outside the window while the scan loop runs and at least one weekday is selected
- **THEN** the response reports `nextRunAt` equal to the next window opening on a selected weekday

<!-- focused-spec:id=tag-scan-schedule.status-next-run-omitted -->
#### Scenario: No next run is reported when tagging cannot run

- **WHEN** automatic tagging is disabled or selects no weekday
- **THEN** the response omits `nextRunAt`
