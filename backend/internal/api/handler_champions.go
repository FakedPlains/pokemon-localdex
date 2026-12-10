package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

func (s *Server) handleListChampionsSeasons(c *gin.Context) {
	data, err := s.svc.ListChampionsSeasons(c.Request.Context())
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	respondReadJSON(c, gin.H{"data": data})
}

func (s *Server) handleGetChampionsSeasonRules(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		respondError(c, http.StatusBadRequest, "Invalid season ID")
		return
	}
	data, err := s.svc.GetChampionsSeasonRules(c.Request.Context(), id)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	if data == nil {
		respondError(c, http.StatusNotFound, "Season not found")
		return
	}
	respondReadJSON(c, gin.H{"data": data})
}
