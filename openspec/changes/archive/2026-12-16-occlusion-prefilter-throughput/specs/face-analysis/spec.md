# Spec Delta

## ADDED Requirements

### Requirement: Occlusion scoring uses the device-affine session

When the faces service runs with multiple GPU devices and an occlusion mode that scores faces, the occlusion scorer for a device worker SHALL be the session pinned to that worker's device, not the primary device's session. Each device worker SHALL load its own occlusion session lazily on first use.

#### Scenario: Occlusion scores on the worker's own device

- **WHEN** a batch analysis runs on a device worker that is not the primary device
- **THEN** the occlusion scores are produced by that worker's own session and the primary device's occlusion session is not used

#### Scenario: Single-device deployment is unaffected

- **WHEN** the faces service runs with one device and an occlusion mode that scores faces
- **THEN** occlusion scores are produced by that device's session as before

### Requirement: Device tokens are distributed round-robin across workers

The free worker queue SHALL distribute device tokens round-robin across all configured devices so that concurrent analysis requests land on different devices instead of all queuing on the first device.

#### Scenario: Two concurrent requests use two different devices

- **WHEN** two batch analysis requests are in flight concurrently and two GPU devices are configured
- **THEN** the two requests are processed on different devices

#### Scenario: Single device still works

- **WHEN** one analysis request is in flight and one device is configured
- **THEN** the request is processed on that device

### Requirement: Batch analysis scores all faces in one occlusion pass

When `/faces/analyze-batch` processes multiple images in `filter` mode, the service SHALL collect all detected faces across the images in the request and score them in a single occlusion batch pass, rather than scoring each image's faces separately. The observable results — which faces are dropped, which embeddings are returned — SHALL be identical to per-image scoring.

#### Scenario: Batch with multiple images produces one occlusion pass

- **WHEN** a batch of N images is analyzed in `filter` mode and each image has detected faces
- **THEN** the occlusion model is invoked once for all faces in the request, not once per image

#### Scenario: Results are identical to per-image scoring

- **WHEN** the same images are analyzed as a batch and individually in `filter` mode
- **THEN** the set of dropped faces and the embeddings of kept faces are the same in both cases

#### Scenario: A decode failure in one image does not abort the batch

- **WHEN** one image in a batch cannot be decoded
- **THEN** that entry carries an error and the other entries are analyzed and returned normally

### Requirement: Occlusion postprocessing is vectorized

The conversion from visible-face logits to per-face occlusion coverage SHALL be computed with vectorized array operations over the canonical face oval mask, not with a per-face Python loop.

#### Scenario: Coverage values match the per-face computation

- **WHEN** a batch of crops is scored
- **THEN** each face's coverage value equals the mean occlusion probability inside the canonical oval computed from that face's logit map