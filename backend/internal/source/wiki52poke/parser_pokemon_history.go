package wiki52poke

import (
	"regexp"
	"sort"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// TypeChange records a historical type combination in effect before a given generation.
type TypeChange struct {
	BeforeGeneration int
	PrimaryType      string
	SecondaryType    string
	ApplyToAllForms  bool
}

var (
	// Matches sentences like "在第六世代前是一般属性的宝可梦" / "第六世代前为一般属性和飞行属性".
	reTypeBeforeGen = regexp.MustCompile(`第([一二三四五六七八九十]+)世代(?:之)?前[^。；;]{0,20}?(?:是|为|都是|均为)([^。；;]{1,36})`)
	// Matches single-generation historical type sentences like "在第一世代是电属性宝可梦"
	// or "在第四世代中，洛托姆的所有形态都是电属性／幽灵属性组合".
	reTypeInGen = regexp.MustCompile(`在第([一二三四五六七八九十]+)世代(?:中|时)?[，, ]?([^。；;]{0,24}?)(?:是|为|都是|均为)([^。；;]{1,36})`)
	// Matches type tokens like "一般属性", "电属性／幽灵属性", "水属性和妖精属性".
	reTypeToken = regexp.MustCompile(`(一般|格斗|飞行|毒|地面|岩石|虫|幽灵|钢|火|水|草|电|超能力|冰|龙|恶|妖精)\s*属性`)

	// Matches ability replacement sentences such as:
	// - "耿鬼在第七世代前，特性为飘浮"
	// - "在第六世代前，隐藏特性为避雷针"
	// - "在第五世代的内部数据中，隐藏特性为避雷针"
	reAbilityBeforeGenText = regexp.MustCompile(`第([一二三四五六七八九十]+)世代(?:之)?前`)
	reAbilityInGenText     = regexp.MustCompile(`在第([一二三四五六七八九十]+)世代(?:中|时|的)?`)

	// Prose guards preventing move/effectiveness/evolution trivia from creating false history rows.
	typeNoiseKeywords     = []string{"招式", "技能", "属性相性", "伤害", "弱点", "效果", "抗性", "太晶", "进化前", "进化后", "退化", "卡片", "动画", "漫画"}
	abilityNoiseKeywords  = []string{"招式", "对手", "进化前", "进化后", "退化", "动画", "漫画", "其他宝可梦"}
	abilityPostGenMarkers = []string{"世代起", "世代后", "世代之后"}
)

// ExtractTypeChanges parses historical species/form type changes from 52Poké Wiki prose
// (e.g. Clefable Normal->Fairy in Gen 6, Magnemite Electric->Electric/Steel in Gen 2,
// Rotom appliance forms Electric/Ghost->Electric/* in Gen 5).
func ExtractTypeChanges(htmlStr, speciesName string) []TypeChange {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlStr))
	if err != nil {
		return nil
	}
	return extractTypeChangesFromDoc(doc, speciesName)
}

func extractTypeChangesFromDoc(doc *goquery.Document, speciesName string) []TypeChange {
	root := selectArticleContent(doc)
	var out []TypeChange
	seen := make(map[string]bool)

	addChange := func(beforeGen int, clause string, applyAll bool) {
		if beforeGen <= 1 || beforeGen >= 99 {
			return
		}
		primary, secondary := extractTypesFromClause(clause)
		if primary == "" {
			return
		}
		key := string(rune(beforeGen)) + "|" + primary + "|" + secondary + "|"
		if applyAll {
			key += "all"
		}
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, TypeChange{
			BeforeGeneration: beforeGen,
			PrimaryType:      primary,
			SecondaryType:    secondary,
			ApplyToAllForms:  applyAll,
		})
	}

	root.Find("p, li").Each(func(_ int, el *goquery.Selection) {
		if isInsideNonGameSection(el) {
			return
		}
		raw := ToSimplified(CleanInlineText(el.Text()))
		if raw == "" || !strings.Contains(raw, "世代") || !strings.Contains(raw, "属性") {
			return
		}
		for _, sent := range splitChineseSentences(raw) {
			if !strings.Contains(sent, "世代") || !strings.Contains(sent, "属性") {
				continue
			}
			if containsAnySubstring(sent, typeNoiseKeywords) {
				continue
			}
			applyAll := strings.Contains(sent, "所有形态") || strings.Contains(sent, "全部形态")

			if m := reTypeBeforeGen.FindStringSubmatch(sent); len(m) == 3 {
				if g, ok := parseChineseGenNum(m[1]); ok {
					addChange(g, m[2], applyAll)
				}
				continue
			}

			// Single-generation historical phrasing ("在第一世代是电属性宝可梦" / "在第四世代中，...都是电属性／幽灵属性组合")
			// excludes "第X世代起" / "第X世代后" which describe current types.
			if strings.Contains(sent, "世代起") || strings.Contains(sent, "世代后") || strings.Contains(sent, "世代之后") {
				continue
			}
			if m := reTypeInGen.FindStringSubmatch(sent); len(m) == 4 {
				// Require explicit species/form type phrasing ("宝可梦" or "组合" or "所有形态") to avoid
				// unrelated historical mechanics sentences.
				clause := m[3]
				if !strings.Contains(clause, "宝可梦") && !strings.Contains(clause, "组合") && !applyAll {
					continue
				}
				if speciesName != "" && !applyAll && !strings.Contains(sent, speciesName) && !strings.Contains(clause, "宝可梦") {
					continue
				}
				if g, ok := parseChineseGenNum(m[1]); ok && g >= 1 {
					addChange(g+1, clause, applyAll)
				}
			}
		}
	})

	sort.SliceStable(out, func(i, j int) bool {
		return out[i].BeforeGeneration < out[j].BeforeGeneration
	})
	return out
}

