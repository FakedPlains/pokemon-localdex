package crawler

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// UsagePokemonEntry represents a ranked Pokemon entry from pokechamdb.com.
type UsagePokemonEntry struct {
	Slug   string
	Rank   int
	NameZh string
	NameEn string
	NameJa string
}

// UsageNamedEntry represents a ranked move/item/ability/nature entry.
type UsageNamedEntry struct {
	NameZh     string
	Rank       int
	Percentage float64
}

// UsagePartnerEntry represents a teammate ranking entry.
type UsagePartnerEntry struct {
	Slug   string
	NameZh string
	Rank   int
}

// UsageEvSpreadEntry represents an EV/SP distribution row.
type UsageEvSpreadEntry struct {
	Rank       int
	Percentage float64
	HP         int
	Atk        int
	Def        int
	SpAtk      int
	SpDef      int
	Speed      int
}

// UsagePokemonDetail holds all parsed usage panels for one Pokemon.
type UsagePokemonDetail struct {
	Slug      string
	NameZh    string
	Moves     []UsageNamedEntry
	Items     []UsageNamedEntry
	Abilities []UsageNamedEntry
	Natures   []UsageNamedEntry
	Partners  []UsagePartnerEntry
	EvSpreads []UsageEvSpreadEntry
}

// ParseUsageList parses pokechamdb ranking snapshot JSON (or legacy RSC HTML fallback).
func ParseUsageList(raw string) []UsagePokemonEntry {
	entries, _ := ParseUsageListWithMeta(raw)
	return entries
}

// ParseUsageListWithMeta parses pokechamdb ranking snapshot JSON (or legacy RSC HTML fallback)
// and returns both the ranked Pokemon entries and the upstream snapshot updatedAt timestamp (if present).
func ParseUsageListWithMeta(raw string) ([]UsagePokemonEntry, string) {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "{") {
		var snapshot struct {
			UpdatedAt    string `json:"updatedAt"`
			UpdatedAtSnk string `json:"updated_at"`
			Entries      []struct {
				Rank        int    `json:"rank"`
				PokemonJa   string `json:"pokemonJa"`
				PokemonSlug string `json:"pokemonSlug"`
			} `json:"entries"`
		}
		if err := json.Unmarshal([]byte(trimmed), &snapshot); err == nil && len(snapshot.Entries) > 0 {
			updatedAt := strings.TrimSpace(snapshot.UpdatedAt)
			if updatedAt == "" {
				updatedAt = strings.TrimSpace(snapshot.UpdatedAtSnk)
			}
			seen := make(map[string]bool)
			out := make([]UsagePokemonEntry, 0, len(snapshot.Entries))
			for _, item := range snapshot.Entries {
				slug := strings.TrimSpace(item.PokemonSlug)
				if slug == "" || seen[slug] {
					continue
				}
				seen[slug] = true
				out = append(out, UsagePokemonEntry{
					Slug:   slug,
					Rank:   item.Rank,
					NameEn: slug,
					NameJa: strings.TrimSpace(item.PokemonJa),
				})
			}
			return out, updatedAt
		}
	}
	return parseUsageListRSC(raw), ""
}

// ParseUsageDetail parses pokechamdb Pokemon detail snapshot JSON (or legacy RSC HTML fallback).
func ParseUsageDetail(raw, slug, season, fmtName string, jaToSlug map[string]string) UsagePokemonDetail {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "{") {
		var snapshot struct {
			Slug     string `json:"slug"`
			Variants map[string]struct {
				Moves     []rawUsageNamed   `json:"moves"`
				Items     []rawUsageNamed   `json:"items"`
				Abilities []rawUsageNamed   `json:"abilities"`
				Natures   []rawUsageNamed   `json:"natures"`
				Partners  []rawUsagePartner `json:"partners"`
				EVs       []rawUsageEV      `json:"evs"`
			} `json:"variants"`
		}
		if err := json.Unmarshal([]byte(trimmed), &snapshot); err == nil && snapshot.Variants != nil {
			key := season + ":" + fmtName
			v, ok := snapshot.Variants[key]
			if !ok {
				return UsagePokemonDetail{Slug: slug}
			}
			detail := UsagePokemonDetail{
				Slug:      slug,
				Moves:     convertRawNamed(v.Moves),
				Items:     convertRawNamed(v.Items),
				Abilities: convertRawNamed(v.Abilities),
				Natures:   convertRawNamed(v.Natures),
			}
			for _, p := range v.Partners {
				nameJa := strings.TrimSpace(p.Name)
				if nameJa == "" {
					continue
				}
				pSlug := nameJa
				if jaToSlug != nil && jaToSlug[nameJa] != "" {
					pSlug = jaToSlug[nameJa]
				}
				detail.Partners = append(detail.Partners, UsagePartnerEntry{
					Slug:   pSlug,
					NameZh: nameJa,
					Rank:   p.Rank,
				})
			}
			for _, ev := range v.EVs {
				spa := ev.SpAtk
				if spa == 0 && ev.SpA != 0 {
					spa = ev.SpA
				}
				spd := ev.SpDef
				if spd == 0 && ev.SpD != 0 {
					spd = ev.SpD
				}
				spe := ev.Speed
				if spe == 0 && ev.Spe != 0 {
					spe = ev.Spe
				}
				detail.EvSpreads = append(detail.EvSpreads, UsageEvSpreadEntry{
					Rank:       ev.Rank,
					Percentage: ev.Percentage,
					HP:         ev.HP,
					Atk:        ev.Atk,
					Def:        ev.Def,
					SpAtk:      spa,
					SpDef:      spd,
					Speed:      spe,
				})
			}
			return detail
		}
	}
	return parseUsageDetailRSC(raw, slug)
}

