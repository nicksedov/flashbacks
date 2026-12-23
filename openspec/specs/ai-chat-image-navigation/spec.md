# ai-chat-image-navigation Specification

## Purpose

Defines how the user opens images referenced by AI assistant search results
directly from the lightbox chat, and how they return to the image the
conversation belongs to, without leaving the lightbox or changing the host
view's selection.

Terminology: the **original image** is the image the lightbox was opened for —
the host view's `imagePath`. The AI conversation and the other lightbox tabs
stay bound to it while a result image is previewed from the chat.

## Requirements

### Requirement: Chat result thumbnails open the selected image

Each result thumbnail tile rendered in an assistant message of the lightbox
chat SHALL be an interactive control; activating it SHALL display that result
image in the lightbox image stage instead of the original image. The initial
display cap of eight tiles SHALL remain unchanged; the "+N" overflow indicator
is governed by its own requirement below.

<!-- focused-spec:id=ai-chat-image-navigation.thumbnail-opens-image -->
#### Scenario: Activating a search-result thumbnail shows that image

- **WHEN** the user activates a thumbnail tile of an image listed in an assistant message's search result
- **THEN** the lightbox image stage displays that image while the chat panel keeps showing the conversation

### Requirement: A previewed result offers a return to the original image

While a result image opened from a chat thumbnail is displayed, the chat panel
SHALL show a return control; while the original image is displayed, the chat
panel SHALL show no return control. Activating the thumbnail of the original
image itself SHALL NOT count as previewing a result.

<!-- focused-spec:id=ai-chat-image-navigation.return-control-appears -->
#### Scenario: The return control appears after a result is opened

- **WHEN** the user activates a chat thumbnail of an image other than the original image
- **THEN** the chat panel shows the return control

<!-- focused-spec:id=ai-chat-image-navigation.return-control-absent -->
#### Scenario: No return control while the original image is displayed

- **WHEN** the lightbox displays the original image with no result preview open
- **THEN** the chat panel shows no return control

<!-- focused-spec:id=ai-chat-image-navigation.return-control-absent-for-original-thumbnail -->
#### Scenario: Activating the original image's own thumbnail offers no return

- **WHEN** the user activates a chat thumbnail whose image is the original image
- **THEN** the chat panel shows no return control

### Requirement: Activating the return control restores the original image

Activating the return control SHALL restore the original image in the image
stage, remove the return control, and move keyboard focus into the chat message
list so focus is not lost when the control unmounts.

<!-- focused-spec:id=ai-chat-image-navigation.return-restores-original -->
#### Scenario: Returning restores the original image

- **WHEN** a result image is displayed and the user activates the return control
- **THEN** the image stage displays the original image again

<!-- focused-spec:id=ai-chat-image-navigation.return-control-removed -->
#### Scenario: The return control is removed after returning

- **WHEN** a result image is displayed and the user activates the return control
- **THEN** the chat panel no longer shows the return control

<!-- focused-spec:id=ai-chat-image-navigation.return-moves-focus -->
#### Scenario: Returning moves focus into the message list

- **WHEN** a result image is displayed and the user activates the return control
- **THEN** keyboard focus is inside the chat message list

### Requirement: The chat keeps referring to the original image while a result is previewed

While a result image is displayed, the chat message composer and suggestion
chips SHALL be disabled, and the chat panel SHALL show a hint stating that the
conversation still refers to the original image.

<!-- focused-spec:id=ai-chat-image-navigation.preview-disables-composer -->
#### Scenario: The composer is disabled while a result is previewed

- **WHEN** a result image is displayed
- **THEN** the chat message composer and suggestion chips are disabled

<!-- focused-spec:id=ai-chat-image-navigation.preview-shows-hint -->
#### Scenario: The chat explains it still refers to the original image

- **WHEN** a result image is displayed
- **THEN** the chat panel shows a hint that the conversation still refers to the original image

### Requirement: Result viewing stays local to the lightbox session

Opening a result image from a chat thumbnail SHALL NOT change the host view's
selected image, the host navigation order, or the conversation's message
history. The preview SHALL be discarded when the host image changes, when the
lightbox closes, or when the result image cannot be shown even from the
thumbnail cache.

