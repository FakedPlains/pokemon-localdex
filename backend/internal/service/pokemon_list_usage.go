package service

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/utils"
	"golang.org/x/sync/errgroup"
)

const usageRosterFlightTimeout = 10 * time.Second

// loadUsageRoster fetches and caches the base season/format usage ranking roster
// (including daily rank delta, current types, and official images) behind singleflight.
// Why: Homepage defaults to Champions doubles usage ranking; caching the small (~200-400 row)
// roster avoids repeating 7 full-season SQL queries on every page load, scroll, or filter change.
func (s *Service) loadUsageRoster(ctx context.Context, seasonID int, format string) ([]pokemonListRow, error) {
	cacheKey := fmt.Sprintf("usage-roster:%d:%s", seasonID, format)
	if cached, ok := s.usageListCache.Get(cacheKey); ok {
		return cached, nil
	}

	ch := s.usageListGroup.DoChan(cacheKey, func() (any, error) {
		if cached, ok := s.usageListCache.Get(cacheKey); ok {
			return cached, nil
		}
		flightCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), usageRosterFlightTimeout)
		defer cancel()
		rows, err := s.fetchUsageRosterUncached(flightCtx, seasonID, format)
		if err != nil {
			return nil, err
		}
		if len(rows) > 0 || s.isKnownChampionsSeason(flightCtx, seasonID) {
			s.usageListCache.Set(cacheKey, rows)
		}
		return rows, nil
	})

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-ch:
		if res.Err != nil {
			return nil, res.Err
		}
		rows, _ := res.Val.([]pokemonListRow)
		return rows, nil
	}
}

func (s *Service) fetchUsageRosterUncached(ctx context.Context, seasonID int, format string) ([]pokemonListRow, error) {
	usageRows, err := s.store.ListChampionsUsagePokemon(ctx, seasonID, format)
	if err != nil {
		return nil, err
	}
	if len(usageRows) == 0 {
		return make([]pokemonListRow, 0), nil
	}

	pids := make([]int, 0, len(usageRows))
	fids := make([]int, 0, len(usageRows))
	usageIDs := make([]int, 0, len(usageRows))
	for _, r := range usageRows {
		if r.ID > 0 {
			usageIDs = append(usageIDs, r.ID)
		}
		if r.PokemonID > 0 {
			pids = append(pids, r.PokemonID)
		}
		if r.FormID > 0 {
			fids = append(fids, r.FormID)
		}
	}

	// Execute the 5 independent read-only batch lookups concurrently to cut cold-start DB wall time.
	var (
		rankChangeMap map[int]int
		pokeMap       map[int]pokemonBasicRow
		formMap       map[int]formBasicRow
		typeMap       map[int][]string
		imgMap        map[int]*ImageAsset
	)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		var err error
		rankChangeMap, err = s.usageRankChangeMap(gctx, usageIDs)
		return err
	})
	g.Go(func() error {
		var err error
		pokeMap, err = s.pokemonMapByID(gctx, pids)
		return err
	})
	g.Go(func() error {
		var err error
		formMap, err = s.formMapByID(gctx, fids)
		return err
	})
	g.Go(func() error {
		var err error
		typeMap, err = s.currentFormTypesMap(gctx, fids)
		return err
	})
	g.Go(func() error {
		var err error
		imgMap, err = s.officialImagesMap(gctx, fids)
		return err
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}

	roster := make([]pokemonListRow, 0, len(usageRows))
	for _, r := range usageRows {
		if r.PokemonID <= 0 || r.FormID <= 0 {
			continue
		}
		p, okP := pokeMap[r.PokemonID]
		f, okF := formMap[r.FormID]
		if !okP || !okF {
			continue
		}
		rank := r.Rank
		var rankChange *int
		if delta, ok := rankChangeMap[r.ID]; ok {
			d := delta
			rankChange = &d
		}
		types := typeMap[f.ID]
		var primary, secondary string
		if len(types) > 0 {
			primary = types[0]
		}
		if len(types) > 1 {
			secondary = types[1]
		}
		roster = append(roster, pokemonListRow{
			poke:            p,
			formID:          f.ID,
			formType:        f.FormType,
			formName:        f.NameZh,
			isDefault:       f.IsDefault,
			usageRank:       &rank,
			usageRankChange: rankChange,
			primaryType:     primary,
			secondaryType:   secondary,
			image:           imgMap[f.ID],
			hasCardMeta:     true,
		})
	}

	sort.Slice(roster, func(i, j int) bool {
		if *roster[i].usageRank != *roster[j].usageRank {
			return *roster[i].usageRank < *roster[j].usageRank
		}
		return roster[i].poke.DexNumber < roster[j].poke.DexNumber
	})
	return roster, nil
}

