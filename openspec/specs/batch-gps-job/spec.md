# batch-gps-job Specification

## Purpose

Defines the core service's server-side orchestration of a GPS batch update
over a full list of image paths: acceptance, internal batching, progress
reporting, completion counters, location-name resolution, and cancellation,
so the operation no longer depends on the browser staying open.

## Requirements

### Requirement: Batch GPS job accepts a full path list

The core service SHALL accept a batch GPS update job containing a list of
image paths with one latitude/longitude pair, and SHALL process the entire
list server-side without requiring the client to split it into chunks or keep
a connection alive.

<!-- focused-spec:id=batch-gps-job.job-accepted-for-large-path-list -->
#### Scenario: Job is accepted for a large path list

- **WHEN** a client submits a job with 350 image paths and coordinates
- **THEN** the core service accepts the job and reports the total count of
  paths it will process

<!-- focused-spec:id=batch-gps-job.empty-path-list-rejected -->
#### Scenario: Empty path list is rejected

- **WHEN** a client submits a job with an empty path list
- **THEN** the core service rejects the request with a validation error and
  starts no work

### Requirement: Batch GPS job reports progress and counters

The core service SHALL expose the job's progress: a processed count that grows
monotonically from zero to the total, and aggregated `success`, `failed`, and
`skipped` counters, so a client can display determinate progress while the job
runs and a final result afterwards.

<!-- focused-spec:id=batch-gps-job.progress-observable-during-run -->
#### Scenario: Progress is observable during the run

- **WHEN** a client polls the job status while it is running
- **THEN** the response reports the current processed count, the total count,
  and the counters accumulated so far, with the job marked as running

<!-- focused-spec:id=batch-gps-job.final-result-stable-after-completion -->
#### Scenario: Final result is stable after completion

- **WHEN** a client polls the job status after the job finished
- **THEN** the response reports the final `success`, `failed` and `skipped`
  counts, the job marked as completed, and the location names resolved for
  the coordinates

### Requirement: Batch GPS job resolves location names once

The core service SHALL resolve the location names (`nameLocal`, `nameEng`) for
the submitted coordinates once for the whole job, and the same names SHALL be
reported for every unit of progress and in the final result.

<!-- focused-spec:id=batch-gps-job.names-identical-across-job -->
#### Scenario: Names are identical across the job

- **WHEN** a job over 350 paths completes
- **THEN** the reported `nameLocal` and `nameEng` come from a single
  resolution of the coordinates and not from any individual batch

### Requirement: Batch GPS job can be cancelled

The core service SHALL allow a running job to be cancelled; after cancellation
the job SHALL stop processing further paths and its status SHALL report the
cancellation together with the counters reached at that point.

<!-- focused-spec:id=batch-gps-job.cancelled-job-stops-and-reports-its-state -->
#### Scenario: Cancelled job stops and reports its state

- **WHEN** a client cancels a running job of 350 paths after 100 were
  processed
- **THEN** the job status reports cancellation, and the processed count stops
  at approximately 100 without growing further

### Requirement: Batch GPS job outcomes match the batch primitive

For the same coordinates, the aggregate `success`, `failed` and `skipped`
counts of a batch GPS job SHALL equal what repeated calls of the existing
`PUT /api/image-metadata/gps/batch` primitive over the same path list in
batches would produce: images without GPS written successfully count as
`success`, missing images count as `failed`, and images that already have GPS
count as `skipped`.

<!-- focused-spec:id=batch-gps-job.mixed-image-set-produces-identical-counts -->
#### Scenario: Mixed image set produces identical counts

- **WHEN** a job is run over a list containing indexed images without GPS,
  unresolvable paths, and images that already have GPS
- **THEN** each image is counted exactly once in the matching counter, and no
  image is both written and skipped

### Requirement: Batch GPS job requires authentication

The batch GPS job endpoints SHALL require the same authenticated session as
the existing GPS mutation endpoints, and mutation requests SHALL be subject to
the existing CSRF protection.

<!-- focused-spec:id=batch-gps-job.unauthenticated-request-is-rejected -->
#### Scenario: Unauthenticated request is rejected

- **WHEN** a request without a valid session submits or queries a batch GPS
  job
- **THEN** the core service rejects it with an authentication error

### Requirement: Batch GPS job does not return failed file list

The batch GPS job status response SHALL report aggregated counters only
(`success`, `failed`, `skipped`) and SHALL NOT include a list of failed file
paths, to avoid unbounded response sizes for large path lists. The existing
`PUT /api/image-metadata/gps/batch` primitive keeps its `failedFiles` field
for backward compatibility.

<!-- focused-spec:id=batch-gps-job.large-job-reports-counters-only -->
#### Scenario: Large job reports counters only

- **WHEN** a job over 1000 paths completes with some failures
- **THEN** the status response reports the `failed` count but does not list
  the individual failed file paths

### Requirement: Batch GPS job handles concurrent submissions independently

Each POST to the batch job endpoint SHALL create a new independent job with a
unique identifier. The server SHALL support multiple concurrent jobs; jobs
are not deduplicated by path list or coordinates.

<!-- focused-spec:id=batch-gps-job.two-jobs-run-concurrently -->
#### Scenario: Two jobs run concurrently

- **WHEN** two jobs are submitted with overlapping path lists
- **THEN** both jobs process independently and report their own counters