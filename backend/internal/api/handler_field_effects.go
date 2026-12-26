package api

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

func (s *Server) handleListFieldEffects(c *gin.Context) {
	kind := queryInt(c, "kind")
	query := strings.TrimSpace(c.Query("q"))
	data, err := s.svc.ListFieldEffects(c.Request.Context(), kind, query)
	if err != nil {
		respondInternalError(c, "ListFieldEffects", err)
		return
	}
	respondListOK(c, data)
}

func (s *Server) handleGetFieldEffect(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		respondFail(c, CodeInvalidParam, "无效的场地效果 ID")
		return
	}
	data, err := s.svc.GetFieldEffect(c.Request.Context(), id)
	if err != nil {
		respondInternalError(c, "GetFieldEffect", err)
		return
	}
	respondReadOK(c, data)
}
