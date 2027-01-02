package wiki52poke

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/fakedplains/pokemon-localdex/internal/source/snapshot"
)

// LearnsetEntry represents one move learned by a Pokemon form in a generation.
type LearnsetEntry struct {
	MoveNameZh      string
	LearnMethod     string // level-up, evolution, tm, hm, egg, tutor, pre-evolution, special-event, form-change
	Level           *int
	TMNumber        string
	GameVersionCode string
	Notes           string
	formHint        string // internal only, used for dispatching form-change moves
}

var (
	rePureDigits   = regexp.MustCompile(`^\d+$`)
	reTMNumExtract = regexp.MustCompile(`(\d+)`)
	reToggleNumCls = regexp.MustCompile(`^toggle-\d+[a-zA-Z0-9]*$`)
	reBookBrackets = regexp.MustCompile(`[《》]`)
)

// LearnsetCacheKey returns the cache key for a Pokemon's generation learnset page.
func LearnsetCacheKey(dexNumber, generation int) string {
	return fmt.Sprintf("pokemon-%04d-gen-%d-moves", dexNumber, generation)
}

var learnsetGameVersionPatterns = []struct {
	Pattern string
	Code    string
}{
	{"let's go! 皮卡丘let's go! 伊布", "LPLE"},
	{"let's go!皮卡丘／let's go!伊布", "LPLE"},
	{"let's go!皮卡丘/let's go!伊布", "LPLE"},
	{"欧米伽红宝石阿尔法蓝宝石", "ORAS"},
	{"欧米伽红宝石／阿尔法蓝宝石", "ORAS"},
	{"欧米伽红宝石/阿尔法蓝宝石", "ORAS"},
	{"晶灿钻石明亮珍珠", "BDSP"},
	{"晶灿钻石／明亮珍珠", "BDSP"},
	{"晶灿钻石/明亮珍珠", "BDSP"},
	{"究极之日究极之月", "USUM"},
	{"究极之日／究极之月", "USUM"},
	{"究极之日/究极之月", "USUM"},
	{"pokémon champions", "CHAMP"},
	{"pokemon champions", "CHAMP"},
	{"champions", "CHAMP"},
	{"红宝石蓝宝石", "RS"},
	{"红宝石／蓝宝石", "RS"},
	{"红宝石/蓝宝石", "RS"},
	{"传说 阿尔宙斯", "LA"},
	{"传说阿尔宙斯", "LA"},
	{"传说 z-a", "ZA"},
	{"传说z-a", "ZA"},
	{"传说 za", "ZA"},
	{"火红叶绿", "FRLG"},
	{"火红／叶绿", "FRLG"},
	{"火红/叶绿", "FRLG"},
	{"钻石珍珠", "DP"},
	{"钻石／珍珠", "DP"},
	{"钻石/珍珠", "DP"},
	{"心金魂银", "HGSS"},
	{"心金／魂银", "HGSS"},
	{"心金/魂银", "HGSS"},
	{"太阳月亮", "SM"},
	{"太阳／月亮", "SM"},
	{"太阳/月亮", "SM"},
	{"零之秘宝", "SVT"},
	{"蓝之圆盘", "SVT"},
	{"碧之假面", "SVT"},
	{"黑2白2", "B2W2"},
	{"黑2／白2", "B2W2"},
	{"黑2/白2", "B2W2"},
	{"绿宝石", "E"},
	{"皮卡丘", "Y"},
	{"红绿", "RG"},
	{"红／绿", "RG"},
	{"红/绿", "RG"},
	{"红蓝", "RB"},
	{"红／蓝", "RB"},
	{"红/蓝", "RB"},
	{"红·蓝", "RB"},
	{"宝可梦 蓝", "B"},
	{"宝可梦蓝", "B"},
	{"口袋妖怪 蓝", "B"},
	{"口袋妖怪蓝", "B"},
	{"蓝版", "B"},
	{"金银", "GS"},
	{"金／银", "GS"},
	{"金/银", "GS"},
	{"水晶", "C"},
	{"白金", "Pt"},
	{"黑白", "BW"},
	{"黑／白", "BW"},
	{"黑/白", "BW"},
	{"x y", "XY"},
	{"x／y", "XY"},
	{"x/y", "XY"},
	{"剑盾", "SWSH"},
	{"剑／盾", "SWSH"},
	{"剑/盾", "SWSH"},
	{"朱紫", "SV"},
	{"朱／紫", "SV"},
	{"朱/紫", "SV"},
}

