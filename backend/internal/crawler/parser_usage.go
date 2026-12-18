package crawler

import (
	"encoding/json"
	"strings"
)

// UsagePokemonEntry represents a ranked Pokemon entry from pokechamdb.com.
type UsagePokemonEntry struct {
	Slug   string
	Rank   int
	NameJa string
}

// UsageNamedEntry represents a ranked move/item/ability/nature entry.
// Name is the upstream name string; pokechamdb sends Japanese.
type UsageNamedEntry struct {
	Name       string
	Rank       int
	Percentage float64
}

// UsagePartnerEntry represents a teammate ranking entry.
type UsagePartnerEntry struct {
	Slug   string
	NameJa string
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
	Moves     []UsageNamedEntry
	Items     []UsageNamedEntry
	Abilities []UsageNamedEntry
	Natures   []UsageNamedEntry
	Partners  []UsagePartnerEntry
	EvSpreads []UsageEvSpreadEntry
}

// ParseUsageList parses a pokechamdb ranking snapshot JSON document.
func ParseUsageList(raw string) []UsagePokemonEntry {
	entries, _ := ParseUsageListWithMeta(raw)
	return entries
}

// ParseUsageListWithMeta parses a pokechamdb ranking snapshot JSON document
// and returns the ranked Pokemon entries plus the upstream updatedAt timestamp.
func ParseUsageListWithMeta(raw string) ([]UsagePokemonEntry, string) {
	trimmed := strings.TrimSpace(raw)
	var snapshot struct {
		UpdatedAt string `json:"updatedAt"`
		Entries   []struct {
			Rank        int    `json:"rank"`
			PokemonJa   string `json:"pokemonJa"`
			PokemonSlug string `json:"pokemonSlug"`
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(trimmed), &snapshot); err != nil || len(snapshot.Entries) == 0 {
		return nil, ""
	}
	updatedAt := strings.TrimSpace(snapshot.UpdatedAt)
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
			NameJa: strings.TrimSpace(item.PokemonJa),
		})
	}
	return out, updatedAt
}

// ParseUsageDetail parses one season/format variant from a pokechamdb Pokemon snapshot JSON document.
func ParseUsageDetail(raw, slug, season, fmtName string, jaToSlug map[string]string) UsagePokemonDetail {
	trimmed := strings.TrimSpace(raw)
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
	if err := json.Unmarshal([]byte(trimmed), &snapshot); err != nil || snapshot.Variants == nil {
		return UsagePokemonDetail{Slug: slug}
	}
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
			NameJa: nameJa,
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
			Name:       name,
			Rank:       item.Rank,
			Percentage: item.Percentage,
		})
	}
	return out
}
