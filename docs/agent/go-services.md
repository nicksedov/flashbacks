# Go Services — Component Requirements

Component requirements for every Go module in this repository. Read this document
**before changing any `.go` file**, `go.mod`, `wire.go`/`wire_gen.go`, locale
JSON, or the OpenAPI/MCP contracts those services expose.

The project-wide rules (English-only, clean architecture, i18n en/ru parity, task
mode) live in [`AGENTS.md`](../../AGENTS.md:1). Rules here are component-specific
and win over the root file whenever the two differ.

| Component | Path | Role | Port | README |
|---|---|---|---|---|
| core | `backend/core/` | Core REST API: auth, scan, gallery, OCR orchestration, tags, chat, trash | 5170 | [`backend/core/README.md`](../../backend/core/README.md:1) |
| exif | `backend/exif/` | EXIF read/write, GPS writing, MCP endpoint | 5172 | [`backend/exif/README.md`](../../backend/exif/README.md:1) |
| ocr | `backend/ocr/` | Text detection / document classification via Tesseract | 5174 | [`backend/ocr/README.md`](../../backend/ocr/README.md:1) |
| websearch | `backend/websearch/` | Web search over SearXNG, MCP endpoint (`web_search` tool) | 5178 | [`backend/websearch/README.md`](../../backend/websearch/README.md:1) |
| assistant | `backend/assistant/` | AI Assistant: conversations, agent loop, LLM chat clients, MCP tool orchestration (calls core/exif/websearch MCP) | 5179 | [`backend/assistant/README.md`](../../backend/assistant/README.md:1) |
| faces | `backend/faces/` | Face recognition (SCRFD detection, ArcFace embeddings, batched analysis, candidate-graph clustering). Knobs: `FACES_PROVIDERS`/`FACES_GPU_IDS`/`FACES_GPU_ID` (execution provider and one model session per GPU; the free worker queue is filled round-robin across devices and every occlusion path scores on the worker's own pinned session), `FACES_MAX_BATCH`/`FACES_RECOGNITION_BATCH`/`FACES_MAX_CONCURRENCY` (batching per device; with `FACES_OCCLUSION_MODE=filter` the batch request scores all faces of the request in one occlusion submission through a bounded crop-prep prefetch pool), `FACES_BATCH_SIZE`/`FACES_BATCH_CONCURRENCY`/`FACES_ANALYZE_TIMEOUT` (core request batching, one in-flight request per session), `FACES_CLUSTER_MODE`/`FACES_CLUSTER_NEIGHBOURS`/`FACES_CLUSTER_TIMEOUT`/`FACES_RECLUSTER_ALL` (core-side clustering strategy, its budget and the one-shot re-cluster repair), `FACES_OCCLUSION_MODE` (`off`/`score`/`filter`, default `off`: the occlusion coverage pre-filter using the adopted open-weights FaceOcc visible-face segmentation model — `score` attaches an optional `occlusion` coverage to every analyzed face, `filter` drops strongly occluded faces before recognition; the mode, the model version/SHA-256/source/license and the per-band coverage floors are reported in `/faces/health` as `occlusionMode`/`occlusionModel`/`thresholds.occlusionCoverageFloor`/`thresholds.occlusionCoverageFloorSmall`), `FACES_PROFILE_STAGES` (`off`/`on`, default `off`: per-request stage-timing totals logged at INFO in the cross-image batch path; throughput-only knob, excluded from the embedding fingerprint); the face neighbour index is built once per pass, never per insert, and requires the embedding column to be `halfvec(512)`; a face group above `CLUSTER_MAX_SHARE` of the gallery is re-split on mutual links, because single linkage otherwise chains a whole library into one person. | 5173 | [`backend/faces/README.md`](../../backend/faces/README.md:1) |
| registry | `backend/registry/` | Service discovery + config KV store (embedded etcd, REST facade) | 5176 | — |
| shared | `backend/shared/` | Shared domain types (`exif.go`, `ocr.go`) consumed by the services | — | — |
| embeddings-builder | `tools/embeddings-builder/` | CLI that backfills `tag_embeddings` via pgvector | — | [`tools/embeddings-builder/README.md`](../../tools/embeddings-builder/README.md:1) |

This document is the **only** rule source for these components: they no longer
ship a local `AGENTS.md`. The READMEs above document setup and endpoints for
humans.

---

## 1. Universal rules (every Go module)

### Language & style

- PascalCase exported, camelCase unexported; **no identifier redeclaration in the
  same scope**.
- Explicit error handling, **no `panic`**; wrap with `fmt.Errorf("...: %w", err)`.
- `gofmt` formatting; `go vet ./...` must be clean.
- Structured JSON logging with `slog`.
- Clean architecture layering: `domain` → `application` → `infrastructure` →
  `interfaces`. Dependencies point inward; handlers never reach into the database.
- Exported/public functions carry a godoc comment.
- Do not add a dependency without justifying it (PR description).

### i18n (core and any service with user-facing messages)

- Use `Msg*` constants — never a raw string as a message key.
- Convert with `string(i18n.MsgX)`; never skip the `MessageKey` → `string` step.
- Never mix `Msg*` and `Err*` naming.
- Validation errors via `i18n.CreateValidationError(i18n.ValidationError)`.
- Add the `Msg*` constant **and** both `en`/`ru` locale entries in the same change
  (`backend/core/internal/interfaces/i18n/locales/{en,ru}.json`).
- OCR user documentation is Russian-first; **code and identifiers stay English**.

### Testing

- New code ships with unit tests; run them after *every* change and fix failures
  before continuing (zero failures required).
- Run the relevant test command (see §2) plus `go build ./...` as a compile check.
- Unit tests run on **in-memory SQLite** — never assume Postgres-only behavior.
- Prefer table-driven tests (`[]struct{ name, input, want }`).
- Refactor only where tests already cover the changed code; never refactor the
  OCR `/classify` signature without an explicit requirement.

### Face size criteria (core + faces)

- The **faces service owns every threshold**, including the size floors
  (`minClusterableFacePx`, `weakFacePx`); core reads them from `/faces/health`
  and never keeps a copy. Missing values mean "no rule", never a guessed number.
- A face is measured by its **smaller box side** (`min(width, height)`, sent to
  the service as `widths`): boxes live in the un-rotated frame, so on a photo
  with EXIF orientation 5-8 the box width is the face's upright height. A rule
  written against `width` alone misjudges those faces.
- Roles: below `MIN_CLUSTERABLE_FACE_PX` (48) a face is never clustered and never
  assigned; below `SMALL_FACE_WIDTH` (96) it may join a person but cannot found
  one and is never an exemplar or a cover.
- `manual_assignment` and `people.manual` are **user decisions**: the job never
  detaches or deletes them, even when a size rule says otherwise.
- A person's name is **unique** after `domain.NormalizePersonName` (trimmed,
  inner whitespace collapsed, case-folded): `Catalog.Rename`,
  `Catalog.CreateFromFaces` and `Catalog.Merge` must refuse a name another
  person holds with `*people.ErrNameTakenError` (HTTP 409, `people.name_taken`),
  and must write `people.name_key` together with `people.name` — the partial
  unique index on `name_key` is the storage guarantee. Unnamed people are
  exempt. Never compare names with SQL `lower()`: it is collation-dependent and
  ignores the whitespace rule.
