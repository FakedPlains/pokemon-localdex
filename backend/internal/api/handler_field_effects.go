package api

import (
	"strconv"

	"github.com/gin-gonic/gin"
)

func (s *Server) handleListFieldEffects(c *gin.Context) {
	kind, errMsg := parseOptionalPosIntQuery(c, "kind", "kind")
	if errMsg != "" {
		respondFail(c, CodeInvalidParam, errMsg)
		return
	}
	if kind != nil && *kind > 5 {
		respondFail(c, CodeInvalidParam, "kind 必须在 1..5 之间")
		return
	}
	query, errMsg := parseOptionalTextQuery(c, "q", "搜索关键词", maxQueryTextRunes)
	if errMsg != "" {
		respondFail(c, CodeInvalidParam, errMsg)
		return
	}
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
