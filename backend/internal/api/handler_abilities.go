package api

import (
	"net/http"
	"strconv"

	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/gin-gonic/gin"
)

func (s *Server) handleListAbilities(c *gin.Context) {
	filters := service.AbilityListFilters{
		Query:      c.Query("q"),
		Generation: queryInt(c, "generation"),
		Limit:      queryInt(c, "limit"),
		Offset:     queryIntDefault(c, "offset", 0),
	}
	res, err := s.svc.ListAbilities(c.Request.Context(), filters)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	respondPaginated(c, res, filters.Offset, filters.Limit)
}

func (s *Server) handleAbilityPosition(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		respondError(c, http.StatusBadRequest, "Invalid ability ID")
		return
	}
	pos, err := s.svc.GetAbilityPosition(c.Request.Context(), id, service.AbilityListFilters{
		Query:      c.Query("q"),
		Generation: queryInt(c, "generation"),
	})
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	if pos == nil {
		respondError(c, http.StatusNotFound, "Ability not found in current list")
		return
	}
	respondReadJSON(c, gin.H{"data": gin.H{"position": *pos}})
}

func (s *Server) handleGetAbility(c *gin.Context) {
	entry, err := s.svc.GetAbility(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	if entry == nil {
		respondError(c, http.StatusNotFound, "Ability not found")
		return
	}
	respondReadJSON(c, gin.H{"data": entry})
}

func (s *Server) handlePokemonByAbility(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		respondReadJSON(c, gin.H{"data": []any{}})
		return
	}
	limit := queryInt(c, "limit")
	offset := queryIntDefault(c, "offset", 0)
	res, err := s.svc.GetPokemonByAbility(c.Request.Context(), id, service.PaginationParams{Limit: limit, Offset: offset})
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	respondPaginated(c, res, offset, limit)
}
