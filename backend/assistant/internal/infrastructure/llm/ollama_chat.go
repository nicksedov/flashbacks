package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// OllamaChatClient talks to the Ollama /api/chat endpoint.
type OllamaChatClient struct {
	*apiClient
	Model string
}

// NewOllamaChatClient creates a chat client for a local or cloud Ollama server.
func NewOllamaChatClient(baseURL, apiKey, model string) *OllamaChatClient {
	headers := map[string]string{}
	if apiKey != "" {
		headers["Authorization"] = "Bearer " + apiKey
	}
	return &OllamaChatClient{
		apiClient: newAPIClient(baseURL, 5*time.Minute, headers),
		Model:     model,
	}
}

type ollamaRequest struct {
	Model    string            `json:"model"`
	Messages []ollamaMessage   `json:"messages"`
	Stream   bool              `json:"stream"`
	Tools    []ollamaToolParam `json:"tools,omitempty"`
}

type ollamaMessage struct {
	Role      string              `json:"role"`
	Content   string              `json:"content"`
	ToolCalls []ollamaToolCallMsg `json:"tool_calls,omitempty"`
}

type ollamaToolParam struct {
	Type     string             `json:"type"` // "function"
	Function ollamaToolFunction `json:"function"`
}

type ollamaToolFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters,omitempty"`
}

type ollamaToolCallMsg struct {
	Function struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	} `json:"function"`
}

type ollamaResponse struct {
	Message ollamaResponseMessage `json:"message"`
	Done    bool                  `json:"done"`
}

type ollamaResponseMessage struct {
	Content   string              `json:"content"`
	ToolCalls []ollamaToolCallMsg `json:"tool_calls,omitempty"`
}

// Chat performs a conversational LLM call with optional tool definitions.
func (c *OllamaChatClient) Chat(ctx context.Context, req ChatRequest) (*ChatResponse, error) {
	messages := make([]ollamaMessage, len(req.Messages))
	for i, m := range req.Messages {
		msg := ollamaMessage{Role: m.Role, Content: m.Content}
		if m.Role == "assistant" && len(m.ToolCalls) > 0 {
			for _, tc := range m.ToolCalls {
				var args map[string]any
				if err := json.Unmarshal(tc.Arguments, &args); err != nil {
					args = map[string]any{"raw": string(tc.Arguments)}
				}
				tcMsg := ollamaToolCallMsg{}
				tcMsg.Function.Name = tc.Name
				tcMsg.Function.Arguments = args
				msg.ToolCalls = append(msg.ToolCalls, tcMsg)
			}
		}
		messages[i] = msg
	}

	var tools []ollamaToolParam
	for _, t := range req.Tools {
		tools = append(tools, ollamaToolParam{
			Type: "function",
			Function: ollamaToolFunction{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  t.Parameters,
			},
		})
	}

	body := ollamaRequest{
		Model:    c.Model,
		Messages: messages,
		Stream:   false,
		Tools:    tools,
	}

	var resp ollamaResponse
	if err := c.doJSON(ctx, http.MethodPost, "/api/chat", body, &resp, nil); err != nil {
		return nil, fmt.Errorf("ollama chat: %w", err)
	}

	chatResp := &ChatResponse{
		Message: ChatMessage{
			Role:    "assistant",
			Content: resp.Message.Content,
		},
	}

	if len(resp.Message.ToolCalls) > 0 {
		chatResp.StopReason = "tool_use"
		for i, tc := range resp.Message.ToolCalls {
			argsJSON, err := json.Marshal(tc.Function.Arguments)
			if err != nil {
				argsJSON = []byte("{}")
			}
			chatResp.Message.ToolCalls = append(chatResp.Message.ToolCalls, ToolCall{
				ID:        fmt.Sprintf("call_%d", i),
				Name:      tc.Function.Name,
				Arguments: json.RawMessage(argsJSON),
			})
		}
	} else {
		chatResp.StopReason = "end_turn"
	}

	return chatResp, nil
}