- SQL in core must stay SQLite-compatible for the unit tests: use
  `CASE WHEN width < height THEN width ELSE height END`, not `LEAST()`.

### Cross-service contracts

- JSON tags are camelCase and must match the webapp TypeScript property names
  exactly — changing a tag is a frontend-breaking contract change.
- REST (and MCP over HTTP) is the only inter-service channel — core → exif / ocr /
  faces / assistant, assistant → core / exif / websearch; **no cross-service DB
  reads or writes**.
- Configuration and discovery go through the registry REST facade at
  `/registry/v1/*`; services never talk to etcd directly.
- **Every service registers itself** in the registry (`REGISTRY_URL`,
  `REGISTRY_TOKEN`, `SERVICE_NAME`, `SERVICE_ID`, `SERVICE_HOST`,
  `SERVICE_VERSION`; TTL lease kept alive by the registry client) and **every
  consumer resolves a peer through discovery** (`NewResolver`), using the
  `*_SERVICE_URL` bootstrap value only when the registry cannot answer. A new
  service ships both halves — see `docs/agent/sdd-workflow.md` §6.4.
- A service that owns tables owns them exclusively: the assistant owns
  `conversations` / `conversation_messages`, core must not migrate or query
  them.
- OpenAPI: [`docs/api-contracts/`](../api-contracts/) (`core.yaml`, `exif.yaml`,
  `ocr.yaml`); MCP tool schemas: [`docs/mcp-contracts/`](../mcp-contracts/).
