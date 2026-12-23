# calendar-date-aggregates Specification

## Purpose

Defines the server-provided aggregates of which months and years actually
contain indexed photos, derived from real photo dates, so the calendar view no
longer marks every month between the earliest and latest date as active.

## Requirements

### Requirement: Calendar date range reports active months and years

The calendar date-range data returned by the core service SHALL include the
set of months (1–12) and the set of years that actually contain at least one
indexed photo with a date, in addition to the existing min/max bounds.

<!-- focused-spec:id=calendar-date-aggregates.months-without-photos-are-not-reported-active -->
#### Scenario: Months without photos are not reported active

- **WHEN** photos exist only in 2025-01, 2025-03 and 2026-02
- **THEN** the date range reports active months {1, 2, 3} for the union of
  its years and active years {2025, 2026}; the month 2025-02 is not reported
  as active

### Requirement: Active aggregates respect the applied date filter

When a date range filter is applied to the calendar query, the reported
active months and years SHALL reflect only the photos inside that filter, so
the calendar highlights match the data the user is browsing.

<!-- focused-spec:id=calendar-date-aggregates.filtered-range-narrows-the-aggregates -->
#### Scenario: Filtered range narrows the aggregates

- **WHEN** the filter is restricted to 2025-03-01 through 2025-03-31 and
  photos exist in March 2025 and May 2025
- **THEN** the reported active months are {3} and the active years are {2025}

### Requirement: Aggregates are consistent with the date range totals

The reported active months and years SHALL be derived from the same indexed
photo dates as the min/max bounds and total counts of the calendar date
range; they SHALL NOT be computed by the client from the min/max bounds. The
source is `image_metadata.date_taken`; images with `date_taken = NULL` are
excluded from the aggregates (they are already excluded from min/max).

<!-- focused-spec:id=calendar-date-aggregates.aggregates-match-the-bounds -->
#### Scenario: Aggregates match the bounds

- **WHEN** the min bound is 2024-11-20 and the max bound is 2025-02-03 with
  photos on those dates only
- **THEN** the active years are {2024, 2025} and the active months are {2,
  11}, matching the actual photo dates rather than the full span between
  them

<!-- focused-spec:id=calendar-date-aggregates.images-without-dates-are-excluded -->
#### Scenario: Images without dates are excluded

- **WHEN** the database contains images with `date_taken = NULL` alongside
  images with valid dates in January 2025
- **THEN** the active months are {1} and the active years are {2025}; the
  NULL-date images do not add any month or year to the aggregates