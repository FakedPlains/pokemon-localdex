package service

import (
	"context"
	"strings"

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

	var steps []store.EvolutionChainModel
	if found {
		dbSteps, err := s.store.ListEvolutionStepsByChainID(ctx, chainID)
		if err != nil {
			return nil, err
		}
		// Filter out any legacy persisted synthetic form-change rows (safe during rolling deploy
		// before migration 003 runs) because form changes are derived dynamically below.
		steps = make([]store.EvolutionChainModel, 0, len(dbSteps))
		for _, st := range dbSteps {
			if st.FromPokemonID != nil && *st.FromPokemonID == st.ToPokemonID {
				continue
			}
			if isSyntheticFormChangeMethod(derefStr(st.EvolutionMethod)) {
				continue
			}
			steps = append(steps, st)
		}
	}

	// Collect all species IDs in the evolution family in deterministic order; standalone species
	// without evolution_chains rows (e.g. Mewtwo, Rayquaza, Necrozma) still assemble form changes.
	familyPIDs := collectEvolutionFamilyPIDs(pokemonID, steps)

	pokeMap, err := s.pokemonMapByID(ctx, familyPIDs)
	if err != nil {
		return nil, err
	}
	allForms, err := s.store.ListFormsByPokemonIDs(ctx, familyPIDs)
	if err != nil {
		return nil, err
	}

	defForms := make(map[int]formBasicRow, len(familyPIDs))
	formMap := make(map[int]formBasicRow, len(allForms))
	formsByPID := make(map[int][]store.PokemonFormModel, len(familyPIDs))
	var reqItemIDs []int
	for _, f := range allForms {
		formsByPID[f.PokemonID] = append(formsByPID[f.PokemonID], f)
		row := formBasicRow{
			ID:            f.ID,
			PokemonID:     f.PokemonID,
			FormType:      f.FormType,
			FormCategory:  f.FormCategory,
			NameZh:        f.NameZh,
			DisplayNameZh: derefStr(f.DisplayNameZh),
			IsDefault:     f.IsDefault != 0,
			SortOrder:     f.SortOrder,
		}
		formMap[f.ID] = row
		if row.IsDefault {
			if _, exists := defForms[f.PokemonID]; !exists {
				defForms[f.PokemonID] = row
			}
		}
		if f.IsDefault == 0 && f.RequiredItemID != nil && *f.RequiredItemID > 0 {
			reqItemIDs = append(reqItemIDs, *f.RequiredItemID)
		}
	}

	var itemMap map[int]itemBasicRow
	if len(reqItemIDs) > 0 {
		itemMap, err = s.itemMapByID(ctx, reqItemIDs)
		if err != nil {
			return nil, err
		}
	}

	fcSteps := deriveDynamicFormChangeSteps(familyPIDs, steps, pokeMap, defForms, formMap, formsByPID, itemMap)
	allSteps := make([]store.EvolutionChainModel, 0, len(steps)+len(fcSteps))
	allSteps = append(allSteps, steps...)
	allSteps = append(allSteps, fcSteps...)
	if len(allSteps) == 0 {
		return make([]EvolutionStep, 0), nil
	}

	// Only load types and official images for forms actually referenced by the assembled chain.
	targetFormIDs := make([]int, 0, len(allSteps)*2)
	for _, st := range allSteps {
		if st.FromFormID != nil && *st.FromFormID > 0 {
			targetFormIDs = append(targetFormIDs, *st.FromFormID)
		} else if st.FromPokemonID != nil {
			if df, ok := defForms[*st.FromPokemonID]; ok {
				targetFormIDs = append(targetFormIDs, df.ID)
			}
		}
		if st.ToFormID != nil && *st.ToFormID > 0 {
			targetFormIDs = append(targetFormIDs, *st.ToFormID)
		} else if df, ok := defForms[st.ToPokemonID]; ok {
			targetFormIDs = append(targetFormIDs, df.ID)
		}
	}

	typeMap, err := s.currentFormTypesMap(ctx, targetFormIDs)
	if err != nil {
		return nil, err
	}
	imgMap, err := s.officialImagesMap(ctx, targetFormIDs)
	if err != nil {
		return nil, err
	}

	return assembleEvolutionSteps(allSteps, pokeMap, defForms, formMap, typeMap, imgMap), nil
}

func collectEvolutionFamilyPIDs(pokemonID int, steps []store.EvolutionChainModel) []int {
	seen := make(map[int]bool, len(steps)*2+1)
	out := make([]int, 0, len(steps)*2+1)
	add := func(pid int) {
		if pid > 0 && !seen[pid] {
			seen[pid] = true
			out = append(out, pid)
		}
	}
	for _, st := range steps {
		if st.FromPokemonID != nil {
			add(*st.FromPokemonID)
		}
		add(st.ToPokemonID)
	}
	add(pokemonID)
	return out
}

// ── Dynamic Form-Change Edge Derivation (Mega / G-Max / Primal / Fusion / Ultra Burst) ──

var skipDynamicFormChangeCategories = map[string]bool{
	"default":        true,
	"regional-alola": true,
	"regional-galar": true,
	"regional-hisui": true,
	"regional-paldea": true,
	"terastal":       true,
}

func isSyntheticFormChangeMethod(method string) bool {
	switch strings.ToLower(strings.TrimSpace(method)) {
	case "mega", "gigantamax", "primal", "fusion", "ultra-burst":
		return true
	default:
		return false
	}
}

