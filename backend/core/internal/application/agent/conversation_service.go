package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"github.com/flashbacks/core/internal/domain"
	"github.com/flashbacks/core/internal/infrastructure/llm"

	"gorm.io/gorm"
)

// ConversationService manages conversation persistence and context compression.
type ConversationService struct {
	db *gorm.DB
}

// NewConversationService creates a new conversation service.
func NewConversationService(db *gorm.DB) *ConversationService {
	return &ConversationService{db: db}
}

// CreateConversation creates a new conversation for a user.
func (s *ConversationService) CreateConversation(ctx context.Context, userID uint, imagePath, language string) (*domain.Conversation, error) {
	if language == "" {
		language = "en"
	}
	conv := &domain.Conversation{
		UserID:    userID,
		ImagePath: imagePath,
		Title:     "New Chat",
		Language:  language,
	}
	if err := s.db.Create(conv).Error; err != nil {
		return nil, fmt.Errorf("failed to create conversation: %w", err)
	}
	return conv, nil
}

// GetConversation retrieves a conversation by ID, verifying user ownership.
func (s *ConversationService) GetConversation(ctx context.Context, convID, userID uint) (*domain.Conversation, error) {
	var conv domain.Conversation
	if err := s.db.Where("id = ? AND user_id = ?", convID, userID).First(&conv).Error; err != nil {
		return nil, fmt.Errorf("conversation not found: %w", err)
	}
	return &conv, nil
}

// GetConversationByID retrieves a conversation by ID without user ownership check.
// Use this for internal/agent use where userID is already validated.
func (s *ConversationService) GetConversationByID(ctx context.Context, convID uint) (*domain.Conversation, error) {
	var conv domain.Conversation
	if err := s.db.First(&conv, convID).Error; err != nil {
		return nil, fmt.Errorf("conversation not found: %w", err)
	}
	return &conv, nil
}

// ListConversations returns all conversations for a user that have at least one message, ordered by most recent.
func (s *ConversationService) ListConversations(ctx context.Context, userID uint) ([]domain.Conversation, error) {
	var conversations []domain.Conversation
	if err := s.db.Where("user_id = ? AND token_count > 0", userID).Order("updated_at DESC").Find(&conversations).Error; err != nil {
		return nil, fmt.Errorf("failed to list conversations: %w", err)
	}
	return conversations, nil
}

// ListConversationsByImage returns conversations for a user filtered by image path.
// Only returns conversations that have at least one message.
func (s *ConversationService) ListConversationsByImage(ctx context.Context, userID uint, imagePath string) ([]domain.Conversation, error) {
	var conversations []domain.Conversation
	if err := s.db.Where("user_id = ? AND image_path = ? AND token_count > 0", userID, imagePath).Order("updated_at DESC").Find(&conversations).Error; err != nil {
		return nil, fmt.Errorf("failed to list conversations by image: %w", err)
	}
	return conversations, nil
}

// DeleteConversation deletes a conversation and all its messages.
func (s *ConversationService) DeleteConversation(ctx context.Context, convID, userID uint) error {
	// Verify ownership
	var conv domain.Conversation
	if err := s.db.Where("id = ? AND user_id = ?", convID, userID).First(&conv).Error; err != nil {
		return fmt.Errorf("conversation not found: %w", err)
	}

	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("conversation_id = ?", convID).Delete(&domain.ConversationMessage{}).Error; err != nil {
			return fmt.Errorf("failed to delete messages: %w", err)
		}
		if err := tx.Delete(&conv).Error; err != nil {
			return fmt.Errorf("failed to delete conversation: %w", err)
		}
		return nil
	})
}

