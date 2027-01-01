package service

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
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

var speedMetaTrackedAbilities = map[string]bool{
	"叶绿素":  true,
	"悠游自如": true,
	"拨沙":   true,
	"拨雪":   true,
	"冲浪之尾": true,
	"轻装":   true,
	"飞毛腿":  true,
	"古代活性": true,
	"夸克充能": true,
	"慢启动":  true,
	"加速":   true,
}

var speedMetaIronBallItems = map[string]bool{
	"黑色铁球": true,
	"矫正背心": true,
	"力量负重": true,
	"力量护腕": true,
	"力量腰带": true,
	"力量镜":  true,
	"力量束带": true,
	"力量护踝": true,
}

func roundUsagePct(v float64) float64 {
	return math.Round(v*10) / 10
}

type itemFormLookupKey struct {
	pokemonID int
	itemID    int
}

type resolvedSpeedMetaForm struct {
	form             store.PokemonFormModel
	resolvedItemName string
	itemUsagePct     float64
	isSecondary      bool
	fromItemSwitch   bool
}

func extractParenVariant(s string) string {
	for _, pair := range [][2]string{{"（", "）"}, {"(", ")"}} {
		start := strings.Index(s, pair[0])
		if start < 0 {
			continue
		}
		rest := s[start+len(pair[0]):]
		if end := strings.Index(rest, pair[1]); end > 0 {
			return strings.TrimSpace(rest[:end])
		}
	}
	return ""
}

// pickItemFormCandidate chooses the exact item-triggered form corresponding to `baseForm`
// when multiple forms share one required item (e.g. Tatsugiri Curly/Droopy/Stretchy Mega,
// Magearna Default/Original Mega, Meowstic Male/Female Mega).
func pickItemFormCandidate(candidates []store.PokemonFormModel, baseForm store.PokemonFormModel) (store.PokemonFormModel, bool) {
	if len(candidates) == 0 {
		return store.PokemonFormModel{}, false
	}
	if len(candidates) == 1 {
		return candidates[0], true
	}

	srcType := strings.ToLower(strings.TrimSpace(baseForm.FormType))
	isDefault := baseForm.IsDefault != 0 || srcType == "" || srcType == "default"

	if isDefault {
		for _, c := range candidates {
			if strings.ToLower(strings.TrimSpace(c.FormType)) == "mega" {
				return c, true
			}
		}
		for _, c := range candidates {
			ft := strings.ToLower(strings.TrimSpace(c.FormType))
			if ft == "curly-mega" || strings.Contains(c.NameZh, "上弓姿势") {
				return c, true
			}
		}
		return candidates[0], true
	}

	for _, c := range candidates {
		ft := strings.ToLower(strings.TrimSpace(c.FormType))
		if ft == srcType+"-mega" || strings.HasPrefix(ft, srcType+"-") {
			return c, true
		}
	}
	if srcType == "female" {
		for _, c := range candidates {
			ft := strings.ToLower(strings.TrimSpace(c.FormType))
			if ft == "f-mega" || strings.HasPrefix(ft, "f-") || strings.Contains(ft, "female") {
				return c, true
			}
		}
	}
	srcName := baseForm.NameZh
	if baseForm.DisplayNameZh != nil && *baseForm.DisplayNameZh != "" {
		srcName = *baseForm.DisplayNameZh
	}
	if variant := extractParenVariant(srcName); variant != "" {
		for _, c := range candidates {
			candName := c.NameZh
			if c.DisplayNameZh != nil && *c.DisplayNameZh != "" {
				candName += " " + *c.DisplayNameZh
			}
			if strings.Contains(candName, variant) {
				return c, true
			}
		}
	}
	return candidates[0], true
}

