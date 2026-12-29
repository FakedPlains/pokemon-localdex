package service

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/battle"
)

func formatFloatCompact(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func getWeatherEffect(weather, moveType string) string {
	switch weather {
	case "Sun", "Harsh Sunshine":
		if moveType == "Fire" {
			return "boost"
		}
		if moveType == "Water" {
			return "reduce"
		}
	case "Rain", "Heavy Rain":
		if moveType == "Water" {
			return "boost"
		}
		if moveType == "Fire" {
			return "reduce"
		}
	}
	return "neutral"
}

func getTerrainEffect(terrain, moveType string) string {
	switch terrain {
	case "Electric":
		if moveType == "Electric" {
			return "boost"
		}
	case "Grassy":
		if moveType == "Grass" {
			return "boost"
		}
		if moveType == "Ground" {
			return "reduce"
		}
	case "Psychic":
		if moveType == "Psychic" {
			return "boost"
		}
	case "Misty":
		if moveType == "Dragon" {
			return "reduce"
		}
	}
	return "neutral"
}

func formatModifierValue(mod *damageModifierInfo) string {
	if mod.EffectType == effectTypeStatMultiply && mod.AffectedStat != nil {
		label := firstNonEmpty(battleStatLabels[*mod.AffectedStat], "能力")
		return fmt.Sprintf("%s×%s", label, formatFloatCompact(mod.Value))
	}
	return fmt.Sprintf("×%s", formatFloatCompact(mod.Value))
}

func pushModifierFactor(factors *[]DamageFactor, mod *damageModifierInfo, name, defaultEffect, category, side string) {
	var value string
	effect := defaultEffect
	if mod != nil && mod.Value != 1 {
		value = formatModifierValue(mod)
		// Defense/SpD stat multiplier on defender inverts direction (>1 reduces damage taken).
		isDefenderStat := side == "defender" && mod.EffectType == effectTypeStatMultiply
		if (mod.Value > 1) != isDefenderStat {
			effect = "boost"
		} else {
			effect = "reduce"
		}
	}
	*factors = append(*factors, DamageFactor{
		Name:     name,
		Effect:   effect,
		Value:    value,
		Category: category,
	})
}

func assembleCalcResult(resp *battle.EngineResponse, rc resolvedCalcContext) *DamageCalcResult {
	rolls := resp.DamageRolls
	if rolls == nil {
		rolls = make([]int, 0)
	}
	return &DamageCalcResult{
		Min:           resp.Min,
		Max:           resp.Max,
		Average:       resp.Average,
		MinPercent:    resp.MinPercent,
		MaxPercent:    resp.MaxPercent,
		DefenderHP:    resp.DefenderHP,
		Description:   resp.Description,
		DescriptionZh: buildChineseDescription(resp, rc),
		DamageRolls:   rolls,
		Breakdown:     buildBreakdown(resp, rc),
	}
}

func buildBreakdown(resp *battle.EngineResponse, rc resolvedCalcContext) DamageBreakdown {
	rawDesc := resp.RawDesc
	factors := make([]DamageFactor, 0, 8)
	moveType := resp.MoveType

	// 1. Type effectiveness
	if resp.TypeEffectiveness != 1 {
		name, effect := "效果不佳", "reduce"
		if resp.TypeEffectiveness > 1 {
			name, effect = "效果拔群", "boost"
		}
		factors = append(factors, DamageFactor{
			Name:     name,
			Effect:   effect,
			Value:    "×" + formatFloatCompact(resp.TypeEffectiveness),
			Category: "type",
		})
	}

	// 2. STAB
	if resp.HasStab {
		factors = append(factors, DamageFactor{
			Name:     "本属性加成",
			Effect:   "boost",
			Value:    stabMultiplier,
			Category: "stab",
		})
	}

	// 3. Weather
	if rawDesc.Weather != "" {
		if we := getWeatherEffect(rawDesc.Weather, moveType); we != "neutral" {
			val := weatherReduce
			if we == "boost" {
				val = weatherBoost
			}
			factors = append(factors, DamageFactor{
				Name:     mapOrKey(weatherEnToZh, rawDesc.Weather),
				Effect:   we,
				Value:    val,
				Category: "weather",
			})
		}
	}

	// 4. Terrain
	if rawDesc.Terrain != "" {
		if te := getTerrainEffect(rawDesc.Terrain, moveType); te != "neutral" {
			val := terrainReduce
			if te == "boost" {
				val = terrainBoost
			}
			factors = append(factors, DamageFactor{
				Name:     mapOrKey(terrainEnToZh, rawDesc.Terrain),
				Effect:   te,
				Value:    val,
				Category: "terrain",
			})
		}
	}

	// 5-8. Abilities & items
	if rawDesc.AttackerAbility != "" {
		pushModifierFactor(&factors, rc.AbilityMods[rc.AtkAbilityID], firstNonEmpty(rc.AtkAbilityZh, rawDesc.AttackerAbility), "boost", "ability", "attacker")
	}
	if rawDesc.DefenderAbility != "" {
		pushModifierFactor(&factors, rc.AbilityMods[rc.DefAbilityID], firstNonEmpty(rc.DefAbilityZh, rawDesc.DefenderAbility), "reduce", "ability", "defender")
	}
	if rawDesc.AttackerItem != "" {
		pushModifierFactor(&factors, rc.ItemMods[rc.AtkItemID], firstNonEmpty(rc.AtkItemZh, rawDesc.AttackerItem), "boost", "item", "attacker")
	}
	if rawDesc.DefenderItem != "" {
		name := firstNonEmpty(rc.DefItemZh, rawDesc.DefenderItem)
		if _, isBerry := berryResistType[rawDesc.DefenderItem]; isBerry {
			val := "×0.5"
			if rawDesc.DefenderAbility == "Ripen" {
				val = "×0.25"
			}
			factors = append(factors, DamageFactor{Name: name, Effect: "reduce", Value: val, Category: "item"})
		} else {
			pushModifierFactor(&factors, rc.ItemMods[rc.DefItemID], name, "reduce", "item", "defender")
		}
	}

	// 9-10. Burn & Critical
	if rawDesc.IsBurned {
		factors = append(factors, DamageFactor{Name: "烧伤", Effect: "reduce", Value: burnMultiplier, Category: "status"})
	}
	if rawDesc.IsCritical {
		factors = append(factors, DamageFactor{Name: "暴击", Effect: "boost", Value: criticalMultiplier, Category: "critical"})
	}

	// 11. Screens
	screenVal := screenSingles
	if rc.IsDoubles {
		screenVal = screenDoubles
	}
	if rawDesc.IsReflect {
		factors = append(factors, DamageFactor{Name: "反射壁", Effect: "reduce", Value: screenVal, Category: "field"})
	}
	if rawDesc.IsLightScreen {
		factors = append(factors, DamageFactor{Name: "光墙", Effect: "reduce", Value: screenVal, Category: "field"})
	}
	if rawDesc.IsAuroraVeil {
		factors = append(factors, DamageFactor{Name: "极光幕", Effect: "reduce", Value: screenVal, Category: "field"})
	}

	// 12-14. Field boosts, Ruin abilities & Protect
	if rawDesc.IsHelpingHand {
		factors = append(factors, DamageFactor{Name: "帮助", Effect: "boost", Value: helpingHandMultiplier, Category: "field"})
	}
	if rawDesc.IsCharge {
		factors = append(factors, DamageFactor{Name: "充电", Effect: "boost", Value: "×2", Category: "field"})
	}
	if rawDesc.IsFireBoost {
		factors = append(factors, DamageFactor{Name: "引火增益", Effect: "boost", Value: "×1.5", Category: "field"})
	}
	if rawDesc.IsBeadsOfRuin {
		factors = append(factors, DamageFactor{Name: "灾祸之珠", Effect: "boost", Category: "field"})
	}
	if rawDesc.IsSwordOfRuin {
		factors = append(factors, DamageFactor{Name: "灾祸之剑", Effect: "boost", Category: "field"})
	}
	if rawDesc.IsTabletsOfRuin {
		factors = append(factors, DamageFactor{Name: "灾祸之碑", Effect: "reduce", Category: "field"})
	}
	if rawDesc.IsVesselOfRuin {
		factors = append(factors, DamageFactor{Name: "灾祸之鼎", Effect: "reduce", Category: "field"})
	}
	if rawDesc.IsProtected {
		factors = append(factors, DamageFactor{Name: "守住", Effect: "reduce", Value: protectMultiplier, Category: "field"})
	}

	// 15. Attacker Tera
	if rawDesc.AttackerTera != "" {
		factors = append(factors, DamageFactor{
			Name:     fmt.Sprintf("太晶(%s)", mapOrKey(typeEnToZh, rawDesc.AttackerTera)),
			Effect:   "boost",
			Category: "type",
		})
	}

	return DamageBreakdown{
		TypeEffectiveness: resp.TypeEffectiveness,
		Stab:              resp.HasStab,
		Factors:           factors,
	}
}

var (
	reEvDesc       = regexp.MustCompile(`^(\d+\+?)\s*(\w+)$`)
	reGuarNHKO     = regexp.MustCompile(`^guaranteed (\d)HKO`)
	reGuarKOTurns  = regexp.MustCompile(`^guaranteed KO in (\d+) turns`)
	reChanceOHKO   = regexp.MustCompile(`^(?:approx\. )?(\d+\.?\d*)% chance to OHKO`)
	reChanceNHKO   = regexp.MustCompile(`^(?:approx\. )?(\d+\.?\d*)% chance to (\d)HKO`)
	rePossibleNHKO = regexp.MustCompile(`possible (\d)HKO`)
	reMultiSpace   = regexp.MustCompile(` +`)
	reNumBeforeZh  = regexp.MustCompile(`([\d%+])([\p{Han}])`)
	reZhBeforeNum  = regexp.MustCompile(`([\p{Han}])(\d)`)
)

func evDescToZh(evDesc string) string {
	if evDesc == "" {
		return ""
	}
	m := reEvDesc.FindStringSubmatch(evDesc)
	if len(m) != 3 {
		return evDesc
	}
	return m[1] + " " + mapOrKey(statZhMap, m[2])
}

func nToZh(n int) string {
	switch n {
	case 1:
		return "一"
	case 2:
		return "两"
	case 3:
		return "三"
	case 4:
		return "四"
	case 5:
		return "五"
	case 6:
		return "六"
	default:
		return strconv.Itoa(n)
	}
}

func translateKoChance(text string) string {
	if text == "" {
		return ""
	}
	if text == "guaranteed OHKO" {
		return "确定一击必杀"
	}
	if m := reGuarNHKO.FindStringSubmatch(text); len(m) == 2 {
		n, _ := strconv.Atoi(m[1])
		return fmt.Sprintf("确定%s次击杀", nToZh(n))
	}
	if m := reGuarKOTurns.FindStringSubmatch(text); len(m) == 2 {
		return fmt.Sprintf("确定%s回合击杀", m[1])
	}
	if m := reChanceOHKO.FindStringSubmatch(text); len(m) == 2 {
		return fmt.Sprintf("%s%%概率一击必杀", m[1])
	}
	if m := reChanceNHKO.FindStringSubmatch(text); len(m) == 3 {
		n, _ := strconv.Atoi(m[2])
		return fmt.Sprintf("%s%%概率%s次击杀", m[1], nToZh(n))
	}
	if m := rePossibleNHKO.FindStringSubmatch(text); len(m) == 2 {
		n, _ := strconv.Atoi(m[1])
		return fmt.Sprintf("可能%s次击杀", nToZh(n))
	}
	if strings.Contains(text, "not a KO") {
		return "无法击杀"
	}
	return text
}

func formatSignedBoost(boost int) string {
	if boost > 0 {
		return fmt.Sprintf("+%d", boost)
	}
	return strconv.Itoa(boost)
}

func buildChineseDescription(resp *battle.EngineResponse, rc resolvedCalcContext) string {
	rawDesc := resp.RawDesc
	parts := make([]string, 0, 24)

	// Attacker
	if rawDesc.AttackBoost != 0 {
		parts = append(parts, formatSignedBoost(rawDesc.AttackBoost))
	}
	if ev := evDescToZh(rawDesc.AttackEVs); ev != "" {
		parts = append(parts, ev)
	}
	if rawDesc.AttackerItem != "" {
		parts = append(parts, firstNonEmpty(rc.AtkItemZh, rawDesc.AttackerItem))
	}
	if rawDesc.AttackerAbility != "" {
		parts = append(parts, firstNonEmpty(rc.AtkAbilityZh, rawDesc.AttackerAbility))
	}
	if rawDesc.IsBurned {
		parts = append(parts, "烧伤")
	}
	if rawDesc.AttackerTera != "" {
		parts = append(parts, "太晶"+mapOrKey(typeEnToZh, rawDesc.AttackerTera))
	}
	parts = append(parts, firstNonEmpty(rc.AtkNameZh, rawDesc.AttackerName))

	if rawDesc.IsHelpingHand {
		parts = append(parts, "(帮助)")
	}
	if rawDesc.IsCharge {
		parts = append(parts, "(充电)")
	}
	if rawDesc.IsFireBoost {
		parts = append(parts, "(引火)")
	}

	parts = append(parts, "的", firstNonEmpty(rc.MoveNameZh, rawDesc.MoveName))

	moveDetails := make([]string, 0, 2)
	if rawDesc.MoveBP != 0 {
		moveDetails = append(moveDetails, fmt.Sprintf("%d威力", rawDesc.MoveBP))
	}
	if rawDesc.MoveType != "" {
		moveDetails = append(moveDetails, mapOrKey(typeEnToZh, rawDesc.MoveType))
	}
	if len(moveDetails) > 0 {
		parts = append(parts, fmt.Sprintf("(%s)", strings.Join(moveDetails, " ")))
	}
	if rawDesc.Hits != 0 {
		parts = append(parts, fmt.Sprintf("(%d次)", rawDesc.Hits))
	}

	parts = append(parts, "对")

	// Defender
	if rawDesc.DefenseBoost != 0 {
		parts = append(parts, formatSignedBoost(rawDesc.DefenseBoost))
	}
	if hpEv := evDescToZh(rawDesc.HPEVs); hpEv != "" {
		parts = append(parts, hpEv)
	}
	if defEv := evDescToZh(rawDesc.DefenseEVs); defEv != "" {
		parts = append(parts, "/ "+defEv)
	}
	if rawDesc.DefenderItem != "" {
		parts = append(parts, firstNonEmpty(rc.DefItemZh, rawDesc.DefenderItem))
	}
	if rawDesc.DefenderAbility != "" {
		parts = append(parts, firstNonEmpty(rc.DefAbilityZh, rawDesc.DefenderAbility))
	}
	if rawDesc.DefenderTera != "" {
		parts = append(parts, "太晶"+mapOrKey(typeEnToZh, rawDesc.DefenderTera))
	}
	if rawDesc.IsDefenderDynamaxed {
		parts = append(parts, "极巨化")
	}
	if rawDesc.IsProtected {
		parts = append(parts, "守住中")
	}
	parts = append(parts, firstNonEmpty(rc.DefNameZh, rawDesc.DefenderName))

	// Field conditions
	conditions := make([]string, 0, 5)
	if rawDesc.Weather != "" {
		conditions = append(conditions, mapOrKey(weatherEnToZh, rawDesc.Weather))
	}
	if rawDesc.Terrain != "" {
		conditions = append(conditions, mapOrKey(terrainEnToZh, rawDesc.Terrain))
	}
	if rawDesc.IsReflect {
		conditions = append(conditions, "反射壁")
	}
	if rawDesc.IsLightScreen {
		conditions = append(conditions, "光墙")
	}
	if rawDesc.IsAuroraVeil {
		conditions = append(conditions, "极光幕")
	}
	if rawDesc.IsCritical {
		conditions = append(conditions, "暴击")
	}
	if rawDesc.IsWonderRoom {
		conditions = append(conditions, "奇妙空间")
	}
	if len(conditions) > 0 {
		parts = append(parts, fmt.Sprintf("(%s)", strings.Join(conditions, "/")))
	}

	parts = append(parts, ":", fmt.Sprintf("%d-%d", resp.Min, resp.Max),
		fmt.Sprintf("(%s%% - %s%%)", formatFloatCompact(resp.MinPercent), formatFloatCompact(resp.MaxPercent)))

	if koText := translateKoChance(resp.KoText); koText != "" {
		parts = append(parts, "--", koText)
	}

	s := strings.Join(parts, " ")
	s = reMultiSpace.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, " : ", ": ")
	s = strings.ReplaceAll(s, " 的 ", "的")
	s = reNumBeforeZh.ReplaceAllString(s, "$1 $2")
	s = reZhBeforeNum.ReplaceAllString(s, "$1 $2")
	return s
}

