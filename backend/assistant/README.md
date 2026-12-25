# Assistant Service

The Flashbacks AI Assistant: conversation persistence, the agent loop, provider
chat clients and MCP tool orchestration. It runs as its own microservice
(port `5179`) and is only called by `core`, which keeps the public
`/api/chat/*` contract and proxies it here.

## Role

- **Owns** the `conversations` and `conversation_messages` tables, the agent
  loop, model-token summarization and the provider chat clients.
- **Calls** `core` (`/internal/v1/llm/chat` for the active chat instrument,
  `/internal/v1/mcp` for core MCP tools), `exif` (`/exif/mcp`) and `websearch`
  (`/mcp`), all resolved through service discovery.
- **Registers** itself in the registry as `SERVICE_NAME=assistant` so `core`
  resolves its address without a static URL.

## Configuration

Bootstrap environment variables (everything else comes from the registry):

| Variable | Default | Purpose |
|---|---|---|
| `REGISTRY_URL` | — | Registry facade; empty disables registry integration |
| `REGISTRY_TOKEN` | — | Registry bearer token |
| `SERVICE_NAME` / `SERVICE_ID` / `SERVICE_HOST` / `SERVICE_VERSION` | `assistant` / host-pid / `localhost` / `dev` | Registration identity and advertised address |
| `SERVICE_TOKEN` | registry secret `service_token` | Inter-service token for the internal API |
| `DB_PASSWORD` | registry secret `db_password` | Shared PostgreSQL password |

Registry configuration (`/registry/v1/config/assistant/*`): `DB_HOST`, `DB_PORT`,
`DB_USER`, `DB_NAME`, `ASSISTANT_HOST`, `ASSISTANT_PORT`, `CORE_SERVICE_URL`,
`EXIF_SERVICE_URL`, `WEBSEARCH_SERVICE_URL`, `AGENT_MAX_TOKENS`,
`AGENT_MAX_TOOL_ROUNDS`, `AGENT_MAX_CONVERSATION_TOKENS`.

Precedence is env override > registry value > built-in default.

## Endpoints

Internal only (not published; guarded by `X-Service-Token` + `X-User-ID` +
`X-User-Language` headers that `core` supplies):

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/health` | DB readiness probe (200 / 503) |
| `POST` | `/api/chat/conversations` | Create a conversation |
| `GET` | `/api/chat/conversations` | List conversations (`?imagePath=` filter) |
| `DELETE` | `/api/chat/conversations/:id` | Delete a conversation |
| `POST` | `/api/chat/conversations/:id/messages` | Send a message (SSE stream) |
| `GET` | `/api/chat/conversations/:id/messages` | Load history with merged tool results |

`core` exposes the same five `/api/chat/*` paths to the webapp, so the response
and SSE shapes are the public contract (`docs/api-contracts/core.yaml`).

## Development

```bash
make build-assistant     # compile into .run/bin
make test-assistant      # go test ./... -count=1
make lint-assistant      # go vet ./...
make dev-assistant       # run in the foreground (needs .env)
make run-assistant       # start in the background
```

Running the binary directly needs the peer URLs and the service token:

```bash
cd backend/assistant
REGISTRY_URL=http://localhost:5176 \
DB_HOST=localhost DB_USER=flashbacks DB_PASSWORD=postgres DB_NAME=flashbacks \
SERVICE_TOKEN=dev-token \
CORE_SERVICE_URL=http://localhost:5170 \
go run ./cmd/server
```

## Tests

`go test ./... -count=1` runs on in-memory SQLite (no Postgres, no registry, no
LLM provider required): config, database migration, chat clients against
`httptest` providers, the remote MCP tool provider, registration/heartbeat,
handler behaviour (health, token guard, conversation persistence, history
merge) and the agent loop.
