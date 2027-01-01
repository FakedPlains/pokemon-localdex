package service

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
	"golang.org/x/sync/errgroup"
)

const usageRosterFlightTimeout = 10 * time.Second

type pokemonListRow struct {
	poke            pokemonBasicRow
	formID          int
	formType        string
	formName        string
	isDefault       bool
	usageRank       *int
	usageRankChange *int
	primaryType     string
	secondaryType   string
	image           *ImageAsset
	hasCardMeta     bool
	stats           *StatBlock
}

// queryFilteredPokemon executes single-table store queries and performs cross-table filtering/sorting in Go.
// When paginate is true and no cross-table filter/sort is active, LIMIT/OFFSET is pushed down to SQL directly.
func (s *Service) queryFilteredPokemon(ctx context.Context, filters PokemonListFilters, paginate bool) (Paginated[pokemonListRow], error) {
	filters.Offset, filters.Limit = normalizePagination(filters.Offset, filters.Limit)
	canDBPaginate := paginate &&
		filters.ChampionsSeasonID == nil &&
		len(filters.Types) == 0 &&
		filters.Sort != "speed" &&
		filters.Limit != nil && *filters.Limit > 0

	qFilter := store.PokemonQueryFilter{
		Query:      filters.Query,
		Generation: filters.Generation,
		OrderDesc:  filters.Sort != "speed" && filters.Order == "desc",
	}
	if canDBPaginate {
		qFilter.Limit = filters.Limit
		qFilter.Offset = filters.Offset
	}

	pModels, err := s.store.ListPokemonByFilter(ctx, qFilter)
	if err != nil {
		return Paginated[pokemonListRow]{}, err
	}
	if len(pModels) == 0 {
		return Paginated[pokemonListRow]{Items: make([]pokemonListRow, 0)}, nil
	}

	dbHasMore := false
	if canDBPaginate && len(pModels) > *filters.Limit {
		dbHasMore = true
		pModels = pModels[:*filters.Limit]
	}

	pokes := make([]pokemonBasicRow, len(pModels))
	for i, m := range pModels {
		pokes[i] = pokemonBasicRow{
			ID:                   m.ID,
			DexNumber:            m.ID,
			NameZh:               m.NameZh,
			NameJa:               derefStr(m.NameJa),
			NameEn:               derefStr(m.NameEn),
			IntroducedGeneration: m.IntroducedGeneration,
		}
	}

	// Optional Champions season regulation filter.
	if filters.ChampionsSeasonID != nil {
		byPID, err := s.championAllowedPokemonForSeason(ctx, *filters.ChampionsSeasonID)
		if err != nil {
			return Paginated[pokemonListRow]{}, err
		}
		if len(byPID) == 0 {
			return Paginated[pokemonListRow]{Items: make([]pokemonListRow, 0)}, nil
		}
		kept := pokes[:0]
		for _, p := range pokes {
			if byPID[p.ID] {
				kept = append(kept, p)
			}
		}
		pokes = kept
		if len(pokes) == 0 {
			return Paginated[pokemonListRow]{Items: make([]pokemonListRow, 0)}, nil
		}
	}

	pids := make([]int, len(pokes))
	for i, p := range pokes {
		pids[i] = p.ID
	}
	defForms, err := s.defaultFormMapByPokemon(ctx, pids)
	if err != nil {
		return Paginated[pokemonListRow]{}, err
	}

	var typeFormSet map[int]bool
	if len(filters.Types) > 0 {
		typeFormSet, err = s.formTypeSet(ctx, filters.Types)
		if err != nil {
			return Paginated[pokemonListRow]{}, err
		}
		if len(typeFormSet) == 0 {
			return Paginated[pokemonListRow]{Items: make([]pokemonListRow, 0)}, nil
		}
	}

	matched := make([]pokemonListRow, 0, len(pokes))
	for _, p := range pokes {
		f, ok := defForms[p.ID]
		if !ok {
			continue
		}
		if typeFormSet != nil && !typeFormSet[f.ID] {
			continue
		}
		matched = append(matched, pokemonListRow{
			poke:      p,
			formID:    f.ID,
			isDefault: true,
		})
	}
	if len(matched) == 0 {
		return Paginated[pokemonListRow]{Items: make([]pokemonListRow, 0)}, nil
	}

	if filters.Sort == "speed" {
		fids := make([]int, len(matched))
		for i, m := range matched {
			fids[i] = m.formID
		}
		statsMap, err := s.currentFormStatsMap(ctx, fids)
		if err != nil {
			return Paginated[pokemonListRow]{}, err
		}
		for i := range matched {
			matched[i].stats = statsMap[matched[i].formID]
		}
		asc := filters.Order == "asc"
		sort.Slice(matched, func(i, j int) bool {
			si, sj := matched[i].stats, matched[j].stats
			if (si == nil) != (sj == nil) {
				return si != nil // NULLs last
			}
			if si != nil && sj != nil && si.Spe != sj.Spe {
				if asc {
					return si.Spe < sj.Spe
				}
				return si.Spe > sj.Spe
			}
			return matched[i].poke.DexNumber < matched[j].poke.DexNumber
		})
	}

	if canDBPaginate {
		return Paginated[pokemonListRow]{Items: matched, HasMore: dbHasMore}, nil
	}
	if paginate {
		return paginateSlice(matched, filters.Offset, filters.Limit), nil
	}
	return Paginated[pokemonListRow]{Items: matched, HasMore: false}, nil
}

