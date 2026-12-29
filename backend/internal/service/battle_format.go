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

var typeZhToEn = map[string]string{
	"一般":  "Normal",
	"火":   "Fire",
	"水":   "Water",
	"电":   "Electric",
	"草":   "Grass",
	"冰":   "Ice",
	"格斗":  "Fighting",
	"毒":   "Poison",
	"地面":  "Ground",
	"飞行":  "Flying",
	"超能力": "Psychic",
	"虫":   "Bug",
	"岩石":  "Rock",
	"幽灵":  "Ghost",
	"龙":   "Dragon",
	"恶":   "Dark",
	"钢":   "Steel",
	"妖精":  "Fairy",
	"星晶":  "Stellar",
}

var moveCategoryZhToEn = map[string]string{
	"物理": "Physical",
	"特殊": "Special",
	"变化": "Status",
}

var typeEnToZh = map[string]string{
	"Normal":   "一般",
	"Fire":     "火",
	"Water":    "水",
	"Electric": "电",
	"Grass":    "草",
	"Ice":      "冰",
	"Fighting": "格斗",
	"Poison":   "毒",
	"Ground":   "地面",
	"Flying":   "飞行",
	"Psychic":  "超能力",
	"Bug":      "虫",
	"Rock":     "岩石",
	"Ghost":    "幽灵",
	"Dragon":   "龙",
	"Dark":     "恶",
	"Steel":    "钢",
	"Fairy":    "妖精",
	"Stellar":  "星晶",
}

var weatherKeyToEn = map[string]string{
	"sun":           "Sun",
	"rain":          "Rain",
	"sand":          "Sand",
	"snow":          "Snow",
	"hail":          "Hail",
	"harshSunlight": "Harsh Sunshine",
	"heavyRain":     "Heavy Rain",
	"strongWinds":   "Strong Winds",
}

var weatherEnToZh = map[string]string{
	"Sun":            "晴天",
	"Rain":           "雨天",
	"Sand":           "沙暴",
	"Snow":           "雪",
	"Hail":           "冰雹",
	"Harsh Sunshine": "大日照",
	"Heavy Rain":     "大雨",
	"Strong Winds":   "乱流",
}

var terrainKeyToEn = map[string]string{
	"electric": "Electric",
	"grassy":   "Grassy",
	"misty":    "Misty",
	"psychic":  "Psychic",
}

var terrainEnToZh = map[string]string{
	"Electric": "电气场地",
	"Grassy":   "青草场地",
	"Misty":    "薄雾场地",
	"Psychic":  "精神场地",
}

var statusMap = map[string]string{
	"burn":      "brn",
	"paralysis": "par",
	"poison":    "psn",
	"sleep":     "slp",
	"freeze":    "frz",
	"tox":       "tox",
	"brn":       "brn",
	"par":       "par",
	"psn":       "psn",
	"slp":       "slp",
	"frz":       "frz",
	"烧伤":        "brn",
	"麻痹":        "par",
	"中毒":        "psn",
	"剧毒":        "tox",
	"睡眠":        "slp",
	"冰冻":        "frz",
}

var statZhMap = map[string]string{
	"hp": "HP", "atk": "攻击", "def": "防御", "spa": "特攻", "spd": "特防", "spe": "速度",
	"HP": "HP", "Atk": "攻击", "Def": "防御", "SpA": "特攻", "SpD": "特防", "Spe": "速度",
}

var battleStatLabels = map[int]string{
	1: "HP",
	2: "攻击",
	3: "防御",
	4: "特攻",
	5: "特防",
	6: "速度",
	7: "命中率",
	8: "闪避率",
}

