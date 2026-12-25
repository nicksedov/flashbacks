# Design

## Context

See [`proposal.md`](proposal.md) — Why. The current state that shapes the
approach:

- The assistant lives in [`backend/core`](../../../backend/core): agent loop in
  `internal/application/agent`, provider chat clients in
  `internal/infrastructure/llm`, the tool provider is
  `internal/infrastructure/mcpserver` (an in-process MCP server over the same
  `*gorm.DB` and the same LLM factory), and `internal/interfaces/handler/handlers_chat.go`
  serves the five `/api/chat/*` routes with SSE streaming.
- Conversations live in `core`'s auto-migrated tables `conversations` and
  `conversation_messages` (`internal/domain/conversation.go`).
- `core` already resolves its peers through the registry:
  `di.ProvideExifClient`, `ProvideFacesClient`, `ProvideOCRClient`,
  `ProvideExifAgent`, `ProvideWebSearchAgent` all use
  `registrybootstrap.NewResolver(name, bootstrapURL)`; `websearch` is the
  reference for a small Go service that self-registers
  ([`backend/websearch/internal/infrastructure/registrybootstrap/bootstrap.go`](../../../backend/websearch/internal/infrastructure/registrybootstrap/bootstrap.go)).
- `core`'s MCP server holds two tool families: core-owned tools (image VL
  actions, search over core tables) and delegated EXIF/websearch tools
  (`agent.ExifAgent`, `agent.WebSearchAgent`). Its search tools exclude the
  conversation's image through the process-global `SetCurrentImagePath`.
- The webapp calls only `core` (`webapp/src/hooks/useChatAgent.ts`) and the
  contract is [`docs/api-contracts/core.yaml`](../../../docs/api-contracts/core.yaml).

## Goals / Non-Goals

- Move exactly the conversational assistant: chat API, conversations, agent
  loop, provider chat clients, tool orchestration.
- Keep the webapp, the `/api/chat/*` contract and the SSE event shapes
  byte-compatible.
- Give the assistant a registry identity and discovery wiring like every other
  peer; no static peer URL becomes load-bearing.
- Keep `core` the only public API and the only session authority.

Not in this design: `/api/ai/action`, LLM OCR, tag scan, embeddings (stay in
`core`), any webapp change, and any change to the agent prompt, tool semantics
or conversation DTO shape.

## Decisions

### 1. `core` stays the API gateway and proxies `/api/chat/*`

`core` keeps the five routes behind its existing auth/CSRF/language middleware
and forwards them to the assistant with `http.Client` + streaming copy (flush
after each chunk; `text/event-stream` must not be buffered). Rationale: the
webapp contract, the OpenAPI document and the session/CSRF authority stay where
they are; the assistant never has to validate core sessions or expose CORS.
Alternative considered — the webapp calls the assistant directly: rejected, it
needs a new OpenAPI contract, nginx route, session validation against `core` and
a CORS policy; the proposal's Non-goals exclude webapp changes.

The proxy adds two internal headers derived from the authenticated session:
`X-User-ID` (the user the conversation belongs to) and `X-Service-Token`
(below). It forwards method, path, query, `Content-Type` and body, and relays the
status, `Content-Type` and streamed body back.

### 2. Conversations move to the assistant service, schema unchanged

`Conversation` / `ConversationMessage` models, their GORM tags and the
`conversations` / `conversation_messages` tables move to the assistant; `core`
removes the models from its auto-migration list and from `testutil`. No column,
index or constraint changes and no data migration: the assistant starts against
the existing tables and `AutoMigrate` is a no-op on them. Stored
`tool_calls` JSON keeps its current shape (`id`, `name`, `arguments`, `result`,
`imagePaths`), so the assistant's `ToolCall` type must unmarshal the rows written
by `core`.

### 3. The tool provider becomes a remote MCP client over three peers

The assistant's `ToolProvider` implementation calls MCP servers over HTTP:

| Peer | Endpoint | Tools |
|---|---|---|
| `core` | `POST /internal/v1/mcp` | core-owned tools (VL actions, search, cached metadata) |
| `exif` | `POST /exif/mcp` | EXIF tools |
| `websearch` | `POST /mcp` | `web_search` |

