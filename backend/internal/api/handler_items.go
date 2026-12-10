package api

import (
	"net/http"
	"strconv"

	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/gin-gonic/gin"
)

func (s *Server) handleListItems(c *gin.Context) {
	filters := service.ItemListFilters{
		Query:    c.Query("q"),
		Category: c.Query("category"),
		Limit:    queryInt(c, "limit"),
		Offset:   queryIntDefault(c, "offset", 0),
	}
	res, err := s.svc.ListItems(c.Request.Context(), filters)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	respondPaginated(c, res, filters.Offset, filters.Limit)
}

func (s *Server) handleItemPosition(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		respondError(c, http.StatusBadRequest, "Invalid item ID")
		return
	}
	pos, err := s.svc.GetItemPosition(c.Request.Context(), id, service.ItemListFilters{
		Query:    c.Query("q"),
		Category: c.Query("category"),
	})
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	if pos == nil {
		respondError(c, http.StatusNotFound, "Item not found in current list")
		return
	}
	respondReadJSON(c, gin.H{"data": gin.H{"position": *pos}})
}

func (s *Server) handleGetItem(c *gin.Context) {
	entry, err := s.svc.GetItem(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	if entry == nil {
		respondError(c, http.StatusNotFound, "Item not found")
		return
	}
	respondReadJSON(c, gin.H{"data": entry})
}
