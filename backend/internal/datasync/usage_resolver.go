package datasync

import (
	"context"
	"regexp"
	"sort"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/source/wiki52poke"
	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
	"golang.org/x/text/unicode/norm"
)

// UsageNameZhAliases maps pokechamdb Chinese species names that differ from 52Poké standard names.
var UsageNameZhAliases = map[string]string{
	"仆斩将军": "仆刀将军",
	"谜拟Ｑ":  "谜拟丘",
	"流氓熊猫": "霸道熊猫",
}

// UsageCatalogZhAliases maps pokechamdb Chinese move/item/ability spellings (including
// legacy/community translations tracked in BUG-05) to 52Poké standard Simplified Chinese names.
var UsageCatalogZhAliases = map[string]string{
	"诅咒之符": "咒术之符",
	"诅咒之躯": "咒术之躯",
	"引爆":   "诱爆",
}

// UsageSlugFormOverrides maps pokechamdb slugs to non-default form English names.
var UsageSlugFormOverrides = map[string]string{
	"floette":              "floette-eternal",
	"greninja-battle-bond": "greninja-ash",
}

// UsageJaAliases maps pokechamdb Japanese spellings to 52Poké Japanese spellings.
var UsageJaAliases = map[string]string{
	"すなかくれ":    "すながくれ",
	"ヘビーメタル":   "ヘヴィメタル",
	"きょうそうしん":  "とうそうしん",
	"かたいし":     "かたいいし",
	"プテラナイト":   "リプテラナイト",
	"カラマネナイト":  "カラマネロナイト",
	"ヒードランナイト": "ヒードラナイト",
}

var (
	reUsageASCIIslug = regexp.MustCompile(`^[a-z0-9-]+$`)
	reUsageBracketZh = regexp.MustCompile(`^(.+?)[（(](.+?)[）)]$`)
)

type usageFormRow struct {
	pokemonID     int
	formID        int
	nameEn        string
	nameZh        string
	displayNameZh string
	isDefault     bool
	formType      string
}

type usageCatalogHit struct {
	id     int
	nameZh string
}

// usageResolver holds in-memory indexes built once per sync run so all slug,
// form, partner, and catalog resolutions execute in O(1) without N+1 database queries.
type usageResolver struct {
	allForms            []usageFormRow
	formsByLowerEn      map[string]usageFormRow
	formsByEnKey        map[string][]usageFormRow
	formByNameZh        map[string]usageFormRow
	formByDisplayNameZh map[string]usageFormRow
	formBySpeciesDisp   map[int]map[string]int
	defaultFormByPID    map[int]int
	pokemonByNameZh     map[string]int
	pokemonByNameJa     map[string]int
	catalogByJa         map[string]map[string]usageCatalogHit
}

func loadUsageResolver(ctx context.Context, repo UsageSyncRepo) (*usageResolver, error) {
	pokes, err := repo.ListAllPokemonForResolve(ctx)
	if err != nil {
		return nil, err
	}
	forms, err := repo.ListAllPokemonFormsForResolve(ctx)
	if err != nil {
		return nil, err
	}
	moves, err := repo.ListAllMovesForResolve(ctx)
	if err != nil {
		return nil, err
	}
	items, err := repo.ListAllItemsForResolve(ctx)
	if err != nil {
		return nil, err
	}
	abilities, err := repo.ListAllAbilitiesForResolve(ctx)
	if err != nil {
		return nil, err
	}
	return buildUsageResolver(pokes, forms, moves, items, abilities), nil
}

