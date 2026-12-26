package service

import (
	"context"
	"sort"

	"github.com/fakedplains/pokemon-localdex/internal/store"
)

// ── Learnset DTOs ──

type LearnsetVersionOption struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type LearnsetFormMeta struct {
	FormID                  int          `json:"formId"`
	FormType                string       `json:"formType"`
	FormCategory            string       `json:"formCategory"`
	CanonicalNameZh         string       `json:"canonicalNameZh,omitempty"`
	DisplayNameZh           string       `json:"displayNameZh,omitempty"`
	NameZh                  string       `json:"nameZh"`
	NameEn                  string       `json:"nameEn,omitempty"`
	IsDefault               bool         `json:"isDefault"`
	HasOwnMovesByGeneration map[int]bool `json:"hasOwnMovesByGeneration,omitempty"`
}

type LearnsetMeta struct {
	Generations   []int                           `json:"generations"`
	Forms         []LearnsetFormMeta              `json:"forms"`
	VersionsByGen map[int][]LearnsetVersionOption `json:"versionsByGen"`
}

type LearnsetRecord struct {
	MoveID          *int   `json:"moveId,omitempty"`
	MoveNameZh      string `json:"moveNameZh"`
	LearnMethod     string `json:"learnMethod"`
	Level           *int   `json:"level,omitempty"`
	TMNumber        string `json:"tmNumber,omitempty"`
	MoveType        string `json:"moveType,omitempty"`
	MoveCategory    string `json:"moveCategory,omitempty"`
	MovePower       *int   `json:"movePower,omitempty"`
	MoveAccuracy    *int   `json:"moveAccuracy,omitempty"`
	MovePP          *int   `json:"movePP,omitempty"`
	MoveDescription string `json:"moveDescription,omitempty"`
}

type LearnsetQueryOptions struct {
	FormID          *int
	GameVersionCode *string
}

type LearnsetResult struct {
	Moves               []LearnsetRecord
	FormID              int
	EffectiveFormID     int
	UsesDefaultLearnset bool
	GameVersionCode     *string
	HasMore             *bool
	MethodCounts        map[string]int
}

// ── Service Methods ──

func (s *Service) GetLearnsetMeta(ctx context.Context, pokemonID int) (LearnsetMeta, error) {
	gens, err := s.store.ListLearnsetGenerations(ctx, pokemonID)
	if err != nil {
		return LearnsetMeta{}, err
	}
	if gens == nil {
		gens = make([]int, 0)
	}

	forms, err := s.store.ListFormsByPokemonID(ctx, pokemonID, true)
	if err != nil {
		return LearnsetMeta{}, err
	}

	fgRows, err := s.store.ListLearnsetFormGens(ctx, pokemonID)
	if err != nil {
		return LearnsetMeta{}, err
	}
	formGenMap := make(map[int]map[int]bool)
	for _, r := range fgRows {
		if _, ok := formGenMap[r.FormID]; !ok {
			formGenMap[r.FormID] = make(map[int]bool)
		}
		formGenMap[r.FormID][r.Generation] = true
	}

	vRows, err := s.store.ListLearnsetVersionsByGen(ctx, pokemonID)
	if err != nil {
		return LearnsetMeta{}, err
	}
	versionsByGen := make(map[int][]LearnsetVersionOption)
	for _, r := range vRows {
		if r.GameVersionCode != "" {
			code := r.GameVersionCode
			versionsByGen[r.Generation] = append(versionsByGen[r.Generation], LearnsetVersionOption{
				Code: code,
				Name: gameVersionDisplayName(&code),
			})
		}
	}

	metaForms := make([]LearnsetFormMeta, 0, len(forms))
	for _, f := range forms {
		cat := f.FormCategory
		if cat == "" {
			cat = "alternate"
		}
		displayName := f.NameZh
		if d := derefStr(f.DisplayNameZh); d != "" {
			displayName = d
		}
		metaForms = append(metaForms, LearnsetFormMeta{
			FormID:                  f.ID,
			FormType:                f.FormType,
			FormCategory:            cat,
			CanonicalNameZh:         f.NameZh,
			DisplayNameZh:           displayName,
			NameZh:                  displayName,
			NameEn:                  derefStr(f.NameEn),
			IsDefault:               f.IsDefault != 0,
			HasOwnMovesByGeneration: formGenMap[f.ID],
		})
	}

	return LearnsetMeta{
		Generations:   gens,
		Forms:         metaForms,
		VersionsByGen: versionsByGen,
	}, nil
}

