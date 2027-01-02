package api

import (
	"strconv"

	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/gin-gonic/gin"
)

func parseItemFilterQuery(c *gin.Context) (service.ItemListFilters, bool) {
	query, errMsg := parseOptionalTextQuery(c, "q", "搜索关键词", maxQueryTextRunes)
	if errMsg != "" {
		respondFail(c, CodeInvalidParam, errMsg)
		return service.ItemListFilters{}, false
	}
	category, errMsg := parseOptionalTextQuery(c, "category", "category", maxCategoryTextRunes)
	if errMsg != "" {
		respondFail(c, CodeInvalidParam, errMsg)
		return service.ItemListFilters{}, false
	}
	return service.ItemListFilters{
		Query:    query,
		Category: category,
	}, true
}

func (s *Server) handleListItems(c *gin.Context) {
	filters, ok := parseItemFilterQuery(c)
	if !ok {
		return
	}
	limit, offset, errMsg := parseDefaultListPagination(c)
	if errMsg != "" {
		respondFail(c, CodeInvalidParam, errMsg)
		return
	}
	filters.Limit = limit
	filters.Offset = offset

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
	filters, ok := parseItemFilterQuery(c)
	if !ok {
		return
	}
	pos, err := s.svc.GetItemPosition(c.Request.Context(), id, filters)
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
