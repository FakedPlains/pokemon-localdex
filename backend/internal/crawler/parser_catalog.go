package crawler

import (
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// GenerationRecord represents a generation-specific description/change entry for catalog items.
type GenerationRecord struct {
	Generation       int
	GameVersionCode  string
	Description      string
	Notes            string
	VersionExclusive bool
}

// MoveSeed represents an entry from the 52Poké move list page.
type MoveSeed struct {
	Number               *int
	NameZh               string
	NameJa               string
	NameEn               string
	Type                 string
	Category             string
	Power                *int
	Accuracy             *int
	PP                   *int
	Description          string
	IntroducedGeneration *int
	DetailURL            string
}

// MovePayload is the normalized record ready for DB upsert.
type MovePayload struct {
	Number               *int
	NameZh               string
	NameJa               string
	NameEn               string
	Type                 string
	Category             string
	Power                *int
	Accuracy             *int
	PP                   *int
	Description          string
	EffectDetail         string
	IntroducedGeneration *int
	Generations          []GenerationRecord
	Source               *RawPage
}

// AbilitySeed represents an entry from the 52Poké ability list page.
type AbilitySeed struct {
	Number               *int
	NameZh               string
	NameJa               string
	NameEn               string
	Description          string
	IntroducedGeneration *int
	DetailURL            string
}

// AbilityPayload is the normalized ability record ready for DB upsert.
type AbilityPayload struct {
	Number               *int
	NameZh               string
	NameJa               string
	NameEn               string
	Description          string
	EffectDetail         string
	IntroducedGeneration *int
	Generations          []GenerationRecord
	Source               *RawPage
}

// ItemSeed represents an entry from the 52Poké item list page.
type ItemSeed struct {
	NameZh               string
	NameJa               string
	NameEn               string
	Category             string
	EffectSummary        string
	IntroducedGeneration *int
	ImageURL             string
	DetailURL            string
}

// ItemPayload is the normalized item record ready for DB upsert.
type ItemPayload struct {
	NameZh               string
	NameJa               string
	NameEn               string
	Category             string
	EffectSummary        string
	EffectDetail         string
	IntroducedGeneration *int
	ImageURL             string
	Generations          []GenerationRecord
	Source               *RawPage
}

// Field effect kinds matching schema/d1-schema.sql.
const (
	KindWeather = 1
	KindTerrain = 2
	KindStatus  = 3
	KindSide    = 4
	KindField   = 5
)

// FieldEffectSeed defines a known wiki field effect page to crawl.
type FieldEffectSeed struct {
	Kind                 int
	Key                  string
	NameZh               string
	NameEn               string
	NameJa               string
	WikiTitle            string
	IntroducedGeneration int
	MaxTurns             *int
	MaxLayers            *int
}

// FieldEffectPayload is the normalized field effect record ready for DB upsert.
type FieldEffectPayload struct {
	Kind                 int
	Key                  string
	NameZh               string
	NameEn               string
	NameJa               string
	Description          string
	IntroducedGeneration *int
	MaxTurns             *int
	MaxLayers            *int
	Generations          []GenerationRecord
	Source               *RawPage
}

func intPtr(v int) *int { return &v }

// AllFieldEffectSeeds lists all standard weather, terrain, status, side, and field effects,
// matching Python field_effects.py and schema/d1-schema.sql keys verbatim.
var AllFieldEffectSeeds = []FieldEffectSeed{
	// Weather (kind=1)
	{KindWeather, "sun", "大晴天", "Harsh Sunlight", "にほんばれ", "大晴天（状态）", 2, intPtr(5), nil},
	{KindWeather, "rain", "下雨", "Rain", "あめ", "下雨（状态）", 2, intPtr(5), nil},
	{KindWeather, "sandstorm", "沙暴", "Sandstorm", "すなあらし", "沙暴（状态）", 2, intPtr(5), nil},
	{KindWeather, "hail", "冰雹", "Hail", "あられ", "冰雹（状态）", 3, intPtr(5), nil},
	{KindWeather, "snow", "下雪", "Snow", "ゆき", "下雪（状态）", 9, intPtr(5), nil},
	{KindWeather, "harsh-sun", "大日照", "Extremely Harsh Sunlight", "おおひでり", "大日照（状态）", 6, nil, nil},
	{KindWeather, "heavy-rain", "大雨", "Heavy Rain", "おおあめ", "大雨（状态）", 6, nil, nil},
	{KindWeather, "strong-winds", "乱流", "Strong Winds", "らんきりゅう", "乱流（状态）", 6, nil, nil},
	// Terrain (kind=2)
	{KindTerrain, "electric", "电气场地", "Electric Terrain", "エレキフィールド", "电气场地（状态）", 6, intPtr(5), nil},
	{KindTerrain, "grassy", "青草场地", "Grassy Terrain", "グラスフィールド", "青草场地（状态）", 6, intPtr(5), nil},
	{KindTerrain, "misty", "薄雾场地", "Misty Terrain", "ミストフィールド", "薄雾场地（状态）", 6, intPtr(5), nil},
	{KindTerrain, "psychic", "精神场地", "Psychic Terrain", "サイコフィールド", "精神场地（状态）", 7, intPtr(5), nil},
	// Status (kind=3)
	{KindStatus, "burn", "灼伤", "Burn", "やけど", "灼伤（状态）", 1, nil, nil},
	{KindStatus, "paralysis", "麻痹", "Paralysis", "まひ", "麻痹（状态）", 1, nil, nil},
	{KindStatus, "poison", "中毒", "Poison", "どく", "中毒（状态）", 1, nil, nil},
	{KindStatus, "bad-poison", "剧毒", "Bad Poison", "もうどく", "剧毒（状态）", 1, nil, nil},
	{KindStatus, "sleep", "睡眠", "Sleep", "ねむり", "睡眠（状态）", 1, nil, nil},
	{KindStatus, "freeze", "冰冻", "Freeze", "こおり", "冰冻（状态）", 1, nil, nil},
	{KindStatus, "frostbite", "冻伤", "Frostbite", "こおり", "冻伤（状态）", 8, nil, nil},
	{KindStatus, "confusion", "混乱", "Confusion", "こんらん", "混乱（状态）", 1, nil, nil},
	{KindStatus, "infatuation", "着迷", "Infatuation", "メロメロ", "着迷（状态）", 2, nil, nil},
	// Side conditions (kind=4)
	{KindSide, "reflect", "反射壁", "Reflect", "リフレクター", "反射壁（状态）", 1, intPtr(5), nil},
	{KindSide, "light-screen", "光墙", "Light Screen", "ひかりのかべ", "光墙（状态）", 1, intPtr(5), nil},
	{KindSide, "aurora-veil", "极光幕", "Aurora Veil", "オーロラベール", "极光幕（状态）", 7, intPtr(5), nil},
	{KindSide, "spikes", "撒菱", "Spikes", "まきびし", "撒菱（状态）", 2, nil, intPtr(3)},
	{KindSide, "toxic-spikes", "毒菱", "Toxic Spikes", "どくびし", "毒菱（状态）", 4, nil, intPtr(2)},
	{KindSide, "stealth-rock", "隐形岩", "Stealth Rock", "ステルスロック", "隐形岩（状态）", 4, nil, nil},
	{KindSide, "sticky-web", "黏黏网", "Sticky Web", "ねばねばネット", "黏黏网（状态）", 6, nil, nil},
	{KindSide, "tailwind", "顺风", "Tailwind", "おいかぜ", "顺风（状态）", 4, intPtr(4), nil},
	// Field conditions (kind=5)
	{KindField, "trick-room", "戏法空间", "Trick Room", "トリックルーム", "戏法空间（状态）", 4, intPtr(5), nil},
	{KindField, "gravity", "重力", "Gravity", "じゅうりょく", "重力（状态）", 4, intPtr(5), nil},
	{KindField, "magic-room", "魔法空间", "Magic Room", "マジックルーム", "魔法空间（状态）", 5, intPtr(5), nil},
	{KindField, "wonder-room", "奇妙空间", "Wonder Room", "ワンダールーム", "奇妙空间（状态）", 5, intPtr(5), nil},
}

// BuildFieldEffectPageURL builds the 52Poké Wiki URL for a field effect seed.
func BuildFieldEffectPageURL(seed FieldEffectSeed) string {
	return BuildWikiURL(seed.WikiTitle)
}

var (
	reChineseChar       = regexp.MustCompile(`[\p{Han}]`)
	reNonNameNoise      = regexp.MustCompile(`世代|相關|相关|目录|Deutsch|Español`)
	reLeadingDigits     = regexp.MustCompile(`^(\d{1,4})`)
	reBracketedVersion  = regexp.MustCompile(`[《「](.+?)[》」]`)
	reBracketStrip      = regexp.MustCompile(`\[.*?\]`)
	reGenCNChange       = regexp.MustCompile(`第([一二三四五六七八九十]+)世代`)
	reOnlyInPrefix      = regexp.MustCompile(`^(?:仅在|僅在)|中$`)
	reWgCategories      = regexp.MustCompile(`"wgCategories"\s*:\s*\[([^\]]+)\]`)
	reMoveGenCat        = regexp.MustCompile(`^第([一二三四五六七八九十]+)世代招式$`)
	reMovePower         = regexp.MustCompile(`威力\s+(\d+|—)`)
	reMoveAcc           = regexp.MustCompile(`命中\s+(\d+|—)`)
	reMovePP            = regexp.MustCompile(`[PＰ]{2}\s+(\d+)`)
	reBagPocket         = regexp.MustCompile(`口袋\s+([^\n ]+)`)
	abilityTableGenList = []int{3, 4, 5, 6, 7, 8, 9}
)

var targetItemCategories = []struct {
	Key   string
	Value string
}{
	{"宝可梦使用的Z纯晶", "Z纯晶"},
	{"寶可夢使用的Z純晶", "Z纯晶"},
	{"携带物品", "携带物品"},
	{"攜帶物品", "携带物品"},
	{"超级石", "超级石"},
	{"超級石", "超级石"},
	{"树果", "树果"},
	{"樹果", "树果"},
}

func looksLikeChineseName(s string) bool {
	return s != "" && reChineseChar.MatchString(s) && !reNonNameNoise.MatchString(s)
}

func stripEditBrackets(s string) string {
	return strings.TrimSpace(reBracketStrip.ReplaceAllString(CleanInlineText(s), ""))
}

func truncateRunes(s string, maxLen int) string {
	if maxLen <= 0 {
		return s
	}
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen])
}

