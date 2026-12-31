package crawler

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// PokemonSeed represents a Pokemon row parsed from 52Poké 全国图鉴简单版.
type PokemonSeed struct {
	DexNumber   int
	NameZh      string
	NameJa      string
	NameEn      string
	DetailURL   string
	Generations []int
}

// ImageAsset holds a resolved Pokemon artwork/sprite URL.
type ImageAsset struct {
	URL string
	Alt string
}

// StatBlock holds the 6 base stats.
type StatBlock struct {
	HP  int
	Atk int
	Def int
	SpA int
	SpD int
	Spe int
}

// StatVariant holds base stats scoped to an effective generation and optional game version override.
type StatVariant struct {
	Generation      int
	GameVersionCode string
	HP              int
	Atk             int
	Def             int
	SpA             int
	SpD             int
	Spe             int
}

// FormPayload represents one form parsed from a Pokemon detail page.
type FormPayload struct {
	NameZh        string
	NameEn        string
	FormType      string
	FormCategory  string
	IsDefault     bool
	SortOrder     int
	PrimaryType   string
	SecondaryType string
	Abilities     []string
	HiddenAbility string
	BaseStats     *StatBlock
	StatVariants  []StatVariant
	Images        map[string]ImageAsset
}

// PokemonPayload is the normalized record for UpsertPokemonDetail.
type PokemonPayload struct {
	DexNumber      int
	NameZh         string
	NameJa         string
	NameEn         string
	Category       string
	HeightM        *float64
	WeightKg       *float64
	Generations    []int
	PrimaryType    string
	SecondaryType  string
	Abilities      []string
	HiddenAbility  string
	AbilityChanges []AbilityChange
	BaseStats      *StatBlock
	Images         map[string]ImageAsset
	Forms          []FormPayload
	Source         *RawPage
}

// AbilityChange records an ability that changed before a given generation.
type AbilityChange struct {
	BeforeGeneration int
	Ability          string
}

// ParsedPokemonAbilities is the result of ParsePokemonAbilities.
type ParsedPokemonAbilities struct {
	Abilities     []string
	HiddenAbility string
	Changes       []AbilityChange
}

// FormAbilityEntry holds parsed abilities for one non-default form.
type FormAbilityEntry struct {
	NameZh        string
	FormType      string
	Abilities     []string
	HiddenAbility string
}

// ParsedAllPokemonAbilities holds default-form and alternate-form abilities parsed from a detail page.
type ParsedAllPokemonAbilities struct {
	Default ParsedPokemonAbilities
	Forms   []FormAbilityEntry
}

// PokemonCacheKey returns the cache filename key for a Pokemon dex number.
func PokemonCacheKey(dex int) string {
	return fmt.Sprintf("pokemon-%04d", dex)
}

var (
	reDexNumber        = regexp.MustCompile(`#?0*(\d{1,4})`)
	reHeightM          = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*(?:m|米)`)
	reWeightKg         = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*(?:kg|千克|公斤)`)
	reAbilityBrackets  = regexp.MustCompile(`[()\[\]{}]`)
	reAbilityChange    = regexp.MustCompile(`第([一二三四五六七八九十]+)世代</a>前[^。]{0,48}?特性[为為]\s*<a\b[^>]*title=["']([^"']+（特性）)["'][^>]*>([\s\S]*?)</a>`)
	reTogglerFormIdx   = regexp.MustCompile(`_toggler_show-form(\d+)`)
	reTogglePBaseIdx   = regexp.MustCompile(`toggle-p-(\d+)base`)
	reToggleCBaseIdx   = regexp.MustCompile(`toggle-(\d+)base`)
	reToggleFormClass  = regexp.MustCompile(`^form(\d+)$`)
	reStatGenMarker    = regexp.MustCompile(`[（(]?(第[一二三四五六七八九十]+世代(?:起|之前|以前)?)[）)]?`)
	reStatHP           = regexp.MustCompile(`(?:ＨＰ|HP)\s*[：:]\s*(\d+)`)
	reStatAtk          = regexp.MustCompile(`攻击\s*[：:]\s*(\d+)`)
	reStatDef          = regexp.MustCompile(`防御\s*[：:]\s*(\d+)`)
	reStatSpA          = regexp.MustCompile(`特攻\s*[：:]\s*(\d+)`)
	reStatSpD          = regexp.MustCompile(`特防\s*[：:]\s*(\d+)`)
	reStatSpe          = regexp.MustCompile(`速度\s*[：:]\s*(\d+)`)
	reFullStatBlock    = regexp.MustCompile(`(?:ＨＰ|HP)\s*[：:]?\s*(\d+)[\s\S]{0,360}?攻击\s*[：:]?\s*(\d+)[\s\S]{0,360}?防御\s*[：:]?\s*(\d+)[\s\S]{0,360}?特攻\s*[：:]?\s*(\d+)[\s\S]{0,360}?特防\s*[：:]?\s*(\d+)[\s\S]{0,360}?速度\s*[：:]?\s*(\d+)`)
	skipAbilityLabels  = map[string]bool{"特性": true, "隐藏特性": true, "隱藏特性": true, "或": true}
	nonBattleFormWords = []string{"搭档", "同行", "Let's Go", "换装", "戴着帽子"}
)

