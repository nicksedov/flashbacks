package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"assistant/internal/domain"
	"assistant/internal/infrastructure/llm"
	"assistant/internal/testutil"
)

// mockToolProvider implements ToolProvider for testing.
type mockToolProvider struct {
	tools      []llm.ToolDefinition
	executeMap map[string]func(args json.RawMessage) (ToolExecutionResult, error)
	// currentImagePath records the image path bound to the last tool call context.
	currentImagePath string
}

func (m *mockToolProvider) ToolDefinitions() []llm.ToolDefinition {
	return m.tools
}

func (m *mockToolProvider) ExecuteTool(ctx context.Context, name string, arguments json.RawMessage) (ToolExecutionResult, error) {
	m.currentImagePath = ConversationImagePath(ctx)
	if fn, ok := m.executeMap[name]; ok {
		return fn(arguments)
	}
	return ToolExecutionResult{}, fmt.Errorf("unknown tool: %s", name)
}

func TestAgent_NoToolCalls(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	convSvc := NewConversationService(db)
	conv, _ := convSvc.CreateConversation(context.Background(), 1, "/test.jpg", "en")

	mockLLM := &mockChatClient{
		responses: []*llm.ChatResponse{
			{
				Message:    llm.ChatMessage{Role: "assistant", Content: "This is a beautiful sunset."},
				StopReason: "end_turn",
			},
		},
	}

	toolProvider := &mockToolProvider{
		tools: []llm.ToolDefinition{
			{Name: "describe_image", Description: "Describe an image"},
		},
		executeMap: map[string]func(json.RawMessage) (ToolExecutionResult, error){},
	}

	agent := NewAgent(convSvc, toolProvider, DefaultAgentConfig())

	var events []ToolEvent
	resp, err := agent.ProcessMessage(context.Background(), conv.ID, "What is this?", mockLLM, func(e ToolEvent) {
		events = append(events, e)
	}, 0)

	if err != nil {
		t.Fatalf("ProcessMessage failed: %v", err)
	}
	if resp.Message != "This is a beautiful sunset." {
		t.Errorf("unexpected message: %q", resp.Message)
	}
	if len(resp.ToolCalls) != 0 {
		t.Errorf("expected no tool calls, got %d", len(resp.ToolCalls))
	}

	// Verify events: message + token_usage + done
	if len(events) != 3 {
		t.Fatalf("expected 3 events, got %d", len(events))
	}
	if events[0].Type != "message" {
		t.Errorf("expected 'message' event, got %q", events[0].Type)
	}
	if events[1].Type != "token_usage" {
		t.Errorf("expected 'token_usage' event, got %q", events[1].Type)
	}
	if events[2].Type != "done" {
		t.Errorf("expected 'done' event, got %q", events[2].Type)
	}
}

func TestAgent_SingleToolCall(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	convSvc := NewConversationService(db)
	conv, _ := convSvc.CreateConversation(context.Background(), 1, "/test.jpg", "en")

	mockLLM := &mockChatClient{
		responses: []*llm.ChatResponse{
			{
				// First response: call a tool
				Message: llm.ChatMessage{
					Role: "assistant",
					ToolCalls: []llm.ToolCall{
						{ID: "call_1", Name: "describe_image", Arguments: json.RawMessage(`{"image_path":"/test.jpg"}`)},
					},
				},
				StopReason: "tool_use",
			},
			{
				// Second response: final text
				Message:    llm.ChatMessage{Role: "assistant", Content: "The image shows a cat."},
				StopReason: "end_turn",
			},
		},
	}

	toolProvider := &mockToolProvider{
		tools: []llm.ToolDefinition{
			{Name: "describe_image", Description: "Describe an image"},
		},
		executeMap: map[string]func(json.RawMessage) (ToolExecutionResult, error){
			"describe_image": func(args json.RawMessage) (ToolExecutionResult, error) {
				return ToolExecutionResult{Output: "A fluffy cat sitting on a couch"}, nil
			},
		},
	}

	agent := NewAgent(convSvc, toolProvider, DefaultAgentConfig())

	var events []ToolEvent
	resp, err := agent.ProcessMessage(context.Background(), conv.ID, "What's in this image?", mockLLM, func(e ToolEvent) {
		events = append(events, e)
	}, 0)

	if err != nil {
		t.Fatalf("ProcessMessage failed: %v", err)
	}
	if resp.Message != "The image shows a cat." {
		t.Errorf("unexpected message: %q", resp.Message)
	}
	if len(resp.ToolCalls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(resp.ToolCalls))
	}
	if resp.ToolCalls[0].Name != "describe_image" {
		t.Errorf("expected tool name 'describe_image', got %q", resp.ToolCalls[0].Name)
	}
	if resp.ToolCalls[0].Result != "A fluffy cat sitting on a couch" {
		t.Errorf("unexpected tool result: %q", resp.ToolCalls[0].Result)
	}

	// Verify events: tool_call + tool_result + message + done
	hasToolCall := false
	hasToolResult := false
	for _, e := range events {
		switch e.Type {
		case "tool_call":
			hasToolCall = true
			if e.Name != "describe_image" {
				t.Errorf("tool_call event name: %q", e.Name)
			}
		case "tool_result":
			hasToolResult = true
		}
	}
	if !hasToolCall {
		t.Error("missing tool_call event")
	}
	if !hasToolResult {
		t.Error("missing tool_result event")
	}
}

