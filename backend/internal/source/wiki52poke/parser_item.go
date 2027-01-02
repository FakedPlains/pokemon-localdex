package wiki52poke

import (
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/fakedplains/pokemon-localdex/internal/source/snapshot"
)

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

// ItemPayload is the normalized item record ready for sync persistence.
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
	Source               *snapshot.RawPage
}

var (
	reBagPocket = regexp.MustCompile(`口袋\s+([^\n ]+)`)

	targetItemCategories = []struct {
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
)

// ParseItemListPage parses 52Poké 道具列表 HTML, restricted to battle-relevant item categories
// (携带物品, 超级石, Z纯晶, 树果) using header column indices.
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
			// Reset category on non-target headings (e.g. 邮件/糖果/护符/材料).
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
func NormalizeItemDetailPage(page *snapshot.RawPage, seed ItemSeed) ItemPayload {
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

	// Effect detail rules:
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

	// Generation changes: try h2 first, then h3 (e.g. Never-Melt Ice).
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
