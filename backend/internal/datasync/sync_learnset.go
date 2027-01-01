package datasync

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/source/wiki52poke"
	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
)

// ── Upstream Learnset Source Contract ──

type LearnsetSource interface {
	// FetchLearnset returns form-label -> learnset entries for one (dexNumber, generation).
	// Missing pages (404) return (nil, nil) so the sync skips cleanly without error.
	FetchLearnset(ctx context.Context, dexNumber int, nameZh string, generation int) (map[string][]wiki52poke.LearnsetEntry, error)
}

// ── Persistence Contract ──

type LearnsetSyncRepo interface {
	WithTx(ctx context.Context, fn func(tx LearnsetSyncRepo) error) error
	ListAllPokemonForResolve(ctx context.Context) ([]store.PokemonModel, error)
	ListAllPokemonFormsForResolve(ctx context.Context) ([]store.PokemonFormModel, error)
	EnsureMovesByNameZh(ctx context.Context, names []string) (map[string]int, error)
	ReplacePokemonMovesForGeneration(ctx context.Context, pokemonID, generation int, rows []store.PokemonMoveModel) (int, error)
}

type storeLearnsetSyncRepo struct{ *store.Store }

func (r *storeLearnsetSyncRepo) WithTx(ctx context.Context, fn func(tx LearnsetSyncRepo) error) error {
	return r.Store.WithTx(ctx, func(tx *store.Store) error {
		return fn(&storeLearnsetSyncRepo{Store: tx})
	})
}

type LearnsetSyncRequest struct {
	DexNumbers  []int    `json:"dexNumbers,omitempty"`
	Names       []string `json:"names,omitempty"`
	StartDex    int      `json:"startDex,omitempty"`
	EndDex      int      `json:"endDex,omitempty"`
	Generations []int    `json:"generations,omitempty"` // default [99] (Champions)
	Limit       int      `json:"limit,omitempty"`
	DryRun      bool     `json:"dryRun,omitempty"`
}

type LearnsetSyncSummary struct {
	DryRun         bool     `json:"dryRun,omitempty"`
	MatchedSpecies int      `json:"matchedSpecies"`
	Generations    []int    `json:"generations"`
	PagesFetched   int      `json:"pagesFetched"`
	RowsWritten    int      `json:"rowsWritten"`
	SkippedEmpty   int      `json:"skippedEmpty"`
	Errors         []string `json:"errors,omitempty"`
}

// LearnsetSyncService synchronizes pokemon_moves for selected species and generations independently.
type LearnsetSyncService struct {
	repo   LearnsetSyncRepo
	source LearnsetSource
	logf   func(format string, args ...any)
}

func NewLearnsetSync(st *store.Store, source LearnsetSource) *LearnsetSyncService {
	return NewLearnsetSyncWithRepo(&storeLearnsetSyncRepo{Store: st}, source)
}

func NewLearnsetSyncWithRepo(repo LearnsetSyncRepo, source LearnsetSource) *LearnsetSyncService {
	return &LearnsetSyncService{
		repo:   repo,
		source: source,
		logf:   log.Printf,
	}
}

// Sync runs one atomic learnset synchronization cycle.
func (s *LearnsetSyncService) Sync(ctx context.Context, req LearnsetSyncRequest) (*LearnsetSyncSummary, error) {
	if s.repo == nil || s.source == nil {
		return nil, fmt.Errorf("learnset sync repository and source are required")
	}
	gens := normalizeLearnsetGenerations(req.Generations)
	summary := &LearnsetSyncSummary{
		DryRun:      req.DryRun,
		Generations: gens,
	}

	pokes, err := s.repo.ListAllPokemonForResolve(ctx)
	if err != nil {
		return summary, fmt.Errorf("list pokemon: %w", err)
	}
	forms, err := s.repo.ListAllPokemonFormsForResolve(ctx)
	if err != nil {
		return summary, fmt.Errorf("list pokemon_forms: %w", err)
	}
	resolver := buildChampionsSyncResolver(pokes, forms, nil)

	targets := filterPokemonModels(pokes, req.DexNumbers, req.Names, req.StartDex, req.EndDex, req.Limit)
	summary.MatchedSpecies = len(targets)

	for _, p := range targets {
		for _, gen := range gens {
			if err := ctx.Err(); err != nil {
				return summary, err
			}
			formLearnsets, err := s.source.FetchLearnset(ctx, p.ID, p.NameZh, gen)
			if err != nil {
				recordSyncError(s.logf, "LEARNSET-SYNC", &summary.Errors, fmt.Sprintf("#%d %s gen=%d: %v", p.ID, p.NameZh, gen, err))
				continue
			}
			if len(formLearnsets) == 0 {
				summary.SkippedEmpty++
				continue
			}
			summary.PagesFetched++

			rows, moveNames := prepareLearnsetRows(p.ID, gen, formLearnsets, resolver)
			if len(rows) == 0 {
				summary.SkippedEmpty++
				continue
			}
			if req.DryRun {
				summary.RowsWritten += len(rows)
				continue
			}

			written := 0
			if err := s.repo.WithTx(ctx, func(tx LearnsetSyncRepo) error {
				moveIDByName, err := tx.EnsureMovesByNameZh(ctx, moveNames)
				if err != nil {
					return err
				}
				for i := range rows {
					if id := moveIDByName[rows[i].MoveNameZh]; id > 0 {
						v := id
						rows[i].MoveID = &v
					}
				}
				n, err := tx.ReplacePokemonMovesForGeneration(ctx, p.ID, gen, rows)
				if err != nil {
					return err
				}
				written = n
				return nil
			}); err != nil {
				recordSyncError(s.logf, "LEARNSET-SYNC", &summary.Errors, fmt.Sprintf("#%d %s gen=%d: %v", p.ID, p.NameZh, gen, err))
				continue
			}
			summary.RowsWritten += written
		}
	}

	s.logf("[LEARNSET-SYNC] species=%d gens=%v pages=%d rows=%d skipped=%d errors=%d dryRun=%v",
		summary.MatchedSpecies, summary.Generations, summary.PagesFetched, summary.RowsWritten, summary.SkippedEmpty, len(summary.Errors), req.DryRun)
	return summary, nil
}

