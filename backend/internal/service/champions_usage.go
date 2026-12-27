package service

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
)

const (
	UsageHistoryScopeSeason     = "season"
	UsageHistoryScopeRegulation = "regulation"
	UsageHistoryScopeAll        = "all"

	DefaultSingleSeasonHistoryDays = 30
	MaxSingleSeasonHistoryDays     = 365
	DefaultMultiSeasonHistoryDays  = 365
	MaxMultiSeasonHistoryDays      = 1095
)

// ── Champions Usage DTOs ──

type PokemonUsageAbility struct {
	ID     *int    `json:"id"`
	NameZh string  `json:"nameZh"`
	Rank   int     `json:"rank"`
	Usage  float64 `json:"usage"`
}

type PokemonUsageItem struct {
	ID       *int    `json:"id"`
	NameZh   string  `json:"nameZh"`
	Rank     int     `json:"rank"`
	Usage    float64 `json:"usage"`
	ImageURL string  `json:"imageUrl,omitempty"`
}

type PokemonUsageNature struct {
	NatureID int     `json:"natureId"`
	NameZh   string  `json:"nameZh"`
	Rank     int     `json:"rank"`
	Usage    float64 `json:"usage"`
	Plus     string  `json:"plus,omitempty"`
	Minus    string  `json:"minus,omitempty"`
}

type PokemonUsageMove struct {
	ID       *int    `json:"id"`
	NameZh   string  `json:"nameZh"`
	Type     string  `json:"type,omitempty"`
	Category string  `json:"category,omitempty"`
	Rank     int     `json:"rank"`
	Usage    float64 `json:"usage"`
}

type PokemonUsageSpread struct {
	Rank  int     `json:"rank"`
	Usage float64 `json:"usage"`
	HP    int     `json:"hp"`
	Atk   int     `json:"atk"`
	Def   int     `json:"def"`
	SpA   int     `json:"spa"`
	SpD   int     `json:"spd"`
	Spe   int     `json:"spe"`
}

type PokemonUsageTeammate struct {
	PokemonID *int   `json:"pokemonId"`
	FormID    *int   `json:"formId"`
	NameZh    string `json:"nameZh"`
	Rank      int    `json:"rank"`
	IconURL   string `json:"iconUrl,omitempty"`
}

type PokemonUsageRankHistoryPoint struct {
	Date           string `json:"date"`
	Rank           int    `json:"rank"`
	SeasonID       int    `json:"seasonId,omitempty"`
	SeasonCode     string `json:"seasonCode,omitempty"`
	RegulationCode string `json:"regulationCode,omitempty"`
}

type PokemonUsageRankSeasonSegment struct {
	SeasonID       int    `json:"seasonId"`
	SeasonCode     string `json:"seasonCode"`
	RegulationCode string `json:"regulationCode"`
	StartDate      string `json:"startDate,omitempty"`
	EndDate        string `json:"endDate,omitempty"`
	PointCount     int    `json:"pointCount"`
	LatestRank     int    `json:"latestRank"`
	BestRank       int    `json:"bestRank"`
	WorstRank      int    `json:"worstRank"`
}

type PokemonUsageRankHistoryData struct {
	Scope          string                          `json:"scope"`
	CurrentRank    int                             `json:"currentRank"`
	PreviousRank   *int                            `json:"previousRank,omitempty"`
	RankChange     *int                            `json:"rankChange,omitempty"`
	SeasonID       int                             `json:"seasonId,omitempty"`
	SeasonCode     string                          `json:"seasonCode,omitempty"`
	RegulationCode string                          `json:"regulationCode,omitempty"`
	Format         string                          `json:"format"`
	UpdatedAt      string                          `json:"updatedAt,omitempty"`
	History        []PokemonUsageRankHistoryPoint  `json:"history"`
	Seasons        []PokemonUsageRankSeasonSegment `json:"seasons,omitempty"`
}

type UsageRankHistoryQuery struct {
	Scope          string // "season" (default) | "regulation" | "all"
	SeasonID       *int
	RegulationCode string
	Format         string // "double" (default) | "single"
	FormID         *int
	Days           int
}

