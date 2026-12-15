package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/gin-gonic/gin"
)

type pokemonListQuery struct {
	Q          string `form:"q"`
	Type       string `form:"type"`
	Generation *int   `form:"generation"`
	SeasonID   *int   `form:"seasonId"`
	Format     string `form:"format"`
	Sort       string `form:"sort"`
	Order      string `form:"order"`
	View       string `form:"view"`
	Limit      *int   `form:"limit"`
	Offset     int    `form:"offset"`
}

func (q pokemonListQuery) toFilters() service.PokemonListFilters {
	var types []string
	if q.Type != "" {
		if strings.Contains(q.Type, ",") {
			for _, part := range strings.Split(q.Type, ",") {
				if p := strings.TrimSpace(part); p != "" {
					types = append(types, p)
				}
			}
		} else {
			types = []string{q.Type}
		}
	}

	var battleFormat string
	if q.Format == "single" || q.Format == "double" {
		battleFormat = q.Format
	}

	var sortKey, sortOrder string
	switch q.Sort {
	case "usage":
		sortKey = "usage"
	case "speed", "spe":
		sortKey = "speed"
		if q.Order == "asc" {
			sortOrder = "asc"
		} else {
			sortOrder = "desc"
		}
	}

	view := "card"
	if q.View == "table" {
		view = "table"
	}

	return service.PokemonListFilters{
		Query:             q.Q,
		Types:             types,
		Generation:        q.Generation,
		ChampionsSeasonID: q.SeasonID,
		BattleFormat:      battleFormat,
		Sort:              sortKey,
		Order:             sortOrder,
		View:              view,
		Limit:             q.Limit,
		Offset:            q.Offset,
	}
}

func parsePokemonListQuery(c *gin.Context) service.PokemonListFilters {
	var q pokemonListQuery
	_ = c.ShouldBindQuery(&q)
	return q.toFilters()
}

func (s *Server) handleListPokemon(c *gin.Context) {
	filters := parsePokemonListQuery(c)
	res, err := s.svc.ListPokemon(c.Request.Context(), filters)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	respondPaginated(c, res, filters.Offset, filters.Limit)
}

func (s *Server) handlePokemonDispatch(c *gin.Context) {
	switch c.Param("id") {
	case "cards":
		s.handleListPokemonCards(c)
	case "table":
		s.handleListPokemonTable(c)
	default:
		s.handleGetPokemon(c)
	}
}

func (s *Server) handlePokemonActionDispatch(c *gin.Context) {
	switch c.Param("action") {
	case "summary":
		s.handleGetPokemonSummary(c)
	case "evolution":
		s.handleGetPokemonEvolution(c)
	case "learnset":
		s.handleGetPokemonLearnset(c)
	case "usage":
		s.handleGetPokemonUsage(c)
	default:
		respondError(c, http.StatusNotFound, "Not Found")
	}
}

func (s *Server) handlePokemonTailDispatch(c *gin.Context) {
	idParam := c.Param("id")
	action := c.Param("action")
	tail := c.Param("tail")

	if idParam == "cards" && tail == "position" {
		s.handlePokemonCardPosition(c, action)
		return
	}
	if action == "learnset" && tail == "meta" {
		s.handleGetLearnsetMeta(c)
		return
	}
	if action == "usage" && tail == "history" {
		s.handleGetPokemonUsageHistory(c)
		return
	}
	respondError(c, http.StatusNotFound, "Not Found")
}

func (s *Server) handleListPokemonCards(c *gin.Context) {
	filters := parsePokemonListQuery(c)
	filters.View = "card"
	res, err := s.svc.ListPokemon(c.Request.Context(), filters)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	respondPaginated(c, res, filters.Offset, filters.Limit)
}

func (s *Server) handleListPokemonTable(c *gin.Context) {
	filters := parsePokemonListQuery(c)
	filters.View = "table"
	res, err := s.svc.ListPokemon(c.Request.Context(), filters)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	respondPaginated(c, res, filters.Offset, filters.Limit)
}

