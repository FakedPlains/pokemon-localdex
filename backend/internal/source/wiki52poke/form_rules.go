package wiki52poke

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"golang.org/x/text/unicode/norm"
)

//go:embed form_name_rules.json
var formNameRulesJSON []byte

type formSuffixRule struct {
	Pattern string `json:"pattern"`
	Suffix  string `json:"suffix"`
	re      *regexp.Regexp
}

type manualFormMapping struct {
	Key    string `json:"key"`
	Base   string `json:"base"`
	Suffix string `json:"suffix"`
}

type postureRule struct {
	Keyword string `json:"keyword"`
	Value   string `json:"value"`
}

type simpleFormTypeRule struct {
	Keywords           []string `json:"keywords"`
	Value              string   `json:"value"`
	ExactMatch         string   `json:"exactMatch"`
	MegaValue          string   `json:"megaValue"`
	GmaxValue          string   `json:"gmaxValue"`
	ConditionalKeyword string   `json:"conditionalKeyword"`
	ConditionalValue   string   `json:"conditionalValue"`
}

type regionRule struct {
	Keyword string `json:"keyword"`
	Value   string `json:"value"`
}

type formTypeKeywordsConfig struct {
	MegaPatterns []string             `json:"megaPatterns"`
	GmaxPatterns []string             `json:"gmaxPatterns"`
	Postures     []postureRule        `json:"postures"`
	Simple       []simpleFormTypeRule `json:"simple"`
	Regions      []regionRule         `json:"regions"`
}

type formNameRules struct {
	BaseNameOverrides           map[string]string            `json:"baseNameOverrides"`
	DefaultSpeciesNameOverrides map[string]string            `json:"defaultSpeciesNameOverrides"`
	FormSuffixRules             []formSuffixRule             `json:"formSuffixRules"`
	SpeciesFormSuffixOverrides  map[string]map[string]string `json:"speciesFormSuffixOverrides"`
	ManualFormMappings          []manualFormMapping          `json:"manualFormMappings"`
	FormTypeKeywords            formTypeKeywordsConfig       `json:"formTypeKeywords"`
}

var (
	rulesOnce   sync.Once
	loadedRules formNameRules

	reCompactClean = regexp.MustCompile(`[\s\-_()（）·•'’.,，、：:/]+`)
	reFormSlug     = regexp.MustCompile(`[^a-z0-9]+`)
)

// getFormRules loads embedded form_name_rules.json once and fails fast on corrupt
// compile-time rules so broken JSON or regex patterns never silently degrade to empty matching.
func getFormRules() *formNameRules {
	rulesOnce.Do(func() {
		if err := json.Unmarshal(formNameRulesJSON, &loadedRules); err != nil {
			panic(fmt.Errorf("wiki52poke: parse embedded form_name_rules.json: %w", err))
		}
		for i := range loadedRules.FormSuffixRules {
			pattern := loadedRules.FormSuffixRules[i].Pattern
			re, err := regexp.Compile(pattern)
			if err != nil {
				panic(fmt.Errorf("wiki52poke: compile formSuffixRules[%d] pattern %q: %w", i, pattern, err))
			}
			loadedRules.FormSuffixRules[i].re = re
		}
	})
	return &loadedRules
}

// NormalizeIdentifier normalizes a form identifier to lowercase trimmed NFKC.
func NormalizeIdentifier(s string) string {
	return strings.ToLower(strings.TrimSpace(norm.NFKC.String(s)))
}

// NormalizeFormMatch strips species name, "的样子", "形态", and punctuation for fuzzy matching.
func NormalizeFormMatch(label, speciesName string) string {
	s := ToSimplified(norm.NFKC.String(label))
	if speciesName != "" {
		s = strings.ReplaceAll(s, ToSimplified(norm.NFKC.String(speciesName)), "")
	}
	s = strings.ReplaceAll(s, "的样子", "")
	s = strings.ReplaceAll(s, "形态", "")
	s = reCompactClean.ReplaceAllString(s, "")
	return strings.ToLower(strings.TrimSpace(s))
}

func containsAnyCI(s string, patterns []string) bool {
	lower := strings.ToLower(s)
	for _, p := range patterns {
		if p != "" && strings.Contains(lower, strings.ToLower(p)) {
			return true
		}
	}
	return false
}