type PokemonUsageData struct {
	Rank           int                            `json:"rank"`
	PreviousRank   *int                           `json:"previousRank,omitempty"`
	RankChange     *int                           `json:"rankChange,omitempty"`
	RankHistory    []PokemonUsageRankHistoryPoint `json:"rankHistory,omitempty"`
	UpdatedAt      string                         `json:"updatedAt,omitempty"`
	SeasonID       int                            `json:"seasonId"`
	SeasonCode     string                         `json:"seasonCode"`
	RegulationCode string                         `json:"regulationCode"`
	Format         string                         `json:"format"`
	Abilities      []PokemonUsageAbility          `json:"abilities"`
	Items          []PokemonUsageItem             `json:"items"`
	Natures        []PokemonUsageNature           `json:"natures"`
	Moves          []PokemonUsageMove             `json:"moves"`
	Spreads        []PokemonUsageSpread           `json:"spreads"`
	Teammates      []PokemonUsageTeammate         `json:"teammates"`
}

type natureDef struct {
	NameZh     string
	NameEn     string
	NameJa     string
	UpStatID   int
	DownStatID int
}

var natureStatKeyByID = map[int]string{
	2: "atk",
	3: "def",
	4: "spa",
	5: "spd",
	6: "spe",
}

// Canonical 25 natures aligned 1:1 with frontend/shared-types/src/constants.ts.
var natureDefs = map[int]natureDef{
	1:  {"勤奋", "hardy", "がんばりや", 0, 0},
	2:  {"怕寂寞", "lonely", "さみしがり", 2, 3},
	3:  {"固执", "adamant", "いじっぱり", 2, 4},
	4:  {"顽皮", "naughty", "やんちゃ", 2, 5},
	5:  {"勇敢", "brave", "ゆうかん", 2, 6},
	6:  {"大胆", "bold", "ずぶとい", 3, 2},
	7:  {"坦率", "docile", "すなお", 0, 0},
	8:  {"淘气", "impish", "わんぱく", 3, 4},
	9:  {"乐天", "lax", "のうてんき", 3, 5},
	10: {"悠闲", "relaxed", "のんき", 3, 6},
	11: {"胆小", "timid", "おくびょう", 6, 2},
	12: {"急躁", "hasty", "せっかち", 6, 3},
	13: {"认真", "serious", "まじめ", 0, 0},
	14: {"爽朗", "jolly", "ようき", 6, 4},
	15: {"天真", "naive", "むじゃき", 6, 5},
	16: {"内敛", "modest", "ひかえめ", 4, 2},
	17: {"慢吞吞", "mild", "おっとり", 4, 3},
	18: {"害羞", "bashful", "てれや", 0, 0},
	19: {"马虎", "rash", "うっかりや", 4, 5},
	20: {"冷静", "quiet", "れいせい", 4, 6},
	21: {"温和", "calm", "おだやか", 5, 2},
	22: {"温顺", "gentle", "おとなしい", 5, 3},
	23: {"慎重", "careful", "しんちょう", 5, 4},
	24: {"浮躁", "quirky", "きまぐれ", 0, 0},
	25: {"自大", "sassy", "なまいき", 5, 6},
}

var natureIDByName = func() map[string]int {
	m := make(map[string]int, len(natureDefs)*3)
	for id, def := range natureDefs {
		m[def.NameZh] = id
		m[def.NameEn] = id
		m[def.NameJa] = id
	}
	return m
}()

// ResolveNatureID resolves a Chinese, Japanese, or English nature name to its canonical ID (1..25).
func ResolveNatureID(name string) *int {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return nil
	}
	if id, ok := natureIDByName[trimmed]; ok {
		return &id
	}
	if id, ok := natureIDByName[strings.ToLower(trimmed)]; ok {
		return &id
	}
	return nil
}

// ── Service Method ──

