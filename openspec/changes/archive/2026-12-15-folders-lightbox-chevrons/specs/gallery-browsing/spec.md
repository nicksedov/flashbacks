# Spec Delta

## ADDED Requirements

### Requirement: Folder view photos open with lightbox navigation

Opening a photo thumbnail in the gallery Folders view SHALL give the unified
lightbox the ordered list of that folder's images currently on screen (in the
view's active sort order), so the lightbox offers previous/next chevrons and
left/right arrow navigation within that list. Photos opened without such a list
SHALL NOT offer navigation inherited from another view.

<!-- focused-spec:id=gallery-browsing.folders-lightbox-navigates -->
#### Scenario: A photo opened from a folder can be navigated

- **WHEN** the user opens a photo from a folder that displays more than one image and presses the next chevron
- **THEN** the lightbox shows the next image of that folder, following the order the folder view renders them

<!-- focused-spec:id=gallery-browsing.folders-lightbox-boundaries -->
#### Scenario: Chevrons respect the folder boundaries

- **WHEN** the user opens the first or the last image of the folder's rendered list
- **THEN** only the chevron that has a destination is shown, and the other side shows none

<!-- focused-spec:id=gallery-browsing.folders-lightbox-single-image -->
#### Scenario: A single-image folder offers no chevrons

- **WHEN** the user opens the only image of a folder
- **THEN** the lightbox shows no previous or next chevron

<!-- focused-spec:id=gallery-browsing.folders-lightbox-arrows -->
#### Scenario: Arrow keys navigate the folder's images

- **WHEN** the user has a photo opened from a folder and presses the left or right arrow key within the list bounds
- **THEN** the lightbox moves to the previous or next image of that folder

<!-- focused-spec:id=gallery-browsing.folders-lightbox-no-stale-list -->
#### Scenario: A view that supplies no image list offers no navigation

- **WHEN** a photo is opened by a view that does not supply its ordered image list, after a photo was opened from a view that did
- **THEN** the lightbox shows no chevrons instead of navigating the previous view's images