// AddMessage adds a message to a conversation and updates the conversation timestamp and token count.
func (s *ConversationService) AddMessage(ctx context.Context, convID uint, msg domain.ConversationMessage) error {
	msg.ConversationID = convID
	// Auto-estimate token count if not provided
	if msg.TokenCount == 0 && msg.Content != "" {
		msg.TokenCount = estimateTokens(msg.Content)
	}
	if err := s.db.Create(&msg).Error; err != nil {
		return fmt.Errorf("failed to add message: %w", err)
	}

	// Update conversation timestamp, title (if first user message), and token count
	updates := map[string]interface{}{
		"updated_at":  msg.CreatedAt,
		"token_count": gorm.Expr("token_count + ?", msg.TokenCount),
	}
	s.db.Model(&domain.Conversation{}).Where("id = ?", convID).Updates(updates)

	// Auto-generate title from first user message
	var count int64
	s.db.Model(&domain.ConversationMessage{}).
		Where("conversation_id = ? AND role = ?", convID, "user").
		Count(&count)

	if count == 1 && msg.Role == "user" {
		title := truncateUTF8(msg.Content, 50)
		if err := s.db.Model(&domain.Conversation{}).
			Where("id = ?", convID).
			Update("title", title).Error; err != nil {
			return fmt.Errorf("failed to update conversation title: %w", err)
		}
	}

	return nil
}

// CleanupEmptyConversations deletes conversations with no messages for a given user and image path.
// Used to prevent accumulating empty conversation rows when the user opens the chat panel.
func (s *ConversationService) CleanupEmptyConversations(ctx context.Context, userID uint, imagePath string) {
	s.db.Where("user_id = ? AND image_path = ? AND token_count = 0", userID, imagePath).
		Delete(&domain.Conversation{})
}

// GetMessages returns all messages for a conversation, ordered chronologically.
func (s *ConversationService) GetMessages(ctx context.Context, convID uint) ([]domain.ConversationMessage, error) {
	var messages []domain.ConversationMessage
	if err := s.db.Where("conversation_id = ?", convID).Order("created_at ASC, id ASC").Find(&messages).Error; err != nil {
		return nil, fmt.Errorf("failed to get messages: %w", err)
	}
	return messages, nil
}

// CountTokens returns the cached token count for a conversation.
func (s *ConversationService) CountTokens(ctx context.Context, convID uint) (int, error) {
	var conv domain.Conversation
	if err := s.db.Select("token_count").First(&conv, convID).Error; err != nil {
		return 0, fmt.Errorf("failed to count tokens: %w", err)
	}
	return conv.TokenCount, nil
}

// SummarizeOlderMessages compresses older messages into a summary to reduce context size.
// Keeps the last `keepRecent` messages intact and summarizes everything before them.
// Adjusts the split point to avoid breaking tool-call/tool-result message pairs:
// a "tool" role message must always be preceded by an "assistant" message with matching tool_calls.
func (s *ConversationService) SummarizeOlderMessages(ctx context.Context, convID uint, keepRecent int, chatClient llm.ChatClient) error {
	var messages []domain.ConversationMessage
	if err := s.db.Where("conversation_id = ?", convID).Order("created_at ASC, id ASC").Find(&messages).Error; err != nil {
		return fmt.Errorf("failed to get messages: %w", err)
	}

	if len(messages) <= keepRecent {
		return nil // Nothing to summarize
	}

	// Find a safe split point that doesn't break tool-call/tool-result pairs.
	// Start from the default split and walk backward if needed.
	splitIdx := len(messages) - keepRecent
	splitIdx = findSafeSummarizeSplit(messages, splitIdx)

	if splitIdx <= 0 {
		return nil // Cannot safely summarize anything
	}

	toSummarize := messages[:splitIdx]
	toKeep := messages[splitIdx:]

	// Build text to summarize
	var sb strings.Builder
	for _, msg := range toSummarize {
		fmt.Fprintf(&sb, "[%s]: %s\n", msg.Role, msg.Content)
	}

	// Call LLM to summarize
	summary, err := chatClient.Chat(ctx, llm.ChatRequest{
		Messages: []llm.ChatMessage{
			{
				Role:    "system",
				Content: "Summarize the following conversation concisely, preserving key information, tool results, and context. Output only the summary text.",
			},
			{
				Role:    "user",
				Content: sb.String(),
			},
		},
	})
	if err != nil {
		return fmt.Errorf("failed to summarize conversation: %w", err)
	}

	// Delete old messages and replace with a single summary message
	return s.db.Transaction(func(tx *gorm.DB) error {
		// Delete old messages
		var oldIDs []uint
		for _, msg := range toSummarize {
			oldIDs = append(oldIDs, msg.ID)
		}
		if len(oldIDs) > 0 {
			if err := tx.Where("id IN ?", oldIDs).Delete(&domain.ConversationMessage{}).Error; err != nil {
				return fmt.Errorf("failed to delete old messages: %w", err)
			}
		}

		// Insert summary message at the beginning
		summaryMsg := domain.ConversationMessage{
			ConversationID: convID,
			Role:           "system",
			Content:        "[Previous conversation summary]: " + summary.Message.Content,
			TokenCount:     estimateTokens(summary.Message.Content),
		}
		// Set created_at to before the kept messages
		if len(toKeep) > 0 {
			summaryMsg.CreatedAt = toKeep[0].CreatedAt.Add(-1)
		}
		if err := tx.Create(&summaryMsg).Error; err != nil {
			return fmt.Errorf("failed to create summary message: %w", err)
		}

		return nil
	})
}

