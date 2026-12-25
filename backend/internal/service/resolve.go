package service

import (
	"context"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/store"
)

// ── Cross-Entity Resolution DTOs ──

type ResolvePokemonQuery struct {
	Query     string `json:"query,omitempty"`
	PokemonID *int   `json:"pokemonId,omitempty"`
	FormID    *int   `json:"formId,omitempty"`
}

type ResolveEntityQuery struct {
	Query string `json:"query,omitempty"`
	ID    *int   `json:"id,omitempty"`
}

type ResolveNamesRequest struct {
	Pokemon   []ResolvePokemonQuery `json:"pokemon,omitempty"`
	Items     []ResolveEntityQuery  `json:"items,omitempty"`
	Abilities []ResolveEntityQuery  `json:"abilities,omitempty"`
	Moves     []ResolveEntityQuery  `json:"moves,omitempty"`
}

type ResolvedPokemon struct {
	Query         string     `json:"query,omitempty"`
	PokemonID     int        `json:"pokemonId"`
	FormID        int        `json:"formId"`
	FormType      string     `json:"formType,omitempty"`
	FormName      string     `json:"formName,omitempty"`
	NameZh        string     `json:"nameZh"`
	NameEn        string     `json:"nameEn,omitempty"`
	FormNameEn    string     `json:"formNameEn,omitempty"`
	PrimaryType   string     `json:"primaryType,omitempty"`
	SecondaryType string     `json:"secondaryType,omitempty"`
	ImageURL      string     `json:"imageUrl,omitempty"`
	ShinyImageURL string     `json:"shinyImageUrl,omitempty"`
	BaseStats     *StatBlock `json:"baseStats,omitempty"`
}

type ResolvedItem struct {
	Query    string `json:"query,omitempty"`
	ID       int    `json:"id"`
	NameZh   string `json:"nameZh"`
	NameEn   string `json:"nameEn,omitempty"`
	ImageURL string `json:"imageUrl,omitempty"`
}

type ResolvedAbility struct {
	Query  string `json:"query,omitempty"`
	ID     int    `json:"id"`
	NameZh string `json:"nameZh"`
	NameEn string `json:"nameEn,omitempty"`
}

type ResolvedMove struct {
	Query    string `json:"query,omitempty"`
	ID       int    `json:"id"`
	NameZh   string `json:"nameZh"`
	NameEn   string `json:"nameEn,omitempty"`
	Type     string `json:"type,omitempty"`
	Category string `json:"category,omitempty"`
	Power    *int   `json:"power,omitempty"`
}

type ResolveNamesResponse struct {
	Pokemon   []*ResolvedPokemon `json:"pokemon"`
	Items     []*ResolvedItem    `json:"items"`
	Abilities []*ResolvedAbility `json:"abilities"`
	Moves     []*ResolvedMove    `json:"moves"`
}

func normalizeNameKey(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return ""
	}
	replacer := strings.NewReplacer(
		"-", "",
		"_", "",
		" ", "",
		"'", "",
		"’", "",
		".", "",
		":", "",
		"（", "(",
		"）", ")",
	)
	return replacer.Replace(s)
}

func (s *Service) ResolveNames(ctx context.Context, req ResolveNamesRequest) (*ResolveNamesResponse, error) {
	resp := &ResolveNamesResponse{
		Pokemon:   make([]*ResolvedPokemon, len(req.Pokemon)),
		Items:     make([]*ResolvedItem, len(req.Items)),
		Abilities: make([]*ResolvedAbility, len(req.Abilities)),
		Moves:     make([]*ResolvedMove, len(req.Moves)),
	}

	if len(req.Pokemon) > 0 {
		if err := s.resolvePokemonBatch(ctx, req.Pokemon, resp.Pokemon); err != nil {
			return nil, err
		}
	}
	if len(req.Items) > 0 {
		if err := s.resolveItemsBatch(ctx, req.Items, resp.Items); err != nil {
			return nil, err
		}
	}
	if len(req.Abilities) > 0 {
		if err := s.resolveAbilitiesBatch(ctx, req.Abilities, resp.Abilities); err != nil {
			return nil, err
		}
	}
	if len(req.Moves) > 0 {
		if err := s.resolveMovesBatch(ctx, req.Moves, resp.Moves); err != nil {
			return nil, err
		}
	}

	return resp, nil
}