func TestAgent_MultipleToolCalls(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	convSvc := NewConversationService(db)
	conv, _ := convSvc.CreateConversation(context.Background(), 1, "/test.jpg", "en")

	mockLLM := &mockChatClient{
		responses: []*llm.ChatResponse{
			{
				// First: generate tags to understand the image
				Message: llm.ChatMessage{
					Role: "assistant",
					ToolCalls: []llm.ToolCall{
						{ID: "call_1", Name: "generate_tags", Arguments: json.RawMessage(`{"image_path":"/test.jpg"}`)},
					},
				},
				StopReason: "tool_use",
			},
			{
				// Second: use semantic search to find similar images
				Message: llm.ChatMessage{
					Role: "assistant",
					ToolCalls: []llm.ToolCall{
						{ID: "call_2", Name: "semantic_search", Arguments: json.RawMessage(`{"query":"cat on couch indoor"}`)},
					},
				},
				StopReason: "tool_use",
			},
			{
				// Third: final response
				Message:    llm.ChatMessage{Role: "assistant", Content: "Found 3 similar images."},
				StopReason: "end_turn",
			},
		},
	}

	toolProvider := &mockToolProvider{
		tools: []llm.ToolDefinition{
			{Name: "generate_tags", Description: "Generate tags"},
			{Name: "semantic_search", Description: "Semantic search"},
		},
		executeMap: map[string]func(json.RawMessage) (ToolExecutionResult, error){
			"generate_tags": func(args json.RawMessage) (ToolExecutionResult, error) {
				return ToolExecutionResult{Output: `["cat","couch","indoor"]`}, nil
			},
			"semantic_search": func(args json.RawMessage) (ToolExecutionResult, error) {
				return ToolExecutionResult{
					Output:     `[{"path":"/img1.jpg"},{"path":"/img2.jpg"},{"path":"/img3.jpg"}]`,
					ImagePaths: []string{"/img1.jpg", "/img2.jpg", "/img3.jpg"},
				}, nil
			},
		},
	}

	agent := NewAgent(convSvc, toolProvider, DefaultAgentConfig())

	resp, err := agent.ProcessMessage(context.Background(), conv.ID, "Find similar images", mockLLM, nil, 0)
	if err != nil {
		t.Fatalf("ProcessMessage failed: %v", err)
	}
	if resp.Message != "Found 3 similar images." {
		t.Errorf("unexpected message: %q", resp.Message)
	}
	if len(resp.ToolCalls) != 2 {
		t.Fatalf("expected 2 tool calls, got %d", len(resp.ToolCalls))
	}
	if toolProvider.currentImagePath != "/test.jpg" {
		t.Errorf("expected the agent to bind the conversation image %q, got %q", "/test.jpg", toolProvider.currentImagePath)
	}
}

