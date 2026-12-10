package api

import (
	"net/http"
	"strconv"

	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/gin-gonic/gin"
)

func (s *Server) handleListMoves(c *gin.Context) {
	filters := service.MoveListFilters{
		Query:      c.Query("q"),
		Type:       c.Query("type"),
		Category:   c.Query("category"),
		Generation: queryInt(c, "generation"),
		Limit:      queryInt(c, "limit"),
		Offset:     queryIntDefault(c, "offset", 0),
	}
	res, err := s.svc.ListMoves(c.Request.Context(), filters)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	respondPaginated(c, res, filters.Offset, filters.Limit)
}

func (s *Server) handleMovePosition(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		respondError(c, http.StatusBadRequest, "Invalid move ID")
		return
	}
	pos, err := s.svc.GetMovePosition(c.Request.Context(), id, service.MoveListFilters{
		Query:      c.Query("q"),
		Type:       c.Query("type"),
		Category:   c.Query("category"),
		Generation: queryInt(c, "generation"),
	})
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	if pos == nil {
		respondError(c, http.StatusNotFound, "Move not found in current list")
		return
	}
	respondReadJSON(c, gin.H{"data": gin.H{"position": *pos}})
}

func (s *Server) handleGetMove(c *gin.Context) {
	entry, err := s.svc.GetMove(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	if entry == nil {
		respondError(c, http.StatusNotFound, "Move not found")
		return
	}
	respondReadJSON(c, gin.H{"data": entry})
}

func (s *Server) handlePokemonByMove(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		respondReadJSON(c, gin.H{"data": []any{}})
		return
	}
	limit := queryInt(c, "limit")
	offset := queryIntDefault(c, "offset", 0)
	res, err := s.svc.GetPokemonByMove(c.Request.Context(), id, service.PaginationParams{Limit: limit, Offset: offset})
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	respondPaginated(c, res, offset, limit)
}