func (s *Service) resolvePokemonBatch(ctx context.Context, queries []ResolvePokemonQuery, out []*ResolvedPokemon) error {
	idOnly := true
	for _, q := range queries {
		if strings.TrimSpace(q.Query) != "" {
			idOnly = false
			break
		}
	}

	var allPokemon []store.PokemonModel
	var allForms []store.PokemonFormModel
	var err error

	if idOnly {
		formIDs := make([]int, 0, len(queries))
		pokeIDs := make([]int, 0, len(queries))
		for _, q := range queries {
			if q.FormID != nil && *q.FormID > 0 {
				formIDs = append(formIDs, *q.FormID)
			}
			if q.PokemonID != nil && *q.PokemonID > 0 {
				pokeIDs = append(pokeIDs, *q.PokemonID)
			}
		}
		if len(formIDs) > 0 {
			rows, err := s.store.FindFormsByIDs(ctx, formIDs)
			if err != nil {
				return err
			}
			allForms = append(allForms, rows...)
			for _, f := range rows {
				pokeIDs = append(pokeIDs, f.PokemonID)
			}
		}
		if len(pokeIDs) > 0 {
			defForms, err := s.store.FindDefaultFormsByPokemonIDs(ctx, pokeIDs)
			if err != nil {
				return err
			}
			allForms = append(allForms, defForms...)
			allPokemon, err = s.store.FindPokemonByIDs(ctx, pokeIDs)
			if err != nil {
				return err
			}
		}
	} else {
		allPokemon, err = s.store.ListAllPokemonForResolve(ctx)
		if err != nil {
			return err
		}
		allForms, err = s.store.ListAllFormsForResolve(ctx)
		if err != nil {
			return err
		}
	}

	pokeByID := make(map[int]store.PokemonModel, len(allPokemon))
	pokeByExact := make(map[string]store.PokemonModel, len(allPokemon)*2)
	pokeByNorm := make(map[string]store.PokemonModel, len(allPokemon)*2)
	for _, p := range allPokemon {
		pokeByID[p.ID] = p
		if p.NameZh != "" {
			pokeByExact[strings.ToLower(p.NameZh)] = p
			pokeByNorm[normalizeNameKey(p.NameZh)] = p
		}
		if en := derefStr(p.NameEn); en != "" {
			pokeByExact[strings.ToLower(en)] = p
			pokeByNorm[normalizeNameKey(en)] = p
		}
	}

	formByID := make(map[int]store.PokemonFormModel, len(allForms))
	defaultFormByPoke := make(map[int]store.PokemonFormModel, len(allPokemon))
	formByExact := make(map[string]store.PokemonFormModel, len(allForms)*3)
	formByNorm := make(map[string]store.PokemonFormModel, len(allForms)*3)
	for _, f := range allForms {
		formByID[f.ID] = f
		if f.IsDefault != 0 {
			if _, exists := defaultFormByPoke[f.PokemonID]; !exists {
				defaultFormByPoke[f.PokemonID] = f
			}
		}
		addFormKey := func(raw string) {
			if raw == "" {
				return
			}
			low := strings.ToLower(strings.TrimSpace(raw))
			if _, exists := formByExact[low]; !exists {
				formByExact[low] = f
			}
			nk := normalizeNameKey(raw)
			if nk != "" {
				if _, exists := formByNorm[nk]; !exists {
					formByNorm[nk] = f
				}
			}
		}
		addFormKey(derefStr(f.NameEn))
		addFormKey(derefStr(f.DisplayNameZh))
		addFormKey(f.NameZh)
	}

	matchedFormIDs := make([]int, 0, len(queries))
	type matchPair struct {
		poke store.PokemonModel
		form store.PokemonFormModel
		ok   bool
	}
	matches := make([]matchPair, len(queries))

	for i, q := range queries {
		var mf store.PokemonFormModel
		var mp store.PokemonModel
		found := false

		if q.FormID != nil && *q.FormID > 0 {
			if f, ok := formByID[*q.FormID]; ok {
				mf = f
				mp = pokeByID[f.PokemonID]
				found = true
			}
		}
		if !found && q.PokemonID != nil && *q.PokemonID > 0 {
			if p, ok := pokeByID[*q.PokemonID]; ok {
				mp = p
				if df, ok := defaultFormByPoke[p.ID]; ok {
					mf = df
				}
				found = true
			}
		}
		if !found && strings.TrimSpace(q.Query) != "" {
			raw := strings.TrimSpace(q.Query)
			low := strings.ToLower(raw)
			nk := normalizeNameKey(raw)

			// 1. Exact form match (handles "Landorus-Therian", "Charizard-Mega-X", "超级喷火龙X", etc.)
			if f, ok := formByExact[low]; ok {
				mf = f
				mp = pokeByID[f.PokemonID]
				found = true
			} else if p, ok := pokeByExact[low]; ok {
				// 2. Exact base pokemon match
				mp = p
				if df, ok := defaultFormByPoke[p.ID]; ok {
					mf = df
				}
				found = true
			} else if f, ok := formByNorm[nk]; ok {
				// 3. Normalized form match
				mf = f
				mp = pokeByID[f.PokemonID]
				found = true
			} else if p, ok := pokeByNorm[nk]; ok {
				// 4. Normalized base pokemon match
				mp = p
				if df, ok := defaultFormByPoke[p.ID]; ok {
					mf = df
				}
				found = true
			} else if idx := strings.Index(raw, "-"); idx > 0 {
				// 5. Fallback: prefix before first hyphen (e.g. "Indeedee-F" -> try base species)
				prefix := strings.TrimSpace(raw[:idx])
				if p, ok := pokeByNorm[normalizeNameKey(prefix)]; ok {
					mp = p
					if df, ok := defaultFormByPoke[p.ID]; ok {
						mf = df
					}
					found = true
				}
			}
		}

		if found && mp.ID > 0 {
			matches[i] = matchPair{poke: mp, form: mf, ok: true}
			if mf.ID > 0 {
				matchedFormIDs = append(matchedFormIDs, mf.ID)
			}
		}
	}

	if len(matchedFormIDs) == 0 {
		return nil
	}

	statsMap, err := s.currentFormStatsMap(ctx, matchedFormIDs)
	if err != nil {
		return err
	}
	imgRows, err := s.store.ListFormImagesByFormIDs(ctx, matchedFormIDs, "")
	if err != nil {
		return err
	}
	formImgs := make(map[int]map[string]string, len(matchedFormIDs))
	for _, ir := range imgRows {
		if _, ok := formImgs[ir.FormID]; !ok {
			formImgs[ir.FormID] = make(map[string]string, 4)
		}
		formImgs[ir.FormID][ir.ImageKind] = ir.URL
	}
	typeMap, err := s.currentFormTypesMap(ctx, matchedFormIDs)
	if err != nil {
		return err
	}

	for i, m := range matches {
		if !m.ok {
			continue
		}
		var primary, secondary, imgURL, shinyImgURL string
		if types := typeMap[m.form.ID]; len(types) > 0 {
			primary = types[0]
			if len(types) > 1 {
				secondary = types[1]
			}
		}
		if imgs := formImgs[m.form.ID]; len(imgs) > 0 {
			if u := imgs["official"]; u != "" {
				imgURL = u
			} else if u := imgs["sprite"]; u != "" {
				imgURL = u
			}
			if u := imgs["shinyOfficial"]; u != "" {
				shinyImgURL = u
			} else if u := imgs["shinySprite"]; u != "" {
				shinyImgURL = u
			} else if u := imgs["shiny"]; u != "" {
				shinyImgURL = u
			}
		}
		formName := derefStr(m.form.DisplayNameZh)
		if formName == "" {
			formName = m.form.NameZh
		}
		out[i] = &ResolvedPokemon{
			Query:         queries[i].Query,
			PokemonID:     m.poke.ID,
			FormID:        m.form.ID,
			FormType:      m.form.FormType,
			FormName:      formName,
			NameZh:        m.poke.NameZh,
			NameEn:        derefStr(m.poke.NameEn),
			FormNameEn:    derefStr(m.form.NameEn),
			PrimaryType:   primary,
			SecondaryType: secondary,
			ImageURL:      imgURL,
			ShinyImageURL: shinyImgURL,
			BaseStats:     statsMap[m.form.ID],
		}
	}

	return nil
}