// deriveDynamicFormChangeSteps generates Mega / Gigantamax / Primal / Fusion / Ultra-Burst
// transition edges directly from pokemon_forms + items for every species in the family.
// Stage is computed as parentStage + 1 so both Web and Miniprogram render form changes as
// child branches rather than stage=0 roots.
func deriveDynamicFormChangeSteps(
	familyPIDs []int,
	speciesSteps []store.EvolutionChainModel,
	pokeMap map[int]pokemonBasicRow,
	defForms map[int]formBasicRow,
	formMap map[int]formBasicRow,
	formsByPID map[int][]store.PokemonFormModel,
	itemMap map[int]itemBasicRow,
) []store.EvolutionChainModel {
	stageByNode := make(map[evoNodeKey]int, len(speciesSteps))
	stageByPID := make(map[int]int, len(familyPIDs))
	for _, st := range speciesSteps {
		toKey := canonicalEvoNodeKey(st.ToPokemonID, st.ToFormID, defForms, formMap)
		if st.Stage > stageByNode[toKey] {
			stageByNode[toKey] = st.Stage
		}
		if st.Stage > stageByPID[st.ToPokemonID] {
			stageByPID[st.ToPokemonID] = st.Stage
		}
	}

	var out []store.EvolutionChainModel
	for _, pid := range familyPIDs {
		forms := formsByPID[pid]
		if len(forms) == 0 {
			continue
		}
		pokeName := pokeMap[pid].NameZh
		for _, f := range forms {
			if f.IsDefault == 1 || skipDynamicFormChangeCategories[f.FormCategory] {
				continue
			}
			formName := derefStr(f.DisplayNameZh)
			if formName == "" {
				formName = f.NameZh
			}
			method := classifyFormChangeMethod(f.FormCategory, formName, pokeName)
			if method == "" {
				continue
			}
			itemName := ""
			if f.RequiredItemID != nil {
				if it, ok := itemMap[*f.RequiredItemID]; ok {
					itemName = it.NameZh
				}
			}
			cond := buildFormChangeCondition(method, formName, itemName)
			fromPID := pid
			fromFormID := resolveFormChangeBaseFormID(f, forms)
			toFormID := f.ID

			fromKey := canonicalEvoNodeKey(pid, fromFormID, defForms, formMap)
			baseStage, ok := stageByNode[fromKey]
			if !ok && fromFormID == nil {
				baseStage = stageByPID[pid]
			}

			out = append(out, store.EvolutionChainModel{
				FromPokemonID:      &fromPID,
				ToPokemonID:        pid,
				FromFormID:         fromFormID,
				ToFormID:           &toFormID,
				Stage:              baseStage + 1,
				EvolutionMethod:    strPtrOrNil(method),
				EvolutionCondition: strPtrOrNil(cond),
				EvolutionItem:      strPtrOrNil(itemName),
			})
		}
	}
	return out
}

// resolveFormChangeBaseFormID matches posture/style-specific Mega or G-Max forms (e.g. Urshifu
// rapid-strike-gmax -> rapid-strike, Tatsugiri droopy-mega -> droopy) back to their non-default
// base form. Standard Megas/G-Max return nil so they attach to the species' canonical default node.
func resolveFormChangeBaseFormID(target store.PokemonFormModel, speciesForms []store.PokemonFormModel) *int {
	ft := strings.ToLower(strings.TrimSpace(target.FormType))
	var basePrefix string
	switch {
	case strings.HasSuffix(ft, "-mega"):
		basePrefix = strings.TrimSuffix(ft, "-mega")
	case strings.HasSuffix(ft, "-gmax"):
		basePrefix = strings.TrimSuffix(ft, "-gmax")
	default:
		return nil
	}
	if basePrefix == "" {
		return nil
	}
	for _, cand := range speciesForms {
		if cand.ID == target.ID {
			continue
		}
		if strings.ToLower(strings.TrimSpace(cand.FormType)) == basePrefix {
			if cand.IsDefault != 0 {
				return nil
			}
			id := cand.ID
			return &id
		}
	}
	return nil
}

func classifyFormChangeMethod(formCategory, formName, pokemonName string) string {
	switch formCategory {
	case "mega":
		return "mega"
	case "gigantamax":
		return "gigantamax"
	case "alternate", "primal":
		if strings.Contains(formName, "原始") || formCategory == "primal" {
			return "primal"
		}
		if strings.Contains(formName, "究极") && strings.Contains(pokemonName, "奈克洛兹玛") {
			return "ultra-burst"
		}
		fusions := []struct {
			poke string
			kws  []string
		}{
			{"酋雷姆", []string{"暗黑", "焰白"}},
			{"奈克洛兹玛", []string{"黄昏之鬃", "拂晓之翼"}},
			{"蕾冠王", []string{"骑白马", "骑黑马"}},
		}
		for _, fc := range fusions {
			if strings.Contains(pokemonName, fc.poke) {
				for _, kw := range fc.kws {
					if strings.Contains(formName, kw) {
						return "fusion"
					}
				}
			}
		}
	}
	return ""
}

func buildFormChangeCondition(method, formName, itemName string) string {
	switch method {
	case "mega":
		if itemName != "" {
			return "携带 " + itemName + " 进行超级进化"
		}
		return "超级进化"
	case "gigantamax":
		return "超极巨化"
	case "primal":
		if itemName != "" {
			return "携带 " + itemName + " 原始回归"
		}
		return "原始回归"
	case "fusion":
		return "合体变为 " + formName
	case "ultra-burst":
		return "究极爆发"
	default:
		return formName
	}
}

func strPtrOrNil(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	v := s
	return &v
}

// ── Graph Enrichment & Stage-0 Root Synthesis ──

type evoNodeKey struct {
	pokemonID int
	formID    int // 0 represents the species' default form so (pid, nil) and (pid, defaultFormID) unify.
}

// canonicalEvoNodeKey collapses explicit default form IDs onto formID=0 so stage-0 root synthesis
// matches main-chain nodes without creating duplicates.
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