// ── Quick Meta Calc N-HKO Evaluation & Aggregation ──

// determineQuickKO mirrors frontend koCalculation.ts N-HKO probability math over 16 damage rolls.
func determineQuickKO(rolls []int, defenderHP int) *QuickDamageKO {
	if len(rolls) == 0 || defenderHP <= 0 {
		return nil
	}
	minRoll, maxRoll := rolls[0], rolls[0]
	for _, r := range rolls[1:] {
		if r < minRoll {
			minRoll = r
		}
		if r > maxRoll {
			maxRoll = r
		}
	}
	if maxRoll <= 0 {
		return nil
	}

	pct100 := 100.0
	nRolls := len(rolls)

	// 1HKO
	if minRoll >= defenderHP {
		return &QuickDamageKO{N: 1, Guaranteed: true, Percent: &pct100}
	}
	if maxRoll >= defenderHP {
		hits := 0
		for _, r := range rolls {
			if r >= defenderHP {
				hits++
			}
		}
		p := float64(hits) / float64(nRolls) * 100
		return &QuickDamageKO{N: 1, Guaranteed: false, Percent: &p}
	}

	// 2HKO
	if minRoll*2 >= defenderHP {
		return &QuickDamageKO{N: 2, Guaranteed: true, Percent: &pct100}
	}
	if maxRoll*2 >= defenderHP {
		hits := 0
		for _, r1 := range rolls {
			for _, r2 := range rolls {
				if r1+r2 >= defenderHP {
					hits++
				}
			}
		}
		p := float64(hits) / float64(nRolls*nRolls) * 100
		return &QuickDamageKO{N: 2, Guaranteed: false, Percent: &p}
	}

	// 3HKO
	if minRoll*3 >= defenderHP {
		return &QuickDamageKO{N: 3, Guaranteed: true, Percent: &pct100}
	}
	if maxRoll*3 >= defenderHP {
		hits := 0
		for _, r1 := range rolls {
			for _, r2 := range rolls {
				for _, r3 := range rolls {
					if r1+r2+r3 >= defenderHP {
						hits++
					}
				}
			}
		}
		p := float64(hits) / float64(nRolls*nRolls*nRolls) * 100
		return &QuickDamageKO{N: 3, Guaranteed: false, Percent: &p}
	}

	// 4HKO
	if minRoll*4 >= defenderHP {
		return &QuickDamageKO{N: 4, Guaranteed: true, Percent: &pct100}
	}
	if maxRoll*4 >= defenderHP {
		return &QuickDamageKO{N: 4, Guaranteed: false, Percent: nil}
	}

	// 5HKO+
	minN := int(math.Ceil(float64(defenderHP) / float64(maxRoll)))
	if minRoll <= 0 {
		return &QuickDamageKO{N: minN, Guaranteed: false, Percent: nil}
	}
	maxN := int(math.Ceil(float64(defenderHP) / float64(minRoll)))
	if minN == maxN {
		return &QuickDamageKO{N: minN, Guaranteed: true, Percent: &pct100}
	}
	return &QuickDamageKO{N: minN, Guaranteed: false, Percent: nil}
}

