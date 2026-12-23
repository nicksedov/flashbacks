# Spec Delta

## ADDED Requirements

### Requirement: A reloaded conversation renders the same tool results and thumbnails

When conversation history is loaded from the server, each assistant message
that invoked tools SHALL carry the merged tool-call entries — name and result
of every tool it invoked — in the same shape the live streaming session
builds, so tool summaries and result thumbnails render identically after a
reload.

<!-- focused-spec:id=ai-chat-image-navigation.history-merges-tool-results -->
#### Scenario: Reloaded tool calls carry their results

- **WHEN** a conversation whose assistant message invoked a search tool is loaded from history
- **THEN** the assistant message's tool-call entries contain the tool result and the message renders its tool summary and result thumbnails

### Requirement: Assistant messages without renderable content are not shown

An assistant message whose text content is empty and which has no tool calls
with a result SHALL NOT be rendered as a bubble. This SHALL NOT affect the
streaming "thinking" indicator shown while a response is still being streamed.

<!-- focused-spec:id=ai-chat-image-navigation.empty-assistant-bubble-hidden -->
#### Scenario: An empty reloaded assistant message renders no bubble

- **WHEN** a loaded conversation contains an assistant message with empty content and no tool calls with results
- **THEN** no message bubble is rendered for that message

### Requirement: Result thumbnails render for every file that still resolves to a thumbnail

Result thumbnails in a chat message SHALL be rendered for every referenced
file whose thumbnail can be resolved, including from the thumbnail cache when
the full-size file no longer exists. Files that resolve to no thumbnail
SHALL be omitted from the thumbnail row rather than rendered as empty tiles.

<!-- focused-spec:id=ai-chat-image-navigation.thumbnails-for-resolvable-files -->
#### Scenario: Thumbnails render for files that still resolve

- **WHEN** a chat message lists result files and at least one of them still resolves to a thumbnail
- **THEN** a thumbnail is rendered for every result file that resolves, and no tile is rendered for a file that does not