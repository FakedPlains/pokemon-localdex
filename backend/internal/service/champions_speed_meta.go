package service

import (
	"context"
	"fmt"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/store"
	"golang.org/x/sync/errgroup"
)

const (
	DefaultSpeedMetaLimit = 50
	MaxSpeedMetaLimit     = 100

	// Secondary Mega/Primal stone usage threshold (%) to emit an additional speed benchmark entry
	// when the #1 held item is a non-Mega item or a different Mega stone (e.g. Charizard X vs Y).
	secondaryItemFormThresholdPct = 30.0
)

// ChampionsSpeedMetaSpread represents aggregated usage percentage for a specific Speed SP value.
type ChampionsSpeedMetaSpread struct {
	Spe   int     `json:"spe"`
	Usage float64 `json:"usage"`
}

// ChampionsSpeedMetaAbility represents a notable speed-modifying ability and its usage share.
type ChampionsSpeedMetaAbility struct {
	NameZh string  `json:"nameZh"`
	Usage  float64 `json:"usage"`
}

// ChampionsSpeedMetaEntry summarizes a ranked Pokémon form's real-world speed profile in a Champions season.
type ChampionsSpeedMetaEntry struct {
	PokemonID        int                         `json:"pokemonId"`
	FormID           int                         `json:"formId"`
	DexNumber        int                         `json:"dexNumber"`
	NameZh           string                      `json:"nameZh"`
	FormName         string                      `json:"formName,omitempty"`
	UsageRank        int                         `json:"usageRank"`
	BaseSpe          int                         `json:"baseSpe"`
	ImageURL         string                      `json:"imageUrl,omitempty"`
	TopNature        string                      `json:"topNature,omitempty"`
	TopNatureSpeDir  string                      `json:"topNatureSpeDir"` // "up" | "neutral" | "down"
	PlusNaturePct    float64                     `json:"plusNaturePct"`
	NeutralNaturePct float64                     `json:"neutralNaturePct"`
	MinusNaturePct   float64                     `json:"minusNaturePct"`
	TopSpreads       []ChampionsSpeedMetaSpread  `json:"topSpreads"`
	ScarfPct         float64                     `json:"scarfPct,omitempty"`
	BoosterPct       float64                     `json:"boosterPct,omitempty"`
	IronBallPct      float64                     `json:"ironBallPct,omitempty"`
	SpeedAbilities   []ChampionsSpeedMetaAbility `json:"speedAbilities,omitempty"`
	// Populated when resolved from a Mega Stone / Primal Orb held item in usage data.
	ResolvedItemName string  `json:"resolvedItemName,omitempty"`
	ItemUsagePct     float64 `json:"itemUsagePct,omitempty"`
	IsSecondaryForm  bool    `json:"isSecondaryForm,omitempty"`
}

type speedMetaBatchData struct {
	pokeMap         map[int]pokemonBasicRow
	formByID        map[int]store.PokemonFormModel
	itemFormMap     map[itemFormLookupKey][]store.PokemonFormModel
	existingFormIDs map[int]bool
	itemMap         map[int]itemBasicRow
	itemNameByID    map[int]string
	abilityNameByID map[int]string
	naturesByUID    map[int][]store.ChampionsUsageNatureModel
	spreadsByUID    map[int][]store.ChampionsUsageEvSpreadModel
	itemsByUID      map[int][]store.ChampionsUsageItemModel
	abilitiesByUID  map[int][]store.ChampionsUsageAbilityModel
}

// GetChampionsSpeedMeta returns real-world speed distributions (natures, Speed SP spreads,
// speed items, speed abilities) for top ranked forms in a Champions season.
// Always caches the full top-MaxSpeedMetaLimit snapshot per (seasonID, format) behind singleflight
// so varying limit parameters share one warm snapshot.
func (s *Service) GetChampionsSpeedMeta(ctx context.Context, seasonID int, format string, limit int) ([]ChampionsSpeedMetaEntry, error) {
	if format == "" {
		format = "double"
	}
	if limit <= 0 {
		limit = DefaultSpeedMetaLimit
	} else if limit > MaxSpeedMetaLimit {
		limit = MaxSpeedMetaLimit
	}

	cacheKey := fmt.Sprintf("speedmeta:%d:%s", seasonID, format)
	if cached, ok := s.speedMetaCache.Get(cacheKey); ok {
		return sliceSpeedMetaByRankLimit(cached, limit), nil
	}

	ch := s.speedMetaGroup.DoChan(cacheKey, func() (any, error) {
		if cached, ok := s.speedMetaCache.Get(cacheKey); ok {
			return cached, nil
		}
		flightCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		return s.fetchChampionsSpeedMetaUncached(flightCtx, cacheKey, seasonID, format)
	})

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-ch:
		if res.Err != nil {
			return nil, res.Err
		}
		all := res.Val.([]ChampionsSpeedMetaEntry)
		return sliceSpeedMetaByRankLimit(all, limit), nil
	}
}

