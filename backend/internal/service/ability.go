package service

import (
	"context"
	"sort"
	"strconv"

	"github.com/fakedplains/pokemon-localdex/internal/store"
)

// ── Ability DTOs ──

type AbilitySummary struct {
	ID                   string `json:"id"`
	Number               *int   `json:"number,omitempty"`
	NameZh               string `json:"nameZh"`
	NameJa               string `json:"nameJa,omitempty"`
	NameEn               string `json:"nameEn,omitempty"`
	Description          string `json:"description,omitempty"`
	IntroducedGeneration *int   `json:"introducedGeneration,omitempty"`
}

type AbilityEntry struct {
	AbilitySummary
	EffectDetail string             `json:"effectDetail,omitempty"`
	Generations  []GenerationRecord `json:"generations"`
	Source       *SourceMeta        `json:"source,omitempty"`
}

type AbilityListFilters struct {
	Query      string
	Generation *int
	Limit      *int
	Offset     int
}

type PokemonByAbilityEntry struct {
	ID            int    `json:"id"`
	DexNumber     int    `json:"dexNumber"`
	NameZh        string `json:"nameZh"`
	NameJa        string `json:"nameJa,omitempty"`
	NameEn        string `json:"nameEn,omitempty"`
	PrimaryType   string `json:"primaryType,omitempty"`
	SecondaryType string `json:"secondaryType,omitempty"`
	Image         string `json:"image,omitempty"`
	IsHidden      bool   `json:"isHidden"`
	FormID        *int   `json:"formId,omitempty"`
	FormType      string `json:"formType,omitempty"`
	FormName      string `json:"formName,omitempty"`
}

func toAbilitySummary(a store.AbilityModel) AbilitySummary {
	return AbilitySummary{
		ID:                   strconv.Itoa(a.ID),
		Number:               canonicalCatalogNumber(a.ID),
		NameZh:               a.NameZh,
		NameJa:               derefStr(a.NameJa),
		NameEn:               derefStr(a.NameEn),
		Description:          derefStr(a.Description),
		IntroducedGeneration: a.IntroducedGeneration,
	}
}

// ── Service Methods ──

func (s *Service) ListAbilities(ctx context.Context, filters AbilityListFilters) (Paginated[AbilitySummary], error) {
	offset, limit := normalizePagination(filters.Offset, filters.Limit)
	var fetchLimit *int
	if limit != nil {
		n := *limit + 1
		fetchLimit = &n
	}
	rows, err := s.store.ListAbilities(ctx, store.AbilityQueryFilter{
		Query:      filters.Query,
		Generation: filters.Generation,
		Limit:      fetchLimit,
		Offset:     offset,
	})
	if err != nil {
		return Paginated[AbilitySummary]{}, err
	}

	hasMore := false
	if limit != nil && len(rows) > *limit {
		hasMore = true
		rows = rows[:*limit]
	}

	items := make([]AbilitySummary, 0, len(rows))
	for _, r := range rows {
		items = append(items, toAbilitySummary(r))
	}
	return Paginated[AbilitySummary]{Items: items, HasMore: hasMore}, nil
}

func (s *Service) GetAbility(ctx context.Context, idOrName string) (*AbilityEntry, error) {
	a, err := s.store.FindAbilityByIDOrName(ctx, idOrName)
	if err != nil || a == nil {
		return nil, err
	}

	recModels, err := s.store.ListAbilityGenerationRecords(ctx, a.ID)
	if err != nil {
		return nil, err
	}

	return &AbilityEntry{
		AbilitySummary: toAbilitySummary(*a),
		EffectDetail:   derefStr(a.EffectDetail),
		Generations:    mapGenerationRecords(recModels),
		Source:         buildSourceMetaPtr(a.SourceURL, a.SourceTitle, a.SourceFetchedAt),
	}, nil
}

func (s *Service) GetAbilityPosition(ctx context.Context, abilityID int, filters AbilityListFilters) (*int, error) {
	return s.store.PositionAbilityByID(ctx, abilityID, store.AbilityQueryFilter{
		Query:      filters.Query,
		Generation: filters.Generation,
	})
}