// ParseLearnsetPage parses a 52Poké generation learnset page into per-form move slices.
// Supports single-form pages, varform multi-form pages (e.g. Calyrex), and toggle-N
// multi-form pages (e.g. Rotom), matching Python learnset.py.
func ParseLearnsetPage(page *snapshot.RawPage, generation int) map[string][]LearnsetEntry {
	if page == nil || page.HTML == "" {
		return map[string][]LearnsetEntry{"default": nil}
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(page.HTML))
	if err != nil {
		return map[string][]LearnsetEntry{"default": nil}
	}

	content := doc.Find("div#mw-content-text").First()
	if content.Length() == 0 {
		content = doc.Selection
	}

	formMap, isVarform := detectLearnsetFormMap(content)
	if len(formMap) > 0 {
		matcher := matchToggleContainer
		if isVarform {
			matcher = matchVarformContainer
		}
		result := parseMultiFormLearnsetPage(content, formMap, matcher)
		for k, v := range result {
			result[k] = dedupeLearnsetEntries(v)
		}
		return result
	}

	return map[string][]LearnsetEntry{
		"default": dedupeLearnsetEntries(parseSingleFormLearnsetPage(content)),
	}
}

// detectLearnsetFormMap detects varform or toggle-N multi-form switching controls.
func detectLearnsetFormMap(content *goquery.Selection) (map[string]string, bool) {
	// Mode 1: varform (e.g. Calyrex: span._toggle.varformX.textblack > b)
	varformMap := make(map[string]string)
	content.Find("span._toggle").Each(func(_ int, span *goquery.Selection) {
		clsAttr, _ := span.Attr("class")
		classes := strings.Fields(clsAttr)
		var varformCls string
		hasTextBlack := false
		for _, c := range classes {
			if strings.HasPrefix(c, "varform") {
				varformCls = c
			}
			if c == "textblack" {
				hasTextBlack = true
			}
		}
		if varformCls == "" || !hasTextBlack {
			return
		}
		bTag := span.Find("b").First()
		if bTag.Length() == 0 {
			return
		}
		if name := ToSimplified(CleanInlineText(bTag.Text())); name != "" {
			varformMap[varformCls] = name
		}
	})
	if len(varformMap) > 0 {
		return varformMap, true
	}

	// Mode 2: toggle-N (e.g. Rotom: span.toggle-p-N)
	toggleMap := make(map[string]string)
	content.Find("span").Each(func(_ int, span *goquery.Selection) {
		clsAttr, _ := span.Attr("class")
		classes := strings.Fields(clsAttr)
		var toggleCls string
		for _, c := range classes {
			if strings.HasPrefix(c, "toggle-p-") {
				toggleCls = c
				break
			}
		}
		if toggleCls == "" {
			return
		}
		target := span.Find("b").First()
		if target.Length() == 0 {
			target = span
		}
		if name := ToSimplified(CleanInlineText(target.Text())); name != "" {
			suffix := strings.TrimPrefix(toggleCls, "toggle-p-")
			toggleMap["toggle-"+suffix] = name
		}
	})
	if len(toggleMap) > 0 {
		return toggleMap, false
	}

	return nil, false
}

// walkLearnsetHeadings traverses h3/h4/h5 headings once, tracking the active gameVersion
// across sections (h3 resets h3Version; any h4 computes its version from its own title or
// h3Version without inheriting an earlier sibling h4 version, and propagates that version
// to child h5 headings) and invokes onSection for every learn-method or "form-change" heading.
func walkLearnsetHeadings(
	content *goquery.Selection,
	onSection func(heading *goquery.Selection, method, gameVersion string),
) {
	h3Version := ""
	gameVersion := ""

	content.Find("h3, h4, h5").Each(func(_ int, h *goquery.Selection) {
		text := ToSimplified(CleanInlineText(h.Text()))
		if text == "" {
			return
		}
		switch goquery.NodeName(h) {
		case "h3":
			h3Version = extractLearnsetGameVersion(text)
			gameVersion = h3Version
		case "h4":
			gv := extractLearnsetGameVersion(text)
			method := learnsetSectionMethod(text)
			if method != "" {
				ver := gv
				if ver == "" {
					ver = h3Version
				}
				// Propagate this h4's resolved version to nested h5 headings (e.g. "形态变化");
				// any subsequent sibling h4 independently recomputes ver from its own title or h3Version.
				gameVersion = ver
				onSection(h, method, ver)
				return
			}
			// Non-method h4 starts a new section: overwrite gameVersion (resetting to h3Version
			// when no version is detected) so an earlier version header never leaks across sections.
			if gv != "" {
				gameVersion = gv
			} else {
				gameVersion = h3Version
			}
		case "h5":
			if method := learnsetSectionMethod(text); method != "" {
				onSection(h, method, gameVersion)
			}
		}
	})
}