func (s *Service) resolveItemsBatch(ctx context.Context, queries []ResolveEntityQuery, out []*ResolvedItem) error {
	idOnly := true
	ids := make([]int, 0, len(queries))
	for _, q := range queries {
		if strings.TrimSpace(q.Query) != "" {
			idOnly = false
			break
		}
		if q.ID != nil && *q.ID > 0 {
			ids = append(ids, *q.ID)
		}
	}

	var rows []store.ItemModel
	var err error
	if idOnly {
		if len(ids) == 0 {
			return nil
		}
		rows, err = s.store.FindItemsByIDs(ctx, ids)
	} else {
		rows, err = s.store.ListAllItemsForResolve(ctx)
	}
	if err != nil {
		return err
	}
	byID := make(map[int]store.ItemModel, len(rows))
	byExact := make(map[string]store.ItemModel, len(rows)*2)
	byNorm := make(map[string]store.ItemModel, len(rows)*2)
	for _, r := range rows {
		byID[r.ID] = r
		if r.NameZh != "" {
			byExact[strings.ToLower(r.NameZh)] = r
			byNorm[normalizeNameKey(r.NameZh)] = r
		}
		if en := derefStr(r.NameEn); en != "" {
			byExact[strings.ToLower(en)] = r
			byNorm[normalizeNameKey(en)] = r
		}
	}
	for i, q := range queries {
		var matched store.ItemModel
		ok := false
		if q.ID != nil && *q.ID > 0 {
			matched, ok = byID[*q.ID]
		}
		if !ok && strings.TrimSpace(q.Query) != "" {
			raw := strings.TrimSpace(q.Query)
			if m, hit := byExact[strings.ToLower(raw)]; hit {
				matched, ok = m, true
			} else if m, hit := byNorm[normalizeNameKey(raw)]; hit {
				matched, ok = m, true
			}
		}
		if ok {
			out[i] = &ResolvedItem{
				Query:    q.Query,
				ID:       matched.ID,
				NameZh:   matched.NameZh,
				NameEn:   derefStr(matched.NameEn),
				ImageURL: derefStr(matched.ImageURL),
			}
		}
	}
	return nil
}

