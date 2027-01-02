package wiki52poke

import (
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

type toggleFormMeta struct {
	Category              string
	HeightM               *float64
	WeightKg              *float64
	WeightExplicitUnknown bool
	HasZAOrGen9Hint       bool
}

// extractMetaFromSelection extracts category, height_m, and weight_kg from either
// <th>label</th><td>value</td> rows or 52Poké's <td><a title="身高/体重/分类"> nested layout.
func extractMetaFromSelection(root *goquery.Selection) toggleFormMeta {
	var meta toggleFormMeta
	if root == nil || root.Length() == 0 {
		return meta
	}

	root.Find("table.roundy tr, table.fulltable tr").Each(func(_ int, tr *goquery.Selection) {
		th := ToSimplified(CleanInlineText(tr.Find("th").First().Text()))
		td := tr.Find("td").First()
		if th == "" || td.Length() == 0 {
			return
		}
		tdText := ToSimplified(CleanInlineText(td.Text()))
		switch {
		case strings.Contains(th, "分类"):
			if meta.Category == "" && tdText != "" {
				meta.Category = tdText
			}
		case strings.Contains(th, "身高"):
			if meta.HeightM == nil {
				if m := reHeightM.FindStringSubmatch(tdText); len(m) == 2 {
					meta.HeightM = ParseNullableFloat(m[1])
				}
			}
		case strings.Contains(th, "体重"):
			if meta.WeightKg == nil {
				if m := reWeightKg.FindStringSubmatch(tdText); len(m) == 2 {
					meta.WeightKg = ParseNullableFloat(m[1])
				} else if looksLikeUnknownWeight(tdText) {
					meta.WeightExplicitUnknown = true
				}
			}
		}
	})

	// 52Poké standard infobox layout: <td><a title="分类/身高/体重"> ... <table><td>value</td></table></td>
	if meta.Category == "" {
		root.Find(`a[title="分类"]`).First().Closest("td").Find("table td").EachWithBreak(func(_ int, td *goquery.Selection) bool {
			txt := ToSimplified(CleanInlineText(td.Text()))
			if txt != "" && strings.Contains(txt, "宝可梦") {
				meta.Category = txt
				return false
			}
			return true
		})
	}
	if meta.HeightM == nil {
		txt := ToSimplified(CleanInlineText(root.Find(`a[title="身高"]`).First().Closest("td").Text()))
		if m := reHeightM.FindStringSubmatch(txt); len(m) == 2 {
			meta.HeightM = ParseNullableFloat(m[1])
		}
	}
	if meta.WeightKg == nil {
		txt := ToSimplified(CleanInlineText(root.Find(`a[title="体重"]`).First().Closest("td").Text()))
		if m := reWeightKg.FindStringSubmatch(txt); len(m) == 2 {
			meta.WeightKg = ParseNullableFloat(m[1])
		} else if looksLikeUnknownWeight(txt) {
			meta.WeightExplicitUnknown = true
		}
	}

	return meta
}

func looksLikeUnknownWeight(txt string) bool {
	if txt == "" {
		return false
	}
	return strings.Contains(txt, "?") || strings.Contains(txt, "？") || strings.Contains(txt, "未知")
}

// extractToggleFormMeta extracts per-form category, height, weight, and Gen 9/Z-A cues
// from 52Poké's ._toggle.formN infobox containers.
func extractToggleFormMeta(doc *goquery.Document) map[int]toggleFormMeta {
	result := make(map[int]toggleFormMeta)
	doc.Find("._toggle").Each(func(_ int, container *goquery.Selection) {
		clsAttr, _ := container.Attr("class")
		formIdx := -1
		for _, c := range strings.Fields(clsAttr) {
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
		meta := extractMetaFromSelection(container)
		containerTxt := ToSimplified(CleanInlineText(container.Text()))
		if strings.Contains(containerTxt, "Z-A") || strings.Contains(containerTxt, "第九世代") {
			meta.HasZAOrGen9Hint = true
		}
		if prev, exists := result[formIdx]; exists {
			if prev.Category == "" {
				prev.Category = meta.Category
			}
			if prev.HeightM == nil {
				prev.HeightM = meta.HeightM
			}
			if prev.WeightKg == nil {
				prev.WeightKg = meta.WeightKg
			}
			prev.WeightExplicitUnknown = prev.WeightExplicitUnknown || meta.WeightExplicitUnknown
			prev.HasZAOrGen9Hint = prev.HasZAOrGen9Hint || meta.HasZAOrGen9Hint
			result[formIdx] = prev
		} else {
			result[formIdx] = meta
		}
	})
	return result
}

func inferFormIntroducedGeneration(speciesGen *int, formCategory, formType string, hasZAOrGen9Hint bool) *int {
	baseGen := 0
	if speciesGen != nil && *speciesGen > 0 {
		baseGen = *speciesGen
	}
	derived := 0
	switch formCategory {
	case "primal":
		derived = 6
	case "regional-alola":
		derived = 7
	case "regional-galar", "regional-hisui", "gigantamax":
		derived = 8
	case "regional-paldea", "terastal":
		derived = 9
	case "mega":
		if formType == "mega-z" || hasZAOrGen9Hint {
			derived = 9
		} else {
			derived = 6
		}
	default:
		derived = baseGen
	}
	if baseGen > derived {
		derived = baseGen
	}
	if derived <= 0 {
		return nil
	}
	return &derived
}
