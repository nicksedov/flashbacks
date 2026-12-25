// Package handler exposes the assistant service HTTP API.
package handler

import (
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"assistant/internal/application/agent"
	"assistant/internal/application/chatconfig"
	"assistant/internal/interfaces/i18n"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Deps carries the handler dependencies.
type Deps struct {
	DB                  *gorm.DB
	ConversationService *agent.ConversationService
	Agent               *agent.Agent
	AgentConfig         agent.AgentConfig
	ChatConfig          chatconfig.Resolver
	ServiceToken        string
	// DBReady reports whether the database is usable, for the health endpoint.
	DBReady func() error
}

// Server serves the assistant's internal chat API and its health endpoint.
type Server struct {
	db                  *gorm.DB
	conversationService *agent.ConversationService
	agent               *agent.Agent
	agentConfig         agent.AgentConfig
	chatConfig          chatconfig.Resolver
	serviceToken        string
	dbReady             func() error
}

// NewServer creates the assistant HTTP server.
func NewServer(deps Deps) *Server {
	return &Server{
		db:                  deps.DB,
		conversationService: deps.ConversationService,
		agent:               deps.Agent,
		agentConfig:         deps.AgentConfig,
		chatConfig:          deps.ChatConfig,
		serviceToken:        deps.ServiceToken,
		dbReady:             deps.DBReady,
	}
}

// Router builds the gin engine: /health plus the token-guarded /api/chat routes.
func (s *Server) Router() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())

	r.GET("/health", s.handleHealth)

	api := r.Group("/api/chat")
	api.Use(s.requireInternalCaller())
	{
		api.POST("/conversations", s.handleCreateConversation)
		api.GET("/conversations", s.handleListConversations)
		api.DELETE("/conversations/:id", s.handleDeleteConversation)
		api.POST("/conversations/:id/messages", s.handleSendMessage)
		api.GET("/conversations/:id/messages", s.handleGetMessages)
	}
	return r
}

// requireInternalCaller authenticates the internal caller: the request must
// carry the inter-service token and the user identity resolved by core.
func (s *Server) requireInternalCaller() gin.HandlerFunc {
	return func(c *gin.Context) {
		if s.serviceToken == "" {
			slog.Warn("assistant chat API rejected a request: service token is not configured")
			s.respondError(c, http.StatusUnauthorized, i18n.MsgInternalUnauthorized)
			c.Abort()
			return
		}
		provided := c.GetHeader("X-Service-Token")
		if subtle.ConstantTimeCompare([]byte(provided), []byte(s.serviceToken)) != 1 {
			s.respondError(c, http.StatusUnauthorized, i18n.MsgInternalUnauthorized)
			c.Abort()
			return
		}

		userID, err := strconv.ParseUint(c.GetHeader("X-User-ID"), 10, 64)
		if err != nil || userID == 0 {
			s.respondError(c, http.StatusBadRequest, i18n.MsgInternalMissingUser)
			c.Abort()
			return
		}
		c.Set("userID", uint(userID))
		c.Set("language", normalizeLanguage(c.GetHeader("X-User-Language")))
		c.Next()
	}
}

// userID returns the authenticated user id set by requireInternalCaller.
func userID(c *gin.Context) uint {
	value, _ := c.Get("userID")
	id, _ := value.(uint)
	return id
}

// language returns the request language ("en" or "ru").
func language(c *gin.Context) string {
	value, _ := c.Get("language")
	if lang, ok := value.(string); ok && lang != "" {
		return lang
	}
	return "en"
}

// normalizeLanguage maps a language header to a supported locale.
func normalizeLanguage(header string) string {
	header = strings.ToLower(strings.TrimSpace(header))
	if strings.HasPrefix(header, "ru") {
		return "ru"
	}
	return "en"
}

// respondError writes a translated error response.
func (s *Server) respondError(c *gin.Context, code int, key i18n.MessageKey) {
	c.JSON(code, i18n.ErrorResponseResolved(key, language(c)))
}

// respondValidationError writes a translated validation error response.
func (s *Server) respondValidationError(c *gin.Context, code int, key i18n.MessageKey) {
	c.JSON(code, i18n.ValidationErrorResolved(key, language(c)))
}

// respondSuccess writes a translated success response.
func (s *Server) respondSuccess(c *gin.Context, code int, key i18n.MessageKey, data ...any) {
	var payload any
	if len(data) > 0 {
		payload = data[0]
	}
	c.JSON(code, i18n.SuccessResponseResolved(key, language(c), payload))
}
