package datasync

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/source/wiki52poke"
	"github.com/fakedplains/pokemon-localdex/internal/store"
	"golang.org/x/text/unicode/norm"
)

// ── Upstream Evolution Source Contract ──

type EvolutionSource interface {
	FetchEvolutionSteps(ctx context.Context, dexNumber int, nameZh, sourceURL string) ([]wiki52poke.EvolutionStep, error)
}

// ── Persistence Contract ──

type EvolutionSyncRepo interface {
	WithTx(ctx context.Context, fn func(tx EvolutionSyncRepo) error) error
	ListAllPokemonForResolve(ctx context.Context) ([]store.PokemonModel, error)
	ListAllPokemonFormsWithMeta(ctx context.Context) ([]store.PokemonFormModel, error)
	ListAllItemsForResolve(ctx context.Context) ([]store.ItemModel, error)
	ReplaceEvolutionChain(ctx context.Context, chainID int, rows []store.EvolutionChainModel) (int, error)
	UpsertFormChangeChainRow(ctx context.Context, row *store.EvolutionChainModel) error
}

type storeEvolutionSyncRepo struct{ *store.Store }

func (r *storeEvolutionSyncRepo) WithTx(ctx context.Context, fn func(tx EvolutionSyncRepo) error) error {
	return r.Store.WithTx(ctx, func(tx *store.Store) error {
		return fn(&storeEvolutionSyncRepo{Store: tx})
	})
}

type EvolutionSyncRequest struct {
	DexNumbers         []int    `json:"dexNumbers,omitempty"`
	Names              []string `json:"names,omitempty"`
	StartDex           int      `json:"startDex,omitempty"`
	EndDex             int      `json:"endDex,omitempty"`
	Limit              int      `json:"limit,omitempty"`
	IncludeFormChanges *bool    `json:"includeFormChanges,omitempty"` // default true
	DryRun             bool     `json:"dryRun,omitempty"`
}

type EvolutionSyncSummary struct {
	DryRun             bool     `json:"dryRun,omitempty"`
	Matched            int      `json:"matched"`
	ChainsUpdated      int      `json:"chainsUpdated"`
	StepsInserted      int      `json:"stepsInserted"`
	SkippedEmpty       int      `json:"skippedEmpty,omitempty"`
	FormChangesUpdated int      `json:"formChangesUpdated"`
	Errors             []string `json:"errors,omitempty"`
}

// EvolutionSyncService synchronizes evolution_chains (species evolutions and synthetic
// mega/gigantamax/primal/fusion/ultra-burst form-change rows) independently.
type EvolutionSyncService struct {
	repo   EvolutionSyncRepo
	source EvolutionSource
	logf   func(format string, args ...any)
}

func NewEvolutionSync(st *store.Store, source EvolutionSource) *EvolutionSyncService {
	return NewEvolutionSyncWithRepo(&storeEvolutionSyncRepo{Store: st}, source)
}

func NewEvolutionSyncWithRepo(repo EvolutionSyncRepo, source EvolutionSource) *EvolutionSyncService {
	return &EvolutionSyncService{
		repo:   repo,
		source: source,
		logf:   log.Printf,
	}
}