func (s *Service) GetPokemonUsage(ctx context.Context, pokemonID, seasonID int, format string, formID *int) (*PokemonUsageData, error) {
	fidKey := 0
	if formID != nil {
		fidKey = *formID
	}
	cacheKey := fmt.Sprintf("usage:%d:%d:%s:%d", pokemonID, seasonID, format, fidKey)
	if cached, ok := s.usageCache.Get(cacheKey); ok {
		return cached, nil
	}

	usage, err := s.store.FindChampionsUsagePokemon(ctx, seasonID, format, pokemonID, formID)
	if err != nil {
		return nil, err
	}
	if usage == nil {
		s.usageCache.Set(cacheKey, nil)
		return nil, nil
	}

	season, err := s.store.FindChampionsSeasonByID(ctx, seasonID)
	if err != nil {
		return nil, err
	}
	seasonCode := ""
	regCode := ""
	if season != nil {
		seasonCode = season.SeasonCode
		regCode = season.RegulationCode
	}

	// Abilities
	abRows, err := s.store.ListChampionsUsageAbilities(ctx, usage.ID)
	if err != nil {
		return nil, err
	}
	abilityIDs := make([]int, 0, len(abRows))
	for _, r := range abRows {
		if r.AbilityID > 0 {
			abilityIDs = append(abilityIDs, r.AbilityID)
		}
	}
	abilityModels, err := s.store.FindAbilitiesByIDs(ctx, abilityIDs)
	if err != nil {
		return nil, err
	}
	abilityMap := make(map[int]store.AbilityModel, len(abilityModels))
	for _, a := range abilityModels {
		abilityMap[a.ID] = a
	}
	abilities := make([]PokemonUsageAbility, 0, len(abRows))
	for _, r := range abRows {
		aid := r.AbilityID
		nameZh := fmt.Sprintf("特性#%d", aid)
		if a, ok := abilityMap[aid]; ok && a.NameZh != "" {
			nameZh = a.NameZh
		}
		abilities = append(abilities, PokemonUsageAbility{
			ID:     &aid,
			NameZh: nameZh,
			Rank:   r.Rank,
			Usage:  r.Percentage,
		})
	}

	// Items
	itRows, err := s.store.ListChampionsUsageItems(ctx, usage.ID)
	if err != nil {
		return nil, err
	}
	itemIDs := make([]int, 0, len(itRows))
	for _, r := range itRows {
		if r.ItemID > 0 {
			itemIDs = append(itemIDs, r.ItemID)
		}
	}
	itemMap, err := s.itemMapByID(ctx, itemIDs)
	if err != nil {
		return nil, err
	}
	items := make([]PokemonUsageItem, 0, len(itRows))
	for _, r := range itRows {
		iid := r.ItemID
		nameZh := fmt.Sprintf("道具#%d", iid)
		var imgURL string
		if it, ok := itemMap[iid]; ok {
			if it.NameZh != "" {
				nameZh = it.NameZh
			}
			imgURL = it.ImageURL
		}
		items = append(items, PokemonUsageItem{
			ID:       &iid,
			NameZh:   nameZh,
			Rank:     r.Rank,
			Usage:    r.Percentage,
			ImageURL: imgURL,
		})
	}

	// Natures
	natRows, err := s.store.ListChampionsUsageNatures(ctx, usage.ID)
	if err != nil {
		return nil, err
	}
	natures := make([]PokemonUsageNature, 0, len(natRows))
	for _, r := range natRows {
		nd, ok := natureDefs[r.NatureID]
		if !ok {
			nd = natureDef{NameZh: fmt.Sprintf("性格#%d", r.NatureID)}
		}
		natures = append(natures, PokemonUsageNature{
			NatureID: r.NatureID,
			NameZh:   nd.NameZh,
			Rank:     r.Rank,
			Usage:    r.Percentage,
			Plus:     natureStatKeyByID[nd.UpStatID],
			Minus:    natureStatKeyByID[nd.DownStatID],
		})
	}

	// Moves
	mvRows, err := s.store.ListChampionsUsageMoves(ctx, usage.ID)
	if err != nil {
		return nil, err
	}
	moveIDs := make([]int, 0, len(mvRows))
	for _, r := range mvRows {
		if r.MoveID > 0 {
			moveIDs = append(moveIDs, r.MoveID)
		}
	}
	moveModels, err := s.store.FindMovesByIDs(ctx, moveIDs)
	if err != nil {
		return nil, err
	}
	moveMap := make(map[int]store.MoveModel, len(moveModels))
	for _, m := range moveModels {
		moveMap[m.ID] = m
	}
	moves := make([]PokemonUsageMove, 0, len(mvRows))
	for _, r := range mvRows {
		mid := r.MoveID
		entry := PokemonUsageMove{
			ID:     &mid,
			NameZh: fmt.Sprintf("招式#%d", mid),
			Rank:   r.Rank,
			Usage:  r.Percentage,
		}
		if m, ok := moveMap[mid]; ok {
			if m.NameZh != "" {
				entry.NameZh = m.NameZh
			}
			entry.Type = derefStr(m.TypeName)
			entry.Category = derefStr(m.Category)
		}
		moves = append(moves, entry)
	}

	// Spreads
	evRows, err := s.store.ListChampionsUsageEvSpreads(ctx, usage.ID)
	if err != nil {
		return nil, err
	}
	spreads := make([]PokemonUsageSpread, 0, len(evRows))
	for _, r := range evRows {
		spreads = append(spreads, PokemonUsageSpread{
			Rank:  r.Rank,
			Usage: r.Percentage,
			HP:    r.HP,
			Atk:   r.Atk,
			Def:   r.Def,
			SpA:   r.SpA,
			SpD:   r.SpD,
			Spe:   r.Spe,
		})
	}

	// Teammates
	ptRows, err := s.store.ListChampionsUsagePartners(ctx, usage.ID)
	if err != nil {
		return nil, err
	}
	ptPokeIDs := make([]int, 0, len(ptRows))
	ptFormIDs := make([]int, 0, len(ptRows))
	for _, r := range ptRows {
		if r.PartnerPokemonID > 0 {
			ptPokeIDs = append(ptPokeIDs, r.PartnerPokemonID)
		}
		if r.PartnerFormID > 0 {
			ptFormIDs = append(ptFormIDs, r.PartnerFormID)
		}
	}
	ptPokeMap, err := s.pokemonMapByID(ctx, ptPokeIDs)
	if err != nil {
		return nil, err
	}
	ptFormMap, err := s.formMapByID(ctx, ptFormIDs)
	if err != nil {
		return nil, err
	}
	ptImgMap, err := s.officialImagesMap(ctx, ptFormIDs)
	if err != nil {
		return nil, err
	}

	teammates := make([]PokemonUsageTeammate, 0, len(ptRows))
	for _, r := range ptRows {
		pid := r.PartnerPokemonID
		fid := r.PartnerFormID
		nameZh := fmt.Sprintf("宝可梦#%d", pid)
		if f, ok := ptFormMap[fid]; ok && !f.IsDefault {
			if f.DisplayNameZh != "" {
				nameZh = f.DisplayNameZh
			} else if f.NameZh != "" {
				nameZh = f.NameZh
			}
		} else if p, ok := ptPokeMap[pid]; ok && p.NameZh != "" {
			nameZh = p.NameZh
		}

		var iconURL string
		if img := ptImgMap[fid]; img != nil {
			iconURL = img.URL
		}
		teammates = append(teammates, PokemonUsageTeammate{
			PokemonID: &pid,
			FormID:    &fid,
			NameZh:    nameZh,
			Rank:      r.Rank,
			IconURL:   iconURL,
		})
	}

	// Daily rank history (latest 30 days)
	dailyRows, err := s.store.ListChampionsUsageRankDailyByUsageID(ctx, usage.ID, DefaultSingleSeasonHistoryDays)
	if err != nil {
		return nil, err
	}
	rankHistory, prevRank, rankChange := buildUsageRankHistory(dailyRows, seasonID, seasonCode, regCode)

	updatedAt := utils.FormatShanghaiRFC3339(usage.FetchedAt)

	data := &PokemonUsageData{
		Rank:           usage.Rank,
		PreviousRank:   prevRank,
		RankChange:     rankChange,
		RankHistory:    rankHistory,
		UpdatedAt:      updatedAt,
		SeasonID:       seasonID,
		SeasonCode:     seasonCode,
		RegulationCode: regCode,
		Format:         usage.Format,
		Abilities:      abilities,
		Items:          items,
		Natures:        natures,
		Moves:          moves,
		Spreads:        spreads,
		Teammates:      teammates,
	}
	s.usageCache.Set(cacheKey, data)
	return data, nil
}

