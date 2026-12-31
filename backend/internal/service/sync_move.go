package service

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/store"
	"golang.org/x/text/unicode/norm"
)

// ── Upstream Move Source Contract ──

type MoveSeedInput struct {
	Number               *int
	NameZh               string
	NameJa               string
	NameEn               string
	Type                 string
	Category             string
	Power                *int
	Accuracy             *int
	PP                   *int
	Description          string
	IntroducedGeneration *int
	DetailURL            string
}

type MoveDetailInput struct {
	Number               *int
	NameZh               string
	NameJa               string
	NameEn               string
	Type                 string
	Category             string
	Power                *int
	Accuracy             *int
	PP                   *int
	Description          string
	EffectDetail         string
	IntroducedGeneration *int
	Generations          []GenerationRecordInput
	Meta                 SyncPageMeta
}

type MoveSource interface {
	FetchMoveList(ctx context.Context) ([]MoveSeedInput, error)
	FetchMoveDetail(ctx context.Context, seed MoveSeedInput) (*MoveDetailInput, error)
}

// ── Persistence Contract ──

type MoveSyncRepo interface {
	WithTx(ctx context.Context, fn func(tx MoveSyncRepo) error) error
	ListAllMovesForResolve(ctx context.Context) ([]store.MoveModel, error)
	UpsertMove(ctx context.Context, row *store.MoveModel) (int, error)
	UpsertMoveGenerationRecords(ctx context.Context, moveID int, rows []store.GenerationRecordUpsert) error
}

type storeMoveSyncRepo struct{ *store.Store }

func (r *storeMoveSyncRepo) WithTx(ctx context.Context, fn func(tx MoveSyncRepo) error) error {
	return r.Store.WithTx(ctx, func(tx *store.Store) error {
		return fn(&storeMoveSyncRepo{Store: tx})
	})
}

// MoveSyncService synchronizes moves and move_generation_records independently.
type MoveSyncService struct {
	repo   MoveSyncRepo
	source MoveSource
	logf   func(format string, args ...any)
}

func NewMoveSync(st *store.Store, source MoveSource) *MoveSyncService {
	return NewMoveSyncWithRepo(&storeMoveSyncRepo{Store: st}, source)
}

func NewMoveSyncWithRepo(repo MoveSyncRepo, source MoveSource) *MoveSyncService {
	return &MoveSyncService{
		repo:   repo,
		source: source,
		logf:   log.Printf,
	}
}

// Sync runs one atomic move synchronization cycle.
func (s *MoveSyncService) Sync(ctx context.Context, req CatalogEntitySyncRequest) (*CatalogEntitySyncSummary, error) {
	if s.repo == nil || s.source == nil {
		return nil, fmt.Errorf("move sync repository and source are required")
	}
	mode, err := resolveCatalogSyncMode(req)
	if err != nil {
		return nil, err
	}
	summary := &CatalogEntitySyncSummary{
		DryRun: req.DryRun,
		Mode:   mode,
	}

	existing, err := s.repo.ListAllMovesForResolve(ctx)
	if err != nil {
		return summary, fmt.Errorf("list existing moves: %w", err)
	}
	existingByID := make(map[int]bool, len(existing))
	existingByName := make(map[string]bool, len(existing))
	for _, row := range existing {
		existingByID[row.ID] = true
		existingByName[strings.TrimSpace(norm.NFKC.String(row.NameZh))] = true
	}

	seeds, err := s.source.FetchMoveList(ctx)
	if err != nil {
		return summary, fmt.Errorf("fetch move list: %w", err)
	}
	summary.Fetched = len(seeds)

	targetNamesOrdered, targetNameSet := normalizeTargetNames(req.Names)
	selected := make([]MoveSeedInput, 0, len(seeds))
	matchedNames := make(map[string]bool, len(targetNameSet))

	for _, seed := range seeds {
		normName := strings.TrimSpace(norm.NFKC.String(seed.NameZh))
		switch mode {
		case "all":
			selected = append(selected, seed)
		case "missing":
			hasNum := seed.Number != nil && existingByID[*seed.Number]
			if !hasNum && !existingByName[normName] {
				selected = append(selected, seed)
			}
		case "targeted":
			matchName := len(targetNameSet) > 0 && targetNameSet[normName]
			matchGen := req.RefreshGen > 0 && seed.IntroducedGeneration != nil && *seed.IntroducedGeneration == req.RefreshGen
			if matchName || matchGen {
				selected = append(selected, seed)
				if matchName {
					matchedNames[normName] = true
				}
			}
		}
	}

	if mode == "targeted" {
		for _, name := range targetNamesOrdered {
			if !matchedNames[strings.TrimSpace(norm.NFKC.String(name))] {
				selected = append(selected, MoveSeedInput{NameZh: name})
			}
		}
	}

	if req.Limit > 0 && len(selected) > req.Limit {
		selected = selected[:req.Limit]
	}
	summary.Matched = len(selected)
	summary.Skipped = max(0, summary.Fetched-summary.Matched)

	for _, seed := range selected {
		if err := ctx.Err(); err != nil {
			return summary, err
		}
		detail, err := s.source.FetchMoveDetail(ctx, seed)
		if err != nil {
			summary.Errors = append(summary.Errors, fmt.Sprintf("%s: %v", seed.NameZh, err))
			continue
		}
		if detail == nil || strings.TrimSpace(detail.NameZh) == "" {
			continue
		}
		if req.DryRun {
			summary.Upserted++
			continue
		}
		model := store.MoveModel{
			NameZh:               detail.NameZh,
			NameJa:               nullableStringPtr(detail.NameJa),
			NameEn:               nullableStringPtr(detail.NameEn),
			TypeName:             nullableStringPtr(detail.Type),
			Category:             nullableStringPtr(detail.Category),
			Power:                detail.Power,
			Accuracy:             detail.Accuracy,
			PP:                   detail.PP,
			Description:          nullableStringPtr(detail.Description),
			EffectDetail:         nullableStringPtr(detail.EffectDetail),
			IntroducedGeneration: detail.IntroducedGeneration,
			SourceURL:            nullableStringPtr(detail.Meta.URL),
			SourceTitle:          nullableStringPtr(detail.Meta.Title),
			SourceFetchedAt:      nullableStringPtr(detail.Meta.FetchedAt),
		}
		if detail.Number != nil && *detail.Number > 0 {
			model.ID = *detail.Number
		}
		genRows := toStoreGenerationRecords(detail.Generations)
		if err := s.repo.WithTx(ctx, func(tx MoveSyncRepo) error {
			moveID, err := tx.UpsertMove(ctx, &model)
			if err != nil {
				return err
			}
			return tx.UpsertMoveGenerationRecords(ctx, moveID, genRows)
		}); err != nil {
			summary.Errors = append(summary.Errors, fmt.Sprintf("%s: %v", detail.NameZh, err))
			continue
		}
		summary.Upserted++
	}

	s.logf("[MOVE-SYNC] mode=%s fetched=%d matched=%d upserted=%d errors=%d dryRun=%v",
		mode, summary.Fetched, summary.Matched, summary.Upserted, len(summary.Errors), req.DryRun)
	return summary, nil
}