func learnsetSectionMethod(text string) string {
	if method := headingToLearnMethod(text); method != "" {
		return method
	}
	if isFormChangeHeading(text) {
		return "form-change"
	}
	return ""
}

func parseSingleFormLearnsetPage(content *goquery.Selection) []LearnsetEntry {
	var results []LearnsetEntry
	walkLearnsetHeadings(content, func(h *goquery.Selection, method, gameVersion string) {
		for _, tbl := range collectMoveTablesAfter(h) {
			if method == "form-change" {
				results = append(results, extractFormChangeMoves(tbl, gameVersion)...)
			} else {
				results = append(results, extractMovesFromTable(tbl, method, gameVersion)...)
			}
		}
	})
	return results
}

// formContainerMatcher extracts the formMap key from a per-form wrapper div
// ("varform*" for _toggle blocks, "toggle-*" for toggle-content blocks).
type formContainerMatcher func(sib *goquery.Selection) (string, bool)

func matchVarformContainer(sib *goquery.Selection) (string, bool) {
	if !sib.HasClass("_toggle") {
		return "", false
	}
	clsAttr, _ := sib.Attr("class")
	for _, c := range strings.Fields(clsAttr) {
		if strings.HasPrefix(c, "varform") {
			return c, true
		}
	}
	return "", false
}

func matchToggleContainer(sib *goquery.Selection) (string, bool) {
	if !sib.HasClass("toggle-content") {
		return "", false
	}
	clsAttr, _ := sib.Attr("class")
	for _, c := range strings.Fields(clsAttr) {
		if reToggleNumCls.MatchString(c) {
			return c, true
		}
	}
	return "", false
}

func parseMultiFormLearnsetPage(
	content *goquery.Selection,
	formMap map[string]string,
	matchContainer formContainerMatcher,
) map[string][]LearnsetEntry {
	result := make(map[string][]LearnsetEntry, len(formMap))
	for _, name := range formMap {
		result[name] = nil
	}
	walkLearnsetHeadings(content, func(h *goquery.Selection, method, gameVersion string) {
		collectMultiFormTables(h, formMap, matchContainer, method, gameVersion, result)
	})
	return result
}

func collectMultiFormTables(
	heading *goquery.Selection,
	formMap map[string]string,
	matchContainer formContainerMatcher,
	method, gameVersion string,
	result map[string][]LearnsetEntry,
) {
	formNames := make([]string, 0, len(result))
	for name := range result {
		formNames = append(formNames, name)
	}

	for sib := heading.Next(); sib.Length() > 0; sib = sib.Next() {
		name := goquery.NodeName(sib)
		if name == "h2" || name == "h3" || name == "h4" || name == "h5" {
			break
		}
		if name == "div" {
			key, matched := matchContainer(sib)
			if !matched {
				continue
			}
			formName, ok := formMap[key]
			if !ok {
				continue
			}
			sib.Find("table").Each(func(_ int, tbl *goquery.Selection) {
				if !isMoveTable(tbl) {
					return
				}
				if method == "form-change" {
					result[formName] = append(result[formName], extractFormChangeMoves(tbl, gameVersion)...)
				} else {
					result[formName] = append(result[formName], extractMovesFromTable(tbl, method, gameVersion)...)
				}
			})
		} else if name == "table" && isMoveTable(sib) {
			if method == "form-change" {
				dispatchFormChangeMoves(extractFormChangeMoves(sib, gameVersion), formNames, result)
			} else {
				moves := extractMovesFromTable(sib, method, gameVersion)
				for _, fn := range formNames {
					result[fn] = append(result[fn], moves...)
				}
			}
		}
	}
}

