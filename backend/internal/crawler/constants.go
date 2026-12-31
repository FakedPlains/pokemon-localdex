package crawler

import "time"

const (
	BaseWikiURL = "https://wiki.52poke.com"

	PokemonListURL = "https://wiki.52poke.com/wiki/%E5%AE%9D%E5%8F%AF%E6%A2%A6%E5%88%97%E8%A1%A8%EF%BC%88%E6%8C%89%E5%85%A8%E5%9B%BD%E5%9B%BE%E9%89%B4%E7%BC%96%E5%8F%B7%EF%BC%89/%E7%AE%80%E5%8D%95%E7%89%88"
	MoveListURL    = "https://wiki.52poke.com/wiki/%E6%8B%9B%E5%BC%8F%E5%88%97%E8%A1%A8"
	AbilityListURL = "https://wiki.52poke.com/wiki/%E7%89%B9%E6%80%A7%E5%88%97%E8%A1%A8"
	ItemListURL    = "https://wiki.52poke.com/wiki/%E9%81%93%E5%85%B7%E5%88%97%E8%A1%A8"

	ChampionsSeasonsURL     = "https://wiki.52poke.com/wiki/%E8%B5%9B%E5%AD%A3%EF%BC%88Champions%EF%BC%89"
	ChampionsRegulationsURL = "https://wiki.52poke.com/wiki/%E8%B5%9B%E5%88%B6%EF%BC%88Champions%EF%BC%89"
	ChampionsItemsURL       = "https://wiki.52poke.com/wiki/%E9%81%93%E5%85%B7%E5%88%97%E8%A1%A8%EF%BC%88Champions%EF%BC%89"

	MegaEvolutionPageURL   = "https://wiki.52poke.com/wiki/%E8%B6%85%E7%BA%A7%E8%BF%9B%E5%8C%96"
	PrimalReversionPageURL = "https://wiki.52poke.com/wiki/%E5%8E%9F%E5%A7%8B%E5%9B%9E%E5%BD%92"
	ArceusPageURL          = "https://wiki.52poke.com/wiki/%E9%98%BF%E5%B0%94%E5%AE%99%E6%96%AF"
	SilvallyPageURL        = "https://wiki.52poke.com/wiki/%E9%93%B6%E4%BC%B4%E6%88%98%E5%85%BD"
	GenesectPageURL        = "https://wiki.52poke.com/wiki/%E7%9B%96%E8%AF%BA%E8%B5%9B%E5%85%8B%E7%89%B9"

	// BrowserUserAgent is a normal desktop Chrome identifier shared by snapshot clients.
	BrowserUserAgent       = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Safari/537.36"
	DefaultTimeout         = 30 * time.Second
	DefaultRequestInterval = 1200 * time.Millisecond

	PokechamdbSnapshotBaseURL = "https://pokechamdb.com/snapshots"
	PokechamdbInterval        = 4 * time.Second
	PokechamdbTimeout         = 45 * time.Second
)

// TypeZhNames are all 18 canonical Simplified Chinese Pokemon types.
var TypeZhNames = []string{
	"一般", "格斗", "飞行", "毒", "地面", "岩石", "虫", "幽灵", "钢",
	"火", "水", "草", "电", "超能力", "冰", "龙", "恶", "妖精",
}

// TypeZhSet allows O(1) type name checks.
var TypeZhSet = func() map[string]bool {
	m := make(map[string]bool, len(TypeZhNames))
	for _, t := range TypeZhNames {
		m[t] = true
	}
	return m
}()

// TypeZhAliases maps traditional/colloquial variants to canonical type names.
var TypeZhAliases = map[string]string{
	"普通": "一般",
	"超能": "超能力",
	"格鬥": "格斗",
	"飛行": "飞行",
	"幽靈": "幽灵",
	"鋼":  "钢",
	"電":  "电",
	"龍":  "龙",
	"惡":  "恶",
	"蟲":  "虫",
}

// CurrentMaxMainlineGeneration is the latest known mainline generation floor used when
// building default generation spans; species introduced in later generations (dex > 1025)
// expand dynamically above this value.
const CurrentMaxMainlineGeneration = 9

// GenerationNames maps generation numbers to Chinese titles.
var GenerationNames = map[int]string{
	1:  "第一世代",
	2:  "第二世代",
	3:  "第三世代",
	4:  "第四世代",
	5:  "第五世代",
	6:  "第六世代",
	7:  "第七世代",
	8:  "第八世代",
	9:  "第九世代",
	10: "第十世代",
	11: "第十一世代",
	12: "第十二世代",
	99: "宝可梦冠军",
}