// --- Generation & Section Helpers (ported from Python generations.py) ---

// IsVersionExclusiveMarker returns true if a heading starts with "仅在"/"僅在".
func IsVersionExclusiveMarker(line string) bool {
	trimmed := strings.TrimSpace(line)
	return strings.HasPrefix(trimmed, "仅在") || strings.HasPrefix(trimmed, "僅在")
}

func normalizePunctForVersion(s string) string {
	r := strings.NewReplacer("！", "!", "？", "?", "，", ",", "。", ".", "：", ":", "；", ";")
	return r.Replace(s)
}

func matchGameVersionName(versionName string) (int, string, bool) {
	norm := normalizePunctForVersion(strings.TrimSpace(versionName))
	if norm == "" {
		return 0, "", false
	}
	if info, ok := GameVersionInfo[norm]; ok {
		return info.Generation, info.Code, true
	}
	// Longest substring match (so "Let's Go! 皮卡丘" beats "皮卡丘")
	bestLen := 0
	var best GameVersionMeta
	found := false
	for k, info := range GameVersionInfo {
		if strings.Contains(norm, k) || strings.Contains(k, norm) {
			if len([]rune(k)) > bestLen {
				bestLen = len([]rune(k))
				best = info
				found = true
			}
		}
	}
	if found {
		return best.Generation, best.Code, true
	}
	return 0, "", false
}

