# people-merge-photo-count Specification

## Purpose

Defines the core service endpoint that returns the exact number of distinct
photos covered by a set of people, computed from the database, so the
merge-people dialog shows an exact union count instead of a client-side
approximation capped by photo-list page size.

## Requirements

### Requirement: Distinct photo count across people

The core service SHALL provide an endpoint that, given a set of person ids,
returns the number of distinct photos covered by those people, counting every
photo once regardless of how many of the selected people reference it.

<!-- focused-spec:id=people-merge-photo-count.overlapping-people-are-counted-once -->
#### Scenario: Overlapping people are counted once

- **WHEN** person A has photos {1, 2, 3}, person B has photos {3, 4} and the
  count is requested for {A, B}
- **THEN** the endpoint returns 4 distinct photos

<!-- focused-spec:id=people-merge-photo-count.person-with-no-photos-contributes-zero -->
#### Scenario: Person with no photos contributes zero

- **WHEN** the count is requested for a person with no assigned faces or
  photos together with a person that has 5 photos
- **THEN** the endpoint returns 5

### Requirement: Count is exact and not paginated

The distinct count SHALL be computed over the full photo sets of the selected
people and SHALL NOT be limited by any listing page size.

<!-- focused-spec:id=people-merge-photo-count.large-photo-sets-are-counted-exactly -->
#### Scenario: Large photo sets are counted exactly

- **WHEN** the selected people together reference more than 200 distinct
  photos
- **THEN** the returned count equals the exact union size, not the size
  truncated at any page limit

### Requirement: Unknown person ids are rejected

The count endpoint SHALL reject unknown person ids with a 400 validation
error, listing the unknown ids in the error message. This is stricter than
ignoring unknown ids and makes the behavior deterministic and testable.

<!-- focused-spec:id=people-merge-photo-count.request-with-an-unknown-id -->
#### Scenario: Request with an unknown id

- **WHEN** the count is requested including a person id that does not exist
- **THEN** the core service responds with 400 and a validation error message
  identifying the unknown id

### Requirement: Count requires authentication

The distinct photo count endpoint SHALL require an authenticated session.

<!-- focused-spec:id=people-merge-photo-count.unauthenticated-request-is-rejected -->
#### Scenario: Unauthenticated request is rejected

- **WHEN** a request without a valid session asks for the distinct photo
  count
- **THEN** the core service rejects it with an authentication error