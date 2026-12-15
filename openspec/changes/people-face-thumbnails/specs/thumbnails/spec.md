# Spec Delta

## ADDED Requirements

### Requirement: Face thumbnails crop a square around the face

When a face thumbnail is produced for a detected face, the core SHALL crop the
image to a 1:1 square centered on the face bounding box. The square side SHALL be
the face box's largest side enlarged by a padding ratio of 35% of that side; the
shorter side receives the extra margin needed to make the result square. The
square SHALL be shifted inward to stay inside the image bounds and only shrunk
when the image itself is smaller than the square.

<!-- focused-spec:id=thumbnails.face-crop-square -->
#### Scenario: Square crop is centered on the face with 35% padding

- **WHEN** a face box of 100×100 px at (200, 150) on a 1000×800 image is cropped
- **THEN** the crop is a 135×135 px square centered on the face box at (250, 200)

<!-- focused-spec:id=thumbnails.face-crop-overhangs-edge -->
#### Scenario: A crop near an edge shifts inside the image

- **WHEN** the computed square overhangs an image edge
- **THEN** the square is shifted inward so the crop stays 1:1 and inside the image

<!-- focused-spec:id=thumbnails.face-crop-non-square-box -->
#### Scenario: A non-square face box is padded to a square

- **WHEN** a face box is 80 px wide and 120 px tall
- **THEN** the square side is derived from the 120 px largest side, and the 80 px width is centered with extra margin filling the square

### Requirement: Face thumbnail boxes are mapped to the upright frame

A stored face box is expressed in the image's raw pixel frame. The core SHALL
apply the image's EXIF Orientation before cropping and SHALL map the box through
the same orientation transform the People lightbox uses, so the crop depicts the
upright face the user sees.

<!-- focused-spec:id=thumbnails.face-crop-orientation -->
#### Scenario: Orientation 6 crop follows the rotated face

- **WHEN** a face box is stored on an image with EXIF Orientation 6 and the face thumbnail is requested
- **THEN** the crop is cut from the 90°-clockwise-rotated image using the box mapped into that upright frame

### Requirement: Face thumbnails use a dedicated cache

Face thumbnails SHALL be cached separately from the shared photo thumbnail cache,
with an entry keyed by the face and the crop parameters, so a face crop never
collides with or is replaced by the full-photo thumbnail of the same image.

<!-- focused-spec:id=thumbnails.face-cache-separate -->
#### Scenario: Two faces of one photo get separate crops

- **WHEN** face thumbnails are requested for two different faces on the same photo
- **THEN** each face receives its own cached crop instead of a shared full-photo thumbnail

<!-- focused-spec:id=thumbnails.face-cache-reused -->
#### Scenario: Cached face thumbnail is reused

- **WHEN** the same face thumbnail is requested again while the cache is enabled
- **THEN** the cached crop is returned without regenerating it

### Requirement: A face thumbnail endpoint serves the cover crop

`GET /api/face-thumbnail?faceId=<id>` SHALL return the JSON object
`{"thumbnail": "<data URL>"}` containing the square face crop for that face. It
SHALL answer 400 when `faceId` is missing or not a number, and 404 when no face
has that id.

<!-- focused-spec:id=thumbnails.face-thumbnail-endpoint -->
#### Scenario: Face thumbnail is returned as a data URL

- **WHEN** a client requests `/api/face-thumbnail?faceId=42` for an existing face
- **THEN** the response is `200` with a non-empty `thumbnail` data URL showing the square crop around face 42

<!-- focused-spec:id=thumbnails.face-thumbnail-unknown -->
#### Scenario: Unknown face answers 404

- **WHEN** a client requests `/api/face-thumbnail?faceId=999999` and no such face exists
- **THEN** the response is `404`
