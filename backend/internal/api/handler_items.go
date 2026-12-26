package api

import (
	"strconv"

	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/gin-gonic/gin"
)

func (s *Server) handleListItems(c *gin.Context) {
	filters := service.ItemListFilters{
		Query:    c.Query("q"),
		Category: c.Query("category"),
		Limit:    clampListLimit(queryInt(c, "limit")),
		Offset:   clampOffset(queryIntDefault(c, "offset", 0)),
	}
	res, err := s.svc.ListItems(c.Request.Context(), filters)
	if err != nil {
		respondInternalError(c, "ListItems", err)
		return
	}
	respondPaginated(c, res, filters.Offset, filters.Limit)
}

func (s *Server) handleItemPosition(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		respondFail(c, CodeInvalidParam, "无效的道具 ID")
		return
	}
	pos, err := s.svc.GetItemPosition(c.Request.Context(), id, service.ItemListFilters{
		Query:    c.Query("q"),
		Category: c.Query("category"),
	})
	if err != nil {
		respondInternalError(c, "GetItemPosition", err)
		return
	}
	if pos == nil {
		respondReadOK(c, nil)
		return
	}
	respondReadOK(c, gin.H{"position": *pos})
}

func (s *Server) handleGetItem(c *gin.Context) {
	entry, err := s.svc.GetItem(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondInternalError(c, "GetItem", err)
		return
	}
	respondReadOK(c, entry)
}
