# Spec Delta

## MODIFIED Requirements

### Requirement: People are listed with a cover photo and count

`GET /api/people` SHALL return the people discovered by face recognition, each
with a display name, its photo count, a cover thumbnail reference, and the id of
the person's cover face (`coverFaceId`, absent when the person has no cover
face).

<!-- focused-spec:id=face-recognition.people-listed -->
#### Scenario: Discovered people are listed with cover and count

- **WHEN** face recognition has produced at least one person that appears in K photos
- **THEN** `GET /api/people` returns that person with `photoCount` equal to K, a non-empty `coverThumbnail` reference, and `coverFaceId` identifying the person's cover face

### Requirement: People view renders a person grid

The People tab SHALL render one tile per person with the person's name and a
cover thumbnail focused on that person's face: a square crop around the bounding
box of the person's cover face. When the person has no cover face or the face
thumbnail cannot be loaded, the tile SHALL fall back to the existing full-photo
thumbnail.

<!-- focused-spec:id=face-recognition.people-grid -->
#### Scenario: People grid shows every person

- **WHEN** the People tab loads with one or more discovered people
- **THEN** the tab renders one tile per person, each showing the person's name and a cover thumbnail showing a square crop around that person's face

<!-- focused-spec:id=face-recognition.people-grid-face-fallback -->
#### Scenario: Missing face thumbnail falls back to the full photo

- **WHEN** a person has no cover face or the face thumbnail request fails
- **THEN** the tile shows the person's full-photo cover thumbnail instead of an empty image