// InferFormTypeFromLabel derives a stable form_type slug (e.g. "mega-x", "alola", "gmax")
// from a Chinese form label using form_name_rules.json.
func InferFormTypeFromLabel(label string) string {
	s := ToSimplified(norm.NFKC.String(strings.TrimSpace(label)))
	if s == "" {
		return ""
	}
	rules := getFormRules()
	kw := rules.FormTypeKeywords
	hasMega := containsAnyCI(s, kw.MegaPatterns)
	hasGmax := containsAnyCI(s, kw.GmaxPatterns)

	for _, rule := range kw.Postures {
		if strings.Contains(s, rule.Keyword) {
			if hasMega {
				return rule.Value + "-mega"
			}
			return rule.Value
		}
	}

	for _, rule := range kw.Simple {
		matched := rule.ExactMatch != "" && s == rule.ExactMatch
		if !matched {
			for _, k := range rule.Keywords {
				if k != "" && strings.Contains(s, ToSimplified(norm.NFKC.String(k))) {
					matched = true
					break
				}
			}
		}
		if matched {
			if rule.ConditionalKeyword != "" && strings.Contains(s, rule.ConditionalKeyword) && rule.ConditionalValue != "" {
				return rule.ConditionalValue
			}
			if hasMega && rule.MegaValue != "" {
				return rule.MegaValue
			}
			if hasGmax && rule.GmaxValue != "" {
				return rule.GmaxValue
			}
			return rule.Value
		}
	}

	if hasMega {
		upper := strings.ToUpper(s)
		switch {
		case strings.HasSuffix(upper, "X") || strings.Contains(upper, "进化X") || strings.Contains(upper, "进化 X") || strings.Contains(upper, "X）") || strings.Contains(upper, "X)"):
			return "mega-x"
		case strings.HasSuffix(upper, "Y") || strings.Contains(upper, "进化Y") || strings.Contains(upper, "进化 Y") || strings.Contains(upper, "Y）") || strings.Contains(upper, "Y)"):
			return "mega-y"
		case strings.HasSuffix(upper, "Z") || strings.Contains(upper, "进化Z") || strings.Contains(upper, "进化 Z") || strings.Contains(upper, "Z）") || strings.Contains(upper, "Z)"):
			return "mega-z"
		default:
			return "mega"
		}
	}

	if hasGmax {
		return "gmax"
	}

	for _, r := range kw.Regions {
		if strings.Contains(s, r.Keyword) {
			if r.Value == "paldea" {
				switch {
				case strings.Contains(s, "斗战"):
					return "paldea-combat"
				case strings.Contains(s, "火炽"):
					return "paldea-blaze"
				case strings.Contains(s, "水澜"):
					return "paldea-aqua"
				}
			}
			return r.Value
		}
	}

	return ""
}

// ResolveFormNameEn resolves the English form name using form_name_rules.json
// while preserving existing non-empty name_en values.
func ResolveFormNameEn(baseNameEn, formLabelZh string, isDefault bool, existingNameEn, formType, formCategory string) string {
	rules := getFormRules()
	base := strings.TrimSpace(baseNameEn)
	if override, ok := rules.BaseNameOverrides[base]; ok && override != "" {
		base = override
	}

	if isDefault {
		if strings.TrimSpace(existingNameEn) != "" {
			return strings.TrimSpace(existingNameEn)
		}
		if defOverride, ok := rules.DefaultSpeciesNameOverrides[base]; ok && defOverride != "" {
			return defOverride
		}
		return base
	}

	if strings.TrimSpace(existingNameEn) != "" {
		return strings.TrimSpace(existingNameEn)
	}
	if base == "" {
		return ""
	}
	label := ToSimplified(norm.NFKC.String(strings.TrimSpace(formLabelZh)))

	// 1. Species-specific overrides
	if speciesMap, ok := rules.SpeciesFormSuffixOverrides[base]; ok {
		for k, suffix := range speciesMap {
			if ToSimplified(norm.NFKC.String(k)) == label {
				if suffix == "" {
					return base
				}
				return base + "-" + suffix
			}
		}
	}

	// 2. Manual form mappings
	for _, m := range rules.ManualFormMappings {
		if m.Base != "" && !strings.EqualFold(m.Base, base) {
			continue
		}
		keyNorm := ToSimplified(norm.NFKC.String(m.Key))
		if label == keyNorm || strings.Contains(label, keyNorm) {
			if m.Suffix == "" {
				return base
			}
			return base + "-" + m.Suffix
		}
	}

	// 3. Regex suffix rules
	for _, rule := range rules.FormSuffixRules {
		if rule.re != nil && rule.re.MatchString(label) {
			if rule.Suffix == "" {
				return base
			}
			return base + "-" + rule.Suffix
		}
	}

	return ""
}