// DetectGenerationMarker extracts (generation, gameVersionCode, ok) from a heading line
// such as "第六世代", "《白金》", "仅在传说 阿尔宙斯中", or "《Pokémon Champions》".
func DetectGenerationMarker(line string) (int, string, bool) {
	line = CleanInlineText(line)
	if line == "" {
		return 0, "", false
	}
	if m := reGenCNChange.FindStringSubmatch(line); len(m) == 2 {
		if g, ok := parseChineseGenNum(m[1]); ok {
			return g, "", true
		}
	}
	// Bracketed game version name like 《白金》 / 《剑／盾》
	if loc := reBracketedVersion.FindStringSubmatchIndex(line); len(loc) == 4 {
		verName := line[loc[2]:loc[3]]
		rem := line[:loc[0]] + line[loc[1]:]
		rem = strings.NewReplacer(" ", "", "\t", "", "《", "", "》", "", "「", "", "」", "").Replace(rem)
		if len([]rune(rem)) <= 4 {
			if g, code, ok := matchGameVersionName(verName); ok {
				return g, code, true
			}
		}
	}
	// Bare "仅在XXX中" without book brackets
	bare := strings.TrimSpace(reOnlyInPrefix.ReplaceAllString(line, ""))
	if bare != "" && bare != line {
		if g, code, ok := matchGameVersionName(bare); ok {
			return g, code, true
		}
	}
	if strings.Contains(strings.ToLower(line), "champions") {
		return 99, "CHAMP", true
	}
	return 0, "", false
}

// ExtractGenerationChanges extracts DOM-based generation change records under a heading
// (default headingLevel=2: h2 -> h3 markers; headingLevel=3: h3 -> h4 markers).
func ExtractGenerationChanges(html, heading string, headingLevel int) []GenerationRecord {
	if headingLevel < 2 || headingLevel > 4 {
		headingLevel = 2
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil
	}
	headingTag := "h" + strconv.Itoa(headingLevel)
	markerTag := "h" + strconv.Itoa(headingLevel+1)
	stopTags := make(map[string]bool)
	for lvl := 1; lvl <= headingLevel; lvl++ {
		stopTags["h"+strconv.Itoa(lvl)] = true
	}

	var target *goquery.Selection
	doc.Find(headingTag).EachWithBreak(func(_ int, h *goquery.Selection) bool {
		if stripEditBrackets(h.Text()) == heading {
			target = h
			return false
		}
		return true
	})
	if target == nil {
		return nil
	}

	var records []GenerationRecord
	seen := make(map[string]bool)
	curGen := 0
	curGV := ""
	curExclusive := false
	var buf []string

	flush := func() {
		if curGen > 0 && len(buf) > 0 {
			summary := ToSimplified(truncateRunes(CleanWikiSummary(strings.Join(buf, " ")), 500))
			if summary != "" {
				key := strconv.Itoa(curGen) + "|" + curGV + "|" + summary
				if !seen[key] {
					seen[key] = true
					records = append(records, GenerationRecord{
						Generation:       curGen,
						GameVersionCode:  curGV,
						Description:      summary,
						VersionExclusive: curExclusive,
					})
				}
			}
		}
		buf = nil
	}

	for sib := target.Next(); sib.Length() > 0; sib = sib.Next() {
		nodeName := goquery.NodeName(sib)
		if stopTags[nodeName] {
			break
		}
		if nodeName == markerTag {
			line := stripEditBrackets(sib.Text())
			if g, gv, ok := DetectGenerationMarker(line); ok {
				flush()
				curGen = g
				curGV = gv
				curExclusive = IsVersionExclusiveMarker(line)
			}
			continue
		}
		if curGen == 0 {
			continue
		}
		switch nodeName {
		case "ul", "ol":
			sib.ChildrenFiltered("li").Each(func(_ int, li *goquery.Selection) {
				if t := CleanInlineText(li.Text()); t != "" {
					buf = append(buf, t)
				}
			})
		case "dl":
			sib.ChildrenFiltered("dt, dd").Each(func(_ int, ch *goquery.Selection) {
				if t := CleanInlineText(ch.Text()); t != "" {
					buf = append(buf, t)
				}
			})
		case "table":
			var rowsTxt []string
			sib.Find("tr").Each(func(_ int, tr *goquery.Selection) {
				var cells []string
				tr.Find("th, td").Each(func(_ int, td *goquery.Selection) {
					if c := CleanInlineText(td.Text()); c != "" {
						cells = append(cells, c)
					}
				})
				if len(cells) > 0 {
					rowsTxt = append(rowsTxt, strings.Join(cells, " "))
				}
			})
			if len(rowsTxt) > 0 {
				buf = append(buf, strings.Join(rowsTxt, " "))
			}
		case "p", "div":
			if t := CleanInlineText(sib.Text()); t != "" {
				buf = append(buf, t)
			}
		}
	}
	flush()

	sort.SliceStable(records, func(i, j int) bool {
		return records[i].Generation < records[j].Generation
	})
	return records
}

// SectionTextByExactHeading returns cleaned section text under an exact heading match,
// stopping at same/higher headings or any excluded child subheading.
func SectionTextByExactHeading(html, heading string, level int, excludeSubheadings []string) string {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return ""
	}
	tagName := "h" + strconv.Itoa(level)
	subTag := "h" + strconv.Itoa(level+1)
	stopTags := make(map[string]bool)
	for lvl := 1; lvl <= level; lvl++ {
		stopTags["h"+strconv.Itoa(lvl)] = true
	}
	excludeSet := make(map[string]bool, len(excludeSubheadings))
	for _, ex := range excludeSubheadings {
		excludeSet[ex] = true
	}

	var target *goquery.Selection
	doc.Find(tagName).EachWithBreak(func(_ int, h *goquery.Selection) bool {
		if stripEditBrackets(h.Text()) == heading {
			target = h
			return false
		}
		return true
	})
	if target == nil {
		return ""
	}

	var chunks []string
	for sib := target.Next(); sib.Length() > 0; sib = sib.Next() {
		name := goquery.NodeName(sib)
		if stopTags[name] {
			break
		}
		if len(excludeSet) > 0 && name == subTag {
			if excludeSet[stripEditBrackets(sib.Text())] {
				break
			}
		}
		if t := CleanBlockText(sib.Text()); t != "" {
			chunks = append(chunks, t)
		}
	}
	return ToSimplified(strings.TrimSpace(strings.Join(chunks, "\n")))
}

// SectionTextByHeading returns section text under the first heading containing headingText.
func SectionTextByHeading(html, headingText string, level int) string {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return ""
	}
	tagName := "h" + strconv.Itoa(level)
	stopTags := make(map[string]bool)
	for lvl := 1; lvl <= level; lvl++ {
		stopTags["h"+strconv.Itoa(lvl)] = true
	}
	var target *goquery.Selection
	doc.Find(tagName).EachWithBreak(func(_ int, h *goquery.Selection) bool {
		if strings.Contains(ToSimplified(stripEditBrackets(h.Text())), headingText) {
			target = h
			return false
		}
		return true
	})
	if target == nil {
		return ""
	}
	var chunks []string
	for sib := target.Next(); sib.Length() > 0; sib = sib.Next() {
		if stopTags[goquery.NodeName(sib)] {
			break
		}
		if t := CleanBlockText(sib.Text()); t != "" {
			chunks = append(chunks, t)
		}
	}
	return ToSimplified(strings.TrimSpace(strings.Join(chunks, "\n")))
}

