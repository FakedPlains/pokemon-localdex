package api

import (
	"strconv"

	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/gin-gonic/gin"
)

func parseMoveFilterQuery(c *gin.Context) (service.MoveListFilters, bool) {
	query, errMsg := parseOptionalTextQuery(c, "q", "搜索关键词", maxQueryTextRunes)
	if errMsg != "" {
		respondFail(c, CodeInvalidParam, errMsg)
		return service.MoveListFilters{}, false
	}
	typeName, errMsg := parseOptionalTypeQuery(c, "type")
	if errMsg != "" {
		respondFail(c, CodeInvalidParam, errMsg)
		return service.MoveListFilters{}, false
	}
	category, errMsg := parseOptionalMoveCategoryQuery(c, "category")
	if errMsg != "" {
		respondFail(c, CodeInvalidParam, errMsg)
		return service.MoveListFilters{}, false
	}
	gen, errMsg := parseOptionalGenerationQuery(c, "generation")
	if errMsg != "" {
		respondFail(c, CodeInvalidParam, errMsg)
		return service.MoveListFilters{}, false
	}
	return service.MoveListFilters{
		Query:      query,
		Type:       typeName,
		Category:   category,
		Generation: gen,
	}, true
}

func (s *Server) handleListMoves(c *gin.Context) {
	filters, ok := parseMoveFilterQuery(c)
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

	res, err := s.svc.ListMoves(c.Request.Context(), filters)
	if err != nil {
		respondInternalError(c, "ListMoves", err)
		return
	}
	respondPaginated(c, res, filters.Offset, filters.Limit)
}

func (s *Server) handleMovePosition(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		respondFail(c, CodeInvalidParam, "无效的招式 ID")
		return
	}
	filters, ok := parseMoveFilterQuery(c)
	if !ok {
		return
	}
	pos, err := s.svc.GetMovePosition(c.Request.Context(), id, filters)
	if err != nil {
		respondInternalError(c, "GetMovePosition", err)
		return
	}
	if pos == nil {
		respondReadOK(c, nil)
		return
	}
	respondReadOK(c, gin.H{"position": *pos})
}

func (s *Server) handleGetMove(c *gin.Context) {
	entry, err := s.svc.GetMove(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondInternalError(c, "GetMove", err)
		return
	}
	respondReadOK(c, entry)
}

func (s *Server) handlePokemonByMove(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		respondFail(c, CodeInvalidParam, "无效的招式 ID")
		return
	}
	limit, offset, errMsg := parseDefaultListPagination(c)
	if errMsg != "" {
		respondFail(c, CodeInvalidParam, errMsg)
		return
	}
	res, err := s.svc.GetPokemonByMove(c.Request.Context(), id, service.PaginationParams{Limit: limit, Offset: offset})
	if err != nil {
		respondInternalError(c, "GetPokemonByMove", err)
		return
	}
	respondPaginated(c, res, offset, limit)
}
