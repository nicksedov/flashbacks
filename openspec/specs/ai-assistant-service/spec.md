# ai-assistant-service Specification

## Purpose

The AI Assistant — conversations, the agent loop, provider chat clients and tool
orchestration — runs as its own backend microservice that owns the conversation
data, registers itself in the service registry, resolves its peers through
discovery and is reached by `core` as a discovered peer while the public chat API
stays unchanged for the webapp.

## Requirements

### Requirement: Conversations are owned by the assistant service

The AI Assistant SHALL run as a standalone backend microservice that persists
conversations and their messages itself, and that serves the chat API. No other
service SHALL read or write the conversation tables, so conversation state has
exactly one owner.

<!-- focused-spec:id=ai-assistant-service.conversations-owned-by-assistant -->
#### Scenario: A conversation created through the chat API is stored by the assistant

- **WHEN** a client creates a conversation through the chat API
- **THEN** the conversation row is written by the assistant service into the conversation tables

<!-- focused-spec:id=ai-assistant-service.core-stops-touching-conversations -->
#### Scenario: Core no longer migrates or queries the conversation tables

- **WHEN** the `core` service starts and builds its database schema
- **THEN** its migration list contains no conversation or conversation-message model

### Requirement: The public chat contract is preserved behind core

`core` SHALL expose the same `/api/chat/*` endpoints it exposes today — method,
path, request and response JSON fields, and the server-sent event stream — while
forwarding them to the assistant service, so the webapp and the `core` OpenAPI
contract need no change.

<!-- focused-spec:id=ai-assistant-service.chat-sse-relayed-through-core -->
#### Scenario: Streaming chat events reach the client through core unchanged

- **WHEN** a client posts a message to `/api/chat/conversations/:id/messages` and the assistant streams agent events
- **THEN** `core` relays every `data: {...}` event line to the client with unchanged JSON fields

<!-- focused-spec:id=ai-assistant-service.chat-dto-fields-unchanged -->
#### Scenario: Conversation responses keep their JSON field names

- **WHEN** a client lists conversations through `core`
- **THEN** each conversation object carries the unchanged camelCase fields `id`, `imagePath`, `title`, `summary`, `tokenCount`, `maxTokens`, `language`, `createdAt`, `updatedAt`

### Requirement: Conversation history written before the move stays readable

The assistant SHALL store conversations in the existing tables and columns, and
SHALL return stored assistant messages with their tool calls merged with the tool
results that follow them, so history created by `core` renders exactly as before
after the move.

<!-- focused-spec:id=ai-assistant-service.existing-history-still-renders -->
#### Scenario: A conversation stored by core loads through the assistant with its tool results

- **WHEN** a conversation row and its messages written before the extraction are requested through the assistant's message endpoint
- **THEN** the assistant message carries its tool calls with the tool results folded in, and the image paths of search-like results are preserved

### Requirement: The assistant registers itself in the service registry

The assistant SHALL register itself with the service registry under the service
name `assistant`, advertising its host, port, base path, health path and version
under a time-to-live lease, and SHALL keep that lease alive while it runs, so
peers discover it through the registry instead of a static URL.

<!-- focused-spec:id=ai-assistant-service.assistant-registers-in-registry -->
#### Scenario: The assistant registration is discoverable

- **WHEN** the assistant starts with the registry bootstrap variables set
- **THEN** discovery for the service name `assistant` returns the assistant's advertised address

<!-- focused-spec:id=ai-assistant-service.assistant-registration-heartbeat -->
#### Scenario: The assistant registration stays alive

- **WHEN** the registered assistant keeps running and refreshing its lease
- **THEN** its registration remains present in discovery instead of expiring

### Requirement: Core resolves the assistant through service discovery

`core` SHALL resolve the assistant's base URL from registry discovery and SHALL
use the configured bootstrap address only when the registry cannot answer, so
moving the assistant to another address needs no `core` redeploy.

<!-- focused-spec:id=ai-assistant-service.core-proxies-to-discovered-assistant -->
#### Scenario: A chat request is proxied to the registered assistant address

- **WHEN** the registry reports an assistant instance and a client calls a `/api/chat/*` endpoint on `core`
- **THEN** `core` forwards the request to that registry-registered address

<!-- focused-spec:id=ai-assistant-service.core-bootstrap-fallback -->
#### Scenario: An unreachable registry falls back to the bootstrap address

