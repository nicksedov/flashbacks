# Websearch Integration Design

## Overview
Add WebSearchAgent to core microservice to enable web search functionality through the existing websearch microservice. The agent will connect to the websearch MCP endpoint and expose a web_search tool to the AI assistant.

## Architecture
```
User Query → Agent → FlashbacksMCPServer → WebSearchAgent → websearch:/mcp → SearXNG
```

## Components

### 1. AppConfig
Add WEBSEARCH_URL configuration with service discovery support.

### 2. WebSearchAgent
- Similar pattern to ExifAgent
- Manages MCP session lifecycle
- Handles web_search tool execution
- Returns structured results with text and optional image paths

### 3. FlashbacksMCPServer Integration
- Register web_search tool definition
- Add web_search case to ExecuteTool
- Add web_search to ToolDefinitions

### 4. Agent Integration
- Update buildSystemPrompt to include web_search description
- Add WebSearchAgent to DI wiring

## Data Flow

### Tool Definition
```go
{
  Name:        "web_search",
  Description: "Search the web through the local SearXNG instance and return titles, URLs and snippets",
  InputSchema: {
    type: "object",
    properties: {
      query: {type: "string", description: "Search query"},
      limit: {type: "integer", description: "Max results (default 5, max 20)"},
      language: {type: "string", description: "Result language (en, ru)"},
      categories: {type: "string", description: "Comma-separated SearXNG categories"},
      timeRange: {type: "string", description: "day, week, month, or year"}
    },
    required: ["query"]
  }
}
```

### Execution Flow
1. Agent receives web_search tool call
2. WebSearchAgent ensures MCP session
3. Calls websearch:/mcp with CallToolRequest
4. Parses MCP response
5. Returns ToolExecutionResult with Output and optional ImagePaths

## Error Handling
- MCP session initialization failures
- websearch service unavailable
- Invalid tool arguments
- SearXNG API errors
- JSON parsing errors

## Configuration
```env
WEBSEARCH_URL=http://localhost:5178  # or via service discovery
```

## Testing Strategy
- Unit tests for WebSearchAgent
- Integration tests with websearch MCP endpoint
- Mock tests in agent_test.go
- Conversation flow tests