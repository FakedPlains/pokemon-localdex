package wiki52poke

import (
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

var (
	reChineseChar      = regexp.MustCompile(`[\p{Han}]`)
	reNonNameNoise     = regexp.MustCompile(`世代|相關|相关|目录|Deutsch|Español`)
	reLeadingDigits    = regexp.MustCompile(`^(\d{1,4})`)
	reBracketedVersion = regexp.MustCompile(`[《「](.+?)[》」]`)
	reBracketStrip     = regexp.MustCompile(`\[.*?\]`)
	reGenCNChange      = regexp.MustCompile(`第([一二三四五六七八九十]+)世代`)
	reOnlyInPrefix     = regexp.MustCompile(`^(?:仅在|僅在)|中$`)
)

func intPtr(v int) *int { return &v }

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
	// Longest substring match (so "Let's Go! 皮卡丘" beats "皮卡丘").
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
	// Bracketed game version name like 《白金》 / 《剑／盾》.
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
	// Bare "仅在XXX中" without book brackets.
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
	// Replace ︰ (U+FE30, vertical two dot leader) before NFKC because NFKC decomposes it to "..".
	rawText := strings.ReplaceAll(doc.Text(), "︰", ":")
	text := NormalizeNFKC(rawText)
	escaped := regexp.QuoteMeta(NormalizeNFKC(nameZh))

	reParen := regexp.MustCompile(
		escaped + `\s*[(（]日文[︰:：]\s*([^，,)）\n\p{Han}]+)[，,][\s\S]{0,40}?英文[︰:：]\s*([^，,)）\n\p{Han}]+)`,
	)
	if m := reParen.FindStringSubmatch(text); len(m) == 3 {
		return CleanInlineText(m[1]), CleanInlineText(m[2])
	}

	reCard := regexp.MustCompile(`(?m)^` + escaped + `\s*\n(.+)\n\s*\n([A-Z][A-Za-z0-9 \-']+)[\x{200b}-\x{200f}]*\s*\n`)
	if m := reCard.FindStringSubmatch(text); len(m) == 3 {
		return CleanInlineText(m[1]), CleanInlineText(m[2])
	}
	return "", ""
}