// resolveSpeedMetaForms determines which battle form(s) a usage row should expose in speed tiers:
//   - If the #1 held item matches an item-bound form's required_item_id for the same species
//     (and that form isn't already listed separately), switch the primary entry to that form.
//   - Supports multi-form species sharing a single Mega Stone (e.g. Tatsugiri Curly/Droopy/Stretchy,
//     Magearna Default/Original) and non-default base forms (e.g. Eternal Flower Floette).
//   - Additionally, any non-#1 held item matching a distinct item-bound form with usage >= 30%
//     splits out a secondary entry so both base and Mega or dual Mega X/Y appear accurately.
func resolveSpeedMetaForms(
	baseForm store.PokemonFormModel,
	usageItems []store.ChampionsUsageItemModel,
	itemFormMap map[itemFormLookupKey][]store.PokemonFormModel,
	itemNameByID map[int]string,
	existingFormIDs map[int]bool,
	emittedFormIDs map[int]bool,
) []resolvedSpeedMetaForm {
	isBoundForm := baseForm.RequiredItemID != nil && *baseForm.RequiredItemID > 0
	if isBoundForm || len(usageItems) == 0 {
		if emittedFormIDs[baseForm.ID] {
			return nil
		}
		emittedFormIDs[baseForm.ID] = true
		return []resolvedSpeedMetaForm{{form: baseForm}}
	}

	var out []resolvedSpeedMetaForm
	primarySwitched := false

	// 1. Check #1 held item for primary item-bound form switch
	topItem := usageItems[0]
	if target, ok := pickItemFormCandidate(itemFormMap[itemFormLookupKey{pokemonID: baseForm.PokemonID, itemID: topItem.ItemID}], baseForm); ok &&
		target.ID != baseForm.ID &&
		!existingFormIDs[target.ID] &&
		!emittedFormIDs[target.ID] {
		emittedFormIDs[target.ID] = true
		out = append(out, resolvedSpeedMetaForm{
			form:             target,
			resolvedItemName: itemNameByID[topItem.ItemID],
			itemUsagePct:     roundUsagePct(topItem.Percentage),
			isSecondary:      false,
			fromItemSwitch:   true,
		})
		primarySwitched = true
	}

	if !primarySwitched && !emittedFormIDs[baseForm.ID] {
		emittedFormIDs[baseForm.ID] = true
		out = append(out, resolvedSpeedMetaForm{form: baseForm})
	}

	// 2. Split out secondary high-usage (>= 30%) item-bound forms (e.g. #2 Mega Stone or dual Mega X/Y)
	for i := 1; i < len(usageItems); i++ {
		it := usageItems[i]
		if it.Percentage < secondaryItemFormThresholdPct {
			continue
		}
		target, ok := pickItemFormCandidate(itemFormMap[itemFormLookupKey{pokemonID: baseForm.PokemonID, itemID: it.ItemID}], baseForm)
		if !ok || target.ID == baseForm.ID || existingFormIDs[target.ID] || emittedFormIDs[target.ID] {
			continue
		}
		emittedFormIDs[target.ID] = true
		out = append(out, resolvedSpeedMetaForm{
			form:             target,
			resolvedItemName: itemNameByID[it.ItemID],
			itemUsagePct:     roundUsagePct(it.Percentage),
			isSecondary:      true,
			fromItemSwitch:   true,
		})
	}

	return out
}