// GetPokemonUsageRankHistory returns chronological daily usage rank snapshots for one Pokemon/form
// in a single season (kept as a compatibility wrapper over GetPokemonUsageRankHistoryByQuery).
func (s *Service) GetPokemonUsageRankHistory(ctx context.Context, pokemonID, seasonID int, format string, formID *int, days int) (*PokemonUsageRankHistoryData, error) {
	sid := seasonID
	return s.GetPokemonUsageRankHistoryByQuery(ctx, pokemonID, UsageRankHistoryQuery{
		Scope:    UsageHistoryScopeSeason,
		SeasonID: &sid,
		Format:   format,
		FormID:   formID,
		Days:     days,
	})
}

// GetPokemonUsageRankHistoryByQuery returns daily usage rank snapshots and true full-season
// summaries scoped to a single season, a regulation across seasons, or all recorded seasons.
// Daily rows are bounded in SQL via LIMIT and per-season summaries are computed via SQL GROUP BY
// so unbounded history is never loaded into Go memory.
func (s *Service) GetPokemonUsageRankHistoryByQuery(ctx context.Context, pokemonID int, q UsageRankHistoryQuery) (*PokemonUsageRankHistoryData, error) {
	scope := normalizeUsageHistoryScope(q.Scope)
	format := q.Format
	if format == "" {
		format = "double"
	}
	days := normalizeUsageHistoryDays(scope, q.Days)
	regCode := strings.TrimSpace(q.RegulationCode)

	fidKey := 0
	if q.FormID != nil && *q.FormID > 0 {
		fidKey = *q.FormID
	}
	sidKey := 0
	if q.SeasonID != nil && *q.SeasonID > 0 {
		sidKey = *q.SeasonID
	}
	cacheKey := fmt.Sprintf("hist:%d:%d:%s:%d:%s:%s:%d", pokemonID, fidKey, scope, sidKey, regCode, format, days)
	if cached, ok := s.usageHistoryCache.Get(cacheKey); ok {
		return cached, nil
	}

	var seasons []store.ChampionsSeasonModel
	switch scope {
	case UsageHistoryScopeSeason:
		if sidKey <= 0 {
			return nil, nil
		}
		season, err := s.store.FindChampionsSeasonByID(ctx, sidKey)
		if err != nil {
			return nil, err
		}
		if season == nil {
			s.usageHistoryCache.Set(cacheKey, nil)
			return nil, nil
		}
		seasons = []store.ChampionsSeasonModel{*season}

	case UsageHistoryScopeRegulation:
		if regCode == "" && sidKey > 0 {
			season, err := s.store.FindChampionsSeasonByID(ctx, sidKey)
			if err != nil {
				return nil, err
			}
			if season == nil {
				s.usageHistoryCache.Set(cacheKey, nil)
				return nil, nil
			}
			regCode = season.RegulationCode
		}
		if regCode == "" {
			return nil, nil
		}
		var err error
		seasons, err = s.store.ListChampionsSeasonsByRegulationCode(ctx, regCode)
		if err != nil {
			return nil, err
		}

	case UsageHistoryScopeAll:
		var err error
		seasons, err = s.store.ListChampionsSeasons(ctx)
		if err != nil {
			return nil, err
		}
	}

	if len(seasons) == 0 {
		s.usageHistoryCache.Set(cacheKey, nil)
		return nil, nil
	}

	seasonIDs := make([]int, len(seasons))
	for i, sea := range seasons {
		seasonIDs[i] = sea.ID
	}

	usages, err := s.store.ListChampionsUsagePokemonBySeasons(ctx, seasonIDs, format, pokemonID, q.FormID)
	if err != nil {
		return nil, err
	}
	if len(usages) == 0 {
		s.usageHistoryCache.Set(cacheKey, nil)
		return nil, nil
	}

	chosenUsages := selectUsageRowsBySeason(usages)
	usageIDs := make([]int, 0, len(chosenUsages))
	for _, u := range chosenUsages {
		usageIDs = append(usageIDs, u.ID)
	}

	// Add len(usageIDs) buffer rows so same-day season rollover duplicates cannot shrink
	// the deduplicated result below the requested days window.
	dailyLimit := days + len(usageIDs)
	dailyRows, err := s.store.ListChampionsUsageRankDailyByUsageIDs(ctx, usageIDs, dailyLimit)
	if err != nil {
		return nil, err
	}

	summaries, err := s.store.SummarizeChampionsUsageRankDailyByUsageIDs(ctx, usageIDs)
	if err != nil {
		return nil, err
	}

	data := assembleMultiSeasonUsageRankHistory(scope, format, days, seasons, usages, dailyRows, summaries)
	s.usageHistoryCache.Set(cacheKey, data)
	return data, nil
}