<!-- focused-spec:id=ai-chat-image-navigation.host-selection-unchanged -->
#### Scenario: Host selection is unchanged while a result is displayed

- **WHEN** a result image is displayed
- **THEN** no host navigation callback (previous, next, or close) has been invoked

<!-- focused-spec:id=ai-chat-image-navigation.conversation-preserved -->
#### Scenario: Conversation messages stay visible while a result is displayed

- **WHEN** a result image is displayed
- **THEN** the conversation's messages remain rendered in the chat panel

<!-- focused-spec:id=ai-chat-image-navigation.preview-discarded-on-image-change -->
#### Scenario: A new host image discards the preview

- **WHEN** the host view changes the lightbox's image while a result image is displayed
- **THEN** the image stage displays the new host image and no return control is shown

<!-- focused-spec:id=ai-chat-image-navigation.preview-discarded-on-close -->
#### Scenario: Closing the lightbox discards the preview

- **WHEN** the lightbox is closed while a result image is displayed and reopened for the same image
- **THEN** the image stage displays the original image and no return control is shown

<!-- focused-spec:id=ai-chat-image-navigation.preview-discarded-on-load-error -->
#### Scenario: A result with no usable thumbnail falls back to the original

- **WHEN** the preview image fails to load and its cached thumbnail cannot be shown either
- **THEN** the image stage displays the original image and no return control is shown

### Requirement: A previewed result stays visible from its cached thumbnail when the full image fails to load

When the full-size preview image fails to load, the lightbox SHALL keep the
preview open and display the result's cached thumbnail in the image stage,
keeping the notification and the return control visible. The preview SHALL be
discarded only when no cached thumbnail can be shown either.

<!-- focused-spec:id=ai-chat-image-navigation.preview-falls-back-to-thumbnail -->
#### Scenario: A failing full-size preview stays open with the cached thumbnail

- **WHEN** the user activates a result thumbnail and the full-size preview image fails to load
- **THEN** the image stage displays that result's cached thumbnail and the notification and return control stay visible

### Requirement: Host image navigation is suspended while a result is previewed

While a result image is displayed, the lightbox SHALL hide its host
previous/next chevrons and ignore the left/right arrow keys, so the host image
is not changed behind the preview.

<!-- focused-spec:id=ai-chat-image-navigation.preview-hides-chevrons -->
#### Scenario: Chevrons are hidden while a result is displayed

- **WHEN** a result image is displayed in a lightbox whose host view offers more than one image
- **THEN** the host previous/next chevrons are hidden

<!-- focused-spec:id=ai-chat-image-navigation.preview-ignores-arrow-keys -->
#### Scenario: Arrow keys do not navigate the host while a result is displayed

- **WHEN** a result image is displayed and the user presses the left or right arrow key
- **THEN** the host navigation callbacks are not invoked and the result image stays displayed

### Requirement: A previewed result is shown even when an enhancement comparison is pending

When an image enhancement for the original image is awaiting a decision,
activating a chat thumbnail SHALL show the result image instead of the
enhancement comparison; returning to the original image SHALL show the pending
comparison again.

<!-- focused-spec:id=ai-chat-image-navigation.preview-precedes-comparison -->
#### Scenario: A result replaces the pending enhancement comparison

- **WHEN** an enhancement comparison is pending for the original image and the user activates a chat thumbnail
- **THEN** the image stage shows the result image instead of the comparison

<!-- focused-spec:id=ai-chat-image-navigation.return-restores-comparison -->
#### Scenario: Returning restores the pending enhancement comparison

- **WHEN** a result image is displayed while an enhancement comparison is pending for the original image and the user activates the return control
- **THEN** the image stage shows the pending enhancement comparison again

### Requirement: The conversation image is excluded from search results

When the AI assistant searches for similar images inside a conversation, the
search results SHALL NOT include the image the conversation belongs to. The
original image is never presented as a similar match.

<!-- focused-spec:id=ai-chat-image-navigation.search-excludes-conversation-image -->
#### Scenario: Similar-image search never returns the conversation's own image

- **WHEN** the assistant runs a semantic search for images similar to the conversation's image
- **THEN** the result list does not contain the conversation's own image path