Tool definitions are discovered with MCP `tools/list` per peer at startup and
refreshed on the same interval as the peer watchers, cached in memory; a peer
that is down yields no tools from it instead of a hard startup failure.
`core`'s MCP server loses the `ExifAgent`/`WebSearchAgent` delegation (those
sub-agents move to the assistant), so its `/api/mcp` and
[`docs/mcp-contracts/core-mcp-tools.yaml`](../../../docs/mcp-contracts/core-mcp-tools.yaml)
keep core-owned tools only; EXIF and web-search tool contracts already exist in
their own files. The in-process `ToolProvider` interface stays as it is — only
the implementation changes — so the agent loop code moves unchanged.

### 4. The conversation image context is per request, not process-global

Today the agent calls `SetCurrentImagePath` on the in-process MCP server before
each tool round. Over HTTP that field would be shared by every user of `core`.
The assistant sends `X-Conversation-Image-Path` on each `tools/call` request to
`core`, and `core`'s MCP tools read the path from the request header
(`mcp.CallToolRequest.Extra.Header`) instead of the server field. The field and
its mutex are removed. Alternative considered — passing `image_path` as a tool
argument: rejected, it changes the tool schemas the LLM sees.

### 5. Chat LLM configuration comes from `core`'s internal service API

LLM instruments/providers and their model catalog are `core`-owned tables
(`llm_settings`, `llm_providers`, `llm_provider_models`) edited from the admin
UI. The assistant asks `core` for the resolved chat configuration:

```
GET /internal/v1/llm/chat
X-Service-Token: <service token>
→ 200 {"provider":{"alias":"...","name":"openai","apiUrl":"...","apiKey":"...","model":"..."},"maxTokens":131072}
→ 404 {"error":"no chat-capable provider configured"}   # no chat instrument
```

`core` computes `maxTokens` with the existing `resolveMaxTokens` logic
(`llm_provider_models` lookup plus the DeepSeek context-window fallback), so the
assistant never queries `llm_provider_models`; `ConversationService.ResolveModelMaxTokens`
is removed from the assistant and the handler's DeepSeek fallback moves into
`core`. The assistant caches the answer for at most 60 s to keep the per-message
hop cheap; a `404` maps to the existing "LLM has no chat support" error path.

### 6. Inter-service token

Both directions of the internal API are authenticated with a shared token read
from the registry secret `service_token` (`core` and `assistant` entries hold
the same value; seeded from a single seed-env variable). `core` rejects an
`/internal/v1/*` call whose `X-Service-Token` does not match; the assistant
rejects a chat-API call whose `X-Service-Token` does not match. Network isolation
(`backend` network only, no published port) is the second layer, not the only
one. Missing secret disables the internal route's acceptance and logs a warning
— fail closed.

### 7. Registry wiring

- Assistant registers as `SERVICE_NAME=assistant` with the websearch bootstrap
  pattern (`REGISTRY_URL`, `REGISTRY_TOKEN`, `SERVICE_ID`, `SERVICE_HOST`,
  `SERVICE_VERSION`; registration advertises port `5179`, base path `/api`,
  health path `/health`). An empty `REGISTRY_URL` disables registration and
  keeps env/default peers — the same degradation every other service has.
- `core` gets `ASSISTANT_SERVICE_URL` (default `http://localhost:5179`) as a
  bootstrap value only and resolves `assistant` with
  `registrybootstrap.NewResolver("assistant", cfg.AssistantServiceURL)`, wired
  in `di/providers.go` next to the other clients.
- The assistant resolves `core`, `exif` and `websearch` with the same resolver
  (`CORE_SERVICE_URL`, `EXIF_SERVICE_URL`, `WEBSEARCH_SERVICE_URL` bootstrap
  defaults).
- Compose sets the container-network bootstrap fallbacks
  (`ASSISTANT_SERVICE_URL=http://flashbacks-assistant[-staging]:5179` on `core`,
  `CORE_SERVICE_URL=http://flashbacks-core[-staging]:5170` on the assistant) and
  makes `core` depend on the assistant being healthy, mirroring exif/ocr/faces.
- The seed files do **not** seed `ASSISTANT_SERVICE_URL` / `CORE_SERVICE_URL`,
  matching exif/ocr/websearch; discovery is the mechanism.

### 8. Assistant module layout and image

```
backend/assistant/
  go.mod                       # module assistant; replace registry => ../registry
  cmd/server/{main.go,app.go}
  internal/domain/             # Conversation, ConversationMessage
  internal/application/agent/  # agent loop, conversation service, exif/websearch sub-agents
  internal/infrastructure/
    config/                    # env + registry defaults
    database/                  # GORM connection + AutoMigrate of its two models
    llm/                       # chat-only provider clients + factory
    mcpclient/                 # remote MCP ToolProvider (tools/list, tools/call)
    registrybootstrap/         # registration + peer resolvers
  internal/interfaces/
    handler/                   # /api/chat/*, /health
    dto/                       # conversation/chat DTOs (camelCase, unchanged)
```

