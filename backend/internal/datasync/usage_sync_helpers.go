package datasync

import (
	"fmt"
	"sort"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/source/pokechamdb"
	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
)

// UsageUnmatchedSummary collects deduplicated, sorted external names/slugs that could
// not be resolved to master table IDs and were skipped during sync.
type UsageUnmatchedSummary struct {
	Pokemon   []string `json:"pokemon,omitempty"`
	Partners  []string `json:"partners,omitempty"`
	Moves     []string `json:"moves,omitempty"`
	Items     []string `json:"items,omitempty"`
	Abilities []string `json:"abilities,omitempty"`
	Natures   []string `json:"natures,omitempty"`
}

func (u *UsageUnmatchedSummary) Total() int {
	if u == nil {
		return 0
	}
	return len(u.Pokemon) + len(u.Partners) + len(u.Moves) + len(u.Items) + len(u.Abilities) + len(u.Natures)
}

type usageUnmatchedCollector struct {
	pokemon   map[string]struct{}
	partners  map[string]struct{}
	moves     map[string]struct{}
	items     map[string]struct{}
	abilities map[string]struct{}
	natures   map[string]struct{}
}

func newUsageUnmatchedCollector() *usageUnmatchedCollector {
	return &usageUnmatchedCollector{
		pokemon:   make(map[string]struct{}),
		partners:  make(map[string]struct{}),
		moves:     make(map[string]struct{}),
		items:     make(map[string]struct{}),
		abilities: make(map[string]struct{}),
		natures:   make(map[string]struct{}),
	}
}

func (c *usageUnmatchedCollector) addPokemon(label string) {
	if label = strings.TrimSpace(label); label != "" {
		c.pokemon[label] = struct{}{}
	}
}

func (c *usageUnmatchedCollector) addPartner(label string) {
	if label = strings.TrimSpace(label); label != "" {
		c.partners[label] = struct{}{}
	}
}

func (c *usageUnmatchedCollector) addMove(label string) {
	if label = strings.TrimSpace(label); label != "" {
		c.moves[label] = struct{}{}
	}
}

func (c *usageUnmatchedCollector) addItem(label string) {
	if label = strings.TrimSpace(label); label != "" {
		c.items[label] = struct{}{}
	}
}

func (c *usageUnmatchedCollector) addAbility(label string) {
	if label = strings.TrimSpace(label); label != "" {
		c.abilities[label] = struct{}{}
	}
}

func (c *usageUnmatchedCollector) addNature(label string) {
	if label = strings.TrimSpace(label); label != "" {
		c.natures[label] = struct{}{}
	}
}

func (c *usageUnmatchedCollector) merge(other *usageUnmatchedCollector) {
	if other == nil {
		return
	}
	for k := range other.pokemon {
		c.pokemon[k] = struct{}{}
	}
	for k := range other.partners {
		c.partners[k] = struct{}{}
	}
	for k := range other.moves {
		c.moves[k] = struct{}{}
	}
	for k := range other.items {
		c.items[k] = struct{}{}
	}
	for k := range other.abilities {
		c.abilities[k] = struct{}{}
	}
	for k := range other.natures {
		c.natures[k] = struct{}{}
	}
}

func sortedMapKeys(m map[string]struct{}) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (c *usageUnmatchedCollector) snapshot() *UsageUnmatchedSummary {
	if c == nil {
		return nil
	}
	sum := &UsageUnmatchedSummary{
		Pokemon:   sortedMapKeys(c.pokemon),
		Partners:  sortedMapKeys(c.partners),
		Moves:     sortedMapKeys(c.moves),
		Items:     sortedMapKeys(c.items),
		Abilities: sortedMapKeys(c.abilities),
		Natures:   sortedMapKeys(c.natures),
	}
	if sum.Total() == 0 {
		return nil
	}
	return sum
}

func formatUnmatchedPokemonLabel(slug, nameZh string) string {
	slug = strings.TrimSpace(slug)
	nameZh = strings.TrimSpace(nameZh)
	if slug != "" && nameZh != "" && slug != nameZh {
		return fmt.Sprintf("%s (%s)", slug, nameZh)
	}
	if slug != "" {
		return slug
	}
	return nameZh
}

