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
	queryText := strings.TrimSpace(q.Q)
	if len([]rune(queryText)) > 100 {
		return service.PokemonListFilters{}, "搜索关键词不能超过 100 个字符"
	}

	if q.Generation != nil && (*q.Generation <= 0 || (*q.Generation > 20 && *q.Generation != 99)) {
		return service.PokemonListFilters{}, "generation 须为有效世代编号"
	}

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
	if rawType := strings.TrimSpace(q.Type); rawType != "" {
		if strings.Contains(rawType, ",") {
			for _, part := range strings.Split(rawType, ",") {
				if p := strings.TrimSpace(part); p != "" {
					if _, ok := validPokemonTypeNames[p]; !ok {
						return service.PokemonListFilters{}, "type 须为有效的中文属性名"
					}
					types = append(types, p)
				}
			}
		} else {
			if _, ok := validPokemonTypeNames[rawType]; !ok {
				return service.PokemonListFilters{}, "type 须为有效的中文属性名"
			}
			types = []string{rawType}
		}
	}

	battleFormat := strings.TrimSpace(q.Format)
	if battleFormat != "" && battleFormat != "single" && battleFormat != "double" {
		return service.PokemonListFilters{}, "format 仅支持 single 或 double"
	}

	rawOrder := strings.TrimSpace(q.Order)
	if rawOrder != "" && rawOrder != "asc" && rawOrder != "desc" {
		return service.PokemonListFilters{}, "order 仅支持 asc 或 desc"
	}

	var sortKey, sortOrder string
	switch strings.TrimSpace(q.Sort) {
	case "usage":
		sortKey = "usage"
		if rawOrder == "desc" {
			sortOrder = "desc"
		} else {
			sortOrder = "asc"
		}
	case "speed", "spe":
		sortKey = "speed"
		if rawOrder == "asc" {
			sortOrder = "asc"
		} else {
			sortOrder = "desc"
		}
	case "", "dex", "id":
		sortKey = "dex"
		if rawOrder == "desc" {
			sortOrder = "desc"
		} else {
			sortOrder = "asc"
		}
	default:
		return service.PokemonListFilters{}, "sort 仅支持 dex、usage 或 speed"
	}

	view := strings.TrimSpace(q.View)
	switch view {
	case "", "card":
		view = "card"
	case "table":
		view = "table"
	default:
		return service.PokemonListFilters{}, "view 仅支持 card 或 table"
	}

	return service.PokemonListFilters{
		Query:             queryText,
		Types:             types,
		Generation:        q.Generation,
		ChampionsSeasonID: seasonID,
		UseLatestSeason:   useLatestSeason,
		BattleFormat:      battleFormat,
		Sort:              sortKey,
		Order:             sortOrder,
		View:              view,
		Limit:             clampDefaultListLimit(q.Limit),
		Offset:            clampOffset(q.Offset),
	}, ""
}

// parsePokemonListQuery reads and validates every query field explicitly instead of
// calling Gin's ShouldBindQuery, which aborts on the first parse error and would silently
// drop later fields such as seasonId validation and limit clamping.
func parsePokemonListQuery(c *gin.Context) (service.PokemonListFilters, bool) {
	q := pokemonListQuery{
		Q:        c.Query("q"),
		Type:     c.Query("type"),
		SeasonID: c.Query("seasonId"),
		Format:   c.Query("format"),
		Sort:     c.Query("sort"),
		Order:    c.Query("order"),
		View:     c.Query("view"),
	}

	if rawGen := strings.TrimSpace(c.Query("generation")); rawGen != "" {
		n, err := strconv.Atoi(rawGen)
		if err != nil {
			respondFail(c, CodeInvalidParam, "generation 须为有效世代编号")
			return service.PokemonListFilters{}, false
		}
		q.Generation = &n
	}
	if rawLimit := strings.TrimSpace(c.Query("limit")); rawLimit != "" {
		n, err := strconv.Atoi(rawLimit)
		if err != nil {
			respondFail(c, CodeInvalidParam, "limit 须为整数")
			return service.PokemonListFilters{}, false
		}
		q.Limit = &n
	}
	if rawOffset := strings.TrimSpace(c.Query("offset")); rawOffset != "" {
		n, err := strconv.Atoi(rawOffset)
		if err != nil {
			respondFail(c, CodeInvalidParam, "offset 须为整数")
			return service.PokemonListFilters{}, false
		}
		q.Offset = n
	}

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
	formID, errMsg := parseOptionalPosIntQuery(c, "formId", "formId")
	if errMsg != "" {
		respondFail(c, CodeInvalidParam, errMsg)
		return
	}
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
	seasonID, errMsg := parseOptionalPosIntQuery(c, "seasonId", "seasonId")
	if errMsg != "" {
		respondFail(c, CodeInvalidParam, errMsg)
		return
	}
	entry, err := s.svc.GetPokemon(c.Request.Context(), c.Param("id"), seasonID)
	if err != nil {
		respondInternalError(c, "GetPokemon", err)
		return
	}
	respondReadOK(c, entry)
}

