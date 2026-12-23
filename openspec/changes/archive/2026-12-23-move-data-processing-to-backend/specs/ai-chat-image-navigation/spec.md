# ai-chat-image-navigation — Spec Delta

## MODIFIED Requirements

### Requirement: A reloaded conversation renders the same tool results and thumbnails

When conversation history is loaded from the server, each assistant message
that invoked tools SHALL carry the merged tool-call entries — name and result
of every tool it invoked — in the same shape the live streaming session builds,
so tool summaries and result thumbnails render identically after a reload.
Result image paths SHALL be delivered by the server as structured data with
the tool-call entries, in both streamed events and loaded history.

#### Scenario: Reloaded tool calls carry their results

- **WHEN** a conversation whose assistant message invoked a search tool is
  loaded from history
- **THEN** the assistant message's tool-call entries contain the tool result
  and the structured list of result image paths, and the message renders its
  tool summary and result thumbnails from them

#### Scenario: Streaming delivers structured result paths

- **WHEN** a search tool finishes during a streamed assistant response
- **THEN** the streamed tool result carries the result image paths as a
  structured list, and the client renders the message's thumbnails without
  parsing the tool result payload

## ADDED Requirements

### Requirement: The client does not interpret tool result payloads

The chat client SHALL NOT parse tool result payloads to discover referenced
image paths, and SHALL NOT identify search tools by name to extract paths from
their results. Image paths referenced by a message come only from the
structured result data the server delivers for that message.

#### Scenario: Unknown tool shapes render without paths

- **WHEN** an assistant message contains a tool result whose payload does not
  match any documented result schema and the server delivered no structured
  result paths for it
- **THEN** the message renders its tool summary without a thumbnail row and
  no parsing error surfaces to the user

#### Scenario: Thumbnail row comes from structured paths

- **WHEN** the server delivers structured result image paths for an assistant
  message
- **THEN** the message's thumbnail row is rendered from exactly those paths,
  preserving their order and duplicates rules of the result set