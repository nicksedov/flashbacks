# Proposal

## Why

The assistant's system prompt still describes it only as an image-collection
helper. The `web_search` tool from the `websearch` MCP service is already
listed to the model by the tool provider, but nothing in the prompt tells the
model to use it for current or external information or how to present its
results — so the model can answer that it cannot search the web, and the
existing "images with paths and key metadata" guideline conflates web hits with
library images. The prompt guidance is captured as a spec requirement so it
stays verified.

## What Changes

- Record the web-search prompt guidance as a requirement of the
  `ai-assistant-service` capability.
- The assistant's system prompt identity line says it can look up current or
  external information on the web; the guidelines route library questions to
  the library tools and current/external questions to `web_search`, forbid
  claiming web search is unavailable when `web_search` is listed, and split the
  result-presentation rule into library results (image paths and key metadata)
  and web results (title, URL, snippet, cited URLs).
- Split the prompt test coverage into two focused tests, one per new scenario,
  and bind them as evidence.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ai-assistant-service`: new requirement "The assistant's system prompt guides
  web search use" with two scenarios — web-search routing guidance and web
  result presentation.

## Non-goals

- No change to the agent loop, the MCP tool provider, the `websearch` service or
  any tool description.
- No change to the conversation summarization prompts.
- No inject of the current date into the prompt; `web_search`'s `timeRange`
  still relies on the user's wording.
- No chat API, DTO, OpenAPI/MCP contract or i18n change.

## Impact

- `backend/assistant/internal/application/agent/agent.go` —
  `buildSystemPrompt` guidelines.
- `backend/assistant/internal/application/agent/agent_test.go` — prompt tests.
- `.focused-spec/evidence.yaml` — two new evidence bindings in scope `current`.
- `openspec/specs/ai-assistant-service/spec.md` — the new requirement after
  sync.
