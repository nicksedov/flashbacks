# Tasks

## 1. Assistant module scaffold

- [x] 1.1 Create `backend/assistant/go.mod` (module `assistant`, `replace github.com/flashbacks/registry => ../registry`, Go version matching `backend/websearch`) and `cmd/server/{main.go,app.go}`; verify `cd backend/assistant && go build ./...` passes.
- [x] 1.2 Add `internal/infrastructure/config` reading `ASSISTANT_PORT` (default `5179`), `DB_*`, `CORE_SERVICE_URL`, `EXIF_SERVICE_URL`, `WEBSEARCH_SERVICE_URL`, `AGENT_MAX_TOKENS`, `AGENT_MAX_TOOL_ROUNDS`, `AGENT_MAX_CONVERSATION_TOKENS` with `Defaults()`/`ApplyRegistry()` following `backend/websearch/internal/infrastructure/config`; verify `cd backend/assistant && go test ./... -count=1` passes with the config tests.
- [x] 1.3 Add `internal/infrastructure/database` opening the shared DB and auto-migrating only the assistant's models; verify the database test runs on in-memory SQLite and `go test ./... -count=1` passes.
- [x] 1.4 Add `internal/infrastructure/registrybootstrap` (copied from `backend/websearch`) that registers the instance under `SERVICE_NAME=assistant` with port `5179`, base path `/api`, health path `/health`, version from `SERVICE_VERSION`, and heartbeats its lease; verify `TestRegisterAdvertisesInstance` and `TestRegisterStartsHeartbeat` pass with a fake registry.
- [x] 1.5 Add `internal/interfaces/handler` with `GET /health` reporting DB readiness (200 vs 503) and the `/api/chat/*` router guarded by the service-token middleware; verify `TestHealthReportsReady` and `TestHealthFailsWhenDatabaseUnavailable` pass.

## 2. Move the assistant capability out of core

- [x] 2.1 Add `internal/domain/conversation.go` to the assistant with the exact `Conversation` and `ConversationMessage` models (same gorm tags, table names, index on `conversation_id`); verify a test creating a row reads it back with the same columns core wrote.
- [x] 2.2 Move `internal/application/agent` (`agent.go`, `conversation_service.go`, `exif_agent.go`, `websearch_agent.go` and their tests) into the assistant, resolving peers through the registry resolver instead of static URLs and dropping `ResolveModelMaxTokens`; verify `cd backend/assistant && go test ./internal/application/agent/... -count=1` passes.
- [x] 2.3 Add the assistant's chat-only `internal/infrastructure/llm` (chat types, `ChatClient`, provider chat-completion implementations for OpenAI/DeepSeek/Ollama/Alibaba, factory, prompts) keeping `ToolCall` JSON field names; verify the provider client tests pass (`go test ./internal/infrastructure/llm/... -count=1`).
- [x] 2.4 Move the chat DTOs to the assistant `internal/interfaces/dto` unchanged (camelCase `conversationId`/`id`, `imagePath`, `title`, `summary`, `tokenCount`, `maxTokens`, `language`, `createdAt`, `updatedAt`, `chatMessage`, `toolCalls`, `sseEvent`) and implement the five chat handlers against the moved conversation service; verify `TestCreateConversationPersistsRow`, `TestListConversationsReturnsCamelCaseFields` and `TestGetMessagesMergesStoredToolResults` pass.

## 3. Remote MCP tool provider and core's internal MCP route

- [x] 3.1 In `core`, stop migrating the conversation models (`internal/infrastructure/database`, `internal/testutil/testdb.go`), drop the `ExifAgent`/`WebSearchAgent` delegation from `internal/infrastructure/mcpserver`, and trim `docs/mcp-contracts/core-mcp-tools.yaml` to core-owned tools; verify `TestCoreMigrationsExcludeConversationTables` passes and `cd backend/core && go test ./... -count=1` passes.
- [x] 3.2 In `core`, replace the process-global `SetCurrentImagePath` with a per-request conversation image path read from the `X-Conversation-Image-Path` header on each MCP `tools/call`; verify `TestConcurrentToolCallsUseOwnImagePath` (two concurrent calls, different paths) passes.
- [x] 3.3 In `core`, mount the MCP handler on `POST /internal/v1/mcp` authenticated by the `X-Service-Token` header (fail closed when the secret is missing) next to the existing `/api/mcp`; verify a handler test rejects a missing token with 401 and accepts the seeded token.
- [x] 3.4 In the assistant, add `internal/infrastructure/mcpclient` implementing the existing `ToolProvider` interface: `tools/list` per peer (`core` `/internal/v1/mcp`, `exif` `/exif/mcp`, `websearch` `/mcp`) cached in memory with refresh, `tools/call` routed to the owning peer with the service token and the conversation image header; verify `TestExifToolUsesDiscoveredPeer` and the cache-refresh test pass with httptest peers.

## 4. Chat LLM configuration and the inter-service token