// Sync runs one atomic evolution chain synchronization cycle.
func (s *EvolutionSyncService) Sync(ctx context.Context, req EvolutionSyncRequest) (*EvolutionSyncSummary, error) {
	if s.repo == nil || s.source == nil {
		return nil, fmt.Errorf("evolution sync repository and source are required")
	}
	includeFormChanges := req.IncludeFormChanges == nil || *req.IncludeFormChanges
	summary := &EvolutionSyncSummary{DryRun: req.DryRun}

	pokes, err := s.repo.ListAllPokemonForResolve(ctx)
	if err != nil {
		return summary, fmt.Errorf("list pokemon: %w", err)
	}
	forms, err := s.repo.ListAllPokemonFormsWithMeta(ctx)
	if err != nil {
		return summary, fmt.Errorf("list pokemon_forms: %w", err)
	}
	items, err := s.repo.ListAllItemsForResolve(ctx)
	if err != nil {
		return summary, fmt.Errorf("list items: %w", err)
	}

	pokeIDByName := make(map[string]int, len(pokes))
	pokeNameByID := make(map[int]string, len(pokes))
	for _, p := range pokes {
		pokeNameByID[p.ID] = p.NameZh
		pokeIDByName[strings.TrimSpace(norm.NFKC.String(p.NameZh))] = p.ID
	}
	formsByPID := make(map[int][]store.PokemonFormModel, len(pokes))
	defaultFormByPID := make(map[int]int, len(pokes))
	for _, f := range forms {
		formsByPID[f.PokemonID] = append(formsByPID[f.PokemonID], f)
		if f.IsDefault == 1 {
			defaultFormByPID[f.PokemonID] = f.ID
		}
	}
	itemNameByID := make(map[int]string, len(items))
	for _, it := range items {
		itemNameByID[it.ID] = it.NameZh
	}

	targets := filterPokemonModels(pokes, req.DexNumbers, req.Names, req.StartDex, req.EndDex, req.Limit)
	summary.Matched = len(targets)

	targetPIDSet := make(map[int]bool, len(targets))
	for _, p := range targets {
		if err := ctx.Err(); err != nil {
			return summary, err
		}
		targetPIDSet[p.ID] = true
		steps, err := s.source.FetchEvolutionSteps(ctx, p.ID, p.NameZh, derefStr(p.SourceURL))
		if err != nil {
			recordSyncError(s.logf, "EVOLUTION-SYNC", &summary.Errors, fmt.Sprintf("#%d %s: %v", p.ID, p.NameZh, err))
			continue
		}

		rows := make([]store.EvolutionChainModel, 0, len(steps))
		for i, step := range steps {
			toID, ok := pokeIDByName[strings.TrimSpace(norm.NFKC.String(step.ToName))]
			if !ok {
				continue
			}
			var fromID *int
			if step.FromName != "" {
				if fid, ok := pokeIDByName[strings.TrimSpace(norm.NFKC.String(step.FromName))]; ok {
					v := fid
					fromID = &v
				}
			}
			rows = append(rows, store.EvolutionChainModel{
				ChainID:            p.ID,
				FromPokemonID:      fromID,
				ToPokemonID:        toID,
				FromFormID:         resolveEvolutionFormID(formsByPID, fromID, step.FromForm),
				ToFormID:           resolveEvolutionFormID(formsByPID, &toID, step.ToForm),
				Stage:              step.Stage,
				SortOrder:          i + 1,
				EvolutionMethod:    nullableStringPtr(step.Method),
				EvolutionCondition: nullableStringPtr(step.Condition),
				EvolutionItem:      nullableStringPtr(step.Item),
				EvolutionLevel:     step.Level,
				Notes:              nullableStringPtr(step.Notes),
			})
		}

		// Protect existing DB chains from being wiped when upstream parsing yields 0 rows.
		if len(rows) == 0 {
			summary.SkippedEmpty++
			continue
		}

		if req.DryRun {
			summary.ChainsUpdated++
			summary.StepsInserted += len(rows)
			continue
		}

		inserted := 0
		if err := s.repo.WithTx(ctx, func(tx EvolutionSyncRepo) error {
			n, err := tx.ReplaceEvolutionChain(ctx, p.ID, rows)
			if err != nil {
				return err
			}
			inserted = n
			return nil
		}); err != nil {
			recordSyncError(s.logf, "EVOLUTION-SYNC", &summary.Errors, fmt.Sprintf("#%d %s: %v", p.ID, p.NameZh, err))
			continue
		}
		summary.ChainsUpdated++
		summary.StepsInserted += inserted
	}

	if includeFormChanges {
		fcRows := deriveFormChangeChainRows(forms, targetPIDSet, pokeNameByID, defaultFormByPID, itemNameByID)
		if !req.DryRun && len(fcRows) > 0 {
			if err := s.repo.WithTx(ctx, func(tx EvolutionSyncRepo) error {
				for i := range fcRows {
					if err := tx.UpsertFormChangeChainRow(ctx, &fcRows[i]); err != nil {
						return err
					}
				}
				return nil
			}); err != nil {
				return summary, fmt.Errorf("upsert form change chains: %w", err)
			}
		}
		summary.FormChangesUpdated = len(fcRows)
	}

	s.logf("[EVOLUTION-SYNC] matched=%d chains=%d steps=%d skippedEmpty=%d formChanges=%d errors=%d dryRun=%v",
		summary.Matched, summary.ChainsUpdated, summary.StepsInserted, summary.SkippedEmpty, summary.FormChangesUpdated, len(summary.Errors), req.DryRun)
	return summary, nil
}