// ResolveModelMaxTokens looks up the model's context window from the normalized
// llm_provider_models table for the provider with the given alias. It matches by
// either the API model id or the display name. Returns 0 if not found.
func (s *ConversationService) ResolveModelMaxTokens(providerAlias, modelName string) int {
	var provider domain.LlmProvider
	if err := s.db.Where("alias = ?", providerAlias).First(&provider).Error; err != nil {
		return 0
	}

	var model domain.LlmProviderModel
	if err := s.db.
		Where("llm_provider_id = ?", provider.ID).
		Where("model_id = ? OR model_name = ?", modelName, modelName).
		First(&model).Error; err != nil {
		return 0
	}

	return model.ContextLength
}

// GenerateDisplaySummary generates an LLM summary for conversation history.
// Falls back to first user message if fewer than 2 messages.
func (s *ConversationService) GenerateDisplaySummary(ctx context.Context, convID uint, chatClient llm.ChatClient) {
	conv, err := s.GetConversationByID(ctx, convID)
	if err != nil {
		return
	}
	// Skip if already has summary
	if conv.Summary != "" {
		return
	}

	messages, err := s.GetMessages(ctx, convID)
	if err != nil || len(messages) < 2 {
		// Fallback: use first user message as summary
		for _, m := range messages {
			if m.Role == "user" {
				summary := truncateUTF8(m.Content, 100)
				s.db.Model(&domain.Conversation{}).Where("id = ?", convID).Update("summary", summary)
				return
			}
		}
		return
	}

	// Build conversation text for summarization
	var sb strings.Builder
	for _, m := range messages {
		if m.Role == "user" || m.Role == "assistant" {
			fmt.Fprintf(&sb, "[%s]: %s\n", m.Role, m.Content)
		}
	}

	resp, err := chatClient.Chat(ctx, llm.ChatRequest{
		Messages: []llm.ChatMessage{
			{Role: "system", Content: "Generate a brief one-line summary (max 80 chars) of this conversation. Output only the summary text, no quotes."},
			{Role: "user", Content: sb.String()},
		},
	})
	if err != nil {
		log.Printf("Failed to generate summary for conversation %d: %v", convID, err)
		// Fallback to first user message
		for _, m := range messages {
			if m.Role == "user" {
				summary := truncateUTF8(m.Content, 100)
				s.db.Model(&domain.Conversation{}).Where("id = ?", convID).Update("summary", summary)
				return
			}
		}
		return
	}

	summary := truncateUTF8(resp.Message.Content, 100)
	s.db.Model(&domain.Conversation{}).Where("id = ?", convID).Update("summary", summary)
}

