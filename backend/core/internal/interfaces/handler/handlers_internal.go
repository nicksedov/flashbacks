package handler

import (
	"crypto/subtle"
	"log"
	"net/http"

	"github.com/flashbacks/core/internal/domain"
	"github.com/flashbacks/core/internal/infrastructure/llm"

	"github.com/gin-gonic/gin"
)

// requireServiceToken guards core's internal service API (used by the assistant).
// It fails closed when the inter-service token is not configured.
func (s *Server) requireServiceToken() gin.HandlerFunc {
	return func(c *gin.Context) {
		if s.serviceToken == "" {
			log.Printf("internal API rejected a request: service token is not configured")
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		provided := c.GetHeader("X-Service-Token")
		if subtle.ConstantTimeCompare([]byte(provided), []byte(s.serviceToken)) != 1 {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		c.Next()
	}
}

// handleInternalChatConfig serves GET /internal/v1/llm/chat: the active chat
// instrument (provider, model, address, credentials) and the resolved token
// budget, so the assistant never reads core-owned LLM settings tables.
func (s *Server) handleInternalChatConfig(c *gin.Context) {
	instrument, ok := s.settingsLoader.LlmInstrumentByType(domain.InstrumentChat)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "no chat-capable provider configured"})
		return
	}

	provider := instrument.Provider
	c.JSON(http.StatusOK, gin.H{
		"provider": gin.H{
			"alias":  provider.Alias,
			"name":   provider.Name,
			"apiUrl": provider.ApiUrl,
			"apiKey": provider.ApiKey,
			"model":  instrument.Model,
		},
		"maxTokens": s.resolveChatMaxTokens(instrument),
	})
}

// resolveChatMaxTokens returns the chat model's context window: the normalized
// model table first, then the DeepSeek known-model registry, and 0 when unknown
// (the assistant then falls back to its own conversation token limit).
func (s *Server) resolveChatMaxTokens(instrument domain.LlmInstrumentSettings) int {
	provider := instrument.Provider

	if s.llmRepo != nil {
		if models, err := s.llmRepo.GetModelsByProviderAlias(provider.Alias); err == nil {
			for _, model := range models {
				if model.ModelID == instrument.Model || model.ModelName == instrument.Model {
					if model.ContextLength > 0 {
						return model.ContextLength
					}
				}
			}
		}
	}

	if provider.Name == "deepseek" {
		return llm.NewDeepSeekClient(provider.ApiUrl, provider.ApiKey, instrument.Model).ContextWindow()
	}

	return 0
}