func TestAgent_MaxToolRounds(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	convSvc := NewConversationService(db)
	conv, _ := convSvc.CreateConversation(context.Background(), 1, "", "en")

	// LLM always returns tool_use, never end_turn
	toolResp := &llm.ChatResponse{
		Message: llm.ChatMessage{
			Role:      "assistant",
			ToolCalls: []llm.ToolCall{{ID: "c1", Name: "test_tool", Arguments: json.RawMessage(`{}`)}},
		},
		StopReason: "tool_use",
	}
	mockLLM := &mockChatClient{
		responses: []*llm.ChatResponse{
			toolResp, toolResp, toolResp, toolResp, toolResp, // enough to exceed max rounds
		},
	}

	toolProvider := &mockToolProvider{
		tools: []llm.ToolDefinition{{Name: "test_tool"}},
		executeMap: map[string]func(json.RawMessage) (ToolExecutionResult, error){
			"test_tool": func(args json.RawMessage) (ToolExecutionResult, error) {
				return ToolExecutionResult{Output: "ok"}, nil
			},
		},
	}

	config := AgentConfig{MaxTokens: 8000, MaxToolRounds: 3}
	agent := NewAgent(convSvc, toolProvider, config)

	resp, err := agent.ProcessMessage(context.Background(), conv.ID, "loop forever", mockLLM, nil, 0)
	if err != nil {
		t.Fatalf("ProcessMessage failed: %v", err)
	}

	// Should have hit max rounds and returned fallback
	if resp.Message == "" {
		t.Error("expected fallback message, got empty")
	}
	// Should have exactly 3 tool calls (one per round)
	if len(resp.ToolCalls) != 3 {
		t.Errorf("expected 3 tool calls (max rounds), got %d", len(resp.ToolCalls))
	}
}

func TestAgent_ToolError(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	convSvc := NewConversationService(db)
	conv, _ := convSvc.CreateConversation(context.Background(), 1, "/test.jpg", "en")

	mockLLM := &mockChatClient{
		responses: []*llm.ChatResponse{
			{
				Message: llm.ChatMessage{
					Role:      "assistant",
					ToolCalls: []llm.ToolCall{{ID: "c1", Name: "describe_image", Arguments: json.RawMessage(`{"image_path":"/missing.jpg"}`)}},
				},
				StopReason: "tool_use",
			},
			{
				Message:    llm.ChatMessage{Role: "assistant", Content: "Sorry, the image was not found."},
				StopReason: "end_turn",
			},
		},
	}

	toolProvider := &mockToolProvider{
		tools: []llm.ToolDefinition{{Name: "describe_image"}},
		executeMap: map[string]func(json.RawMessage) (ToolExecutionResult, error){
			"describe_image": func(args json.RawMessage) (ToolExecutionResult, error) {
				return ToolExecutionResult{}, fmt.Errorf("image not found")
			},
		},
	}

	agent := NewAgent(convSvc, toolProvider, DefaultAgentConfig())

	resp, err := agent.ProcessMessage(context.Background(), conv.ID, "Describe this", mockLLM, nil, 0)
	if err != nil {
		t.Fatalf("ProcessMessage failed: %v", err)
	}

	// Tool error should be captured in result
	if len(resp.ToolCalls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(resp.ToolCalls))
	}
	if resp.ToolCalls[0].Result != "Error: image not found" {
		t.Errorf("expected error in tool result, got %q", resp.ToolCalls[0].Result)
	}
}

func TestAgent_NilEventHandler(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	convSvc := NewConversationService(db)
	conv, _ := convSvc.CreateConversation(context.Background(), 1, "", "en")

	mockLLM := &mockChatClient{
		responses: []*llm.ChatResponse{
			{
				Message:    llm.ChatMessage{Role: "assistant", Content: "Hello!"},
				StopReason: "end_turn",
			},
		},
	}

	toolProvider := &mockToolProvider{
		tools:      []llm.ToolDefinition{},
		executeMap: map[string]func(json.RawMessage) (ToolExecutionResult, error){},
	}

	agent := NewAgent(convSvc, toolProvider, DefaultAgentConfig())

	// Pass nil event handler - should not panic
	resp, err := agent.ProcessMessage(context.Background(), conv.ID, "Hi", mockLLM, nil, 0)
	if err != nil {
		t.Fatalf("ProcessMessage failed: %v", err)
	}
	if resp.Message != "Hello!" {
		t.Errorf("unexpected message: %q", resp.Message)
	}
}

func TestDefaultAgentConfig(t *testing.T) {
	config := DefaultAgentConfig()
	if config.MaxTokens != 8000 {
		t.Errorf("expected MaxTokens=8000, got %d", config.MaxTokens)
	}
	if config.MaxToolRounds != 10 {
		t.Errorf("expected MaxToolRounds=10, got %d", config.MaxToolRounds)
	}
	if config.MaxConversationTokens != 128000 {
		t.Errorf("expected MaxConversationTokens=128000, got %d", config.MaxConversationTokens)
	}
}