### Requirement: The result overflow control reveals the remaining thumbnails

When an assistant message lists more result images than the eight-tile initial
display cap, the chat SHALL render a clickable overflow control in place of the
tile cap. Activating it SHALL reveal the remaining result thumbnails inline in
the same message, and while the list is expanded the control SHALL collapse it
back to the first eight tiles.

<!-- focused-spec:id=ai-chat-image-navigation.overflow-expands-results -->
#### Scenario: The overflow control reveals the remaining result thumbnails

- **WHEN** an assistant message lists more than eight result images and the user activates the overflow control
- **THEN** the remaining result thumbnails are rendered inline in the same message

<!-- focused-spec:id=ai-chat-image-navigation.overflow-collapses-results -->
#### Scenario: The expanded control collapses the result list again

- **WHEN** the result list is expanded via the overflow control and the user activates the control again
- **THEN** only the first eight result thumbnails are rendered

### Requirement: A reloaded conversation renders the same tool results and thumbnails

When conversation history is loaded from the server, each assistant message
that invoked tools SHALL carry the merged tool-call entries — name and result
of every tool it invoked — in the same shape the live streaming session builds,
so tool summaries and result thumbnails render identically after a reload.
Result image paths SHALL be delivered by the server as structured data with
the tool-call entries, in both streamed events and loaded history.

<!-- focused-spec:id=ai-chat-image-navigation.history-merges-tool-results -->
#### Scenario: Reloaded tool calls carry their results

- **WHEN** a conversation whose assistant message invoked a search tool is loaded from history
- **THEN** the assistant message's tool-call entries contain the tool result and the structured list of result image paths, and the message renders its tool summary and result thumbnails from them

<!-- focused-spec:id=ai-chat-image-navigation.stream-delivers-structured-paths -->
#### Scenario: Streaming delivers structured result paths

- **WHEN** a search tool finishes during a streamed assistant response
- **THEN** the streamed tool result carries the result image paths as a structured list, and the client renders the message's thumbnails without parsing the tool result payload

### Requirement: Assistant messages without renderable content are not shown

An assistant message whose text content is empty and which has no tool calls
with a result SHALL NOT be rendered as a bubble. This SHALL NOT affect the
streaming "thinking" indicator shown while a response is still being streamed.

<!-- focused-spec:id=ai-chat-image-navigation.empty-assistant-bubble-hidden -->
#### Scenario: An empty reloaded assistant message renders no bubble

- **WHEN** a loaded conversation contains an assistant message with empty content and no tool calls with results
- **THEN** no message bubble is rendered for that message

### Requirement: The client does not interpret tool result payloads

The chat client SHALL NOT parse tool result payloads to discover referenced
image paths, and SHALL NOT identify search tools by name to extract paths from
their results. Image paths referenced by a message come only from the
structured result data the server delivers for that message.

<!-- focused-spec:id=ai-chat-image-navigation.unknown-tool-shapes-render-without-paths -->
#### Scenario: Unknown tool shapes render without paths

- **WHEN** an assistant message contains a tool result whose payload does not match any documented result schema and the server delivered no structured result paths for it
- **THEN** the message renders its tool summary without a thumbnail row and no parsing error surfaces to the user

<!-- focused-spec:id=ai-chat-image-navigation.thumbnail-row-from-structured-paths -->
#### Scenario: Thumbnail row comes from structured paths

- **WHEN** the server delivers structured result image paths for an assistant message
- **THEN** the message's thumbnail row is rendered from exactly those paths, preserving their order and duplicates rules of the result set

### Requirement: Result thumbnails render for every file that still resolves to a thumbnail

Result thumbnails in a chat message SHALL be rendered for every referenced
file whose thumbnail can be resolved, including from the thumbnail cache when
the full-size file no longer exists. Files that resolve to no thumbnail
SHALL be omitted from the thumbnail row rather than rendered as empty tiles.

<!-- focused-spec:id=ai-chat-image-navigation.thumbnails-for-resolvable-files -->
#### Scenario: Thumbnails render for files that still resolve

- **WHEN** a chat message lists result files and at least one of them still resolves to a thumbnail
- **THEN** a thumbnail is rendered for every result file that resolves, and no tile is rendered for a file that does not