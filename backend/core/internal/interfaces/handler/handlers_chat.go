package handler

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/flashbacks/core/internal/application/agent"
	"github.com/flashbacks/core/internal/domain"
	"github.com/flashbacks/core/internal/infrastructure/llm"
	"github.com/flashbacks/core/internal/interfaces/dto"
	"github.com/flashbacks/core/internal/interfaces/i18n"
	"github.com/flashbacks/core/internal/interfaces/middleware"

	"github.com/gin-gonic/gin"
)

// handleCreateConversation handles POST /api/chat/conversations
func (s *Server) handleCreateConversation(c *gin.Context) {
	var req dto.CreateConversationRequest
	if err := c.ShouldBindJSON(&req); err != nil && err != io.EOF {
		s.respondValidationError(c, http.StatusBadRequest, i18n.MsgChatInvalidRequest)
		return
	}

	userID := middleware.GetUserID(c)

	// Clean up any previous empty conversations for this image before creating a new one
	if req.ImagePath != "" {
		s.conversationService.CleanupEmptyConversations(c.Request.Context(), userID, req.ImagePath)
	}

	conv, err := s.conversationService.CreateConversation(c.Request.Context(), userID, req.ImagePath, req.Language)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Resolve max tokens from active provider/model
	maxTokens := s.resolveMaxTokens(c)

	c.JSON(http.StatusCreated, dto.ConversationDTO{
		ID:         conv.ID,
		ImagePath:  conv.ImagePath,
		Title:      conv.Title,
		Summary:    conv.Summary,
		TokenCount: conv.TokenCount,
		MaxTokens:  maxTokens,
		Language:   conv.Language,
		CreatedAt:  conv.CreatedAt.Format("2006-01-02T15:04:05Z"),
		UpdatedAt:  conv.UpdatedAt.Format("2006-01-02T15:04:05Z"),
	})
}

// handleListConversations handles GET /api/chat/conversations
func (s *Server) handleListConversations(c *gin.Context) {
	userID := middleware.GetUserID(c)
	imagePath := c.Query("imagePath")

	var conversations []domain.Conversation
	var err error
	if imagePath != "" {
		conversations, err = s.conversationService.ListConversationsByImage(c.Request.Context(), userID, imagePath)
	} else {
		conversations, err = s.conversationService.ListConversations(c.Request.Context(), userID)
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	maxTokens := s.resolveMaxTokens(c)

	result := make([]dto.ConversationDTO, len(conversations))
	for i, conv := range conversations {
		result[i] = dto.ConversationDTO{
			ID:         conv.ID,
			ImagePath:  conv.ImagePath,
			Title:      conv.Title,
			Summary:    conv.Summary,
			TokenCount: conv.TokenCount,
			MaxTokens:  maxTokens,
			Language:   conv.Language,
			CreatedAt:  conv.CreatedAt.Format("2006-01-02T15:04:05Z"),
			UpdatedAt:  conv.UpdatedAt.Format("2006-01-02T15:04:05Z"),
		}
	}

	c.JSON(http.StatusOK, result)
}

// handleDeleteConversation handles DELETE /api/chat/conversations/:id
func (s *Server) handleDeleteConversation(c *gin.Context) {
	convID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		s.respondValidationError(c, http.StatusBadRequest, i18n.MsgChatInvalidConversationID)
		return
	}

	userID := middleware.GetUserID(c)
	if err := s.conversationService.DeleteConversation(c.Request.Context(), uint(convID), userID); err != nil {
		s.respondError(c, http.StatusInternalServerError, i18n.MsgChatConversationNotFound)
		return
	}

	s.respondSuccess(c, http.StatusOK, i18n.MsgChatConversationDeleted)
}

