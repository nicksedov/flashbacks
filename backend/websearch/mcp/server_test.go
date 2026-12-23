package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"websearch/internal/application"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func searxngStub(t *testing.T, status int, body string, onQuery func(string)) *application.SearxngClient {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if onQuery != nil {
			onQuery(r.URL.Query().Get("q"))
		}
		w.Header().Set("Content-Type", "application/json")
		if status != 0 {
			w.WriteHeader(status)
		}
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)

	return application.NewSearxngClient(srv.URL, 2*time.Second)
}

func toolRequest(t *testing.T, arguments string) *mcp.CallToolRequest {
	t.Helper()
	return &mcp.CallToolRequest{
		Params: &mcp.CallToolParamsRaw{Arguments: json.RawMessage(arguments)},
	}
}

func resultText(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()
	if result == nil || len(result.Content) == 0 {
		t.Fatal("tool result has no content")
	}
	text, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("unexpected content type %T", result.Content[0])
	}
	return text.Text
}

func TestHandleWebSearchReturnsResults(t *testing.T) {
	var asked string
	client := searxngStub(t, 0,
		`{"results":[{"title":"Cats","url":"https://example.com/cats","content":"about cats","engine":"duckduckgo"}]}`,
		func(q string) { asked = q })
	server := newServer(client, 3)

	result, err := server.handleWebSearch(context.Background(), toolRequest(t, `{"query":"cats"}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	text := resultText(t, result)
	if !strings.Contains(text, "https://example.com/cats") || !strings.Contains(text, `"query": "cats"`) {
		t.Errorf("unexpected tool output: %s", text)
	}
	if asked != "cats" {
		t.Errorf("searxng query = %q, want cats", asked)
	}
}

func TestHandleWebSearchReportsNoResults(t *testing.T) {
	server := newServer(searxngStub(t, 0, `{"results":[]}`, nil), 3)

	result, err := server.handleWebSearch(context.Background(), toolRequest(t, `{"query":"cats"}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if text := resultText(t, result); !strings.Contains(text, "No web results") {
		t.Errorf("unexpected tool output: %s", text)
	}
}

func TestHandleWebSearchRejectsInvalidArguments(t *testing.T) {
	server := newServer(searxngStub(t, 0, `{"results":[]}`, nil), 3)

	if _, err := server.handleWebSearch(context.Background(), toolRequest(t, `"not an object"`)); err == nil {
		t.Fatal("error = nil, want an argument decoding error")
	}
}

func TestHandleWebSearchPropagatesBackendFailure(t *testing.T) {
	server := newServer(searxngStub(t, http.StatusInternalServerError, "", nil), 3)

	if _, err := server.handleWebSearch(context.Background(), toolRequest(t, `{"query":"cats"}`)); err == nil {
		t.Fatal("error = nil, want a search failure")
	}
}
