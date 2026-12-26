package api

import (
	"strconv"

	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/gin-gonic/gin"
)

func (s *Server) handleListAbilities(c *gin.Context) {
	filters := service.AbilityListFilters{
		Query:      c.Query("q"),
		Generation: queryInt(c, "generation"),
		Limit:      clampListLimit(queryInt(c, "limit")),
		Offset:     clampOffset(queryIntDefault(c, "offset", 0)),
	}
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
	pos, err := s.svc.GetAbilityPosition(c.Request.Context(), id, service.AbilityListFilters{
		Query:      c.Query("q"),
		Generation: queryInt(c, "generation"),
	})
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
	limit := clampListLimit(queryInt(c, "limit"))
	offset := clampOffset(queryIntDefault(c, "offset", 0))
	res, err := s.svc.GetPokemonByAbility(c.Request.Context(), id, service.PaginationParams{Limit: limit, Offset: offset})
	if err != nil {
		respondInternalError(c, "GetPokemonByAbility", err)
		return
	}
	respondPaginated(c, res, offset, limit)
}
