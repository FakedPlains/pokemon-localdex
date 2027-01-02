package service

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/utils"
)

// ── Champions Regulation & Season DTOs ──

type ChampionsSeasonSummary struct {
	ID             int    `json:"id"`
	SeasonCode     string `json:"seasonCode"`
	RegulationCode string `json:"regulationCode"`
	RegulationName string `json:"regulationName,omitempty"`
	StartAt        string `json:"startAt,omitempty"`
	EndAt          string `json:"endAt,omitempty"`
	PeriodText     string `json:"periodText,omitempty"`
}

type ChampionsSeasonRules struct {
	SeasonID       int    `json:"seasonId"`
	SeasonCode     string `json:"seasonCode"`
	RegulationID   *int   `json:"regulationId,omitempty"`
	RegulationCode string `json:"regulationCode"`
	RegulationName string `json:"regulationName,omitempty"`
	SpecialFeature string `json:"specialFeature,omitempty"`
	HeldItemRule   string `json:"heldItemRule,omitempty"`
	BattleTime     string `json:"battleTime,omitempty"`
	PokemonIDs     []int  `json:"pokemonIds"`
	FormIDs        []int  `json:"formIds"`
	ItemIDs        []int  `json:"itemIds"`
}

const (
	seasonsCacheKey      = "champions:seasons:all"
	seasonsFlightTimeout = 10 * time.Second
)

// ── Service Methods ──

func (s *Service) ListChampionsSeasons(ctx context.Context) ([]ChampionsSeasonSummary, error) {
	if cached, ok := s.seasonsCache.Get(seasonsCacheKey); ok {
		return cloneSeasonSummaries(cached), nil
	}

	ch := s.seasonsGroup.DoChan(seasonsCacheKey, func() (any, error) {
		if cached, ok := s.seasonsCache.Get(seasonsCacheKey); ok {
			return cached, nil
		}
		flightCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), seasonsFlightTimeout)
		defer cancel()
		items, err := s.fetchChampionsSeasonsUncached(flightCtx)
		if err != nil {
			return nil, err
		}
		s.seasonsCache.Set(seasonsCacheKey, items)
		return items, nil
	})

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-ch:
		if res.Err != nil {
			return nil, res.Err
		}
		items, _ := res.Val.([]ChampionsSeasonSummary)
		return cloneSeasonSummaries(items), nil
	}
}

func cloneSeasonSummaries(src []ChampionsSeasonSummary) []ChampionsSeasonSummary {
	out := make([]ChampionsSeasonSummary, len(src))
	copy(out, src)
	return out
}

// isKnownChampionsSeason checks whether seasonID exists in the cached Champions season catalog.
// Why: Small per-season caches (usageListCache, speedMetaCache, metaOpponentsCache) must not
// cache empty slices for nonexistent seasonIDs, otherwise a handful of arbitrary probes can
// evict all hot season entries (cache eviction amplification).
func (s *Service) isKnownChampionsSeason(ctx context.Context, seasonID int) bool {
	if seasonID <= 0 {
		return false
	}
	if cached, ok := s.seasonsCache.Get(seasonsCacheKey); ok {
		for _, season := range cached {
			if season.ID == seasonID {
				return true
			}
		}
		return false
	}
	if s.store == nil {
		return false
	}
	seasons, err := s.ListChampionsSeasons(ctx)
	if err != nil {
		return false
	}
	for _, season := range seasons {
		if season.ID == seasonID {
			return true
		}
	}
	return false
}

