package handler

import (
	"log"
	"net/http"
	"strings"

	"github.com/flashbacks/core/internal/interfaces/i18n"
	"github.com/flashbacks/core/internal/interfaces/middleware"

	"github.com/gin-gonic/gin"
)

// proxyChat forwards a public /api/chat/* request to the AI assistant service.
// Method, path, query and body are relayed unchanged, and the response — by
// build an SSE stream for message sending — is copied back chunk by chunk so
// events reach the client as they are produced.
func (s *Server) proxyChat(c *gin.Context) {
	if s.assistant == nil {
		s.respondError(c, http.StatusServiceUnavailable, i18n.MsgChatAssistantUnavailable)
		return
	}

	resp, err := s.assistant.Forward(c.Request, middleware.GetUserID(c), middleware.GetLanguage(c))
	if err != nil {
		log.Printf("chat proxy: assistant unavailable: %v", err)
		s.respondError(c, http.StatusServiceUnavailable, i18n.MsgChatAssistantUnavailable)
		return
	}
	defer func() { _ = resp.Body.Close() }()

	contentType := resp.Header.Get("Content-Type")
	if contentType != "" {
		c.Header("Content-Type", contentType)
	}
	if strings.HasPrefix(contentType, "text/event-stream") {
		c.Header("Cache-Control", "no-cache")
		c.Header("Connection", "keep-alive")
		c.Header("X-Accel-Buffering", "no")
	}

	c.Status(resp.StatusCode)

	flusher, _ := c.Writer.(http.Flusher)
	buf := make([]byte, 4096)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, writeErr := c.Writer.Write(buf[:n]); writeErr != nil {
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if readErr != nil {
			return
		}
	}
}