type rawUsageNamed struct {
	Rank       int     `json:"rank"`
	Percentage float64 `json:"percentage"`
	Name       string  `json:"name"`
}

type rawUsagePartner struct {
	Rank int    `json:"rank"`
	Name string `json:"name"`
}

type rawUsageEV struct {
	Rank       int     `json:"rank"`
	Percentage float64 `json:"percentage"`
	HP         int     `json:"hp"`
	Atk        int     `json:"atk"`
	Def        int     `json:"def"`
	SpAtk      int     `json:"spAtk"`
	SpA        int     `json:"spa"`
	SpDef      int     `json:"spDef"`
	SpD        int     `json:"spd"`
	Speed      int     `json:"speed"`
	Spe        int     `json:"spe"`
}

func convertRawNamed(items []rawUsageNamed) []UsageNamedEntry {
	out := make([]UsageNamedEntry, 0, len(items))
	for _, item := range items {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			continue
		}
		out = append(out, UsageNamedEntry{
			NameZh:     name,
			Rank:       item.Rank,
			Percentage: item.Percentage,
		})
	}
	return out
}

// --- Legacy RSC HTML fallback ---

var (
	reNextFPush   = regexp.MustCompile(`(?s)self\.__next_f\.push\(\[1,\s*"((?:[^"\\]|\\.)*)"\s*\]\)`)
	reRSCEntry    = regexp.MustCompile(`\{"rank":(\d+),"pokemonJa":"[^"]*","pokemonSlug":"([^"]+)","teraIcons":"[^"]*","pokemonDisplay":"([^"]*)","pokemonEn":"([^"]*)"\}`)
	reCtrlChars   = regexp.MustCompile(`[\x00-\x1f\x7f]`)
	reTRStart     = regexp.MustCompile(`\["\$","tr","(\d+)"`)
	reTDChildVal  = regexp.MustCompile(`"children":(\d+|(?:\["[\d.]+","%"\]))\}`)
	reFloatSimple = regexp.MustCompile(`[\d.]+`)
)

func extractRSCText(html string) string {
	matches := reNextFPush.FindAllStringSubmatch(html, -1)
	if len(matches) == 0 {
		return ""
	}
	var parts []string
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		// Unquote JS string literal using Go JSON string unmarshaler
		var decoded string
		if err := json.Unmarshal([]byte(`"`+m[1]+`"`), &decoded); err == nil {
			parts = append(parts, decoded)
		} else {
			parts = append(parts, m[1])
		}
	}
	return strings.ReplaceAll(strings.Join(parts, "\n"), "\n", "")
}

func parseUsageListRSC(html string) []UsagePokemonEntry {
	rsc := extractRSCText(html)
	if rsc == "" {
		return nil
	}
	matches := reRSCEntry.FindAllStringSubmatch(rsc, -1)
	seen := make(map[string]bool)
	out := make([]UsagePokemonEntry, 0, len(matches))
	for _, m := range matches {
		rank, _ := strconv.Atoi(m[1])
		slug := m[2]
		if slug == "" || seen[slug] {
			continue
		}
		seen[slug] = true
		out = append(out, UsagePokemonEntry{
			Slug:   slug,
			Rank:   rank,
			NameZh: m[3],
			NameEn: m[4],
		})
	}
	return out
}

func parseUsageDetailRSC(html, slug string) UsagePokemonDetail {
	rsc := extractRSCText(html)
	if rsc == "" {
		return UsagePokemonDetail{Slug: slug}
	}
	detail := UsagePokemonDetail{
		Slug:      slug,
		Moves:     parseRSCPanelNamed(rsc, "MOVES"),
		Items:     parseRSCPanelNamed(rsc, "ITEMS"),
		Abilities: parseRSCPanelNamed(rsc, "ABILITY"),
		Natures:   parseRSCPanelNamed(rsc, "NATURE"),
		Partners:  parseRSCPanelPartners(rsc, "PARTNER"),
		EvSpreads: parseRSCEVSpreads(rsc),
	}
	return detail
}