// ExtractBattleEffect extracts the "对战中" battle effect from an ability detail page.
func ExtractBattleEffect(html, parentHeading string) string {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return ""
	}
	var parent *goquery.Selection
	doc.Find("h2").EachWithBreak(func(_ int, h *goquery.Selection) bool {
		if strings.Contains(ToSimplified(stripEditBrackets(h.Text())), parentHeading) {
			parent = h
			return false
		}
		return true
	})
	if parent == nil {
		return ""
	}

	// Case 1: look for h3 "对战中" / "對戰中"
	var battleH3 *goquery.Selection
	hasAnyH3 := false
	for sib := parent.Next(); sib.Length() > 0; sib = sib.Next() {
		name := goquery.NodeName(sib)
		if name == "h2" {
			break
		}
		if name == "h3" {
			hasAnyH3 = true
			txt := stripEditBrackets(sib.Text())
			if strings.Contains(txt, "对战中") || strings.Contains(txt, "對戰中") {
				battleH3 = sib
				break
			}
		}
	}

	var chunks []string
	if battleH3 != nil {
		for sib := battleH3.Next(); sib.Length() > 0; sib = sib.Next() {
			name := goquery.NodeName(sib)
			if name == "h2" || name == "h3" {
				break
			}
			if t := CleanBlockText(sib.Text()); t != "" {
				chunks = append(chunks, t)
			}
		}
		return ToSimplified(strings.TrimSpace(strings.Join(chunks, "\n")))
	}

	// Case 2 & 3: take content before first h3 (or entire h2 section if no h3)
	for sib := parent.Next(); sib.Length() > 0; sib = sib.Next() {
		name := goquery.NodeName(sib)
		if name == "h2" || (hasAnyH3 && name == "h3") {
			break
		}
		if t := CleanBlockText(sib.Text()); t != "" {
			chunks = append(chunks, t)
		}
	}
	return ToSimplified(strings.TrimSpace(strings.Join(chunks, "\n")))
}

// ExtractIntroNames extracts (nameJa, nameEn) from wiki intro prose or infobox card layout.
func ExtractIntroNames(html, nameZh string) (string, string) {
	if nameZh == "" {
		return "", ""
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return "", ""
	}
	// Replace ︰ (U+FE30, vertical two dot leader) before NFKC because NFKC decomposes it to ".."
	rawText := strings.ReplaceAll(doc.Text(), "︰", ":")
	text := NormalizeNFKC(rawText)
	escaped := regexp.QuoteMeta(NormalizeNFKC(nameZh))

	// Strategy 1: parenthetical intro "名称（日文︰XXX，英文︰YYY）"
	reParen := regexp.MustCompile(
		escaped + `\s*[(（]日文[︰:：]\s*([^，,)）\n\p{Han}]+)[，,][\s\S]{0,40}?英文[︰:：]\s*([^，,)）\n\p{Han}]+)`,
	)
	if m := reParen.FindStringSubmatch(text); len(m) == 3 {
		return CleanInlineText(m[1]), CleanInlineText(m[2])
	}

	// Strategy 2: card/infobox layout
	reCard := regexp.MustCompile(`(?m)^` + escaped + `\s*\n(.+)\n\s*\n([A-Z][A-Za-z0-9 \-']+)[\x{200b}-\x{200f}]*\s*\n`)
	if m := reCard.FindStringSubmatch(text); len(m) == 3 {
		return CleanInlineText(m[1]), CleanInlineText(m[2])
	}
	return "", ""
}

// --- Move List & Detail Parsers ---

// Reserved primary key ranges for unnumbered/stub catalog entries.
// Official numbered entries use their canonical number directly as primary key `id`:
//   - pokemon:   1..1025+ (National Pokédex number)
//   - abilities: 1..320+  (Official ability index; unnumbered >= 10001)
//   - moves:     1..920+  (Official move index; G-Max/unnumbered >= 10001; EnsureMove stubs >= 900001)
const (
	UnnumberedMoveIDBase    = 10001
	StubMoveIDBase          = 900001
	UnnumberedAbilityIDBase = 10001
)