func TestAgent_TokenLimitEnforcement(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	convSvc := NewConversationService(db)
	conv, _ := convSvc.CreateConversation(context.Background(), 1, "/test.jpg", "en")

	// Pre-fill token count above limit
	db.Model(&domain.Conversation{}).Where("id = ?", conv.ID).Update("token_count", 100)

	mockLLM := &mockChatClient{
		responses: []*llm.ChatResponse{
			{
				Message:    llm.ChatMessage{Role: "assistant", Content: "Should not reach this"},
				StopReason: "end_turn",
			},
		},
	}

	toolProvider := &mockToolProvider{
		tools:      []llm.ToolDefinition{},
		executeMap: map[string]func(json.RawMessage) (ToolExecutionResult, error){},
	}

	// Custom max tokens = 50, but token_count is 100 => should block
	config := AgentConfig{MaxTokens: 8000, MaxToolRounds: 10, MaxConversationTokens: 50}
	ag := NewAgent(convSvc, toolProvider, config)

	var events []ToolEvent
	resp, err := ag.ProcessMessage(context.Background(), conv.ID, "Hello", mockLLM, func(e ToolEvent) {
		events = append(events, e)
	}, 0)

	if err != nil {
		t.Fatalf("ProcessMessage failed: %v", err)
	}
	if resp.Message != "Token limit reached." {
		t.Errorf("expected token limit message, got %q", resp.Message)
	}

	// Verify events include error + token_usage + done
	hasError := false
	hasTokenUsage := false
	for _, e := range events {
		if e.Type == "error" {
			hasError = true
		}
		if e.Type == "token_usage" {
			hasTokenUsage = true
			if e.TokenCount != 100 {
				t.Errorf("expected tokenCount=100, got %d", e.TokenCount)
			}
			if e.MaxTokens != 50 {
				t.Errorf("expected maxTokens=50, got %d", e.MaxTokens)
			}
		}
	}
	if !hasError {
		t.Error("expected error event")
	}
	if !hasTokenUsage {
		t.Error("expected token_usage event")
	}
}

func TestAgent_TokenLimitCustomOverride(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	convSvc := NewConversationService(db)
	conv, _ := convSvc.CreateConversation(context.Background(), 1, "/test.jpg", "en")

	// Pre-fill token count to 75
	db.Model(&domain.Conversation{}).Where("id = ?", conv.ID).Update("token_count", 75)

	mockLLM := &mockChatClient{
		responses: []*llm.ChatResponse{
			{
				Message:    llm.ChatMessage{Role: "assistant", Content: "Should not reach this"},
				StopReason: "end_turn",
			},
		},
	}

	toolProvider := &mockToolProvider{
		tools:      []llm.ToolDefinition{},
		executeMap: map[string]func(json.RawMessage) (ToolExecutionResult, error){},
	}

	// Config default is 128000, but pass maxTokens=50 as override
	config := DefaultAgentConfig()
	ag := NewAgent(convSvc, toolProvider, config)

	resp, err := ag.ProcessMessage(context.Background(), conv.ID, "Hello", mockLLM, nil, 50)
	if err != nil {
		t.Fatalf("ProcessMessage failed: %v", err)
	}
	if resp.Message != "Token limit reached." {
		t.Errorf("expected token limit message with custom override, got %q", resp.Message)
	}
}