type rscPanel struct {
	Entries      []rawUsageNamed   `json:"entries"`
	DisplayNames map[string]string `json:"displayNames"`
}

func findRSCPanel(rsc, iconLabel string) *rscPanel {
	marker := `"iconLabel":"` + iconLabel + `"`
	idx := strings.Index(rsc, marker)
	if idx < 0 {
		return nil
	}
	searchStart := idx - 200
	if searchStart < 0 {
		searchStart = 0
	}
	objStart := strings.LastIndex(rsc[searchStart:idx], `{"title":`)
	if objStart >= 0 {
		objStart += searchStart
	} else {
		objStart = strings.LastIndex(rsc[searchStart:idx], `{`)
		if objStart < 0 {
			return nil
		}
		objStart += searchStart
	}

	depth := 0
	inStr := false
	escaped := false
	for i := objStart; i < len(rsc); i++ {
		ch := rsc[i]
		if inStr {
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inStr = false
			}
			continue
		}
		switch ch {
		case '"':
			inStr = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				raw := reCtrlChars.ReplaceAllString(rsc[objStart:i+1], "")
				var panel rscPanel
				if err := json.Unmarshal([]byte(raw), &panel); err != nil {
					return nil
				}
				return &panel
			}
		}
	}
	return nil
}

func parseRSCPanelNamed(rsc, iconLabel string) []UsageNamedEntry {
	panel := findRSCPanel(rsc, iconLabel)
	if panel == nil {
		return nil
	}
	out := make([]UsageNamedEntry, 0, len(panel.Entries))
	for _, e := range panel.Entries {
		nameZh := panel.DisplayNames[e.Name]
		if nameZh == "" {
			nameZh = e.Name
		}
		if nameZh != "" {
			out = append(out, UsageNamedEntry{
				NameZh:     nameZh,
				Rank:       e.Rank,
				Percentage: e.Percentage,
			})
		}
	}
	return out
}

func parseRSCPanelPartners(rsc, iconLabel string) []UsagePartnerEntry {
	panel := findRSCPanel(rsc, iconLabel)
	if panel == nil {
		return nil
	}
	out := make([]UsagePartnerEntry, 0, len(panel.Entries))
	for _, e := range panel.Entries {
		nameZh := panel.DisplayNames[e.Name]
		slug := nameZh
		if slug == "" {
			slug = e.Name
		}
		if slug != "" {
			out = append(out, UsagePartnerEntry{
				Slug:   slug,
				NameZh: nameZh,
				Rank:   e.Rank,
			})
		}
	}
	return out
}

func parseRSCEVSpreads(rsc string) []UsageEvSpreadEntry {
	evIdx := strings.Index(rsc, `"能力点"`)
	if evIdx < 0 {
		return nil
	}
	tbodyIdx := strings.Index(rsc[evIdx:], `"tbody"`)
	if tbodyIdx < 0 {
		return nil
	}
	start := evIdx + tbodyIdx
	end := start + 15000
	if end > len(rsc) {
		end = len(rsc)
	}
	section := rsc[start:end]

	locs := reTRStart.FindAllStringSubmatchIndex(section, -1)
	if len(locs) == 0 {
		return nil
	}
	var out []UsageEvSpreadEntry
	for i, loc := range locs {
		trEnd := len(section)
		if i+1 < len(locs) {
			trEnd = locs[i+1][0]
		}
		trText := section[loc[0]:trEnd]
		rank, _ := strconv.Atoi(section[loc[2]:loc[3]])
		vals := reTDChildVal.FindAllStringSubmatch(trText, -1)
		if len(vals) < 8 {
			continue
		}
		hp, _ := strconv.Atoi(vals[1][1])
		atk, _ := strconv.Atoi(vals[2][1])
		def, _ := strconv.Atoi(vals[3][1])
		spa, _ := strconv.Atoi(vals[4][1])
		spd, _ := strconv.Atoi(vals[5][1])
		spe, _ := strconv.Atoi(vals[6][1])
		pctStr := reFloatSimple.FindString(vals[7][1])
		pct, _ := strconv.ParseFloat(pctStr, 64)
		out = append(out, UsageEvSpreadEntry{
			Rank:       rank,
			Percentage: pct,
			HP:         hp,
			Atk:        atk,
			Def:        def,
			SpAtk:      spa,
			SpDef:      spd,
			Speed:      spe,
		})
	}
	return out
}
