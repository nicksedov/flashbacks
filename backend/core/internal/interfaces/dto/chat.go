package dto

// --- Chat / Agent API ---

// CreateConversationRequest for POST /api/chat/conversations
type CreateConversationRequest struct {
	ImagePath string `json:"imagePath,omitempty"`
	Language  string `json:"language,omitempty"` // UI language code (en, ru)
}

// ConversationDTO represents a conversation in API responses.
type ConversationDTO struct {
	ID         uint   `json:"id"`
	ImagePath  string `json:"imagePath,omitempty"`
	Title      string `json:"title"`
	Summary    string `json:"summary,omitempty"`
	TokenCount int    `json:"tokenCount"`
	MaxTokens  int    `json:"maxTokens"`
	Language   string `json:"language"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
}

// SendMessageRequest for POST /api/chat/conversations/:id/messages
type SendMessageRequest struct {
	Content string `json:"content" binding:"required"`
}

// ChatMessageDTO represents a message in API responses.
type ChatMessageDTO struct {
	ID        uint           `json:"id"`
	Role      string         `json:"role"`
	Content   string         `json:"content"`
	ToolCalls []ToolCallInfo `json:"toolCalls,omitempty"`
	CreatedAt string         `json:"createdAt"`
}

// ToolCallInfo describes a tool invocation for the frontend. Result carries
// the tool output; it is populated when the server merges stored tool results
// into the assistant message for history responses. ImagePaths carries the
// structured image paths of search-like tool results so the frontend can
// render thumbnails without parsing the text output.
type ToolCallInfo struct {
	ID         string   `json:"id,omitempty"`
	Name       string   `json:"name"`
	Arguments  string   `json:"arguments"`
	Result     string   `json:"result"`
	ImagePaths []string `json:"imagePaths,omitempty"`
}

// SSEEvent represents a server-sent event from the agent.
type SSEEvent struct {
	Type       string `json:"type"` // "tool_call", "tool_result", "message", "error", "done", "token_usage"
	Name       string `json:"name,omitempty"`
	Status     string `json:"status,omitempty"`
	Result     string `json:"result,omitempty"`
	Content    string `json:"content,omitempty"`
	Error      string `json:"error,omitempty"`
	TokenCount int    `json:"tokenCount,omitempty"`
	MaxTokens  int    `json:"maxTokens,omitempty"`
	// ImagePaths carries structured image paths on tool_result events.
	ImagePaths []string `json:"imagePaths,omitempty"`

	// DeepSeek-specific extended usage fields
	PromptTokens          int `json:"promptTokens,omitempty"`
	CompletionTokens      int `json:"completionTokens,omitempty"`
	PromptCacheHitTokens  int `json:"promptCacheHitTokens,omitempty"`
	PromptCacheMissTokens int `json:"promptCacheMissTokens,omitempty"`
	ReasoningTokens       int `json:"reasoningTokens,omitempty"`
}