// ExtractAbilityChanges extracts historical normal and hidden ability replacements
// from 52Poké Wiki HTML (e.g. Gengar Levitate before Gen 7, Zapdos Lightning Rod in Gen 5).
func ExtractAbilityChanges(htmlStr string) []AbilityChange {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlStr))
	if err != nil {
		return nil
	}
	return extractAbilityChangesFromDoc(doc, htmlStr)
}

func extractAbilityChangesFromDoc(doc *goquery.Document, htmlStr string) []AbilityChange {
	root := selectArticleContent(doc)
	var records []AbilityChange
	seen := make(map[string]bool)

	addRecord := func(beforeGen int, ability string, isHidden, applyAll bool) {
		if beforeGen <= 1 || beforeGen >= 99 || ability == "" {
			return
		}
		key := string(rune(beforeGen)) + "|" + ability + "|"
		if isHidden {
			key += "H"
		}
		if applyAll {
			key += "A"
		}
		if seen[key] {
			return
		}
		seen[key] = true
		records = append(records, AbilityChange{
			BeforeGeneration: beforeGen,
			Ability:          ability,
			IsHidden:         isHidden,
			ApplyToAllForms:  applyAll,
		})
	}

	// Primary: DOM-aware sentence scan inside <p> and <li> elements, binding ability names strictly
	// to <a title="...（特性）"> anchors inside the same block to avoid false matches on prose.
	root.Find("p, li").Each(func(_ int, el *goquery.Selection) {
		if isInsideNonGameSection(el) {
			return
		}
		abilityNames := ExtractAbilityNames(el)
		if len(abilityNames) == 0 {
			return
		}
		raw := ToSimplified(CleanInlineText(el.Text()))
		if !strings.Contains(raw, "世代") || !strings.Contains(raw, "特性") {
			return
		}
		for _, sent := range splitChineseSentences(raw) {
			if !strings.Contains(sent, "世代") || !strings.Contains(sent, "特性") {
				continue
			}
			if containsAnySubstring(sent, abilityNoiseKeywords) {
				continue
			}
			beforeGen, genStart, genEnd := 0, -1, -1
			if loc := reAbilityBeforeGenText.FindStringSubmatchIndex(sent); len(loc) == 4 {
				// Match "第X世代(之)前" before filtering "世代起/后" so combined clauses like
				// "耿鬼在第七世代前特性为飘浮，第七世代起变为咒术之躯。" are preserved.
				if g, ok := parseChineseGenNum(sent[loc[2]:loc[3]]); ok {
					beforeGen, genStart, genEnd = g, loc[0], loc[1]
				}
			} else if !containsAnySubstring(sent, abilityPostGenMarkers) {
				// Exclude "世代起/后/之后" only for single-generation phrasing ("在第五世代...")
				// which otherwise risks misinterpreting current-ability statements as historical.
				if loc := reAbilityInGenText.FindStringSubmatchIndex(sent); len(loc) == 4 {
					if g, ok := parseChineseGenNum(sent[loc[2]:loc[3]]); ok && g >= 3 {
						beforeGen, genStart, genEnd = g+1, loc[0], loc[1]
					}
				}
			}
			if beforeGen <= 1 {
				continue
			}

			afterClause, isHidden, ok := extractAbilityClause(sent, genStart, genEnd)
			if !ok {
				continue
			}
			applyAll := strings.Contains(sent, "所有形态") || strings.Contains(sent, "全部形态")
			if ab := matchEarliestAbility(afterClause, abilityNames); ab != "" {
				addRecord(beforeGen, ab, isHidden, applyAll)
			}
		}
	})

	// Legacy fallback for minimal HTML fragments without <p>/<li> wrappers (preserves existing tests).
	if len(records) == 0 {
		matches := reAbilityChange.FindAllStringSubmatch(htmlStr, -1)
		for _, m := range matches {
			if len(m) < 4 {
				continue
			}
			gen, ok := parseChineseGenNum(m[1])
			if !ok || gen <= 1 {
				continue
			}
			ability := ""
			if fragDoc, parseErr := goquery.NewDocumentFromReader(strings.NewReader(m[0])); parseErr == nil {
				if names := ExtractAbilityNames(fragDoc.Selection); len(names) > 0 {
					ability = names[0]
				}
			}
			if ability == "" {
				ability = ToSimplified(strings.TrimSpace(strings.TrimSuffix(m[2], "（特性）")))
			}
			isHidden := strings.Contains(ToSimplified(m[0]), "隐藏特性")
			addRecord(gen, ability, isHidden, false)
		}
	}

	sort.SliceStable(records, func(i, j int) bool {
		return records[i].BeforeGeneration < records[j].BeforeGeneration
	})
	return records
}

