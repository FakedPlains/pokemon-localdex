package service

import (
	"context"
)

// ── Evolution DTOs ──

type EvolutionStep struct {
	FromPokemonID *int        `json:"fromPokemonId,omitempty"`
	FromNameZh    string      `json:"fromNameZh,omitempty"`
	FromFormID    *int        `json:"fromFormId,omitempty"`
	ToPokemonID   int         `json:"toPokemonId"`
	ToNameZh      string      `json:"toNameZh"`
	ToFormID      *int        `json:"toFormId,omitempty"`
	ToFormName    string      `json:"toFormName,omitempty"`
	Stage         int         `json:"stage"`
	Method        string      `json:"method,omitempty"`
	Condition     string      `json:"condition,omitempty"`
	Item          string      `json:"item,omitempty"`
	Level         *int        `json:"level,omitempty"`
	ToTypes       []string    `json:"toTypes,omitempty"`
	ToImage       *ImageAsset `json:"toImage,omitempty"`
}

func (s *Service) GetPokemonEvolution(ctx context.Context, pokemonID int) ([]EvolutionStep, error) {
	chainID, found, err := s.store.FindEvolutionChainID(ctx, pokemonID)
	if err != nil {
		return nil, err
	}
	if !found {
		return make([]EvolutionStep, 0), nil
	}

	steps, err := s.store.ListEvolutionStepsByChainID(ctx, chainID)
	if err != nil {
		return nil, err
	}
	if len(steps) == 0 {
		return make([]EvolutionStep, 0), nil
	}

	var pids, toFormIDs []int
	for _, st := range steps {
		pids = append(pids, st.ToPokemonID)
		if st.FromPokemonID != nil {
			pids = append(pids, *st.FromPokemonID)
		}
		if st.ToFormID != nil {
			toFormIDs = append(toFormIDs, *st.ToFormID)
		}
	}

	pokeMap, err := s.pokemonMapByID(ctx, pids)
	if err != nil {
		return nil, err
	}
	defForms, err := s.defaultFormMapByPokemon(ctx, pids)
	if err != nil {
		return nil, err
	}
	formMap, err := s.formMapByID(ctx, toFormIDs)
	if err != nil {
		return nil, err
	}

	targetFormIDs := make([]int, 0, len(toFormIDs)+len(defForms))
	targetFormIDs = append(targetFormIDs, toFormIDs...)
	for _, df := range defForms {
		targetFormIDs = append(targetFormIDs, df.ID)
	}
	typeMap, err := s.currentFormTypesMap(ctx, targetFormIDs)
	if err != nil {
		return nil, err
	}
	imgMap, err := s.officialImagesMap(ctx, targetFormIDs)
	if err != nil {
		return nil, err
	}

	out := make([]EvolutionStep, 0, len(steps))
	for _, st := range steps {
		step := EvolutionStep{
			FromPokemonID: st.FromPokemonID,
			FromFormID:    st.FromFormID,
			ToPokemonID:   st.ToPokemonID,
			ToFormID:      st.ToFormID,
			Stage:         st.Stage,
			Method:        derefStr(st.EvolutionMethod),
			Condition:     derefStr(st.EvolutionCondition),
			Item:          derefStr(st.EvolutionItem),
			Level:         st.EvolutionLevel,
		}
		if st.FromPokemonID != nil {
			if p, ok := pokeMap[*st.FromPokemonID]; ok {
				step.FromNameZh = p.NameZh
			}
		}
		if p, ok := pokeMap[st.ToPokemonID]; ok {
			step.ToNameZh = p.NameZh
		}

		var resolvedFID int
		if st.ToFormID != nil {
			resolvedFID = *st.ToFormID
			if f, ok := formMap[*st.ToFormID]; ok && !f.IsDefault {
				if f.DisplayNameZh != "" {
					step.ToFormName = f.DisplayNameZh
				} else {
					step.ToFormName = f.NameZh
				}
			}
		} else if df, ok := defForms[st.ToPokemonID]; ok {
			resolvedFID = df.ID
		}
		if resolvedFID > 0 {
			if types := typeMap[resolvedFID]; len(types) > 0 {
				step.ToTypes = types
			}
			step.ToImage = imgMap[resolvedFID]
		}
		out = append(out, step)
	}
	return out, nil
}
