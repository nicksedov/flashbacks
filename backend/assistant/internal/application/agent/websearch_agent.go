package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"assistant/internal/infrastructure/llm"
)

// WebSearchAgent is a sub-agent that delegates web search operations to the websearch microservice via MCP.
// It manages an MCP session (initialize → Mcp-Session-Id) for all tool calls.
type WebSearchAgent struct {
	serviceURL string
	httpClient *http.Client

	sessionID string
	sessionMu sync.Mutex
}

// NewWebSearchAgent creates a new WebSearch agent that connects to the websearch service MCP endpoint.
func NewWebSearchAgent(serviceURL string) *WebSearchAgent {
	return &WebSearchAgent{
		serviceURL: serviceURL,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// webSearchToolName is the name of the MCP tool provided by the websearch service.
// Must match the tool name registered in backend/websearch/mcp/server.go.
const webSearchToolName = "web_search"

// ToolDefinitions returns the web_search MCP tool definition for use by the main agent.
func (wsa *WebSearchAgent) ToolDefinitions() []llm.ToolDefinition {
	return []llm.ToolDefinition{
		{
			Name:        webSearchToolName,
			Description: "Search the web through the local SearXNG instance and return titles, URLs and snippets",
			Parameters: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"query": map[string]interface{}{
						"type":        "string",
						"description": "Search query",
					},
					"limit": map[string]interface{}{
						"type":        "integer",
						"description": "Maximum number of results (default 5, max 20)",
						"default":     5,
						"minimum":     1,
						"maximum":     20,
					},
					"language": map[string]interface{}{
						"type":        "string",
						"description": "Result language, e.g. en or ru",
						"default":     "en",
					},
					"categories": map[string]interface{}{
						"type":        "string",
						"description": "Comma-separated SearXNG categories (general, news, images, etc.)",
					},
					"timeRange": map[string]interface{}{
						"type":        "string",
						"description": "Time range filter: day, week, month, or year",
						"enum":        []string{"day", "week", "month", "year"},
					},
				},
				"required": []string{"query"},
			},
		},
	}
}

// IsWebSearchTool returns true if the tool name belongs to the websearch service.
func IsWebSearchTool(name string) bool {
	return name == webSearchToolName
}

// ExecuteTool calls the websearch service MCP endpoint to execute the web_search tool.
// Ensures an MCP session is initialized before sending tools/call.
func (wsa *WebSearchAgent) ExecuteTool(ctx context.Context, name string, arguments json.RawMessage) (string, error) {
	// Ensure MCP session is initialized
	sessionID, err := wsa.ensureSession(ctx)
	if err != nil {
		return "", fmt.Errorf("MCP session initialization failed: %w", err)
	}

	// Build MCP tools/call request
	url := fmt.Sprintf("%s/mcp", wsa.serviceURL)

	mcpReq := map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  "tools/call",
		"params": map[string]interface{}{
			"name":      name,
			"arguments": json.RawMessage(arguments),
		},
		"id": 1,
	}

	body, _ := json.Marshal(mcpReq)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("failed to create MCP request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Mcp-Session-Id", sessionID)

	resp, err := wsa.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("websearch MCP request failed: %w", err)
	}
	// The body is fully consumed below; a close error is unactionable.
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read MCP response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("websearch MCP returned %d: %s", resp.StatusCode, string(respBody))
	}

	// Parse MCP response, handling both application/json and text/event-stream.
	jsonBody := extractJSONFromMCPResponse(resp, respBody)

	var mcpResp struct {
		Result struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}

	if err := json.Unmarshal(jsonBody, &mcpResp); err != nil {
		return string(respBody), nil
	}

	if mcpResp.Error != nil {
		return "", fmt.Errorf("websearch MCP error: %s", mcpResp.Error.Message)
	}

	// Extract text content
	var result string
	for _, c := range mcpResp.Result.Content {
		if c.Type == "text" {
			result += c.Text
		}
	}

	return result, nil
}

// ensureSession returns the current session ID, initializing a new MCP session if needed.
// Thread-safe via sessionMu. Performs the full MCP handshake: initialize → notifications/initialized.
func (wsa *WebSearchAgent) ensureSession(ctx context.Context) (string, error) {
	wsa.sessionMu.Lock()
	defer wsa.sessionMu.Unlock()

	if wsa.sessionID != "" {
		return wsa.sessionID, nil
	}

	url := fmt.Sprintf("%s/mcp", wsa.serviceURL)

	// Step 1: Send initialize request
	initReq := map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  "initialize",
		"params": map[string]interface{}{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]interface{}{},
			"clientInfo": map[string]interface{}{
				"name":    "flashbacks-core-service",
				"version": "1.0.0",
			},
		},
		"id": 0,
	}

	body, _ := json.Marshal(initReq)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("failed to create initialize request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")

	resp, err := wsa.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("initialize request failed: %w", err)
	}
	// The body is fully consumed below; a close error is unactionable.
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("initialize returned %d: %s", resp.StatusCode, string(respBody))
	}

	sessionID := resp.Header.Get("Mcp-Session-Id")
	if sessionID == "" {
		return "", fmt.Errorf("initialize response missing Mcp-Session-Id header")
	}

	// Step 2: Send initialized notification to complete the handshake
	notifReq := map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  "notifications/initialized",
	}

	notifBody, _ := json.Marshal(notifReq)
	notifHTTPReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(notifBody))
	if err != nil {
		return "", fmt.Errorf("failed to create initialized notification: %w", err)
	}
	notifHTTPReq.Header.Set("Content-Type", "application/json")
	notifHTTPReq.Header.Set("Accept", "application/json, text/event-stream")
	notifHTTPReq.Header.Set("Mcp-Session-Id", sessionID)

	notifResp, err := wsa.httpClient.Do(notifHTTPReq)
	if err != nil {
		return "", fmt.Errorf("initialized notification failed: %w", err)
	}
	// The notification body is not read; a close error is unactionable.
	_ = notifResp.Body.Close()

	if notifResp.StatusCode != http.StatusOK && notifResp.StatusCode != http.StatusAccepted {
		return "", fmt.Errorf("initialized notification returned %d", notifResp.StatusCode)
	}

	wsa.sessionID = sessionID
	return sessionID, nil
}
