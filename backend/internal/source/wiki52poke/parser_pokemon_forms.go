package wiki52poke

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

type toggleFormHeader struct {
	NameZh        string
	PrimaryType   string
	SecondaryType string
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

type statGenKey struct {
	generation      int
	gameVersionCode string
}

// extractStatFormTabs parses span.toggle-pbase labels and effective generation markers.
func extractStatFormTabs(doc *goquery.Document) (map[int]string, map[int]statGenKey) {
	statFormNames := make(map[int]string)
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
				if strings.HasSuffix(genTag, "前") {
					// Pre-change baseline (e.g. "第六世代前" / "第六世代之前" / "第六世代以前") maps to generation = 0.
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
	return statFormNames, statGenInfo
}

// extractStatBlocks parses per-tab base stat blocks from div.toggle-cbase containers.
func extractStatBlocks(doc *goquery.Document) map[int]StatBlock {
	statBlocks := make(map[int]StatBlock)
	doc.Find("div.toggle-cbase").Each(func(_ int, div *goquery.Selection) {
		clsAttr, _ := div.Attr("class")
		idx := -1
		for _, c := range strings.Fields(clsAttr) {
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
	return statBlocks
}

func buildBaseStatVariants(
	baseNameZh, defaultAlias string,
	statFormNames map[int]string,
	statGenInfo map[int]statGenKey,
	statBlocks map[int]StatBlock,
) ([]StatVariant, map[int]bool) {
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
	return baseStatVariants, usedStatIdx
}

// matchFormStatVariants selects highest-specificity stat tabs for one non-default form.
// Matched tabs are intentionally not marked consumed because cosmetic Mega variants
// (e.g. Mega Tatsugiri Curly/Droopy/Stretchy, Mega Magearna Original Color) share one tab.
func matchFormStatVariants(
	formName string,
	statFormNames map[int]string,
	statGenInfo map[int]statGenKey,
	statBlocks map[int]StatBlock,
	usedStatIdx map[int]bool,
) []StatVariant {
	type scoredStatMatch struct {
		statIdx int
		score   int
	}
	bestScore := 0
	var matches []scoredStatMatch
	for _, statIdx := range sortedMapKeys(statFormNames) {
		if usedStatIdx[statIdx] {
			continue
		}
		if _, hasStats := statBlocks[statIdx]; !hasStats {
			continue
		}
		score := scoreFormStatTabMatch(formName, statFormNames[statIdx])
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
	if len(statVariants) > 1 {
		statVariants = dedupeStatVariants(statVariants)
	}
	return statVariants
}

func extractFormsFromHTML(doc *goquery.Document, baseNameZh string) ([]FormPayload, []StatVariant) {
	formMap := extractToggleFormHeaders(doc)
	statFormNames, statGenInfo := extractStatFormTabs(doc)
	statBlocks := extractStatBlocks(doc)
	formAbilities := extractToggleFormAbilities(doc)
	formMeta := extractToggleFormMeta(doc)
	defaultAlias := detectDefaultFormAlias(formMap, baseNameZh)
	baseStatVariants, usedStatIdx := buildBaseStatVariants(baseNameZh, defaultAlias, statFormNames, statGenInfo, statBlocks)

	var forms []FormPayload
	for _, idx := range sortedMapKeys(formMap) {
		fm := formMap[idx]
		name := fm.NameZh
		if name == baseNameZh || (defaultAlias != "" && name == defaultAlias) || isNonBattleFormName(name) {
			continue
		}

		statVariants := matchFormStatVariants(name, statFormNames, statGenInfo, statBlocks, usedStatIdx)
		fa := formAbilities[idx]
		fMeta := formMeta[idx]
		ft := DeriveFormType("", "", name, false)
		fc := DeriveFormCategory(ft, name)
		fp := FormPayload{
			NameZh:                name,
			FormType:              ft,
			FormCategory:          fc,
			IsDefault:             false,
			Category:              fMeta.Category,
			HeightM:               fMeta.HeightM,
			WeightKg:              fMeta.WeightKg,
			WeightExplicitUnknown: fMeta.WeightExplicitUnknown,
			IntroducedGeneration:  inferFormIntroducedGeneration(nil, fc, ft, fMeta.HasZAOrGen9Hint),
			PrimaryType:           fm.PrimaryType,
			SecondaryType:         fm.SecondaryType,
			Abilities:             fa.Abilities,
			HiddenAbility:         fa.HiddenAbility,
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
