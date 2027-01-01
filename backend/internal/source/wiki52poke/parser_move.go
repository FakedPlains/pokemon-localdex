package wiki52poke

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/fakedplains/pokemon-localdex/internal/source/snapshot"
)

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

// MovePayload is the normalized record ready for sync persistence.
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
	Source               *snapshot.RawPage
}

var (
	reWgCategories = regexp.MustCompile(`"wgCategories"\s*:\s*\[([^\]]+)\]`)
	reMoveGenCat   = regexp.MustCompile(`^第([一二三四五六七八九十]+)世代招式$`)
	reMovePower    = regexp.MustCompile(`威力\s+(\d+|—)`)
	reMoveAcc      = regexp.MustCompile(`命中\s+(\d+|—)`)
	reMovePP       = regexp.MustCompile(`[PＰ]{2}\s+(\d+)`)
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

	// 1. Parse wgCategories from inline scripts (type, category, introduced_generation).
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

	// 2. Parse infobox roundy table for power, accuracy, PP, description.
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
func NormalizeMoveDetailPage(page *snapshot.RawPage, seed MoveSeed) MovePayload {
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

	// Fallback HTML extraction when seed lacks basic info (e.g. backfill of stub moves).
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