func filterPokemonModels(
	pokes []store.PokemonModel,
	dexNumbers []int,
	names []string,
	startDex, endDex, limit int,
) []store.PokemonModel {
	dexSet := make(map[int]bool, len(dexNumbers))
	for _, d := range dexNumbers {
		if d > 0 {
			dexSet[d] = true
		}
	}
	_, nameSet := normalizeTargetNames(names)
	hasFilter := len(dexSet) > 0 || len(nameSet) > 0 || startDex > 0 || endDex > 0

	out := make([]store.PokemonModel, 0, len(pokes))
	for _, p := range pokes {
		if hasFilter {
			normName := strings.TrimSpace(norm.NFKC.String(p.NameZh))
			inRange := (startDex > 0 || endDex > 0) &&
				(startDex <= 0 || p.ID >= startDex) &&
				(endDex <= 0 || p.ID <= endDex)
			if !dexSet[p.ID] && !nameSet[normName] && !inRange {
				continue
			}
		}
		out = append(out, p)
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func resolveEvolutionFormID(formsByPID map[int][]store.PokemonFormModel, pokemonID *int, formName string) *int {
	if pokemonID == nil || strings.TrimSpace(formName) == "" {
		return nil
	}
	list := formsByPID[*pokemonID]
	if len(list) == 0 {
		return nil
	}
	label := strings.TrimSpace(norm.NFKC.String(formName))
	for _, f := range list {
		if f.FormType == label || f.NameZh == label || derefStr(f.DisplayNameZh) == label {
			id := f.ID
			return &id
		}
	}
	prefix := strings.ReplaceAll(label, "的样子", "")
	if prefix != "" && prefix != label {
		for _, f := range list {
			if f.IsDefault == 0 && (strings.Contains(f.NameZh, prefix) || strings.Contains(derefStr(f.DisplayNameZh), prefix)) {
				id := f.ID
				return &id
			}
		}
	}
	for _, f := range list {
		if f.IsDefault == 0 && (strings.Contains(f.NameZh, label) || strings.Contains(derefStr(f.DisplayNameZh), label)) {
			id := f.ID
			return &id
		}
	}
	var nonDef []store.PokemonFormModel
	for _, f := range list {
		if f.IsDefault == 0 {
			nonDef = append(nonDef, f)
		}
	}
	if len(nonDef) == 1 {
		id := nonDef[0].ID
		return &id
	}
	for _, f := range list {
		if f.IsDefault == 1 {
			id := f.ID
			return &id
		}
	}
	id := list[0].ID
	return &id
}

func deriveFormChangeChainRows(
	forms []store.PokemonFormModel,
	targetPIDSet map[int]bool,
	pokeNameByID map[int]string,
	defaultFormByPID map[int]int,
	itemNameByID map[int]string,
) []store.EvolutionChainModel {
	skipCategories := map[string]bool{
		"default": true, "regional-alola": true, "regional-galar": true,
		"regional-hisui": true, "regional-paldea": true, "terastal": true,
	}
	var out []store.EvolutionChainModel
	idx := 0
	for _, f := range forms {
		if f.IsDefault == 1 || skipCategories[f.FormCategory] {
			continue
		}
		if len(targetPIDSet) > 0 && !targetPIDSet[f.PokemonID] {
			continue
		}
		pokeName, ok := pokeNameByID[f.PokemonID]
		if !ok {
			continue
		}
		formName := derefStr(f.DisplayNameZh)
		if formName == "" {
			formName = f.NameZh
		}
		method := classifySyncFormChangeMethod(f.FormCategory, formName, pokeName)
		if method == "" {
			continue
		}
		itemName := ""
		if f.RequiredItemID != nil {
			itemName = itemNameByID[*f.RequiredItemID]
		}
		cond := buildSyncFormChangeCondition(method, formName, itemName)
		fromPID := f.PokemonID
		toFormID := f.ID
		var fromFormID *int
		if dfID, ok := defaultFormByPID[f.PokemonID]; ok && dfID > 0 {
			v := dfID
			fromFormID = &v
		}
		out = append(out, store.EvolutionChainModel{
			ChainID:            f.PokemonID,
			FromPokemonID:      &fromPID,
			ToPokemonID:        f.PokemonID,
			FromFormID:         fromFormID,
			ToFormID:           &toFormID,
			Stage:              0,
			SortOrder:          900 + idx,
			EvolutionMethod:    nullableStringPtr(method),
			EvolutionCondition: nullableStringPtr(cond),
			EvolutionItem:      nullableStringPtr(itemName),
		})
		idx++
	}
	return out
}

func classifySyncFormChangeMethod(formCategory, formName, pokemonName string) string {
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

func buildSyncFormChangeCondition(method, formName, itemName string) string {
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