- When `docs/api-contracts/core.yaml` changes, run `make generate-types` to
  refresh `webapp/src/types/api.ts`.

---

## 2. Checks per component

| Component | Tests | Lint / vet | Build |
|---|---|---|---|
| core | `cd backend/core && go test ./internal/application/... -count=1` | `cd backend/core && go vet ./...` | `go build ./...` |
| exif | `cd backend/exif && go test ./... -count=1` | `cd backend/exif && go vet ./...` | `go build ./...` |
| faces | `cd backend/faces && python -m pytest` | — | `docker build backend/faces` |
| ocr | `. ./scripts/toolenv.sh && cd backend/ocr && go test -race -cover ./...` | `. ./scripts/toolenv.sh && cd backend/ocr && golangci-lint run` | `. ./scripts/toolenv.sh && go build -o ocr ./cmd/server` |
| websearch | `cd backend/websearch && go test ./... -count=1` | `cd backend/websearch && go vet ./...` | `cd backend/websearch && go build ./...` |
| assistant | `cd backend/assistant && go test ./... -count=1` | `cd backend/assistant && go vet ./...` | `cd backend/assistant && go build ./...` |
| registry | `cd backend/registry && go test ./... -count=1` | `cd backend/registry && go vet ./...` | `cd backend/registry && go build ./...` |
| shared | `go build ./...` in every consumer module | `go vet ./...` where consumed | — |
| embeddings-builder | `cd tools/embeddings-builder && go test ./... -count=1` | `go vet ./...` | `go build -o embeddings-builder ./cmd/embeddings-builder/` |

Make targets wrap the same commands: `make test-core`, `make test-exif`,
`make test-ocr`, `make test-websearch`, `make test-assistant`, `make test-faces`, `make lint-core`,
`make lint-exif`, `make lint-ocr`, `make lint-websearch`, `make build-core`,
`make build-exif`, `make build-ocr`, `make build-websearch`, `make build-assistant`, `make build-faces`,
`make setup-faces`.

---

## 3. core — `backend/core/`

- **Stack**: Go 1.25, Gin, GORM (Postgres + SQLite for tests), Google Wire,
  pgvector, MCP go-sdk.
- **DI**: Wire. When the DI graph changes, run `make generate-go`
  (`go generate ./...`) and commit **both** `cmd/server/wire.go` and the
  regenerated `cmd/server/wire_gen.go`.
- **Layout**: `internal/application/{agent,auth,background,geo,imaging,thumbnail}`,
  `internal/domain` (+ `repository` interfaces), `internal/infrastructure/*`,
  `internal/interfaces/{dto,handler,i18n,middleware}`, mocks and fixtures in
  `internal/testutil`.
- **Schema**: GORM auto-migration at startup — model changes migrate on boot.
- **Security**: session auth (bcrypt), CSRF on mutations, login rate limiting,
  per-environment CORS, encrypted API keys.
- **Errors i18n**: `internal/interfaces/i18n/` with `en.json` + `ru.json`.
- **Endpoints**: `/api/auth/*`, `/api/scan`, `/api/gallery`, `/api/ocr/*`,
  `/api/chat/*`, `/api/media/*`, `/api/trash*`, MCP tools under
  `internal/infrastructure/mcpserver/`.
- **Required checks**: `go test ./internal/application/... -count=1` and
  `go vet ./...`; add `make generate-types` when an OpenAPI response changed.

## 4. exif — `backend/exif/`

- **Stack**: Go 1.25, Gin, GORM, ExifTool (must be on `PATH` or in `.tools/`),
  MCP go-sdk.
- **Layout**: `cmd/server`, `internal/{application,domain,infrastructure,interfaces}`,
  MCP server in `mcp/`.
- **Routes** (prefixed `/exif`): `/health`, `/metadata?path=`, `/missing`,
  `PUT /gps`, `PUT /gps/batch`, `/location-candidates`, `ANY /mcp`.
- ExifTool is invoked through a pooled runner — do not spawn it per request
  outside the pool.
- MCP tool definitions must stay aligned with
  [`docs/mcp-contracts/exif-mcp-tools.yaml`](../mcp-contracts/exif-mcp-tools.yaml).
- **Required checks**: `go test ./... -count=1`, `go vet ./...`.

## 5. ocr — `backend/ocr/`