// handleGetMessages handles GET /api/chat/conversations/:id/messages
func (s *Server) handleGetMessages(c *gin.Context) {
	convID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		s.respondValidationError(c, http.StatusBadRequest, i18n.MsgChatInvalidConversationID)
		return
	}

	// Verify ownership
	userID := middleware.GetUserID(c)
	if _, err := s.conversationService.GetConversation(c.Request.Context(), uint(convID), userID); err != nil {
		s.respondError(c, http.StatusNotFound, i18n.MsgChatConversationNotFound)
		return
	}

	messages, err := s.conversationService.GetMessages(c.Request.Context(), uint(convID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Fold each assistant message's stored tool calls with the "tool" role
	// result rows that follow them, so history renders the same merged
	// toolCalls[].result shape the live streaming session builds.
	messages = agent.MergeToolResults(messages)

	result := make([]dto.ChatMessageDTO, 0, len(messages))
	for _, msg := range messages {
		d := dto.ChatMessageDTO{
			ID:        msg.ID,
			Role:      msg.Role,
			Content:   msg.Content,
			CreatedAt: msg.CreatedAt.Format("2006-01-02T15:04:05Z"),
		}

		// Parse tool calls from JSON. Stored arguments are raw JSON objects
		// (json.RawMessage), so they are stringified into the DTO's string
		// field instead of failing the whole unmarshal.
		if msg.ToolCallsJSON != "" {
			var stored []llm.ToolCall
			if err := json.Unmarshal([]byte(msg.ToolCallsJSON), &stored); err == nil {
				toolCalls := make([]dto.ToolCallInfo, 0, len(stored))
				for _, tc := range stored {
					args := string(tc.Arguments)
					if len(tc.Arguments) == 0 {
						args = "{}"
					}
					toolCalls = append(toolCalls, dto.ToolCallInfo{
						ID:         tc.ID,
						Name:       tc.Name,
						Arguments:  args,
						Result:     tc.Result,
						ImagePaths: tc.ImagePaths,
					})
				}
				d.ToolCalls = toolCalls
			}
		}

		result = append(result, d)
	}

	c.JSON(http.StatusOK, result)
}

// handleSendMessage handles POST /api/chat/conversations/:id/messages with SSE streaming.
func (s *Server) handleSendMessage(c *gin.Context) {
	convID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		s.respondValidationError(c, http.StatusBadRequest, i18n.MsgChatInvalidConversationID)
		return
	}

	var req dto.SendMessageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		s.respondValidationError(c, http.StatusBadRequest, i18n.MsgChatContentRequired)
		return
	}

	// Verify ownership
	userID := middleware.GetUserID(c)
	if _, err := s.conversationService.GetConversation(c.Request.Context(), uint(convID), userID); err != nil {
		s.respondError(c, http.StatusNotFound, i18n.MsgChatConversationNotFound)
		return
	}

	// Create LLM chat client from chat provider
	chatClient, _, _, ok := s.llmFactory.CreateChatClient(c)
	if !ok {
		return // Error already written by CreateChatClient
	}

	// Resolve max tokens from model cache
	maxTokens := s.resolveMaxTokens(c)

	// Set SSE headers
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	// Stream events
	c.Stream(func(w io.Writer) bool {
		eventHandler := func(event agent.ToolEvent) {
			data, _ := json.Marshal(dto.SSEEvent{
				Type:       event.Type,
				Name:       event.Name,
				Status:     event.Status,
				Result:     event.Result,
				Content:    event.Content,
				Error:      event.Error,
				TokenCount: event.TokenCount,
				MaxTokens:  event.MaxTokens,
				ImagePaths: event.ImagePaths,
				// DeepSeek-specific extended usage fields
				PromptTokens:          event.PromptTokens,
				CompletionTokens:      event.CompletionTokens,
				PromptCacheHitTokens:  event.PromptCacheHitTokens,
				PromptCacheMissTokens: event.PromptCacheMissTokens,
				ReasoningTokens:       event.ReasoningTokens,
			})
			fmt.Fprintf(w, "data: %s\n\n", data)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}

		_, err := s.agent.ProcessMessage(c.Request.Context(), uint(convID), req.Content, chatClient, eventHandler, maxTokens)
		if err != nil {
			data, _ := json.Marshal(dto.SSEEvent{
				Type:  "error",
				Error: err.Error(),
			})
			fmt.Fprintf(w, "data: %s\n\n", data)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}

		return false // Stop streaming
	})
}

// resolveMaxTokens resolves max tokens from the active provider's model table, falling back to config default.
// For DeepSeek providers, also checks the known model registry as a fallback.
func (s *Server) resolveMaxTokens(c *gin.Context) int {
	// Get model from chat instrument settings
	instrument, ok := s.settingsLoader.LlmInstrumentByType(domain.InstrumentChat)
	if !ok {
		return s.agentConfig.MaxConversationTokens
	}
	provider := instrument.Provider

	// Resolve from the normalized provider models table first
	modelMax := s.conversationService.ResolveModelMaxTokens(provider.Alias, instrument.Model)
	if modelMax > 0 {
		return modelMax
	}

	// For DeepSeek, fall back to the known model registry
	if provider.Name == "deepseek" {
		// Create a temporary client just to resolve the context window
		dsClient := llm.NewDeepSeekClient(provider.ApiUrl, provider.ApiKey, instrument.Model)
		return dsClient.ContextWindow()
	}

	return s.agentConfig.MaxConversationTokens
}