func (s *Service) queryFilteredUsagePokemon(ctx context.Context, filters PokemonListFilters) ([]pokemonListRow, error) {
	format := filters.BattleFormat
	if format == "" {
		format = "double"
	}

	roster, err := s.loadUsageRoster(ctx, *filters.ChampionsSeasonID, format)
	if err != nil {
		return nil, err
	}
	if len(roster) == 0 {
		return nil, nil
	}

	// The cached usage roster already carries each form's effective primaryType/secondaryType
	// loaded via currentFormTypesMap, so filter directly in memory without hitting DB again.
	var typeFilterSet map[string]bool
	if len(filters.Types) > 0 {
		typeFilterSet = make(map[string]bool, len(filters.Types))
		for _, t := range filters.Types {
			if t != "" {
				typeFilterSet[t] = true
			}
		}
	}

	hasFilters := filters.Query != "" || len(typeFilterSet) > 0 || (filters.Generation != nil && *filters.Generation > 0)
	if !hasFilters && filters.Order != "desc" {
		// Cached roster is already sorted by usageRank ASC, dexNumber ASC; safe to read without copying.
		return roster, nil
	}

	matched := make([]pokemonListRow, 0, len(roster))
	for _, row := range roster {
		if filters.Generation != nil && *filters.Generation > 0 {
			if row.poke.IntroducedGeneration == nil || *row.poke.IntroducedGeneration != *filters.Generation {
				continue
			}
		}
		if len(typeFilterSet) > 0 && !typeFilterSet[row.primaryType] && !typeFilterSet[row.secondaryType] {
			continue
		}
		if filters.Query != "" {
			q := filters.Query
			if !containsCaseFold(row.poke.NameZh, q) &&
				!containsCaseFold(row.poke.NameJa, q) &&
				!containsCaseFold(row.poke.NameEn, q) &&
				!containsCaseFold(row.formName, q) &&
				!containsCaseFold(strconv.Itoa(row.poke.DexNumber), q) {
				continue
			}
		}
		matched = append(matched, row)
	}

	if filters.Order == "desc" {
		sort.Slice(matched, func(i, j int) bool {
			if *matched[i].usageRank != *matched[j].usageRank {
				return *matched[i].usageRank > *matched[j].usageRank
			}
			return matched[i].poke.DexNumber < matched[j].poke.DexNumber
		})
	}
	return matched, nil
}

// usageRankChangeMap computes daily rank delta (prevDateRank - latestDateRank; >0 means moved up)
// across the two most recent snapshot dates for the given usage_pokemon IDs.
func (s *Service) usageRankChangeMap(ctx context.Context, usageIDs []int) (map[int]int, error) {
	if len(usageIDs) == 0 {
		return nil, nil
	}
	dates, err := s.store.FindLatestUsageRankDates(ctx, usageIDs, 2)
	if err != nil || len(dates) < 2 {
		return nil, err
	}
	latestKey := utils.FormatShanghaiDate(dates[0])
	prevKey := utils.FormatShanghaiDate(dates[1])

	rows, err := s.store.ListChampionsUsageRankDailyByUsageIDsAndDates(ctx, usageIDs, dates[:2])
	if err != nil {
		return nil, err
	}

	latestRank := make(map[int]int, len(usageIDs))
	prevRank := make(map[int]int, len(usageIDs))
	for _, r := range rows {
		dk := utils.FormatShanghaiDate(r.SnapshotDate)
		switch dk {
		case latestKey:
			latestRank[r.UsagePokemonID] = r.Rank
		case prevKey:
			prevRank[r.UsagePokemonID] = r.Rank
		}
	}

	out := make(map[int]int, len(latestRank))
	for uid, cur := range latestRank {
		if prev, ok := prevRank[uid]; ok {
			out[uid] = prev - cur
		}
	}
	return out, nil
}

func (s *Service) getPokemonCardPositionByUsage(ctx context.Context, pokemonID int, filters PokemonListFilters, formID *int) (*int, error) {
	all, err := s.queryFilteredUsagePokemon(ctx, filters)
	if err != nil {
		return nil, err
	}

	for i, item := range all {
		if formID != nil && item.formID == *formID {
			pos := i
			return &pos, nil
		}
	}
	for i, item := range all {
		if item.poke.ID == pokemonID {
			pos := i
			return &pos, nil
		}
	}
	return nil, nil
}