// sliceSpeedMetaByRankLimit keeps entries belonging to the top `limit` primary ranked slots
// (preserving split secondary Mega forms attached to those ranked species).
func sliceSpeedMetaByRankLimit(all []ChampionsSpeedMetaEntry, limit int) []ChampionsSpeedMetaEntry {
	if len(all) == 0 {
		return make([]ChampionsSpeedMetaEntry, 0)
	}
	out := make([]ChampionsSpeedMetaEntry, 0, min(len(all), limit+8))
	primaryCount := 0
	for _, entry := range all {
		if !entry.IsSecondaryForm {
			if primaryCount >= limit {
				break
			}
			primaryCount++
		}
		out = append(out, entry)
	}
	return out
}

func (s *Service) loadSpeedMetaBatchData(ctx context.Context, usageRows []store.ChampionsUsagePokemonModel) (*speedMetaBatchData, error) {
	usageIDs := make([]int, 0, len(usageRows))
	pids := make([]int, 0, len(usageRows))
	existingFormIDs := make(map[int]bool, len(usageRows))
	for _, r := range usageRows {
		if r.ID > 0 {
			usageIDs = append(usageIDs, r.ID)
		}
		if r.PokemonID > 0 {
			pids = append(pids, r.PokemonID)
		}
		if r.FormID > 0 {
			existingFormIDs[r.FormID] = true
		}
	}

	// Wave 1: batch load base entities, sibling forms, and usage child tables concurrently
	// (bounded to 4 goroutines to respect the 1C1G PostgreSQL connection pool budget).
	var (
		pokeMap         map[int]pokemonBasicRow
		allSpeciesForms []store.PokemonFormModel
		natureRows      []store.ChampionsUsageNatureModel
		spreadRows      []store.ChampionsUsageEvSpreadModel
		itemRows        []store.ChampionsUsageItemModel
		abilityRows     []store.ChampionsUsageAbilityModel
	)
	g1, gctx1 := errgroup.WithContext(ctx)
	g1.SetLimit(4)
	g1.Go(func() error {
		var err error
		pokeMap, err = s.pokemonMapByID(gctx1, pids)
		return err
	})
	g1.Go(func() error {
		var err error
		allSpeciesForms, err = s.store.ListFormsByPokemonIDs(gctx1, pids)
		return err
	})
	g1.Go(func() error {
		var err error
		natureRows, err = s.store.ListChampionsUsageNaturesByUsageIDs(gctx1, usageIDs)
		return err
	})
	g1.Go(func() error {
		var err error
		spreadRows, err = s.store.ListChampionsUsageEvSpreadsByUsageIDs(gctx1, usageIDs)
		return err
	})
	g1.Go(func() error {
		var err error
		itemRows, err = s.store.ListChampionsUsageItemsByUsageIDs(gctx1, usageIDs)
		return err
	})
	g1.Go(func() error {
		var err error
		abilityRows, err = s.store.ListChampionsUsageAbilitiesByUsageIDs(gctx1, usageIDs)
		return err
	})
	if err := g1.Wait(); err != nil {
		return nil, err
	}

	itemIDs := make([]int, 0, len(itemRows))
	for _, r := range itemRows {
		if r.ItemID > 0 {
			itemIDs = append(itemIDs, r.ItemID)
		}
	}
	abilityIDs := make([]int, 0, len(abilityRows))
	for _, r := range abilityRows {
		if r.AbilityID > 0 {
			abilityIDs = append(abilityIDs, r.AbilityID)
		}
	}

	// Wave 2: resolve item and ability dictionaries concurrently.
	var (
		itemMap       map[int]itemBasicRow
		abilityModels []store.AbilityModel
	)
	g2, gctx2 := errgroup.WithContext(ctx)
	g2.Go(func() error {
		var err error
		itemMap, err = s.itemMapByID(gctx2, itemIDs)
		return err
	})
	g2.Go(func() error {
		var err error
		abilityModels, err = s.store.FindAbilitiesByIDs(gctx2, abilityIDs)
		return err
	})
	if err := g2.Wait(); err != nil {
		return nil, err
	}

	formByID := make(map[int]store.PokemonFormModel, len(allSpeciesForms))
	itemFormMap := make(map[itemFormLookupKey][]store.PokemonFormModel)
	for _, fm := range allSpeciesForms {
		formByID[fm.ID] = fm
		if isSpeedMetaSwitchableForm(fm) {
			key := itemFormLookupKey{pokemonID: fm.PokemonID, itemID: *fm.RequiredItemID}
			itemFormMap[key] = append(itemFormMap[key], fm)
		}
	}

	itemNameByID := make(map[int]string, len(itemMap))
	for id, it := range itemMap {
		itemNameByID[id] = it.NameZh
	}
	abilityNameByID := make(map[int]string, len(abilityModels))
	for _, a := range abilityModels {
		abilityNameByID[a.ID] = a.NameZh
	}

	naturesByUID := make(map[int][]store.ChampionsUsageNatureModel, len(usageRows))
	for _, r := range natureRows {
		naturesByUID[r.UsagePokemonID] = append(naturesByUID[r.UsagePokemonID], r)
	}
	spreadsByUID := make(map[int][]store.ChampionsUsageEvSpreadModel, len(usageRows))
	for _, r := range spreadRows {
		spreadsByUID[r.UsagePokemonID] = append(spreadsByUID[r.UsagePokemonID], r)
	}
	itemsByUID := make(map[int][]store.ChampionsUsageItemModel, len(usageRows))
	for _, r := range itemRows {
		itemsByUID[r.UsagePokemonID] = append(itemsByUID[r.UsagePokemonID], r)
	}
	abilitiesByUID := make(map[int][]store.ChampionsUsageAbilityModel, len(usageRows))
	for _, r := range abilityRows {
		abilitiesByUID[r.UsagePokemonID] = append(abilitiesByUID[r.UsagePokemonID], r)
	}

	return &speedMetaBatchData{
		pokeMap:         pokeMap,
		formByID:        formByID,
		itemFormMap:     itemFormMap,
		existingFormIDs: existingFormIDs,
		itemMap:         itemMap,
		itemNameByID:    itemNameByID,
		abilityNameByID: abilityNameByID,
		naturesByUID:    naturesByUID,
		spreadsByUID:    spreadsByUID,
		itemsByUID:      itemsByUID,
		abilitiesByUID:  abilitiesByUID,
	}, nil
}

