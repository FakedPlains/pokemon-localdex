package api

import (
	"strconv"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/gin-gonic/gin"
)

type pokemonListQuery struct {
	Q          string `form:"q"`
	Type       string `form:"type"`
	Generation *int   `form:"generation"`
	SeasonID   string `form:"seasonId"`
	Format     string `form:"format"`
	Sort       string `form:"sort"`
	Order      string `form:"order"`
	View       string `form:"view"`
	Limit      *int   `form:"limit"`
	Offset     int    `form:"offset"`
}

func (q pokemonListQuery) toFilters() (service.PokemonListFilters, string) {
	var seasonID *int
	useLatestSeason := false
	if rawSeason := strings.TrimSpace(q.SeasonID); rawSeason != "" {
		if strings.EqualFold(rawSeason, "latest") {
			useLatestSeason = true
		} else {
			n, err := strconv.Atoi(rawSeason)
			if err != nil || n <= 0 {
				return service.PokemonListFilters{}, "seasonId 须为正整数或 latest"
			}
			seasonID = &n
		}
	}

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
		if q.Order == "desc" {
			sortOrder = "desc"
		} else {
			sortOrder = "asc"
		}
	case "speed", "spe":
		sortKey = "speed"
		if q.Order == "asc" {
			sortOrder = "asc"
		} else {
			sortOrder = "desc"
		}
	case "", "dex", "id":
		sortKey = "dex"
		if q.Order == "desc" {
			sortOrder = "desc"
		} else {
			sortOrder = "asc"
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
		ChampionsSeasonID: seasonID,
		UseLatestSeason:   useLatestSeason,
		BattleFormat:      battleFormat,
		Sort:              sortKey,
		Order:             sortOrder,
		View:              view,
		Limit:             clampListLimit(q.Limit),
		Offset:            clampOffset(q.Offset),
	}, ""
}

func parsePokemonListQuery(c *gin.Context) (service.PokemonListFilters, bool) {
	var q pokemonListQuery
	_ = c.ShouldBindQuery(&q)
	filters, errMsg := q.toFilters()
	if errMsg != "" {
		respondFail(c, CodeInvalidParam, errMsg)
		return service.PokemonListFilters{}, false
	}
	return filters, true
}

func (s *Server) handleListPokemon(c *gin.Context) {
	filters, ok := parsePokemonListQuery(c)
	if !ok {
		return
	}
	res, err := s.svc.ListPokemon(c.Request.Context(), filters)
	if err != nil {
		respondInternalError(c, "ListPokemon", err)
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
		respondFail(c, CodeNotFound, "接口不存在")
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
	respondFail(c, CodeNotFound, "接口不存在")
}

func (s *Server) handleListPokemonCards(c *gin.Context) {
	filters, ok := parsePokemonListQuery(c)
	if !ok {
		return
	}
	filters.View = "card"
	res, err := s.svc.ListPokemon(c.Request.Context(), filters)
	if err != nil {
		respondInternalError(c, "ListPokemonCards", err)
		return
	}
	respondPaginated(c, res, filters.Offset, filters.Limit)
}

func (s *Server) handleListPokemonTable(c *gin.Context) {
	filters, ok := parsePokemonListQuery(c)
	if !ok {
		return
	}
	filters.View = "table"
	res, err := s.svc.ListPokemon(c.Request.Context(), filters)
	if err != nil {
		respondInternalError(c, "ListPokemonTable", err)
		return
	}
	respondPaginated(c, res, filters.Offset, filters.Limit)
}

func (s *Server) handlePokemonCardPosition(c *gin.Context, idStr string) {
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		respondFail(c, CodeInvalidParam, "无效的宝可梦 ID")
		return
	}
	filters, ok := parsePokemonListQuery(c)
	if !ok {
		return
	}
	formID := queryInt(c, "formId")
	pos, err := s.svc.GetPokemonCardPosition(c.Request.Context(), id, filters, formID)
	if err != nil {
		respondInternalError(c, "GetPokemonCardPosition", err)
		return
	}
	if pos == nil {
		respondReadOK(c, nil)
		return
	}
	respondReadOK(c, gin.H{"position": *pos})
}

func (s *Server) handleGetPokemon(c *gin.Context) {
	seasonID := queryInt(c, "seasonId")
	entry, err := s.svc.GetPokemon(c.Request.Context(), c.Param("id"), seasonID)
	if err != nil {
		respondInternalError(c, "GetPokemon", err)
		return
	}
	respondReadOK(c, entry)
}

func (s *Server) handleGetPokemonSummary(c *gin.Context) {
	seasonID := queryInt(c, "seasonId")
	entry, err := s.svc.GetPokemonSummary(c.Request.Context(), c.Param("id"), seasonID)
	if err != nil {
		respondInternalError(c, "GetPokemonSummary", err)
		return
	}
	respondReadOK(c, entry)
}

func (s *Server) handleGetPokemonEvolution(c *gin.Context) {
	ident, err := s.svc.GetPokemonIdentity(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondInternalError(c, "GetPokemonIdentity", err)
		return
	}
	if ident == nil {
		respondReadOK(c, nil)
		return
	}
	evo, err := s.svc.GetPokemonEvolution(c.Request.Context(), ident.ID)
	if err != nil {
		respondInternalError(c, "GetPokemonEvolution", err)
		return
	}
	if evo == nil {
		evo = make([]service.EvolutionStep, 0)
	}
	respondReadOK(c, gin.H{"list": evo, "pokemonId": ident.ID})
}

