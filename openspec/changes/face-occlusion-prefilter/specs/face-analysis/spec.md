# Spec Delta

## ADDED Requirements

### Requirement: Occlusion scoring is off by default and mode-selectable

The faces service SHALL select occlusion behavior with
`FACES_OCCLUSION_MODE=off|score|filter`, defaulting to `off`. In `off` mode
analysis responses SHALL be unchanged and the occlusion model SHALL NOT load.
In `score` and `filter` modes every analyzed face SHALL include an optional
`occlusion` field carrying its coverage in `[0, 1]`.

<!-- focused-spec:id=face-analysis.occlusion-default-off -->
#### Scenario: Default mode reports no occlusion score

- **WHEN** the service runs with its default configuration and analyzes an image
- **THEN** the response faces carry no `occlusion` field and the occlusion model is not loaded

<!-- focused-spec:id=face-analysis.occlusion-score-mode -->
#### Scenario: Score mode reports coverage without dropping faces

- **WHEN** the service runs in `score` mode and analyzes an image with clean and occluded faces
- **THEN** every detected face is returned and each carries an `occlusion` value in `[0, 1]`

### Requirement: Filter mode drops strongly occluded faces before recognition

In `filter` mode the faces service SHALL score detections before recognition
and SHALL omit every face whose occlusion coverage meets its configured
size-band floor, so that an omitted face receives no embedding and is absent
from `/faces/analyze` and `/faces/analyze-batch` results. The full-size floor
SHALL be the 0.50 strong-occlusion definition unless a stricter calibrated
floor is configured.

<!-- focused-spec:id=face-analysis.occlusion-filter-drops-face -->
#### Scenario: An occluded face is dropped before recognition

- **WHEN** `filter` mode analyzes an image whose face coverage meets its size-band floor
- **THEN** that face is absent from the response and the recognizer receives no crop for it

<!-- focused-spec:id=face-analysis.occlusion-filter-keeps-face -->
#### Scenario: A clean face passes filter mode

- **WHEN** `filter` mode analyzes an image whose face coverage is below its size-band floor
- **THEN** the face is returned with its box, embedding and `occlusion` coverage

<!-- focused-spec:id=face-analysis.occlusion-filter-full-size-floor -->
#### Scenario: A full-size face at the strong-occlusion floor is filtered

- **WHEN** `filter` mode analyzes a full-size face whose coverage is 0.50 and no stricter calibrated floor is configured
- **THEN** that face is omitted from the response

<!-- focused-spec:id=face-analysis.occlusion-filter-batch -->
#### Scenario: Batch analysis applies the same filter per image

- **WHEN** `filter` mode analyzes a batch with one clean image and one image whose only face meets its size-band floor
- **THEN** the clean entry carries its face and the other entry carries no face

### Requirement: Health reports the occlusion configuration

`GET /faces/health` SHALL report the active occlusion configuration:
`occlusionMode`, `occlusionModel` with the artifact's `version` and `sha256`
when configured, and the calibrated occlusion coverage floors per face-size
band in `thresholds` as `occlusionCoverageFloor` (full-size) and
`occlusionCoverageFloorSmall` (below the weak-face boundary).

<!-- focused-spec:id=face-analysis.occlusion-health-mode -->
#### Scenario: Health reports occlusion mode and model identity

- **WHEN** the health endpoint is called on a service with an occlusion model configured
- **THEN** the payload carries `occlusionMode` equal to the configured mode and `occlusionModel` carrying the artifact's version and checksum

<!-- focused-spec:id=face-analysis.occlusion-health-floors -->
#### Scenario: Health reports calibrated coverage floors per face-size band

- **WHEN** the health endpoint is called
- **THEN** `thresholds` carries `occlusionCoverageFloor` (0.50 or a stricter calibrated value) and `occlusionCoverageFloorSmall` with the calibrated small-face floor
