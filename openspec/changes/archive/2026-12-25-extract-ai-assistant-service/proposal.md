# Proposal

## Why

`core` carries the entire AI Assistant stack — agent loop, conversation persistence,
LLM chat clients and the tool provider — even though the feature is a bounded,
independently deployable capability. Every assistant change forces a `core`
redeploy, and the assistant's provider-specific code lives inside `core`'s
internal packages where no other service can reuse it.

At the same time, the documented procedure for **creating a new microservice** is
incomplete in exactly the place that breaks a rollout: neither
[`docs/agent/sdd-workflow.md`](../../../docs/agent/sdd-workflow.md) §6.4 nor the
`service-deployment` spec requires the new service to **register itself in the
service registry** and requires every consumer to **resolve it through discovery**
instead of a static URL. A service that skips the registry compiles, deploys and
only fails at runtime when the consumer falls back to its bootstrap URL
(`http://localhost:<port>` inside its own container). Several other surfaces of a
new service are also missing from the checklist (builder manifest `COPY`/`go mod
download`, the production env seed, aggregate `make build|test-all|lint-all`
membership, `docs/architecture.md`, `openspec/config.yaml`, `AGENTS.md`), and
`core`'s own discovery wiring is undocumented in `docs/architecture.md`.

## What Changes

- **New Go microservice `backend/assistant`** (port 5179) that owns the AI
  Assistant:
  - conversation persistence (`conversations`, `conversation_messages` tables
    move from `core` to the assistant — it becomes their owner; schema and stored
    rows stay compatible);
  - the agent loop, conversation service, model-token summarisation, sub-agents
    (EXIF, web search) and provider chat clients (chat-completion path);
  - a remote MCP tool provider that aggregates tools from `core`, `exif` and
    `websearch` over their MCP endpoints instead of calling them in-process;
  - its own chat REST API (`/api/chat/*`) plus `/health`, reachable only on the
    internal `backend` network.
- **`core` keeps the public contract** (`/api/chat/*` in
  [`docs/api-contracts/core.yaml`](../../../docs/api-contracts/core.yaml)) and
  turns those five routes into a streaming reverse proxy to the assistant; the
  webapp, its OpenAPI contract and the chat UI are unchanged.
- **Registry wiring**: the assistant registers itself with the registry
  (`SERVICE_NAME=assistant`, TTL lease, self-healing) exactly like the other
  services; `core` resolves the assistant with discovery (`NewResolver`) with a
  bootstrap fallback; the assistant resolves `core`, `exif` and `websearch` the
  same way. `core` loses its `AGENT_MAX_CONVERSATION_TOKENS` and agent wiring.
- **Internal service API in `core`** for the assistant: the active chat LLM
  instrument (provider, model, API URL/key) and resolved max tokens, the MCP
  endpoint, and the current conversation image path per tool call (replacing the
  process-global `SetCurrentImagePath`), all authenticated with a service token
  from the registry.
- **Correct the new-microservice creation process**: `docs/agent/sdd-workflow.md`
  §6.4, the `service-deployment` delta spec, `docs/agent/go-services.md`,
  `docs/architecture.md`, `openspec/config.yaml` and `AGENTS.md` gain the
  registry self-registration + discovery-resolution requirement and the missing
  surfaces.
- **Deploy skills updated** for staging and production (`deploy-staging-backend`,
  `deploy-production-backend`): new image target, compose service block with
  registry bootstrap, consumer `depends_on`, seed entries, per-service version and
  change-detection path in the production script.
- **Local dev**: `scripts/dev.sh`, `Makefile`, `.env.example` and
  `docs/agent/go-services.md` manage/build/test the new service.

## Capabilities

### New Capabilities

- `ai-assistant-service`: the AI Assistant as an independent backend microservice
  — conversation ownership, agent tool execution across services, self
  registration and discovery by `core`, the unchanged public chat contract, and
  the degradation behaviour when the assistant, the registry or a tool peer is
  unavailable.

### Modified Capabilities

- `service-deployment`: the new-microservice workflow requirement is extended to
  mandate registry self-registration and discovery-based consumer wiring (never a
  static URL) and to enumerate the missing surfaces (builder manifest, production
  env seed, aggregate make targets, architecture/config docs).

## Impact

- **New module** `backend/assistant/` (Go module `assistant`, `replace
  github.com/flashbacks/registry => ../registry`), new `backend/Dockerfile`
  `assistant` stage, port `5179`.
- **`core`**: chat handlers become a proxy, agent/conversation/agent-DTO code is
  removed, `mcpserver` drops the EXIF/web-search delegation (it keeps the
  core-owned tools), `wire_gen.go` regenerated, new internal service routes, new
  registry config keys (`ASSISTANT_SERVICE_URL`, service token).
- **Contracts**: the public chat API and its camelCase JSON stay identical;
  [`docs/mcp-contracts/core-mcp-tools.yaml`](../../../docs/mcp-contracts/core-mcp-tools.yaml)
  is trimmed to core-owned tools (EXIF tools stay in `exif-mcp-tools.yaml`,
  web-search in `websearch-mcp-tools.yaml`).
- **Database**: `conversations` and `conversation_messages` change owner from
  `core` to `assistant`; no data migration is required.
- **Deploy**: staging + production compose, seeds and scripts; `.roo/` deploy
  skills (gitignored, operator-local) updated on the deploy host.
- **Docs**: `docs/agent/sdd-workflow.md`, `docs/agent/go-services.md`,
  `docs/architecture.md`, `AGENTS.md`, `openspec/config.yaml`.

## Non-goals

- `/api/ai/action` image AI actions, LLM OCR, tag scan and embedding backfill —
  they stay in `core`.
- Changing the webapp: chat hooks, types and UI stay as they are; the webapp
  still talks only to `core`.
- Reformatting or redesigning the chat API, conversation DTOs, SSE event shapes
  or the agent prompt/tool semantics.
- Sharing the provider LLM client code in `backend/shared/` (the assistant starts
  with its own chat-only client package; unifying it is a follow-up).
- `openspec/changes/websearch-integration` (pre-existing, unrelated in-progress
  change).
