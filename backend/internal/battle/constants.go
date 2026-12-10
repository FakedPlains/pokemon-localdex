package battle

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

var natureZhToEnMap = map[string]string{
	"勤奋":  "Hardy",
	"怕寂寞": "Lonely",
	"固执":  "Adamant",
	"顽皮":  "Naughty",
	"勇敢":  "Brave",
	"大胆":  "Bold",
	"坦率":  "Docile",
	"淘气":  "Impish",
	"乐天":  "Lax",
	"悠闲":  "Relaxed",
	"胆小":  "Timid",
	"急躁":  "Hasty",
	"认真":  "Serious",
	"爽朗":  "Jolly",
	"天真":  "Naive",
	"内敛":  "Modest",
	"慢吞吞": "Mild",
	"害羞":  "Bashful",
	"马虎":  "Rash",
	"冷静":  "Quiet",
	"温和":  "Calm",
	"温顺":  "Gentle",
	"慎重":  "Careful",
	"浮躁":  "Quirky",
	"自大":  "Sassy",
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
