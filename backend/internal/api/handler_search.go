package api

import (
	"net/http"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/gin-gonic/gin"
)

func (s *Server) handleGlobalSearch(c *gin.Context) {
	q := strings.TrimSpace(c.Query("q"))
	if q == "" {
		respondReadJSON(c, gin.H{
			"data": service.GlobalSearchResults{
				Pokemon:      make([]service.GlobalSearchResultItem, 0),
				Moves:        make([]service.GlobalSearchResultItem, 0),
				Abilities:    make([]service.GlobalSearchResultItem, 0),
				Items:        make([]service.GlobalSearchResultItem, 0),
				FieldEffects: make([]service.GlobalSearchResultItem, 0),
			},
		})
		return
	}
	limit := queryIntDefault(c, "limit", 5)
	if limit < 1 {
		limit = 1
	} else if limit > 20 {
		limit = 20
	}
	res, err := s.svc.GlobalSearch(c.Request.Context(), q, limit)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	respondReadJSON(c, gin.H{"data": res})
}

func (s *Server) handleResolveNames(c *gin.Context) {
	var req service.ResolveNamesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "请求体必须是 JSON 对象")
		return
	}
	res, err := s.svc.ResolveNames(c.Request.Context(), req)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": res})
}