func (s *Service) fetchChampionsSeasonsUncached(ctx context.Context) ([]ChampionsSeasonSummary, error) {
	seasons, err := s.store.ListChampionsSeasons(ctx)
	if err != nil {
		return nil, err
	}
	if len(seasons) == 0 {
		return make([]ChampionsSeasonSummary, 0), nil
	}

	var regIDs []int
	for _, r := range seasons {
		if r.RegulationID > 0 {
			regIDs = append(regIDs, r.RegulationID)
		}
	}
	regNames := make(map[int]string)
	if len(regIDs) > 0 {
		regs, err := s.store.FindChampionsRegulationsByIDs(ctx, regIDs)
		if err != nil {
			return nil, err
		}
		for _, reg := range regs {
			regNames[reg.ID] = derefStr(reg.Name)
		}
	}

	items := make([]ChampionsSeasonSummary, 0, len(seasons))
	for _, r := range seasons {
		regName := ""
		if r.RegulationID > 0 {
			regName = regNames[r.RegulationID]
		}
		startAt := r.StartAt
		endAt := r.EndAt
		items = append(items, ChampionsSeasonSummary{
			ID:             r.ID,
			SeasonCode:     r.SeasonCode,
			RegulationCode: r.RegulationCode,
			RegulationName: regName,
			StartAt:        utils.FormatShanghaiRFC3339(r.StartAt),
			EndAt:          utils.FormatShanghaiRFC3339(r.EndAt),
			PeriodText:     FormatChampionsPeriodText(&startAt, &endAt),
		})
	}
	return items, nil
}

// pickDefaultChampionsSeasonID selects the default active season ID from an already
// start_at DESC ordered season list, matching store.FindLatestActiveChampionsSeason
// and frontend pickDefaultChampionsSeason:
// 1. Active season covering now (startAt <= now <= endAt)
// 2. Latest already-started season (startAt <= now) during brief off-season gaps
// 3. First entry as fallback
func pickDefaultChampionsSeasonID(seasons []ChampionsSeasonSummary, now time.Time) (int, bool) {
	if len(seasons) == 0 {
		return 0, false
	}
	at := now.In(utils.ShanghaiLocation)
	var latestStartedID int
	for _, season := range seasons {
		if season.ID <= 0 {
			continue
		}
		startAt, hasStart := parseSeasonRFC3339(season.StartAt)
		endAt, hasEnd := parseSeasonRFC3339(season.EndAt)
		if hasStart && !startAt.After(at) {
			if latestStartedID == 0 {
				latestStartedID = season.ID
			}
			if !hasEnd || !endAt.Before(at) {
				return season.ID, true
			}
		}
	}
	if latestStartedID > 0 {
		return latestStartedID, true
	}
	if seasons[0].ID > 0 {
		return seasons[0].ID, true
	}
	return 0, false
}

