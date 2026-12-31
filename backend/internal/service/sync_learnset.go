package service

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/store"
)

// ── Upstream Learnset Source Contract ──

type LearnsetEntryInput struct {
	MoveNameZh      string
	LearnMethod     string
	Level           *int
	TMNumber        string
	GameVersionCode string
	Notes           string
}

type LearnsetSource interface {
	// FetchLearnset returns form-label -> learnset entries for one (dexNumber, generation).
	// Missing pages (404) return (nil, nil) so the sync skips cleanly without error.
	FetchLearnset(ctx context.Context, dexNumber int, nameZh string, generation int) (map[string][]LearnsetEntryInput, error)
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
				summary.Errors = append(summary.Errors, fmt.Sprintf("#%d %s gen=%d: %v", p.ID, p.NameZh, gen, err))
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
				summary.Errors = append(summary.Errors, fmt.Sprintf("#%d %s gen=%d: %v", p.ID, p.NameZh, gen, err))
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
	formLearnsets map[string][]LearnsetEntryInput,
	resolver *championsSyncResolver,
) ([]store.PokemonMoveModel, []string) {
	pid := pokemonID
	defID := resolver.defaultFormID(pokemonID)

	type resolvedBucket struct {
		formID  int
		entries []LearnsetEntryInput
	}
	labels := make([]string, 0, len(formLearnsets))
	for label := range formLearnsets {
		labels = append(labels, label)
	}
	sort.Strings(labels)

	var buckets []resolvedBucket
	var defaultSig string
	hasDefault := false

	for _, label := range labels {
		entries := formLearnsets[label]
		if len(entries) == 0 {
			continue
		}
		fid := resolver.LookupFormID(&pid, label, "", "")
		if fid == nil {
			// Learnset pages occasionally use generic tab labels not mapped to a battle form;
			// fall back to default form only when no specific form matched.
			fid = defID
		}
		if fid == nil {
			continue
		}
		buckets = append(buckets, resolvedBucket{formID: *fid, entries: entries})
		if !hasDefault && defID != nil && *fid == *defID {
			defaultSig = learnsetEntriesSignature(entries)
			hasDefault = true
		}
	}

	var rows []store.PokemonMoveModel
	moveSet := make(map[string]bool)
	var moveNames []string
	seenForm := make(map[int]bool)

	for _, b := range buckets {
		if hasDefault && defID != nil && b.formID != *defID && learnsetEntriesSignature(b.entries) == defaultSig {
			continue
		}
		if seenForm[b.formID] {
			continue
		}
		seenForm[b.formID] = true
		for i, rec := range b.entries {
			name := strings.TrimSpace(rec.MoveNameZh)
			if name == "" {
				continue
			}
			if !moveSet[name] {
				moveSet[name] = true
				moveNames = append(moveNames, name)
			}
			rows = append(rows, store.PokemonMoveModel{
				PokemonID:       pokemonID,
				FormID:          b.formID,
				MoveNameZh:      name,
				Generation:      generation,
				GameVersionCode: nullableStringPtr(rec.GameVersionCode),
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

func learnsetEntriesSignature(entries []LearnsetEntryInput) string {
	parts := make([]string, len(entries))
	for i, e := range entries {
		lv := -1
		if e.Level != nil {
			lv = *e.Level
		}
		parts[i] = fmt.Sprintf("%s|%s|%d|%s|%s|%s", e.MoveNameZh, e.LearnMethod, lv, e.GameVersionCode, e.TMNumber, e.Notes)
	}
	sort.Strings(parts)
	return strings.Join(parts, "\n")
}
