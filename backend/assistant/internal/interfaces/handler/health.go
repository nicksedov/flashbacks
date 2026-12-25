package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// handleHealth reports the assistant's readiness: 200 when its database answers,
// 503 otherwise, so core's compose dependency can gate on it.
func (s *Server) handleHealth(c *gin.Context) {
	if s.dbReady != nil {
		if err := s.dbReady(); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"status": "unavailable",
				"error":  err.Error(),
			})
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