// ParseMoveListPage parses 52Poké 招式列表 HTML into MoveSeed records using header column indices.
func ParseMoveListPage(html string) []MoveSeed {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil
	}
	var seeds []MoveSeed
	seen := make(map[string]bool)
	nextUnnumberedID := UnnumberedMoveIDBase
	currentGen := 1

	doc.Find("h2, h3, table").Each(func(_ int, sel *goquery.Selection) {
		nodeName := goquery.NodeName(sel)
		if nodeName == "h2" || nodeName == "h3" {
			if g, _, ok := DetectGenerationMarker(stripEditBrackets(sel.Text())); ok {
				currentGen = g
			} else if gPtr := ParseGenerationFromText(sel.Text()); gPtr != nil {
				currentGen = *gPtr
			}
			return
		}

		rows := sel.Find("tr")
		if rows.Length() < 2 {
			return
		}
		col := map[string]int{}
		rows.Eq(0).Find("th, td").Each(func(i int, cell *goquery.Selection) {
			col[ToSimplified(CleanInlineText(cell.Text()))] = i
		})
		nameIdx, hasName := col["中文名"]
		typeIdx, hasType := col["属性"]
		catIdx, hasCat := col["分类"]
		if !hasName || !hasType || !hasCat {
			return
		}
		numIdx, hasNum := col["编号"]
		jaIdx, hasJa := col["日文名"]
		enIdx, hasEn := col["英文名"]
		powIdx, hasPow := col["威力"]
		accIdx, hasAcc := col["命中"]
		ppIdx, hasPP := col["PP"]
		if !hasPP {
			ppIdx, hasPP = col["ＰＰ"]
		}
		descIdx, hasDesc := col["说明"]

		rows.Slice(1, rows.Length()).Each(func(_ int, tr *goquery.Selection) {
			cells := tr.Find("th, td")
			if cells.Length() <= nameIdx {
				return
			}
			nameZh := ToSimplified(CleanInlineText(cells.Eq(nameIdx).Text()))
			if !looksLikeChineseName(nameZh) {
				return
			}

			var numPtr *int
			if hasNum && cells.Length() > numIdx {
				rawNum := CleanInlineText(cells.Eq(numIdx).Text())
				if m := reLeadingDigits.FindStringSubmatch(rawNum); len(m) == 2 {
					if v, convErr := strconv.Atoi(m[1]); convErr == nil && v > 0 {
						numPtr = &v
					}
				}
			}

			// Dedup by canonical move number when present (preserving same-name physical/special Z-moves 622..657),
			// and by Chinese name for unnumbered moves (e.g., G-Max moves assigned deterministic 10001.. IDs).
			var seenKey string
			if numPtr != nil {
				seenKey = "num:" + strconv.Itoa(*numPtr)
			} else {
				seenKey = "name:" + nameZh
			}
			if seen[seenKey] {
				return
			}
			if numPtr == nil {
				assigned := nextUnnumberedID
				nextUnnumberedID++
				numPtr = &assigned
			}
			var detailURL string
			if a := cells.Eq(nameIdx).Find("a[href]").First(); a.Length() > 0 {
				if href, ok := a.Attr("href"); ok {
					detailURL = ResolveWikiHref(href)
				}
			}
			if detailURL == "" {
				detailURL = BuildMovePageURL(nameZh)
			}

			var nameJa, nameEn, desc string
			if hasJa && cells.Length() > jaIdx {
				nameJa = CleanInlineText(cells.Eq(jaIdx).Text())
			}
			if hasEn && cells.Length() > enIdx {
				nameEn = CleanInlineText(cells.Eq(enIdx).Text())
			}
			var typeName, category string
			if cells.Length() > typeIdx {
				typeName = NormalizeTypeName(cells.Eq(typeIdx).Text())
			}
			if cells.Length() > catIdx {
				category = normalizeMoveCategory(cells.Eq(catIdx).Text())
			}
			var power, acc, pp *int
			if hasPow && cells.Length() > powIdx {
				power = ParseNullableInt(cells.Eq(powIdx).Text())
			}
			if hasAcc && cells.Length() > accIdx {
				acc = ParseNullableInt(cells.Eq(accIdx).Text())
			}
			if hasPP && cells.Length() > ppIdx {
				pp = ParseNullableInt(cells.Eq(ppIdx).Text())
			}
			if hasDesc && cells.Length() > descIdx {
				desc = ToSimplified(CleanWikiSummary(cells.Eq(descIdx).Text()))
			}

			gen := currentGen
			seen[seenKey] = true
			seeds = append(seeds, MoveSeed{
				Number:               numPtr,
				NameZh:               nameZh,
				NameJa:               nameJa,
				NameEn:               nameEn,
				Type:                 typeName,
				Category:             category,
				Power:                power,
				Accuracy:             acc,
				PP:                   pp,
				Description:          desc,
				IntroducedGeneration: &gen,
				DetailURL:            detailURL,
			})
		})
	})

	return seeds
}

func extractMoveInfoFromHTML(html, nameZh string) MovePayload {
	var info MovePayload
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return info
	}

	// 1. Parse wgCategories from inline scripts (type, category, introduced_generation)
	doc.Find("script").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		txt := s.Text()
		if !strings.Contains(txt, "wgCategories") {
			return true
		}
		m := reWgCategories.FindStringSubmatch(txt)
		if len(m) < 2 {
			return false
		}
		for _, rawCat := range strings.Split(m[1], ",") {
			cat := ToSimplified(strings.Trim(strings.TrimSpace(rawCat), `"'`))
			if strings.HasSuffix(cat, "属性招式") && info.Type == "" {
				if t := NormalizeTypeName(strings.TrimSuffix(cat, "属性招式")); t != "" {
					info.Type = t
				}
			} else if strings.HasSuffix(cat, "招式") && !strings.HasSuffix(cat, "属性招式") && info.Category == "" {
				if c := normalizeMoveCategory(strings.TrimSuffix(cat, "招式")); c != "" {
					info.Category = c
				}
			}
			if gm := reMoveGenCat.FindStringSubmatch(cat); len(gm) == 2 && info.IntroducedGeneration == nil {
				if g, ok := parseChineseGenNum(gm[1]); ok {
					info.IntroducedGeneration = intPtr(g)
				}
			}
		}
		return false
	})

	// 2. Parse infobox roundy table for power, accuracy, PP, description
	doc.Find("table.roundy").EachWithBreak(func(_ int, tbl *goquery.Selection) bool {
		txt := ToSimplified(CleanInlineText(tbl.Text()))
		if !strings.Contains(txt, "属性") || !strings.Contains(txt, "威力") {
			return true
		}
		if nameZh != "" && info.Description == "" {
			reDesc := regexp.MustCompile(regexp.QuoteMeta(nameZh) + `\s+\S+\s+[A-Za-z0-9\s'\-\.]+\s+(.+?)\s*(?:对战|對戰)`)
			if m := reDesc.FindStringSubmatch(txt); len(m) == 2 {
				d := ToSimplified(strings.TrimSpace(m[1]))
				if len([]rune(d)) > 2 {
					info.Description = d
				}
			}
		}
		if m := reMovePower.FindStringSubmatch(txt); len(m) == 2 && m[1] != "—" && info.Power == nil {
			info.Power = ParseNullableInt(m[1])
		}
		if m := reMoveAcc.FindStringSubmatch(txt); len(m) == 2 && m[1] != "—" && info.Accuracy == nil {
			info.Accuracy = ParseNullableInt(m[1])
		}
		if m := reMovePP.FindStringSubmatch(txt); len(m) == 2 && info.PP == nil {
			info.PP = ParseNullableInt(m[1])
		}
		return false
	})

	return info
}