func normalizeUsageHistoryScope(scope string) string {
	switch strings.TrimSpace(scope) {
	case UsageHistoryScopeRegulation:
		return UsageHistoryScopeRegulation
	case UsageHistoryScopeAll:
		return UsageHistoryScopeAll
	default:
		return UsageHistoryScopeSeason
	}
}

func normalizeUsageHistoryDays(scope string, days int) int {
	if scope == UsageHistoryScopeSeason {
		if days <= 0 {
			return DefaultSingleSeasonHistoryDays
		}
		if days > MaxSingleSeasonHistoryDays {
			return MaxSingleSeasonHistoryDays
		}
		return days
	}
	if days <= 0 {
		return DefaultMultiSeasonHistoryDays
	}
	if days > MaxMultiSeasonHistoryDays {
		return MaxMultiSeasonHistoryDays
	}
	return days
}

// selectUsageRowsBySeason picks at most one usage row per season. When formId is omitted,
// multiple forms of the same species may appear in one season; pick deterministically by
// best rank then lowest form_id so cross-season aggregation never mixes forms within a season.
func selectUsageRowsBySeason(usages []store.ChampionsUsagePokemonModel) map[int]store.ChampionsUsagePokemonModel {
	out := make(map[int]store.ChampionsUsagePokemonModel, len(usages))
	for _, u := range usages {
		existing, ok := out[u.SeasonID]
		if !ok || u.Rank < existing.Rank || (u.Rank == existing.Rank && u.FormID < existing.FormID) {
			out[u.SeasonID] = u
		}
	}
	return out
}