The assistant has its own `internal/infrastructure/llm` chat-completion package
(provider request/response marshalling and the factory), adapted from `core`'s
package: `core` keeps its package for VL/OCR/embedding/image-edit, which also
carries the `imaging` helpers. Unifying both in `backend/shared` is a follow-up
(see Non-goals) — `shared` is documented as a domain-types module and would drag
`imaging` into it.

`backend/Dockerfile` gains a `assistant` builder line (`go mod download` +
`go build`) and runtime stage (non-root user, `HEALTHCHECK` over `/health`).
Port `5179`; container names `flashbacks-assistant-staging` /
`flashbacks-assistant`.

### 9. Public API and documentation surfaces

- `/api/chat/*` stays in [`docs/api-contracts/core.yaml`](../../../docs/api-contracts/core.yaml)
  unchanged; the assistant's own routes are internal and get no OpenAPI file.
- `docs/mcp-contracts/core-mcp-tools.yaml` drops the EXIF/web-search tool
  entries.
- `docs/architecture.md`: service table (+ assistant, port), inter-service table
  (core → assistant, assistant → core/exif/websearch), ownership of
  `conversations`/`conversation_messages` moves to the assistant, and the
  registry paragraph stops listing only "core, exif, ocr, registry" (websearch
  and faces register too, and faces is resolved through discovery).

### 10. New-microservice workflow correction (§6.4 and the specs)

The step stops being a loose file list and gains the two mandatory system rules
plus the missing surfaces:

- **Registration rule**: the new service registers itself (`REGISTRY_URL`,
  `REGISTRY_TOKEN`, `SERVICE_NAME`, `SERVICE_ID`, `SERVICE_HOST`,
  `SERVICE_VERSION`, TTL lease, self-healing through the registry client); an
  empty `REGISTRY_URL` disables it.
- **Discovery rule**: every consumer resolves the new service with the registry
  resolver and a bootstrap fallback; a static peer URL outside the registry is
  not acceptable, and the compose `depends_on: service_healthy` ordering exists
  so the peer registered before the consumer resolves it.
- **Surfaces added to the table**: builder manifest `COPY`/`go mod download`,
  `SERVICE_NAME` in the compose block, the production seed file, aggregate
  `Makefile` targets (`build`, `test-all`, `lint-all`), `docs/architecture.md`,
  `openspec/config.yaml` (service/context list), `AGENTS.md` (project tree),
  the focused-spec runner entry for the new module, and the spec delta of
  `service-deployment`.
- Definition of done (§10) repeats the registry registration and discovery
  wiring so a change cannot be closed with the assets only partly updated.

## Evidence plan (planned at propose time)

Runner ids from [`.focused-spec/config.yaml`](../../../.focused-spec/config.yaml):
`go` (cwd `backend/core`), `pytest` (repo root), and the new `goassistant`
(`@focused-spec/runner-go`, `commandArgs: ["-C", "backend/assistant"]`) that this
change adds.