// DeriveFormType computes the canonical form_type stored in pokemon_forms.form_type.
func DeriveFormType(baseNameEn, formNameEn, labelZh string, isDefault bool) string {
	if isDefault {
		return "default"
	}
	if inferred := InferFormTypeFromLabel(labelZh); inferred != "" {
		return inferred
	}
	base := strings.ToLower(strings.TrimSpace(baseNameEn))
	en := strings.ToLower(strings.TrimSpace(formNameEn))
	if en != "" && base != "" && strings.HasPrefix(en, base+"-") {
		suffix := strings.TrimPrefix(en, base+"-")
		suffix = strings.Trim(reFormSlug.ReplaceAllString(suffix, "-"), "-")
		if suffix != "" {
			return suffix
		}
	}
	slug := Slugify(labelZh)
	if slug == "" {
		return "alternate"
	}
	return slug
}

// DeriveFormCategory classifies form_type into one of the standard form_category values.
func DeriveFormCategory(formType, hint string) string {
	ft := strings.ToLower(strings.TrimSpace(formType))
	h := strings.ToLower(strings.TrimSpace(hint))
	switch {
	case ft == "default":
		return "default"
	case strings.HasPrefix(ft, "mega") || strings.HasSuffix(ft, "-mega") || h == "mega":
		return "mega"
	case ft == "gmax" || strings.HasSuffix(ft, "-gmax") || ft == "gigantamax" || h == "gigantamax":
		return "gigantamax"
	case strings.HasPrefix(ft, "alola") || h == "regional-alola":
		return "regional-alola"
	case strings.HasPrefix(ft, "galar") || h == "regional-galar":
		return "regional-galar"
	case strings.HasPrefix(ft, "hisui") || h == "regional-hisui":
		return "regional-hisui"
	case strings.HasPrefix(ft, "paldea") || h == "regional-paldea":
		return "regional-paldea"
	case strings.Contains(ft, "tera") || h == "terastal":
		return "terastal"
	default:
		return "alternate"
	}
}

// CanonicalFormNameZh builds the canonical Chinese form name stored in pokemon_forms.name_zh.
func CanonicalFormNameZh(speciesNameZh, displayNameZh, formType, formCategory string, isDefault bool) string {
	species := strings.TrimSpace(speciesNameZh)
	display := strings.TrimSpace(displayNameZh)
	if isDefault {
		return species
	}
	if display == "" {
		return species
	}
	if strings.Contains(display, species) {
		return display
	}
	if formCategory == "mega" && strings.HasPrefix(display, "超级") {
		return display
	}
	return species + "(" + display + ")"
}

// ChampionsFormCodeToFormType converts a Champions msp form code + Chinese label to form_type.
func ChampionsFormCodeToFormType(formCode, nameZh string) string {
	code := strings.ToUpper(norm.NFKC.String(strings.TrimSpace(formCode)))
	label := ToSimplified(norm.NFKC.String(strings.TrimSpace(nameZh)))

	if strings.Contains(label, "阿罗拉") || code == "A" {
		return "alola"
	}
	if code == "GZ" || ((strings.Contains(label, "伽勒尔") || code == "G") && strings.Contains(label, "达摩模式")) {
		return "galar-zen"
	}
	if strings.Contains(label, "伽勒尔") || code == "G" {
		return "galar"
	}
	if strings.Contains(label, "洗翠") {
		return "hisui"
	}
	if strings.Contains(label, "帕底亚") || code == "P" || code == "PC" || code == "PB" || code == "PA" {
		switch {
		case strings.Contains(label, "斗战种") || code == "PC":
			return "paldea-combat"
		case strings.Contains(label, "火炽种") || code == "PB":
			return "paldea-blaze"
		case strings.Contains(label, "水澜种") || code == "PA":
			return "paldea-aqua"
		default:
			return "paldea"
		}
	}
	switch code {
	case "MX":
		return "mega-x"
	case "MY":
		return "mega-y"
	case "MZ":
		return "mega-z"
	case "M":
		return "mega"
	case "E":
		return "eternal"
	case "MN":
		return "midnight"
	case "D":
		return "dusk"
	case "S":
		return "small"
	case "L":
		return "large"
	case "XL":
		return "super"
	case "F":
		return "f"
	}
	return InferFormTypeFromLabel(label)
}