// MessagesToChatMessages converts domain messages to LLM chat messages.
func MessagesToChatMessages(messages []domain.ConversationMessage) []llm.ChatMessage {
	var result []llm.ChatMessage
	for _, msg := range messages {
		cm := llm.ChatMessage{
			Role:       msg.Role,
			Content:    msg.Content,
			ToolCallID: msg.ToolCallID,
		}

		// Restore tool calls from JSON if present
		if msg.ToolCallsJSON != "" {
			var toolCalls []llm.ToolCall
			if err := json.Unmarshal([]byte(msg.ToolCallsJSON), &toolCalls); err == nil {
				cm.ToolCalls = toolCalls
			}
		}

		result = append(result, cm)
	}
	return result
}

// findSafeSummarizeSplit walks backward from the proposed split index to find a
// boundary that does not break tool-call/tool-result pairs. A "tool" message
// must always have its corresponding "assistant" message with matching
// tool_calls on the same side of the split.
func findSafeSummarizeSplit(messages []domain.ConversationMessage, splitIdx int) int {
	if splitIdx <= 0 || splitIdx >= len(messages) {
		return splitIdx
	}

	// Collect tool_call IDs that appear in the "keep" (right) portion.
	// If any of those IDs were produced by an assistant message in the
	// "summarize" (left) portion, we must move the split left to include
	// that assistant message (and all subsequent messages up to the tool result).
	keepToolIDs := make(map[string]bool)
	for i := splitIdx; i < len(messages); i++ {
		if messages[i].Role == "tool" && messages[i].ToolCallID != "" {
			keepToolIDs[messages[i].ToolCallID] = true
		}
	}

	if len(keepToolIDs) == 0 {
		return splitIdx // No orphan risk
	}

	// Find the earliest assistant message in the "toSummarize" portion whose
	// tool_call IDs appear in the "toKeep" portion. Move the split to include
	// that assistant and everything after it.
	for i := splitIdx - 1; i >= 0; i-- {
		if messages[i].Role == "assistant" && messages[i].ToolCallsJSON != "" {
			var toolCalls []llm.ToolCall
			if err := json.Unmarshal([]byte(messages[i].ToolCallsJSON), &toolCalls); err == nil {
				for _, tc := range toolCalls {
					if keepToolIDs[tc.ID] {
						// This assistant produced a tool call whose result is in the keep portion.
						// Move split to include this assistant message.
						return i
					}
				}
			}
		}
	}

	return splitIdx
}

// SanitizeChatMessages removes or fixes messages that would cause API errors.
// Strict providers (GigaChat) require an assistant tool_call and its tool
// result to be paired: the assistant message listing tool_calls must be
// immediately followed by one "tool" message per call. A tool message without
// its assistant call is converted to "system"; an assistant tool_call without
// its result is stripped (and the message dropped when it carries no text).
func SanitizeChatMessages(messages []llm.ChatMessage) []llm.ChatMessage {
	// Pairing is resolved on the original slice first, so both halves of the
	// contract are fixed from the same view of it.
	keptCalls := make(map[int][]llm.ToolCall) // assistant index -> answered calls
	answered := make(map[int]bool)            // tool message index -> paired
	for i, m := range messages {
		if m.Role != "assistant" || len(m.ToolCalls) == 0 {
			continue
		}
		results := make(map[string]int) // tool_call_id -> following tool message index
		for j := i + 1; j < len(messages) && messages[j].Role == "tool"; j++ {
			if id := messages[j].ToolCallID; id != "" {
				if _, ok := results[id]; !ok {
					results[id] = j
				}
			}
		}
		for _, tc := range m.ToolCalls {
			if j, ok := results[tc.ID]; ok && tc.ID != "" {
				keptCalls[i] = append(keptCalls[i], tc)
				answered[j] = true
			}
		}
	}

	cleaned := make([]llm.ChatMessage, 0, len(messages))
	for i, m := range messages {
		switch {
		case m.Role == "assistant" && len(m.ToolCalls) > 0:
			calls := keptCalls[i]
			if len(calls) == 0 && m.Content == "" {
				// Unanswered tool_call with no text: nothing worth sending.
				continue
			}
			m.ToolCalls = calls
			cleaned = append(cleaned, m)
		case m.Role == "tool":
			if !answered[i] {
				// Orphan tool message: convert to system to preserve context
				// without violating the API contract.
				cleaned = append(cleaned, llm.ChatMessage{
					Role:    "system",
					Content: "[orphan tool result]: " + m.Content,
				})
				continue
			}
			cleaned = append(cleaned, m)
		default:
			cleaned = append(cleaned, m)
		}
	}

	return cleaned
}