func (s *Server) handleGetPokemonLearnset(c *gin.Context) {
	ident, err := s.svc.GetPokemonIdentity(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondInternalError(c, "GetPokemonIdentity", err)
		return
	}
	if ident == nil {
		respondReadOK(c, nil)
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
	limit := clampListLimit(queryInt(c, "limit"))
	offset := clampOffset(queryIntDefault(c, "offset", 0))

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
		respondInternalError(c, "GetPokemonLearnset", err)
		return
	}

	moves := res.Moves
	if moves == nil {
		moves = make([]service.LearnsetRecord, 0)
	}
	payload := gin.H{
		"list":                moves,
		"pokemonId":           ident.ID,
		"generation":          gen,
		"formId":              res.FormID,
		"effectiveFormId":     res.EffectiveFormID,
		"usesDefaultLearnset": res.UsesDefaultLearnset,
	}
	if res.GameVersionCode != nil {
		payload["gameVersionCode"] = *res.GameVersionCode
	}
	if res.MethodCounts != nil {
		payload["methodCounts"] = res.MethodCounts
	}
	if limit != nil {
		hm := false
		if res.HasMore != nil {
			hm = *res.HasMore
		}
		payload["hasMore"] = hm
		payload["offset"] = offset
		payload["limit"] = *limit
	}
	respondReadOK(c, payload)
}

func (s *Server) handleGetLearnsetMeta(c *gin.Context) {
	ident, err := s.svc.GetPokemonIdentity(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondInternalError(c, "GetPokemonIdentity", err)
		return
	}
	if ident == nil {
		respondReadOK(c, nil)
		return
	}
	meta, err := s.svc.GetLearnsetMeta(c.Request.Context(), ident.ID)
	if err != nil {
		respondInternalError(c, "GetLearnsetMeta", err)
		return
	}
	respondReadOK(c, gin.H{
		"pokemonId":     ident.ID,
		"generations":   meta.Generations,
		"forms":         meta.Forms,
		"versionsByGen": meta.VersionsByGen,
	})
}

func (s *Server) handleGetPokemonUsage(c *gin.Context) {
	ident, err := s.svc.GetPokemonIdentity(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondInternalError(c, "GetPokemonIdentity", err)
		return
	}
	seasonID := queryInt(c, "seasonId")
	if seasonID == nil || *seasonID <= 0 {
		respondFail(c, CodeInvalidParam, "seasonId 参数必填且须为正整数")
		return
	}
	if ident == nil {
		respondReadOK(c, nil)
		return
	}
	formID := queryInt(c, "formId")
	format := c.DefaultQuery("format", "double")
	data, err := s.svc.GetPokemonUsage(c.Request.Context(), ident.ID, *seasonID, format, formID)
	if err != nil {
		respondInternalError(c, "GetPokemonUsage", err)
		return
	}
	respondReadOK(c, data)
}

func (s *Server) handleGetPokemonUsageHistory(c *gin.Context) {
	rawScope := strings.TrimSpace(c.Query("scope"))
	regCode := strings.TrimSpace(c.Query("regulationCode"))
	if len(regCode) > 32 {
		respondFail(c, CodeInvalidParam, "regulationCode 长度不能超过 32")
		return
	}

	var scope string
	switch rawScope {
	case "":
		if regCode != "" {
			scope = service.UsageHistoryScopeRegulation
		} else {
			scope = service.UsageHistoryScopeSeason
		}
	case service.UsageHistoryScopeSeason, service.UsageHistoryScopeRegulation, service.UsageHistoryScopeAll:
		scope = rawScope
	default:
		respondFail(c, CodeInvalidParam, "scope 仅支持 season、regulation 或 all")
		return
	}

	format := strings.TrimSpace(c.DefaultQuery("format", "double"))
	if format != "double" && format != "single" {
		respondFail(c, CodeInvalidParam, "format 仅支持 double 或 single")
		return
	}

	var seasonID *int
	if rawSeasonID := strings.TrimSpace(c.Query("seasonId")); rawSeasonID != "" {
		n, err := strconv.Atoi(rawSeasonID)
		if err != nil || n <= 0 {
			respondFail(c, CodeInvalidParam, "seasonId 须为正整数")
			return
		}
		seasonID = &n
	}

	var formID *int
	if rawFormID := strings.TrimSpace(c.Query("formId")); rawFormID != "" {
		n, err := strconv.Atoi(rawFormID)
		if err != nil || n <= 0 {
			respondFail(c, CodeInvalidParam, "formId 须为正整数")
			return
		}
		formID = &n
	}

	days := 0
	if rawDays := strings.TrimSpace(c.Query("days")); rawDays != "" {
		n, err := strconv.Atoi(rawDays)
		if err != nil || n <= 0 {
			respondFail(c, CodeInvalidParam, "days 须为正整数")
			return
		}
		days = n
	}

	if scope == service.UsageHistoryScopeSeason && seasonID == nil {
		respondFail(c, CodeInvalidParam, "seasonId 参数必填且须为正整数")
		return
	}
	if scope == service.UsageHistoryScopeRegulation && regCode == "" && seasonID == nil {
		respondFail(c, CodeInvalidParam, "按规则查询时需提供 regulationCode 或 seasonId")
		return
	}

	ident, err := s.svc.GetPokemonIdentity(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondInternalError(c, "GetPokemonIdentity", err)
		return
	}
	if ident == nil {
		respondReadOK(c, nil)
		return
	}

	data, err := s.svc.GetPokemonUsageRankHistoryByQuery(c.Request.Context(), ident.ID, service.UsageRankHistoryQuery{
		Scope:          scope,
		SeasonID:       seasonID,
		RegulationCode: regCode,
		Format:         format,
		FormID:         formID,
		Days:           days,
	})
	if err != nil {
		respondInternalError(c, "GetPokemonUsageRankHistoryByQuery", err)
		return
	}
	respondReadOK(c, data)
}