func describeQuickKO(ko *QuickDamageKO) string {
	if ko == nil {
		return "无法击杀"
	}
	nText := fmt.Sprintf("%dHKO", ko.N)
	if ko.N == 1 {
		nText = "OHKO"
	}
	if ko.Guaranteed {
		return "确定 " + nText
	}
	if ko.Percent != nil {
		return fmt.Sprintf("%s (%.1f%%)", nText, *ko.Percent)
	}
	return nText + " (概率)"
}

func pickBestQuickMove(moves []QuickDamageMoveResult) *QuickDamageMoveResult {
	if len(moves) == 0 {
		return nil
	}
	sorted := make([]QuickDamageMoveResult, len(moves))
	copy(sorted, moves)
	sort.SliceStable(sorted, func(i, j int) bool {
		an, bn := 99, 99
		aGuar, bGuar := false, false
		if sorted[i].KoResult != nil {
			an = sorted[i].KoResult.N
			aGuar = sorted[i].KoResult.Guaranteed
		}
		if sorted[j].KoResult != nil {
			bn = sorted[j].KoResult.N
			bGuar = sorted[j].KoResult.Guaranteed
		}
		if an != bn {
			return an < bn
		}
		if aGuar != bGuar {
			return aGuar
		}
		return sorted[i].MaxPercent > sorted[j].MaxPercent
	})
	best := sorted[0]
	return &best
}

func computeQuickSummary(mode string, rows []QuickDamageRow) (string, QuickDamageSummaryCounts) {
	var counts QuickDamageSummaryCounts
	if mode == "atk" {
		for _, row := range rows {
			if row.Best == nil || row.Best.KoResult == nil {
				continue
			}
			ko := row.Best.KoResult
			if ko.N == 1 && ko.Guaranteed {
				counts.OHKO++
			} else if ko.N == 1 {
				counts.Probable++
			} else if ko.N == 2 {
				counts.Two++
			}
		}
		return fmt.Sprintf("TOP %d 中 确一 %d · 乱一 %d · 二击 %d", len(rows), counts.OHKO, counts.Probable, counts.Two), counts
	}

	for _, row := range rows {
		if row.Best == nil || row.Best.KoResult == nil {
			counts.Safe++
			continue
		}
		ko := row.Best.KoResult
		if ko.N == 1 && ko.Guaranteed {
			counts.Fatal++
		} else if ko.N == 1 || ko.N == 2 {
			counts.Risk++
		} else {
			counts.Safe++
		}
	}
	return fmt.Sprintf("TOP %d 中 致命 %d · 高风险 %d · 可承受 %d", len(rows), counts.Fatal, counts.Risk, counts.Safe), counts
}