func formatUsageUnmatchedLog(u *UsageUnmatchedSummary) string {
	if u == nil || u.Total() == 0 {
		return ""
	}
	parts := make([]string, 0, 6)
	if len(u.Pokemon) > 0 {
		parts = append(parts, fmt.Sprintf("pokemon(%d)=%v", len(u.Pokemon), u.Pokemon))
	}
	if len(u.Partners) > 0 {
		parts = append(parts, fmt.Sprintf("partners(%d)=%v", len(u.Partners), u.Partners))
	}
	if len(u.Moves) > 0 {
		parts = append(parts, fmt.Sprintf("moves(%d)=%v", len(u.Moves), u.Moves))
	}
	if len(u.Items) > 0 {
		parts = append(parts, fmt.Sprintf("items(%d)=%v", len(u.Items), u.Items))
	}
	if len(u.Abilities) > 0 {
		parts = append(parts, fmt.Sprintf("abilities(%d)=%v", len(u.Abilities), u.Abilities))
	}
	if len(u.Natures) > 0 {
		parts = append(parts, fmt.Sprintf("natures(%d)=%v", len(u.Natures), u.Natures))
	}
	return strings.Join(parts, "; ")
}

// ParseUsageFormats normalizes a comma-separated format string into deduplicated canonical formats.
func ParseUsageFormats(raw string) []string {
	formats, _ := ValidateUsageFormats(raw)
	return formats
}

// ValidateUsageFormats parses and strictly validates a comma-separated format list.
// Unlike ParseUsageFormats, any unknown token returns an error.
func ValidateUsageFormats(raw string) ([]string, error) {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "" || raw == "all" {
		return []string{"single", "double"}, nil
	}
	seen := make(map[string]bool)
	var out []string
	for _, part := range strings.Split(raw, ",") {
		f := strings.TrimSpace(part)
		if f == "" {
			continue
		}
		switch f {
		case "all":
			for _, x := range []string{"single", "double"} {
				if !seen[x] {
					seen[x] = true
					out = append(out, x)
				}
			}
		case "single", "double":
			if !seen[f] {
				seen[f] = true
				out = append(out, f)
			}
		default:
			return nil, fmt.Errorf("invalid battle format %q (expected single, double, or all)", f)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("invalid battle format %q (expected single, double, or all)", raw)
	}
	return out, nil
}

// ParseUsageSeasons splits a comma-separated season string into a deduplicated,
// order-preserving list of season tokens. Empty input defaults to ["latest"].
func ParseUsageSeasons(raw string) []string {
	parts := strings.Split(raw, ",")
	seen := make(map[string]bool, len(parts))
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		tok := strings.TrimSpace(part)
		if tok == "" {
			continue
		}
		key := strings.ToLower(tok)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, tok)
	}
	if len(out) == 0 {
		return []string{"latest"}
	}
	return out
}

func resolveUsagePokemonEntry(resolver *usageResolver, entry pokechamdb.UsagePokemonEntry) (*int, *int) {
	pid, fid := resolver.LookupBySlug(entry.Slug)
	if pid != nil && fid == nil {
		fid = resolver.defaultFormID(*pid)
	}
	return pid, fid
}

type resolvedUsageDetail struct {
	moves     []store.ChampionsUsageMoveModel
	items     []store.ChampionsUsageItemModel
	abilities []store.ChampionsUsageAbilityModel
	natures   []store.ChampionsUsageNatureModel
	partners  []store.ChampionsUsagePartnerModel
	evs       []store.ChampionsUsageEvSpreadModel
}