func selectArticleContent(doc *goquery.Document) *goquery.Selection {
	if content := doc.Find("#mw-content-text .mw-parser-output").First(); content.Length() > 0 {
		return content
	}
	if content := doc.Find("#mw-content-text").First(); content.Length() > 0 {
		return content
	}
	return doc.Selection
}

func isInsideNonGameSection(sel *goquery.Selection) bool {
	// Skip navboxes, references, and infoboxes (historical prose lives in article paragraphs/lists).
	if sel.Closest("table.navbox, div.navbox, ol.references, div.toc").Length() > 0 {
		return true
	}
	return false
}

func splitChineseSentences(s string) []string {
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return r == '。' || r == '；' || r == ';'
	})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func containsAnySubstring(s string, needles []string) bool {
	for _, n := range needles {
		if strings.Contains(s, n) {
			return true
		}
	}
	return false
}

// extractAbilityClause locates the historical ability predicate anchored to the matched
// generation span [genStart, genEnd], supporting both:
//   - Gen-first phrasing: "在第七世代前，特性为飘浮" / "在第五世代的内部数据中，隐藏特性为避雷针"
//   - Subject-first phrasing (52Poké Zapdos): "闪电鸟的隐藏特性在第五世代是避雷针"
//
// Bounding tail before any "世代起/后/之后" marker prevents crossing into a later current-ability clause.
func extractAbilityClause(sent string, genStart, genEnd int) (afterClause string, isHidden bool, ok bool) {
	tail := truncateAtAnySubstring(sent[genEnd:], abilityPostGenMarkers)

	// Path A: explicit "特性为" / "特性是" after the generation marker (earliest match wins).
	markerIdx := -1
	markerLen := 0
	for _, marker := range []string{"特性为", "特性是"} {
		if i := strings.Index(tail, marker); i >= 0 && (markerIdx < 0 || i < markerIdx) {
			markerIdx = i
			markerLen = len(marker)
		}
	}
	if markerIdx >= 0 {
		absIdx := genEnd + markerIdx
		isHidden = absIdx >= len("隐藏") && sent[absIdx-len("隐藏"):absIdx] == "隐藏"
		return tail[markerIdx+markerLen:], isHidden, true
	}

	// Path B: "(隐藏)特性" directly precedes the generation marker and "为/是" follows it.
	prefix := strings.TrimSpace(sent[:genStart])
	prefix = strings.TrimSuffix(prefix, "在")
	prefix = strings.TrimSuffix(prefix, "于")
	prefix = strings.TrimSpace(prefix)
	if !strings.HasSuffix(prefix, "特性") {
		return "", false, false
	}
	trimmedTail := strings.TrimLeft(tail, " \t，,")
	for _, copula := range []string{"为", "是"} {
		if strings.HasPrefix(trimmedTail, copula) {
			return trimmedTail[len(copula):], strings.HasSuffix(prefix, "隐藏特性"), true
		}
	}
	return "", false, false
}

// truncateAtAnySubstring cuts s at the earliest occurrence of any marker.
func truncateAtAnySubstring(s string, markers []string) string {
	cut := len(s)
	for _, m := range markers {
		if idx := strings.Index(s, m); idx >= 0 && idx < cut {
			cut = idx
		}
	}
	return s[:cut]
}

// matchEarliestAbility truncates afterClause at clause punctuation and picks the ability
// appearing earliest in the clause (longest match breaks ties), avoiding DOM-link-order bias.
func matchEarliestAbility(afterClause string, abilityNames []string) string {
	if cut := strings.IndexAny(afterClause, "，,；;。"); cut >= 0 {
		afterClause = afterClause[:cut]
	}
	bestAbility := ""
	bestIdx := -1
	for _, ab := range abilityNames {
		pos := strings.Index(afterClause, ab)
		if pos < 0 {
			continue
		}
		if bestIdx < 0 || pos < bestIdx || (pos == bestIdx && len(ab) > len(bestAbility)) {
			bestIdx = pos
			bestAbility = ab
		}
	}
	return bestAbility
}

func extractTypesFromClause(clause string) (string, string) {
	matches := reTypeToken.FindAllStringSubmatch(clause, -1)
	var types []string
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		if t := NormalizeTypeName(m[1]); t != "" {
			types = append(types, t)
		}
	}
	types = uniqueStrings(types)
	if len(types) == 0 {
		return "", ""
	}
	if len(types) == 1 {
		return types[0], ""
	}
	return types[0], types[1]
}