func isMoveTable(tbl *goquery.Selection) bool {
	text := CleanInlineText(tbl.Text())
	if !strings.Contains(text, "招式") {
		return false
	}
	return strings.Contains(text, "PP") || strings.Contains(text, "ＰＰ") ||
		strings.Contains(text, "发动时间") || strings.Contains(text, "發動時間")
}

func extractMovesFromTable(tbl *goquery.Selection, method, gameVersion string) []LearnsetEntry {
	var headerCells []string
	tbl.Find("tr").EachWithBreak(func(_ int, row *goquery.Selection) bool {
		var cells []string
		hasMove := false
		hasPPOrCD := false
		row.Find("th, td").Each(func(_ int, c *goquery.Selection) {
			t := CleanInlineText(c.Text())
			cells = append(cells, t)
			if t == "招式" {
				hasMove = true
			}
			if t == "PP" || t == "ＰＰ" || t == "发动时间" || t == "發動時間" {
				hasPPOrCD = true
			}
		})
		if hasMove && hasPPOrCD {
			headerCells = cells
			return false
		}
		return true
	})
	if len(headerCells) == 0 {
		return nil
	}

	detectedMethod := method
	for _, hc := range headerCells {
		if (method == "other" || method == "level-up") && (hc == "等级" || hc == "等級") {
			detectedMethod = "level-up"
		}
		if (method == "other" || method == "tm") &&
			(strings.Contains(hc, "学习器") || strings.Contains(hc, "學習器") ||
				strings.Contains(hc, "招式记录") || strings.Contains(hc, "招式記錄")) {
			detectedMethod = "tm"
		}
		if method == "other" {
			if hc == "亲代" || hc == "親代" {
				detectedMethod = "egg"
			} else if hc == "游戏" || hc == "遊戲" {
				detectedMethod = "tutor"
			}
		}
	}

	var results []LearnsetEntry
	tbl.Find("tr").Each(func(_ int, row *goquery.Selection) {
		if row.HasClass("sortbottom") {
			return
		}
		cellTags := row.Find("th, td")
		if cellTags.Length() == 0 {
			return
		}

		// Locate anchor whose title ends with （招式）
		var moveAnchor *goquery.Selection
		moveCellIdx := -1
		cellTags.EachWithBreak(func(idx int, cell *goquery.Selection) bool {
			cell.Find("a").EachWithBreak(func(_ int, a *goquery.Selection) bool {
				title, _ := a.Attr("title")
				t := CleanInlineText(title)
				if strings.HasSuffix(t, "（招式）") || strings.HasSuffix(t, "(招式)") {
					moveAnchor = a
					moveCellIdx = idx
					return false
				}
				return true
			})
			return moveAnchor == nil
		})
		if moveAnchor == nil || moveCellIdx < 0 {
			return
		}
		moveName := ToSimplified(CleanInlineText(moveAnchor.Text()))
		if moveName == "" {
			return
		}

		var before []string
		for i := 0; i < moveCellIdx; i++ {
			if txt := CleanInlineText(cellTags.Eq(i).Text()); txt != "" {
				before = append(before, txt)
			}
		}

		var level *int
		learnMethod := detectedMethod
		tmNumber := ""

		switch detectedMethod {
		case "level-up":
			if len(before) > 0 {
				lvText := before[0]
				if rePureDigits.MatchString(lvText) {
					if v, err := strconv.Atoi(lvText); err == nil {
						level = &v
					}
				} else if lvText == "—" || lvText == "-" || lvText == "―" {
					learnMethod = "evolution"
				}
			}
		case "tm":
			if len(before) > 0 {
				tmText := NormalizeNFKC(before[0])
				if m := reTMNumExtract.FindStringSubmatch(tmText); len(m) == 2 {
					trimmed := strings.TrimLeft(m[1], "0")
					if trimmed == "" {
						trimmed = "0"
					}
					tmNumber = trimmed
				}
			}
		}

		results = append(results, LearnsetEntry{
			MoveNameZh:      moveName,
			LearnMethod:     learnMethod,
			Level:           level,
			TMNumber:        tmNumber,
			GameVersionCode: gameVersion,
		})
	})

	return results
}