func (s *Service) resolveAbilitiesBatch(ctx context.Context, queries []ResolveEntityQuery, out []*ResolvedAbility) error {
	idOnly := true
	ids := make([]int, 0, len(queries))
	for _, q := range queries {
		if strings.TrimSpace(q.Query) != "" {
			idOnly = false
			break
		}
		if q.ID != nil && *q.ID > 0 {
			ids = append(ids, *q.ID)
		}
	}

	var rows []store.AbilityModel
	var err error
	if idOnly {
		if len(ids) == 0 {
			return nil
		}
		rows, err = s.store.FindAbilitiesByIDs(ctx, ids)
	} else {
		rows, err = s.store.ListAllAbilitiesForResolve(ctx)
	}
	if err != nil {
		return err
	}
	byID := make(map[int]store.AbilityModel, len(rows))
	byExact := make(map[string]store.AbilityModel, len(rows)*2)
	byNorm := make(map[string]store.AbilityModel, len(rows)*2)
	for _, r := range rows {
		byID[r.ID] = r
		if r.NameZh != "" {
			byExact[strings.ToLower(r.NameZh)] = r
			byNorm[normalizeNameKey(r.NameZh)] = r
		}
		if en := derefStr(r.NameEn); en != "" {
			byExact[strings.ToLower(en)] = r
			byNorm[normalizeNameKey(en)] = r
		}
	}
	for i, q := range queries {
		var matched store.AbilityModel
		ok := false
		if q.ID != nil && *q.ID > 0 {
			matched, ok = byID[*q.ID]
		}
		if !ok && strings.TrimSpace(q.Query) != "" {
			raw := strings.TrimSpace(q.Query)
			if m, hit := byExact[strings.ToLower(raw)]; hit {
				matched, ok = m, true
			} else if m, hit := byNorm[normalizeNameKey(raw)]; hit {
				matched, ok = m, true
			}
		}
		if ok {
			out[i] = &ResolvedAbility{
				Query:  q.Query,
				ID:     matched.ID,
				NameZh: matched.NameZh,
				NameEn: derefStr(matched.NameEn),
			}
		}
	}
	return nil
}

func (s *Service) resolveMovesBatch(ctx context.Context, queries []ResolveEntityQuery, out []*ResolvedMove) error {
	idOnly := true
	ids := make([]int, 0, len(queries))
	for _, q := range queries {
		if strings.TrimSpace(q.Query) != "" {
			idOnly = false
			break
		}
		if q.ID != nil && *q.ID > 0 {
			ids = append(ids, *q.ID)
		}
	}

	var rows []store.MoveModel
	var err error
	if idOnly {
		if len(ids) == 0 {
			return nil
		}
		rows, err = s.store.FindMovesByIDs(ctx, ids)
	} else {
		rows, err = s.store.ListAllMovesForResolve(ctx)
	}
	if err != nil {
		return err
	}
	byID := make(map[int]store.MoveModel, len(rows))
	byExact := make(map[string]store.MoveModel, len(rows)*2)
	byNorm := make(map[string]store.MoveModel, len(rows)*2)
	for _, r := range rows {
		byID[r.ID] = r
		if r.NameZh != "" {
			byExact[strings.ToLower(r.NameZh)] = r
			byNorm[normalizeNameKey(r.NameZh)] = r
		}
		if en := derefStr(r.NameEn); en != "" {
			byExact[strings.ToLower(en)] = r
			byNorm[normalizeNameKey(en)] = r
		}
	}
	for i, q := range queries {
		var matched store.MoveModel
		ok := false
		if q.ID != nil && *q.ID > 0 {
			matched, ok = byID[*q.ID]
		}
		if !ok && strings.TrimSpace(q.Query) != "" {
			raw := strings.TrimSpace(q.Query)
			if m, hit := byExact[strings.ToLower(raw)]; hit {
				matched, ok = m, true
			} else if m, hit := byNorm[normalizeNameKey(raw)]; hit {
				matched, ok = m, true
			}
		}
		if ok {
			out[i] = &ResolvedMove{
				Query:    q.Query,
				ID:       matched.ID,
				NameZh:   matched.NameZh,
				NameEn:   derefStr(matched.NameEn),
				Type:     derefStr(matched.TypeName),
				Category: derefStr(matched.Category),
				Power:    matched.Power,
			}
		}
	}
	return nil
}