var berryResistType = map[string]string{
	"Chilan Berry": "Normal",
	"Occa Berry":   "Fire",
	"Passho Berry": "Water",
	"Wacan Berry":  "Electric",
	"Rindo Berry":  "Grass",
	"Yache Berry":  "Ice",
	"Chople Berry": "Fighting",
	"Kebia Berry":  "Poison",
	"Shuca Berry":  "Ground",
	"Coba Berry":   "Flying",
	"Payapa Berry": "Psychic",
	"Tanga Berry":  "Bug",
	"Charti Berry": "Rock",
	"Kasib Berry":  "Ghost",
	"Haban Berry":  "Dragon",
	"Colbur Berry": "Dark",
	"Babiri Berry": "Steel",
	"Roseli Berry": "Fairy",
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
	if (weather == "Sun" || weather == "Harsh Sunshine") && moveType == "Fire" {
		return "boost"
	}
	if (weather == "Sun" || weather == "Harsh Sunshine") && moveType == "Water" {
		return "reduce"
	}
	if (weather == "Rain" || weather == "Heavy Rain") && moveType == "Water" {
		return "boost"
	}
	if (weather == "Rain" || weather == "Heavy Rain") && moveType == "Fire" {
		return "reduce"
	}
	return "neutral"
}

func getTerrainEffect(terrain, moveType string) string {
	if terrain == "Electric" && moveType == "Electric" {
		return "boost"
	}
	if terrain == "Grassy" && moveType == "Grass" {
		return "boost"
	}
	if terrain == "Psychic" && moveType == "Psychic" {
		return "boost"
	}
	if terrain == "Misty" && moveType == "Dragon" {
		return "reduce"
	}
	if terrain == "Grassy" && moveType == "Ground" {
		return "reduce"
	}
	return "neutral"
}

func formatModifierValue(mod *damageModifierInfo) string {
	if mod.EffectType == effectTypeStatMultiply && mod.AffectedStat != nil {
		label := battleStatLabels[*mod.AffectedStat]
		if label == "" {
			label = "能力"
		}
		return fmt.Sprintf("%s×%s", label, formatFloatCompact(mod.Value))
	}
	return fmt.Sprintf("×%s", formatFloatCompact(mod.Value))
}