// NormalizeMoveDetailPage merges list seed with parsed 52Poké move detail page data.
func NormalizeMoveDetailPage(page *RawPage, seed MoveSeed) MovePayload {
	nameZh := ToSimplified(seed.NameZh)
	if nameZh == "" {
		nameZh = seed.NameZh
	}
	payload := MovePayload{
		Number:               seed.Number,
		NameZh:               nameZh,
		NameJa:               seed.NameJa,
		NameEn:               seed.NameEn,
		Type:                 NormalizeTypeName(seed.Type),
		Category:             normalizeMoveCategory(seed.Category),
		Power:                seed.Power,
		Accuracy:             seed.Accuracy,
		PP:                   seed.PP,
		Description:          ToSimplified(seed.Description),
		IntroducedGeneration: seed.IntroducedGeneration,
		Source:               page,
	}
	if page == nil || page.HTML == "" {
		if payload.Description == "" {
			payload.Description = "暂无说明"
		}
		return payload
	}

	if payload.NameJa == "" || payload.NameEn == "" {
		ja, en := ExtractIntroNames(page.HTML, nameZh)
		if payload.NameJa == "" {
			payload.NameJa = ja
		}
		if payload.NameEn == "" {
			payload.NameEn = en
		}
	}

	if effect := SectionTextByHeading(page.HTML, "招式附加效果", 2); effect != "" {
		payload.EffectDetail = truncateRunes(CleanWikiSummary(effect), 2000)
	}

	// Fallback HTML extraction when seed lacks basic info (e.g. backfill of stub moves)
	if payload.Type == "" || payload.Category == "" || payload.Description == "" || payload.IntroducedGeneration == nil {
		htmlInfo := extractMoveInfoFromHTML(page.HTML, nameZh)
		if payload.Type == "" {
			payload.Type = htmlInfo.Type
		}
		if payload.Category == "" {
			payload.Category = htmlInfo.Category
		}
		if payload.Power == nil {
			payload.Power = htmlInfo.Power
		}
		if payload.Accuracy == nil {
			payload.Accuracy = htmlInfo.Accuracy
		}
		if payload.PP == nil {
			payload.PP = htmlInfo.PP
		}
		if payload.Description == "" {
			payload.Description = htmlInfo.Description
		}
		if payload.IntroducedGeneration == nil {
			payload.IntroducedGeneration = htmlInfo.IntroducedGeneration
		}
	}
	if payload.Description == "" {
		payload.Description = "暂无说明"
	}

	for _, heading := range []string{"招式变更", "招式變更"} {
		changes := ExtractGenerationChanges(page.HTML, heading, 2)
		if len(changes) > 0 {
			for i := range changes {
				changes[i].Notes = ToSimplified("来自 52Poké " + heading + "章节。")
			}
			payload.Generations = changes
			break
		}
	}

	return payload
}

// --- Ability List & Detail Parsers ---

// ParseAbilityListPage parses 52Poké 特性列表 HTML using header column indices and heading/table-order generations.
func ParseAbilityListPage(html string) []AbilitySeed {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil
	}
	var seeds []AbilitySeed
	seenIdx := make(map[string]int) // "num:<id>" or "name:<nameZh>" -> index in seeds (keep last)
	tableIndex := 0
	headingGen := 0

	doc.Find("h2, h3, table").Each(func(_ int, sel *goquery.Selection) {
		nodeName := goquery.NodeName(sel)
		if nodeName == "h2" || nodeName == "h3" {
			txt := stripEditBrackets(sel.Text())
			if g, _, ok := DetectGenerationMarker(txt); ok {
				headingGen = g
			} else if gPtr := ParseGenerationFromText(txt); gPtr != nil {
				headingGen = *gPtr
			} else {
				headingGen = 0
			}
			return
		}

		rows := sel.Find("tr")
		if rows.Length() < 2 {
			return
		}
		col := map[string]int{}
		rows.Eq(0).Find("th, td").Each(func(i int, cell *goquery.Selection) {
			col[ToSimplified(CleanInlineText(cell.Text()))] = i
		})
		numIdx, hasNum := col["编号"]
		nameIdx, hasName := col["中文名"]
		enIdx, hasEn := col["英文名"]
		descIdx, hasDesc := col["说明"]
		if !hasName || !hasEn || (!hasNum && !hasDesc) {
			return
		}
		jaIdx, hasJa := col["日文名"]

		gen := CurrentMaxMainlineGeneration
		if headingGen > 0 {
			gen = headingGen
		} else if tableIndex < len(abilityTableGenList) {
			gen = abilityTableGenList[tableIndex]
		} else {
			// Abilities debuted in Gen 3, so untitled tables beyond the static list map to Gen 3 + tableIndex.
			gen = 3 + tableIndex
		}
		tableIndex++

		rows.Slice(1, rows.Length()).Each(func(_ int, tr *goquery.Selection) {
			cells := tr.Find("th, td")
			if cells.Length() <= nameIdx || cells.Length() <= enIdx {
				return
			}
			nameZh := ToSimplified(CleanInlineText(cells.Eq(nameIdx).Text()))
			if !looksLikeChineseName(nameZh) {
				return
			}

			// Allow unnumbered rows (e.g. Champions-exclusive abilities marked "—" or "?") with
			// Number=nil so UpsertAbilityDetail assigns stable IDs >= UnnumberedAbilityIDBase.
			var numPtr *int
			if hasNum && cells.Length() > numIdx {
				rawNum := CleanInlineText(cells.Eq(numIdx).Text())
				if m := reLeadingDigits.FindStringSubmatch(rawNum); len(m) == 2 {
					if numVal, convErr := strconv.Atoi(m[1]); convErr == nil && numVal > 0 {
						v := numVal
						numPtr = &v
					}
				}
			}

			var detailURL string
			if a := cells.Eq(nameIdx).Find("a[href]").First(); a.Length() > 0 {
				if href, ok := a.Attr("href"); ok {
					detailURL = ResolveWikiHref(href)
				}
			}
			if detailURL == "" {
				detailURL = BuildAbilityPageURL(nameZh)
			}

			var nameJa, nameEn, desc string
			if hasJa && cells.Length() > jaIdx {
				nameJa = CleanInlineText(cells.Eq(jaIdx).Text())
			}
			if cells.Length() > enIdx {
				nameEn = CleanInlineText(cells.Eq(enIdx).Text())
			}
			if hasDesc && cells.Length() > descIdx {
				desc = ToSimplified(CleanWikiSummary(cells.Eq(descIdx).Text()))
			}

			gCopy := gen
			item := AbilitySeed{
				Number:               numPtr,
				NameZh:               nameZh,
				NameJa:               nameJa,
				NameEn:               nameEn,
				Description:          desc,
				IntroducedGeneration: &gCopy,
				DetailURL:            detailURL,
			}
			var seenKey string
			if numPtr != nil {
				seenKey = "num:" + strconv.Itoa(*numPtr)
			} else {
				seenKey = "name:" + nameZh
			}
			if prevIdx, exists := seenIdx[seenKey]; exists {
				seeds[prevIdx] = item
			} else {
				seenIdx[seenKey] = len(seeds)
				seeds = append(seeds, item)
			}
		})
	})

	return seeds
}