- **WHEN** the registry cannot answer discovery while `core` resolves the assistant
- **THEN** `core` uses the configured bootstrap assistant address

### Requirement: The assistant resolves its tool peers through service discovery

The assistant SHALL resolve the base URLs of `core`, `exif` and `websearch` from
registry discovery, so its tool calls follow the peers' registered instances
rather than a static address.

<!-- focused-spec:id=ai-assistant-service.assistant-uses-discovered-peer -->
#### Scenario: A tool call uses the registered peer address

- **WHEN** the registry reports an `exif` instance and the assistant executes an EXIF tool
- **THEN** the tool call is sent to that registry-registered address

### Requirement: Conversation image context travels with each tool call

The image a conversation refers to SHALL be bound per request when a tool is
executed, so a search tool excludes that image for the request that owns it and
concurrent conversations never see each other's image.

<!-- focused-spec:id=ai-assistant-service.tool-image-context-per-request -->
#### Scenario: Concurrent conversations exclude their own image only

- **WHEN** two conversations bound to different image paths execute a search tool at the same time
- **THEN** each tool call excludes the image of its own conversation and never the other conversation's

### Requirement: Chat LLM configuration is read from core's internal service API

The assistant SHALL obtain the active chat instrument (provider, API address,
credentials, model) and the resolved token budget from `core`'s internal service
API, so it never reads core-owned LLM settings tables.

<!-- focused-spec:id=ai-assistant-service.chat-config-from-core -->
#### Scenario: The assistant runs the chat instrument configured in core

- **WHEN** `core` reports an active chat instrument with provider and model and a client sends a chat message
- **THEN** the assistant calls that provider with that model

### Requirement: Internal service endpoints require the service token

The assistant's chat API and `core`'s internal service API SHALL accept only
requests that carry the inter-service token stored in the registry, so the
internal endpoints are unusable without it even inside the shared network.

<!-- focused-spec:id=ai-assistant-service.internal-endpoint-rejects-missing-token -->
#### Scenario: A request without the service token is rejected

- **WHEN** a request reaches the assistant chat API without the inter-service token
- **THEN** the assistant rejects it with an unauthorized response

### Requirement: Chat endpoints degrade explicitly when the assistant is unavailable

When the assistant cannot be reached, `core` SHALL answer the chat endpoints with
an explicit service-unavailable error instead of hanging or answering as if the
conversation had no messages, so the webapp can show a localized failure.

<!-- focused-spec:id=ai-assistant-service.assistant-down-returns-503 -->
#### Scenario: An unreachable assistant produces a service-unavailable response

- **WHEN** a client calls a `/api/chat/*` endpoint while the assistant cannot be reached
- **THEN** `core` responds with status 503 and an error message localized in English and Russian

### Requirement: The assistant health endpoint reports readiness

The assistant SHALL expose a health endpoint that reports whether its own
database connection is usable, so orchestrators can gate `core` on the assistant
being ready to serve.

<!-- focused-spec:id=ai-assistant-service.health-ready -->
#### Scenario: Health reports ready with a usable database

- **WHEN** the assistant's database connection answers
- **THEN** its health endpoint returns a success status

<!-- focused-spec:id=ai-assistant-service.health-database-unavailable -->
#### Scenario: Health fails when the database is unavailable

- **WHEN** the assistant cannot reach its database
- **THEN** its health endpoint returns an error status

### Requirement: The assistant's system prompt directs web search use

The assistant SHALL include a guideline in its system prompt that routes current or external information questions to `web_search` and forbids claiming that it cannot search the web whenever the tool provider lists `web_search`; questions about the user's photo collection keep using the library tools.

<!-- focused-spec:id=ai-assistant-service.system-prompt-web-search-routing -->
#### Scenario: The system prompt directs the model to search the web

- **WHEN** the assistant builds its system prompt while the tool provider lists `web_search`
- **THEN** the prompt tells the model to use `web_search` for current or external information and never to claim it cannot search the web

### Requirement: The assistant's system prompt prescribes web result presentation

The assistant SHALL instruct the model in its system prompt to present each web search result with its title, URL and snippet and to cite the URLs it used, alongside the library-results guideline that lists images with their paths and key metadata.

<!-- focused-spec:id=ai-assistant-service.system-prompt-web-result-presentation -->
#### Scenario: The system prompt prescribes how web results are presented

- **WHEN** the assistant builds its system prompt
- **THEN** the prompt instructs the model to present web search results as title, URL and snippet with the cited URLs