- [x] 4.1 In `core`, add `GET /internal/v1/llm/chat` returning the active chat instrument (provider alias/name/apiUrl/apiKey/model) and the `maxTokens` resolved by the existing `resolveMaxTokens` logic (including the DeepSeek context-window fallback), authenticated by `X-Service-Token`; verify a core handler test returns the resolved payload and 401 without the token.
- [x] 4.2 In the assistant, resolve the chat client through that endpoint per message with a ≤ 60 s cache and map a `404` to the existing "no chat support" error; verify `TestAgentUsesCoreChatConfig` passes against an httptest core.
- [x] 4.3 Add the shared service-token reader in both services (registry secret `service_token`, env override `SERVICE_TOKEN`); verify with unit tests that a mismatched token on either internal endpoint is rejected and that a missing secret logs a warning and refuses the call.

## 5. Core chat proxy and degradation

- [x] 5.1 In `core`, wire `ASSISTANT_SERVICE_URL` (default `http://localhost:5179`) in `internal/infrastructure/config`, add `registrybootstrap.NewResolver("assistant", cfg.AssistantServiceURL)` in `di/providers.go`, and regenerate Wire with `go generate ./...`; verify `TestAssistantResolverUsesRegistryAddress` and `TestAssistantResolverFallsBackToBootstrap` pass and `wire_gen.go` is committed.
- [x] 5.2 Replace `handlers_chat.go` with a streaming proxy over the five `/api/chat/*` routes that forwards method, path, query, body and `Content-Type`, adds `X-User-ID` and `X-Service-Token`, and flushes each SSE chunk; verify `TestChatProxyRelaysSSEEvents` observes every event line unchanged.
- [x] 5.3 Add the assistant-unavailable path: `503` with new `Msg*` constants and `en`/`ru` locale entries together; verify `TestChatProxyReturns503WhenAssistantDown` asserts status 503 and both localized messages.
- [x] 5.4 Remove the now-unused agent, conversation and agent-DTO code, `AGENT_MAX_CONVERSATION_TOKENS` and the agent Wire providers from `core`; verify `cd backend/core && go vet ./... && go build ./... && go test ./internal/application/... -count=1` passes.

## 6. Workflow and documentation correction

- [x] 6.1 Rewrite `docs/agent/sdd-workflow.md` §6.4 to state the registry self-registration rule and the discovery-resolution rule, add the missing surfaces (builder manifest `COPY`/`go mod download`, `SERVICE_NAME` in the compose block, production env seed, aggregate Make targets, `docs/architecture.md`, `openspec/config.yaml`, `AGENTS.md`, focused-spec runner entry) and repeat both rules in §10 Definition of done; verify `pytest tests/deploy/test_service_deployment.py::test_workflow_states_registry_contract tests/deploy/test_service_deployment.py::test_workflow_lists_every_new_service_surface` passes.
- [x] 6.2 Update `docs/agent/go-services.md` (services table row for `assistant` with port 5179 and README, registry requirement in §1, checks row, stale `core → exif/ocr` wording), `docs/architecture.md` (services table, inter-service table, conversation-table ownership, registry paragraph), `AGENTS.md` project tree and `openspec/config.yaml` context (faces, websearch, registry, assistant); verify no stale reference remains with `grep -rn "core, exif, ocr, registry" docs AGENTS.md openspec/config.yaml`.
- [x] 6.3 Add `backend/assistant/README.md` (setup, env, endpoints, registry identity) and link it from `docs/agent/go-services.md`; verify the documented `make build-assistant` / `make test-assistant` commands run as written.

## 7. Local development tooling and images

- [x] 7.1 Add the `assistant` runtime stage (non-root `USER`, `HEALTHCHECK` on `/health`) and the builder manifest `COPY`/`go mod download`/`go build` lines to `backend/Dockerfile`; verify `pytest tests/deploy/test_service_deployment.py::test_assistant_image_healthcheck_and_user` passes and `docker build --target assistant` resolves the stage (or the Dockerfile parses cleanly when no daemon is available).
- [x] 7.2 Add `assistant` to `scripts/dev.sh` (`ALL_SERVICES`, `svc_dir`, `svc_port`, `svc_health_path`, `svc_public_url`, build/start branches, `ASSISTANT_SERVICE_URL` default) and the `build-assistant`/`run-assistant`/`dev-assistant`/`test-assistant`/`lint-assistant` targets plus aggregate membership in `Makefile`; verify `pytest tests/deploy/test_service_deployment.py::test_dev_stack_manages_assistant tests/deploy/test_service_deployment.py::test_make_has_assistant_targets` passes and `make -n build-assistant test-assistant` resolves.
- [x] 7.3 Add the assistant section and `ASSISTANT_SERVICE_URL` (plus the missing `WEBSEARCH_SERVICE_URL`) to `.env.example`; verify `grep -n "ASSISTANT_SERVICE_URL\|ASSISTANT_PORT" .env.example` shows both.
- [x] 7.4 Check `scripts/bootstrap.sh` needs no new toolchain (pure Go, no CGO); verify `bash -n scripts/bootstrap.sh scripts/dev.sh` passes.

