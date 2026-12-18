package service

import (
	"context"
	"regexp"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/store"
	"golang.org/x/text/unicode/norm"
)

var (
	reChampionsCompactClean = regexp.MustCompile(`[\s\-_()（）·•'’.,，、：:/]+`)

	defaultChampionsFormLabels = map[string]bool{
		"": true, "default": true, "一般": true, "一般形态": true,
		"通常形态": true, "普通形态": true, "草木蓑衣": true, "百战勇者": true, "惩戒胡帕": true,
	}
)

type championsFormRow struct {
	id            int
	pokemonID     int
	formType      string
	nameZh        string
	displayNameZh string
	nameEn        string
	isDefault     bool
	sortOrder     int
}

// championsSyncResolver holds in-memory indexes of pokemon, forms, and items so
// Champions regulation eligibility syncing executes in O(1) without N+1 DB queries.
type championsSyncResolver struct {
	pokemonIDByDex    map[int]int
	pokemonIDByNameZh map[string]int
	speciesNameByID   map[int]string
	formsByPID        map[int][]championsFormRow
	defaultFormByPID  map[int]int
	itemIDByNameZh    map[string]int
}

func loadChampionsSyncResolver(ctx context.Context, repo ChampionsSyncRepo) (*championsSyncResolver, error) {
	pokes, err := repo.ListAllPokemonForResolve(ctx)
	if err != nil {
		return nil, err
	}
	forms, err := repo.ListAllPokemonFormsForResolve(ctx)
	if err != nil {
		return nil, err
	}
	items, err := repo.ListAllItemsForResolve(ctx)
	if err != nil {
		return nil, err
	}
	return buildChampionsSyncResolver(pokes, forms, items), nil
}

func buildChampionsSyncResolver(
	pokes []store.PokemonModel,
	forms []store.PokemonFormModel,
	items []store.ItemModel,
) *championsSyncResolver {
	r := &championsSyncResolver{
		pokemonIDByDex:    make(map[int]int, len(pokes)),
		pokemonIDByNameZh: make(map[string]int, len(pokes)),
		speciesNameByID:   make(map[int]string, len(pokes)),
		formsByPID:        make(map[int][]championsFormRow, len(pokes)),
		defaultFormByPID:  make(map[int]int, len(pokes)),
		itemIDByNameZh:    make(map[string]int, len(items)),
	}

	for _, p := range pokes {
		r.pokemonIDByDex[p.ID] = p.ID
		if p.NameZh != "" {
			r.pokemonIDByNameZh[p.NameZh] = p.ID
			r.speciesNameByID[p.ID] = p.NameZh
		}
	}

	for _, f := range forms {
		row := championsFormRow{
			id:            f.ID,
			pokemonID:     f.PokemonID,
			formType:      f.FormType,
			nameZh:        f.NameZh,
			displayNameZh: derefStr(f.DisplayNameZh),
			nameEn:        derefStr(f.NameEn),
			isDefault:     f.IsDefault == 1,
		}
		r.formsByPID[f.PokemonID] = append(r.formsByPID[f.PokemonID], row)
		if row.isDefault {
			r.defaultFormByPID[f.PokemonID] = f.ID
		} else if _, exists := r.defaultFormByPID[f.PokemonID]; !exists {
			r.defaultFormByPID[f.PokemonID] = f.ID
		}
	}

	for _, it := range items {
		if it.NameZh != "" {
			r.itemIDByNameZh[it.NameZh] = it.ID
			normName := strings.TrimSpace(norm.NFKC.String(it.NameZh))
			if normName != "" {
				if _, exists := r.itemIDByNameZh[normName]; !exists {
					r.itemIDByNameZh[normName] = it.ID
				}
			}
		}
	}

	return r
}

func (r *championsSyncResolver) LookupItemID(nameZh string) *int {
	if nameZh == "" {
		return nil
	}
	if id, ok := r.itemIDByNameZh[nameZh]; ok && id > 0 {
		v := id
		return &v
	}
	normName := strings.TrimSpace(norm.NFKC.String(nameZh))
	if id, ok := r.itemIDByNameZh[normName]; ok && id > 0 {
		v := id
		return &v
	}
	return nil
}

func (r *championsSyncResolver) LookupPokemonID(dex *int, nameZh string) *int {
	if dex != nil {
		if id, ok := r.pokemonIDByDex[*dex]; ok && id > 0 {
			v := id
			return &v
		}
	}
	if id, ok := r.pokemonIDByNameZh[nameZh]; ok && id > 0 {
		v := id
		return &v
	}
	normName := strings.TrimSpace(norm.NFKC.String(nameZh))
	if id, ok := r.pokemonIDByNameZh[normName]; ok && id > 0 {
		v := id
		return &v
	}
	return nil
}