// NormalizeAbilityDetailPage merges list seed with 52Poké ability detail page data.
func NormalizeAbilityDetailPage(page *RawPage, seed AbilitySeed) AbilityPayload {
	nameZh := ToSimplified(seed.NameZh)
	if nameZh == "" {
		nameZh = seed.NameZh
	}
	payload := AbilityPayload{
		Number:               seed.Number,
		NameZh:               nameZh,
		NameJa:               seed.NameJa,
		NameEn:               seed.NameEn,
		Description:          ToSimplified(seed.Description),
		IntroducedGeneration: seed.IntroducedGeneration,
		Source:               page,
	}
	if payload.Description == "" {
		payload.Description = "暂无说明"
	}
	if page == nil || page.HTML == "" {
		return payload
	}

	if payload.NameJa == "" || payload.NameEn == "" {
		ja, en := ExtractIntroNames(page.HTML, nameZh)
		if payload.NameJa == "" {
			payload.NameJa = ja
		}
		if payload.NameEn == "" {
			payload.NameEn = en
		}
	}

	if eff := ExtractBattleEffect(page.HTML, "特性效果"); eff != "" {
		payload.EffectDetail = truncateRunes(CleanWikiSummary(eff), 2000)
	}

	for _, heading := range []string{"特性变更", "特性變更", "效果变更", "效果變更"} {
		changes := ExtractGenerationChanges(page.HTML, heading, 2)
		if len(changes) > 0 {
			for i := range changes {
				changes[i].Notes = ToSimplified("来自 52Poké " + heading + "章节。")
			}
			payload.Generations = changes
			break
		}
	}

	return payload
}

// --- Item List & Detail Parsers ---

// ParseItemListPage parses 52Poké 道具列表 HTML, restricted to battle-relevant item categories
// (携带物品, 超级石, Z纯晶, 树果) using header column indices, matching Python items.py.
func ParseItemListPage(html string) []ItemSeed {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil
	}
	var seeds []ItemSeed
	seen := make(map[string]bool)
	currentCategory := ""

	doc.Find("h2, h3, table").Each(func(_ int, sel *goquery.Selection) {
		nodeName := goquery.NodeName(sel)
		if nodeName == "h2" || nodeName == "h3" {
			headingNorm := NormalizeNFKC(stripEditBrackets(sel.Text()))
			matchedCat := ""
			for _, tc := range targetItemCategories {
				if strings.Contains(headingNorm, tc.Key) {
					matchedCat = tc.Value
					break
				}
			}
			// Reset category on non-target headings (e.g. 邮件/糖果/护符/材料)
			currentCategory = matchedCat
			return
		}
		if currentCategory == "" {
			return
		}
		rows := sel.Find("tr")
		if rows.Length() < 2 {
			return
		}
		col := map[string]int{}
		rows.Eq(0).Find("th, td").Each(func(i int, cell *goquery.Selection) {
			col[ToSimplified(CleanInlineText(cell.Text()))] = i
		})
		nameIdx, hasName := col["中文"]
		enIdx, hasEn := col["英文"]
		sumIdx, hasSum := col["道具说明"]
		if !hasSum {
			sumIdx, hasSum = col["道具說明"]
		}
		if !hasName || !hasEn || !hasSum {
			return
		}
		jaIdx, hasJa := col["日文"]

		rows.Slice(1, rows.Length()).Each(func(_ int, tr *goquery.Selection) {
			cells := tr.Find("th, td")
			maxIdx := nameIdx
			if enIdx > maxIdx {
				maxIdx = enIdx
			}
			if sumIdx > maxIdx {
				maxIdx = sumIdx
			}
			if cells.Length() <= maxIdx {
				return
			}
			nameZh := ToSimplified(CleanInlineText(cells.Eq(nameIdx).Text()))
			if !looksLikeChineseName(nameZh) || seen[nameZh] {
				return
			}

			var detailURL, imageURL string
			if a := cells.Eq(nameIdx).Find("a[href]").First(); a.Length() > 0 {
				if href, ok := a.Attr("href"); ok {
					detailURL = ResolveWikiHref(href)
				}
			}
			if detailURL == "" {
				detailURL = BuildItemPageURL(nameZh)
			}
			if img := cells.Eq(0).Find("img").First(); img.Length() > 0 {
				if src, ok := img.Attr("src"); ok && src != "" {
					imageURL = NormalizeMediaURL(src)
				}
			}

			var nameJa string
			if hasJa && cells.Length() > jaIdx {
				nameJa = CleanInlineText(cells.Eq(jaIdx).Text())
			}

			seen[nameZh] = true
			seeds = append(seeds, ItemSeed{
				NameZh:        nameZh,
				NameJa:        nameJa,
				NameEn:        CleanInlineText(cells.Eq(enIdx).Text()),
				Category:      currentCategory,
				EffectSummary: ToSimplified(CleanWikiSummary(cells.Eq(sumIdx).Text())),
				ImageURL:      imageURL,
				DetailURL:     detailURL,
			})
		})
	})

	return seeds
}

