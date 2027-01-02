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
	NameZh                string
	DisplayNameZh         string
	NameEn                string
	FormType              string
	FormCategory          string
	IsDefault             bool
	SortOrder             int
	Category              string
	HeightM               *float64
	WeightKg              *float64
	WeightExplicitUnknown bool
	IntroducedGeneration  *int
	PrimaryType           string
	SecondaryType         string
	Abilities             []string
	HiddenAbility         string
	BaseStats             *StatBlock
	StatVariants          []StatVariant
	Images                map[string]ImageAsset
}

// PokemonPayload is the normalized record parsed from a Pokemon detail page.
type PokemonPayload struct {
	DexNumber            int
	NameZh               string
	NameJa               string
	NameEn               string
	Category             string
	HeightM              *float64
	WeightKg             *float64
	IntroducedGeneration *int
	Generations          []int
	PrimaryType          string
	SecondaryType        string
	Abilities            []string
	HiddenAbility        string
	TypeChanges          []TypeChange
	AbilityChanges       []AbilityChange
	BaseStats            *StatBlock
	Images               map[string]ImageAsset
	Forms                []FormPayload
	Source               *snapshot.RawPage
}

// AbilityChange records a historical normal or hidden ability active before BeforeGeneration.
type AbilityChange struct {
	BeforeGeneration int
	Ability          string
	IsHidden         bool
	ApplyToAllForms  bool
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
	reStatGenMarker    = regexp.MustCompile(`[（(]?(第[一二三四五六七八九十]+世代(?:起|之前|以前|前)?)[）)]?`)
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

// NormalizePokemonDetailPage extracts full Pokemon metadata, types, abilities, stats,
// multi-form toggle entries (with per-form types, abilities, generation stat variants),
// and scored official/shiny/sprite images from a 52Poké Pokemon detail page.
func NormalizePokemonDetailPage(page *snapshot.RawPage, seed PokemonSeed) PokemonPayload {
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
	if payload.IntroducedGeneration == nil && len(payload.Generations) > 0 {
		minG := payload.Generations[0]
		for _, g := range payload.Generations[1:] {
			if g < minG {
				minG = g
			}
		}
		if minG > 0 {
			payload.IntroducedGeneration = &minG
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

	// 3. Default abilities & historical type/ability changes (reuse parsed DOM)
	parsedAb := parsePokemonAbilitiesFromDoc(doc, page.HTML)
	payload.Abilities = parsedAb.Abilities
	payload.HiddenAbility = parsedAb.HiddenAbility
	payload.AbilityChanges = parsedAb.Changes
	payload.TypeChanges = extractTypeChangesFromDoc(doc, seed.NameZh)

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
		NameZh:               seed.NameZh,
		NameEn:               seed.NameEn,
		FormType:             "default",
		FormCategory:         "default",
		IsDefault:            true,
		SortOrder:            0,
		Category:             payload.Category,
		HeightM:              payload.HeightM,
		WeightKg:             payload.WeightKg,
		IntroducedGeneration: payload.IntroducedGeneration,
		PrimaryType:          payload.PrimaryType,
		SecondaryType:        payload.SecondaryType,
		Abilities:            payload.Abilities,
		HiddenAbility:        payload.HiddenAbility,
		BaseStats:            baseStats,
		StatVariants:         baseStatVariants,
	}

	forms := make([]FormPayload, 0, 1+len(extraForms))
	forms = append(forms, defaultForm)
	for i, ef := range extraForms {
		ef.SortOrder = i + 1
		if ef.Category == "" {
			ef.Category = payload.Category
		}
		if ef.HeightM == nil && payload.HeightM != nil {
			h := *payload.HeightM
			ef.HeightM = &h
		}
		// Never inherit default weight when the form explicitly lists unknown weight (e.g. Gigantamax "???.?kg").
		if ef.WeightKg == nil && !ef.WeightExplicitUnknown && ef.FormCategory != "gigantamax" && payload.WeightKg != nil {
			w := *payload.WeightKg
			ef.WeightKg = &w
		}
		if ef.IntroducedGeneration == nil {
			ef.IntroducedGeneration = inferFormIntroducedGeneration(payload.IntroducedGeneration, ef.FormCategory, ef.FormType, false)
		} else if payload.IntroducedGeneration != nil && *ef.IntroducedGeneration < *payload.IntroducedGeneration {
			g := *payload.IntroducedGeneration
			ef.IntroducedGeneration = &g
		}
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

	// 7. Resolve base & per-form images (official, shinyOfficial, sprite, shinySprite) reusing parsed DOM
	baseImgs, formImgs := resolvePokemonImageAssetsFromDoc(doc, seed.DexNumber, seed.NameZh, seed.NameEn, forms)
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
	// Prefer the first toggle form container (default form) when present so alternate-form
	// infobox rows elsewhere on the page cannot shadow the default form's height/weight/category.
	formMap := extractToggleFormHeaders(doc)
	if len(formMap) > 0 {
		formMeta := extractToggleFormMeta(doc)
		if first, ok := formMeta[minMapKey(formMap)]; ok {
			if first.Category != "" {
				payload.Category = first.Category
			}
			if first.HeightM != nil {
				payload.HeightM = first.HeightM
			}
			if first.WeightKg != nil {
				payload.WeightKg = first.WeightKg
			}
		}
	}

	meta := extractMetaFromSelection(doc.Selection)
	if payload.Category == "" {
		payload.Category = meta.Category
	}
	if payload.HeightM == nil {
		payload.HeightM = meta.HeightM
	}
	if payload.WeightKg == nil {
		payload.WeightKg = meta.WeightKg
	}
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
