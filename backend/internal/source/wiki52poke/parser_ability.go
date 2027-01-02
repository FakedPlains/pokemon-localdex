package wiki52poke

import (
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/fakedplains/pokemon-localdex/internal/source/snapshot"
)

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

// AbilityPayload is the normalized ability record ready for sync persistence.
type AbilityPayload struct {
	Number               *int
	NameZh               string
	NameJa               string
	NameEn               string
	Description          string
	EffectDetail         string
	IntroducedGeneration *int
	Generations          []GenerationRecord
	Source               *snapshot.RawPage
}

var abilityTableGenList = []int{3, 4, 5, 6, 7, 8, 9}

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
			// Number=nil so store.UpsertAbility assigns stable IDs >= UnnumberedAbilityIDBase.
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
func NormalizeAbilityDetailPage(page *snapshot.RawPage, seed AbilitySeed) AbilityPayload {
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