func normalizeLearnsetGenerations(in []int) []int {
	if len(in) == 0 {
		return []int{99}
	}
	seen := make(map[int]bool, len(in))
	out := make([]int, 0, len(in))
	for _, g := range in {
		if g > 0 && !seen[g] {
			seen[g] = true
			out = append(out, g)
		}
	}
	if len(out) == 0 {
		return []int{99}
	}
	sort.Ints(out)
	return out
}

func prepareLearnsetRows(
	pokemonID, generation int,
	formLearnsets map[string][]wiki52poke.LearnsetEntry,
	resolver *championsSyncResolver,
) ([]store.PokemonMoveModel, []string) {
	pid := pokemonID
	defID := resolver.defaultFormID(pokemonID)

	labels := make([]string, 0, len(formLearnsets))
	for label := range formLearnsets {
		labels = append(labels, label)
	}
	sort.Strings(labels)

	// Merge entries when multiple tabs map to the same formID (e.g. generic/version tabs
	// falling back to default form) instead of dropping subsequent tabs.
	formOrder := make([]int, 0, len(labels))
	mergedByForm := make(map[int][]wiki52poke.LearnsetEntry, len(labels))
	seenEntryByForm := make(map[int]map[string]bool, len(labels))

	for _, label := range labels {
		entries := formLearnsets[label]
		if len(entries) == 0 {
			continue
		}
		fid := resolver.LookupFormID(&pid, label, "", "")
		if fid == nil {
			fid = defID
		}
		if fid == nil {
			continue
		}
		if _, exists := mergedByForm[*fid]; !exists {
			formOrder = append(formOrder, *fid)
			seenEntryByForm[*fid] = make(map[string]bool, len(entries))
		}
		seen := seenEntryByForm[*fid]
		for _, rec := range entries {
			key := learnsetEntryKey(rec)
			if seen[key] {
				continue
			}
			seen[key] = true
			mergedByForm[*fid] = append(mergedByForm[*fid], rec)
		}
	}

	var defaultSig string
	hasDefault := false
	if defID != nil {
		if defEntries, ok := mergedByForm[*defID]; ok && len(defEntries) > 0 {
			defaultSig = learnsetEntriesSignature(defEntries)
			hasDefault = true
		}
	}

	var rows []store.PokemonMoveModel
	moveSet := make(map[string]bool)
	var moveNames []string

	for _, formID := range formOrder {
		entries := mergedByForm[formID]
		if hasDefault && defID != nil && formID != *defID && learnsetEntriesSignature(entries) == defaultSig {
			continue
		}
		for i, rec := range entries {
			name := strings.TrimSpace(rec.MoveNameZh)
			if name == "" {
				continue
			}
			if !moveSet[name] {
				moveSet[name] = true
				moveNames = append(moveNames, name)
			}
			gv := utils.NormalizeGameVersionCode(rec.GameVersionCode)
			rows = append(rows, store.PokemonMoveModel{
				PokemonID:       pokemonID,
				FormID:          formID,
				MoveNameZh:      name,
				Generation:      generation,
				GameVersionCode: nullableStringPtr(gv),
				LearnMethod:     rec.LearnMethod,
				Level:           rec.Level,
				TMNumber:        nullableStringPtr(rec.TMNumber),
				SortOrder:       i + 1,
				Notes:           nullableStringPtr(rec.Notes),
			})
		}
	}
	return rows, moveNames
}

func learnsetEntryKey(e wiki52poke.LearnsetEntry) string {
	lv := -1
	if e.Level != nil {
		lv = *e.Level
	}
	return fmt.Sprintf("%s|%s|%d|%s|%s|%s",
		strings.TrimSpace(e.MoveNameZh),
		e.LearnMethod,
		lv,
		utils.NormalizeGameVersionCode(e.GameVersionCode),
		strings.TrimSpace(e.TMNumber),
		strings.TrimSpace(e.Notes),
	)
}

func learnsetEntriesSignature(entries []wiki52poke.LearnsetEntry) string {
	parts := make([]string, len(entries))
	for i, e := range entries {
		parts[i] = learnsetEntryKey(e)
	}
	sort.Strings(parts)
	return strings.Join(parts, "\n")
}
