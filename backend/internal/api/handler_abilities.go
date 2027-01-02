package api

import (
	"strconv"

	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/gin-gonic/gin"
)

func parseAbilityFilterQuery(c *gin.Context) (service.AbilityListFilters, bool) {
	query, errMsg := parseOptionalTextQuery(c, "q", "搜索关键词", maxQueryTextRunes)
	if errMsg != "" {
		respondFail(c, CodeInvalidParam, errMsg)
		return service.AbilityListFilters{}, false
	}
	gen, errMsg := parseOptionalGenerationQuery(c, "generation")
	if errMsg != "" {
		respondFail(c, CodeInvalidParam, errMsg)
		return service.AbilityListFilters{}, false
	}
	return service.AbilityListFilters{
		Query:      query,
		Generation: gen,
	}, true
}

func (s *Server) handleListAbilities(c *gin.Context) {
	filters, ok := parseAbilityFilterQuery(c)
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

	res, err := s.svc.ListAbilities(c.Request.Context(), filters)
	if err != nil {
		respondInternalError(c, "ListAbilities", err)
		return
	}
	respondPaginated(c, res, filters.Offset, filters.Limit)
}

func (s *Server) handleAbilityPosition(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		respondFail(c, CodeInvalidParam, "无效的特性 ID")
		return
	}
	filters, ok := parseAbilityFilterQuery(c)
	if !ok {
		return
	}
	pos, err := s.svc.GetAbilityPosition(c.Request.Context(), id, filters)
	if err != nil {
		respondInternalError(c, "GetAbilityPosition", err)
		return
	}
	if pos == nil {
		respondReadOK(c, nil)
		return
	}
	respondReadOK(c, gin.H{"position": *pos})
}

func (s *Server) handleGetAbility(c *gin.Context) {
	entry, err := s.svc.GetAbility(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondInternalError(c, "GetAbility", err)
		return
	}
	respondReadOK(c, entry)
}

func (s *Server) handlePokemonByAbility(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		respondFail(c, CodeInvalidParam, "无效的特性 ID")
		return
	}
	limit, offset, errMsg := parseDefaultListPagination(c)
	if errMsg != "" {
		respondFail(c, CodeInvalidParam, errMsg)
		return
	}
	res, err := s.svc.GetPokemonByAbility(c.Request.Context(), id, service.PaginationParams{Limit: limit, Offset: offset})
	if err != nil {
		respondInternalError(c, "GetPokemonByAbility", err)
		return
	}
	respondPaginated(c, res, offset, limit)
}