func pickItemImage(html string, seed ItemSeed) string {
	english := strings.ToLower(reNonAlphaNum.ReplaceAllString(seed.NameEn, ""))
	zhName := seed.NameZh
	zhSlug := strings.ReplaceAll(Slugify(seed.NameZh), "-", "")

	type cand struct {
		score int
		flen  int
		url   string
	}
	var ranked []cand
	for _, rawURL := range ExtractImageCandidates(html) {
		fn := ExtractFileName(rawURL)
		lower := strings.ToLower(fn)
		decoded, err := url.QueryUnescape(fn)
		if err != nil {
			decoded = fn
		}
		score := 0
		if english != "" && strings.Contains(lower, english) {
			score += 7
		}
		if zhName != "" && strings.Contains(decoded, zhName) {
			score += 8
		} else if zhSlug != "" && strings.Contains(lower, zhSlug) {
			score += 4
		}
		if strings.HasPrefix(lower, "dream_") && strings.Contains(lower, "sprite") {
			score += 5
		} else if strings.HasPrefix(lower, "bag_") && strings.Contains(lower, "sprite") {
			score += 3
		} else if strings.Contains(lower, "bag") || strings.Contains(lower, "item") {
			score += 2
		}
		if strings.Contains(lower, "icon") {
			score += 2
		}
		if strings.Contains(lower, "pocket_icon") {
			score -= 6
		}
		if strings.Contains(lower, "type") || strings.Contains(lower, "move") {
			score -= 5
		}
		if strings.Contains(lower, "_sv_") {
			score++
		}
		if score > 0 {
			ranked = append(ranked, cand{score: score, flen: len(fn), url: rawURL})
		}
	}
	if len(ranked) == 0 {
		return ""
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		return ranked[i].flen < ranked[j].flen
	})
	return NormalizeMediaURL(ranked[0].url)
}

// NormalizeItemDetailPage merges list seed with 52Poké item detail page data.
func NormalizeItemDetailPage(page *RawPage, seed ItemSeed) ItemPayload {
	nameZh := ToSimplified(seed.NameZh)
	if nameZh == "" {
		nameZh = seed.NameZh
	}
	payload := ItemPayload{
		NameZh:               nameZh,
		NameJa:               seed.NameJa,
		NameEn:               seed.NameEn,
		Category:             seed.Category,
		EffectSummary:        ToSimplified(CleanWikiSummary(seed.EffectSummary)),
		IntroducedGeneration: seed.IntroducedGeneration,
		ImageURL:             seed.ImageURL,
		Source:               page,
	}
	if payload.EffectSummary == "" {
		payload.EffectSummary = "暂无说明"
	}
	if page == nil || page.HTML == "" {
		return payload
	}

	if payload.NameJa == "" || payload.NameEn == "" {
		ja, en := ExtractIntroNames(page.HTML, nameZh)
		if payload.NameJa == "" {
			payload.NameJa = ja
		}
		if payload.NameEn == "" {
			payload.NameEn = en
		}
	}

	// Effect detail rules matching Python items.py:
	// - 树果: h3 "携带"
	// - others: h3 "效果" -> h2 "效果" (excluding h3 "效果变更") -> h2 "使用效果" -> h2 "游戏中"
	if seed.Category == "树果" {
		if txt := SectionTextByHeading(page.HTML, "携带", 3); txt != "" {
			payload.EffectDetail = truncateRunes(CleanWikiSummary(txt), 2000)
		}
	} else {
		var eff string
		if s := SectionTextByExactHeading(page.HTML, "效果", 3, nil); s != "" {
			eff = s
		} else if s := SectionTextByExactHeading(page.HTML, "效果", 2, []string{"效果变更", "效果變更"}); s != "" {
			eff = s
		} else if s := SectionTextByExactHeading(page.HTML, "使用效果", 2, nil); s != "" {
			eff = s
		} else if s := SectionTextByExactHeading(page.HTML, "游戏中", 2, nil); s != "" {
			eff = s
		}
		if eff != "" {
			payload.EffectDetail = truncateRunes(CleanWikiSummary(eff), 2000)
		}
	}

	if payload.Category == "" {
		bagInfo := SectionTextByHeading(page.HTML, "包包信息", 2)
		if m := reBagPocket.FindStringSubmatch(bagInfo); len(m) == 2 {
			payload.Category = ToSimplified(strings.TrimSpace(m[1]))
		}
	}

	// Generation changes: try h2 first, then h3 (e.g. Never-Melt Ice)
	for _, heading := range []string{"效果变更", "效果變更"} {
		changes := ExtractGenerationChanges(page.HTML, heading, 2)
		if len(changes) == 0 {
			changes = ExtractGenerationChanges(page.HTML, heading, 3)
		}
		if len(changes) > 0 {
			for i := range changes {
				changes[i].Notes = ToSimplified("来自 52Poké " + heading + "章节。")
			}
			payload.Generations = changes
			break
		}
	}

	if payload.IntroducedGeneration == nil {
		if doc, err := goquery.NewDocumentFromReader(strings.NewReader(page.HTML)); err == nil {
			if m := reGenCNChange.FindStringSubmatch(doc.Text()); len(m) == 2 {
				if g, ok := parseChineseGenNum(m[1]); ok {
					payload.IntroducedGeneration = intPtr(g)
				}
			}
		}
	}

	if img := pickItemImage(page.HTML, seed); img != "" {
		payload.ImageURL = img
	}

	return payload
}

// --- Field Effect Detail Parser ---

// NormalizeFieldEffectDetailPage parses a 52Poké field effect page into FieldEffectPayload.
func NormalizeFieldEffectDetailPage(page *RawPage, seed FieldEffectSeed) FieldEffectPayload {
	introGen := seed.IntroducedGeneration
	payload := FieldEffectPayload{
		Kind:                 seed.Kind,
		Key:                  seed.Key,
		NameZh:               seed.NameZh,
		NameEn:               seed.NameEn,
		NameJa:               seed.NameJa,
		IntroducedGeneration: &introGen,
		MaxTurns:             seed.MaxTurns,
		MaxLayers:            seed.MaxLayers,
		Source:               page,
	}
	if page == nil || page.HTML == "" {
		return payload
	}

	if payload.NameJa == "" || payload.NameEn == "" {
		ja, en := ExtractIntroNames(page.HTML, seed.NameZh)
		if payload.NameJa == "" {
			payload.NameJa = ja
		}
		if payload.NameEn == "" {
			payload.NameEn = en
		}
	}

	if eff := SectionTextByHeading(page.HTML, "效果", 2); eff != "" {
		payload.Description = truncateRunes(CleanWikiSummary(eff), 1000)
	}

	for _, heading := range []string{"效果变更", "效果變更", "变更", "變更"} {
		changes := ExtractGenerationChanges(page.HTML, heading, 2)
		if len(changes) > 0 {
			payload.Generations = changes
			break
		}
	}

	return payload
}

func normalizeMoveCategory(s string) string {
	s = ToSimplified(CleanInlineText(s))
	switch {
	case strings.Contains(s, "物理"):
		return "物理"
	case strings.Contains(s, "特殊"):
		return "特殊"
	case strings.Contains(s, "变化"):
		return "变化"
	default:
		return ""
	}
}