// GenerationLabelToNum maps Chinese/Roman/English generation names to numbers.
var GenerationLabelToNum = map[string]int{
	"第一世代": 1, "第二世代": 2, "第三世代": 3, "第四世代": 4,
	"第五世代": 5, "第六世代": 6, "第七世代": 7, "第八世代": 8, "第九世代": 9,
	"第十世代": 10, "第十一世代": 11, "第十二世代": 12,
	"冠军": 99, "宝可梦冠军": 99, "champions": 99,
	"一": 1, "二": 2, "三": 3, "四": 4, "五": 5, "六": 6, "七": 7, "八": 8, "九": 9,
	"十": 10, "十一": 11, "十二": 12,
	"I": 1, "II": 2, "III": 3, "IV": 4, "V": 5, "VI": 6, "VII": 7, "VIII": 8, "IX": 9,
	"X": 10, "XI": 11, "XII": 12,
}

// GameVersionMeta maps a Chinese game version name to (generation, game_version_code).
type GameVersionMeta struct {
	Generation int
	Code       string
}

// GameVersionInfo maps game version names used in 52Poké headings to (generation, code).
var GameVersionInfo = map[string]GameVersionMeta{
	"红绿蓝": {1, "RG"}, "紅綠藍": {1, "RG"}, "红绿": {1, "RG"}, "紅綠": {1, "RG"},
	"皮卡丘": {1, "Y"}, "黄": {1, "Y"},
	"金银": {2, "GS"}, "金銀": {2, "GS"}, "水晶": {2, "C"},
	"红宝石": {3, "RS"}, "紅寶石": {3, "RS"}, "蓝宝石": {3, "RS"}, "藍寶石": {3, "RS"},
	"绿宝石": {3, "E"}, "綠寶石": {3, "E"},
	"火红": {3, "FRLG"}, "火紅": {3, "FRLG"}, "叶绿": {3, "FRLG"}, "葉綠": {3, "FRLG"},
	"钻石": {4, "DP"}, "鑽石": {4, "DP"}, "珍珠": {4, "DP"},
	"白金": {4, "Pt"},
	"心金": {4, "HGSS"}, "魂银": {4, "HGSS"}, "魂銀": {4, "HGSS"},
	"黑": {5, "BW"}, "白": {5, "BW"}, "黑2": {5, "B2W2"}, "白2": {5, "B2W2"},
	"X": {6, "XY"}, "Y": {6, "XY"},
	"欧米伽红宝石": {6, "ORAS"}, "歐米伽紅寶石": {6, "ORAS"},
	"阿尔法蓝宝石": {6, "ORAS"}, "阿爾法藍寶石": {6, "ORAS"},
	"太阳": {7, "SM"}, "太陽": {7, "SM"}, "月亮": {7, "SM"},
	"究极之日": {7, "USUM"}, "究極之日": {7, "USUM"},
	"究极之月": {7, "USUM"}, "究極之月": {7, "USUM"},
	"Let's Go! 皮卡丘": {7, "LPLE"}, "Let's Go! 伊布": {7, "LPLE"},
	"Let's Go!皮卡丘": {7, "LPLE"}, "Let's Go!伊布": {7, "LPLE"},
	"剑": {8, "SWSH"}, "劍": {8, "SWSH"}, "盾": {8, "SWSH"},
	"劍／盾": {8, "SWSH"}, "剑／盾": {8, "SWSH"}, "剑/盾": {8, "SWSH"},
	"晶灿钻石": {8, "BDSP"}, "晶燦鑽石": {8, "BDSP"}, "明亮珍珠": {8, "BDSP"},
	"晶灿钻石／明亮珍珠": {8, "BDSP"}, "晶灿钻石/明亮珍珠": {8, "BDSP"},
	"传说 阿尔宙斯": {8, "LA"}, "傳說 阿爾宙斯": {8, "LA"},
	"传说阿尔宙斯": {8, "LA"}, "傳說阿爾宙斯": {8, "LA"},
	"朱": {9, "SV"}, "紫": {9, "SV"}, "朱／紫": {9, "SV"}, "朱/紫": {9, "SV"},
	"零之秘宝":   {9, "SVT"},
	"传说 Z-A": {9, "ZA"}, "傳說 Z-A": {9, "ZA"},
	"传说Z-A": {9, "ZA"}, "傳說Z-A": {9, "ZA"},
	"宝可梦ZA": {9, "ZA"}, "寶可夢ZA": {9, "ZA"},
	"Champions": {99, "CHAMP"}, "Pokémon Champions": {99, "CHAMP"},
}