func TestAgent_ImagePathsInToolResultEvent(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	convSvc := NewConversationService(db)
	conv, _ := convSvc.CreateConversation(context.Background(), 1, "/test.jpg", "en")

	mockLLM := &mockChatClient{
		responses: []*llm.ChatResponse{
			{
				Message: llm.ChatMessage{
					Role: "assistant",
					ToolCalls: []llm.ToolCall{
						{ID: "call_1", Name: "semantic_search", Arguments: json.RawMessage(`{"query":"cat"}`)},
					},
				},
				StopReason: "tool_use",
			},
			{
				Message:    llm.ChatMessage{Role: "assistant", Content: "Found 2 similar images."},
				StopReason: "end_turn",
			},
		},
	}

	toolProvider := &mockToolProvider{
		tools: []llm.ToolDefinition{{Name: "semantic_search"}},
		executeMap: map[string]func(json.RawMessage) (ToolExecutionResult, error){
			"semantic_search": func(args json.RawMessage) (ToolExecutionResult, error) {
				return ToolExecutionResult{
					Output:     `[{"path":"/img1.jpg"},{"path":"/img2.jpg"}]`,
					ImagePaths: []string{"/img1.jpg", "/img2.jpg"},
				}, nil
			},
		},
	}

	ag := NewAgent(convSvc, toolProvider, DefaultAgentConfig())

	var events []ToolEvent
	resp, err := ag.ProcessMessage(context.Background(), conv.ID, "Find similar", mockLLM, func(e ToolEvent) {
		events = append(events, e)
	}, 0)
	if err != nil {
		t.Fatalf("ProcessMessage failed: %v", err)
	}
	if len(resp.ToolCalls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(resp.ToolCalls))
	}

	// The tool_result SSE event carries the structured image paths.
	var toolResult *ToolEvent
	for i := range events {
		if events[i].Type == "tool_result" {
			toolResult = &events[i]
		}
	}
	if toolResult == nil {
		t.Fatal("missing tool_result event")
	}
	if len(toolResult.ImagePaths) != 2 ||
		toolResult.ImagePaths[0] != "/img1.jpg" || toolResult.ImagePaths[1] != "/img2.jpg" {
		t.Errorf("expected imagePaths [/img1.jpg /img2.jpg] on tool_result event, got %v", toolResult.ImagePaths)
	}

	// The response ToolCallInfo carries them too.
	if len(resp.ToolCalls[0].ImagePaths) != 2 {
		t.Errorf("expected 2 imagePaths on ToolCallInfo, got %v", resp.ToolCalls[0].ImagePaths)
	}

	// The persisted ToolCallsJSON folds imagePaths into each stored call.
	msgs, err := convSvc.GetMessages(context.Background(), conv.ID)
	if err != nil {
		t.Fatalf("GetMessages failed: %v", err)
	}
	var foundStored bool
	for _, m := range msgs {
		if m.Role != "assistant" || m.ToolCallsJSON == "" {
			continue
		}
		var stored []llm.ToolCall
		if err := json.Unmarshal([]byte(m.ToolCallsJSON), &stored); err != nil {
			t.Fatalf("invalid stored ToolCallsJSON: %v", err)
		}
		for _, tc := range stored {
			if tc.Name == "semantic_search" {
				foundStored = true
				if len(tc.ImagePaths) != 2 || tc.ImagePaths[0] != "/img1.jpg" {
					t.Errorf("stored tool call missing imagePaths: %v", tc.ImagePaths)
				}
				if tc.Result == "" {
					t.Error("stored tool call missing result")
				}
			}
		}
	}
	if !foundStored {
		t.Error("stored ToolCallsJSON does not contain the semantic_search call")
	}
}

func TestAgent_TokenUsageEvent(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	convSvc := NewConversationService(db)
	conv, _ := convSvc.CreateConversation(context.Background(), 1, "/test.jpg", "en")

	mockLLM := &mockChatClient{
		responses: []*llm.ChatResponse{
			{
				Message:    llm.ChatMessage{Role: "assistant", Content: "Hello world!"},
				StopReason: "end_turn",
			},
		},
	}

	toolProvider := &mockToolProvider{
		tools:      []llm.ToolDefinition{},
		executeMap: map[string]func(json.RawMessage) (ToolExecutionResult, error){},
	}

	config := DefaultAgentConfig()
	ag := NewAgent(convSvc, toolProvider, config)

	var events []ToolEvent
	_, err := ag.ProcessMessage(context.Background(), conv.ID, "Hi there", mockLLM, func(e ToolEvent) {
		events = append(events, e)
	}, 0)
	if err != nil {
		t.Fatalf("ProcessMessage failed: %v", err)
	}

	hasTokenUsage := false
	for _, e := range events {
		if e.Type == "token_usage" {
			hasTokenUsage = true
			if e.TokenCount <= 0 {
				t.Errorf("expected positive tokenCount, got %d", e.TokenCount)
			}
			if e.MaxTokens != 128000 {
				t.Errorf("expected maxTokens=128000, got %d", e.MaxTokens)
			}
		}
	}
	if !hasTokenUsage {
		t.Error("expected token_usage event")
	}
}