func buildUsageResolver(
	pokes []store.PokemonModel,
	forms []store.PokemonFormModel,
	moves []store.MoveModel,
	items []store.ItemModel,
	abilities []store.AbilityModel,
) *usageResolver {
	r := &usageResolver{
		allForms:            make([]usageFormRow, 0, len(forms)),
		formsByLowerEn:      make(map[string]usageFormRow, len(forms)),
		formsByEnKey:        make(map[string][]usageFormRow, len(forms)),
		formByNameZh:        make(map[string]usageFormRow, len(forms)),
		formByDisplayNameZh: make(map[string]usageFormRow, len(forms)),
		formBySpeciesDisp:   make(map[int]map[string]int),
		defaultFormByPID:    make(map[int]int, len(pokes)),
		pokemonByNameZh:     make(map[string]int, len(pokes)),
		pokemonByNameJa:     make(map[string]int, len(pokes)),
		catalogByJa: map[string]map[string]usageCatalogHit{
			"moves":     make(map[string]usageCatalogHit, len(moves)*2),
			"items":     make(map[string]usageCatalogHit, len(items)*2),
			"abilities": make(map[string]usageCatalogHit, len(abilities)*2),
		},
	}

	for _, p := range pokes {
		if p.NameZh != "" {
			r.pokemonByNameZh[p.NameZh] = p.ID
		}
		if p.NameJa != nil && *p.NameJa != "" {
			r.pokemonByNameJa[*p.NameJa] = p.ID
		}
	}

	// Sort forms by ID ascending so first-seen maps and fallback scans are deterministic
	// regardless of database scan order or unsorted test fixtures.
	sortedForms := append([]store.PokemonFormModel(nil), forms...)
	sort.Slice(sortedForms, func(i, j int) bool {
		return sortedForms[i].ID < sortedForms[j].ID
	})

	for _, f := range sortedForms {
		fr := usageFormRow{
			pokemonID:     f.PokemonID,
			formID:        f.ID,
			nameEn:        derefStr(f.NameEn),
			nameZh:        f.NameZh,
			displayNameZh: derefStr(f.DisplayNameZh),
			isDefault:     f.IsDefault == 1,
			formType:      f.FormType,
		}
		if fr.isDefault {
			r.defaultFormByPID[fr.pokemonID] = fr.formID
		}
		if fr.nameZh != "" {
			if _, exists := r.formByNameZh[fr.nameZh]; !exists {
				r.formByNameZh[fr.nameZh] = fr
			}
		}
		if fr.displayNameZh != "" {
			if _, exists := r.formByDisplayNameZh[fr.displayNameZh]; !exists {
				r.formByDisplayNameZh[fr.displayNameZh] = fr
			}
			if r.formBySpeciesDisp[fr.pokemonID] == nil {
				r.formBySpeciesDisp[fr.pokemonID] = make(map[string]int)
			}
			if _, exists := r.formBySpeciesDisp[fr.pokemonID][fr.displayNameZh]; !exists {
				r.formBySpeciesDisp[fr.pokemonID][fr.displayNameZh] = fr.formID
			}
		}
		if fr.nameEn != "" {
			lowerEn := strings.ToLower(fr.nameEn)
			if _, exists := r.formsByLowerEn[lowerEn]; !exists {
				r.formsByLowerEn[lowerEn] = fr
			}
			k := wiki52poke.EnKey(fr.nameEn)
			if k != "" {
				r.formsByEnKey[k] = append(r.formsByEnKey[k], fr)
				r.allForms = append(r.allForms, fr)
			}
		}
	}

	// Prefer the lowest canonical ID on key collision so official entries (< 10000)
	// are never overwritten by unnumbered (>= 10001) or learnset placeholder (>= 900001) rows.
	putCatalogHit := func(idx map[string]usageCatalogHit, key string, hit usageCatalogHit) {
		if key == "" {
			return
		}
		if cur, exists := idx[key]; !exists || (hit.id > 0 && (cur.id <= 0 || hit.id < cur.id)) {
			idx[key] = hit
		}
	}
	indexCatalog := func(bucket, nameZh string, nameJa *string, id int) {
		idx := r.catalogByJa[bucket]
		hit := usageCatalogHit{id: id, nameZh: nameZh}
		if nameZh != "" {
			putCatalogHit(idx, wiki52poke.JaKey(nameZh), hit)
		}
		if nameJa != nil && *nameJa != "" {
			putCatalogHit(idx, wiki52poke.JaKey(*nameJa), hit)
		}
	}
	for _, m := range moves {
		indexCatalog("moves", m.NameZh, m.NameJa, m.ID)
	}
	for _, it := range items {
		indexCatalog("items", it.NameZh, it.NameJa, it.ID)
	}
	for _, ab := range abilities {
		indexCatalog("abilities", ab.NameZh, ab.NameJa, ab.ID)
	}

	return r
}

// pickUsageFormRow selects a single form deterministically: default form first,
// then lowest formID so prefix fallback across map entries never depends on Go map order.
func pickUsageFormRow(rows []usageFormRow) usageFormRow {
	best := rows[0]
	for _, r := range rows[1:] {
		if r.isDefault != best.isDefault {
			if r.isDefault {
				best = r
			}
			continue
		}
		if r.formID < best.formID {
			best = r
		}
	}
	return best
}

func (r *usageResolver) defaultFormID(pokemonID int) *int {
	if fid, ok := r.defaultFormByPID[pokemonID]; ok && fid > 0 {
		v := fid
		return &v
	}
	return nil
}

func (r *usageResolver) lookupPokemonByName(nameZh string) *int {
	if pid, ok := r.pokemonByNameZh[nameZh]; ok && pid > 0 {
		v := pid
		return &v
	}
	return nil
}