func parseSeasonRFC3339(raw string) (time.Time, bool) {
	if raw == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// FormatChampionsPeriodText derives a human-readable Chinese date range from TIMESTAMPTZ
// start_at / end_at in Asia/Shanghai (replacing the removed DB period_text column).
func FormatChampionsPeriodText(startAt, endAt *time.Time) string {
	hasStart := startAt != nil && !startAt.IsZero()
	hasEnd := endAt != nil && !endAt.IsZero()
	if !hasStart && !hasEnd {
		return ""
	}
	formatStart := func(t time.Time) string {
		sh := t.In(utils.ShanghaiLocation)
		if sh.Hour() == 10 && sh.Minute() == 0 {
			return fmt.Sprintf("%d年%d月%d日", sh.Year(), int(sh.Month()), sh.Day())
		}
		return fmt.Sprintf("%d年%d月%d日%d:%02d", sh.Year(), int(sh.Month()), sh.Day(), sh.Hour(), sh.Minute())
	}
	formatEnd := func(t time.Time) string {
		sh := t.In(utils.ShanghaiLocation)
		if sh.Hour() == 23 && sh.Minute() == 59 {
			return fmt.Sprintf("%d年%d月%d日", sh.Year(), int(sh.Month()), sh.Day())
		}
		return fmt.Sprintf("%d年%d月%d日%d:%02d", sh.Year(), int(sh.Month()), sh.Day(), sh.Hour(), sh.Minute())
	}
	if hasStart && hasEnd {
		return formatStart(*startAt) + "～" + formatEnd(*endAt)
	}
	if hasStart {
		return formatStart(*startAt) + "～"
	}
	return "～" + formatEnd(*endAt)
}

func (s *Service) championAllowedPokemonForSeason(ctx context.Context, seasonID int) (map[int]bool, error) {
	season, err := s.store.FindChampionsSeasonByID(ctx, seasonID)
	if err != nil {
		return nil, err
	}
	if season == nil || season.RegulationID <= 0 {
		return nil, nil
	}

	rows, err := s.store.ListChampionsRegulationPokemon(ctx, season.RegulationID)
	if err != nil {
		return nil, err
	}

	byPID := make(map[int]bool, len(rows))
	for _, r := range rows {
		if r.PokemonID > 0 {
			byPID[r.PokemonID] = true
		}
	}
	return byPID, nil
}

func (s *Service) championRegulationPokemonFormIDs(ctx context.Context, seasonID, pokemonID int) (map[int]bool, error) {
	season, err := s.store.FindChampionsSeasonByID(ctx, seasonID)
	if err != nil {
		return nil, err
	}
	if season == nil || season.RegulationID <= 0 {
		return nil, nil
	}

	rows, err := s.store.ListChampionsRegulationPokemonForSpecies(ctx, season.RegulationID, pokemonID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}

	allowed := make(map[int]bool, len(rows))
	for _, r := range rows {
		if r.FormID > 0 {
			allowed[r.FormID] = true
		}
	}
	return allowed, nil
}

func (s *Service) GetChampionsSeasonRules(ctx context.Context, seasonID int) (*ChampionsSeasonRules, error) {
	season, err := s.store.FindChampionsSeasonByID(ctx, seasonID)
	if err != nil || season == nil {
		return nil, err
	}

	rules := &ChampionsSeasonRules{
		SeasonID:       season.ID,
		SeasonCode:     season.SeasonCode,
		RegulationID:   &season.RegulationID,
		RegulationCode: season.RegulationCode,
		PokemonIDs:     make([]int, 0),
		FormIDs:        make([]int, 0),
		ItemIDs:        make([]int, 0),
	}

	if season.RegulationID <= 0 {
		return rules, nil
	}

	reg, err := s.store.FindChampionsRegulationByID(ctx, season.RegulationID)
	if err != nil {
		return nil, err
	}
	if reg != nil {
		rules.RegulationName = derefStr(reg.Name)
		rules.SpecialFeature = derefStr(reg.SpecialFeature)
		rules.HeldItemRule = derefStr(reg.HeldItemRule)
		rules.BattleTime = derefStr(reg.BattleTime)
	}

	pokeRows, err := s.store.ListChampionsRegulationPokemon(ctx, season.RegulationID)
	if err != nil {
		return nil, err
	}
	pokeSet := make(map[int]struct{}, len(pokeRows))
	formSet := make(map[int]struct{}, len(pokeRows))
	for _, r := range pokeRows {
		if r.PokemonID > 0 {
			pokeSet[r.PokemonID] = struct{}{}
		}
		if r.FormID > 0 {
			formSet[r.FormID] = struct{}{}
		}
	}
	for id := range pokeSet {
		rules.PokemonIDs = append(rules.PokemonIDs, id)
	}
	for id := range formSet {
		rules.FormIDs = append(rules.FormIDs, id)
	}
	sort.Ints(rules.PokemonIDs)
	sort.Ints(rules.FormIDs)

	itemRows, err := s.store.ListChampionsRegulationItems(ctx, season.RegulationID)
	if err != nil {
		return nil, err
	}
	itemSet := make(map[int]struct{}, len(itemRows))
	for _, r := range itemRows {
		if r.ItemID > 0 {
			itemSet[r.ItemID] = struct{}{}
		}
	}
	for id := range itemSet {
		rules.ItemIDs = append(rules.ItemIDs, id)
	}
	sort.Ints(rules.ItemIDs)

	return rules, nil
}
