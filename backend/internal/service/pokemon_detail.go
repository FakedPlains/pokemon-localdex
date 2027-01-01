package service

import (
	"context"
	"strconv"

	"github.com/fakedplains/pokemon-localdex/internal/store"
)

type formStatEntry struct {
	generation      int
	gameVersionCode string
	stats           StatBlock
}

type formTypeEntry struct {
	generation      int
	gameVersionCode string
	types           []string
}

type formAbilityEntry struct {
	generation      int
	gameVersionCode string
	abilities       []FormAbilityItem
}

func (s *Service) loadFormStatsMap(ctx context.Context, formIDs []int) (map[int][]formStatEntry, error) {
	statRows, err := s.store.ListFormStatsByFormIDs(ctx, formIDs, false)
	if err != nil {
		return nil, err
	}
	fsMap := make(map[int][]formStatEntry, len(formIDs))
	for _, sr := range statRows {
		fsMap[sr.FormID] = append(fsMap[sr.FormID], formStatEntry{
			generation:      sr.Generation,
			gameVersionCode: sr.GameVersionCode,
			stats:           StatBlock{HP: sr.HP, Atk: sr.Atk, Def: sr.Def, SpA: sr.SpA, SpD: sr.SpD, Spe: sr.Spe},
		})
	}
	return fsMap, nil
}

func (s *Service) loadFormTypesMap(ctx context.Context, formIDs []int) (map[int][]*formTypeEntry, error) {
	typeRows, err := s.store.ListFormTypesByFormIDs(ctx, formIDs, false)
	if err != nil {
		return nil, err
	}
	ftMap := make(map[int][]*formTypeEntry, len(formIDs))
	for _, tr := range typeRows {
		arr := ftMap[tr.FormID]
		var grp *formTypeEntry
		for _, g := range arr {
			if g.generation == tr.Generation && g.gameVersionCode == tr.GameVersionCode {
				grp = g
				break
			}
		}
		if grp == nil {
			grp = &formTypeEntry{generation: tr.Generation, gameVersionCode: tr.GameVersionCode}
			ftMap[tr.FormID] = append(arr, grp)
		}
		grp.types = append(grp.types, tr.TypeName)
	}
	return ftMap, nil
}

func (s *Service) loadFormAbilitiesMap(ctx context.Context, formIDs []int) (map[int][]*formAbilityEntry, error) {
	abRows, err := s.store.ListFormAbilitiesByFormIDs(ctx, formIDs, false)
	if err != nil {
		return nil, err
	}
	faMap := make(map[int][]*formAbilityEntry, len(formIDs))
	var abilityIDs []int
	for _, ar := range abRows {
		if ar.AbilityID != nil {
			abilityIDs = append(abilityIDs, *ar.AbilityID)
		}
		arr := faMap[ar.FormID]
		var grp *formAbilityEntry
		for _, g := range arr {
			if g.generation == ar.Generation && g.gameVersionCode == ar.GameVersionCode {
				grp = g
				break
			}
		}
		if grp == nil {
			grp = &formAbilityEntry{generation: ar.Generation, gameVersionCode: ar.GameVersionCode, abilities: make([]FormAbilityItem, 0, 3)}
			faMap[ar.FormID] = append(arr, grp)
		}
		grp.abilities = append(grp.abilities, FormAbilityItem{
			NameZh:    ar.AbilityNameZh,
			IsHidden:  ar.IsHidden != 0,
			AbilityID: ar.AbilityID,
		})
	}

	if len(abilityIDs) > 0 {
		abDescMap, err := s.abilityDescriptionsMap(ctx, abilityIDs)
		if err != nil {
			return nil, err
		}
		for _, groups := range faMap {
			for _, grp := range groups {
				for i := range grp.abilities {
					if grp.abilities[i].AbilityID != nil {
						grp.abilities[i].Description = abDescMap[*grp.abilities[i].AbilityID]
					}
				}
			}
		}
	}
	return faMap, nil
}

func (s *Service) loadFormImagesMap(ctx context.Context, formIDs []int) (map[int]map[string]ImageAsset, error) {
	imgRows, err := s.store.ListFormImagesByFormIDs(ctx, formIDs, "")
	if err != nil {
		return nil, err
	}
	fiMap := make(map[int]map[string]ImageAsset, len(formIDs))
	for _, ir := range imgRows {
		if _, ok := fiMap[ir.FormID]; !ok {
			fiMap[ir.FormID] = make(map[string]ImageAsset)
		}
		fiMap[ir.FormID][ir.ImageKind] = ImageAsset{URL: ir.URL, Alt: derefStr(ir.Alt)}
	}
	return fiMap, nil
}

const championsGen = 99