func (s *Service) GetPokemonLearnset(
	ctx context.Context,
	pokemonID int,
	generation int,
	opts LearnsetQueryOptions,
	pagination PaginationParams,
	learnMethod string,
	search string,
) (LearnsetResult, error) {
	forms, err := s.store.ListFormsByPokemonID(ctx, pokemonID, true)
	if err != nil {
		return LearnsetResult{}, err
	}

	var defaultForm *store.PokemonFormModel
	for i := range forms {
		if forms[i].IsDefault != 0 {
			defaultForm = &forms[i]
			break
		}
	}
	if defaultForm == nil && len(forms) > 0 {
		defaultForm = &forms[0]
	}

	var requestedForm *store.PokemonFormModel
	if opts.FormID != nil && *opts.FormID > 0 {
		for i := range forms {
			if forms[i].ID == *opts.FormID {
				requestedForm = &forms[i]
				break
			}
		}
	}
	if requestedForm == nil {
		requestedForm = defaultForm
	}

	if requestedForm == nil {
		return LearnsetResult{Moves: make([]LearnsetRecord, 0)}, nil
	}

	effectiveFormID := requestedForm.ID
	usesDefault := false
	hasOwn, err := s.store.HasLearnsetForForm(ctx, pokemonID, generation, requestedForm.ID, opts.GameVersionCode)
	if err != nil {
		return LearnsetResult{}, err
	}
	if !hasOwn {
		if defaultForm != nil && defaultForm.ID != requestedForm.ID {
			hasDefault, err := s.store.HasLearnsetForForm(ctx, pokemonID, generation, defaultForm.ID, opts.GameVersionCode)
			if err != nil {
				return LearnsetResult{}, err
			}
			if hasDefault {
				effectiveFormID = defaultForm.ID
				usesDefault = true
			}
		}
		if !usesDefault {
			fallbackFID, ok, err := s.store.FindAnyLearnsetFormID(ctx, pokemonID, generation, opts.GameVersionCode)
			if err != nil {
				return LearnsetResult{}, err
			}
			if ok && fallbackFID > 0 {
				effectiveFormID = fallbackFID
				usesDefault = defaultForm != nil && fallbackFID == defaultForm.ID
			}
		}
	}

	offset, limit := normalizePagination(pagination.Offset, pagination.Limit)
	var fetchLimit *int
	if limit != nil {
		n := *limit + 1
		fetchLimit = &n
	}
	pmRows, err := s.store.ListLearnsetMoves(ctx, store.LearnsetFilter{
		PokemonID:       pokemonID,
		FormID:          effectiveFormID,
		Generation:      generation,
		GameVersionCode: opts.GameVersionCode,
		LearnMethod:     learnMethod,
		Search:          search,
		Limit:           fetchLimit,
		Offset:          offset,
	})
	if err != nil {
		return LearnsetResult{}, err
	}

	var hasMore *bool
	if limit != nil {
		hm := len(pmRows) > *limit
		if hm {
			pmRows = pmRows[:*limit]
		}
		hasMore = &hm
	}

	var moveIDs []int
	for _, r := range pmRows {
		if r.MoveID != nil {
			moveIDs = append(moveIDs, *r.MoveID)
		}
	}
	moveModels, err := s.store.FindMovesByIDs(ctx, moveIDs)
	if err != nil {
		return LearnsetResult{}, err
	}
	moveMap := make(map[int]store.MoveModel, len(moveModels))
	for _, m := range moveModels {
		moveMap[m.ID] = m
	}

	moves := make([]LearnsetRecord, 0, len(pmRows))
	for _, r := range pmRows {
		item := LearnsetRecord{
			MoveID:      r.MoveID,
			MoveNameZh:  r.MoveNameZh,
			LearnMethod: r.LearnMethod,
			Level:       r.Level,
			TMNumber:    derefStr(r.TMNumber),
		}
		if r.MoveID != nil {
			if m, ok := moveMap[*r.MoveID]; ok {
				item.MoveType = derefStr(m.TypeName)
				item.MoveCategory = derefStr(m.Category)
				item.MovePower = m.Power
				item.MoveAccuracy = m.Accuracy
				item.MovePP = m.PP
				item.MoveDescription = derefStr(m.Description)
			}
		}
		moves = append(moves, item)
	}

	var methodCounts map[string]int
	if pagination.Limit != nil && pagination.Offset == 0 {
		cntRows, err := s.store.CountLearnsetByMethod(ctx, pokemonID, generation, effectiveFormID, opts.GameVersionCode)
		if err != nil {
			return LearnsetResult{}, err
		}
		methodCounts = make(map[string]int, len(cntRows))
		for _, r := range cntRows {
			methodCounts[r.LearnMethod] = r.Count
		}
	}

	return LearnsetResult{
		Moves:               moves,
		FormID:              requestedForm.ID,
		EffectiveFormID:     effectiveFormID,
		UsesDefaultLearnset: usesDefault,
		GameVersionCode:     opts.GameVersionCode,
		HasMore:             hasMore,
		MethodCounts:        methodCounts,
	}, nil
}

