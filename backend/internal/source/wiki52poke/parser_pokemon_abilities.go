package wiki52poke

import (
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

type toggleFormAbilities struct {
	Abilities     []string
	HiddenAbility string
}

// ExtractAbilityNames extracts canonical ability names from anchors whose title ends with （特性）.
func ExtractAbilityNames(sel *goquery.Selection) []string {
	var names []string
	sel.Find("a").Each(func(_ int, a *goquery.Selection) {
		title, _ := a.Attr("title")
		title = CleanInlineText(title)
		if !strings.HasSuffix(title, "（特性）") && !strings.HasSuffix(title, "(特性)") {
			return
		}
		titleName := strings.TrimSuffix(strings.TrimSuffix(title, "（特性）"), "(特性)")
		titleName = strings.TrimSpace(titleName)
		label := CleanInlineText(a.Text())
		name := titleName
		if label != "" && !reAbilityBrackets.MatchString(label) {
			name = label
		}
		name = ToSimplified(name)
		if name != "" && !skipAbilityLabels[name] {
			names = append(names, name)
		}
	})
	return uniqueStrings(names)
}

// ExtractAbilityChanges extracts historical ability changes ("第X世代前...特性为...") from HTML.
func ExtractAbilityChanges(html string) []AbilityChange {
	var records []AbilityChange
	matches := reAbilityChange.FindAllStringSubmatch(html, -1)
	for _, m := range matches {
		if len(m) < 4 {
			continue
		}
		gen, ok := parseChineseGenNum(m[1])
		if !ok || gen <= 0 {
			continue
		}
		ability := ""
		if fragDoc, err := goquery.NewDocumentFromReader(strings.NewReader(m[0])); err == nil {
			if names := ExtractAbilityNames(fragDoc.Selection); len(names) > 0 {
				ability = names[0]
			}
		}
		if ability == "" {
			ability = ToSimplified(strings.TrimSpace(strings.TrimSuffix(m[2], "（特性）")))
		}
		if ability != "" {
			records = append(records, AbilityChange{
				BeforeGeneration: gen,
				Ability:          ability,
			})
		}
	}
	return records
}

// ParsePokemonAbilities extracts default-form abilities, hidden ability, and historical changes.
// Matches 52Poké Wiki's actual infobox structure (<a title="特性"> followed by table.bgwhite.fulltable),
// with a fallback for simple <th>特性</th> tables.
func ParsePokemonAbilities(html string) ParsedPokemonAbilities {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return ParsedPokemonAbilities{}
	}

	var result ParsedPokemonAbilities
	if abTable := findDefaultAbilityTable(doc); abTable != nil {
		result.Abilities, result.HiddenAbility = extractAbilitiesFromTable(abTable)
	}

	// Fallback for simplified/legacy tables using <th>特性</th>
	if len(result.Abilities) == 0 && result.HiddenAbility == "" {
		doc.Find("table.roundy tr, table.fulltable tr").EachWithBreak(func(_ int, tr *goquery.Selection) bool {
			th := ToSimplified(CleanInlineText(tr.Find("th").First().Text()))
			if th == "" || !strings.Contains(th, "特性") {
				return true
			}
			td := tr.Find("td").First()
			if td.Length() == 0 {
				return true
			}
			ab, hid := extractAbilitiesFromCell(td)
			if len(ab) > 0 || hid != "" {
				result.Abilities = ab
				result.HiddenAbility = hid
				return false
			}
			return true
		})
	}

	result.Changes = ExtractAbilityChanges(html)
	return result
}

// ParsePokemonFormAbilities extracts default-form AND per-form abilities from a 52Poké detail page.
func ParsePokemonFormAbilities(html, baseNameZh string) ParsedAllPokemonAbilities {
	def := ParsePokemonAbilities(html)
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return ParsedAllPokemonAbilities{Default: def}
	}

	formMap := extractToggleFormHeaders(doc)
	formAbilities := extractToggleFormAbilities(doc)
	defaultAlias := detectDefaultFormAlias(formMap, baseNameZh)

	// If default form abilities were missed by global lookup, pull from first form toggle
	if len(def.Abilities) == 0 && def.HiddenAbility == "" && len(formMap) > 0 {
		firstIdx := minMapKey(formMap)
		if fa, ok := formAbilities[firstIdx]; ok {
			def.Abilities = fa.Abilities
			def.HiddenAbility = fa.HiddenAbility
		}
	}

	indices := sortedMapKeys(formMap)
	var forms []FormAbilityEntry
	for _, idx := range indices {
		fm := formMap[idx]
		name := fm.NameZh
		if name == baseNameZh || (defaultAlias != "" && name == defaultAlias) {
			continue
		}
		if isNonBattleFormName(name) {
			continue
		}
		fa, ok := formAbilities[idx]
		if !ok || (len(fa.Abilities) == 0 && fa.HiddenAbility == "") {
			continue
		}
		forms = append(forms, FormAbilityEntry{
			NameZh:        name,
			FormType:      DeriveFormType("", "", name, false),
			Abilities:     fa.Abilities,
			HiddenAbility: fa.HiddenAbility,
		})
	}

	return ParsedAllPokemonAbilities{
		Default: def,
		Forms:   forms,
	}
}

