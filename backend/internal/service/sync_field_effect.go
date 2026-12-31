package service

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/store"
	"golang.org/x/text/unicode/norm"
)

// ── Upstream Field Effect Source Contract ──

type FieldEffectSeedInput struct {
	Kind                 int
	Key                  string
	NameZh               string
	NameEn               string
	NameJa               string
	WikiTitle            string
	IntroducedGeneration int
	MaxTurns             *int
	MaxLayers            *int
}

type FieldEffectDetailInput struct {
	Kind                 int
	Key                  string
	NameZh               string
	NameEn               string
	NameJa               string
	Description          string
	IntroducedGeneration *int
	MaxTurns             *int
	MaxLayers            *int
	Generations          []GenerationRecordInput
	Meta                 SyncPageMeta
}

type FieldEffectSyncSource interface {
	ListFieldEffectSeeds() []FieldEffectSeedInput
	FetchFieldEffectDetail(ctx context.Context, seed FieldEffectSeedInput) (*FieldEffectDetailInput, error)
}

// ── Persistence Contract ──

type FieldEffectSyncRepo interface {
	WithTx(ctx context.Context, fn func(tx FieldEffectSyncRepo) error) error
	ListFieldEffects(ctx context.Context, kind *int, query string) ([]store.FieldEffectModel, error)
	UpsertFieldEffect(ctx context.Context, row *store.FieldEffectModel) (int, error)
	UpsertFieldEffectGenerationRecords(ctx context.Context, fieldEffectID int, rows []store.GenerationRecordUpsert) error
}

type storeFieldEffectSyncRepo struct{ *store.Store }

func (r *storeFieldEffectSyncRepo) WithTx(ctx context.Context, fn func(tx FieldEffectSyncRepo) error) error {
	return r.Store.WithTx(ctx, func(tx *store.Store) error {
		return fn(&storeFieldEffectSyncRepo{Store: tx})
	})
}

// FieldEffectSyncService synchronizes field_effects and field_effect_generation_records independently.
type FieldEffectSyncService struct {
	repo   FieldEffectSyncRepo
	source FieldEffectSyncSource
	logf   func(format string, args ...any)
}

func NewFieldEffectSync(st *store.Store, source FieldEffectSyncSource) *FieldEffectSyncService {
	return NewFieldEffectSyncWithRepo(&storeFieldEffectSyncRepo{Store: st}, source)
}

func NewFieldEffectSyncWithRepo(repo FieldEffectSyncRepo, source FieldEffectSyncSource) *FieldEffectSyncService {
	return &FieldEffectSyncService{
		repo:   repo,
		source: source,
		logf:   log.Printf,
	}
}

// Sync runs one atomic field-effect synchronization cycle.
func (s *FieldEffectSyncService) Sync(ctx context.Context, req CatalogEntitySyncRequest) (*CatalogEntitySyncSummary, error) {
	if s.repo == nil || s.source == nil {
		return nil, fmt.Errorf("field effect sync repository and source are required")
	}
	mode, err := resolveCatalogSyncMode(req)
	if err != nil {
		return nil, err
	}
	summary := &CatalogEntitySyncSummary{
		DryRun: req.DryRun,
		Mode:   mode,
	}

	existing, err := s.repo.ListFieldEffects(ctx, nil, "")
	if err != nil {
		return summary, fmt.Errorf("list existing field_effects: %w", err)
	}
	existingKeys := make(map[string]bool, len(existing))
	for _, row := range existing {
		existingKeys[fmt.Sprintf("%d|%s", row.Kind, row.Key)] = true
	}

	seeds := s.source.ListFieldEffectSeeds()
	summary.Fetched = len(seeds)

	_, targetNameSet := normalizeTargetNames(req.Names)
	selected := make([]FieldEffectSeedInput, 0, len(seeds))
	for _, seed := range seeds {
		normName := strings.TrimSpace(norm.NFKC.String(seed.NameZh))
		switch mode {
		case "all":
			selected = append(selected, seed)
		case "missing":
			if !existingKeys[fmt.Sprintf("%d|%s", seed.Kind, seed.Key)] {
				selected = append(selected, seed)
			}
		case "targeted":
			matchName := len(targetNameSet) > 0 && (targetNameSet[normName] || targetNameSet[seed.Key])
			matchGen := req.RefreshGen > 0 && seed.IntroducedGeneration == req.RefreshGen
			if matchName || matchGen {
				selected = append(selected, seed)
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
		detail, err := s.source.FetchFieldEffectDetail(ctx, seed)
		if err != nil {
			summary.Errors = append(summary.Errors, fmt.Sprintf("%s: %v", seed.NameZh, err))
			continue
		}
		if detail == nil || detail.Key == "" {
			continue
		}
		if req.DryRun {
			summary.Upserted++
			continue
		}
		model := store.FieldEffectModel{
			Kind:                 detail.Kind,
			Key:                  detail.Key,
			NameZh:               detail.NameZh,
			NameEn:               nullableStringPtr(detail.NameEn),
			NameJa:               nullableStringPtr(detail.NameJa),
			Description:          nullableStringPtr(detail.Description),
			IntroducedGeneration: detail.IntroducedGeneration,
			MaxTurns:             detail.MaxTurns,
			MaxLayers:            detail.MaxLayers,
			SourceURL:            nullableStringPtr(detail.Meta.URL),
			SourceTitle:          nullableStringPtr(detail.Meta.Title),
			SourceFetchedAt:      nullableStringPtr(detail.Meta.FetchedAt),
		}
		genRows := toStoreGenerationRecords(detail.Generations)
		if err := s.repo.WithTx(ctx, func(tx FieldEffectSyncRepo) error {
			feID, err := tx.UpsertFieldEffect(ctx, &model)
			if err != nil {
				return err
			}
			return tx.UpsertFieldEffectGenerationRecords(ctx, feID, genRows)
		}); err != nil {
			summary.Errors = append(summary.Errors, fmt.Sprintf("%s: %v", detail.NameZh, err))
			continue
		}
		summary.Upserted++
	}

	s.logf("[FIELD-EFFECT-SYNC] mode=%s fetched=%d matched=%d upserted=%d errors=%d dryRun=%v",
		mode, summary.Fetched, summary.Matched, summary.Upserted, len(summary.Errors), req.DryRun)
	return summary, nil
}
