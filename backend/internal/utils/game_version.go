package utils

import "strings"

// canonicalGameVersionCodes normalizes case variants and legacy version aliases
// into the canonical codes shared by PostgreSQL snapshots, wiki52poke, and frontend shared-types.
var canonicalGameVersionCodes = map[string]string{
	"rg":     "RG",
	"rbg":    "RG",
	"rb":     "RB",
	"b":      "B",
	"y":      "Y",
	"gs":     "GS",
	"c":      "C",
	"rs":     "RS",
	"e":      "E",
	"frlg":   "FRLG",
	"dp":     "DP",
	"pt":     "Pt",
	"hgss":   "HGSS",
	"bw":     "BW",
	"b2w2":   "B2W2",
	"xy":     "XY",
	"oras":   "ORAS",
	"sm":     "SM",
	"usum":   "USUM",
	"lple":   "LPLE",
	"lgpe":   "LPLE",
	"swsh":   "SWSH",
	"swshe":  "SWSHE",
	"bdsp":   "BDSP",
	"la":     "LA",
	"sv":     "SV",
	"svt":    "SVT",
	"sv-dlc": "SVT",
	"za":     "ZA",
	"champ":  "CHAMP",
}

// gameVersionDisplayNames maps canonical uppercase game_version_code values to Simplified Chinese labels.
var gameVersionDisplayNames = map[string]string{
	"RG":    "红·绿",
	"RB":    "红·蓝",
	"B":     "蓝",
	"Y":     "皮卡丘",
	"GS":    "金·银",
	"C":     "水晶",
	"RS":    "红宝石·蓝宝石",
	"E":     "绿宝石",
	"FRLG":  "火红·叶绿",
	"DP":    "钻石·珍珠",
	"Pt":    "白金",
	"HGSS":  "心金·魂银",
	"BW":    "黑·白",
	"B2W2":  "黑2·白2",
	"XY":    "X·Y",
	"ORAS":  "欧米伽红宝石·阿尔法蓝宝石",
	"SM":    "太阳·月亮",
	"USUM":  "究极之日·究极之月",
	"LPLE":  "Let's Go! 皮卡丘·伊布",
	"SWSH":  "剑·盾",
	"SWSHE": "剑·盾 扩展票",
	"BDSP":  "晶灿钻石·明亮珍珠",
	"LA":    "传说 阿尔宙斯",
	"SV":    "朱·紫",
	"SVT":   "朱·紫 零之秘宝",
	"ZA":    "传说 Z-A",
	"CHAMP": "Pokémon Champions",
}

// NormalizeGameVersionCode converts raw/legacy version codes (e.g. "sv", "LGPE", "SV-DLC", "rbg")
// into their canonical code ("SV", "LPLE", "SVT", "RG"). Unknown non-empty codes are returned trimmed.
func NormalizeGameVersionCode(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if canonical, ok := canonicalGameVersionCodes[strings.ToLower(trimmed)]; ok {
		return canonical
	}
	return trimmed
}

// GameVersionDisplayName resolves any canonical, lowercase, or legacy game_version_code
// to its Simplified Chinese display name, falling back to the trimmed code when unknown.
func GameVersionDisplayName(code string) string {
	trimmed := strings.TrimSpace(code)
	if trimmed == "" {
		return ""
	}
	canonical := NormalizeGameVersionCode(trimmed)
	if name, ok := gameVersionDisplayNames[canonical]; ok {
		return name
	}
	return trimmed
}

// ToFullwidthAlnum converts ASCII alphanumerics (A-Z, a-z, 0-9) to fullwidth Unicode variants
// used by 52Poké Wiki titles and move/item matching (e.g. "X" -> "Ｘ", "10" -> "１０").
func ToFullwidthAlnum(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r - 'A' + 'Ａ')
		case r >= 'a' && r <= 'z':
			b.WriteRune(r - 'a' + 'ａ')
		case r >= '0' && r <= '9':
			b.WriteRune(r - '0' + '０')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// NatureDef describes one of the 25 canonical Pokemon natures (ID 1..25).
type NatureDef struct {
	NameZh     string
	NameEn     string
	NameJa     string
	UpStatID   int
	DownStatID int
}

// NatureDefs maps canonical nature IDs (1..25) to trilingual names and stat modifiers.
var NatureDefs = map[int]NatureDef{
	1:  {"勤奋", "hardy", "がんばりや", 0, 0},
	2:  {"怕寂寞", "lonely", "さみしがり", 2, 3},
	3:  {"固执", "adamant", "いじっぱり", 2, 4},
	4:  {"顽皮", "naughty", "やんちゃ", 2, 5},
	5:  {"勇敢", "brave", "ゆうかん", 2, 6},
	6:  {"大胆", "bold", "ずぶとい", 3, 2},
	7:  {"坦率", "docile", "すなお", 0, 0},
	8:  {"淘气", "impish", "わんぱく", 3, 4},
	9:  {"乐天", "lax", "のうてんき", 3, 5},
	10: {"悠闲", "relaxed", "のんき", 3, 6},
	11: {"胆小", "timid", "おくびょう", 6, 2},
	12: {"急躁", "hasty", "せっかち", 6, 3},
	13: {"认真", "serious", "まじめ", 0, 0},
	14: {"爽朗", "jolly", "ようき", 6, 4},
	15: {"天真", "naive", "むじゃき", 6, 5},
	16: {"内敛", "modest", "ひかえめ", 4, 2},
	17: {"慢吞吞", "mild", "おっとり", 4, 3},
	18: {"害羞", "bashful", "てれや", 0, 0},
	19: {"马虎", "rash", "うっかりや", 4, 5},
	20: {"冷静", "quiet", "れいせい", 4, 6},
	21: {"温和", "calm", "おだやか", 5, 2},
	22: {"温顺", "gentle", "おとなしい", 5, 3},
	23: {"慎重", "careful", "しんちょう", 5, 4},
	24: {"浮躁", "quirky", "きまぐれ", 0, 0},
	25: {"自大", "sassy", "なまいき", 5, 6},
}

var natureIDByName = func() map[string]int {
	m := make(map[string]int, len(NatureDefs)*3)
	for id, def := range NatureDefs {
		m[def.NameZh] = id
		m[def.NameEn] = id
		m[def.NameJa] = id
	}
	return m
}()

// ResolveNatureID resolves a Chinese, Japanese, or English nature name to its canonical ID (1..25).
func ResolveNatureID(name string) *int {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return nil
	}
	if id, ok := natureIDByName[trimmed]; ok {
		return &id
	}
	if id, ok := natureIDByName[strings.ToLower(trimmed)]; ok {
		return &id
	}
	return nil
}