// pickCurrentVariant selects the latest mainline variant (gameVersionCode == "" && generation < 99,
// highest generation), falling back to the highest generation entry overall if no mainline row exists.
func pickCurrentVariant[T any](entries []T, genOf func(T) int, verOf func(T) string) (T, bool) {
	var zero T
	if len(entries) == 0 {
		return zero, false
	}
	chosen := entries[0]
	chosenMainline := verOf(chosen) == "" && genOf(chosen) < championsGen
	for _, e := range entries[1:] {
		isMainline := verOf(e) == "" && genOf(e) < championsGen
		if isMainline && !chosenMainline {
			chosen = e
			chosenMainline = true
		} else if isMainline == chosenMainline && (genOf(e) > genOf(chosen) || (genOf(e) == genOf(chosen) && verOf(e) < verOf(chosen))) {
			chosen = e
		}
	}
	return chosen, true
}

func splitPrimarySecondary(types []string) (string, string) {
	var primary, secondary string
	if len(types) > 0 {
		primary = types[0]
	}
	if len(types) > 1 {
		secondary = types[1]
	}
	return primary, secondary
}

func assemblePokemonFormEntry(
	f store.PokemonFormModel,
	statEntries []formStatEntry,
	typeEntries []*formTypeEntry,
	abEntries []*formAbilityEntry,
	imgs map[string]ImageAsset,
	reqItemMap map[int]itemBasicRow,
) PokemonFormEntry {
	var latestStat *StatBlock
	if chosen, ok := pickCurrentVariant(
		statEntries,
		func(e formStatEntry) int { return e.generation },
		func(e formStatEntry) string { return e.gameVersionCode },
	); ok {
		sb := chosen.stats
		latestStat = &sb
	}

	var primary, secondary string
	if chosen, ok := pickCurrentVariant(
		typeEntries,
		func(e *formTypeEntry) int { return e.generation },
		func(e *formTypeEntry) string { return e.gameVersionCode },
	); ok {
		primary, secondary = splitPrimarySecondary(chosen.types)
	}

	abilities := make([]FormAbilityItem, 0)
	if chosen, ok := pickCurrentVariant(
		abEntries,
		func(e *formAbilityEntry) int { return e.generation },
		func(e *formAbilityEntry) string { return e.gameVersionCode },
	); ok {
		abilities = chosen.abilities
	}

	if imgs == nil {
		imgs = make(map[string]ImageAsset)
	}

	formCat := f.FormCategory
	if formCat == "" {
		formCat = "alternate"
	}
	displayName := f.NameZh
	if d := derefStr(f.DisplayNameZh); d != "" {
		displayName = d
	}

	entry := PokemonFormEntry{
		ID:                   f.ID,
		FormKey:              f.FormType,
		FormType:             f.FormType,
		FormCategory:         formCat,
		CanonicalNameZh:      f.NameZh,
		DisplayNameZh:        displayName,
		NameZh:               displayName,
		NameEn:               derefStr(f.NameEn),
		IsDefault:            f.IsDefault != 0,
		SortOrder:            f.SortOrder,
		Category:             derefStr(f.Category),
		HeightM:              f.HeightM,
		WeightKg:             f.WeightKg,
		IntroducedGeneration: f.IntroducedGeneration,
		PrimaryType:          primary,
		SecondaryType:        secondary,
		Abilities:            abilities,
		BaseStats:            latestStat,
		Images:               imgs,
	}

	if f.RequiredItemID != nil {
		if item, ok := reqItemMap[*f.RequiredItemID]; ok {
			entry.RequiredItem = &RequiredItemInfo{
				ID:       strconv.Itoa(item.ID),
				NameZh:   item.NameZh,
				ImageURL: item.ImageURL,
			}
		}
	}

	if len(statEntries) > 1 {
		sv := make([]FormStatVariant, 0, len(statEntries))
		for _, se := range statEntries {
			sv = append(sv, FormStatVariant{
				Generation:      se.generation,
				GameVersionCode: se.gameVersionCode,
				BaseStats:       se.stats,
			})
		}
		entry.StatVariants = sv
	}
	if len(typeEntries) > 1 {
		tv := make([]FormTypeVariant, 0, len(typeEntries))
		for _, te := range typeEntries {
			p, sc := splitPrimarySecondary(te.types)
			tv = append(tv, FormTypeVariant{
				Generation:      te.generation,
				GameVersionCode: te.gameVersionCode,
				PrimaryType:     p,
				SecondaryType:   sc,
			})
		}
		entry.TypeVariants = tv
	}
	if len(abEntries) > 1 {
		av := make([]FormAbilityVariant, 0, len(abEntries))
		for _, ae := range abEntries {
			av = append(av, FormAbilityVariant{
				Generation:      ae.generation,
				GameVersionCode: ae.gameVersionCode,
				Abilities:       ae.abilities,
			})
		}
		entry.AbilityVariants = av
	}
	return entry
}

