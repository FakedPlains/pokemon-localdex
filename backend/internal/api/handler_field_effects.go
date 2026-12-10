package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

func (s *Server) handleListFieldEffects(c *gin.Context) {
	kind := queryInt(c, "kind")
	data, err := s.svc.ListFieldEffects(c.Request.Context(), kind)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	respondReadJSON(c, gin.H{"data": data})
}

func (s *Server) handleGetFieldEffect(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		respondError(c, http.StatusBadRequest, "Invalid id")
		return
	}
	data, err := s.svc.GetFieldEffect(c.Request.Context(), id)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	if data == nil {
		respondError(c, http.StatusNotFound, "Field effect not found")
		return
	}
	respondReadJSON(c, gin.H{"data": data})
}