func (r *championsSyncResolver) defaultFormID(pokemonID int) *int {
	if id, ok := r.defaultFormByPID[pokemonID]; ok && id > 0 {
		v := id
		return &v
	}
	return nil
}

// LookupFormID mirrors crawler.lookupChampionsFormIDTx in memory with zero DB queries.
func (r *championsSyncResolver) LookupFormID(pokemonID *int, nameZh, formCode, inferredFormType string) *int {
	if pokemonID == nil {
		return nil
	}
	pid := *pokemonID
	speciesName := r.speciesNameByID[pid]
	defID := r.defaultFormID(pid)
	normName := strings.TrimSpace(norm.NFKC.String(nameZh))
	if speciesName == normName && formCode == "" {
		return defID
	}

	formType := strings.TrimSpace(inferredFormType)
	if formType == "" {
		formType = fallbackChampionsFormType(formCode, normName)
	}
	checkType := formType
	if checkType == "" {
		checkType = formCode
	}

	forms := r.formsByPID[pid]
	for _, f := range forms {
		if f.nameZh == normName || f.displayNameZh == normName || (checkType != "" && f.formType == checkType) {
			id := f.id
			return &id
		}
	}

	if matched := r.resolveFormFuzzy(pid, speciesName, normName, defID); matched != nil && (defID == nil || *matched != *defID) {
		return matched
	}

	if formType != "" {
		for _, f := range forms {
			if f.formType == formType {
				id := f.id
				return &id
			}
		}
	}
	return defID
}

func (r *championsSyncResolver) resolveFormFuzzy(pokemonID int, speciesName, sourceLabel string, defID *int) *int {
	forms := r.formsByPID[pokemonID]
	if len(forms) == 0 {
		return nil
	}
	label := strings.TrimSpace(norm.NFKC.String(sourceLabel))
	if defaultChampionsFormLabels[label] || (speciesName != "" && label == speciesName) {
		return defID
	}

	normLabel := normalizeFormIdent(label)
	for _, f := range forms {
		if normalizeFormIdent(f.formType) == normLabel ||
			normalizeFormIdent(f.nameZh) == normLabel ||
			normalizeFormIdent(f.displayNameZh) == normLabel ||
			normalizeFormIdent(f.nameEn) == normLabel {
			id := f.id
			return &id
		}
	}

	for _, pair := range [][2]string{
		{"阿罗拉", "alola"}, {"伽勒尔", "galar"}, {"洗翠", "hisui"}, {"帕底亚", "paldea"},
	} {
		if strings.Contains(label, pair[0]) {
			for _, f := range forms {
				if strings.HasPrefix(normalizeFormIdent(f.formType), pair[1]) ||
					strings.Contains(f.nameZh, pair[0]) ||
					strings.Contains(f.displayNameZh, pair[0]) {
					id := f.id
					return &id
				}
			}
		}
	}

	compact := normalizeFormCompact(label, speciesName)
	if compact != "" {
		for _, f := range forms {
			if f.isDefault {
				continue
			}
			zh := normalizeFormCompact(f.nameZh, speciesName)
			dz := normalizeFormCompact(f.displayNameZh, speciesName)
			ft := normalizeFormCompact(f.formType, speciesName)
			if zh == compact || dz == compact || ft == compact ||
				(zh != "" && (strings.Contains(zh, compact) || strings.Contains(compact, zh))) ||
				(dz != "" && (strings.Contains(dz, compact) || strings.Contains(compact, dz))) {
				id := f.id
				return &id
			}
		}
	}

	return defID
}

func normalizeFormIdent(s string) string {
	return strings.ToLower(strings.TrimSpace(norm.NFKC.String(s)))
}

func normalizeFormCompact(label, speciesName string) string {
	s := norm.NFKC.String(label)
	if speciesName != "" {
		s = strings.ReplaceAll(s, norm.NFKC.String(speciesName), "")
	}
	s = strings.ReplaceAll(s, "的样子", "")
	s = strings.ReplaceAll(s, "形态", "")
	s = reChampionsCompactClean.ReplaceAllString(s, "")
	return strings.ToLower(strings.TrimSpace(s))
}

func fallbackChampionsFormType(formCode, nameZh string) string {
	code := strings.ToUpper(norm.NFKC.String(strings.TrimSpace(formCode)))
	label := norm.NFKC.String(strings.TrimSpace(nameZh))

	if strings.Contains(label, "阿罗拉") || code == "A" {
		return "alola"
	}
	if strings.Contains(label, "伽勒尔") || code == "G" {
		return "galar"
	}
	if strings.Contains(label, "洗翠") {
		return "hisui"
	}
	if strings.Contains(label, "帕底亚") {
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
	return ""
}
