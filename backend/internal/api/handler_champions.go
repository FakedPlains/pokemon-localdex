package api

import (
	"strconv"

	"github.com/gin-gonic/gin"
)

func (s *Server) handleListChampionsSeasons(c *gin.Context) {
	data, err := s.svc.ListChampionsSeasons(c.Request.Context())
	if err != nil {
		respondInternalError(c, "ListChampionsSeasons", err)
		return
	}
	respondListOK(c, data)
}

func (s *Server) handleGetChampionsSeasonRules(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		respondFail(c, CodeInvalidParam, "无效的赛季 ID")
		return
	}
	data, err := s.svc.GetChampionsSeasonRules(c.Request.Context(), id)
	if err != nil {
		respondInternalError(c, "GetChampionsSeasonRules", err)
		return
	}
	respondReadOK(c, data)
}