| Scenario id | Planned evidence |
|---|---|
| `ai-assistant-service.conversations-owned-by-assistant` | `goassistant::./internal/interfaces/handler::TestCreateConversationPersistsRow` |
| `ai-assistant-service.core-stops-touching-conversations` | `go::./internal/infrastructure/database::TestCoreMigrationsExcludeConversationTables` |
| `ai-assistant-service.chat-sse-relayed-through-core` | `go::./internal/interfaces/handler::TestChatProxyRelaysSSEEvents` |
| `ai-assistant-service.chat-dto-fields-unchanged` | `goassistant::./internal/interfaces/handler::TestListConversationsReturnsCamelCaseFields` |
| `ai-assistant-service.existing-history-still-renders` | `goassistant::./internal/interfaces/handler::TestGetMessagesMergesStoredToolResults` |
| `ai-assistant-service.assistant-registers-in-registry` | `goassistant::./internal/infrastructure/registrybootstrap::TestRegisterAdvertisesInstance` |
| `ai-assistant-service.assistant-registration-heartbeat` | `goassistant::./internal/infrastructure/registrybootstrap::TestRegisterStartsHeartbeat` |
| `ai-assistant-service.core-proxies-to-discovered-assistant` | `go::./internal/infrastructure/registrybootstrap::TestAssistantResolverUsesRegistryAddress` |
| `ai-assistant-service.core-bootstrap-fallback` | `go::./internal/infrastructure/registrybootstrap::TestAssistantResolverFallsBackToBootstrap` |
| `ai-assistant-service.assistant-uses-discovered-peer` | `goassistant::./internal/infrastructure/mcpclient::TestExifToolUsesDiscoveredPeer` |
| `ai-assistant-service.tool-image-context-per-request` | `go::./internal/infrastructure/mcpserver::TestConcurrentToolCallsUseOwnImagePath` |
| `ai-assistant-service.chat-config-from-core` | `goassistant::./internal/application/agent::TestAgentUsesCoreChatConfig` |
| `ai-assistant-service.internal-endpoint-rejects-missing-token` | `goassistant::./internal/interfaces/handler::TestChatAPIRejectsMissingServiceToken` |
| `ai-assistant-service.assistant-down-returns-503` | `go::./internal/interfaces/handler::TestChatProxyReturns503WhenAssistantDown` |
| `ai-assistant-service.health-ready` | `goassistant::./internal/interfaces/handler::TestHealthReportsReady` |
| `ai-assistant-service.health-database-unavailable` | `goassistant::./internal/interfaces/handler::TestHealthFailsWhenDatabaseUnavailable` |
| `service-deployment.workflow-registry-step` | `pytest::tests/deploy/test_service_deployment.py::test_workflow_states_registry_contract` |
| `service-deployment.workflow-surface-list-complete` | `pytest::tests/deploy/test_service_deployment.py::test_workflow_lists_every_new_service_surface` |
| `service-deployment.new-service-registers` | `goassistant::./internal/infrastructure/registrybootstrap::TestRegisterAdvertisesInstance` |
| `service-deployment.consumer-resolves-new-service` | `go::./internal/infrastructure/registrybootstrap::TestAssistantResolverUsesRegistryAddress` |
| `service-deployment.local-dev-manages-assistant` | `pytest::tests/deploy/test_service_deployment.py::test_dev_stack_manages_assistant` |
| `service-deployment.make-targets-for-assistant` | `pytest::tests/deploy/test_service_deployment.py::test_make_has_assistant_targets` |
| `service-deployment.assistant-image-healthcheck` | `pytest::tests/deploy/test_service_deployment.py::test_assistant_image_healthcheck_and_user` |

The registry entries themselves are deferred to the apply phase per the
focused-spec workflow.

## Migration Plan

1. Land the assistant module, the shared DTOs/agent move, the `core` proxy and
   the internal service API on one branch (this change). Nothing is deployed
   until both images are released together.
2. Deploy order: seed the registry (`assistant` config + `service_token` secret)
   → start the assistant (registers itself) → deploy `core` (proxy resolves the
   registered assistant) → `core` starts proxying chat. `core` still depends on
   `assistant` being healthy in compose.
3. Data: no migration — the assistant attaches to the existing tables.
4. Rollback: redeploy the previous `core` image, which still carries the
   in-process assistant and reads the same tables; the assistant container can be
   stopped. Rolling back only `core` is safe because the schema is unchanged.

## Risks / Trade-offs

- **Assistant down takes chat down** → `core` answers 503 with a localized error
  (no silent empty history), compose `depends_on` + healthcheck surface it at
  deploy time, and the assistant's own health reports its DB readiness.
- **Extra hop per message and per tool call** (core → assistant → core MCP) →
  the chat config is cached ≤ 60 s; tool calls are single HTTP requests with
  explicit timeouts and the agent already bounds tool rounds (`MaxToolRounds`).
- **Tool definitions depend on peer availability** → definitions are cached from
  the last successful `tools/list` and refreshed on the watcher interval; an
  unreachable peer simply contributes no tools and the agent answers without
  them.
- **Provider chat client code exists in both `core` and the assistant** → each
  service's tests pin its own request/response contract; unifying them in
  `backend/shared` is recorded as a follow-up rather than sneaked into this
  change.
- **`.roo/` deploy skills are gitignored** → their edits cannot be reviewed in
  the diff; §6.4 requires recording the verification command output
  (`docker compose config -q`, `bash -n`, `--dry-run`) in the apply report.
- **Stale docs drift back** → the workflow's new surface list is the single
  checklist, and `tests/deploy/test_service_deployment.py` asserts it.