- **Stack**: Go 1.25, gosseract (Tesseract via CGO), bild, imaging.
- **Toolchain**: Tesseract is bootstrapped project-locally with
  `make tools-tesseract` and exposed by `scripts/toolenv.sh`, which exports
  `PATH`, `LD_LIBRARY_PATH`, `CGO_*FLAGS`, `TESSDATA_PREFIX`. **Source it before
  running any `go` command by hand** (`. ../../scripts/toolenv.sh`); `make`
  targets already do it.
- **HTTP surface**: `POST /classify` (text detection / document verdict) and
  `GET /health`.
- **Frozen surface**: do not change the `/classify` signature without an explicit
  requirement; no breaking changes to the public API.
- **Tests**: table-driven style; the dataset is shared and lives in
  [`tests/dataset/`](../../tests/dataset/README.md) (`eng`, `image`, `inscription`,
  `rus`); keep classification accuracy from regressing.
- **Performance targets**: p95 latency for `/classify` < 5000 ms, memory < 100 MB
  per request.
- **Coverage**: `go test -race -coverprofile=coverage.out ./...`; coverage must
  not drop.
- **Required checks**: `go build -o ocr ./cmd/server`, `go vet ./...`,
  `go test -race -cover ./...`, `golangci-lint run` (config `.golangci.yml`).
  Integration suite: `make test-ocr-integration` (pytest, requires a running
  service).

## 6. shared — `backend/shared/`


- Holds domain types shared between services (`domain/exif.go`, `domain/ocr.go`).
- A change here is a **cross-service contract change**: update this module, then
  build and test *every* consumer (`core`, `exif`, `ocr`) and refresh any OpenAPI/
  MCP schema that mirrors the type.
- No service-specific logic and no dependencies on Gin/GORM belong here.

## 7. registry — `backend/registry/`

- **Stack**: Go 1.25, embedded etcd (`go.etcd.io/etcd/server/v3/embed`), `net/http`.
- **Owns**: the `/flashbacks/{config,secrets,services}/*` namespace and the REST
  facade on `:5176`.
- **Rules**:
  - Only the registry process speaks the etcd protocol; consumers use
    `github.com/flashbacks/registry/client`.
  - Secret values are AES-256-GCM ciphertext at rest; never log plaintext and
    never return secrets from config endpoints.
  - Registration uses a TTL lease; if heartbeats stop, the lease must expire and
    the instance must disappear from discovery.
  - Registration must be **self-healing**: services start together with the
    registry (for example after a Docker daemon restart), so the client retries
    with backoff until registration succeeds and re-registers with a fresh lease
    after repeated heartbeat failures. A one-shot registration attempt is a bug.
  - Deregistration is lease-scoped: the client sends the lease it owns
    (`DELETE ...?leaseId=`) and the facade rejects a mismatched lease with `409`,
    so a stopping instance can never delete its replacement's registration.
  - Config precedence is explicit env override > registry value > built-in
    default; an unreachable registry must degrade to defaults and bootstrap URLs.
  - Peer resolution must never be silently stale: an empty discovery result is
    logged, watch streams are reopened after they end, events seen on a reopened
    stream trigger a resync, and the resolved peer URL is reported in place of
    the static bootstrap URL in status payloads.
- **Required checks**: `cd backend/registry && go test ./... -count=1`,
  `go vet ./...`, `go build ./...`.

## 8. websearch — `backend/websearch/`

- **Stack**: Go 1.26, `net/http` (no Gin, no database), MCP go-sdk. Module
  `websearch` with `replace github.com/flashbacks/registry => ../registry`; it
  consumes no `shared` code.
- **Layout**: `cmd/server`, `internal/application` (SearXNG client),
  `internal/infrastructure/config`,
  `internal/infrastructure/registrybootstrap`, MCP server in `mcp/`.
- **Registry**: the service registers itself in the registry
  (`REGISTRY_URL`/`REGISTRY_TOKEN`, `SERVICE_ID`/`SERVICE_HOST`/`SERVICE_VERSION`)
  so peers such as core discover it through service discovery instead of a
  static URL. An empty `REGISTRY_URL` disables registration.
- **Routes**: `GET /health`, `ANY /mcp` (Streamable HTTP). The MCP endpoint is
  rooted at `/mcp`, not under a service prefix.
- **SearXNG**: `SEARXNG_URL` (default `http://searxng-core:8080`) is queried
  through `GET /search?format=json`. The instance must list `json` in
  `search.formats`; a `403` is surfaced as an error naming that setting.
