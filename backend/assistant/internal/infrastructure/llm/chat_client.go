// Package llm holds the chat-completion LLM client used by the AI assistant.
package llm

import (
	"context"
	"encoding/json"
)

// Provider types supported by the assistant.
const (
	ProviderOllama      = "ollama"
	ProviderOllamaCloud = "ollama_cloud"
	ProviderOpenAI      = "openai"
	ProviderDeepSeek    = "deepseek"
	ProviderAlibaba     = "alibaba"
)

// ChatMessage represents a single message in a conversation.
type ChatMessage struct {
	Role       string     `json:"role"` // "system", "user", "assistant", "tool"
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`   // populated when assistant requests tool invocations
	ToolCallID string     `json:"tool_call_id,omitempty"` // populated for role "tool" responses
}

// ToolCall represents a single tool invocation requested by the LLM.
// Its JSON shape is persisted in conversation_messages.tool_calls, so the field
// names are part of the stored-history contract and must not change.
type ToolCall struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
	// Result carries the tool output. It is not sent to LLM providers
	// (populated only server-side when merging history for the API).
	Result string `json:"result,omitempty"`
	// ImagePaths carries structured image paths of search-like tool
	// results. It is populated server-side when merging stored tool
	// results into history and is never sent to LLM providers.
	ImagePaths []string `json:"imagePaths,omitempty"`
}

// ToolDefinition describes an available tool to the LLM using JSON Schema for parameters.
type ToolDefinition struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"` // JSON Schema object
}

// ChatRequest is the input for ChatClient.Chat.
type ChatRequest struct {
	Messages []ChatMessage
	Tools    []ToolDefinition
}

// ChatUsage carries token usage information from an LLM chat response.
// DeepSeek-specific extended fields (PromptCacheHitTokens, PromptCacheMissTokens,
// ReasoningTokens) are populated only when the provider returns them.
type ChatUsage struct {
	PromptTokens          int `json:"promptTokens"`
	CompletionTokens      int `json:"completionTokens"`
	TotalTokens           int `json:"totalTokens"`
	PromptCacheHitTokens  int `json:"promptCacheHitTokens,omitempty"`  // DeepSeek: prompt_cache_hit_tokens
	PromptCacheMissTokens int `json:"promptCacheMissTokens,omitempty"` // DeepSeek: prompt_cache_miss_tokens
	ReasoningTokens       int `json:"reasoningTokens,omitempty"`       // DeepSeek: completion_tokens_details.reasoning_tokens
}

// ChatResponse is the output from ChatClient.Chat.
type ChatResponse struct {
	Message    ChatMessage
	StopReason string     // "end_turn" or "tool_use"
	Usage      *ChatUsage // Token usage from the API response (nil if not provided)
}

// ChatClient is the conversational LLM client contract used by the agent.
type ChatClient interface {
	Chat(ctx context.Context, req ChatRequest) (*ChatResponse, error)
}