func pushModifierFactor(factors *[]DamageFactor, mod *damageModifierInfo, name, defaultEffect, category, side string) {
	var value string
	effect := defaultEffect
	if mod != nil && mod.Value != 1 {
		value = formatModifierValue(mod)
		if side == "defender" && mod.EffectType == effectTypeStatMultiply {
			// Defense/SpD stat multiplier on defender: >1 reduces damage taken, <1 increases it.
			if mod.Value > 1 {
				effect = "reduce"
			} else {
				effect = "boost"
			}
		} else {
			// Direct damage/power multiplier (either side) or attacker stat multiplier: >1 boosts damage, <1 reduces it.
			if mod.Value > 1 {
				effect = "boost"
			} else {
				effect = "reduce"
			}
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
	breakdown := buildBreakdown(resp, rc)
	descZh := buildChineseDescription(resp, rc)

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
		DescriptionZh: descZh,
		DamageRolls:   rolls,
		Breakdown:     breakdown,
	}
}

func buildBreakdown(resp *battle.EngineResponse, rc resolvedCalcContext) DamageBreakdown {
	rawDesc := resp.RawDesc
	factors := make([]DamageFactor, 0, 8)
	moveType := resp.MoveType

	// 1. Type effectiveness
	if resp.TypeEffectiveness != 1 {
		name := "效果不佳"
		effect := "reduce"
		if resp.TypeEffectiveness > 1 {
			name = "效果拔群"
			effect = "boost"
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
		wZh := weatherEnToZh[rawDesc.Weather]
		if wZh == "" {
			wZh = rawDesc.Weather
		}
		if we := getWeatherEffect(rawDesc.Weather, moveType); we != "neutral" {
			val := weatherReduce
			if we == "boost" {
				val = weatherBoost
			}
			factors = append(factors, DamageFactor{
				Name:     wZh,
				Effect:   we,
				Value:    val,
				Category: "weather",
			})
		}
	}

	// 4. Terrain
	if rawDesc.Terrain != "" {
		tZh := terrainEnToZh[rawDesc.Terrain]
		if tZh == "" {
			tZh = rawDesc.Terrain
		}
		if te := getTerrainEffect(rawDesc.Terrain, moveType); te != "neutral" {
			val := terrainReduce
			if te == "boost" {
				val = terrainBoost
			}
			factors = append(factors, DamageFactor{
				Name:     tZh,
				Effect:   te,
				Value:    val,
				Category: "terrain",
			})
		}
	}

	// 5. Attacker ability
	if rawDesc.AttackerAbility != "" {
		name := rc.AtkAbilityZh
		if name == "" {
			name = rawDesc.AttackerAbility
		}
		pushModifierFactor(&factors, rc.AbilityMods[rc.AtkAbilityID], name, "boost", "ability", "attacker")
	}

	// 6. Defender ability
	if rawDesc.DefenderAbility != "" {
		name := rc.DefAbilityZh
		if name == "" {
			name = rawDesc.DefenderAbility
		}
		pushModifierFactor(&factors, rc.AbilityMods[rc.DefAbilityID], name, "reduce", "ability", "defender")
	}

	// 7. Attacker item
	if rawDesc.AttackerItem != "" {
		name := rc.AtkItemZh
		if name == "" {
			name = rawDesc.AttackerItem
		}
		pushModifierFactor(&factors, rc.ItemMods[rc.AtkItemID], name, "boost", "item", "attacker")
	}

	// 8. Defender item
	if rawDesc.DefenderItem != "" {
		name := rc.DefItemZh
		if name == "" {
			name = rawDesc.DefenderItem
		}
		if _, isBerry := berryResistType[rawDesc.DefenderItem]; isBerry {
			val := "×0.5"
			if rawDesc.DefenderAbility == "Ripen" {
				val = "×0.25"
			}
			factors = append(factors, DamageFactor{
				Name:     name,
				Effect:   "reduce",
				Value:    val,
				Category: "item",
			})
		} else {
			pushModifierFactor(&factors, rc.ItemMods[rc.DefItemID], name, "reduce", "item", "defender")
		}
	}

	// 9. Burn
	if rawDesc.IsBurned {
		factors = append(factors, DamageFactor{
			Name:     "烧伤",
			Effect:   "reduce",
			Value:    burnMultiplier,
			Category: "status",
		})
	}

	// 10. Critical
	if rawDesc.IsCritical {
		factors = append(factors, DamageFactor{
			Name:     "暴击",
			Effect:   "boost",
			Value:    criticalMultiplier,
			Category: "critical",
		})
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

	// 12. Helping Hand / Charge / Fire Boost
	if rawDesc.IsHelpingHand {
		factors = append(factors, DamageFactor{Name: "帮助", Effect: "boost", Value: helpingHandMultiplier, Category: "field"})
	}
	if rawDesc.IsCharge {
		factors = append(factors, DamageFactor{Name: "充电", Effect: "boost", Value: "×2", Category: "field"})
	}
	if rawDesc.IsFireBoost {
		factors = append(factors, DamageFactor{Name: "引火增益", Effect: "boost", Value: "×1.5", Category: "field"})
	}

	// 13. Ruin abilities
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

	// 14. Protect
	if rawDesc.IsProtected {
		factors = append(factors, DamageFactor{Name: "守住", Effect: "reduce", Value: protectMultiplier, Category: "field"})
	}

	// 15. Tera
	if rawDesc.AttackerTera != "" {
		tZh := typeEnToZh[rawDesc.AttackerTera]
		if tZh == "" {
			tZh = rawDesc.AttackerTera
		}
		factors = append(factors, DamageFactor{
			Name:     fmt.Sprintf("太晶(%s)", tZh),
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
	statZh := statZhMap[m[2]]
	if statZh == "" {
		statZh = m[2]
	}
	return m[1] + " " + statZh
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

func buildChineseDescription(resp *battle.EngineResponse, rc resolvedCalcContext) string {
	rawDesc := resp.RawDesc
	parts := make([]string, 0, 24)

	// Attacker
	if rawDesc.AttackBoost != 0 {
		prefix := ""
		if rawDesc.AttackBoost > 0 {
			prefix = "+"
		}
		parts = append(parts, fmt.Sprintf("%s%d", prefix, rawDesc.AttackBoost))
	}
	if ev := evDescToZh(rawDesc.AttackEVs); ev != "" {
		parts = append(parts, ev)
	}
	if rawDesc.AttackerItem != "" {
		if rc.AtkItemZh != "" {
			parts = append(parts, rc.AtkItemZh)
		} else {
			parts = append(parts, rawDesc.AttackerItem)
		}
	}
	if rawDesc.AttackerAbility != "" {
		if rc.AtkAbilityZh != "" {
			parts = append(parts, rc.AtkAbilityZh)
		} else {
			parts = append(parts, rawDesc.AttackerAbility)
		}
	}
	if rawDesc.IsBurned {
		parts = append(parts, "烧伤")
	}
	if rawDesc.AttackerTera != "" {
		tZh := typeEnToZh[rawDesc.AttackerTera]
		if tZh == "" {
			tZh = rawDesc.AttackerTera
		}
		parts = append(parts, "太晶"+tZh)
	}
	atkName := rc.AtkNameZh
	if atkName == "" {
		atkName = rawDesc.AttackerName
	}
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

	moveName := rc.MoveNameZh
	if moveName == "" {
		moveName = rawDesc.MoveName
	}
	parts = append(parts, "的", moveName)

	moveDetails := make([]string, 0, 2)
	if rawDesc.MoveBP != 0 {
		moveDetails = append(moveDetails, fmt.Sprintf("%d威力", rawDesc.MoveBP))
	}
	if rawDesc.MoveType != "" {
		tZh := typeEnToZh[rawDesc.MoveType]
		if tZh == "" {
			tZh = rawDesc.MoveType
		}
		moveDetails = append(moveDetails, tZh)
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
		prefix := ""
		if rawDesc.DefenseBoost > 0 {
			prefix = "+"
		}
		parts = append(parts, fmt.Sprintf("%s%d", prefix, rawDesc.DefenseBoost))
	}
	if hpEv := evDescToZh(rawDesc.HPEVs); hpEv != "" {
		parts = append(parts, hpEv)
	}
	if defEv := evDescToZh(rawDesc.DefenseEVs); defEv != "" {
		parts = append(parts, "/ "+defEv)
	}
	if rawDesc.DefenderItem != "" {
		if rc.DefItemZh != "" {
			parts = append(parts, rc.DefItemZh)
		} else {
			parts = append(parts, rawDesc.DefenderItem)
		}
	}
	if rawDesc.DefenderAbility != "" {
		if rc.DefAbilityZh != "" {
			parts = append(parts, rc.DefAbilityZh)
		} else {
			parts = append(parts, rawDesc.DefenderAbility)
		}
	}
	if rawDesc.DefenderTera != "" {
		tZh := typeEnToZh[rawDesc.DefenderTera]
		if tZh == "" {
			tZh = rawDesc.DefenderTera
		}
		parts = append(parts, "太晶"+tZh)
	}
	if rawDesc.IsDefenderDynamaxed {
		parts = append(parts, "极巨化")
	}
	if rawDesc.IsProtected {
		parts = append(parts, "守住中")
	}
	defName := rc.DefNameZh
	if defName == "" {
		defName = rawDesc.DefenderName
	}
	parts = append(parts, defName)

	// Field conditions
	conditions := make([]string, 0, 5)
	if rawDesc.Weather != "" {
		wZh := weatherEnToZh[rawDesc.Weather]
		if wZh == "" {
			wZh = rawDesc.Weather
		}
		conditions = append(conditions, wZh)
	}
	if rawDesc.Terrain != "" {
		tZh := terrainEnToZh[rawDesc.Terrain]
		if tZh == "" {
			tZh = rawDesc.Terrain
		}
		conditions = append(conditions, tZh)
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
		summary := fmt.Sprintf("TOP %d 中 确一 %d · 乱一 %d · 二击 %d", len(rows), counts.OHKO, counts.Probable, counts.Two)
		return summary, counts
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
	summary := fmt.Sprintf("TOP %d 中 致命 %d · 高风险 %d · 可承受 %d", len(rows), counts.Fatal, counts.Risk, counts.Safe)
	return summary, counts
}
