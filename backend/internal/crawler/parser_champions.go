package crawler

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
)

// ChampionsSeason represents a ranked season from 52Poké 级别对战（Champions）.
type ChampionsSeason struct {
	SeasonCode     string
	RegulationCode string
	StartAt        *time.Time
	EndAt          *time.Time
}

// ChampionsPokemonEntry represents an eligible Pokemon card in a Champions regulation.
type ChampionsPokemonEntry struct {
	DexNumber *int
	MSPCode   string
	FormCode  string
	NameZh    string
	SortOrder int
}

// ChampionsRegulation represents a Champions regulation with its metadata and Pokemon list.
type ChampionsRegulation struct {
	RegulationCode string
	Name           string
	StartAt        *time.Time
	EndAt          *time.Time
	SpecialFeature string
	HeldItemRule   string
	BattleTime     string
	Pokemon        []ChampionsPokemonEntry
}

// ChampionsItemEntry represents an item listed on 道具列表（Champions）.
type ChampionsItemEntry struct {
	NameZh        string
	NameJa        string
	NameEn        string
	Category      string
	EffectSummary string
	ImageURL      string
	DetailURL     string
	IsBattleItem  bool
	SortOrder     int
}

// ChampionsPayload bundles all parsed Champions pages for upsert.
type ChampionsPayload struct {
	Seasons           []ChampionsSeason
	Regulations       []ChampionsRegulation
	Items             []ChampionsItemEntry
	SeasonsSource     *RawPage
	RegulationsSource *RawPage
	ItemsSource       *RawPage
}

var (
	reSeasonCode     = regexp.MustCompile(`(?i)([A-Z]-\d+|S\d+|第\s*\d+\s*赛季)`)
	reRegHeading     = regexp.MustCompile(`(?i)赛制\s*([A-Z]-[A-Z0-9]+|[A-Z0-9-]+)`)
	reSpriteIconCode = regexp.MustCompile(`sprite-icon-(\d{3,4}[A-Za-z0-9]*)`)
	reMSPSplit       = regexp.MustCompile(`^(\d{3,4})([A-Za-z0-9]*)$`)
	reDateCN         = regexp.MustCompile(`(?:(\d{4})年)?(\d{1,2})月(\d{1,2})日(?:\s*(\d{1,2}):(\d{2}))?`)
	rePeriodSplit    = regexp.MustCompile(`\s*[~～]\s*`)
)

