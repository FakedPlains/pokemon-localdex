package api

import (
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

func (s *Server) handleHealth(c *gin.Context) {
	if err := s.svc.Ping(c.Request.Context()); err != nil {
		log.Printf("[API] health database ping failed: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"ok":         false,
			"service":    "pokemon-localdex-api",
			"dataSource": s.svc.Driver(),
			"runtime":    "go",
			"error":      "database unavailable",
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"ok":         true,
		"service":    "pokemon-localdex-api",
		"dataSource": s.svc.Driver(),
		"runtime":    "go",
	})
}
