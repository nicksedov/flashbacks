package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"assistant/internal/application/agent"
	"assistant/internal/application/chatconfig"
	"assistant/internal/domain"
	"assistant/internal/infrastructure/llm"
	"assistant/internal/interfaces/dto"
	"assistant/internal/interfaces/i18n"

	"github.com/gin-gonic/gin"
)

// handleCreateConversation handles POST /api/chat/conversations
func (s *Server) handleCreateConversation(c *gin.Context) {
	var req dto.CreateConversationRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		s.respondValidationError(c, http.StatusBadRequest, i18n.MsgChatInvalidRequest)
		return
	}

	uid := userID(c)

	// Clean up any previous empty conversations for this image before creating a new one
	if req.ImagePath != "" {
		s.conversationService.CleanupEmptyConversations(c.Request.Context(), uid, req.ImagePath)
	}

	conv, err := s.conversationService.CreateConversation(c.Request.Context(), uid, req.ImagePath, req.Language)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, dto.ConversationDTO{
		ID:         conv.ID,
		ImagePath:  conv.ImagePath,
		Title:      conv.Title,
		Summary:    conv.Summary,
		TokenCount: conv.TokenCount,
		MaxTokens:  s.resolveMaxTokens(c),
		Language:   conv.Language,
		CreatedAt:  conv.CreatedAt.Format("2006-01-02T15:04:05Z"),
		UpdatedAt:  conv.UpdatedAt.Format("2006-01-02T15:04:05Z"),
	})
}

// handleListConversations handles GET /api/chat/conversations
func (s *Server) handleListConversations(c *gin.Context) {
	uid := userID(c)
	imagePath := c.Query("imagePath")

	var (
		conversations []domain.Conversation
		err           error
	)
	if imagePath != "" {
		conversations, err = s.conversationService.ListConversationsByImage(c.Request.Context(), uid, imagePath)
	} else {
		conversations, err = s.conversationService.ListConversations(c.Request.Context(), uid)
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

	if err := s.conversationService.DeleteConversation(c.Request.Context(), uint(convID), userID(c)); err != nil {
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

	if _, err := s.conversationService.GetConversation(c.Request.Context(), uint(convID), userID(c)); err != nil {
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
	if _, err := s.conversationService.GetConversation(c.Request.Context(), uint(convID), userID(c)); err != nil {
		s.respondError(c, http.StatusNotFound, i18n.MsgChatConversationNotFound)
		return
	}

	// Build the chat client from the configuration core reports.
	cfg, err := s.chatConfig.Resolve(c.Request.Context())
	if err != nil {
		if errors.Is(err, chatconfig.ErrNoInstrument) {
			s.respondError(c, http.StatusNotFound, i18n.MsgChatNotConfigured)
			return
		}
		s.respondError(c, http.StatusBadGateway, i18n.MsgChatNotConfigured)
		return
	}
	chatClient, err := llm.NewChatClient(cfg.Provider.Name, cfg.Provider.APIURL, cfg.Provider.APIKey, cfg.Provider.Model)
	if err != nil {
		s.respondError(c, http.StatusInternalServerError, i18n.MsgChatLlmNoChatSupport)
		return
	}

	maxTokens := cfg.MaxTokens
	if maxTokens <= 0 {
		maxTokens = s.agentConfig.MaxConversationTokens
	}

	// Set SSE headers
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	// Stream events
	c.Stream(func(w io.Writer) bool {
		eventHandler := func(event agent.ToolEvent) {
			data, _ := json.Marshal(dto.SSEEvent{
				Type:                  event.Type,
				Name:                  event.Name,
				Status:                event.Status,
				Result:                event.Result,
				Content:               event.Content,
				Error:                 event.Error,
				TokenCount:            event.TokenCount,
				MaxTokens:             event.MaxTokens,
				ImagePaths:            event.ImagePaths,
				PromptTokens:          event.PromptTokens,
				CompletionTokens:      event.CompletionTokens,
				PromptCacheHitTokens:  event.PromptCacheHitTokens,
				PromptCacheMissTokens: event.PromptCacheMissTokens,
				ReasoningTokens:       event.ReasoningTokens,
			})
			// The SSE response is already committed; a write error is unactionable.
			_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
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
			// The SSE response is already committed; a write error is unactionable.
			_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}

		return false // Stop streaming
	})
}

// resolveMaxTokens returns the chat model's token budget when core reports one,
// falling back to the configured conversation token limit.
func (s *Server) resolveMaxTokens(c *gin.Context) int {
	if s.chatConfig != nil {
		if cfg, err := s.chatConfig.Resolve(c.Request.Context()); err == nil && cfg.MaxTokens > 0 {
			return cfg.MaxTokens
		}
	}
	return s.agentConfig.MaxConversationTokens
}