func (s *Server) handlePokemonCardPosition(c *gin.Context, idStr string) {
	id, err := strconv.Atoi(idStr)
	if err != nil {
		respondError(c, http.StatusBadRequest, "Invalid pokemon ID")
		return
	}
	filters := parsePokemonListQuery(c)
	formID := queryInt(c, "formId")
	pos, err := s.svc.GetPokemonCardPosition(c.Request.Context(), id, filters, formID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	if pos == nil {
		respondError(c, http.StatusNotFound, "Pokemon not found in current list")
		return
	}
	respondReadJSON(c, gin.H{"data": gin.H{"position": *pos}})
}

func (s *Server) handleGetPokemon(c *gin.Context) {
	seasonID := queryInt(c, "seasonId")
	entry, err := s.svc.GetPokemon(c.Request.Context(), c.Param("id"), seasonID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	if entry == nil {
		respondError(c, http.StatusNotFound, "Pokemon not found")
		return
	}
	respondReadJSON(c, gin.H{"data": entry})
}

func (s *Server) handleGetPokemonSummary(c *gin.Context) {
	seasonID := queryInt(c, "seasonId")
	entry, err := s.svc.GetPokemonSummary(c.Request.Context(), c.Param("id"), seasonID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	if entry == nil {
		respondError(c, http.StatusNotFound, "Pokemon not found")
		return
	}
	respondReadJSON(c, gin.H{"data": entry})
}

func (s *Server) handleGetPokemonEvolution(c *gin.Context) {
	ident, err := s.svc.GetPokemonIdentity(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	if ident == nil {
		respondError(c, http.StatusNotFound, "Pokemon not found")
		return
	}
	evo, err := s.svc.GetPokemonEvolution(c.Request.Context(), ident.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	respondReadJSON(c, gin.H{"data": evo, "pokemonId": ident.ID})
}

func (s *Server) handleGetPokemonLearnset(c *gin.Context) {
	ident, err := s.svc.GetPokemonIdentity(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	if ident == nil {
		respondError(c, http.StatusNotFound, "Pokemon not found")
		return
	}

	gen := queryIntDefault(c, "generation", 9)
	formID := queryInt(c, "formId")
	var versionPtr *string
	if v, ok := c.GetQuery("version"); ok {
		versionPtr = &v
	}
	learnMethod := c.Query("method")
	search := c.Query("search")
	limit := queryInt(c, "limit")
	offset := queryIntDefault(c, "offset", 0)

	res, err := s.svc.GetPokemonLearnset(
		c.Request.Context(),
		ident.ID,
		gen,
		service.LearnsetQueryOptions{FormID: formID, GameVersionCode: versionPtr},
		service.PaginationParams{Limit: limit, Offset: offset},
		learnMethod,
		search,
	)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}

	body := gin.H{
		"data":                res.Moves,
		"pokemonId":           ident.ID,
		"generation":          gen,
		"formId":              res.FormID,
		"effectiveFormId":     res.EffectiveFormID,
		"usesDefaultLearnset": res.UsesDefaultLearnset,
	}
	if res.GameVersionCode != nil {
		body["gameVersionCode"] = *res.GameVersionCode
	}
	if res.MethodCounts != nil {
		body["methodCounts"] = res.MethodCounts
	}
	if limit != nil {
		hm := false
		if res.HasMore != nil {
			hm = *res.HasMore
		}
		body["hasMore"] = hm
		body["offset"] = offset
		body["limit"] = *limit
	}
	respondReadJSON(c, body)
}

func (s *Server) handleGetLearnsetMeta(c *gin.Context) {
	ident, err := s.svc.GetPokemonIdentity(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	if ident == nil {
		respondError(c, http.StatusNotFound, "Pokemon not found")
		return
	}
	meta, err := s.svc.GetLearnsetMeta(c.Request.Context(), ident.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	respondReadJSON(c, gin.H{"data": meta, "pokemonId": ident.ID})
}

func (s *Server) handleGetPokemonUsage(c *gin.Context) {
	ident, err := s.svc.GetPokemonIdentity(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	if ident == nil {
		respondError(c, http.StatusNotFound, "Pokemon not found")
		return
	}
	seasonID := queryInt(c, "seasonId")
	if seasonID == nil || *seasonID == 0 {
		respondError(c, http.StatusBadRequest, "seasonId is required")
		return
	}
	formID := queryInt(c, "formId")
	format := c.DefaultQuery("format", "double")
	data, err := s.svc.GetPokemonUsage(c.Request.Context(), ident.ID, *seasonID, format, formID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	if data == nil {
		respondError(c, http.StatusNotFound, "No usage data found")
		return
	}
	respondReadJSON(c, gin.H{"data": data})
}

func (s *Server) handleGetPokemonUsageHistory(c *gin.Context) {
	ident, err := s.svc.GetPokemonIdentity(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	if ident == nil {
		respondError(c, http.StatusNotFound, "Pokemon not found")
		return
	}
	seasonID := queryInt(c, "seasonId")
	if seasonID == nil || *seasonID == 0 {
		respondError(c, http.StatusBadRequest, "seasonId is required")
		return
	}
	formID := queryInt(c, "formId")
	format := c.DefaultQuery("format", "double")
	days := queryIntDefault(c, "days", 30)
	data, err := s.svc.GetPokemonUsageRankHistory(c.Request.Context(), ident.ID, *seasonID, format, formID, days)
	if err != nil {
		respondError(c, http.StatusInternalServerError, err.Error())
		return
	}
	if data == nil {
		respondError(c, http.StatusNotFound, "No usage data found")
		return
	}
	respondReadJSON(c, gin.H{"data": data})
}
