package service

import (
	"context"
	"sort"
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

// ── Service Methods ──

func (s *Service) ListChampionsSeasons(ctx context.Context) ([]ChampionsSeasonSummary, error) {
	seasons, err := s.store.ListChampionsSeasons(ctx)
	if err != nil {
		return nil, err
	}
	if len(seasons) == 0 {
		return make([]ChampionsSeasonSummary, 0), nil
	}

	var regIDs []int
	for _, r := range seasons {
		if r.RegulationID != nil {
			regIDs = append(regIDs, *r.RegulationID)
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
		var regName string
		if r.RegulationID != nil {
			regName = regNames[*r.RegulationID]
		}
		items = append(items, ChampionsSeasonSummary{
			ID:             r.ID,
			SeasonCode:     r.SeasonCode,
			RegulationCode: r.RegulationCode,
			RegulationName: regName,
			StartAt:        derefStr(r.StartAt),
			EndAt:          derefStr(r.EndAt),
			PeriodText:     derefStr(r.PeriodText),
		})
	}
	return items, nil
}

func (s *Service) championAllowedPokemonForSeason(ctx context.Context, seasonID int) (map[int]bool, error) {
	season, err := s.store.FindChampionsSeasonByID(ctx, seasonID)
	if err != nil {
		return nil, err
	}
	if season == nil || season.RegulationID == nil {
		return nil, nil
	}

	rows, err := s.store.ListChampionsRegulationPokemon(ctx, *season.RegulationID)
	if err != nil {
		return nil, err
	}

	byPID := make(map[int]bool, len(rows))
	for _, r := range rows {
		if r.PokemonID != nil {
			byPID[*r.PokemonID] = true
		}
	}
	return byPID, nil
}

func (s *Service) championRegulationPokemonFormIDs(ctx context.Context, seasonID, pokemonID int) (map[int]bool, error) {
	season, err := s.store.FindChampionsSeasonByID(ctx, seasonID)
	if err != nil {
		return nil, err
	}
	if season == nil || season.RegulationID == nil {
		return nil, nil
	}

	rows, err := s.store.ListChampionsRegulationPokemonForSpecies(ctx, *season.RegulationID, pokemonID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}

	allowed := make(map[int]bool, len(rows))
	hasNullForm := false
	for _, r := range rows {
		if r.FormID != nil {
			allowed[*r.FormID] = true
		} else {
			hasNullForm = true
		}
	}
	if hasNullForm {
		forms, err := s.store.ListFormsByPokemonID(ctx, pokemonID, false)
		if err != nil {
			return nil, err
		}
		for _, f := range forms {
			allowed[f.ID] = true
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
		RegulationID:   season.RegulationID,
		RegulationCode: season.RegulationCode,
		PokemonIDs:     make([]int, 0),
		FormIDs:        make([]int, 0),
		ItemIDs:        make([]int, 0),
	}

	if season.RegulationID == nil {
		return rules, nil
	}

	reg, err := s.store.FindChampionsRegulationByID(ctx, *season.RegulationID)
	if err != nil {
		return nil, err
	}
	if reg != nil {
		rules.RegulationName = derefStr(reg.Name)
		rules.SpecialFeature = derefStr(reg.SpecialFeature)
		rules.HeldItemRule = derefStr(reg.HeldItemRule)
		rules.BattleTime = derefStr(reg.BattleTime)
	}

	pokeRows, err := s.store.ListChampionsRegulationPokemon(ctx, *season.RegulationID)
	if err != nil {
		return nil, err
	}
	pokeSet := make(map[int]struct{}, len(pokeRows))
	formSet := make(map[int]struct{}, len(pokeRows))
	nullFormPokeIDs := make([]int, 0)
	for _, r := range pokeRows {
		if r.PokemonID != nil && *r.PokemonID > 0 {
			pokeSet[*r.PokemonID] = struct{}{}
			if r.FormID == nil {
				nullFormPokeIDs = append(nullFormPokeIDs, *r.PokemonID)
			}
		}
		if r.FormID != nil && *r.FormID > 0 {
			formSet[*r.FormID] = struct{}{}
		}
	}
	if len(nullFormPokeIDs) > 0 {
		forms, err := s.store.ListFormsByPokemonIDs(ctx, nullFormPokeIDs)
		if err != nil {
			return nil, err
		}
		for _, f := range forms {
			formSet[f.ID] = struct{}{}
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

	itemRows, err := s.store.ListChampionsRegulationItems(ctx, *season.RegulationID)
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
