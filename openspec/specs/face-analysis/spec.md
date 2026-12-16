# face-analysis Specification

## Purpose

Makes face model execution hardware-aware and batched: the same detection and
embedding pipeline runs on a GPU when one is available, degrades to CPU when it
is not, and can analyse several images per request so a GPU is actually kept
busy.

## Requirements

### Requirement: Execution provider comes from configuration

The faces service SHALL select ONNX Runtime execution providers from the
configured provider list, in the configured order, and SHALL use only providers
the installed runtime reports as available.

<!-- focused-spec:id=face-analysis.provider-configurable -->
#### Scenario: The configured GPU provider is used when the runtime offers it

- **WHEN** the service is configured with providers `cuda,cpu` and the installed runtime reports `CUDAExecutionProvider` as available
- **THEN** the service reports `cuda` as its active execution provider

<!-- focused-spec:id=face-analysis.provider-cpu-default -->
#### Scenario: An unconfigured service runs on the CPU provider

- **WHEN** the service starts without any provider configured
- **THEN** the service reports `cpu` as its active execution provider

### Requirement: An unavailable provider degrades to CPU

When a configured acceleration provider is not available, the faces service SHALL
continue with the remaining available providers and SHALL report that fallback
instead of failing analysis.

<!-- focused-spec:id=face-analysis.provider-fallback -->
#### Scenario: Requested CUDA on a CPU-only runtime falls back

- **WHEN** the service is configured with providers `cuda,cpu` and the runtime reports only `CPUExecutionProvider`
- **THEN** the service reports `cpu` as its active execution provider and analysis requests still succeed

### Requirement: Health reports the active provider

`GET /faces/health` SHALL report the active execution provider of the running
service so an operator can confirm whether the GPU path is live.

<!-- focused-spec:id=face-analysis.health-reports-provider -->
#### Scenario: Health response names the active provider

- **WHEN** the health endpoint is called on a service whose active provider is `cuda`
- **THEN** the response reports `status` equal to `ok` and an active provider of `cuda`

### Requirement: A batch request analyses several images at once

`POST /faces/analyze-batch` SHALL detect and embed the faces of every submitted
image in one request and SHALL return exactly one entry per submitted image, in
request order.

<!-- focused-spec:id=face-analysis.batch-entry-per-image -->
#### Scenario: A batch response carries one entry per image in order

- **WHEN** a batch of three images is analysed and the second image contains two faces
- **THEN** the response carries three entries whose second entry lists two embeddings

### Requirement: An unusable image does not fail its batch

A batch analysis response SHALL report a per-image failure without failing the
whole request, so one unreadable photo cannot stop a scan batch.

<!-- focused-spec:id=face-analysis.batch-image-isolated -->
#### Scenario: An undecodable image reports its own error

- **WHEN** one image of a batch cannot be decoded and the others can
- **THEN** that image's entry carries an error and the remaining entries still carry their detected faces

### Requirement: The recognition job submits images in batches

The background face recognition job SHALL submit up to the configured batch size
images per faces-service request instead of one request per photo.

<!-- focused-spec:id=face-analysis.job-batch-size -->
#### Scenario: Five images with batch size two use three requests

- **WHEN** the recognition job has five images to analyse and the batch size is two
- **THEN** the faces service receives three batch requests covering those five images

### Requirement: A failed batch leaves its images retryable

When a batch request fails, the recognition job SHALL leave every image of that
batch unprocessed so the next pass analyses it again.

<!-- focused-spec:id=face-analysis.failed-batch-retried -->
#### Scenario: Images of a failed batch are analysed again next pass

- **WHEN** a batch request fails for two images
- **THEN** both images keep their previous scan version and are analysed again on the next pass

### Requirement: Faces at or below the tiny-face floor are excluded from analysis

The faces service SHALL exclude every detection whose smaller bounding-box side
is at or below the tiny-face floor (24 px) from the analysis responses.
Excluded detections SHALL NOT be returned to the caller at all.

<!-- focused-spec:id=face-analysis.tiny-face-excluded -->
#### Scenario: A 20 px face is absent from the analyze response