func (s *Service) buildPokemonForms(ctx context.Context, pokemonID int, allowedFormIDs map[int]bool) ([]PokemonFormEntry, error) {
	allForms, err := s.store.ListFormsByPokemonID(ctx, pokemonID, false)
	if err != nil {
		return nil, err
	}

	var fRows []store.PokemonFormModel
	var reqItemIDs []int
	for _, r := range allForms {
		if allowedFormIDs != nil && !allowedFormIDs[r.ID] {
			continue
		}
		if r.RequiredItemID != nil {
			reqItemIDs = append(reqItemIDs, *r.RequiredItemID)
		}
		fRows = append(fRows, r)
	}
	if len(fRows) == 0 {
		return nil, nil
	}

	reqItemMap, err := s.itemMapByID(ctx, reqItemIDs)
	if err != nil {
		return nil, err
	}

	formIDs := make([]int, len(fRows))
	for i, f := range fRows {
		formIDs[i] = f.ID
	}

	fsMap, err := s.loadFormStatsMap(ctx, formIDs)
	if err != nil {
		return nil, err
	}
	ftMap, err := s.loadFormTypesMap(ctx, formIDs)
	if err != nil {
		return nil, err
	}
	faMap, err := s.loadFormAbilitiesMap(ctx, formIDs)
	if err != nil {
		return nil, err
	}
	fiMap, err := s.loadFormImagesMap(ctx, formIDs)
	if err != nil {
		return nil, err
	}

	result := make([]PokemonFormEntry, 0, len(fRows))
	for _, f := range fRows {
		result = append(result, assemblePokemonFormEntry(f, fsMap[f.ID], ftMap[f.ID], faMap[f.ID], fiMap[f.ID], reqItemMap))
	}
	return result, nil
}

func buildBaseDetail(row *store.PokemonModel, forms []PokemonFormEntry) PokemonSummaryDetail {
	var defForm *PokemonFormEntry
	for i := range forms {
		if forms[i].IsDefault {
			defForm = &forms[i]
			break
		}
	}
	if defForm == nil && len(forms) > 0 {
		defForm = &forms[0]
	}

	abilities := make([]string, 0)
	var hidden string
	var primary, secondary string
	var baseStats *StatBlock
	var img, shinyImg *ImageAsset
	if defForm != nil {
		primary = defForm.PrimaryType
		secondary = defForm.SecondaryType
		baseStats = defForm.BaseStats
		for _, a := range defForm.Abilities {
			if a.IsHidden {
				if hidden == "" {
					hidden = a.NameZh
				}
			} else {
				abilities = append(abilities, a.NameZh)
			}
		}
		if v, ok := defForm.Images["official"]; ok {
			vv := v
			img = &vv
		}
		if v, ok := defForm.Images["shinyOfficial"]; ok {
			vv := v
			shinyImg = &vv
		} else if v, ok := defForm.Images["shinySprite"]; ok {
			vv := v
			shinyImg = &vv
		} else if v, ok := defForm.Images["shiny"]; ok {
			vv := v
			shinyImg = &vv
		}
	}
	if forms == nil {
		forms = make([]PokemonFormEntry, 0)
	}
	category := derefStr(row.Category)
	heightM := row.HeightM
	weightKg := row.WeightKg
	if defForm != nil {
		if defForm.Category != "" {
			category = defForm.Category
		}
		if defForm.HeightM != nil {
			heightM = defForm.HeightM
		}
		if defForm.WeightKg != nil {
			weightKg = defForm.WeightKg
		}
	}
	return PokemonSummaryDetail{
		ID:            row.ID,
		DexNumber:     row.ID,
		NameZh:        row.NameZh,
		NameJa:        derefStr(row.NameJa),
		NameEn:        derefStr(row.NameEn),
		PrimaryType:   primary,
		SecondaryType: secondary,
		Abilities:     abilities,
		HiddenAbility: hidden,
		BaseStats:     baseStats,
		Image:         img,
		ShinyImage:    shinyImg,
		Category:      category,
		HeightM:       heightM,
		WeightKg:      weightKg,
		Forms:         forms,
		Source:        buildSourceMetaPtr(row.SourceURL, row.SourceTitle, row.SourceFetchedAt),
	}
}

func (s *Service) GetPokemonSummary(ctx context.Context, idOrName string, championsSeasonID *int) (*PokemonSummaryDetail, error) {
	row, err := s.store.FindPokemonByIDOrName(ctx, idOrName)
	if err != nil || row == nil {
		return nil, err
	}
	var allowed map[int]bool
	if championsSeasonID != nil {
		allowed, err = s.championRegulationPokemonFormIDs(ctx, *championsSeasonID, row.ID)
		if err != nil {
			return nil, err
		}
		if len(allowed) == 0 {
			return nil, nil
		}
	}
	forms, err := s.buildPokemonForms(ctx, row.ID, allowed)
	if err != nil {
		return nil, err
	}
	detail := buildBaseDetail(row, forms)
	return &detail, nil
}

func (s *Service) GetPokemon(ctx context.Context, idOrName string, championsSeasonID *int) (*PokemonEntry, error) {
	summary, err := s.GetPokemonSummary(ctx, idOrName, championsSeasonID)
	if err != nil || summary == nil {
		return nil, err
	}
	evo, err := s.GetPokemonEvolution(ctx, summary.ID)
	if err != nil {
		return nil, err
	}
	return &PokemonEntry{
		PokemonSummaryDetail: *summary,
		EvolutionChain:       evo,
	}, nil
}