// TestAgent_ToolResultPrecededByAssistantToolCall guards the API contract
// GigaChat enforces (422): every "tool" message must follow the assistant
// message that issued its tool_call, both in the request and in stored history.
func TestAgent_ToolResultPrecededByAssistantToolCall(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	convSvc := NewConversationService(db)
	conv, _ := convSvc.CreateConversation(context.Background(), 1, "/test.jpg", "en")

	mockLLM := &mockChatClient{
		responses: []*llm.ChatResponse{
			{
				Message: llm.ChatMessage{
					Role: "assistant",
					ToolCalls: []llm.ToolCall{
						{ID: "call_1", Name: "web_search", Arguments: json.RawMessage(`{"query":"airport"}`)},
					},
				},
				StopReason: "tool_use",
			},
			{
				Message:    llm.ChatMessage{Role: "assistant", Content: "Here is the airport."},
				StopReason: "end_turn",
			},
		},
	}

	toolProvider := &mockToolProvider{
		tools: []llm.ToolDefinition{{Name: "web_search", Description: "Search the web"}},
		executeMap: map[string]func(json.RawMessage) (ToolExecutionResult, error){
			"web_search": func(args json.RawMessage) (ToolExecutionResult, error) {
				return ToolExecutionResult{Output: "airport info"}, nil
			},
		},
	}

	ag := NewAgent(convSvc, toolProvider, DefaultAgentConfig())
	if _, err := ag.ProcessMessage(context.Background(), conv.ID, "Find info about this airport", mockLLM, nil, 0); err != nil {
		t.Fatalf("ProcessMessage failed: %v", err)
	}

	if len(mockLLM.requests) != 2 {
		t.Fatalf("expected 2 chat requests, got %d", len(mockLLM.requests))
	}
	msgs := SanitizeChatMessages(mockLLM.requests[1].Messages)
	found := false
	for i, m := range msgs {
		if m.Role != "tool" || m.ToolCallID != "call_1" {
			continue
		}
		if i == 0 || msgs[i-1].Role != "assistant" {
			t.Fatalf("tool message at %d not preceded by assistant tool_call: %+v", i, msgs)
		}
		matches := false
		for _, tc := range msgs[i-1].ToolCalls {
			if tc.ID == "call_1" {
				matches = true
			}
		}
		if !matches {
			t.Fatalf("preceding assistant at %d has no matching tool_call: %+v", i-1, msgs[i-1])
		}
		found = true
	}
	if !found {
		t.Fatal("tool result message missing from the second request")
	}

	stored, err := convSvc.GetMessages(context.Background(), conv.ID)
	if err != nil {
		t.Fatalf("GetMessages failed: %v", err)
	}
	assistantIdx, toolIdx := -1, -1
	for i, m := range stored {
		if m.Role == "assistant" && m.ToolCallsJSON != "" && assistantIdx < 0 {
			assistantIdx = i
		}
		if m.Role == "tool" && m.ToolCallID == "call_1" && toolIdx < 0 {
			toolIdx = i
		}
	}
	if assistantIdx < 0 || toolIdx < 0 || assistantIdx > toolIdx {
		t.Fatalf("stored history order wrong (assistant tool_call idx=%d, tool result idx=%d): %+v", assistantIdx, toolIdx, stored)
	}
}

// TestAgent_SystemPromptDirectsWebSearch guards the web-search routing
// guideline: with web_search listed, the prompt tells the model it can search
// the web and must not claim otherwise.
func TestAgent_SystemPromptDirectsWebSearch(t *testing.T) {
	toolProvider := &mockToolProvider{
		tools: []llm.ToolDefinition{
			{Name: "search_images", Description: "Search the image library"},
			{Name: "web_search", Description: "Search the web"},
		},
	}
	ag := NewAgent(nil, toolProvider, DefaultAgentConfig())
	conv := domain.Conversation{Language: "en", ImagePath: "/photos/a.jpg"}

	prompt := ag.buildSystemPrompt(&conv)
	for _, want := range []string{
		"- web_search: Search the web",
		"web_search for current or external information",
		"never claim you cannot search the web",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("system prompt missing %q:\n%s", want, prompt)
		}
	}
}

// TestAgent_SystemPromptPrescribesWebResultPresentation guards the
// result-presentation guideline: web results are listed with title, URL and
// snippet and cited, while library results keep their paths and metadata.
func TestAgent_SystemPromptPrescribesWebResultPresentation(t *testing.T) {
	toolProvider := &mockToolProvider{
		tools: []llm.ToolDefinition{
			{Name: "search_images", Description: "Search the image library"},
			{Name: "web_search", Description: "Search the web"},
		},
	}
	ag := NewAgent(nil, toolProvider, DefaultAgentConfig())
	conv := domain.Conversation{Language: "en"}

	prompt := ag.buildSystemPrompt(&conv)
	for _, want := range []string{
		"list images with their paths and key metadata",
		"list each result's title, URL and snippet",
		"cite the URLs you used",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("system prompt missing %q:\n%s", want, prompt)
		}
	}
}
