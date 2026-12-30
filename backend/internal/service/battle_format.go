package service

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/battle"
)

// ── Display & Breakdown Constants (co-located with single-calc formatting) ──

const (
	weatherBoost          = "×1.5"
	weatherReduce         = "×0.5"
	terrainReduce         = "×0.5"
	screenSingles         = "×0.5"
	screenDoubles         = "×0.67"
	burnMultiplier        = "×0.5"
	protectMultiplier     = "×0.25"
	helpingHandMultiplier = "×1.5"

	effectTypeStatMultiply = 101
)

// Derived from battleTypeDefs so the 19-entry type table stays single-source-of-truth.
var typeEnToZh = func() map[string]string {
	m := make(map[string]string, len(battleTypeDefs))
	for _, def := range battleTypeDefs {
		m[def.en] = def.zh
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

// Grassy Terrain only halves Earthquake, Bulldoze, and Magnitude (not all Ground moves).
var grassyHalvedMoves = map[string]bool{
	"Earthquake": true, "Bulldoze": true, "Magnitude": true,
}

type damageModifierInfo struct {
	Value        float64
	EffectType   int
	AffectedStat *int
}

type resolvedCalcContext struct {
	Generation   int
	AtkNameZh    string
	DefNameZh    string
	MoveNameZh   string
	MoveNameEn   string
	AtkAbilityZh string
	DefAbilityZh string
	AtkAbilityEn string
	DefAbilityEn string
	AtkItemZh    string
	DefItemZh    string
	AtkItemEn    string
	DefItemEn    string
	AtkAbilityID int
	DefAbilityID int
	AtkItemID    int
	DefItemID    int
	IsDoubles    bool
	IsMagicRoom  bool
	TimesUsed    int
	AbilityMods  map[int]*damageModifierInfo
	ItemMods     map[int]*damageModifierInfo
}

func formatFloatCompact(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func resolveStabDisplay(resp *battle.EngineResponse, rc resolvedCalcContext) (show bool, value string) {
	moveType := resp.MoveType
	atkTera := resp.RawDesc.AttackerTera
	hasOrigType := slices.Contains(resp.AttackerTypes, moveType)
	isAdaptability := rc.AtkAbilityEn == "Adaptability" || resp.RawDesc.AttackerAbility == "Adaptability"

	if atkTera == "Stellar" {
		if hasOrigType {
			return true, "×2"
		}
		return true, "×1.2"
	}
	if !resp.HasStab {
		return false, ""
	}
	if atkTera != "" && atkTera == moveType && hasOrigType {
		if isAdaptability {
			return true, "×2.25"
		}
		return true, "×2"
	}
	if isAdaptability {
		return true, "×2"
	}
	return true, "×1.5"
}

func resolveWeatherBreakdown(weather, moveType, moveNameEn, moveCategory string, defenderTypes []string) (effect, value string) {
	switch weather {
	case "Harsh Sunshine":
		if moveType == "Fire" || moveNameEn == "Hydro Steam" {
			return "boost", weatherBoost
		}
		if moveType == "Water" {
			return "reduce", "×0"
		}
	case "Sun":
		if moveType == "Fire" || moveNameEn == "Hydro Steam" {
			return "boost", weatherBoost
		}
		if moveType == "Water" {
			return "reduce", weatherReduce
		}
	case "Heavy Rain":
		if moveType == "Water" {
			return "boost", weatherBoost
		}
		if moveType == "Fire" {
			return "reduce", "×0"
		}
	case "Rain":
		if moveType == "Water" {
			return "boost", weatherBoost
		}
		if moveType == "Fire" {
			return "reduce", weatherReduce
		}
	case "Sand":
		if (moveCategory == "" || moveCategory == "Special") && slices.Contains(defenderTypes, "Rock") {
			return "reduce", "特防×1.5"
		}
	case "Snow":
		if (moveCategory == "" || moveCategory == "Physical") && slices.Contains(defenderTypes, "Ice") {
			return "reduce", "防御×1.5"
		}
	}
	return "neutral", ""
}

func resolveTerrainBreakdown(terrain, moveType, moveNameEn string, generation int) (effect, value string) {
	boostVal := "×1.3"
	if generation == 7 {
		boostVal = "×1.5"
	}
	switch terrain {
	case "Electric":
		if moveType == "Electric" {
			return "boost", boostVal
		}
	case "Grassy":
		if moveType == "Grass" {
			return "boost", boostVal
		}
		if moveType == "Ground" && grassyHalvedMoves[moveNameEn] {
			return "reduce", terrainReduce
		}
	case "Psychic":
		if moveType == "Psychic" {
			return "boost", boostVal
		}
	case "Misty":
		if moveType == "Dragon" {
			return "reduce", terrainReduce
		}
	}
	return "neutral", ""
}

func resolveCritMultiplier(generation int, isSniper bool) string {
	// Gen 1-5 critical hits deal 2x (3x with Sniper); Gen 6+ and Champions (Gen 0) deal 1.5x (2.25x with Sniper).
	if generation >= 1 && generation <= 5 {
		if isSniper {
			return "×3"
		}
		return "×2"
	}
	if isSniper {
		return "×2.25"
	}
	return "×1.5"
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
	koText := resp.KoText
	koTextZh := translateKoChance(resp.KoText)
	koN := resp.KoN
	koChance := resp.KoChance
	koGuaranteed := resp.KoGuaranteed

	breakdown := buildBreakdown(resp, rc)
	survivesAtOneHP := false
	if survival := evaluateSingleCalcSurvival(resp, rc); survival.Triggered {
		survivesAtOneHP = true
		koText = survival.KoText
		koTextZh = survival.KoTextZh
		koN = survival.KoN
		koChance = survival.KoChance
		koGuaranteed = survival.KoGuaranteed
		breakdown.Factors = upsertSurvivalFactor(breakdown.Factors, survival.Factor)
	}

	var moveTypeZh string
	if resp.MoveType != "" {
		moveTypeZh = mapOrKey(typeEnToZh, resp.MoveType)
	}
	moveHits := resp.MoveHits
	if moveHits <= 0 {
		moveHits = 1
	}

	return &DamageCalcResult{
		Min:             resp.Min,
		Max:             resp.Max,
		Average:         resp.Average,
		MinPercent:      resp.MinPercent,
		MaxPercent:      resp.MaxPercent,
		AttackerHP:      resp.AttackerHP,
		DefenderHP:      resp.DefenderHP,
		DefenderCurHP:   resp.DefenderCurHP,
		MoveType:        moveTypeZh,
		MoveCategory:    strings.ToLower(strings.TrimSpace(resp.MoveCategory)),
		MovePower:       resp.MovePower,
		MoveHits:        moveHits,
		SurvivesAtOneHP: survivesAtOneHP,
		KoText:          koText,
		KoTextZh:        koTextZh,
		KoN:             koN,
		KoChance:        koChance,
		KoGuaranteed:    koGuaranteed,
		Recovery:        formatRecoveryInfo(resp.Recovery),
		Recoil:          formatRecoilInfo(resp.Recoil),
		HazardDamage:    resp.HazardDamage,
		EotDamage:       resp.EotDamage,
		Description:     resp.Description,
		DescriptionZh:   buildChineseDescription(resp, rc, koTextZh),
		DamageRolls:     rolls,
		Breakdown:       breakdown,
	}
}

func buildBreakdown(resp *battle.EngineResponse, rc resolvedCalcContext) DamageBreakdown {
	rawDesc := resp.RawDesc
	factors := make([]DamageFactor, 0, 8)
	moveType := resp.MoveType
	moveNameEn := firstNonEmpty(rc.MoveNameEn, rawDesc.MoveName)

	// 1. Type effectiveness
	if resp.TypeEffectiveness != 1 {
		name, effect := "效果不佳", "reduce"
		if resp.TypeEffectiveness == 0 {
			name = "无效"
		} else if resp.TypeEffectiveness > 1 {
			name, effect = "效果拔群", "boost"
		}
		factors = append(factors, DamageFactor{
			Name:     name,
			Effect:   effect,
			Value:    "×" + formatFloatCompact(resp.TypeEffectiveness),
			Category: "type",
		})
	}

	// 2. STAB (accounts for Adaptability, Tera matching original type, and Stellar Tera)
	if showStab, stabVal := resolveStabDisplay(resp, rc); showStab {
		factors = append(factors, DamageFactor{
			Name:     "本属性加成",
			Effect:   "boost",
			Value:    stabVal,
			Category: "stab",
		})
	}

	// 3. Weather
	if rawDesc.Weather != "" {
		defTypes := resp.DefenderTypes
		if rawDesc.DefenderTera != "" && rawDesc.DefenderTera != "Stellar" {
			defTypes = []string{rawDesc.DefenderTera}
		}
		if we, val := resolveWeatherBreakdown(rawDesc.Weather, moveType, moveNameEn, resp.MoveCategory, defTypes); we != "neutral" {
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
		if te, val := resolveTerrainBreakdown(rawDesc.Terrain, moveType, moveNameEn, rc.Generation); te != "neutral" {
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
		isSniper := rc.AtkAbilityEn == "Sniper" || rawDesc.AttackerAbility == "Sniper"
		factors = append(factors, DamageFactor{Name: "暴击", Effect: "boost", Value: resolveCritMultiplier(rc.Generation, isSniper), Category: "critical"})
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
	if rawDesc.IsFriendGuard {
		factors = append(factors, DamageFactor{Name: "友情防守", Effect: "reduce", Value: "×0.75", Category: "field"})
	}
	if rawDesc.IsBattery {
		factors = append(factors, DamageFactor{Name: "蓄电池", Effect: "boost", Value: "×1.3", Category: "field"})
	}
	if rawDesc.IsPowerSpot {
		factors = append(factors, DamageFactor{Name: "能量点", Effect: "boost", Value: "×1.3", Category: "field"})
	}
	if rawDesc.IsSteelySpiritAttacker {
		factors = append(factors, DamageFactor{Name: "钢之意志", Effect: "boost", Value: "×1.5", Category: "field"})
	}
	if rawDesc.IsFlowerGiftAttacker {
		factors = append(factors, DamageFactor{Name: "花之礼(攻)", Effect: "boost", Value: "攻击×1.5", Category: "field"})
	}
	if rawDesc.IsFlowerGiftDefender {
		factors = append(factors, DamageFactor{Name: "花之礼(防)", Effect: "reduce", Value: "特防×1.5", Category: "field"})
	}
	if rawDesc.IsPowerTrickAttacker || rawDesc.IsPowerTrickDefender {
		factors = append(factors, DamageFactor{Name: "力量戏法", Effect: "neutral", Category: "field"})
	}
	if rawDesc.IsWonderRoom {
		factors = append(factors, DamageFactor{Name: "奇妙空间", Effect: "neutral", Category: "field"})
	}
	if rawDesc.IsSwitching != "" {
		factors = append(factors, DamageFactor{Name: "换人增伤", Effect: "boost", Value: "×2", Category: "field"})
	}
	if rawDesc.Rivalry == "buffed" {
		factors = append(factors, DamageFactor{Name: "斗争心", Effect: "boost", Value: "×1.25", Category: "ability"})
	} else if rawDesc.Rivalry == "nerfed" {
		factors = append(factors, DamageFactor{Name: "斗争心", Effect: "reduce", Value: "×0.75", Category: "ability"})
	}
	if rawDesc.AlliesFainted > 0 {
		factors = append(factors, DamageFactor{
			Name:     "倒下队友",
			Effect:   "boost",
			Value:    fmt.Sprintf("%d只", rawDesc.AlliesFainted),
			Category: "ability",
		})
	}
	if rawDesc.IsBeadsOfRuin {
		factors = append(factors, DamageFactor{Name: "灾祸之珠", Effect: "boost", Value: "特防×0.75", Category: "field"})
	}
	if rawDesc.IsSwordOfRuin {
		factors = append(factors, DamageFactor{Name: "灾祸之剑", Effect: "boost", Value: "防御×0.75", Category: "field"})
	}
	if rawDesc.IsTabletsOfRuin {
		factors = append(factors, DamageFactor{Name: "灾祸之碑", Effect: "reduce", Value: "攻击×0.75", Category: "field"})
	}
	if rawDesc.IsVesselOfRuin {
		factors = append(factors, DamageFactor{Name: "灾祸之鼎", Effect: "reduce", Value: "特攻×0.75", Category: "field"})
	}
	if rawDesc.IsProtected {
		factors = append(factors, DamageFactor{Name: "守住", Effect: "reduce", Value: protectMultiplier, Category: "field"})
	}

	// 15. Attacker & Defender Tera
	if rawDesc.AttackerTera != "" {
		factors = append(factors, DamageFactor{
			Name:     fmt.Sprintf("太晶(%s)", mapOrKey(typeEnToZh, rawDesc.AttackerTera)),
			Effect:   "boost",
			Category: "type",
		})
	}
	if rawDesc.DefenderTera != "" {
		factors = append(factors, DamageFactor{
			Name:     fmt.Sprintf("防守太晶(%s)", mapOrKey(typeEnToZh, rawDesc.DefenderTera)),
			Effect:   "neutral",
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
	// Matches smogon-calc getStatDescriptionText outputs including swapped stats and non-31 IVs,
	// e.g. "252+ Atk", "0- Atk 0 IVs", "252+ Def (SpD)", "252+ Def (SpD) 0 IVs".
	reEvDesc        = regexp.MustCompile(`^(\d+[+-]?)\s*([A-Za-z]+)(?:\s*\(([A-Za-z]+)\))?(?:\s+(\d+)\s*IVs)?$`)
	reGuarOHKO      = regexp.MustCompile(`^guaranteed OHKO(?:\s+after\s+(.+))?$`)
	reGuarNHKO      = regexp.MustCompile(`^guaranteed (\d+)HKO(?:\s+after\s+(.+))?$`)
	reGuarKOTurns   = regexp.MustCompile(`^guaranteed KO in (\d+) turns(?:\s+after\s+(.+))?$`)
	reChanceOHKO    = regexp.MustCompile(`^(?:approx\. )?(\d+(?:\.\d+)?)% chance to OHKO(?:\s+after\s+(.+))?$`)
	reChanceNHKO    = regexp.MustCompile(`^(?:approx\. )?(\d+(?:\.\d+)?)% chance to (\d+)HKO(?:\s+after\s+(.+))?$`)
	reChanceKOTurns = regexp.MustCompile(`^(?:approx\. )?(\d+(?:\.\d+)?)% chance to KO in (\d+) turns(?:\s+after\s+(.+))?$`)
	rePossibleOHKO  = regexp.MustCompile(`^(?:approx\. )?possible OHKO(?:\s+after\s+(.+))?$`)
	rePossibleNHKO  = regexp.MustCompile(`^(?:approx\. )?possible (\d+)HKO(?:\s+after\s+(.+))?$`)
	reSpikesLayers  = regexp.MustCompile(`^(\d+) layers? of Spikes$`)
	reMultiSpace    = regexp.MustCompile(` +`)
)

var koAfterTermZh = map[string]string{
	"Stealth Rock":            "隐形岩",
	"Spikes":                  "撒菱",
	"Steelsurge":              "超极巨钢铁阵",
	"Leftovers recovery":      "吃剩的东西回复",
	"Black Sludge recovery":   "黑色污泥回复",
	"Black Sludge damage":     "黑色污泥伤害",
	"Grassy Terrain recovery": "青草场地回复",
	"sandstorm damage":        "沙暴伤害",
	"hail damage":             "冰雹伤害",
	"burn damage":             "烧伤伤害",
	"poison damage":           "中毒伤害",
	"toxic damage":            "剧毒伤害",
	"Leech Seed damage":       "寄生种子伤害",
	"Leech Seed recovery":     "寄生种子回复",
	"Liquid Ooze damage":      "污泥浆伤害",
	"Salt Cure":               "盐腌伤害",
	"Salt Cure damage":        "盐腌伤害",
	"Dry Skin recovery":       "干燥皮肤回复",
	"Dry Skin damage":         "干燥皮肤伤害",
	"Rain Dish recovery":      "雨盘回复",
	"Ice Body recovery":       "冰冻之躯回复",
	"Solar Power damage":      "太阳之力伤害",
	"Poison Heal":             "毒疗回复",
	"Poison Heal recovery":    "毒疗回复",
	"reduced burn damage":     "耐热烧伤伤害",
	"Sticky Barb damage":      "附着针伤害",
	"trapping damage":         "束缚伤害",
	"Nightmare damage":        "噩梦伤害",
	"Bad Dreams":              "梦魇伤害",
	"Bad Dreams damage":       "梦魇伤害",
	"Sea of Fire damage":      "火海伤害",
	"Vine Lash damage":        "超极巨灰飞鞭灭伤害",
	"Wildfire damage":         "超极巨地狱灭焰伤害",
	"Cannonade damage":        "超极巨水炮轰击伤害",
	"Volcalith damage":        "超极巨岩阵以待伤害",
	"G-Max Wildfire damage":   "超极巨地狱灭焰伤害",
	"G-Max Vine Lash damage":  "超极巨灰飞鞭灭伤害",
	"G-Max Cannonade damage":  "超极巨水炮轰击伤害",
	"G-Max Volcalith damage":  "超极巨岩阵以待伤害",
}

func evDescToZh(evDesc string) string {
	if evDesc == "" {
		return ""
	}
	m := reEvDesc.FindStringSubmatch(strings.TrimSpace(evDesc))
	if len(m) != 5 {
		return evDesc
	}
	out := m[1] + " " + mapOrKey(statZhMap, m[2])
	if m[3] != "" {
		out += "(" + mapOrKey(statZhMap, m[3]) + ")"
	}
	if m[4] != "" {
		out += " " + m[4] + "个体"
	}
	return out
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

func translateKoTerm(item string) string {
	item = strings.TrimSpace(item)
	if zh, ok := koAfterTermZh[item]; ok {
		return zh
	}
	if m := reSpikesLayers.FindStringSubmatch(item); len(m) == 2 {
		return m[1] + "层撒菱"
	}
	return item
}

func translateKoAfterClause(after string) string {
	after = strings.TrimSpace(after)
	if after == "" {
		return ""
	}
	// smogon-calc joins conditions via ", " and " and " (e.g. "Stealth Rock and Leftovers recovery").
	normalized := strings.ReplaceAll(after, ", and ", ",")
	normalized = strings.ReplaceAll(normalized, " and ", ",")
	rawParts := strings.Split(normalized, ",")
	translated := make([]string, 0, len(rawParts))
	for _, raw := range rawParts {
		item := strings.TrimSpace(raw)
		if item == "" {
			continue
		}
		translated = append(translated, translateKoTerm(item))
	}
	if len(translated) == 0 {
		return ""
	}
	return "（计入" + strings.Join(translated, "、") + "后）"
}

func translateSingleKoClause(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	if m := reGuarOHKO.FindStringSubmatch(text); len(m) == 2 {
		return "确定一击必杀" + translateKoAfterClause(m[1])
	}
	if m := reGuarNHKO.FindStringSubmatch(text); len(m) == 3 {
		n, _ := strconv.Atoi(m[1])
		return fmt.Sprintf("确定%s次击杀%s", nToZh(n), translateKoAfterClause(m[2]))
	}
	if m := reGuarKOTurns.FindStringSubmatch(text); len(m) == 3 {
		return fmt.Sprintf("确定%s回合击杀%s", m[1], translateKoAfterClause(m[2]))
	}
	if m := reChanceOHKO.FindStringSubmatch(text); len(m) == 3 {
		return fmt.Sprintf("%s%%概率一击必杀%s", m[1], translateKoAfterClause(m[2]))
	}
	if m := reChanceNHKO.FindStringSubmatch(text); len(m) == 4 {
		n, _ := strconv.Atoi(m[2])
		return fmt.Sprintf("%s%%概率%s次击杀%s", m[1], nToZh(n), translateKoAfterClause(m[3]))
	}
	if m := reChanceKOTurns.FindStringSubmatch(text); len(m) == 4 {
		return fmt.Sprintf("%s%%概率%s回合击杀%s", m[1], m[2], translateKoAfterClause(m[3]))
	}
	if m := rePossibleOHKO.FindStringSubmatch(text); len(m) == 2 {
		return "可能一击必杀" + translateKoAfterClause(m[1])
	}
	if m := rePossibleNHKO.FindStringSubmatch(text); len(m) == 3 {
		n, _ := strconv.Atoi(m[1])
		return fmt.Sprintf("可能%s次击杀%s", nToZh(n), translateKoAfterClause(m[2]))
	}
	if strings.Contains(text, "not a KO") {
		return "无法击杀"
	}
	return text
}

func translateKoChance(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	// Handle compound smogon-calc output: "<main clause> (<secondary clause>)".
	if idx := strings.Index(text, " ("); idx > 0 && strings.HasSuffix(text, ")") {
		mainPart := translateSingleKoClause(text[:idx])
		subPart := translateSingleKoClause(text[idx+2 : len(text)-1])
		return fmt.Sprintf("%s（%s）", mainPart, subPart)
	}
	return translateSingleKoClause(text)
}

func formatSignedBoost(boost int) string {
	if boost > 0 {
		return fmt.Sprintf("+%d", boost)
	}
	return strconv.Itoa(boost)
}

func buildChineseDescription(resp *battle.EngineResponse, rc resolvedCalcContext, koTextZh string) string {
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
	atkName := firstNonEmpty(rc.AtkNameZh, rawDesc.AttackerName)
	parts = append(parts, atkName)

	if rawDesc.IsHelpingHand {
		parts = append(parts, "(帮助)")
	}
	if rawDesc.IsCharge {
		parts = append(parts, "(充电)")
	}
	if rawDesc.IsFireBoost {
		parts = append(parts, "(引火)")
	}
	if rawDesc.IsBattery {
		parts = append(parts, "(蓄电池)")
	}
	if rawDesc.IsPowerSpot {
		parts = append(parts, "(能量点)")
	}
	if rawDesc.IsSteelySpiritAttacker {
		parts = append(parts, "(钢之意志)")
	}
	if rawDesc.IsFlowerGiftAttacker {
		parts = append(parts, "(花之礼)")
	}
	if rawDesc.IsSwitching != "" {
		parts = append(parts, "(换人增伤)")
	}

	// Attach "的" directly to the attacker segment so entity names are never globally regex-mutated.
	parts[len(parts)-1] = parts[len(parts)-1] + "的"
	parts = append(parts, firstNonEmpty(rc.MoveNameZh, rawDesc.MoveName))

	moveDetails := make([]string, 0, 2)
	if rawDesc.MoveBP != 0 {
		moveDetails = append(moveDetails, fmt.Sprintf("%s威力", formatFloatCompact(rawDesc.MoveBP)))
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
	if rawDesc.IsDefenderDynamaxed.IsGmax() {
		parts = append(parts, "超极巨化")
	} else if rawDesc.IsDefenderDynamaxed.IsActive() {
		parts = append(parts, "极巨化")
	}
	if rawDesc.IsProtected {
		parts = append(parts, "守住中")
	}
	parts = append(parts, firstNonEmpty(rc.DefNameZh, rawDesc.DefenderName))

	// Field conditions
	conditions := make([]string, 0, 7)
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
	if rawDesc.IsFriendGuard {
		conditions = append(conditions, "友情防守")
	}
	if rawDesc.IsFlowerGiftDefender {
		conditions = append(conditions, "花之礼")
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

	parts[len(parts)-1] = parts[len(parts)-1] + ":"
	parts = append(parts, fmt.Sprintf("%d-%d", resp.Min, resp.Max),
		fmt.Sprintf("(%s%% - %s%%)", formatFloatCompact(resp.MinPercent), formatFloatCompact(resp.MaxPercent)))

	if koTextZh != "" {
		parts = append(parts, "--", koTextZh)
	}

	return reMultiSpace.ReplaceAllString(strings.Join(parts, " "), " ")
}