// ParsePokemonListPage parses 52Poké 宝可梦列表（按全国图鉴编号）/简单版 HTML.
func ParsePokemonListPage(html string) []PokemonSeed {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil
	}
	var seeds []PokemonSeed
	seen := make(map[int]bool)

	doc.Find("table tr").Each(func(_ int, tr *goquery.Selection) {
		tds := tr.Find("td")
		if tds.Length() < 2 {
			return
		}
		dexText := CleanInlineText(tds.Eq(0).Text())
		m := reDexNumber.FindStringSubmatch(dexText)
		if len(m) < 2 {
			return
		}
		dex, err := strconv.Atoi(m[1])
		if err != nil || dex <= 0 || dex > 2000 || seen[dex] {
			return
		}

		// Find Pokemon link cell (often col 1 or col 2 when there is an icon column)
		var nameZh, detailURL, nameJa, nameEn string
		nameColIdx := 1
		for i := 1; i < tds.Length() && i <= 3; i++ {
			a := tds.Eq(i).Find("a").First()
			txt := ToSimplified(CleanInlineText(a.Text()))
			if txt != "" {
				nameZh = txt
				href, _ := a.Attr("href")
				detailURL = ResolveWikiHref(href)
				nameColIdx = i
				break
			}
		}
		if nameZh == "" {
			return
		}
		if detailURL == "" {
			detailURL = BuildWikiURL(nameZh)
		}
		if tds.Length() > nameColIdx+1 {
			nameJa = CleanInlineText(tds.Eq(nameColIdx + 1).Text())
		}
		if tds.Length() > nameColIdx+2 {
			nameEn = CleanInlineText(tds.Eq(nameColIdx + 2).Text())
		}

		introGen := InferGenerationFromDex(dex)
		maxGen := CurrentMaxMainlineGeneration
		if introGen > maxGen {
			maxGen = introGen
		}
		gens := make([]int, 0, maxGen-introGen+1)
		for g := introGen; g <= maxGen; g++ {
			gens = append(gens, g)
		}

		seen[dex] = true
		seeds = append(seeds, PokemonSeed{
			DexNumber:   dex,
			NameZh:      nameZh,
			NameJa:      nameJa,
			NameEn:      nameEn,
			DetailURL:   detailURL,
			Generations: gens,
		})
	})

	sort.Slice(seeds, func(i, j int) bool {
		return seeds[i].DexNumber < seeds[j].DexNumber
	})
	return seeds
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
		// In 52Poké infoboxes, <a title="特性"> is inside a <td>/<b> whose parent <td> contains <table class="bgwhite fulltable">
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
		// Or the next table inside the same outer fulltable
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
	// First check for nested <td> cells
	innerTDs := td.Find("td")
	if innerTDs.Length() > 0 {
		return extractAbilitiesFromTable(td)
	}
	// Otherwise inspect anchors directly (supporting title="...（特性）" or text links)
	td.Find("a").Each(func(_ int, a *goquery.Selection) {
		name := ToSimplified(CleanInlineText(a.Text()))
		if name == "" || skipAbilityLabels[name] || strings.Contains(name, "世代") {
			return
		}
		title, _ := a.Attr("title")
		if title != "" && !strings.HasSuffix(CleanInlineText(title), "（特性）") && !strings.HasSuffix(CleanInlineText(title), "(特性)") {
			// Skip non-ability links like "[注 1]"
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

// NormalizePokemonDetailPage extracts full Pokemon metadata, types, abilities, stats,
// multi-form toggle entries (with per-form types, abilities, generation stat variants),
// and scored official/shiny/sprite images from a 52Poké Pokemon detail page.
func NormalizePokemonDetailPage(page *RawPage, seed PokemonSeed) PokemonPayload {
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(page.HTML))
	payload := PokemonPayload{
		DexNumber:   seed.DexNumber,
		NameZh:      seed.NameZh,
		NameJa:      seed.NameJa,
		NameEn:      seed.NameEn,
		Generations: seed.Generations,
		Source:      page,
	}
	if len(payload.Generations) == 0 {
		intro := InferGenerationFromDex(seed.DexNumber)
		maxGen := CurrentMaxMainlineGeneration
		if intro > maxGen {
			maxGen = intro
		}
		for g := intro; g <= maxGen; g++ {
			payload.Generations = append(payload.Generations, g)
		}
	}
	if doc == nil {
		return payload
	}

	// 1. Default types from <a title="属性"> table (primary strategy) + fallback <th>属性</th>
	types := extractDefaultTypes(doc)
	if len(types) >= 1 {
		payload.PrimaryType = types[0]
	}
	if len(types) >= 2 && types[1] != types[0] {
		payload.SecondaryType = types[1]
	}

	// 2. Category, height, weight from infobox
	extractInfoboxMeta(doc, &payload)

	// 3. Default abilities & historical changes
	parsedAb := ParsePokemonAbilities(page.HTML)
	payload.Abilities = parsedAb.Abilities
	payload.HiddenAbility = parsedAb.HiddenAbility
	payload.AbilityChanges = parsedAb.Changes

	// 4. Multi-form HTML toggle extraction (types, per-form abilities, per-form & per-gen stats)
	extraForms, baseStatVariants := extractFormsFromHTML(doc, seed.NameZh)

	// 5. Base stats (prefer baseStatVariants latest mainline generation, else extract from page text)
	var baseStats *StatBlock
	if len(baseStatVariants) > 0 {
		latest := pickLatestStatVariant(baseStatVariants)
		baseStats = &StatBlock{
			HP: latest.HP, Atk: latest.Atk, Def: latest.Def,
			SpA: latest.SpA, SpD: latest.SpD, Spe: latest.Spe,
		}
	} else {
		baseStats = extractDefaultBaseStats(doc)
	}
	payload.BaseStats = baseStats

	// If default abilities were empty but form1 toggle had them, pull from form1
	if len(payload.Abilities) == 0 && payload.HiddenAbility == "" {
		formMap := extractToggleFormHeaders(doc)
		formAbs := extractToggleFormAbilities(doc)
		if len(formMap) > 0 {
			if fa, ok := formAbs[minMapKey(formMap)]; ok {
				payload.Abilities = fa.Abilities
				payload.HiddenAbility = fa.HiddenAbility
			}
		}
	}

	// 6. Build forms list (default form + extra forms)
	defaultForm := FormPayload{
		NameZh:        seed.NameZh,
		NameEn:        seed.NameEn,
		FormType:      "default",
		FormCategory:  "default",
		IsDefault:     true,
		SortOrder:     0,
		PrimaryType:   payload.PrimaryType,
		SecondaryType: payload.SecondaryType,
		Abilities:     payload.Abilities,
		HiddenAbility: payload.HiddenAbility,
		BaseStats:     baseStats,
		StatVariants:  baseStatVariants,
	}

	forms := make([]FormPayload, 0, 1+len(extraForms))
	forms = append(forms, defaultForm)
	for i, ef := range extraForms {
		ef.SortOrder = i + 1
		if ef.PrimaryType == "" {
			ef.PrimaryType = payload.PrimaryType
			if ef.SecondaryType == "" {
				ef.SecondaryType = payload.SecondaryType
			}
		}
		// Mega forms must not blindly inherit base-form abilities or hidden abilities when
		// their infobox has none (e.g. Legends: Z-A Mega forms debuted without abilities).
		if len(ef.Abilities) == 0 && ef.HiddenAbility == "" && ef.FormCategory != "mega" {
			ef.Abilities = payload.Abilities
			ef.HiddenAbility = payload.HiddenAbility
		}
		if ef.BaseStats == nil && baseStats != nil {
			cp := *baseStats
			ef.BaseStats = &cp
		}
		forms = append(forms, ef)
	}

	// 7. Resolve base & per-form images (official, shinyOfficial, sprite, shinySprite)
	baseImgs, formImgs := ResolvePokemonImageAssets(page.HTML, seed.DexNumber, seed.NameZh, seed.NameEn, forms)
	payload.Images = baseImgs
	forms[0].Images = baseImgs
	for i := 1; i < len(forms); i++ {
		if imgs, ok := formImgs[forms[i].NameZh]; ok {
			forms[i].Images = imgs
		}
	}
	payload.Forms = forms

	return payload
}

type toggleFormHeader struct {
	NameZh        string
	PrimaryType   string
	SecondaryType string
}

type toggleFormAbilities struct {
	Abilities     []string
	HiddenAbility string
}

func extractToggleFormHeaders(doc *goquery.Document) map[int]toggleFormHeader {
	formMap := make(map[int]toggleFormHeader)
	doc.Find("th").Each(func(_ int, th *goquery.Selection) {
		clsAttr, ok := th.Attr("class")
		if !ok || !strings.Contains(clsAttr, "_toggler_show-form") {
			return
		}
		classes := strings.Fields(clsAttr)
		for _, c := range classes {
			if c == "hide" {
				return
			}
		}
		name := ToSimplified(CleanInlineText(th.Text()))
		if name == "" {
			return
		}
		formIdx := -1
		for _, c := range classes {
			if m := reTogglerFormIdx.FindStringSubmatch(c); len(m) == 2 {
				if n, err := strconv.Atoi(m[1]); err == nil {
					formIdx = n
					break
				}
			}
		}
		if formIdx < 0 {
			return
		}
		if _, exists := formMap[formIdx]; exists {
			return
		}

		var primaryType, secondaryType string
		for _, c := range classes {
			if strings.HasPrefix(c, "bgl-") && len(c) > 4 {
				if t := NormalizeTypeName(c[4:]); t != "" {
					primaryType = t
				}
			} else if strings.HasPrefix(c, "bd-") && len(c) > 3 {
				if t := NormalizeTypeName(c[3:]); t != "" {
					secondaryType = t
				}
			}
		}
		if secondaryType == primaryType {
			secondaryType = ""
		}
		formMap[formIdx] = toggleFormHeader{
			NameZh:        name,
			PrimaryType:   primaryType,
			SecondaryType: secondaryType,
		}
	})
	return formMap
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

func detectDefaultFormAlias(formMap map[int]toggleFormHeader, baseNameZh string) string {
	if len(formMap) == 0 {
		return ""
	}
	firstName := formMap[minMapKey(formMap)].NameZh
	if firstName != "" && firstName != baseNameZh {
		return firstName
	}
	return ""
}

func isNonBattleFormName(name string) bool {
	for _, kw := range nonBattleFormWords {
		if strings.Contains(name, kw) {
			return true
		}
	}
	return false
}

func extractFormsFromHTML(doc *goquery.Document, baseNameZh string) ([]FormPayload, []StatVariant) {
	// 1. Form headers from th._toggler_show-formN
	formMap := extractToggleFormHeaders(doc)

	// 2. Stat labels & effective generation markers from span.toggle-pbase (excluding toggle-lbase)
	statFormNames := make(map[int]string)
	type statGenKey struct {
		generation      int
		gameVersionCode string
	}
	statGenInfo := make(map[int]statGenKey)
	doc.Find("span.toggle-pbase").Each(func(_ int, span *goquery.Selection) {
		clsAttr, _ := span.Attr("class")
		classes := strings.Fields(clsAttr)
		for _, c := range classes {
			if c == "toggle-lbase" {
				return
			}
		}
		idx := -1
		for _, c := range classes {
			if m := reTogglePBaseIdx.FindStringSubmatch(c); len(m) == 2 {
				if n, err := strconv.Atoi(m[1]); err == nil {
					idx = n
					break
				}
			}
		}
		if idx < 0 {
			return
		}
		rawText := ToSimplified(CleanInlineText(span.Text()))
		name := rawText
		if m := reStatGenMarker.FindStringSubmatch(rawText); len(m) == 2 {
			genTag := m[1]
			if g := ParseGenerationFromText(genTag); g != nil {
				gv := *g
				if strings.Contains(genTag, "之前") || strings.Contains(genTag, "以前") {
					// Pre-change baseline (e.g. "第六世代之前") maps to generation = 0.
					statGenInfo[idx] = statGenKey{generation: 0}
				} else {
					statGenInfo[idx] = statGenKey{generation: gv}
				}
			}
			name = strings.TrimSpace(reStatGenMarker.ReplaceAllString(rawText, ""))
		}
		if name != "" && name != "一般" {
			statFormNames[idx] = name
		}
	})

	// 3. Per-tab stat blocks from div.toggle-cbase
	statBlocks := make(map[int]StatBlock)
	doc.Find("div.toggle-cbase").Each(func(_ int, div *goquery.Selection) {
		clsAttr, _ := div.Attr("class")
		classes := strings.Fields(clsAttr)
		idx := -1
		for _, c := range classes {
			if m := reToggleCBaseIdx.FindStringSubmatch(c); len(m) == 2 {
				if n, err := strconv.Atoi(m[1]); err == nil {
					idx = n
					break
				}
			}
		}
		if idx < 0 {
			return
		}
		txt := ToSimplified(CleanInlineText(div.Text()))
		if sb := parseLabeledStats(txt); sb != nil {
			statBlocks[idx] = *sb
		}
	})

	// 4. Per-form abilities from ._toggle.formN
	formAbilities := extractToggleFormAbilities(doc)

	// 5. Default form alias
	defaultAlias := detectDefaultFormAlias(formMap, baseNameZh)

	// 6. Base form generation stat variants
	var baseStatVariants []StatVariant
	usedStatIdx := make(map[int]bool)

	for _, statIdx := range sortedMapKeys(statFormNames) {
		statName := statFormNames[statIdx]
		sb, hasStats := statBlocks[statIdx]
		if !hasStats {
			continue
		}
		isDefault := statName == baseNameZh || (defaultAlias != "" && statName == defaultAlias)
		if isDefault {
			gk := statGenInfo[statIdx]
			baseStatVariants = append(baseStatVariants, StatVariant{
				Generation:      gk.generation,
				GameVersionCode: gk.gameVersionCode,
				HP:              sb.HP, Atk: sb.Atk, Def: sb.Def,
				SpA: sb.SpA, SpD: sb.SpD, Spe: sb.Spe,
			})
			usedStatIdx[statIdx] = true
		}
	}
	// Pure generation markers without a distinct form name (e.g. "第六世代起")
	for _, statIdx := range sortedMapKeys(statGenInfo) {
		if usedStatIdx[statIdx] {
			continue
		}
		sb, hasStats := statBlocks[statIdx]
		if !hasStats {
			continue
		}
		statName := statFormNames[statIdx]
		if statName == "" || statName == baseNameZh {
			gk := statGenInfo[statIdx]
			baseStatVariants = append(baseStatVariants, StatVariant{
				Generation:      gk.generation,
				GameVersionCode: gk.gameVersionCode,
				HP:              sb.HP, Atk: sb.Atk, Def: sb.Def,
				SpA: sb.SpA, SpD: sb.SpD, Spe: sb.Spe,
			})
			usedStatIdx[statIdx] = true
		}
	}

	// 7. Build extra forms from formMap (th._toggler_show-formN)
	var forms []FormPayload
	for _, idx := range sortedMapKeys(formMap) {
		fm := formMap[idx]
		name := fm.NameZh
		if name == baseNameZh || (defaultAlias != "" && name == defaultAlias) {
			continue
		}
		if isNonBattleFormName(name) {
			continue
		}

		// Collect stat variants by highest specificity match (form_map idx and toggle-cbase idx are distinct!)
		// Note: do NOT mark matched non-default stat tabs as consumed, because cosmetic Mega variants
		// (e.g. Mega Tatsugiri Curly/Droopy/Stretchy, Mega Magearna Original Color) share a single "超级进化" stat tab.
		bestScore := 0
		type scoredStatMatch struct {
			statIdx int
			score   int
		}
		var matches []scoredStatMatch
		for _, statIdx := range sortedMapKeys(statFormNames) {
			if usedStatIdx[statIdx] {
				continue
			}
			if _, hasStats := statBlocks[statIdx]; !hasStats {
				continue
			}
			score := scoreFormStatTabMatch(name, statFormNames[statIdx])
			if score <= 0 {
				continue
			}
			if score > bestScore {
				bestScore = score
			}
			matches = append(matches, scoredStatMatch{statIdx: statIdx, score: score})
		}

		var statVariants []StatVariant
		for _, m := range matches {
			if m.score < bestScore {
				continue
			}
			sb := statBlocks[m.statIdx]
			gk := statGenInfo[m.statIdx]
			statVariants = append(statVariants, StatVariant{
				Generation:      gk.generation,
				GameVersionCode: gk.gameVersionCode,
				HP:              sb.HP, Atk: sb.Atk, Def: sb.Def,
				SpA: sb.SpA, SpD: sb.SpD, Spe: sb.Spe,
			})
		}

		// Deduplicate stat variants with identical (generation, game_version_code)
		if len(statVariants) > 1 {
			statVariants = dedupeStatVariants(statVariants)
		}

		fa := formAbilities[idx]
		ft := DeriveFormType("", "", name, false)
		fp := FormPayload{
			NameZh:        name,
			FormType:      ft,
			FormCategory:  DeriveFormCategory(ft, name),
			IsDefault:     false,
			PrimaryType:   fm.PrimaryType,
			SecondaryType: fm.SecondaryType,
			Abilities:     fa.Abilities,
			HiddenAbility: fa.HiddenAbility,
		}
		if len(statVariants) > 1 {
			fp.StatVariants = statVariants
			latest := pickLatestStatVariant(statVariants)
			fp.BaseStats = &StatBlock{
				HP: latest.HP, Atk: latest.Atk, Def: latest.Def,
				SpA: latest.SpA, SpD: latest.SpD, Spe: latest.Spe,
			}
		} else if len(statVariants) == 1 {
			v := statVariants[0]
			fp.BaseStats = &StatBlock{
				HP: v.HP, Atk: v.Atk, Def: v.Def,
				SpA: v.SpA, SpD: v.SpD, Spe: v.Spe,
			}
			if v.Generation > 0 || v.GameVersionCode != "" {
				fp.StatVariants = statVariants
			}
		}

		forms = append(forms, fp)
	}

	return forms, baseStatVariants
}

func normalizeStatTabLabel(s string) string {
	n := strings.ToLower(NormalizeNFKC(s))
	n = strings.NewReplacer("(", "", ")", "", "（", "", "）", "", " ", "", "\t", "").Replace(n)
	return n
}

func detectRegionTag(norm string) string {
	for _, region := range []string{"阿罗拉", "伽勒尔", "洗翠", "帕底亚"} {
		if strings.Contains(norm, region) {
			return region
		}
	}
	return ""
}

func formNameMatchesStatTab(formName, statName string) bool {
	return scoreFormStatTabMatch(formName, statName) > 0
}

func scoreFormStatTabMatch(formName, statName string) int {
	fNorm := normalizeStatTabLabel(formName)
	sNorm := normalizeStatTabLabel(statName)
	if fNorm == "" || sNorm == "" {
		return 0
	}

	// Region mismatch guard: regional forms must only match tabs of the same region,
	// and non-regional forms must not match regional tabs.
	fRegion := detectRegionTag(fNorm)
	sRegion := detectRegionTag(sNorm)
	if fRegion != sRegion {
		return 0
	}

	// Zen mode guard: prevent 伽勒尔的样子(普通模式) from matching 伽勒尔的样子(达摩模式) and vice versa.
	if strings.Contains(fNorm, "达摩模式") != strings.Contains(sNorm, "达摩模式") {
		return 0
	}

	if fNorm == sNorm {
		return 100
	}
	if strings.Contains(fNorm, sNorm) {
		return 60 + len([]rune(sNorm))
	}
	if strings.Contains(sNorm, fNorm) {
		return 60 + len([]rune(fNorm))
	}

	// Slash-separated combined stat tab (e.g. "加热/清洗/结冰/旋转/切割洛托姆")
	if strings.Contains(sNorm, "/") {
		parts := strings.Split(sNorm, "/")
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if len([]rune(part)) >= 2 && strings.Contains(fNorm, part) {
				return 65 + len([]rune(part))
			}
		}
	}

	// Primal Reversion: "原始盖欧卡"/"原始固拉多" <-> "原始回归"
	if strings.Contains(fNorm, "原始") && strings.Contains(sNorm, "原始") {
		return 70
	}

	// Battle Bond / Ash-Greninja: "牵绊变身" <-> "小智版"
	fAsh := strings.Contains(fNorm, "牵绊变身") || strings.Contains(fNorm, "小智版")
	sAsh := strings.Contains(sNorm, "牵绊变身") || strings.Contains(sNorm, "小智版")
	if fAsh && sAsh {
		return 70
	}

	// Eiscue Noice Face: "解冻头" <-> "解冻形态"
	if strings.Contains(fNorm, "解冻") && strings.Contains(sNorm, "解冻") {
		return 70
	}

	if strings.Contains(fNorm, "超级") || strings.Contains(fNorm, "超級") {
		suffix := ""
		switch {
		case strings.Contains(fNorm, "x"):
			suffix = "x"
		case strings.Contains(fNorm, "y"):
			suffix = "y"
		case strings.Contains(fNorm, "z"):
			suffix = "z"
		}
		if suffix != "" && strings.Contains(sNorm, suffix) {
			return 55
		}
		if suffix == "" && (strings.Contains(sNorm, "超级进化") || strings.Contains(sNorm, "超級進化")) &&
			!strings.Contains(sNorm, "x") && !strings.Contains(sNorm, "y") && !strings.Contains(sNorm, "z") {
			return 55
		}
	}
	if fRegion != "" && fRegion == sRegion {
		return 40
	}
	if strings.Contains(fNorm, "超极巨") && strings.Contains(sNorm, "超极巨") {
		return 40
	}
	return 0
}

func pickLatestStatVariant(variants []StatVariant) StatVariant {
	latest := variants[0]
	latestMainline := latest.GameVersionCode == "" && latest.Generation < 99
	for _, v := range variants[1:] {
		isMainline := v.GameVersionCode == "" && v.Generation < 99
		if isMainline && !latestMainline {
			latest = v
			latestMainline = true
		} else if isMainline == latestMainline && v.Generation > latest.Generation {
			latest = v
		}
	}
	return latest
}

func dedupeStatVariants(variants []StatVariant) []StatVariant {
	seen := make(map[string]bool)
	var out []StatVariant
	for _, v := range variants {
		key := fmt.Sprintf("%d|%s", v.Generation, v.GameVersionCode)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, v)
	}
	return out
}

func extractDefaultTypes(doc *goquery.Document) []string {
	var types []string
	// Primary: <a title="属性"> inside infobox table
	doc.Find(`a[title="属性"]`).EachWithBreak(func(_ int, label *goquery.Selection) bool {
		tbl := label.Closest("table")
		if tbl.Length() == 0 {
			return true
		}
		tbl.Find("a").Each(func(_ int, a *goquery.Selection) {
			t := NormalizeTypeName(a.Text())
			if t == "" {
				if title, ok := a.Attr("title"); ok {
					t = NormalizeTypeName(strings.TrimSuffix(title, "（属性）"))
				}
			}
			if t != "" {
				types = append(types, t)
			}
		})
		if len(types) > 0 {
			return false
		}
		return true
	})
	if len(types) > 0 {
		types = uniqueStrings(types)
		if len(types) > 2 {
			types = types[:2]
		}
		return types
	}

	// Fallback: <th>属性</th>
	doc.Find("table.roundy tr").EachWithBreak(func(_ int, tr *goquery.Selection) bool {
		th := ToSimplified(CleanInlineText(tr.Find("th").First().Text()))
		if th == "" || !strings.Contains(th, "属性") {
			return true
		}
		td := tr.Find("td").First()
		td.Find("a, span").Each(func(_ int, el *goquery.Selection) {
			if t := NormalizeTypeName(el.Text()); t != "" {
				types = append(types, t)
			}
		})
		if len(types) > 0 {
			return false
		}
		return true
	})
	types = uniqueStrings(types)
	if len(types) > 2 {
		types = types[:2]
	}
	return types
}

func extractInfoboxMeta(doc *goquery.Document, payload *PokemonPayload) {
	// Extract category, height, weight from infobox cells (both th/td and a[title=...])
	doc.Find("table.roundy tr, table.fulltable tr").Each(func(_ int, tr *goquery.Selection) {
		th := ToSimplified(CleanInlineText(tr.Find("th").First().Text()))
		td := tr.Find("td").First()
		if th != "" && td.Length() > 0 {
			tdText := ToSimplified(CleanInlineText(td.Text()))
			switch {
			case strings.Contains(th, "分类"):
				if payload.Category == "" && tdText != "" {
					payload.Category = tdText
				}
			case strings.Contains(th, "身高"):
				if payload.HeightM == nil {
					if m := reHeightM.FindStringSubmatch(tdText); len(m) == 2 {
						payload.HeightM = ParseNullableFloat(m[1])
					}
				}
			case strings.Contains(th, "体重"):
				if payload.WeightKg == nil {
					if m := reWeightKg.FindStringSubmatch(tdText); len(m) == 2 {
						payload.WeightKg = ParseNullableFloat(m[1])
					}
				}
			}
		}
	})

	// Also support 52Poké's <td><a title="分类"> / <a title="身高"> / <a title="体重"> layout
	if payload.Category == "" {
		doc.Find(`a[title="分类"]`).First().Closest("td").Find("table td").EachWithBreak(func(_ int, td *goquery.Selection) bool {
			txt := ToSimplified(CleanInlineText(td.Text()))
			if txt != "" && strings.Contains(txt, "宝可梦") {
				payload.Category = txt
				return false
			}
			return true
		})
	}
	if payload.HeightM == nil {
		txt := ToSimplified(CleanInlineText(doc.Find(`a[title="身高"]`).First().Closest("td").Text()))
		if m := reHeightM.FindStringSubmatch(txt); len(m) == 2 {
			payload.HeightM = ParseNullableFloat(m[1])
		}
	}
	if payload.WeightKg == nil {
		txt := ToSimplified(CleanInlineText(doc.Find(`a[title="体重"]`).First().Closest("td").Text()))
		if m := reWeightKg.FindStringSubmatch(txt); len(m) == 2 {
			payload.WeightKg = ParseNullableFloat(m[1])
		}
	}
}

func parseLabeledStats(txt string) *StatBlock {
	hpM := reStatHP.FindStringSubmatch(txt)
	atkM := reStatAtk.FindStringSubmatch(txt)
	defM := reStatDef.FindStringSubmatch(txt)
	spaM := reStatSpA.FindStringSubmatch(txt)
	spdM := reStatSpD.FindStringSubmatch(txt)
	speM := reStatSpe.FindStringSubmatch(txt)
	if len(hpM) < 2 || len(atkM) < 2 || len(defM) < 2 || len(spaM) < 2 || len(spdM) < 2 || len(speM) < 2 {
		return nil
	}
	hp, _ := strconv.Atoi(hpM[1])
	atk, _ := strconv.Atoi(atkM[1])
	def, _ := strconv.Atoi(defM[1])
	spa, _ := strconv.Atoi(spaM[1])
	spd, _ := strconv.Atoi(spdM[1])
	spe, _ := strconv.Atoi(speM[1])
	if hp+atk+def+spa+spd+spe < 175 {
		return nil
	}
	return &StatBlock{HP: hp, Atk: atk, Def: def, SpA: spa, SpD: spd, Spe: spe}
}

func extractDefaultBaseStats(doc *goquery.Document) *StatBlock {
	// Find all plausible stat blocks across the document and choose the lowest-total >= 175 (base form)
	fullText := ToSimplified(CleanInlineText(doc.Text()))
	matches := reFullStatBlock.FindAllStringSubmatch(fullText, -1)
	var best *StatBlock
	bestTotal := 1<<31 - 1
	for _, m := range matches {
		if len(m) < 7 {
			continue
		}
		hp, _ := strconv.Atoi(m[1])
		atk, _ := strconv.Atoi(m[2])
		def, _ := strconv.Atoi(m[3])
		spa, _ := strconv.Atoi(m[4])
		spd, _ := strconv.Atoi(m[5])
		spe, _ := strconv.Atoi(m[6])
		total := hp + atk + def + spa + spd + spe
		if total >= 175 && total < bestTotal {
			bestTotal = total
			best = &StatBlock{HP: hp, Atk: atk, Def: def, SpA: spa, SpD: spd, Spe: spe}
		}
	}
	return best
}

func uniqueStrings(vals []string) []string {
	seen := make(map[string]bool, len(vals))
	var out []string
	for _, v := range vals {
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

func minMapKey[V any](m map[int]V) int {
	first := true
	minK := 0
	for k := range m {
		if first || k < minK {
			minK = k
			first = false
		}
	}
	return minK
}

func sortedMapKeys[V any](m map[int]V) []int {
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	return keys
}