// GetPokemonByAbility returns form-level Pokemon entries possessing the ability (Scheme A):
// - Excludes gigantamax forms (identical battle abilities/types to default form).
// - When a species' default form also has this ability, folds redundant `alternate` forms
//   whose `isHidden` flag and types match the default form (e.g. seasonal/size/color variants),
//   while retaining distinct forms (mega, regional, primal, different-type alternates, etc.).
// Alternative Scheme B (recorded in docs/backlog/review-db-and-logic.md): keep all non-gigantamax forms without folding.
func (s *Service) GetPokemonByAbility(ctx context.Context, abilityID int, pagination PaginationParams) (Paginated[PokemonByAbilityEntry], error) {
	faRows, err := s.store.ListFormAbilitiesByAbilityID(ctx, abilityID)
	if err != nil {
		return Paginated[PokemonByAbilityEntry]{}, err
	}
	if len(faRows) == 0 {
		zero := 0
		return Paginated[PokemonByAbilityEntry]{Items: make([]PokemonByAbilityEntry, 0), Total: &zero}, nil
	}

	// Deduplicate by form_id; non-hidden takes precedence over hidden on the same form.
	formHidden := make(map[int]bool, len(faRows))
	fids := make([]int, 0, len(faRows))
	for _, r := range faRows {
		isHid := r.IsHidden != 0
		if cur, exists := formHidden[r.FormID]; !exists {
			formHidden[r.FormID] = isHid
			fids = append(fids, r.FormID)
		} else if cur && !isHid {
			formHidden[r.FormID] = false
		}
	}

	formMap, err := s.formMapByID(ctx, fids)
	if err != nil {
		return Paginated[PokemonByAbilityEntry]{}, err
	}

	// Exclude gigantamax forms and collect candidate form & pokemon IDs.
	candidateFormIDs := make([]int, 0, len(fids))
	pids := make([]int, 0, len(fids))
	for _, fid := range fids {
		f, ok := formMap[fid]
		if !ok || f.FormCategory == "gigantamax" {
			continue
		}
		candidateFormIDs = append(candidateFormIDs, fid)
		pids = append(pids, f.PokemonID)
	}
	if len(candidateFormIDs) == 0 {
		zero := 0
		return Paginated[PokemonByAbilityEntry]{Items: make([]PokemonByAbilityEntry, 0), Total: &zero}, nil
	}

	pokeMap, err := s.pokemonMapByID(ctx, pids)
	if err != nil {
		return Paginated[PokemonByAbilityEntry]{}, err
	}
	typeMap, err := s.currentFormTypesMap(ctx, candidateFormIDs)
	if err != nil {
		return Paginated[PokemonByAbilityEntry]{}, err
	}

	typeSig := func(formID int) (string, string) {
		types := typeMap[formID]
		var primary, secondary string
		if len(types) > 0 {
			primary = types[0]
		}
		if len(types) > 1 {
			secondary = types[1]
		}
		return primary, secondary
	}

	type defaultKey struct {
		isHidden  bool
		primary   string
		secondary string
	}
	defaultInfo := make(map[int]defaultKey)
	for _, fid := range candidateFormIDs {
		f := formMap[fid]
		if f.IsDefault {
			p, sec := typeSig(fid)
			defaultInfo[f.PokemonID] = defaultKey{
				isHidden:  formHidden[fid],
				primary:   p,
				secondary: sec,
			}
		}
	}

	type formRow struct {
		poke      pokemonBasicRow
		form      formBasicRow
		isHidden  bool
		primary   string
		secondary string
	}
	all := make([]formRow, 0, len(candidateFormIDs))
	for _, fid := range candidateFormIDs {
		f := formMap[fid]
		p, ok := pokeMap[f.PokemonID]
		if !ok {
			continue
		}
		isHid := formHidden[fid]
		primary, secondary := typeSig(fid)
		// Scheme A: fold redundant `alternate` forms matching their default form's types and isHidden.
		if !f.IsDefault && f.FormCategory == "alternate" {
			if def, hasDef := defaultInfo[f.PokemonID]; hasDef &&
				def.isHidden == isHid && def.primary == primary && def.secondary == secondary {
				continue
			}
		}
		all = append(all, formRow{
			poke:      p,
			form:      f,
			isHidden:  isHid,
			primary:   primary,
			secondary: secondary,
		})
	}

	sort.Slice(all, func(i, j int) bool {
		if all[i].poke.DexNumber != all[j].poke.DexNumber {
			return all[i].poke.DexNumber < all[j].poke.DexNumber
		}
		if all[i].form.IsDefault != all[j].form.IsDefault {
			return all[i].form.IsDefault
		}
		if all[i].form.SortOrder != all[j].form.SortOrder {
			return all[i].form.SortOrder < all[j].form.SortOrder
		}
		return all[i].form.ID < all[j].form.ID
	})

	total := len(all)
	paged := paginateSlice(all, pagination.Offset, pagination.Limit)
	if len(paged.Items) == 0 {
		return Paginated[PokemonByAbilityEntry]{Items: make([]PokemonByAbilityEntry, 0), HasMore: paged.HasMore, Total: &total}, nil
	}

	pageFormIDs := make([]int, len(paged.Items))
	for i, r := range paged.Items {
		pageFormIDs[i] = r.form.ID
	}
	imgMap, err := s.officialImagesMap(ctx, pageFormIDs)
	if err != nil {
		return Paginated[PokemonByAbilityEntry]{}, err
	}

	items := make([]PokemonByAbilityEntry, 0, len(paged.Items))
	for _, r := range paged.Items {
		fid := r.form.ID
		entry := PokemonByAbilityEntry{
			ID:            r.poke.ID,
			DexNumber:     r.poke.DexNumber,
			NameZh:        r.poke.NameZh,
			NameJa:        r.poke.NameJa,
			NameEn:        r.poke.NameEn,
			PrimaryType:   r.primary,
			SecondaryType: r.secondary,
			IsHidden:      r.isHidden,
			FormID:        &fid,
		}
		if !r.form.IsDefault {
			entry.FormType = r.form.FormType
			entry.FormName = r.form.NameZh
		}
		if img := imgMap[r.form.ID]; img != nil {
			entry.Image = img.URL
		}
		items = append(items, entry)
	}
	return Paginated[PokemonByAbilityEntry]{Items: items, HasMore: paged.HasMore, Total: &total}, nil
}