func (s *Service) resolveSeasonFilter(ctx context.Context, filters PokemonListFilters) (PokemonListFilters, error) {
	if !filters.UseLatestSeason || filters.ChampionsSeasonID != nil {
		return filters, nil
	}
	seasons, err := s.ListChampionsSeasons(ctx)
	if err != nil {
		return filters, err
	}
	if id, ok := pickDefaultChampionsSeasonID(seasons, utils.NowShanghai()); ok {
		filters.ChampionsSeasonID = &id
		return filters, nil
	}
	// No Champions seasons exist yet: fall back cleanly to full-dex ordering.
	if filters.Sort == "usage" {
		filters.Sort = "dex"
	}
	return filters, nil
}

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
		s.usageListCache.Set(cacheKey, rows)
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

	var typeFormSet map[int]bool
	if len(filters.Types) > 0 {
		typeFormSet, err = s.formTypeSet(ctx, filters.Types)
		if err != nil {
			return nil, err
		}
		if len(typeFormSet) == 0 {
			return nil, nil
		}
	}

	hasFilters := filters.Query != "" || len(filters.Types) > 0 || (filters.Generation != nil && *filters.Generation > 0)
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
		if typeFormSet != nil && !typeFormSet[row.formID] {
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

// ListPokemon serves GET /pokemon?view=card|table (and legacy /pokemon/cards, /pokemon/table).
// In "card" view (default), only current types and official images are loaded;
// in "table" view, current base stats and abilities are also attached.
func (s *Service) ListPokemon(ctx context.Context, filters PokemonListFilters) (Paginated[PokemonListItem], error) {
	filters, err := s.resolveSeasonFilter(ctx, filters)
	if err != nil {
		return Paginated[PokemonListItem]{}, err
	}

	var paged Paginated[pokemonListRow]
	if filters.Sort == "usage" && filters.ChampionsSeasonID != nil {
		all, err := s.queryFilteredUsagePokemon(ctx, filters)
		if err != nil {
			return Paginated[PokemonListItem]{}, err
		}
		paged = paginateSlice(all, filters.Offset, filters.Limit)
	} else {
		var err error
		paged, err = s.queryFilteredPokemon(ctx, filters, true)
		if err != nil {
			return Paginated[PokemonListItem]{}, err
		}
	}

	if len(paged.Items) == 0 {
		return Paginated[PokemonListItem]{Items: make([]PokemonListItem, 0), HasMore: paged.HasMore}, nil
	}

	includeTable := filters.View == "table"
	items, err := s.assemblePokemonListItems(ctx, paged.Items, includeTable)
	if err != nil {
		return Paginated[PokemonListItem]{}, err
	}
	return Paginated[PokemonListItem]{Items: items, HasMore: paged.HasMore}, nil
}

func (s *Service) assemblePokemonListItems(ctx context.Context, rows []pokemonListRow, includeTable bool) ([]PokemonListItem, error) {
	formIDs := make([]int, len(rows))
	needStats := false
	needCardMeta := false
	for i, r := range rows {
		formIDs[i] = r.formID
		if includeTable && r.stats == nil {
			needStats = true
		}
		if !r.hasCardMeta {
			needCardMeta = true
		}
	}

	var typeMap map[int][]string
	var imgMap map[int]*ImageAsset
	if needCardMeta {
		var err error
		typeMap, err = s.currentFormTypesMap(ctx, formIDs)
		if err != nil {
			return nil, err
		}
		imgMap, err = s.officialImagesMap(ctx, formIDs)
		if err != nil {
			return nil, err
		}
	}

	var statsMap map[int]*StatBlock
	var abMap map[int]*formAbilityAgg
	if includeTable {
		if needStats {
			var err error
			statsMap, err = s.currentFormStatsMap(ctx, formIDs)
			if err != nil {
				return nil, err
			}
		}
		var err error
		abMap, err = s.currentFormAbilitiesMap(ctx, formIDs)
		if err != nil {
			return nil, err
		}
	}

	items := make([]PokemonListItem, 0, len(rows))
	for _, r := range rows {
		var primary, secondary string
		var img *ImageAsset
		if r.hasCardMeta {
			primary = r.primaryType
			secondary = r.secondaryType
			img = r.image
		} else {
			types := typeMap[r.formID]
			if len(types) > 0 {
				primary = types[0]
			}
			if len(types) > 1 {
				secondary = types[1]
			}
			img = imgMap[r.formID]
		}

		item := PokemonListItem{
			ID:            r.poke.ID,
			DexNumber:     r.poke.DexNumber,
			NameZh:        r.poke.NameZh,
			NameEn:        r.poke.NameEn,
			PrimaryType:   primary,
			SecondaryType: secondary,
			Image:         img,
		}
		if r.usageRank != nil {
			rank := *r.usageRank
			fid := r.formID
			item.UsageRank = &rank
			if r.usageRankChange != nil {
				delta := *r.usageRankChange
				item.UsageRankChange = &delta
			}
			item.FormID = &fid
			if !r.isDefault {
				item.FormType = r.formType
				item.FormName = r.formName
			}
		}
		if includeTable {
			abilities := make([]string, 0)
			var hidden string
			if ab, ok := abMap[r.formID]; ok {
				abilities = ab.Abilities
				hidden = ab.Hidden
			}
			stats := r.stats
			if stats == nil && statsMap != nil {
				stats = statsMap[r.formID]
			}
			item.Abilities = abilities
			item.HiddenAbility = hidden
			item.BaseStats = stats
		}
		items = append(items, item)
	}
	return items, nil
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

func (s *Service) GetPokemonCardPosition(ctx context.Context, pokemonID int, filters PokemonListFilters, formID *int) (*int, error) {
	filters, err := s.resolveSeasonFilter(ctx, filters)
	if err != nil {
		return nil, err
	}

	if filters.Sort == "usage" && filters.ChampionsSeasonID != nil {
		return s.getPokemonCardPositionByUsage(ctx, pokemonID, filters, formID)
	}

	if len(filters.Types) == 0 && filters.ChampionsSeasonID == nil && filters.Sort != "speed" && filters.Order != "desc" {
		return s.store.PositionPokemonByID(ctx, pokemonID, store.PokemonQueryFilter{
			Query:      filters.Query,
			Generation: filters.Generation,
		})
	}

	posFilters := filters
	posFilters.Limit = nil
	posFilters.Offset = 0

	all, err := s.queryFilteredPokemon(ctx, posFilters, false)
	if err != nil {
		return nil, err
	}

	for i, item := range all.Items {
		if item.poke.ID == pokemonID {
			pos := i
			return &pos, nil
		}
	}
	return nil, nil
}
