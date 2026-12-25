package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// OpenAICompatibleChatClient talks to an OpenAI-compatible chat-completions
// endpoint. It is the chat path shared by OpenAI, DeepSeek and Alibaba Cloud.
type OpenAICompatibleChatClient struct {
	*apiClient
	Model         string
	deepSeekUsage bool
}

func newOpenAICompatibleChatClient(baseURL, apiKey, model string, deepSeekUsage bool) *OpenAICompatibleChatClient {
	headers := map[string]string{
		"Authorization": "Bearer " + apiKey,
	}
	return &OpenAICompatibleChatClient{
		apiClient:     newAPIClient(normalizeOpenAIBaseURL(baseURL), 5*time.Minute, headers),
		Model:         model,
		deepSeekUsage: deepSeekUsage,
	}
}

// NewOpenAICompatibleChatClient creates a client for OpenAI-compatible APIs.
func NewOpenAICompatibleChatClient(baseURL, apiKey, model string) *OpenAICompatibleChatClient {
	return newOpenAICompatibleChatClient(baseURL, apiKey, model, false)
}

// NewDeepSeekChatClient creates a client that also parses DeepSeek's extended
// usage fields (prompt cache and reasoning token counters).
func NewDeepSeekChatClient(baseURL, apiKey, model string) *OpenAICompatibleChatClient {
	return newOpenAICompatibleChatClient(baseURL, apiKey, model, true)
}

// NewAlibabaChatClient creates a client for the DashScope OpenAI-compatible API.
func NewAlibabaChatClient(baseURL, apiKey, model string) *OpenAICompatibleChatClient {
	return newOpenAICompatibleChatClient(baseURL, apiKey, model, false)
}

// normalizeOpenAIBaseURL strips trailing slashes and an optional /v1 suffix so
// that "/v1/chat/completions" is never doubled.
func normalizeOpenAIBaseURL(baseURL string) string {
	baseURL = strings.TrimRight(baseURL, "/")
	if before, ok := strings.CutSuffix(baseURL, "/v1"); ok {
		baseURL = before
	}
	return baseURL
}

type openAIRequest struct {
	Model     string              `json:"model"`
	Messages  []openAIChatMessage `json:"messages"`
	MaxTokens int                 `json:"max_tokens,omitempty"`
	Tools     []openAIToolParam   `json:"tools,omitempty"`
}

type openAIChatMessage struct {
	Role       string               `json:"role"`
	Content    any                  `json:"content,omitempty"`
	ToolCalls  []openAIToolCallResp `json:"tool_calls,omitempty"`
	ToolCallID string               `json:"tool_call_id,omitempty"`
}

type openAIToolParam struct {
	Type     string              `json:"type"`
	Function openAIFunctionParam `json:"function"`
}

type openAIFunctionParam struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
}

type openAIToolCallResp struct {
	ID       string `json:"id"`
	Type     string `json:"type,omitempty"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type openAIChoiceMessage struct {
	Role      string               `json:"role"`
	Content   any                  `json:"content"`
	ToolCalls []openAIToolCallResp `json:"tool_calls"`
}

type openAIChoice struct {
	Message      openAIChoiceMessage `json:"message"`
	FinishReason string              `json:"finish_reason"`
}

type openAIUsage struct {
	PromptTokens            int `json:"prompt_tokens"`
	CompletionTokens        int `json:"completion_tokens"`
	TotalTokens             int `json:"total_tokens"`
	PromptCacheHitTokens    int `json:"prompt_cache_hit_tokens"`
	PromptCacheMissTokens   int `json:"prompt_cache_miss_tokens"`
	CompletionTokensDetails *struct {
		ReasoningTokens int `json:"reasoning_tokens"`
	} `json:"completion_tokens_details"`
}

type openAIResponse struct {
	Choices []openAIChoice `json:"choices"`
	Usage   *openAIUsage   `json:"usage"`
}

// Chat performs a conversational LLM call with optional tool definitions.
func (c *OpenAICompatibleChatClient) Chat(ctx context.Context, req ChatRequest) (*ChatResponse, error) {
	messages := make([]openAIChatMessage, len(req.Messages))
	for i, m := range req.Messages {
		msg := openAIChatMessage{
			Role:       m.Role,
			Content:    m.Content,
			ToolCallID: m.ToolCallID,
		}
		if m.Role != "tool" && len(m.ToolCalls) > 0 {
			msg.ToolCalls = make([]openAIToolCallResp, len(m.ToolCalls))
			for j, tc := range m.ToolCalls {
				msg.ToolCalls[j].ID = tc.ID
				msg.ToolCalls[j].Type = "function"
				msg.ToolCalls[j].Function.Name = tc.Name
				msg.ToolCalls[j].Function.Arguments = string(tc.Arguments)
			}
		}
		messages[i] = msg
	}

	var tools []openAIToolParam
	for _, t := range req.Tools {
		tools = append(tools, openAIToolParam{
			Type: "function",
			Function: openAIFunctionParam{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  t.Parameters,
			},
		})
	}

	body := openAIRequest{
		Model:     c.Model,
		Messages:  messages,
		MaxTokens: 4000,
		Tools:     tools,
	}

	var resp openAIResponse
	if err := c.doJSON(ctx, http.MethodPost, "/v1/chat/completions", body, &resp, nil); err != nil {
		return nil, fmt.Errorf("chat completion: %w", err)
	}
	if len(resp.Choices) == 0 {
		return nil, fmt.Errorf("no choices in chat response")
	}

	choice := resp.Choices[0]
	chatResp := &ChatResponse{
		Message: ChatMessage{
			Role:    "assistant",
			Content: extractContentText(choice.Message.Content),
		},
	}

	if resp.Usage != nil {
		usage := &ChatUsage{
			PromptTokens:     resp.Usage.PromptTokens,
			CompletionTokens: resp.Usage.CompletionTokens,
			TotalTokens:      resp.Usage.TotalTokens,
		}
		if c.deepSeekUsage {
			usage.PromptCacheHitTokens = resp.Usage.PromptCacheHitTokens
			usage.PromptCacheMissTokens = resp.Usage.PromptCacheMissTokens
			if resp.Usage.CompletionTokensDetails != nil {
				usage.ReasoningTokens = resp.Usage.CompletionTokensDetails.ReasoningTokens
			}
		}
		chatResp.Usage = usage
	}

	if len(choice.Message.ToolCalls) > 0 {
		chatResp.StopReason = "tool_use"
		for _, tc := range choice.Message.ToolCalls {
			args := tc.Function.Arguments
			if args == "" {
				args = "{}"
			}
			chatResp.Message.ToolCalls = append(chatResp.Message.ToolCalls, ToolCall{
				ID:        tc.ID,
				Name:      tc.Function.Name,
				Arguments: json.RawMessage(args),
			})
		}
	} else {
		chatResp.StopReason = "end_turn"
	}

	return chatResp, nil
}

// extractContentText returns the plain-text part of a message content field,
// which may be a string or a multimodal content array.
func extractContentText(content any) string {
	switch v := content.(type) {
	case string:
		return v
	case []any:
		var parts []string
		for _, item := range v {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if t, _ := m["type"].(string); t == "text" {
				if txt, _ := m["text"].(string); txt != "" {
					parts = append(parts, txt)
				}
			}
		}
		return strings.Join(parts, "\n")
	default:
		return ""
	}
}