func (s *Service) fetchChampionsSpeedMetaUncached(ctx context.Context, cacheKey string, seasonID int, format string) ([]ChampionsSpeedMetaEntry, error) {
	usageRows, err := s.store.ListChampionsUsagePokemonTop(ctx, seasonID, format, MaxSpeedMetaLimit)
	if err != nil {
		return nil, err
	}
	if len(usageRows) == 0 {
		empty := make([]ChampionsSpeedMetaEntry, 0)
		if s.isKnownChampionsSeason(ctx, seasonID) {
			s.speedMetaCache.Set(cacheKey, empty)
		}
		return empty, nil
	}

	batch, err := s.loadSpeedMetaBatchData(ctx, usageRows)
	if err != nil {
		return nil, err
	}

	// Pre-resolve all effective forms (including primary Mega switch & secondary >=30% Mega splits)
	// so stats, images, and Mega abilities can all be loaded in a single batch IN pass.
	type plannedRow struct {
		usage store.ChampionsUsagePokemonModel
		poke  pokemonBasicRow
		res   resolvedSpeedMetaForm
	}
	planned := make([]plannedRow, 0, len(usageRows)+16)
	targetFormIDs := make([]int, 0, len(usageRows)+16)
	switchedFormIDs := make([]int, 0, 16)
	emittedFormIDs := make(map[int]bool, len(usageRows)+16)

	for _, r := range usageRows {
		p, okP := batch.pokeMap[r.PokemonID]
		baseForm, okF := batch.formByID[r.FormID]
		if !okP || !okF {
			continue
		}
		resolvedList := resolveSpeedMetaForms(
			baseForm,
			batch.itemsByUID[r.ID],
			batch.itemFormMap,
			batch.itemNameByID,
			batch.existingFormIDs,
			emittedFormIDs,
		)
		for _, rf := range resolvedList {
			planned = append(planned, plannedRow{usage: r, poke: p, res: rf})
			targetFormIDs = append(targetFormIDs, rf.form.ID)
			if rf.fromItemSwitch {
				switchedFormIDs = append(switchedFormIDs, rf.form.ID)
			}
		}
	}

	// Wave 3: batch load effective form stats, images, and switched-form abilities concurrently.
	var (
		statsMap           map[int]*StatBlock
		imgMap             map[int]*ImageAsset
		switchedAbilityMap map[int]*formAbilityAgg
	)
	g3, gctx3 := errgroup.WithContext(ctx)
	g3.Go(func() error {
		var err error
		statsMap, err = s.championsFormStatsMap(gctx3, targetFormIDs)
		return err
	})
	g3.Go(func() error {
		var err error
		imgMap, err = s.officialImagesMap(gctx3, targetFormIDs)
		return err
	})
	if len(switchedFormIDs) > 0 {
		g3.Go(func() error {
			var err error
			switchedAbilityMap, err = s.championsFormAbilitiesMap(gctx3, switchedFormIDs)
			return err
		})
	}
	if err := g3.Wait(); err != nil {
		return nil, err
	}

	entries := make([]ChampionsSpeedMetaEntry, 0, len(planned))
	for _, pl := range planned {
		st := statsMap[pl.res.form.ID]
		if st == nil || st.Spe <= 0 {
			continue
		}
		entries = append(entries, buildSpeedMetaEntry(
			pl.usage,
			pl.poke,
			pl.res,
			st.Spe,
			imgMap[pl.res.form.ID],
			batch,
			switchedAbilityMap[pl.res.form.ID],
		))
	}

	s.speedMetaCache.Set(cacheKey, entries)
	return entries, nil
}