// ParseChampionsSeasonsPage parses the Champions seasons table (赛季（Champions）).
func ParseChampionsSeasonsPage(html string) []ChampionsSeason {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil
	}
	var seasons []ChampionsSeason
	seen := make(map[string]bool)

	// Strategy 1: header-indexed tables containing {"赛季", "日期", "赛制"}
	doc.Find("table").Each(func(_ int, tbl *goquery.Selection) {
		rows := tbl.Find("tr")
		if rows.Length() < 2 {
			return
		}
		col := map[string]int{}
		rows.Eq(0).ChildrenFiltered("th, td").Each(func(i int, cell *goquery.Selection) {
			col[ToSimplified(CleanInlineText(cell.Text()))] = i
		})
		sIdx, hasS := col["赛季"]
		dIdx, hasD := col["日期"]
		rIdx, hasR := col["赛制"]
		if !hasS || !hasD || !hasR {
			return
		}
		maxIdx := sIdx
		if dIdx > maxIdx {
			maxIdx = dIdx
		}
		if rIdx > maxIdx {
			maxIdx = rIdx
		}
		rows.Slice(1, rows.Length()).Each(func(_ int, tr *goquery.Selection) {
			cells := tr.ChildrenFiltered("th, td")
			if cells.Length() <= maxIdx {
				return
			}
			seasonCode := strings.ToUpper(ToSimplified(CleanInlineText(cells.Eq(sIdx).Text())))
			if seasonCode == "" || seen[seasonCode] {
				return
			}
			regCell := cells.Eq(rIdx)
			regCode := strings.ToUpper(ToSimplified(CleanInlineText(regCell.Text())))
			if link := regCell.Find("a").First(); link.Length() > 0 {
				if lt := strings.ToUpper(ToSimplified(CleanInlineText(link.Text()))); lt != "" {
					regCode = lt
				}
			}
			regCode = strings.TrimPrefix(regCode, "赛制")
			if regCode == "" {
				return
			}
			period := ToSimplified(CleanInlineText(cells.Eq(dIdx).Text()))
			startAt, endAt := parsePeriodRange(period)
			seen[seasonCode] = true
			seasons = append(seasons, ChampionsSeason{
				SeasonCode:     seasonCode,
				RegulationCode: strings.TrimSpace(regCode),
				StartAt:        startAt,
				EndAt:          endAt,
			})
		})
	})
	if len(seasons) > 0 {
		return seasons
	}

	// Strategy 2: fallback row heuristic
	doc.Find("table tr").Each(func(_ int, tr *goquery.Selection) {
		tds := tr.Find("td")
		if tds.Length() < 2 {
			return
		}
		first := ToSimplified(CleanInlineText(tds.Eq(0).Text()))
		m := reSeasonCode.FindStringSubmatch(first)
		if len(m) < 2 {
			return
		}
		seasonCode := strings.ToUpper(strings.TrimSpace(m[1]))
		if seen[seasonCode] {
			return
		}
		regCode := ""
		period := ""
		for i := 1; i < tds.Length(); i++ {
			txt := ToSimplified(CleanInlineText(tds.Eq(i).Text()))
			if regCode == "" {
				if rm := reRegHeading.FindStringSubmatch(txt); len(rm) == 2 {
					regCode = strings.ToUpper(strings.TrimSpace(rm[1]))
				}
			}
			if period == "" && strings.Contains(txt, "年") && strings.Contains(txt, "月") {
				period = txt
			}
		}
		if regCode == "" && tds.Length() >= 2 {
			regCode = strings.TrimPrefix(ToSimplified(CleanInlineText(tds.Eq(1).Text())), "赛制")
		}
		startAt, endAt := parsePeriodRange(period)
		seen[seasonCode] = true
		seasons = append(seasons, ChampionsSeason{
			SeasonCode:     seasonCode,
			RegulationCode: strings.TrimSpace(regCode),
			StartAt:        startAt,
			EndAt:          endAt,
		})
	})
	return seasons
}