// VersionKeywords maps Chinese version names to standard game version codes.
var VersionKeywords = []struct {
	Keyword string
	Code    string
}{
	{"传说 Z-A", "ZA"}, {"传说Z-A", "ZA"}, {"Z-A", "ZA"},
	{"Pokémon Champions", "CHAMP"}, {"Pokemon Champions", "CHAMP"}, {"Champions", "CHAMP"}, {"冠军", "CHAMP"},
	{"零之秘宝", "SV-DLC"},
	{"朱/紫", "SV"}, {"朱／紫", "SV"}, {"朱·紫", "SV"}, {"朱紫", "SV"},
	{"传说 阿尔宙斯", "LA"}, {"传说阿尔宙斯", "LA"}, {"阿尔宙斯", "LA"},
	{"晶灿钻石/明亮珍珠", "BDSP"}, {"晶灿钻石／明亮珍珠", "BDSP"}, {"晶灿钻石", "BDSP"}, {"明亮珍珠", "BDSP"}, {"珍钻复刻", "BDSP"},
	{"剑/盾", "SWSH"}, {"剑／盾", "SWSH"}, {"剑·盾", "SWSH"}, {"剑盾", "SWSH"},
	{"Let's Go", "LGPE"}, {"去吧！皮卡丘", "LGPE"},
	{"究极之日/究极之月", "USUM"}, {"究极之日／究极之月", "USUM"}, {"究极之日", "USUM"}, {"究极之月", "USUM"}, {"究极日月", "USUM"},
	{"太阳/月亮", "SM"}, {"太阳／月亮", "SM"}, {"太阳", "SM"}, {"月亮", "SM"}, {"日月", "SM"},
	{"欧米伽红宝石/阿尔法蓝宝石", "ORAS"}, {"欧米伽红宝石／阿尔法蓝宝石", "ORAS"}, {"欧米伽红宝石", "ORAS"}, {"阿尔法蓝宝石", "ORAS"},
	{"X/Y", "XY"}, {"X／Y", "XY"}, {"X·Y", "XY"}, {"XY", "XY"},
	{"黑2/白2", "B2W2"}, {"黑2／白2", "B2W2"}, {"黑2白2", "B2W2"}, {"黑2", "B2W2"}, {"白2", "B2W2"},
	{"黑/白", "BW"}, {"黑／白", "BW"}, {"黑白", "BW"},
	{"心金/魂银", "HGSS"}, {"心金／魂银", "HGSS"}, {"心金", "HGSS"}, {"魂银", "HGSS"},
	{"白金", "Pt"},
	{"钻石/珍珠", "DP"}, {"钻石／珍珠", "DP"}, {"钻石", "DP"}, {"珍珠", "DP"},
	{"绿宝石", "E"},
	{"火红/叶绿", "FRLG"}, {"火红／叶绿", "FRLG"}, {"火红", "FRLG"}, {"叶绿", "FRLG"},
	{"红宝石/蓝宝石", "RS"}, {"红宝石／蓝宝石", "RS"}, {"红宝石", "RS"}, {"蓝宝石", "RS"},
	{"水晶", "C"},
	{"金/银", "GS"}, {"金／银", "GS"}, {"金银", "GS"},
	{"皮卡丘", "Y"}, {"黄", "Y"},
	{"红/绿", "RG"}, {"红／绿", "RG"}, {"红绿", "RG"}, {"红/蓝", "RB"}, {"红蓝", "RB"},
}

// DexRanges defines generation dex number ranges for inferring introduced generation.
var DexRanges = []struct {
	Start int
	End   int
	Gen   int
}{
	{1, 151, 1},
	{152, 251, 2},
	{252, 386, 3},
	{387, 493, 4},
	{494, 649, 5},
	{650, 721, 6},
	{722, 809, 7},
	{810, 905, 8},
	{906, 1025, 9},
}

// InferGenerationFromDex returns the generation number for a National Dex number.
// Dex numbers beyond the last closed range (#1025) map to the next generation (Gen 10).
func InferGenerationFromDex(dex int) int {
	for _, r := range DexRanges {
		if dex >= r.Start && dex <= r.End {
			return r.Gen
		}
	}
	if len(DexRanges) > 0 && dex > DexRanges[len(DexRanges)-1].End {
		return DexRanges[len(DexRanges)-1].Gen + 1
	}
	return CurrentMaxMainlineGeneration
}