// assembleMultiSeasonUsageRankHistory merges per-season usage records, DB-aggregated true season
// summaries, and bounded daily rank rows into a chronologically ascending series.
// When a season rollover (换季日) produces two snapshots on the same Asia/Shanghai calendar date,
// the newer season's point wins so the chart X-axis remains strictly increasing without duplicates.
func assembleMultiSeasonUsageRankHistory(
	scope, format string,
	days int,
	seasons []store.ChampionsSeasonModel,
	usages []store.ChampionsUsagePokemonModel,
	dailyRows []store.ChampionsUsageRankDailyModel,
	summaries []store.ChampionsUsageRankDailySummary,
) *PokemonUsageRankHistoryData {
	if len(seasons) == 0 || len(usages) == 0 {
		return nil
	}

	orderedSeasons := make([]store.ChampionsSeasonModel, len(seasons))
	copy(orderedSeasons, seasons)
	sort.Slice(orderedSeasons, func(i, j int) bool {
		si, sj := orderedSeasons[i], orderedSeasons[j]
		if !si.StartAt.Equal(sj.StartAt) {
			if si.StartAt.IsZero() {
				return false
			}
			if sj.StartAt.IsZero() {
				return true
			}
			return si.StartAt.Before(sj.StartAt)
		}
		return si.ID < sj.ID
	})

	usageBySeason := selectUsageRowsBySeason(usages)
	summaryByUsageID := make(map[int]store.ChampionsUsageRankDailySummary, len(summaries))
	for _, sum := range summaries {
		summaryByUsageID[sum.UsagePokemonID] = sum
	}

	seasonOrderByUsageID := make(map[int]int, len(usageBySeason))
	seasonByUsageID := make(map[int]store.ChampionsSeasonModel, len(usageBySeason))
	segments := make([]PokemonUsageRankSeasonSegment, 0, len(usageBySeason))

	var latestSeason *store.ChampionsSeasonModel
	var latestUsage *store.ChampionsUsagePokemonModel

	for idx, sea := range orderedSeasons {
		u, ok := usageBySeason[sea.ID]
		if !ok {
			continue
		}
		seasonCopy := sea
		usageCopy := u
		latestSeason = &seasonCopy
		latestUsage = &usageCopy

		seasonOrderByUsageID[u.ID] = idx
		seasonByUsageID[u.ID] = sea

		seg := PokemonUsageRankSeasonSegment{
			SeasonID:       sea.ID,
			SeasonCode:     sea.SeasonCode,
			RegulationCode: sea.RegulationCode,
			LatestRank:     u.Rank,
			BestRank:       u.Rank,
			WorstRank:      u.Rank,
		}
		if sum, ok := summaryByUsageID[u.ID]; ok && sum.PointCount > 0 {
			seg.StartDate = utils.FormatShanghaiDate(sum.StartDate)
			seg.EndDate = utils.FormatShanghaiDate(sum.EndDate)
			seg.PointCount = sum.PointCount
			seg.BestRank = sum.BestRank
			seg.WorstRank = sum.WorstRank
		}
		segments = append(segments, seg)
	}

	if latestSeason == nil || latestUsage == nil {
		return nil
	}

	type datedPoint struct {
		point       PokemonUsageRankHistoryPoint
		seasonOrder int
	}
	candidates := make([]datedPoint, 0, len(dailyRows))
	for _, r := range dailyRows {
		sea, ok := seasonByUsageID[r.UsagePokemonID]
		if !ok {
			continue
		}
		candidates = append(candidates, datedPoint{
			point: PokemonUsageRankHistoryPoint{
				Date:           utils.FormatShanghaiDate(r.SnapshotDate),
				Rank:           r.Rank,
				SeasonID:       sea.ID,
				SeasonCode:     sea.SeasonCode,
				RegulationCode: sea.RegulationCode,
			},
			seasonOrder: seasonOrderByUsageID[r.UsagePokemonID],
		})
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].point.Date != candidates[j].point.Date {
			return candidates[i].point.Date < candidates[j].point.Date
		}
		if candidates[i].seasonOrder != candidates[j].seasonOrder {
			return candidates[i].seasonOrder < candidates[j].seasonOrder
		}
		return candidates[i].point.SeasonID < candidates[j].point.SeasonID
	})

	history := make([]PokemonUsageRankHistoryPoint, 0, len(candidates))
	for _, c := range candidates {
		if len(history) > 0 && history[len(history)-1].Date == c.point.Date {
			// Overwrite with the later season on the same calendar day (换季重叠日保留新赛季).
			history[len(history)-1] = c.point
			continue
		}
		history = append(history, c.point)
	}

	if days > 0 && len(history) > days {
		history = history[len(history)-days:]
	}

	var prevRank, rankChange *int
	if len(history) >= 2 {
		prev := history[len(history)-2].Rank
		curr := history[len(history)-1].Rank
		delta := prev - curr
		prevRank = &prev
		rankChange = &delta
	}

	return &PokemonUsageRankHistoryData{
		Scope:          scope,
		CurrentRank:    latestUsage.Rank,
		PreviousRank:   prevRank,
		RankChange:     rankChange,
		SeasonID:       latestSeason.ID,
		SeasonCode:     latestSeason.SeasonCode,
		RegulationCode: latestSeason.RegulationCode,
		Format:         latestUsage.Format,
		UpdatedAt:      utils.FormatShanghaiRFC3339(latestUsage.FetchedAt),
		History:        history,
		Seasons:        segments,
	}
}

// buildUsageRankHistory converts DESC-ordered daily rows into ASC chronological history
// and derives previousRank and rankChange (prevRank - latestRank; >0 means rose in rank).
func buildUsageRankHistory(descRows []store.ChampionsUsageRankDailyModel, seasonID int, seasonCode, regulationCode string) ([]PokemonUsageRankHistoryPoint, *int, *int) {
	if len(descRows) == 0 {
		return nil, nil, nil
	}
	history := make([]PokemonUsageRankHistoryPoint, len(descRows))
	for i := range descRows {
		r := descRows[len(descRows)-1-i]
		history[i] = PokemonUsageRankHistoryPoint{
			Date:           utils.FormatShanghaiDate(r.SnapshotDate),
			Rank:           r.Rank,
			SeasonID:       seasonID,
			SeasonCode:     seasonCode,
			RegulationCode: regulationCode,
		}
	}
	var prevRank, rankChange *int
	if len(history) >= 2 {
		prev := history[len(history)-2].Rank
		curr := history[len(history)-1].Rank
		delta := prev - curr
		prevRank = &prev
		rankChange = &delta
	}
	return history, prevRank, rankChange
}
