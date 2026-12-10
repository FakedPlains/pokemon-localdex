package service

import (
	"context"
	"strconv"

	"github.com/fakedplains/pokemon-localdex/internal/store"
)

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

	// 1. Stats
	type statEntry struct {
		genStart, genEnd *int
		stats            StatBlock
	}
	statRows, err := s.store.ListFormStatsByFormIDs(ctx, formIDs, false)
	if err != nil {
		return nil, err
	}
	fsMap := make(map[int][]statEntry)
	for _, sr := range statRows {
		fsMap[sr.FormID] = append(fsMap[sr.FormID], statEntry{
			genStart: sr.GenerationStart,
			genEnd:   sr.GenerationEnd,
			stats:    StatBlock{HP: sr.HP, Atk: sr.Atk, Def: sr.Def, SpA: sr.SpA, SpD: sr.SpD, Spe: sr.Spe},
		})
	}

	// 2. Types
	type typeEntry struct {
		genStart, genEnd *int
		types            []string
	}
	typeRows, err := s.store.ListFormTypesByFormIDs(ctx, formIDs, false)
	if err != nil {
		return nil, err
	}
	ftMap := make(map[int][]*typeEntry)
	for _, tr := range typeRows {
		arr := ftMap[tr.FormID]
		var grp *typeEntry
		for _, g := range arr {
			if sameIntPtr(g.genStart, tr.GenerationStart) && sameIntPtr(g.genEnd, tr.GenerationEnd) {
				grp = g
				break
			}
		}
		if grp == nil {
			grp = &typeEntry{genStart: tr.GenerationStart, genEnd: tr.GenerationEnd}
			ftMap[tr.FormID] = append(arr, grp)
		}
		grp.types = append(grp.types, tr.TypeName)
	}

	// 3. Abilities (+ batch ability descriptions)
	type abEntry struct {
		genStart, genEnd *int
		abilities        []FormAbilityItem
	}
	abRows, err := s.store.ListFormAbilitiesByFormIDs(ctx, formIDs, false)
	if err != nil {
		return nil, err
	}
	faMap := make(map[int][]*abEntry)
	var abilityIDs []int
	for _, ar := range abRows {
		if ar.AbilityID != nil {
			abilityIDs = append(abilityIDs, *ar.AbilityID)
		}
		arr := faMap[ar.FormID]
		var grp *abEntry
		for _, g := range arr {
			if sameIntPtr(g.genStart, ar.GenerationStart) && sameIntPtr(g.genEnd, ar.GenerationEnd) {
				grp = g
				break
			}
		}
		if grp == nil {
			grp = &abEntry{genStart: ar.GenerationStart, genEnd: ar.GenerationEnd, abilities: make([]FormAbilityItem, 0, 3)}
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

	// 4. Images
	imgRows, err := s.store.ListFormImagesByFormIDs(ctx, formIDs, "")
	if err != nil {
		return nil, err
	}
	fiMap := make(map[int]map[string]ImageAsset)
	for _, ir := range imgRows {
		if _, ok := fiMap[ir.FormID]; !ok {
			fiMap[ir.FormID] = make(map[string]ImageAsset)
		}
		fiMap[ir.FormID][ir.ImageKind] = ImageAsset{URL: ir.URL, Alt: derefStr(ir.Alt)}
	}

	result := make([]PokemonFormEntry, 0, len(fRows))
	for _, f := range fRows {
		statEntries := fsMap[f.ID]
		var latestStat *StatBlock
		if len(statEntries) > 0 {
			chosen := statEntries[0]
			for _, se := range statEntries {
				if se.genEnd == nil {
					chosen = se
					break
				}
			}
			sb := chosen.stats
			latestStat = &sb
		}

		typeEntries := ftMap[f.ID]
		var primary, secondary string
		if len(typeEntries) > 0 {
			chosen := typeEntries[0]
			for _, te := range typeEntries {
				if te.genEnd == nil {
					chosen = te
					break
				}
			}
			if len(chosen.types) > 0 {
				primary = chosen.types[0]
			}
			if len(chosen.types) > 1 {
				secondary = chosen.types[1]
			}
		}

		abEntries := faMap[f.ID]
		abilities := make([]FormAbilityItem, 0)
		if len(abEntries) > 0 {
			chosen := abEntries[0]
			for _, ae := range abEntries {
				if ae.genEnd == nil {
					chosen = ae
					break
				}
			}
			abilities = chosen.abilities
		}

		imgs := fiMap[f.ID]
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
			ID:              f.ID,
			FormKey:         f.FormType,
			FormType:        f.FormType,
			FormCategory:    formCat,
			CanonicalNameZh: f.NameZh,
			DisplayNameZh:   displayName,
			NameZh:          displayName,
			NameEn:          derefStr(f.NameEn),
			IsDefault:       f.IsDefault != 0,
			SortOrder:       f.SortOrder,
			PrimaryType:     primary,
			SecondaryType:   secondary,
			Abilities:       abilities,
			BaseStats:       latestStat,
			Images:          imgs,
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
					GenerationStart: se.genStart,
					GenerationEnd:   se.genEnd,
					BaseStats:       se.stats,
				})
			}
			entry.StatVariants = sv
		}
		if len(typeEntries) > 1 {
			tv := make([]FormTypeVariant, 0, len(typeEntries))
			for _, te := range typeEntries {
				var p, sc string
				if len(te.types) > 0 {
					p = te.types[0]
				}
				if len(te.types) > 1 {
					sc = te.types[1]
				}
				tv = append(tv, FormTypeVariant{
					GenerationStart: te.genStart,
					GenerationEnd:   te.genEnd,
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
					GenerationStart: ae.genStart,
					GenerationEnd:   ae.genEnd,
					Abilities:       ae.abilities,
				})
			}
			entry.AbilityVariants = av
		}
		result = append(result, entry)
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
		Category:      derefStr(row.Category),
		HeightM:       row.HeightM,
		WeightKg:      row.WeightKg,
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