- **Limits**: one query returns at most `application.MaxResultLimit` (20)
  results; an empty query is rejected before any HTTP call.
- MCP tool definitions must stay aligned with
  [`docs/mcp-contracts/websearch-mcp-tools.yaml`](../mcp-contracts/websearch-mcp-tools.yaml).
- **Required checks**: `go test ./... -count=1`, `go vet ./...`, `go build ./...`.

## 9. assistant — `backend/assistant/`

- **Stack**: Go 1.26, Gin, GORM (Postgres + SQLite for tests), MCP over HTTP
  (no MCP SDK). Module `assistant` with `replace github.com/flashbacks/registry
  => ../registry`; it consumes no `shared` code.
- **Owns**: the AI Assistant — conversation persistence (`conversations`,
  `conversation_messages`), the agent loop, provider chat clients and the
  tool orchestrator. `core` keeps the public `/api/chat/*` contract and proxies
  it here, so the webapp never talks to the assistant.
- **Layout**: `cmd/server`, `internal/domain` (Conversation, ConversationMessage),
  `internal/application/{agent,chatconfig}`,
  `internal/infrastructure/{config,database,llm,mcpclient,coreclient,registrybootstrap}`,
  `internal/interfaces/{dto,handler,i18n}`.
- **Registry**: registers as `SERVICE_NAME=assistant` (port 5179, base path
  `/api`, health `/health`) and resolves `core`, `exif` and `websearch` through
  discovery. An empty `REGISTRY_URL` disables registration and keeps env peers.
- **Internal API** (`/api/chat/*`, `/health`): authenticated with `X-Service-Token`
  plus the `X-User-ID` and `X-User-Language` headers `core` supplies; not
  published outside the `backend` network.
- **Tool calls** go over MCP to `core` (`/internal/v1/mcp`), `exif` (`/exif/mcp`)
  and `websearch` (`/mcp`); tool definitions come from each peer's `tools/list`
  cache. The conversation image travels per call in
  `X-Conversation-Image-Path`, never as server state.
- **Chat LLM config** comes from core's `GET /internal/v1/llm/chat` (cached ≤ 60 s);
  the assistant never reads `llm_*` tables.
- **Required checks**: `go test ./... -count=1`, `go vet ./...`, `go build ./...`.

## 10. embeddings-builder — `tools/embeddings-builder/`

- Standalone CLI: `cmd/embeddings-builder/{main,db,embedding,models}.go`.
- Idempotent by design: tracks tag content changes via MD5 hashes and skips
  unchanged images; `--force` recomputes, `--dry-run` counts, `--batch-size`
  tunes batching (default 100).
- Reads `llm_settings` / `llm_providers` from the core database and creates
  per-model child tables (`tag_embeddings_<model>`); it does **not** own the core
  schema — coordinate model changes with core.
- **Required checks**: `go test ./... -count=1`, `go vet ./...`.

---

## 11. Definition of done for a Go change

- [ ] `gofmt` clean, `go vet ./...` clean, no identifier redeclaration.
- [ ] Errors handled explicitly; no `panic`; wrapped with `%w`.
- [ ] Clean-architecture layering respected; Wire graph regenerated and both
      `wire.go` + `wire_gen.go` committed when DI changed.
- [ ] New code covered by unit tests; component test command green (zero failures).
- [ ] i18n `Msg*` constant **and** both `en`/`ru` locale entries added together.
- [ ] JSON tags camelCase and matching the webapp TS types; OpenAPI/MCP contracts
      updated and `make generate-types` run when a contract changed.
- [ ] Component-specific checks from §2 executed and reported.

## 12. See also

- [`docs/agent/webapp.md`](webapp.md) — the TypeScript/React counterpart.
- [`docs/agent/sdd-workflow.md`](sdd-workflow.md) — SDD cycle and evidence gate.
- [`docs/architecture.md`](../architecture.md) — service topology and ports.
- [`backend/core/README.md`](../../backend/core/README.md:1),
  [`backend/exif/README.md`](../../backend/exif/README.md:1),
  [`backend/ocr/README.md`](../../backend/ocr/README.md:1),
  [`backend/websearch/README.md`](../../backend/websearch/README.md:1),
  [`backend/assistant/README.md`](../../backend/assistant/README.md:1),
  [`tools/embeddings-builder/README.md`](../../tools/embeddings-builder/README.md:1)
  — service setup and endpoints.