func (s *Server) handleGetPokemonSummary(c *gin.Context) {
	seasonID, errMsg := parseOptionalPosIntQuery(c, "seasonId", "seasonId")
	if errMsg != "" {
		respondFail(c, CodeInvalidParam, errMsg)
		return
	}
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
	genPtr, errMsg := parseOptionalGenerationQuery(c, "generation")
	if errMsg != "" {
		respondFail(c, CodeInvalidParam, errMsg)
		return
	}
	gen := 9
	if genPtr != nil {
		gen = *genPtr
	}

	formID, errMsg := parseOptionalPosIntQuery(c, "formId", "formId")
	if errMsg != "" {
		respondFail(c, CodeInvalidParam, errMsg)
		return
	}

	var versionPtr *string
	if v, ok := c.GetQuery("version"); ok {
		trimmed := strings.TrimSpace(v)
		if len(trimmed) > 32 {
			respondFail(c, CodeInvalidParam, "version 长度不能超过 32")
			return
		}
		versionPtr = &trimmed
	}

	learnMethod, errMsg := parseOptionalLearnMethodQuery(c, "method")
	if errMsg != "" {
		respondFail(c, CodeInvalidParam, errMsg)
		return
	}

	search, errMsg := parseOptionalTextQuery(c, "search", "搜索关键词", maxQueryTextRunes)
	if errMsg != "" {
		respondFail(c, CodeInvalidParam, errMsg)
		return
	}

	rawLimit, errMsg := parseOptionalIntQuery(c, "limit", "limit")
	if errMsg != "" {
		respondFail(c, CodeInvalidParam, errMsg)
		return
	}
	rawOffset, errMsg := parseOptionalIntQuery(c, "offset", "offset")
	if errMsg != "" {
		respondFail(c, CodeInvalidParam, errMsg)
		return
	}
	// Preserve omitted limit = full single-species single-generation learnset (typically 50..150 rows)
	// because Web learnset panels load the full per-gen movepool in one request.
	limit := clampLearnsetLimit(rawLimit)
	offset := 0
	if rawOffset != nil {
		offset = clampOffset(*rawOffset)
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
	seasonID, errMsg := parseOptionalPosIntQuery(c, "seasonId", "seasonId")
	if errMsg != "" || seasonID == nil {
		respondFail(c, CodeInvalidParam, "seasonId 参数必填且须为正整数")
		return
	}
	formID, errMsg := parseOptionalPosIntQuery(c, "formId", "formId")
	if errMsg != "" {
		respondFail(c, CodeInvalidParam, errMsg)
		return
	}
	format, errMsg := parseBattleFormatQuery(c, "format", "double")
	if errMsg != "" {
		respondFail(c, CodeInvalidParam, errMsg)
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
		maxDays := service.MaxMultiSeasonHistoryDays
		if scope == service.UsageHistoryScopeSeason {
			maxDays = service.MaxSingleSeasonHistoryDays
		}
		if n > maxDays {
			respondFail(c, CodeInvalidParam, "days 超过允许的最大天数上限")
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
