// Package mcpclient implements the agent's tool provider over the MCP endpoints
// of the core, exif and websearch services.
package mcpclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"assistant/internal/application/agent"
	"assistant/internal/infrastructure/llm"
)

// Peer describes one MCP peer: how to find it and where its MCP endpoint lives.
type Peer struct {
	// Name identifies the peer in logs and tool routing ("core", "exif", "websearch").
	Name string
	// Endpoint returns the peer's current base URL (registry discovery aware).
	Endpoint func() string
	// Path is the MCP endpoint path on the peer ("/internal/v1/mcp", "/exif/mcp", "/mcp").
	Path string
	// Token is sent as X-Service-Token when the peer requires it.
	Token string
}

type peerState struct {
	peer Peer
	mu   sync.Mutex
	// sessionID caches the MCP session for this peer.
	sessionID string
}

// ToolProvider is the agent.ToolProvider implementation that executes tool calls
// on the core, exif and websearch MCP servers over HTTP.
type ToolProvider struct {
	peers      []*peerState
	httpClient *http.Client

	mu        sync.RWMutex
	tools     []llm.ToolDefinition
	toolPeer  map[string]*peerState
	lastFetch time.Time

	// RefreshInterval bounds how stale the cached tool definitions may be.
	RefreshInterval time.Duration
}

// NewToolProvider creates a provider for the given peers.
func NewToolProvider(peers []Peer) *ToolProvider {
	states := make([]*peerState, 0, len(peers))
	for _, peer := range peers {
		states = append(states, &peerState{peer: peer})
	}
	return &ToolProvider{
		peers:           states,
		httpClient:      &http.Client{Timeout: 60 * time.Second},
		toolPeer:        map[string]*peerState{},
		RefreshInterval: 30 * time.Second,
	}
}

// ToolDefinitions returns the cached tool definitions from every peer.
func (p *ToolProvider) ToolDefinitions() []llm.ToolDefinition {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]llm.ToolDefinition, len(p.tools))
	copy(out, p.tools)
	return out
}

// Refresh fetches tools/list from every peer and rebuilds the tool registry.
// A peer that cannot be reached contributes no tools; the error is returned so
// the caller can log it, and other peers' tools are still kept.
func (p *ToolProvider) Refresh(ctx context.Context) error {
	tools := make([]llm.ToolDefinition, 0)
	byTool := map[string]*peerState{}
	var failures []string

	for _, st := range p.peers {
		peerTools, err := p.listTools(ctx, st)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", st.peer.Name, err))
			continue
		}
		for _, t := range peerTools {
			if _, exists := byTool[t.Name]; exists {
				continue
			}
			byTool[t.Name] = st
			tools = append(tools, t)
		}
	}

	p.mu.Lock()
	p.tools = tools
	p.toolPeer = byTool
	p.lastFetch = time.Now()
	p.mu.Unlock()

	if len(failures) > 0 {
		return fmt.Errorf("tool refresh incomplete: %s", strings.Join(failures, "; "))
	}
	return nil
}

// StartRefreshing refreshes the tool registry immediately and then on every
// RefreshInterval tick until ctx is cancelled.
func (p *ToolProvider) StartRefreshing(ctx context.Context) {
	if err := p.Refresh(ctx); err != nil {
		slog.Warn("initial tool refresh failed", "error", err)
	}
	go func() {
		ticker := time.NewTicker(p.RefreshInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := p.Refresh(ctx); err != nil {
					slog.Warn("tool refresh failed", "error", err)
				}
			}
		}
	}()
}

// ExecuteTool runs a tool on the peer that advertises it.
func (p *ToolProvider) ExecuteTool(ctx context.Context, name string, arguments json.RawMessage) (agent.ToolExecutionResult, error) {
	p.mu.RLock()
	st := p.toolPeer[name]
	p.mu.RUnlock()
	if st == nil {
		return agent.ToolExecutionResult{}, fmt.Errorf("unknown tool: %s", name)
	}

	imagePath := agent.ConversationImagePath(ctx)
	result, err := p.callTool(ctx, st, name, arguments, imagePath)
	if err != nil {
		// A restarting peer forgets its MCP sessions; re-initialize once and retry.
		p.resetSession(st)
		result, err = p.callTool(ctx, st, name, arguments, imagePath)
	}
	return result, err
}

