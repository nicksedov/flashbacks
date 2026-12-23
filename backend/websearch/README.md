# Web Search MCP Microservice

A standalone Go service that exposes web search over the
[Model Context Protocol](https://modelcontextprotocol.io/) using a local
[SearXNG](https://docs.searxng.org/) instance as the search engine.

## Features

- **`web_search` tool** — query SearXNG and return titles, URLs and snippets
- **Streamable HTTP MCP endpoint** — `/mcp`
- **Health check** — `GET /health`

## Tech Stack

| Layer         | Technology                        |
| ------------- | --------------------------------- |
| Language      | Go 1.26                           |
| Web framework | `net/http`                        |
| Search engine | SearXNG (JSON API)                |
| MCP           | `modelcontextprotocol/go-sdk`     |
| Container     | Docker (multi-stage Alpine build) |

## Project Structure

```
cmd/server/          — application entry point
internal/
  application/       — SearXNG client (query, limits, response mapping)
  infrastructure/
    config/          — environment-based configuration
mcp/                 — MCP server and the web_search tool
```

## Getting Started

### Prerequisites

- Go 1.26+
- A reachable SearXNG instance with the JSON output format enabled:
  `search.formats: [html, json]` in its `settings.yml`. Without `json` the
  JSON API answers `403` and the service reports that hint in the tool error.

### Environment Variables

| Variable                 | Default                     | Description                                   |
| ------------------------ | --------------------------- | --------------------------------------------- |
| `WEBSEARCH_HOST`         | `0.0.0.0`                   | Server bind address                           |
| `WEBSEARCH_PORT`         | `5178`                      | Server port                                   |
| `SEARXNG_URL`            | `http://searxng-core:8080`  | SearXNG base URL                              |
| `SEARXNG_TIMEOUT`        | `15s`                       | Per-request SearXNG timeout                   |
| `WEBSEARCH_DEFAULT_LIMIT`| `5`                         | Results per search when the caller omits `limit` |

### Run Locally

```bash
go mod download
SEARXNG_URL=http://searxng-core:8080 go run ./cmd/server/
```

With the repo tooling: `make dev-websearch` (foreground) or
`make run-websearch` (background via `scripts/dev.sh`).

### Run with Docker

```bash
docker build --target=websearch -t flashbacks/websearch backend/
docker run -p 5178:5178 -e SEARXNG_URL=http://searxng-core:8080 flashbacks/websearch
```

## HTTP Endpoints

| Method | Path      | Description                                             |
| ------ | --------- | ------------------------------------------------------- |
| GET    | `/health` | Service health check                                    |
| ANY    | `/mcp`    | MCP endpoint (Streamable HTTP). See [`docs/mcp-contracts/websearch-mcp-tools.yaml`](../../docs/mcp-contracts/websearch-mcp-tools.yaml:1) |

### `web_search` tool parameters

| Parameter    | Type    | Required | Description                                        |
| ------------ | ------- | -------- | -------------------------------------------------- |
| `query`      | string  | yes      | Search query                                       |
| `limit`      | integer | no       | Maximum number of results (default 5, max 20)      |
| `language`   | string  | no       | Result language, e.g. `en` or `ru`                 |
| `categories` | string  | no       | Comma-separated SearXNG categories (`general`, `news`, `images`, …) |
| `timeRange`  | string  | no       | `day`, `week`, `month` or `year`                   |

## MCP client configuration

```json
{
  "websearch": {
    "type": "streamable-http",
    "url": "http://localhost:5178/mcp",
    "headers": {
      "Accept": "application/json, text/event-stream"
    }
  }
}
```

## License

Private — all rights reserved.
