# Spec Delta

## ADDED Requirements

### Requirement: Faces at or below the tiny-face floor are excluded from analysis

The faces service SHALL exclude every detection whose smaller bounding-box side
is at or below the tiny-face floor (23 px) from the analysis responses.
Excluded detections SHALL NOT be returned to the caller at all.

<!-- focused-spec:id=face-analysis.tiny-face-excluded -->
#### Scenario: A 20 px face is absent from the analyze response

- **WHEN** an image contains one face whose smaller bounding-box side is 20 px
- **THEN** the analyze response contains zero faces

<!-- focused-spec:id=face-analysis.tiny-face-boundary -->
#### Scenario: A 24 px face is present in the analyze response

- **WHEN** an image contains one face whose smaller bounding-box side is 24 px
- **THEN** the analyze response contains that face with its box and embedding

### Requirement: The tiny-face floor is reported by health

`GET /faces/health` SHALL report the tiny-face floor in its `thresholds` object
as `tinyFacePx`.

<!-- focused-spec:id=face-analysis.health-reports-tiny-floor -->
#### Scenario: Health reports the tiny-face floor

- **WHEN** the health endpoint is called
- **THEN** the response `thresholds` object contains `tinyFacePx` equal to 23