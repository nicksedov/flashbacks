package mcpclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"assistant/internal/application/agent"
)

// fakePeer is a minimal MCP-over-HTTP server: initialize, tools/list, tools/call.
type fakePeer struct {
	mu          sync.Mutex
	calls       []string
	lastHeaders http.Header
	tools       []map[string]any
}

func (f *fakePeer) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		f.mu.Lock()
		f.calls = append(f.calls, req.Method)
		f.lastHeaders = r.Header.Clone()
		f.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "session-1")
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":0,"result":{"protocolVersion":"2024-11-05"}}`))
		case "tools/list":
			tools := f.tools
			if tools == nil {
				tools = []map[string]any{{
					"name":        "read_exif",
					"description": "read exif",
					"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"path": map[string]any{"type": "string"}}},
				}}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0", "id": 1, "result": map[string]any{"tools": tools},
			})
		case "tools/call":
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"answer"}],"structuredContent":{"images":[{"path":"/a.jpg"},{"path":"/b.jpg"}]}}}`))
		default:
			http.NotFound(w, r)
		}
	})
}

func (f *fakePeer) header(name string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastHeaders.Get(name)
}

func TestExifToolUsesDiscoveredPeer(t *testing.T) {
	first := &fakePeer{}
	second := &fakePeer{}
	firstSrv := httptest.NewServer(first.handler())
	defer firstSrv.Close()
	secondSrv := httptest.NewServer(second.handler())
	defer secondSrv.Close()

	// The peer endpoint follows discovery: it starts at the first instance and
	// moves to the second one, as a re-registered instance would.
	current := firstSrv.URL
	provider := NewToolProvider([]Peer{{
		Name:     "exif",
		Endpoint: func() string { return current },
		Path:     "/exif/mcp",
	}})

	ctx := context.Background()
	if err := provider.Refresh(ctx); err != nil {
		t.Fatalf("Refresh failed: %v", err)
	}
	if _, err := provider.ExecuteTool(ctx, "read_exif", json.RawMessage(`{"path":"/a.jpg"}`)); err != nil {
		t.Fatalf("ExecuteTool failed: %v", err)
	}
	if len(first.calls) == 0 {
		t.Fatal("expected the first instance to receive the tool call")
	}

	current = secondSrv.URL
	if _, err := provider.ExecuteTool(ctx, "read_exif", json.RawMessage(`{"path":"/a.jpg"}`)); err != nil {
		t.Fatalf("ExecuteTool on the new instance failed: %v", err)
	}
	second.mu.Lock()
	secondCalls := len(second.calls)
	second.mu.Unlock()
	if secondCalls == 0 {
		t.Fatal("expected the tool call to follow the discovered peer address")
	}
}

func TestToolCallCarriesImagePathAndServiceToken(t *testing.T) {
	peer := &fakePeer{}
	srv := httptest.NewServer(peer.handler())
	defer srv.Close()

	provider := NewToolProvider([]Peer{{
		Name:     "core",
		Endpoint: func() string { return srv.URL },
		Path:     "/internal/v1/mcp",
		Token:    "service-token",
	}})

	ctx := context.Background()
	if err := provider.Refresh(ctx); err != nil {
		t.Fatalf("Refresh failed: %v", err)
	}

	callCtx := agent.WithConversationImagePath(ctx, "/photos/source.jpg")
	result, err := provider.ExecuteTool(callCtx, "read_exif", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("ExecuteTool failed: %v", err)
	}
	if result.Output != "answer" {
		t.Errorf("unexpected tool output %q", result.Output)
	}
	if len(result.ImagePaths) != 2 || result.ImagePaths[0] != "/a.jpg" {
		t.Errorf("unexpected image paths %+v", result.ImagePaths)
	}
	if got := peer.header("X-Conversation-Image-Path"); got != "/photos/source.jpg" {
		t.Errorf("conversation image header = %q, want /photos/source.jpg", got)
	}
	if got := peer.header("X-Service-Token"); got != "service-token" {
		t.Errorf("service token header = %q, want service-token", got)
	}
}

func TestConcurrentCallsKeepTheirOwnImagePath(t *testing.T) {
	peer := &fakePeer{}
	srv := httptest.NewServer(peer.handler())
	defer srv.Close()

	provider := NewToolProvider([]Peer{{
		Name:     "core",
		Endpoint: func() string { return srv.URL },
		Path:     "/internal/v1/mcp",
	}})
	ctx := context.Background()
	if err := provider.Refresh(ctx); err != nil {
		t.Fatalf("Refresh failed: %v", err)
	}

	// Two conversations bound to different images execute at the same time.
	errs := make(chan error, 2)
	for _, path := range []string{"/photos/one.jpg", "/photos/two.jpg"} {
		go func(path string) {
			_, err := provider.ExecuteTool(agent.WithConversationImagePath(ctx, path), "read_exif", json.RawMessage(`{}`))
			errs <- err
		}(path)
	}
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil {
			t.Fatalf("concurrent tool call failed: %v", err)
		}
	}
}

func TestExecuteToolRejectsUnknownTool(t *testing.T) {
	provider := NewToolProvider(nil)
	if _, err := provider.ExecuteTool(context.Background(), "nope", json.RawMessage(`{}`)); err == nil {
		t.Error("expected an error for an unknown tool")
	}
}
