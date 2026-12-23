# Websearch Integration Change Proposal

## Problem Statement
The Flashbacks AI assistant cannot perform web searches despite the websearch microservice being available. When users ask questions requiring current information, the assistant responds with "Я не могу самостоятельно искать информацию в интернете, так как у меня нет доступа к поисковым системам в реальном времени."

## Root Cause
The core microservice lacks integration with the websearch microservice:
- No WEBSEARCH_URL in AppConfig
- No WebSearchAgent implementation
- No web_search tool registration in FlashbacksMCPServer
- No web_search case in ExecuteTool
- No web_search in ToolDefinitions

## Proposed Solution
Add a WebSearchAgent that connects to the websearch microservice MCP endpoint at /mcp, similar to the existing ExifAgent pattern. Register the web_search tool in the MCP server and expose it through the agent's tool definitions.

## Scope
- Backend/core microservice only
- No changes to websearch microservice (already functional)
- No frontend changes required

## Success Criteria
- Assistant can answer questions requiring current information via web search
- web_search tool appears in system prompt and is callable
- Tests pass with web_search mock
- No breaking changes to existing functionality