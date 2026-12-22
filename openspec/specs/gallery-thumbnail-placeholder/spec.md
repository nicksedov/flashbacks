# gallery-thumbnail-placeholder Specification

## Purpose

Defines the perceptual behavior of a gallery thumbnail while its image source streams in: a placeholder frame keeps the tile's space and signals that content is arriving, so the grid fills in progressively instead of popping in all at once.

## Requirements

### Requirement: A thumbnail shows a placeholder frame while its image loads

While a gallery tile's thumbnail image has not finished loading, the tile SHALL render a placeholder frame that matches the tile's square dimensions, instead of a blank or broken image. Once the image finishes loading, the placeholder SHALL be replaced by the loaded thumbnail within the same frame.

<!-- focused-spec:id=gallery-thumbnail-placeholder.placeholder-while-loading -->
#### Scenario: Placeholder shown before the image loads

- **WHEN** a gallery tile's thumbnail image has not finished loading
- **THEN** the tile renders a placeholder frame matching the tile dimensions, not a blank or broken image

<!-- focused-spec:id=gallery-thumbnail-placeholder.placeholder-replaced -->
#### Scenario: Placeholder replaced by the loaded image

- **WHEN** a gallery tile's thumbnail image finishes loading
- **THEN** the placeholder is removed and the loaded thumbnail is shown within the same tile frame

<!-- focused-spec:id=gallery-thumbnail-placeholder.placeholder-cleared-on-error -->
#### Scenario: Placeholder cleared when the image fails to load

- **WHEN** a gallery tile's thumbnail image fails to load
- **THEN** the placeholder is removed so the tile does not remain stuck in a loading state

### Requirement: A thumbnail without a source keeps the no-preview fallback

A gallery tile that has no thumbnail source SHALL render the existing "no preview" fallback rather than a placeholder frame or a broken image.

<!-- focused-spec:id=gallery-thumbnail-placeholder.no-source-fallback -->
#### Scenario: No-preview fallback for a missing source

- **WHEN** a gallery tile has no thumbnail source
- **THEN** the tile renders the no-preview fallback and no loading placeholder