package service

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/battle"
)

// ── Display & Breakdown Constants (co-located with single-calc formatting) ──

const (
	stabMultiplier        = "×1.5"
	weatherBoost          = "×1.5"
	weatherReduce         = "×0.5"
	terrainBoost          = "×1.3"
	terrainReduce         = "×0.5"
	criticalMultiplier    = "×1.5"
	screenSingles         = "×0.5"
	screenDoubles         = "×0.67"
	burnMultiplier        = "×0.5"
	protectMultiplier     = "×0.25"
	helpingHandMultiplier = "×1.5"

	effectTypeStatMultiply = 101
)

// Derived from typeZhToEn so the 19-entry type table stays single-source-of-truth.
var typeEnToZh = func() map[string]string {
	m := make(map[string]string, len(typeZhToEn))
	for zh, en := range typeZhToEn {
		m[en] = zh
	}
	return m
}()

var weatherEnToZh = map[string]string{
	"Sun": "晴天", "Rain": "雨天", "Sand": "沙暴", "Snow": "雪", "Hail": "冰雹",
	"Harsh Sunshine": "大日照", "Heavy Rain": "大雨", "Strong Winds": "乱流",
}

var terrainEnToZh = map[string]string{
	"Electric": "电气场地", "Grassy": "青草场地", "Misty": "薄雾场地", "Psychic": "精神场地",
}

var statZhMap = map[string]string{
	"hp": "HP", "atk": "攻击", "def": "防御", "spa": "特攻", "spd": "特防", "spe": "速度",
	"HP": "HP", "Atk": "攻击", "Def": "防御", "SpA": "特攻", "SpD": "特防", "Spe": "速度",
}

var battleStatLabels = map[int]string{
	1: "HP", 2: "攻击", 3: "防御", 4: "特攻", 5: "特防", 6: "速度", 7: "命中率", 8: "闪避率",
}

var berryResistType = map[string]string{
	"Chilan Berry": "Normal", "Occa Berry": "Fire", "Passho Berry": "Water",
	"Wacan Berry": "Electric", "Rindo Berry": "Grass", "Yache Berry": "Ice",
	"Chople Berry": "Fighting", "Kebia Berry": "Poison", "Shuca Berry": "Ground",
	"Coba Berry": "Flying", "Payapa Berry": "Psychic", "Tanga Berry": "Bug",
	"Charti Berry": "Rock", "Kasib Berry": "Ghost", "Haban Berry": "Dragon",
	"Colbur Berry": "Dark", "Babiri Berry": "Steel", "Roseli Berry": "Fairy",
}

type damageModifierInfo struct {
	Value        float64
	EffectType   int
	AffectedStat *int
}

type resolvedCalcContext struct {
	AtkNameZh    string
	DefNameZh    string
	MoveNameZh   string
	AtkAbilityZh string
	DefAbilityZh string
	AtkItemZh    string
	DefItemZh    string
	AtkAbilityID int
	DefAbilityID int
	AtkItemID    int
	DefItemID    int
	IsDoubles    bool
	AbilityMods  map[int]*damageModifierInfo
	ItemMods     map[int]*damageModifierInfo
}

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