func extractFormChangeMoves(tbl *goquery.Selection, gameVersion string) []LearnsetEntry {
	var results []LearnsetEntry
	tbl.Find("tr").Each(func(_ int, row *goquery.Selection) {
		if row.HasClass("sortbottom") {
			return
		}
		cellTags := row.Find("th, td")
		if cellTags.Length() == 0 {
			return
		}
		var moveAnchor *goquery.Selection
		row.Find("a").EachWithBreak(func(_ int, a *goquery.Selection) bool {
			title, _ := a.Attr("title")
			t := CleanInlineText(title)
			if strings.HasSuffix(t, "（招式）") || strings.HasSuffix(t, "(招式)") {
				moveAnchor = a
				return false
			}
			return true
		})
		if moveAnchor == nil {
			return
		}
		moveName := ToSimplified(CleanInlineText(moveAnchor.Text()))
		if moveName == "" {
			return
		}
		eventText := ToSimplified(CleanInlineText(cellTags.Eq(0).Text()))
		results = append(results, LearnsetEntry{
			MoveNameZh:      moveName,
			LearnMethod:     "form-change",
			GameVersionCode: gameVersion,
			Notes:           eventText,
			formHint:        eventText,
		})
	})
	return results
}

func dispatchFormChangeMoves(moves []LearnsetEntry, formNames []string, result map[string][]LearnsetEntry) {
	sortedNames := append([]string(nil), formNames...)
	sort.Slice(sortedNames, func(i, j int) bool {
		return len([]rune(sortedNames[i])) > len([]rune(sortedNames[j]))
	})
	for _, mv := range moves {
		hint := mv.formHint
		mv.formHint = ""
		matched := false
		if hint != "" {
			for _, fn := range sortedNames {
				if strings.Contains(hint, fn) || strings.Contains(fn, hint) {
					result[fn] = append(result[fn], mv)
					matched = true
					break
				}
			}
		}
		if !matched {
			for _, fn := range formNames {
				result[fn] = append(result[fn], mv)
			}
		}
	}
}

func extractLearnsetGameVersion(text string) string {
	inner := strings.TrimSpace(reBookBrackets.ReplaceAllString(text, ""))
	if inner == "" {
		return ""
	}
	simplified := strings.ToLower(ToSimplified(NormalizeNFKC(inner)))
	for _, p := range learnsetGameVersionPatterns {
		if strings.Contains(simplified, p.Pattern) {
			return p.Code
		}
	}
	// Match bare Gen 1 Blue ("《蓝》") only on exact title to avoid false matches like "蓝之圆盘".
	if simplified == "蓝" {
		return "B"
	}
	return ""
}

func headingToLearnMethod(text string) string {
	s := ToSimplified(text)
	switch {
	case strings.Contains(s, "可学会的招式") || strings.Contains(s, "升级招式"):
		return "level-up"
	case strings.Contains(s, "招式学习器") || strings.Contains(s, "招式记录"):
		return "tm"
	case strings.Contains(s, "秘传学习器"):
		return "hm"
	case strings.Contains(s, "蛋招式") || strings.Contains(s, "遗传招式"):
		return "egg"
	case strings.Contains(s, "教授招式"):
		return "tutor"
	case strings.Contains(s, "进化前招式"):
		return "pre-evolution"
	case strings.Contains(s, "特殊招式"):
		return "special-event"
	default:
		return ""
	}
}

func isFormChangeHeading(text string) bool {
	return strings.Contains(text, "形态变化") || strings.Contains(text, "形態变化") || strings.Contains(text, "形態變化")
}

func collectMoveTablesAfter(heading *goquery.Selection) []*goquery.Selection {
	var tables []*goquery.Selection
	for sib := heading.Next(); sib.Length() > 0; sib = sib.Next() {
		name := goquery.NodeName(sib)
		if name == "h2" || name == "h3" || name == "h4" || name == "h5" {
			break
		}
		if name == "table" && isMoveTable(sib) {
			tables = append(tables, sib)
		} else if name == "div" {
			sib.Find("table").Each(func(_ int, tbl *goquery.Selection) {
				if isMoveTable(tbl) {
					tables = append(tables, tbl)
				}
			})
		}
	}
	return tables
}

func dedupeLearnsetEntries(items []LearnsetEntry) []LearnsetEntry {
	seen := make(map[string]bool, len(items))
	var out []LearnsetEntry
	for _, item := range items {
		item.formHint = ""
		lv := -1
		if item.Level != nil {
			lv = *item.Level
		}
		key := fmt.Sprintf("%s|%s|%d|%s|%s",
			item.MoveNameZh, item.LearnMethod, lv, item.GameVersionCode, item.TMNumber)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, item)
	}
	return out
}