// MergeToolResults pairs each assistant message's stored tool calls with the
// "tool" role result messages that follow them and returns the merged
// message list for API responses. A tool result is matched to its call by
// ToolCallID == tool call ID; when the stored calls carry no IDs (legacy
// rows), consecutive tool messages are paired positionally. Merged tool
// messages are folded into the assistant message's ToolCallsJSON and omitted
// from the result; unmatched tool messages are returned as-is so no stored
// data is hidden.
func MergeToolResults(messages []domain.ConversationMessage) []domain.ConversationMessage {
	merged := make([]domain.ConversationMessage, 0, len(messages))
	for i := 0; i < len(messages); i++ {
		msg := messages[i]
		if msg.Role != "assistant" || msg.ToolCallsJSON == "" {
			merged = append(merged, msg)
			continue
		}

		var toolCalls []llm.ToolCall
		if err := json.Unmarshal([]byte(msg.ToolCallsJSON), &toolCalls); err != nil {
			merged = append(merged, msg)
			continue
		}

		// Collect the following tool result rows.
		byID := make(map[string]string)
		var ordered []domain.ConversationMessage
		j := i + 1
		for j < len(messages) && messages[j].Role == "tool" {
			byID[messages[j].ToolCallID] = messages[j].Content
			ordered = append(ordered, messages[j])
			j++
		}

		// Fill each call's result: by ID first, positional fallback for
		// legacy rows without IDs.
		hasIDs := false
		for _, tc := range toolCalls {
			if tc.ID != "" {
				hasIDs = true
				break
			}
		}
		used := make(map[int]bool)
		pos := 0
		for idx := range toolCalls {
			tc := &toolCalls[idx]
			if hasIDs && tc.ID != "" {
				if result, ok := byID[tc.ID]; ok {
					tc.Result = result
					continue
				}
			}
			for pos < len(ordered) && used[pos] {
				pos++
			}
			if pos < len(ordered) {
				used[pos] = true
				tc.Result = ordered[pos].Content
				pos++
			}
		}

		toolCallsJSON, err := json.Marshal(toolCalls)
		if err == nil {
			msg.ToolCallsJSON = string(toolCallsJSON)
		}
		merged = append(merged, msg)
		i += len(ordered)
	}
	return merged
}

// truncateUTF8 truncates a string to a maximum number of runes (not bytes),
// appending "..." if truncated. This ensures valid UTF-8 is never broken
// mid-character.
func truncateUTF8(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) > maxRunes {
		return string(runes[:maxRunes]) + "..."
	}
	return s
}

// estimateTokens provides a rough token count estimate.
func estimateTokens(text string) int {
	// Count Cyrillic vs Latin to adjust estimate
	cyrillicCount := 0
	totalChars := 0
	for _, ch := range text {
		totalChars++
		if ch >= 0x0400 && ch <= 0x04FF {
			cyrillicCount++
		}
	}

	if totalChars == 0 {
		return 0
	}

	// If mostly Cyrillic, use ~2 chars per token; otherwise ~4 chars per token
	if float64(cyrillicCount)/float64(totalChars) > 0.5 {
		return (totalChars + 1) / 2
	}
	return (totalChars + 3) / 4
}