// LookupBySlug resolves a pokechamdb slug into (pokemonID, formID).
func (r *usageResolver) LookupBySlug(slug string) (*int, *int) {
	if slug == "" {
		return nil, nil
	}
	if override, ok := UsageSlugFormOverrides[slug]; ok {
		if fr, found := r.formsByLowerEn[strings.ToLower(override)]; found {
			p, f := fr.pokemonID, fr.formID
			return &p, &f
		}
	}
	lowerSlug := strings.ToLower(slug)
	if fr, found := r.formsByLowerEn[lowerSlug]; found {
		p, f := fr.pokemonID, fr.formID
		return &p, &f
	}
	if strings.Contains(lowerSlug, "-female") {
		normSlug := strings.ReplaceAll(lowerSlug, "-female", "-f")
		if fr, found := r.formsByLowerEn[normSlug]; found {
			p, f := fr.pokemonID, fr.formID
			return &p, &f
		}
	}

	key := wiki52poke.EnKey(slug)
	if strings.HasSuffix(key, "-plumage") {
		key = strings.TrimRight(strings.TrimSuffix(key, "-plumage"), "-")
	}

	femaleSuffix := ""
	if strings.HasSuffix(key, "-female") {
		femaleSuffix = "-female"
	} else if strings.HasSuffix(key, "-f") {
		femaleSuffix = "-f"
	}
	if femaleSuffix != "" {
		baseKey := strings.TrimRight(strings.TrimSuffix(key, femaleSuffix), "-")
		if baseRows := r.formsByEnKey[baseKey]; len(baseRows) > 0 {
			basePID := pickUsageFormRow(baseRows).pokemonID
			for _, item := range r.allForms {
				if item.pokemonID == basePID && (item.formType == "female" || strings.Contains(item.nameZh, "雌")) {
					p, f := item.pokemonID, item.formID
					return &p, &f
				}
			}
		}
	}

	matches := append([]usageFormRow(nil), r.formsByEnKey[key]...)
	if len(matches) == 0 {
		prefix := key + "-"
		for ck, cRows := range r.formsByEnKey {
			if strings.HasPrefix(ck, prefix) {
				matches = append(matches, cRows...)
			}
		}
	}
	if len(matches) > 0 {
		picked := pickUsageFormRow(matches)
		p, f := picked.pokemonID, picked.formID
		return &p, &f
	}
	return nil, nil
}

// LookupPartner resolves a teammate slug/name into (pokemonID, formID).
func (r *usageResolver) LookupPartner(slug, nameJa string) (*int, *int) {
	if slug != "" && reUsageASCIIslug.MatchString(slug) {
		if pid, fid := r.LookupBySlug(slug); pid != nil {
			return pid, fid
		}
	}
	if nameJa == "" {
		return nil, nil
	}
	normName := nameJa
	if alias, ok := UsageNameZhAliases[nameJa]; ok {
		normName = alias
	}
	if pid := r.lookupPokemonByName(normName); pid != nil {
		return pid, r.defaultFormID(*pid)
	}
	if fr, ok := r.formByNameZh[normName]; ok {
		p, f := fr.pokemonID, fr.formID
		return &p, &f
	}
	if fr, ok := r.formByDisplayNameZh[normName]; ok {
		p, f := fr.pokemonID, fr.formID
		return &p, &f
	}
	if m := reUsageBracketZh.FindStringSubmatch(normName); len(m) == 3 {
		base, formLabel := m[1], m[2]
		if bpid := r.lookupPokemonByName(base); bpid != nil {
			if dispMap := r.formBySpeciesDisp[*bpid]; dispMap != nil {
				if fid, ok := dispMap[formLabel]; ok {
					f := fid
					return bpid, &f
				}
			}
			return bpid, r.defaultFormID(*bpid)
		}
	}
	if pid, ok := r.pokemonByNameJa[normName]; ok && pid > 0 {
		p := pid
		return &p, r.defaultFormID(p)
	}
	return nil, nil
}

// ResolveCatalogName resolves a Chinese or Japanese name against moves/items/abilities.
func (r *usageResolver) ResolveCatalogName(catalog, name string) (*int, string) {
	idx, ok := r.catalogByJa[catalog]
	if !ok || name == "" {
		return nil, name
	}
	normText := strings.TrimSpace(norm.NFKC.String(name))
	candidates := []string{
		name,
		normText,
		utils.ToFullwidthAlnum(normText),
		UsageCatalogZhAliases[name],
		UsageCatalogZhAliases[normText],
		UsageJaAliases[name],
		UsageJaAliases[normText],
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if hit, exists := idx[wiki52poke.JaKey(c)]; exists {
			id := hit.id
			return &id, hit.nameZh
		}
	}
	if normText != "" {
		return nil, normText
	}
	return nil, name
}
