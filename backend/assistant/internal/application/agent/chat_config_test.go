package agent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"assistant/internal/infrastructure/coreclient"
	"assistant/internal/infrastructure/llm"
	"assistant/internal/testutil"
)

// TestAgentUsesCoreChatConfig verifies the assistant runs the chat instrument
// core reports: the provider, model and max tokens come from core's internal
// service API, never from tables the assistant does not own.
func TestAgentUsesCoreChatConfig(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	var gotModel string
	var gotAuth string
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotModel = body.Model
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"Configured provider answered"},"finish_reason":"stop"}]}`))
	}))
	defer provider.Close()

	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/llm/chat" || r.Header.Get("X-Service-Token") != "service-token" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"provider": map[string]any{
				"alias": "chat_1", "name": "openai", "apiUrl": provider.URL,
				"apiKey": "provider-key", "model": "configured-model",
			},
			"maxTokens": 64000,
		})
	}))
	defer core.Close()

	cfg, err := coreclient.NewChatConfigClient(func() string { return core.URL }, "service-token").Resolve(context.Background())
	if err != nil {
		t.Fatalf("resolve chat config from core: %v", err)
	}
	if cfg.MaxTokens != 64000 {
		t.Errorf("expected maxTokens 64000, got %d", cfg.MaxTokens)
	}

	chatClient, err := llm.NewChatClient(cfg.Provider.Name, cfg.Provider.APIURL, cfg.Provider.APIKey, cfg.Provider.Model)
	if err != nil {
		t.Fatalf("create chat client: %v", err)
	}

	convSvc := NewConversationService(db)
	conv, err := convSvc.CreateConversation(context.Background(), 1, "/photos/a.jpg", "en")
	if err != nil {
		t.Fatalf("create conversation: %v", err)
	}

	toolProvider := &mockToolProvider{tools: nil}
	ag := NewAgent(convSvc, toolProvider, DefaultAgentConfig())

	resp, err := ag.ProcessMessage(context.Background(), conv.ID, "hello", chatClient, nil, cfg.MaxTokens)
	if err != nil {
		t.Fatalf("ProcessMessage failed: %v", err)
	}
	if gotModel != "configured-model" {
		t.Errorf("provider received model %q, want configured-model", gotModel)
	}
	if gotAuth != "Bearer provider-key" {
		t.Errorf("provider received auth %q, want the configured key", gotAuth)
	}
	if resp.Message != "Configured provider answered" {
		t.Errorf("unexpected answer %q", resp.Message)
	}
}
