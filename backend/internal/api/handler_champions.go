package api

import (
	"strconv"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/service"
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

func (s *Server) handleGetChampionsSpeedMeta(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		respondFail(c, CodeInvalidParam, "无效的赛季 ID")
		return
	}

	format := strings.TrimSpace(c.DefaultQuery("format", "double"))
	if format != "double" && format != "single" {
		respondFail(c, CodeInvalidParam, "format 仅支持 double 或 single")
		return
	}

	limit := service.DefaultSpeedMetaLimit
	if rawLimit := strings.TrimSpace(c.Query("limit")); rawLimit != "" {
		n, err := strconv.Atoi(rawLimit)
		if err != nil || n <= 0 {
			respondFail(c, CodeInvalidParam, "limit 须为正整数")
			return
		}
		if n > service.MaxSpeedMetaLimit {
			n = service.MaxSpeedMetaLimit
		}
		limit = n
	}

	data, err := s.svc.GetChampionsSpeedMeta(c.Request.Context(), id, format, limit)
	if err != nil {
		respondInternalError(c, "GetChampionsSpeedMeta", err)
		return
	}
	respondListOK(c, data)
}
