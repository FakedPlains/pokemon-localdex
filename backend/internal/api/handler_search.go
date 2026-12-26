package api

import (
	"fmt"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/gin-gonic/gin"
)

func (s *Server) handleGlobalSearch(c *gin.Context) {
	q := strings.TrimSpace(c.Query("q"))
	if q == "" {
		respondReadOK(c, service.GlobalSearchResults{
			Pokemon:      make([]service.GlobalSearchResultItem, 0),
			Moves:        make([]service.GlobalSearchResultItem, 0),
			Abilities:    make([]service.GlobalSearchResultItem, 0),
			Items:        make([]service.GlobalSearchResultItem, 0),
			FieldEffects: make([]service.GlobalSearchResultItem, 0),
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
		respondInternalError(c, "GlobalSearch", err)
		return
	}
	respondReadOK(c, res)
}

func (s *Server) handleResolveNames(c *gin.Context) {
	var req service.ResolveNamesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		if isMaxBytesErr(err) {
			respondFail(c, CodePayloadTooLarge, "请求体过大")
			return
		}
		respondFail(c, CodeInvalidParam, "请求体必须是 JSON 对象")
		return
	}
	if len(req.Pokemon) > maxResolveArrayItems ||
		len(req.Items) > maxResolveArrayItems ||
		len(req.Abilities) > maxResolveArrayItems ||
		len(req.Moves) > maxResolveArrayItems {
		respondFail(c, CodeInvalidParam, fmt.Sprintf("单次解析各类条目最多支持 %d 条", maxResolveArrayItems))
		return
	}

	res, err := s.svc.ResolveNames(c.Request.Context(), req)
	if err != nil {
		respondInternalError(c, "ResolveNames", err)
		return
	}
	respondOK(c, res)
}
