package service

import (
	"math"
	"sort"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
)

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

func aggregateSpeedNatureDistribution(natures []store.ChampionsUsageNatureModel) (topNature, topDir string, plusPct, neutralPct, minusPct float64) {
	topDir = "neutral"
	for i, nr := range natures {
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
			topDir = dir
		}
	}
	return topNature, topDir, plusPct, neutralPct, minusPct
}

func aggregateTopSpeedSpreads(spreads []store.ChampionsUsageEvSpreadModel) []ChampionsSpeedMetaSpread {
	speBuckets := make(map[int]float64)
	for _, sr := range spreads {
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
	return topSpreads
}

// aggregateSpeedItemPcts summarizes Choice Scarf, Booster Energy, and Iron Ball-like shares.
// Mega/Primal forms must hold their required stone, so these speed items cannot apply.
func aggregateSpeedItemPcts(
	isBoundItemForm bool,
	usageItems []store.ChampionsUsageItemModel,
	itemMap map[int]itemBasicRow,
) (scarfPct, boosterPct, ironBallPct float64) {
	if isBoundItemForm {
		return 0, 0, 0
	}
	for _, ir := range usageItems {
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
	return scarfPct, boosterPct, ironBallPct
}

// aggregateSpeedAbilities returns tracked speed-modifying abilities for an entry.
// For switched Mega/Primal forms, inspect the target form's own abilities instead of inheriting
// pre-Mega usage abilities (e.g. Mega Venusaur loses Chlorophyll; Mega Swampert gains Swift Swim).
func aggregateSpeedAbilities(
	fromItemSwitch bool,
	switchedAgg *formAbilityAgg,
	usageAbilities []store.ChampionsUsageAbilityModel,
	abilityNameByID map[int]string,
) []ChampionsSpeedMetaAbility {
	var speedAbs []ChampionsSpeedMetaAbility
	if fromItemSwitch {
		if switchedAgg == nil {
			return nil
		}
		seenAb := make(map[string]bool)
		for _, name := range switchedAgg.Abilities {
			if speedMetaTrackedAbilities[name] && !seenAb[name] {
				seenAb[name] = true
				speedAbs = append(speedAbs, ChampionsSpeedMetaAbility{NameZh: name, Usage: 100})
			}
		}
		if switchedAgg.Hidden != "" && speedMetaTrackedAbilities[switchedAgg.Hidden] && !seenAb[switchedAgg.Hidden] {
			speedAbs = append(speedAbs, ChampionsSpeedMetaAbility{NameZh: switchedAgg.Hidden, Usage: 100})
		}
		return speedAbs
	}

	for _, ar := range usageAbilities {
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
	return speedAbs
}

func buildSpeedMetaEntry(
	usage store.ChampionsUsagePokemonModel,
	poke pokemonBasicRow,
	res resolvedSpeedMetaForm,
	baseSpe int,
	img *ImageAsset,
	batch *speedMetaBatchData,
	switchedAgg *formAbilityAgg,
) ChampionsSpeedMetaEntry {
	f := res.form
	topNature, topNatureDir, plusPct, neutralPct, minusPct := aggregateSpeedNatureDistribution(batch.naturesByUID[usage.ID])
	topSpreads := aggregateTopSpeedSpreads(batch.spreadsByUID[usage.ID])
	isBoundItemForm := res.fromItemSwitch || (f.RequiredItemID != nil && *f.RequiredItemID > 0)
	scarfPct, boosterPct, ironBallPct := aggregateSpeedItemPcts(isBoundItemForm, batch.itemsByUID[usage.ID], batch.itemMap)
	speedAbs := aggregateSpeedAbilities(res.fromItemSwitch, switchedAgg, batch.abilitiesByUID[usage.ID], batch.abilityNameByID)

	var imgURL string
	if img != nil {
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

	return ChampionsSpeedMetaEntry{
		PokemonID:        poke.ID,
		FormID:           f.ID,
		DexNumber:        poke.DexNumber,
		NameZh:           poke.NameZh,
		FormName:         formName,
		UsageRank:        usage.Rank,
		BaseSpe:          baseSpe,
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
		ResolvedItemName: res.resolvedItemName,
		ItemUsagePct:     res.itemUsagePct,
		IsSecondaryForm:  res.isSecondary,
	}
}