// listTools fetches tools/list for one peer.
func (p *ToolProvider) listTools(ctx context.Context, st *peerState) ([]llm.ToolDefinition, error) {
	body, err := p.rpc(ctx, st, "tools/list", map[string]any{}, "")
	if err != nil {
		return nil, err
	}

	var resp struct {
		Result struct {
			Tools []struct {
				Name        string         `json:"name"`
				Description string         `json:"description"`
				InputSchema map[string]any `json:"inputSchema"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode tools/list: %w", err)
	}

	defs := make([]llm.ToolDefinition, 0, len(resp.Result.Tools))
	for _, t := range resp.Result.Tools {
		params := t.InputSchema
		if params == nil {
			params = map[string]any{"type": "object"}
		}
		defs = append(defs, llm.ToolDefinition{
			Name:        t.Name,
			Description: t.Description,
			Parameters:  params,
		})
	}
	return defs, nil
}

// callTool posts a tools/call request for one peer.
func (p *ToolProvider) callTool(ctx context.Context, st *peerState, name string, arguments json.RawMessage, imagePath string) (agent.ToolExecutionResult, error) {
	body, err := p.rpc(ctx, st, "tools/call", map[string]any{
		"name":      name,
		"arguments": json.RawMessage(arguments),
	}, imagePath)
	if err != nil {
		return agent.ToolExecutionResult{}, err
	}

	var resp struct {
		Result struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
			StructuredContent json.RawMessage `json:"structuredContent"`
		} `json:"result"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return agent.ToolExecutionResult{Output: string(body)}, nil
	}
	if resp.Error != nil {
		return agent.ToolExecutionResult{}, fmt.Errorf("%s MCP error: %s", st.peer.Name, resp.Error.Message)
	}

	var output strings.Builder
	for _, c := range resp.Result.Content {
		if c.Type == "text" {
			output.WriteString(c.Text)
		}
	}
	return agent.ToolExecutionResult{
		Output:     output.String(),
		ImagePaths: extractImagePaths(resp.Result.StructuredContent),
	}, nil
}

// extractImagePaths pulls the image paths out of the structured content of a
// search-like tool result (`{"images":[{"path":"..."}]}`).
func extractImagePaths(structured json.RawMessage) []string {
	if len(structured) == 0 {
		return nil
	}
	var parsed struct {
		Images []struct {
			Path string `json:"path"`
		} `json:"images"`
	}
	if err := json.Unmarshal(structured, &parsed); err != nil || len(parsed.Images) == 0 {
		return nil
	}
	paths := make([]string, 0, len(parsed.Images))
	for _, img := range parsed.Images {
		if img.Path != "" {
			paths = append(paths, img.Path)
		}
	}
	return paths
}

// rpc performs a JSON-RPC call against one peer, establishing an MCP session
// when needed.
func (p *ToolProvider) rpc(ctx context.Context, st *peerState, method string, params any, imagePath string) (json.RawMessage, error) {
	sessionID, err := p.ensureSession(ctx, st)
	if err != nil {
		return nil, fmt.Errorf("%s MCP session: %w", st.peer.Name, err)
	}

	payload := map[string]any{
		"jsonrpc": "2.0",
		"method":  method,
		"params":  params,
		"id":      1,
	}
	body, err := p.post(ctx, st, payload, sessionID, imagePath)
	if err != nil {
		return nil, err
	}
	return body, nil
}

// ensureSession returns the peer's MCP session id, initializing a new session
// on first use.
func (p *ToolProvider) ensureSession(ctx context.Context, st *peerState) (string, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.sessionID != "" {
		return st.sessionID, nil
	}
	if err := p.initialize(ctx, st); err != nil {
		return "", err
	}
	return st.sessionID, nil
}

func (p *ToolProvider) resetSession(st *peerState) {
	st.mu.Lock()
	st.sessionID = ""
	st.mu.Unlock()
}

// initialize performs the MCP handshake: initialize → notifications/initialized.
func (p *ToolProvider) initialize(ctx context.Context, st *peerState) error {
	initReq := map[string]any{
		"jsonrpc": "2.0",
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{},
			"clientInfo": map[string]any{
				"name":    "flashbacks-assistant-service",
				"version": "1.0.0",
			},
		},
		"id": 0,
	}
	data, err := json.Marshal(initReq)
	if err != nil {
		return fmt.Errorf("marshal initialize: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpointURL(st), bytes.NewReader(data))
	if err != nil {
		return err
	}
	p.setHeaders(req, st, "", "")
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return err
	}
	// The body is fully consumed below; a close error is unactionable.
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("initialize returned %d: %s", resp.StatusCode, string(body))
	}
	sessionID := resp.Header.Get("Mcp-Session-Id")
	if sessionID == "" {
		return fmt.Errorf("initialize response missing Mcp-Session-Id header")
	}

	notif := []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	notifReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpointURL(st), bytes.NewReader(notif))
	if err != nil {
		return err
	}
	p.setHeaders(notifReq, st, sessionID, "")
	notifResp, err := p.httpClient.Do(notifReq)
	if err != nil {
		return err
	}
	// The notification body is not read; a close error is unactionable.
	defer func() { _ = notifResp.Body.Close() }()
	if notifResp.StatusCode != http.StatusOK && notifResp.StatusCode != http.StatusAccepted {
		return fmt.Errorf("initialized notification returned %d", notifResp.StatusCode)
	}

	st.sessionID = sessionID
	return nil
}

// post sends one JSON-RPC request and returns the response payload.
func (p *ToolProvider) post(ctx context.Context, st *peerState, payload map[string]any, sessionID, imagePath string) (json.RawMessage, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpointURL(st), bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	p.setHeaders(req, st, sessionID, imagePath)

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s MCP request failed: %w", st.peer.Name, err)
	}
	// The body is fully consumed below; a close error is unactionable.
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read MCP response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s MCP returned %d: %s", st.peer.Name, resp.StatusCode, string(body))
	}
	if len(resp.Header.Get("Content-Type")) > 0 && strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		return extractJSONFromSSE(body), nil
	}
	return body, nil
}

func (p *ToolProvider) endpointURL(st *peerState) string {
	return strings.TrimRight(st.peer.Endpoint(), "/") + st.peer.Path
}

// setHeaders applies the MCP protocol headers plus the peer's service token and
// the conversation image path (sent per call, never stored on the peer).
func (p *ToolProvider) setHeaders(req *http.Request, st *peerState, sessionID, imagePath string) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if sessionID != "" {
		req.Header.Set("Mcp-Session-Id", sessionID)
	}
	if st.peer.Token != "" {
		req.Header.Set("X-Service-Token", st.peer.Token)
	}
	if imagePath != "" {
		req.Header.Set("X-Conversation-Image-Path", imagePath)
	}
}

// extractJSONFromSSE returns the JSON payload of the last `data:` line.
func extractJSONFromSSE(body []byte) json.RawMessage {
	var last string
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "data:") {
			last = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		}
	}
	if last == "" {
		return body
	}
	return json.RawMessage(last)
}
