package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOpenAICompatibleChatParsesToolCalls(t *testing.T) {
	var gotPath string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"choices":[{"message":{"role":"assistant","content":"","tool_calls":[
				{"id":"call_1","type":"function","function":{"name":"search_by_date","arguments":"{\"start_date\":\"2024-01-01\"}"}}
			]},"finish_reason":"tool_calls"}],
			"usage":{"prompt_tokens":11,"completion_tokens":7,"total_tokens":18}
		}`))
	}))
	defer srv.Close()

	client := NewOpenAICompatibleChatClient(srv.URL+"/v1", "key", "gpt-test")
	resp, err := client.Chat(context.Background(), ChatRequest{
		Messages: []ChatMessage{{Role: "user", Content: "find january photos"}},
		Tools: []ToolDefinition{{
			Name:        "search_by_date",
			Description: "find by date",
			Parameters:  map[string]any{"type": "object"},
		}},
	})
	if err != nil {
		t.Fatalf("Chat failed: %v", err)
	}
	if gotPath != "/v1/chat/completions" {
		t.Fatalf("expected /v1/chat/completions (no doubled /v1), got %s", gotPath)
	}
	if gotBody["model"] != "gpt-test" {
		t.Errorf("expected model gpt-test, got %v", gotBody["model"])
	}
	if resp.StopReason != "tool_use" {
		t.Errorf("expected tool_use stop reason, got %q", resp.StopReason)
	}
	if len(resp.Message.ToolCalls) != 1 || resp.Message.ToolCalls[0].Name != "search_by_date" {
		t.Fatalf("unexpected tool calls: %+v", resp.Message.ToolCalls)
	}
	if string(resp.Message.ToolCalls[0].Arguments) != `{"start_date":"2024-01-01"}` {
		t.Errorf("unexpected arguments: %s", resp.Message.ToolCalls[0].Arguments)
	}
	if resp.Usage == nil || resp.Usage.TotalTokens != 18 {
		t.Errorf("expected usage total 18, got %+v", resp.Usage)
	}
}

func TestDeepSeekChatParsesExtendedUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"choices":[{"message":{"role":"assistant","content":"Hello!"},"finish_reason":"stop"}],
			"usage":{"prompt_tokens":9,"completion_tokens":4,"total_tokens":13,
				"prompt_cache_hit_tokens":5,"prompt_cache_miss_tokens":4,
				"completion_tokens_details":{"reasoning_tokens":2}}
		}`))
	}))
	defer srv.Close()

	client := NewDeepSeekChatClient(srv.URL, "key", "deepseek-chat")
	resp, err := client.Chat(context.Background(), ChatRequest{
		Messages: []ChatMessage{{Role: "user", Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("Chat failed: %v", err)
	}
	if resp.StopReason != "end_turn" || resp.Message.Content != "Hello!" {
		t.Errorf("unexpected response: %+v", resp)
	}
	if resp.Usage == nil {
		t.Fatal("expected usage")
	}
	if resp.Usage.PromptCacheHitTokens != 5 || resp.Usage.PromptCacheMissTokens != 4 || resp.Usage.ReasoningTokens != 2 {
		t.Errorf("unexpected deepseek usage: %+v", resp.Usage)
	}
}

func TestAlibabaChatContentArray(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"choices":[{"message":{"role":"assistant","content":[{"type":"text","text":"Line one"},{"type":"text","text":"Line two"}]},"finish_reason":"stop"}],
			"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}
		}`))
	}))
	defer srv.Close()

	client := NewAlibabaChatClient(srv.URL+"/compatible-mode/v1", "key", "qwen-test")
	resp, err := client.Chat(context.Background(), ChatRequest{
		Messages: []ChatMessage{{Role: "user", Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("Chat failed: %v", err)
	}
	if resp.Message.Content != "Line one\nLine two" {
		t.Errorf("unexpected content %q", resp.Message.Content)
	}
	if resp.Usage == nil || resp.Usage.PromptTokens != 3 || resp.Usage.CompletionTokens != 2 {
		t.Errorf("unexpected usage %+v", resp.Usage)
	}
}

func TestOllamaChatParsesToolCalls(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"message":{"content":"","tool_calls":[{"function":{"name":"semantic_search","arguments":{"query":"cats"}}}]},
			"done":true
		}`))
	}))
	defer srv.Close()

	client := NewOllamaChatClient(srv.URL, "", "llama-test")
	resp, err := client.Chat(context.Background(), ChatRequest{
		Messages: []ChatMessage{{Role: "user", Content: "find cats"}},
	})
	if err != nil {
		t.Fatalf("Chat failed: %v", err)
	}
	if gotPath != "/api/chat" {
		t.Errorf("expected /api/chat, got %s", gotPath)
	}
	if resp.StopReason != "tool_use" {
		t.Errorf("expected tool_use, got %q", resp.StopReason)
	}
	if len(resp.Message.ToolCalls) != 1 || resp.Message.ToolCalls[0].ID != "call_0" {
		t.Fatalf("unexpected tool calls %+v", resp.Message.ToolCalls)
	}
	if resp.Message.ToolCalls[0].Name != "semantic_search" {
		t.Errorf("unexpected tool name %q", resp.Message.ToolCalls[0].Name)
	}
}

func TestFactoryRejectsUnknownAndKeylessProviders(t *testing.T) {
	if _, err := NewChatClient("unknown", "http://x", "key", "m"); err == nil {
		t.Error("expected error for unknown provider")
	}
	for _, provider := range []string{ProviderOpenAI, ProviderDeepSeek, ProviderAlibaba, ProviderOllamaCloud} {
		if _, err := NewChatClient(provider, "http://x", "", "m"); err == nil {
			t.Errorf("expected error for %s without api key", provider)
		}
	}
	if _, err := NewChatClient(ProviderOllama, "http://x", "", "m"); err != nil {
		t.Errorf("local ollama must not require an api key: %v", err)
	}
}

func TestChatClientKeepsStoredToolCallJSONShape(t *testing.T) {
	raw := `[{"id":"call_1","name":"generate_tags","arguments":{},"result":"ok","imagePaths":["/a.jpg"]}]`
	var calls []ToolCall
	if err := json.Unmarshal([]byte(raw), &calls); err != nil {
		t.Fatalf("unmarshal stored tool calls: %v", err)
	}
	if len(calls) != 1 || calls[0].Result != "ok" || len(calls[0].ImagePaths) != 1 {
		t.Fatalf("stored tool_calls shape changed: %+v", calls)
	}
}