func findDefaultAbilityTable(doc *goquery.Document) *goquery.Selection {
	// Prefer locating <a title="特性"> and finding its associated table.bgwhite.fulltable
	var found *goquery.Selection
	doc.Find(`a[title="特性"]`).EachWithBreak(func(_ int, label *goquery.Selection) bool {
		parentTD := label.Closest("td")
		if parentTD.Length() > 0 {
			if tbl := parentTD.Find("table.bgwhite.fulltable").First(); tbl.Length() > 0 {
				found = tbl
				return false
			}
			if tbl := parentTD.Find("table.bgwhite").First(); tbl.Length() > 0 {
				found = tbl
				return false
			}
		}
		outer := label.Closest("table.fulltable")
		if outer.Length() > 0 {
			if tbl := outer.Find("table.bgwhite.fulltable").First(); tbl.Length() > 0 {
				found = tbl
				return false
			}
			if tbl := outer.Find("table.bgwhite").First(); tbl.Length() > 0 {
				found = tbl
				return false
			}
		}
		return true
	})
	return found
}

func extractAbilitiesFromTable(tbl *goquery.Selection) ([]string, string) {
	var abilities []string
	var hidden string
	tbl.Find("td").Each(func(_ int, cell *goquery.Selection) {
		names := ExtractAbilityNames(cell)
		if len(names) == 0 {
			return
		}
		cellText := CleanInlineText(cell.Text())
		if strings.Contains(cellText, "隐藏特性") || strings.Contains(cellText, "隱藏特性") {
			if hidden == "" {
				hidden = names[0]
			}
		} else {
			abilities = append(abilities, names...)
		}
	})
	return uniqueStrings(abilities), hidden
}

func extractAbilitiesFromCell(td *goquery.Selection) ([]string, string) {
	var abilities []string
	var hidden string
	if td.Find("td").Length() > 0 {
		return extractAbilitiesFromTable(td)
	}
	td.Find("a").Each(func(_ int, a *goquery.Selection) {
		name := ToSimplified(CleanInlineText(a.Text()))
		if name == "" || skipAbilityLabels[name] || strings.Contains(name, "世代") {
			return
		}
		title, _ := a.Attr("title")
		if title != "" && !strings.HasSuffix(CleanInlineText(title), "（特性）") && !strings.HasSuffix(CleanInlineText(title), "(特性)") {
			if strings.HasPrefix(name, "[") || strings.Contains(title, "注释") {
				return
			}
		}
		parentText := ToSimplified(CleanInlineText(a.Parent().Text()))
		if strings.Contains(parentText, "隐藏特性") {
			if hidden == "" {
				hidden = name
			}
		} else {
			abilities = append(abilities, name)
		}
	})
	return uniqueStrings(abilities), hidden
}

func extractToggleFormAbilities(doc *goquery.Document) map[int]toggleFormAbilities {
	result := make(map[int]toggleFormAbilities)
	doc.Find("._toggle").Each(func(_ int, container *goquery.Selection) {
		clsAttr, _ := container.Attr("class")
		classes := strings.Fields(clsAttr)
		formIdx := -1
		for _, c := range classes {
			if m := reToggleFormClass.FindStringSubmatch(c); len(m) == 2 {
				if n, err := strconv.Atoi(m[1]); err == nil {
					formIdx = n
					break
				}
			}
		}
		if formIdx < 0 {
			return
		}
		if _, exists := result[formIdx]; exists {
			return
		}

		// Locate outer table.fulltable containing <a title="特性">, then inner table.bgwhite
		var outerTable *goquery.Selection
		container.Find("table.fulltable").EachWithBreak(func(_ int, ft *goquery.Selection) bool {
			if ft.Find(`a[title="特性"]`).Length() > 0 {
				outerTable = ft
				return false
			}
			return true
		})
		if outerTable == nil {
			return
		}
		abTable := outerTable.Find("table.bgwhite").First()
		if abTable.Length() == 0 {
			abTable = outerTable
		}
		ab, hid := extractAbilitiesFromTable(abTable)
		if len(ab) > 0 || hid != "" {
			result[formIdx] = toggleFormAbilities{
				Abilities:     ab,
				HiddenAbility: hid,
			}
		}
	})
	return result
}