## 8. Deploy skills (staging and production)

- [x] 8.1 Staging skill: add the assistant image row/port (`--target assistant`, `localhost:5000/flashbacks/assistant:staging`, 5179) to `.roo/skills/deploy-staging-backend/SKILL.md`; verify the description, images table and troubleshooting cover the new service.
- [x] 8.2 Staging compose: add the `flashbacks-assistant-staging` service block (`x-registry-client`, `SERVICE_NAME=assistant`, `SERVICE_ID`, `SERVICE_HOST`, `SERVICE_VERSION`, `ASSISTANT_PORT`, `CORE_SERVICE_URL` fallback, `backend` network, healthcheck, `depends_on` registry healthy) and add the assistant to `flashbacks-core-staging`'s `depends_on` and `ASSISTANT_SERVICE_URL` fallback; verify `docker compose --env-file .roo/skills/deploy-staging-backend/deploy/flashbacks-staging.env -f .roo/skills/deploy-staging-backend/deploy/docker-compose.yml config -q` succeeds.
- [x] 8.3 Staging seed: add the assistant config keys (`DB_*`, `ASSISTANT_PORT`, agent knobs) and the `service_token` secret for both `core` and `assistant` in `.roo/skills/deploy-staging-backend/deploy/flashbacks-staging.seed.env` + `seed-registry.sh`; verify `bash -n .roo/skills/deploy-staging-backend/deploy/seed-registry.sh` and that a `--dry-run` deploy prints the seed job step.
- [x] 8.4 Staging script: add `assistant` to `VALID_SERVICES`, the per-service build spec (`context backend`, `target assistant`), `CONSUMER_SERVICES`, `wait_for_consumers`, usage/image lists in `.roo/skills/deploy-staging-backend/scripts/deploy-staging-backend.sh`; verify `bash -n` and `deploy-staging-backend.sh --dry-run --no-push --services assistant` prints the build/push plan.
- [x] 8.5 Production skill + assets: mirror 8.1–8.4 in `.roo/skills/deploy-production-backend/` — `SKILL.md` (images, versioning, change-detection table row `backend/assistant/** | assistant`), compose service block with `${ASSISTANT_IMAGE_TAG:-latest}`, production seed entries, script `VALID_SERVICES`/change-detection path map/`compose_name`/build spec/consumer lists; verify `docker compose --env-file .roo/skills/deploy-production-backend/deploy/flashbacks-production.env -f .roo/skills/deploy-production-backend/deploy/docker-compose.yml config -q`, `bash -n` on both scripts, and `<script> --dry-run --no-push --services assistant` prints the release plan.

## 9. Focused-spec evidence

- [x] 9.1 Add the `goassistant` runner (`@focused-spec/runner-go`, `commandArgs: ["-C", "backend/assistant"]`, timeout 180000) to `.focused-spec/config.yaml`; verify `node_modules/.bin/focused-spec validate --scope current --syntax-only` reports no runner error.
- [x] 9.2 Bind every scenario id from both delta specs to its planned selector in `.focused-spec/evidence.yaml` under `scopes.current`; verify `node_modules/.bin/focused-spec validate --scope current --strict` reports no missing binding and no `planned:` evidence.
- [x] 9.3 Write the tests the evidence plan names (assistant, core, `tests/deploy/test_service_deployment.py`), run `node_modules/.bin/focused-spec run --scope current`, and mutation-check every new evidence entry (revert the behavior, observe the failing behavioral assertion, restore, observe pass); verify the run output reports zero failures.

## 10. Integration checks

- [x] 10.1 Run the full check suite: `cd backend/assistant && go vet ./... && go build ./... && go test ./... -count=1`, `cd backend/core && go vet ./... && go build ./... && go test ./internal/application/... -count=1`, `pytest tests/deploy`, `openspec validate --specs`; verify every command exits 0.
- [ ] 10.2 Start the dev stack (`make up` or `make dev-assistant` + `make dev-core`) and verify `/api/chat/conversations` answers through `core`, the assistant appears in registry discovery, and stopping the assistant makes the endpoint return 503.
  - Verified at runtime: `scripts/dev.sh start registry assistant core` — assistant `/health` 200, `GET /registry/v1/services/assistant` returns the registered instance, core `/internal/v1/llm/chat` returns the active chat instrument (401 without the token), core `/internal/v1/mcp` serves the 10 core tools, the assistant lists conversations and created+deleted conversation 2046 through its own API with the service token, and its tool refresh discovered core (only the offline exif/websearch peers warn). Remaining gap: the authenticated `core → assistant` round trip and the live 503 could not be exercised because the dev database admin password is not the `.env` bootstrap one; both paths are covered by `TestChatProxyRelaysSSEEvents` and `TestChatProxyReturns503WhenAssistantDown`.

## Workflow follow-up

- Validate the diff against the SDD workflow §7 and record the PASS verdict.
- Sync the delta specs into `openspec/specs/` (`ai-assistant-service` new, `service-deployment` merged).
- Archive the change under `openspec/changes/archive/`.