func resolvePokemonDetail(
	resolver *usageResolver,
	usagePokemonID int,
	detail pokechamdb.UsagePokemonDetail,
	unmatched *usageUnmatchedCollector,
) resolvedUsageDetail {
	out := resolvedUsageDetail{
		moves:     make([]store.ChampionsUsageMoveModel, 0, len(detail.Moves)),
		items:     make([]store.ChampionsUsageItemModel, 0, len(detail.Items)),
		abilities: make([]store.ChampionsUsageAbilityModel, 0, len(detail.Abilities)),
		natures:   make([]store.ChampionsUsageNatureModel, 0, len(detail.Natures)),
		partners:  make([]store.ChampionsUsagePartnerModel, 0, len(detail.Partners)),
		evs:       make([]store.ChampionsUsageEvSpreadModel, 0, len(detail.EvSpreads)),
	}

	seenMoves := make(map[int]bool, len(detail.Moves))
	for _, e := range detail.Moves {
		cid, _ := resolver.ResolveCatalogName("moves", e.Name)
		if cid == nil {
			if unmatched != nil {
				unmatched.addMove(e.Name)
			}
			continue
		}
		if seenMoves[*cid] {
			continue
		}
		seenMoves[*cid] = true
		out.moves = append(out.moves, store.ChampionsUsageMoveModel{
			UsagePokemonID: usagePokemonID,
			MoveID:         *cid,
			Rank:           e.Rank,
			Percentage:     e.Percentage,
		})
	}

	seenItems := make(map[int]bool, len(detail.Items))
	for _, e := range detail.Items {
		cid, _ := resolver.ResolveCatalogName("items", e.Name)
		if cid == nil {
			if unmatched != nil {
				unmatched.addItem(e.Name)
			}
			continue
		}
		if seenItems[*cid] {
			continue
		}
		seenItems[*cid] = true
		out.items = append(out.items, store.ChampionsUsageItemModel{
			UsagePokemonID: usagePokemonID,
			ItemID:         *cid,
			Rank:           e.Rank,
			Percentage:     e.Percentage,
		})
	}

	seenAbilities := make(map[int]bool, len(detail.Abilities))
	for _, e := range detail.Abilities {
		cid, _ := resolver.ResolveCatalogName("abilities", e.Name)
		if cid == nil {
			if unmatched != nil {
				unmatched.addAbility(e.Name)
			}
			continue
		}
		if seenAbilities[*cid] {
			continue
		}
		seenAbilities[*cid] = true
		out.abilities = append(out.abilities, store.ChampionsUsageAbilityModel{
			UsagePokemonID: usagePokemonID,
			AbilityID:      *cid,
			Rank:           e.Rank,
			Percentage:     e.Percentage,
		})
	}

	seenNatures := make(map[int]bool, len(detail.Natures))
	for _, e := range detail.Natures {
		nid := utils.ResolveNatureID(e.Name)
		if nid == nil {
			if unmatched != nil {
				unmatched.addNature(e.Name)
			}
			continue
		}
		if seenNatures[*nid] {
			continue
		}
		seenNatures[*nid] = true
		out.natures = append(out.natures, store.ChampionsUsageNatureModel{
			UsagePokemonID: usagePokemonID,
			NatureID:       *nid,
			Rank:           e.Rank,
			Percentage:     e.Percentage,
		})
	}

	seenPartners := make(map[int]bool, len(detail.Partners))
	for _, e := range detail.Partners {
		pid, fid := resolver.LookupPartner(e.Slug, e.NameJa)
		if pid != nil && fid == nil {
			fid = resolver.defaultFormID(*pid)
		}
		if pid == nil || fid == nil {
			if unmatched != nil {
				unmatched.addPartner(formatUnmatchedPokemonLabel(e.Slug, e.NameJa))
			}
			continue
		}
		if seenPartners[*fid] {
			continue
		}
		seenPartners[*fid] = true
		out.partners = append(out.partners, store.ChampionsUsagePartnerModel{
			UsagePokemonID:   usagePokemonID,
			PartnerPokemonID: *pid,
			PartnerFormID:    *fid,
			Rank:             e.Rank,
		})
	}

	for _, e := range detail.EvSpreads {
		out.evs = append(out.evs, store.ChampionsUsageEvSpreadModel{
			UsagePokemonID: usagePokemonID,
			Rank:           e.Rank,
			Percentage:     e.Percentage,
			HP:             e.HP,
			Atk:            e.Atk,
			Def:            e.Def,
			SpA:            e.SpAtk,
			SpD:            e.SpDef,
			Spe:            e.Speed,
		})
	}

	return out
}