// isSpeedMetaSwitchableForm checks whether a non-default form is activated by a bound held item
// (Mega Stones, Primal Orbs, Rusted Sword/Shield, Griseous/Adamant/Lustrous Orbs, Ogerpon Masks, etc.).
func isSpeedMetaSwitchableForm(fm store.PokemonFormModel) bool {
	return fm.IsDefault == 0 && fm.RequiredItemID != nil && *fm.RequiredItemID > 0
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

func (s *Service) fetchChampionsSpeedMetaUncached(ctx context.Context, cacheKey string, seasonID int, format string) ([]ChampionsSpeedMetaEntry, error) {
	usageRows, err := s.store.ListChampionsUsagePokemonTop(ctx, seasonID, format, MaxSpeedMetaLimit)
	if err != nil {
		return nil, err
	}
	if len(usageRows) == 0 {
		empty := make([]ChampionsSpeedMetaEntry, 0)
		s.speedMetaCache.Set(cacheKey, empty)
		return empty, nil
	}

	usageIDs := make([]int, 0, len(usageRows))
	pids := make([]int, 0, len(usageRows))
	baseFormIDs := make([]int, 0, len(usageRows))
	existingFormIDs := make(map[int]bool, len(usageRows))
	for _, r := range usageRows {
		if r.ID > 0 {
			usageIDs = append(usageIDs, r.ID)
		}
		if r.PokemonID > 0 {
			pids = append(pids, r.PokemonID)
		}
		if r.FormID > 0 {
			baseFormIDs = append(baseFormIDs, r.FormID)
			existingFormIDs[r.FormID] = true
		}
	}

	// Batch load base entities + all sibling forms (for Mega/Primal required_item_id resolution)
	pokeMap, err := s.pokemonMapByID(ctx, pids)
	if err != nil {
		return nil, err
	}
	allSpeciesForms, err := s.store.ListFormsByPokemonIDs(ctx, pids)
	if err != nil {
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

	// Batch load usage child tables
	natureRows, err := s.store.ListChampionsUsageNaturesByUsageIDs(ctx, usageIDs)
	if err != nil {
		return nil, err
	}
	spreadRows, err := s.store.ListChampionsUsageEvSpreadsByUsageIDs(ctx, usageIDs)
	if err != nil {
		return nil, err
	}
	itemRows, err := s.store.ListChampionsUsageItemsByUsageIDs(ctx, usageIDs)
	if err != nil {
		return nil, err
	}
	abilityRows, err := s.store.ListChampionsUsageAbilitiesByUsageIDs(ctx, usageIDs)
	if err != nil {
		return nil, err
	}

	itemIDs := make([]int, 0, len(itemRows))
	for _, r := range itemRows {
		if r.ItemID > 0 {
			itemIDs = append(itemIDs, r.ItemID)
		}
	}
	itemMap, err := s.itemMapByID(ctx, itemIDs)
	if err != nil {
		return nil, err
	}
	itemNameByID := make(map[int]string, len(itemMap))
	for id, it := range itemMap {
		itemNameByID[id] = it.NameZh
	}

	abilityIDs := make([]int, 0, len(abilityRows))
	for _, r := range abilityRows {
		if r.AbilityID > 0 {
			abilityIDs = append(abilityIDs, r.AbilityID)
		}
	}
	abilityModels, err := s.store.FindAbilitiesByIDs(ctx, abilityIDs)
	if err != nil {
		return nil, err
	}
	abilityNameByID := make(map[int]string, len(abilityModels))
	for _, a := range abilityModels {
		abilityNameByID[a.ID] = a.NameZh
	}

	// Group child rows by usage_pokemon_id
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

	// Pre-resolve all effective forms (including primary Mega switch & secondary >=30% Mega splits)
	// so stats, images, and Mega abilities can all be loaded in a single batch IN pass.
	type plannedRow struct {
		usage store.ChampionsUsagePokemonModel
		poke  pokemonBasicRow
		res   resolvedSpeedMetaForm
	}
	planned := make([]plannedRow, 0, len(usageRows)+16)
	targetFormIDs := make([]int, 0, len(baseFormIDs)+16)
	switchedFormIDs := make([]int, 0, 16)
	emittedFormIDs := make(map[int]bool, len(usageRows)+16)

	for _, r := range usageRows {
		p, okP := pokeMap[r.PokemonID]
		baseForm, okF := formByID[r.FormID]
		if !okP || !okF {
			continue
		}
		resolvedList := resolveSpeedMetaForms(
			baseForm,
			itemsByUID[r.ID],
			itemFormMap,
			itemNameByID,
			existingFormIDs,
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

	statsMap, err := s.currentFormStatsMap(ctx, targetFormIDs)
	if err != nil {
		return nil, err
	}
	imgMap, err := s.officialImagesMap(ctx, targetFormIDs)
	if err != nil {
		return nil, err
	}
	var switchedAbilityMap map[int]*formAbilityAgg
	if len(switchedFormIDs) > 0 {
		switchedAbilityMap, err = s.currentFormAbilitiesMap(ctx, switchedFormIDs)
		if err != nil {
			return nil, err
		}
	}

	entries := make([]ChampionsSpeedMetaEntry, 0, len(planned))
	for _, pl := range planned {
		r := pl.usage
		p := pl.poke
		f := pl.res.form
		st := statsMap[f.ID]
		if st == nil || st.Spe <= 0 {
			continue
		}

		// Aggregate speed nature direction distribution
		var plusPct, neutralPct, minusPct float64
		topNature := ""
		topNatureDir := "neutral"
		for i, nr := range naturesByUID[r.ID] {
			nd, ok := utils.NatureDefs[nr.NatureID]
			dir := "neutral"
			if ok {
				if nd.UpStatID == 6 {
					dir = "up"
					plusPct += nr.Percentage
				} else if nd.DownStatID == 6 {
					dir = "down"
					minusPct += nr.Percentage
				} else {
					neutralPct += nr.Percentage
				}
			} else {
				neutralPct += nr.Percentage
			}
			if i == 0 {
				if ok {
					topNature = nd.NameZh
				}
				topNatureDir = dir
			}
		}

		// Collapse spreads sharing the same Speed SP
		speBuckets := make(map[int]float64)
		for _, sr := range spreadsByUID[r.ID] {
			speBuckets[sr.Spe] += sr.Percentage
		}
		topSpreads := make([]ChampionsSpeedMetaSpread, 0, len(speBuckets))
		for spe, pct := range speBuckets {
			topSpreads = append(topSpreads, ChampionsSpeedMetaSpread{
				Spe:   spe,
				Usage: roundUsagePct(pct),
			})
		}
		sort.Slice(topSpreads, func(i, j int) bool {
			if topSpreads[i].Usage != topSpreads[j].Usage {
				return topSpreads[i].Usage > topSpreads[j].Usage
			}
			return topSpreads[i].Spe > topSpreads[j].Spe
		})
		if len(topSpreads) > 3 {
			topSpreads = topSpreads[:3]
		}

		// Mega/Primal forms must hold their required stone, so Scarf/Booster/Iron Ball cannot apply.
		isBoundItemForm := pl.res.fromItemSwitch || (f.RequiredItemID != nil && *f.RequiredItemID > 0)
		var scarfPct, boosterPct, ironBallPct float64
		if !isBoundItemForm {
			for _, ir := range itemsByUID[r.ID] {
				it, ok := itemMap[ir.ItemID]
				if !ok {
					continue
				}
				switch {
				case it.NameZh == "讲究围巾":
					scarfPct += ir.Percentage
				case it.NameZh == "驱劲能量":
					boosterPct += ir.Percentage
				case speedMetaIronBallItems[it.NameZh]:
					ironBallPct += ir.Percentage
				}
			}
		}

		// Speed abilities: for switched Mega/Primal forms, inspect the target form's own abilities
		// instead of inheriting pre-Mega usage abilities (e.g. Mega Venusaur loses Chlorophyll;
		// Mega Swampert gains Swift Swim).
		var speedAbs []ChampionsSpeedMetaAbility
		if pl.res.fromItemSwitch {
			if agg := switchedAbilityMap[f.ID]; agg != nil {
				seenAb := make(map[string]bool)
				for _, name := range agg.Abilities {
					if speedMetaTrackedAbilities[name] && !seenAb[name] {
						seenAb[name] = true
						speedAbs = append(speedAbs, ChampionsSpeedMetaAbility{NameZh: name, Usage: 100})
					}
				}
				if agg.Hidden != "" && speedMetaTrackedAbilities[agg.Hidden] && !seenAb[agg.Hidden] {
					speedAbs = append(speedAbs, ChampionsSpeedMetaAbility{NameZh: agg.Hidden, Usage: 100})
				}
			}
		} else {
			for _, ar := range abilitiesByUID[r.ID] {
				name := abilityNameByID[ar.AbilityID]
				if !speedMetaTrackedAbilities[name] || ar.Percentage <= 0 {
					continue
				}
				speedAbs = append(speedAbs, ChampionsSpeedMetaAbility{
					NameZh: name,
					Usage:  roundUsagePct(ar.Percentage),
				})
			}
			sort.Slice(speedAbs, func(i, j int) bool {
				return speedAbs[i].Usage > speedAbs[j].Usage
			})
		}

		var imgURL string
		if img := imgMap[f.ID]; img != nil {
			imgURL = img.URL
		}
		var formName string
		if f.IsDefault == 0 {
			if f.DisplayNameZh != nil && *f.DisplayNameZh != "" {
				formName = *f.DisplayNameZh
			} else {
				formName = f.NameZh
			}
		}

		entries = append(entries, ChampionsSpeedMetaEntry{
			PokemonID:        p.ID,
			FormID:           f.ID,
			DexNumber:        p.DexNumber,
			NameZh:           p.NameZh,
			FormName:         formName,
			UsageRank:        r.Rank,
			BaseSpe:          st.Spe,
			ImageURL:         imgURL,
			TopNature:        topNature,
			TopNatureSpeDir:  topNatureDir,
			PlusNaturePct:    roundUsagePct(plusPct),
			NeutralNaturePct: roundUsagePct(neutralPct),
			MinusNaturePct:   roundUsagePct(minusPct),
			TopSpreads:       topSpreads,
			ScarfPct:         roundUsagePct(scarfPct),
			BoosterPct:       roundUsagePct(boosterPct),
			IronBallPct:      roundUsagePct(ironBallPct),
			SpeedAbilities:   speedAbs,
			ResolvedItemName: pl.res.resolvedItemName,
			ItemUsagePct:     pl.res.itemUsagePct,
			IsSecondaryForm:  pl.res.isSecondary,
		})
	}

	s.speedMetaCache.Set(cacheKey, entries)
	return entries, nil
}
