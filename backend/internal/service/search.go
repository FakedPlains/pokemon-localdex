package service

import (
	"context"
	"fmt"
	"strings"
)

// ── Cross-Entity Search DTOs ──

type GlobalSearchResultItem struct {
	ID       int      `json:"id"`
	NameZh   string   `json:"nameZh"`
	NameEn   string   `json:"nameEn,omitempty"`
	Subtitle string   `json:"subtitle,omitempty"`
	Image    string   `json:"image,omitempty"`
	Types    []string `json:"types,omitempty"`
}

type GlobalSearchResults struct {
	Pokemon      []GlobalSearchResultItem `json:"pokemon"`
	Moves        []GlobalSearchResultItem `json:"moves"`
	Abilities    []GlobalSearchResultItem `json:"abilities"`
	Items        []GlobalSearchResultItem `json:"items"`
	FieldEffects []GlobalSearchResultItem `json:"fieldEffects"`
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

func (s *Service) GlobalSearch(ctx context.Context, query string, limit int) (GlobalSearchResults, error) {
	if limit <= 0 {
		limit = 5
	}
	cacheKey := fmt.Sprintf("search:%d:%s", limit, strings.ToLower(strings.TrimSpace(query)))
	if cached, ok := s.searchCache.Get(cacheKey); ok {
		return cached, nil
	}
	res := GlobalSearchResults{
		Pokemon:      make([]GlobalSearchResultItem, 0),
		Moves:        make([]GlobalSearchResultItem, 0),
		Abilities:    make([]GlobalSearchResultItem, 0),
		Items:        make([]GlobalSearchResultItem, 0),
		FieldEffects: make([]GlobalSearchResultItem, 0),
	}

	// 1. Pokemon
	pRows, err := s.store.SearchPokemon(ctx, query, limit)
	if err != nil {
		return res, err
	}
	if len(pRows) > 0 {
		pIDs := make([]int, len(pRows))
		for i, p := range pRows {
			pIDs[i] = p.ID
		}
		forms, err := s.store.FindDefaultTypeFormsByPokemonIDs(ctx, pIDs)
		if err != nil {
			return res, err
		}
		defFormByPoke := make(map[int]int, len(forms))
		formIDs := make([]int, 0, len(forms))
		for _, f := range forms {
			if _, exists := defFormByPoke[f.PokemonID]; !exists {
				defFormByPoke[f.PokemonID] = f.ID
				formIDs = append(formIDs, f.ID)
			}
		}

		typeMap, err := s.currentFormTypesMap(ctx, formIDs)
		if err != nil {
			return res, err
		}
		imgMap, err := s.officialImagesMap(ctx, formIDs)
		if err != nil {
			return res, err
		}

		for _, p := range pRows {
			fid, ok := defFormByPoke[p.ID]
			if !ok {
				continue
			}
			types := typeMap[fid]
			if types == nil {
				types = make([]string, 0)
			}
			var imgURL string
			if img := imgMap[fid]; img != nil {
				imgURL = img.URL
			}
			res.Pokemon = append(res.Pokemon, GlobalSearchResultItem{
				ID:       p.ID,
				NameZh:   p.NameZh,
				NameEn:   derefStr(p.NameEn),
				Subtitle: fmt.Sprintf("#%04d", p.ID),
				Image:    imgURL,
				Types:    types,
			})
		}
	}

	// 2. Moves
	mRows, err := s.store.SearchMoves(ctx, query, limit)
	if err != nil {
		return res, err
	}
	for _, m := range mRows {
		var sub []string
		if t := derefStr(m.TypeName); t != "" {
			sub = append(sub, t)
		}
		if c := derefStr(m.Category); c != "" {
			sub = append(sub, c)
		}
		if m.Power != nil && *m.Power != 0 {
			sub = append(sub, fmt.Sprintf("威力%d", *m.Power))
		}
		res.Moves = append(res.Moves, GlobalSearchResultItem{
			ID:       m.ID,
			NameZh:   m.NameZh,
			NameEn:   derefStr(m.NameEn),
			Subtitle: strings.Join(sub, " · "),
		})
	}

	// 3. Abilities
	aRows, err := s.store.SearchAbilities(ctx, query, limit)
	if err != nil {
		return res, err
	}
	for _, a := range aRows {
		res.Abilities = append(res.Abilities, GlobalSearchResultItem{
			ID:       a.ID,
			NameZh:   a.NameZh,
			NameEn:   derefStr(a.NameEn),
			Subtitle: truncateRunes(derefStr(a.Description), 30),
		})
	}

	// 4. Items
	iRows, err := s.store.SearchItems(ctx, query, limit)
	if err != nil {
		return res, err
	}
	for _, it := range iRows {
		res.Items = append(res.Items, GlobalSearchResultItem{
			ID:       it.ID,
			NameZh:   it.NameZh,
			NameEn:   derefStr(it.NameEn),
			Subtitle: truncateRunes(derefStr(it.EffectSummary), 30),
			Image:    derefStr(it.ImageURL),
		})
	}

	// 5. Field Effects
	feRows, err := s.store.SearchFieldEffects(ctx, query, limit)
	if err != nil {
		return res, err
	}
	for _, fe := range feRows {
		var sub []string
		if label := fieldEffectKindLabels[fe.Kind]; label != "" {
			sub = append(sub, label)
		}
		if d := derefStr(fe.Description); d != "" {
			sub = append(sub, truncateRunes(d, 25))
		}
		res.FieldEffects = append(res.FieldEffects, GlobalSearchResultItem{
			ID:       fe.ID,
			NameZh:   fe.NameZh,
			NameEn:   derefStr(fe.NameEn),
			Subtitle: strings.Join(sub, " · "),
		})
	}

	s.searchCache.Set(cacheKey, res)
	return res, nil
}