- **WHEN** an image contains one face whose smaller bounding-box side is 20 px
- **THEN** the analyze response contains zero faces

<!-- focused-spec:id=face-analysis.tiny-face-boundary -->
#### Scenario: A 25 px face is present in the analyze response

- **WHEN** an image contains one face whose smaller bounding-box side is 25 px
- **THEN** the analyze response contains that face with its box and embedding

### Requirement: The tiny-face floor is reported by health

`GET /faces/health` SHALL report the tiny-face floor in its `thresholds` object
as `tinyFacePx`.

<!-- focused-spec:id=face-analysis.health-reports-tiny-floor -->
#### Scenario: Health reports the tiny-face floor

- **WHEN** the health endpoint is called
- **THEN** the response `thresholds` object contains `tinyFacePx` equal to 24

### Requirement: Occlusion scoring uses the device-affine session

When the faces service runs with multiple GPU devices and an occlusion mode
that scores faces, the occlusion scorer for a device worker SHALL be the
session pinned to that worker's device, not the primary device's session. Each
device worker SHALL load its own occlusion session lazily on first use.

<!-- focused-spec:id=face-analysis.occlusion-worker-device-affine -->
#### Scenario: Occlusion scores on the worker's own device

- **WHEN** a batch analysis runs on a device worker that is not the primary device
- **THEN** the occlusion scores are produced by that worker's own session and the primary device's occlusion session is not used

<!-- focused-spec:id=face-analysis.occlusion-single-device-unaffected -->
#### Scenario: Single-device deployment is unaffected

- **WHEN** the faces service runs with one device and an occlusion mode that scores faces
- **THEN** occlusion scores are produced by that device's session as before

### Requirement: Device tokens are distributed round-robin across workers

The free worker queue SHALL distribute device tokens round-robin across all
configured devices so that concurrent analysis requests land on different
devices instead of all queuing on the first device.

<!-- focused-spec:id=face-analysis.round-robin-two-devices -->
#### Scenario: Two concurrent requests use two different devices

- **WHEN** two batch analysis requests are in flight concurrently and two GPU devices are configured
- **THEN** the two requests are processed on different devices

<!-- focused-spec:id=face-analysis.round-robin-single-device -->
#### Scenario: Single device still works

- **WHEN** one analysis request is in flight and one device is configured
- **THEN** the request is processed on that device

### Requirement: Batch analysis scores all faces in one occlusion pass

When `/faces/analyze-batch` processes multiple images in `filter` mode, the
service SHALL collect all detected faces across the images in the request and
score them in a single occlusion batch pass, rather than scoring each image's
faces separately. The observable results — which faces are dropped, which
embeddings are returned — SHALL be identical to per-image scoring.

<!-- focused-spec:id=face-analysis.filter-batch-one-pass -->
#### Scenario: Batch with multiple images produces one occlusion pass

- **WHEN** a batch of N images is analyzed in `filter` mode and each image has detected faces
- **THEN** the occlusion model is invoked once for all faces in the request, not once per image

<!-- focused-spec:id=face-analysis.filter-batch-identical-results -->
#### Scenario: Results are identical to per-image scoring

- **WHEN** the same images are analyzed as a batch and individually in `filter` mode
- **THEN** the set of dropped faces and the embeddings of kept faces are the same in both cases

<!-- focused-spec:id=face-analysis.filter-batch-decode-isolated -->
#### Scenario: A decode failure in one image does not abort the batch

- **WHEN** one image in a batch cannot be decoded
- **THEN** that entry carries an error and the other entries are analyzed and returned normally

### Requirement: Occlusion postprocessing is vectorized

The conversion from visible-face logits to per-face occlusion coverage SHALL be
computed with vectorized array operations over the canonical face oval mask,
not with a per-face Python loop.

<!-- focused-spec:id=face-analysis.vectorized-coverage -->
#### Scenario: Coverage values match the per-face computation

- **WHEN** a batch of crops is scored
- **THEN** each face's coverage value equals the mean occlusion probability inside the canonical oval computed from that face's logit map