// GetPokemonByMove lists distinct Pokemon that can learn moveID, hydrated with default form types & artwork.
func (s *Service) GetPokemonByMove(ctx context.Context, moveID int, pagination PaginationParams) (Paginated[PokemonByMoveEntry], error) {
	pmRows, err := s.store.ListPokemonMovesByMoveID(ctx, moveID)
	if err != nil {
		return Paginated[PokemonByMoveEntry]{}, err
	}
	if len(pmRows) == 0 {
		zero := 0
		return Paginated[PokemonByMoveEntry]{Items: make([]PokemonByMoveEntry, 0), Total: &zero}, nil
	}

	methodsByPoke := make(map[int]map[string]bool)
	var pids []int
	for _, r := range pmRows {
		m, ok := methodsByPoke[r.PokemonID]
		if !ok {
			m = make(map[string]bool)
			methodsByPoke[r.PokemonID] = m
			pids = append(pids, r.PokemonID)
		}
		m[r.LearnMethod] = true
	}

	pokeMap, err := s.pokemonMapByID(ctx, pids)
	if err != nil {
		return Paginated[PokemonByMoveEntry]{}, err
	}
	defForms, err := s.defaultFormMapByPokemon(ctx, pids)
	if err != nil {
		return Paginated[PokemonByMoveEntry]{}, err
	}

	type sortableGroup struct {
		poke    pokemonBasicRow
		formID  int
		methods []string
	}
	all := make([]sortableGroup, 0, len(methodsByPoke))
	for pid, methodSet := range methodsByPoke {
		p, okP := pokeMap[pid]
		df, okF := defForms[pid]
		if !okP || !okF {
			continue
		}
		ms := make([]string, 0, len(methodSet))
		for m := range methodSet {
			ms = append(ms, m)
		}
		sort.Strings(ms)
		all = append(all, sortableGroup{poke: p, formID: df.ID, methods: ms})
	}
	sort.Slice(all, func(i, j int) bool {
		return all[i].poke.DexNumber < all[j].poke.DexNumber
	})

	total := len(all)
	paged := paginateSlice(all, pagination.Offset, pagination.Limit)
	if len(paged.Items) == 0 {
		return Paginated[PokemonByMoveEntry]{Items: make([]PokemonByMoveEntry, 0), HasMore: paged.HasMore, Total: &total}, nil
	}

	pageFormIDs := make([]int, len(paged.Items))
	for i, item := range paged.Items {
		pageFormIDs[i] = item.formID
	}
	typeMap, err := s.currentFormTypesMap(ctx, pageFormIDs)
	if err != nil {
		return Paginated[PokemonByMoveEntry]{}, err
	}
	imgMap, err := s.officialImagesMap(ctx, pageFormIDs)
	if err != nil {
		return Paginated[PokemonByMoveEntry]{}, err
	}

	items := make([]PokemonByMoveEntry, 0, len(paged.Items))
	for _, r := range paged.Items {
		types := typeMap[r.formID]
		var primary, secondary string
		if len(types) > 0 {
			primary = types[0]
		}
		if len(types) > 1 {
			secondary = types[1]
		}
		entry := PokemonByMoveEntry{
			ID:            r.poke.ID,
			DexNumber:     r.poke.DexNumber,
			NameZh:        r.poke.NameZh,
			NameJa:        r.poke.NameJa,
			NameEn:        r.poke.NameEn,
			PrimaryType:   primary,
			SecondaryType: secondary,
			LearnMethods:  r.methods,
		}
		if img := imgMap[r.formID]; img != nil {
			entry.Image = img.URL
		}
		items = append(items, entry)
	}
	return Paginated[PokemonByMoveEntry]{Items: items, HasMore: paged.HasMore, Total: &total}, nil
}