// ParseChampionsRegulationsPage parses Champions regulations and their eligible Pokemon lists.
// Supports both modern sprite-icon cards (with <small> form labels) and legacy data-msp spans.
func ParseChampionsRegulationsPage(html string) []ChampionsRegulation {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil
	}

	var regs []ChampionsRegulation
	root := doc.Find(".mw-parser-output").First()
	if root.Length() == 0 {
		root = doc.Selection
	}

	root.Find("h2").Each(func(_ int, h2 *goquery.Selection) {
		heading := ToSimplified(CleanInlineText(h2.Text()))
		m := reRegHeading.FindStringSubmatch(heading)
		if len(m) < 2 {
			return
		}
		regCode := strings.ToUpper(strings.TrimSpace(m[1]))
		reg := ChampionsRegulation{
			RegulationCode: regCode,
			Name:           "赛制" + regCode,
		}

		// Collect sibling nodes until next h2
		var siblings []*goquery.Selection
		for next := h2.Next(); next.Length() > 0; next = next.Next() {
			if goquery.NodeName(next) == "h2" {
				break
			}
			siblings = append(siblings, next)
		}

		// 1. Extract metadata from info table
		for _, node := range siblings {
			tables := node.Filter("table")
			if tables.Length() == 0 {
				tables = node.Find("table")
			}
			tables.Each(func(_ int, tbl *goquery.Selection) {
				tbl.Find("tr").Each(func(rowIdx int, tr *goquery.Selection) {
					cells := tr.ChildrenFiltered("th, td")
					if rowIdx == 0 && cells.Length() == 1 {
						if title := ToSimplified(CleanInlineText(cells.Eq(0).Text())); title != "" {
							reg.Name = title
						}
						return
					}
					if cells.Length() < 2 {
						return
					}
					th := ToSimplified(CleanInlineText(cells.Eq(0).Text()))
					td := ToSimplified(CleanInlineText(cells.Eq(1).Text()))
					if th == "" || td == "" {
						return
					}
					switch {
					case strings.Contains(th, "对战时间"):
						reg.BattleTime = td
					case strings.Contains(th, "期间") || strings.Contains(th, "时间"):
						if reg.StartAt == nil && reg.EndAt == nil && strings.Contains(td, "月") {
							reg.StartAt, reg.EndAt = parsePeriodRange(td)
						}
					case strings.Contains(th, "特别要素") || strings.Contains(th, "特殊") || strings.Contains(th, "要素"):
						reg.SpecialFeature = td
					case strings.Contains(th, "持有物") || strings.Contains(th, "道具"):
						reg.HeldItemRule = td
					}
				})
			})
		}

		// 2. Extract Pokemon cards (prefer sprite-icon cards, fallback to data-msp)
		var pokemon []ChampionsPokemonEntry
		seenCard := make(map[string]bool)

		for _, node := range siblings {
			node.Find("span.sprite-icon").Each(func(_ int, span *goquery.Selection) {
				cls, _ := span.Attr("class")
				sm := reSpriteIconCode.FindStringSubmatch(cls)
				if len(sm) < 2 {
					return
				}
				mspCode := strings.ToUpper(sm[1])
				card := span.Closest("div.roundy")
				if card.Length() == 0 {
					card = span.Parent().Parent()
				}
				speciesName := ""
				// Find visible name link (prefer non-empty anchor text)
				card.Find("a").EachWithBreak(func(_ int, a *goquery.Selection) bool {
					txt := ToSimplified(CleanInlineText(a.Text()))
					if txt != "" {
						speciesName = txt
						return false
					}
					return true
				})
				if speciesName == "" {
					if title, ok := span.Attr("title"); ok {
						speciesName = ToSimplified(CleanInlineText(title))
					}
				}
				if speciesName == "" {
					return
				}

				formLabel := ""
				if small := card.Find("small").First(); small.Length() > 0 {
					formLabel = ToSimplified(CleanInlineText(small.Text()))
				}
				displayName := speciesName
				if formLabel != "" {
					displayName = speciesName + "（" + formLabel + "）"
				}

				key := mspCode + "|" + displayName
				if seenCard[key] {
					return
				}
				seenCard[key] = true

				dex, formCode := splitMSPCode(mspCode)
				pokemon = append(pokemon, ChampionsPokemonEntry{
					DexNumber: dex,
					MSPCode:   mspCode,
					FormCode:  formCode,
					NameZh:    displayName,
					SortOrder: len(pokemon) + 1,
				})
			})
		}

		// Fallback to data-msp attributes when no sprite-icon cards were found
		if len(pokemon) == 0 {
			for _, node := range siblings {
				node.Find("[data-msp]").Each(func(_ int, el *goquery.Selection) {
					raw, _ := el.Attr("data-msp")
					for _, token := range strings.Split(raw, ",") {
						token = strings.TrimSpace(token)
						if token == "" {
							continue
						}
						parts := strings.SplitN(token, `\`, 2)
						if len(parts) < 2 {
							continue
						}
						mspCode := strings.ToUpper(strings.TrimSpace(parts[0]))
						nameZh := ToSimplified(CleanInlineText(parts[1]))
						if mspCode == "" || nameZh == "" {
							continue
						}
						key := mspCode + "|" + nameZh
						if seenCard[key] {
							continue
						}
						seenCard[key] = true
						dex, formCode := splitMSPCode(mspCode)
						pokemon = append(pokemon, ChampionsPokemonEntry{
							DexNumber: dex,
							MSPCode:   mspCode,
							FormCode:  formCode,
							NameZh:    nameZh,
							SortOrder: len(pokemon) + 1,
						})
					}
				})
			}
		}

		reg.Pokemon = pokemon
		regs = append(regs, reg)
	})

	return regs
}

// ParseChampionsItemsPage parses 道具列表（Champions） grouped by h2 category.
// Matches Python champions.py: skips 名字/细节 headings, indexes by 中文/日文/英文/说明,
// and sets IsBattleItem = (category != "票券").
func ParseChampionsItemsPage(html string) []ChampionsItemEntry {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil
	}
	root := doc.Find(".mw-parser-output").First()
	if root.Length() == 0 {
		root = doc.Selection
	}
	var items []ChampionsItemEntry
	seen := make(map[string]bool)

	root.Find("h2").Each(func(_ int, h2 *goquery.Selection) {
		category := ToSimplified(CleanInlineText(h2.Text()))
		if category == "" || category == "名字" || category == "细节" {
			return
		}
		var tbl *goquery.Selection
		for next := h2.Next(); next.Length() > 0; next = next.Next() {
			if goquery.NodeName(next) == "h2" {
				break
			}
			if goquery.NodeName(next) == "table" {
				tbl = next
				break
			}
		}
		if tbl == nil {
			return
		}
		rows := tbl.Find("tr")
		if rows.Length() < 2 {
			return
		}
		header := map[string]int{}
		effectIdx := -1
		rows.Eq(0).ChildrenFiltered("th, td").Each(func(i int, cell *goquery.Selection) {
			txt := ToSimplified(CleanInlineText(cell.Text()))
			header[txt] = i
			if effectIdx < 0 && strings.Contains(txt, "说明") {
				effectIdx = i
			}
		})
		nameIdx, hasName := header["中文"]
		if !hasName {
			return
		}
		jaIdx, hasJa := header["日文"]
		enIdx, hasEn := header["英文"]

		rows.Slice(1, rows.Length()).Each(func(_ int, tr *goquery.Selection) {
			cells := tr.ChildrenFiltered("th, td")
			if cells.Length() <= nameIdx {
				return
			}
			nameZh := ToSimplified(CleanInlineText(cells.Eq(nameIdx).Text()))
			if nameZh == "" || seen[nameZh] {
				return
			}
			seen[nameZh] = true

			var nameJa, nameEn, effectSummary, imageURL, detailURL string
			if hasJa && cells.Length() > jaIdx {
				nameJa = CleanInlineText(cells.Eq(jaIdx).Text())
			}
			if hasEn && cells.Length() > enIdx {
				nameEn = CleanInlineText(cells.Eq(enIdx).Text())
			}
			if effectIdx >= 0 && cells.Length() > effectIdx {
				effectSummary = ToSimplified(CleanInlineText(cells.Eq(effectIdx).Text()))
			}
			if a := cells.Eq(nameIdx).Find("a[href]").First(); a.Length() > 0 {
				if href, ok := a.Attr("href"); ok {
					detailURL = ResolveWikiHref(href)
				}
			}
			if cells.Length() > 0 {
				if img := cells.Eq(0).Find("img").First(); img.Length() > 0 {
					if src, ok := img.Attr("src"); ok && src != "" {
						imageURL = NormalizeMediaURL(src)
					}
				}
			}

			items = append(items, ChampionsItemEntry{
				NameZh:        nameZh,
				NameJa:        nameJa,
				NameEn:        nameEn,
				Category:      category,
				EffectSummary: effectSummary,
				ImageURL:      imageURL,
				DetailURL:     detailURL,
				IsBattleItem:  category != "票券",
				SortOrder:     len(items) + 1,
			})
		})
	})

	// Fallback if page has no h2-scoped tables (e.g. minimal fixture)
	if len(items) == 0 {
		doc.Find("table tr").Each(func(_ int, tr *goquery.Selection) {
			tds := tr.Find("td")
			if tds.Length() < 2 {
				return
			}
			var nameZh string
			for i := 0; i < tds.Length() && i <= 2; i++ {
				a := tds.Eq(i).Find("a").First()
				txt := ToSimplified(CleanInlineText(a.Text()))
				if txt != "" {
					nameZh = txt
					break
				}
			}
			if nameZh == "" || seen[nameZh] {
				return
			}
			seen[nameZh] = true
			items = append(items, ChampionsItemEntry{
				NameZh:       nameZh,
				IsBattleItem: true,
				SortOrder:    len(items) + 1,
			})
		})
	}

	return items
}

// NormalizeChampionsPages bundles all three parsed Champions pages.
func NormalizeChampionsPages(seasonsPage, regulationsPage, itemsPage *RawPage) ChampionsPayload {
	var payload ChampionsPayload
	if seasonsPage != nil {
		payload.Seasons = ParseChampionsSeasonsPage(seasonsPage.HTML)
		payload.SeasonsSource = seasonsPage
	}
	if regulationsPage != nil {
		payload.Regulations = ParseChampionsRegulationsPage(regulationsPage.HTML)
		payload.RegulationsSource = regulationsPage
	}
	if itemsPage != nil {
		payload.Items = ParseChampionsItemsPage(itemsPage.HTML)
		payload.ItemsSource = itemsPage
	}
	return payload
}

func splitMSPCode(msp string) (*int, string) {
	m := reMSPSplit.FindStringSubmatch(strings.TrimSpace(msp))
	if len(m) < 2 {
		return nil, ""
	}
	dex, err := strconv.Atoi(m[1])
	if err != nil {
		return nil, ""
	}
	return &dex, strings.ToUpper(m[2])
}

// parsePeriodRange parses a Chinese date range (e.g. "2026年12月2日～2027年1月6日9:59")
// into Asia/Shanghai TIMESTAMPTZ values:
//   - startAt without explicit clock defaults to 10:00:00+08:00 (matching 09:59:59 end boundary)
//   - endAt with explicit HH:MM sets seconds to :59 (e.g. 09:59:59+08:00); date-only defaults to 23:59:59+08:00
func parsePeriodRange(period string) (*time.Time, *time.Time) {
	period = ToSimplified(CleanInlineText(period))
	if period == "" {
		return nil, nil
	}
	parseOne := func(text string, defaultYear int, isEnd bool) *time.Time {
		m := reDateCN.FindStringSubmatch(text)
		if len(m) < 4 {
			return nil
		}
		year := defaultYear
		if m[1] != "" {
			y, err := strconv.Atoi(m[1])
			if err != nil {
				return nil
			}
			year = y
		}
		if year == 0 {
			return nil
		}
		mo, err1 := strconv.Atoi(m[2])
		day, err2 := strconv.Atoi(m[3])
		if err1 != nil || err2 != nil {
			return nil
		}
		var hour, min, sec int
		if len(m) >= 6 && m[4] != "" && m[5] != "" {
			h, errH := strconv.Atoi(m[4])
			mi, errM := strconv.Atoi(m[5])
			if errH != nil || errM != nil {
				return nil
			}
			hour, min = h, mi
			if isEnd {
				sec = 59
			}
		} else if isEnd {
			hour, min, sec = 23, 59, 59
		} else {
			hour, min, sec = 10, 0, 0
		}
		t := time.Date(year, time.Month(mo), day, hour, min, sec, 0, utils.ShanghaiLocation)
		return &t
	}

	parts := rePeriodSplit.Split(period, 2)
	startAt := parseOne(parts[0], 0, false)
	if len(parts) < 2 {
		return startAt, nil
	}
	startYear := 0
	if startAt != nil {
		startYear = startAt.Year()
	}
	endAt := parseOne(parts[1], startYear, true)
	return startAt, endAt
}
