package service

import (
	"context"

	"github.com/fakedplains/pokemon-localdex/internal/store"
)

// ── Evolution DTOs ──

type EvolutionStep struct {
	FromPokemonID *int        `json:"fromPokemonId,omitempty"`
	FromNameZh    string      `json:"fromNameZh,omitempty"`
	FromFormID    *int        `json:"fromFormId,omitempty"`
	FromFormName  string      `json:"fromFormName,omitempty"`
	FromTypes     []string    `json:"fromTypes,omitempty"`
	FromImage     *ImageAsset `json:"fromImage,omitempty"`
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

	var pids, explicitFormIDs []int
	for _, st := range steps {
		pids = append(pids, st.ToPokemonID)
		if st.FromPokemonID != nil {
			pids = append(pids, *st.FromPokemonID)
		}
		if st.FromFormID != nil {
			explicitFormIDs = append(explicitFormIDs, *st.FromFormID)
		}
		if st.ToFormID != nil {
			explicitFormIDs = append(explicitFormIDs, *st.ToFormID)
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
	formMap, err := s.formMapByID(ctx, explicitFormIDs)
	if err != nil {
		return nil, err
	}

	targetFormIDs := make([]int, 0, len(explicitFormIDs)+len(defForms))
	targetFormIDs = append(targetFormIDs, explicitFormIDs...)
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

	return assembleEvolutionSteps(steps, pokeMap, defForms, formMap, typeMap, imgMap), nil
}

type evoNodeKey struct {
	pokemonID int
	formID    int // 0 represents the species' default form so (pid, nil) and (pid, defaultFormID) unify.
}

// canonicalEvoNodeKey collapses explicit default form IDs (commonly stored on Mega/Gmax edges)
// onto formID=0 so stage-0 root synthesis matches main-chain nodes without creating duplicates.
func canonicalEvoNodeKey(
	pokemonID int,
	formID *int,
	defForms map[int]formBasicRow,
	formMap map[int]formBasicRow,
) evoNodeKey {
	if formID == nil || *formID <= 0 {
		return evoNodeKey{pokemonID: pokemonID, formID: 0}
	}
	if df, ok := defForms[pokemonID]; ok && df.ID == *formID {
		return evoNodeKey{pokemonID: pokemonID, formID: 0}
	}
	if f, ok := formMap[*formID]; ok && f.IsDefault {
		return evoNodeKey{pokemonID: pokemonID, formID: 0}
	}
	return evoNodeKey{pokemonID: pokemonID, formID: *formID}
}

func resolveEvoNodeDisplay(
	pokemonID int,
	formID *int,
	defForms map[int]formBasicRow,
	formMap map[int]formBasicRow,
	typeMap map[int][]string,
	imgMap map[int]*ImageAsset,
) (formName string, types []string, img *ImageAsset) {
	var resolvedFID int
	if formID != nil && *formID > 0 {
		resolvedFID = *formID
		if f, ok := formMap[*formID]; ok && !f.IsDefault {
			if f.DisplayNameZh != "" {
				formName = f.DisplayNameZh
			} else {
				formName = f.NameZh
			}
		}
	} else if df, ok := defForms[pokemonID]; ok {
		resolvedFID = df.ID
	}
	if resolvedFID > 0 {
		if ts := typeMap[resolvedFID]; len(ts) > 0 {
			types = ts
		}
		img = imgMap[resolvedFID]
	}
	return formName, types, img
}

// assembleEvolutionSteps enriches both endpoints (from/to) with form names, types, and official
// images, and prepends synthesized stage=0 root entries for chains stored as edges only.
func assembleEvolutionSteps(
	steps []store.EvolutionChainModel,
	pokeMap map[int]pokemonBasicRow,
	defForms map[int]formBasicRow,
	formMap map[int]formBasicRow,
	typeMap map[int][]string,
	imgMap map[int]*ImageAsset,
) []EvolutionStep {
	incoming := make(map[evoNodeKey]bool, len(steps))
	explicitRoots := make(map[evoNodeKey]bool)

	for _, st := range steps {
		toKey := canonicalEvoNodeKey(st.ToPokemonID, st.ToFormID, defForms, formMap)
		if st.FromPokemonID == nil {
			explicitRoots[toKey] = true
		} else {
			incoming[toKey] = true
		}
	}

	var synthesizedRoots []EvolutionStep
	seenSynthRoots := make(map[evoNodeKey]bool)

	edges := make([]EvolutionStep, 0, len(steps))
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
			fromPID := *st.FromPokemonID
			if p, ok := pokeMap[fromPID]; ok {
				step.FromNameZh = p.NameZh
			}
			step.FromFormName, step.FromTypes, step.FromImage = resolveEvoNodeDisplay(
				fromPID, st.FromFormID, defForms, formMap, typeMap, imgMap,
			)

			// Synthesize a stage=0 root node for any chain start that lacks an explicit root row.
			fromKey := canonicalEvoNodeKey(fromPID, st.FromFormID, defForms, formMap)
			if !incoming[fromKey] && !explicitRoots[fromKey] && !seenSynthRoots[fromKey] {
				seenSynthRoots[fromKey] = true
				var rootFormID *int
				if fromKey.formID > 0 {
					fid := fromKey.formID
					rootFormID = &fid
				}
				synthesizedRoots = append(synthesizedRoots, EvolutionStep{
					ToPokemonID: fromPID,
					ToNameZh:    step.FromNameZh,
					ToFormID:    rootFormID,
					ToFormName:  step.FromFormName,
					Stage:       0,
					ToTypes:     step.FromTypes,
					ToImage:     step.FromImage,
				})
			}
		}
		if p, ok := pokeMap[st.ToPokemonID]; ok {
			step.ToNameZh = p.NameZh
		}
		step.ToFormName, step.ToTypes, step.ToImage = resolveEvoNodeDisplay(
			st.ToPokemonID, st.ToFormID, defForms, formMap, typeMap, imgMap,
		)
		edges = append(edges, step)
	}

	if len(synthesizedRoots) == 0 {
		return edges
	}
	out := make([]EvolutionStep, 0, len(synthesizedRoots)+len(edges))
	out = append(out, synthesizedRoots...)
	out = append(out, edges...)
	return out
}
