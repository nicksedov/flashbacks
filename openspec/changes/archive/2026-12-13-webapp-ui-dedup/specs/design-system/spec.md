# Spec Delta

## ADDED Requirements

### Requirement: Collection screens share one list-state composition

Every collection screen SHALL render its initial-load skeleton, error banner,
empty state, scroll sentinel and end-of-list footer as one shared composition, so
loading, failure, empty and end-of-list treatment is identical wherever a
paginated collection is shown. A screen SHALL NOT hand-roll its own combination
of those states.

<!-- focused-spec:id=design-system.list-state-shared -->
#### Scenario: Empty collection screens render the same state structure

- **WHEN** the gallery "All images" view and the OCR documents view both hold no items after loading
- **THEN** both render the shared empty-state structure (icon, title, optional hint, centred padding) instead of bespoke per-screen markup

<!-- focused-spec:id=design-system.list-state-loading-skeleton -->
#### Scenario: Initial collection load renders skeletons

- **WHEN** a paginated collection screen has not finished its first load
- **THEN** it renders the shared skeleton placeholders used by the other collection screens, not an ad-hoc spinner or plain text

<!-- focused-spec:id=design-system.list-state-error-banner -->
#### Scenario: A failed collection load shows the shared error banner

- **WHEN** a paginated collection screen's page request fails
- **THEN** it renders the shared error banner with the failure message and keeps the collection area usable

### Requirement: Grouped image sections share one grid layout

Grouped image collections — folder-grouped gallery, EXIF groups, calendar date
groups and trash date groups — SHALL render through one shared section-grid
primitive: the same section-header structure and the same responsive column
definition per breakpoint. A new grouped collection SHALL NOT copy the column
class list into its own component.

<!-- focused-spec:id=design-system.section-grid-same-columns -->
#### Scenario: Folder groups and trash groups use identical grid columns

- **WHEN** the folder-grouped gallery and the trash date groups render at the same viewport width
- **THEN** both image grids use the identical responsive column set at every breakpoint

<!-- focused-spec:id=design-system.section-grid-same-header -->
#### Scenario: Group headers share one structure

- **WHEN** two grouped image collections show a section header with an icon, a label and an item count
- **THEN** both headers use the same element structure and spacing, differing only in icon, label and count text

### Requirement: Destructive confirmations share one dialog contract

Every destructive confirmation — single-file delete, permanent delete and bulk
delete — SHALL render the same dialog contract: a title, a description naming the
affected items, a neutral cancel action, a `destructive` confirm action, and both
actions disabled while the operation is in flight. Destructive flows SHALL NOT
inline their own dialog markup beside the shared primitives.

<!-- focused-spec:id=design-system.confirm-single-delete-shared -->
#### Scenario: Single-file delete uses the shared confirmation

- **WHEN** the user asks to delete one image from the EXIF tab and from the gallery tab
- **THEN** both flows open the same confirmation dialog structure with the same labels and a destructive confirm button

<!-- focused-spec:id=design-system.confirm-permanent-delete-shared -->
#### Scenario: Permanent delete uses the shared confirmation

- **WHEN** the user confirms a deletion while the trash directory is unavailable
- **THEN** a confirmation dialog with the permanent-delete wording is shown before any file is removed

<!-- focused-spec:id=design-system.confirm-actions-disabled-in-flight -->
#### Scenario: Confirmation actions are disabled during the delete

- **WHEN** a confirmed deletion request is still in flight
- **THEN** both the cancel and confirm actions of the dialog are disabled
