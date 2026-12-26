package api

import (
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
		Limit:      clampListLimit(queryInt(c, "limit")),
		Offset:     clampOffset(queryIntDefault(c, "offset", 0)),
	}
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
	pos, err := s.svc.GetMovePosition(c.Request.Context(), id, service.MoveListFilters{
		Query:      c.Query("q"),
		Type:       c.Query("type"),
		Category:   c.Query("category"),
		Generation: queryInt(c, "generation"),
	})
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
	limit := clampListLimit(queryInt(c, "limit"))
	offset := clampOffset(queryIntDefault(c, "offset", 0))
	res, err := s.svc.GetPokemonByMove(c.Request.Context(), id, service.PaginationParams{Limit: limit, Offset: offset})
	if err != nil {
		respondInternalError(c, "GetPokemonByMove", err)
		return
	}
	respondPaginated(c, res, offset, limit)
}
