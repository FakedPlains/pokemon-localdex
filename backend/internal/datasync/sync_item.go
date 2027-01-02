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

// ── Upstream Item Source Contract ──

type ItemSource interface {
	FetchItemList(ctx context.Context) ([]wiki52poke.ItemSeed, error)
	FetchItemDetail(ctx context.Context, seed wiki52poke.ItemSeed) (*wiki52poke.ItemPayload, error)
}

// ── Persistence Contract ──

type ItemSyncRepo interface {
	WithTx(ctx context.Context, fn func(tx ItemSyncRepo) error) error
	ListAllItemsForResolve(ctx context.Context) ([]store.ItemModel, error)
	UpsertItem(ctx context.Context, row *store.ItemModel) (int, error)
	UpsertItemGenerationRecords(ctx context.Context, itemID int, rows []store.GenerationRecordUpsert) error
}

type storeItemSyncRepo struct{ *store.Store }

func (r *storeItemSyncRepo) WithTx(ctx context.Context, fn func(tx ItemSyncRepo) error) error {
	return r.Store.WithTx(ctx, func(tx *store.Store) error {
		return fn(&storeItemSyncRepo{Store: tx})
	})
}

// ItemSyncService synchronizes items and item_generation_records independently.
type ItemSyncService struct {
	repo   ItemSyncRepo
	source ItemSource
	logf   func(format string, args ...any)
}

func NewItemSync(st *store.Store, source ItemSource) *ItemSyncService {
	return NewItemSyncWithRepo(&storeItemSyncRepo{Store: st}, source)
}

func NewItemSyncWithRepo(repo ItemSyncRepo, source ItemSource) *ItemSyncService {
	return &ItemSyncService{
		repo:   repo,
		source: source,
		logf:   log.Printf,
	}
}

// Sync runs one atomic item synchronization cycle.
func (s *ItemSyncService) Sync(ctx context.Context, req EntitySyncRequest) (*EntitySyncSummary, error) {
	if s.repo == nil || s.source == nil {
		return nil, fmt.Errorf("item sync repository and source are required")
	}
	if req.RefreshGen > 0 {
		return nil, fmt.Errorf("item-sync does not support refreshGen (52Poké item list has no introduced generation column); use mode=missing, mode=all, or explicit names")
	}
	mode, err := resolveEntitySyncMode(req)
	if err != nil {
		return nil, err
	}
	summary := &EntitySyncSummary{
		DryRun: req.DryRun,
		Mode:   mode,
	}

	existing, err := s.repo.ListAllItemsForResolve(ctx)
	if err != nil {
		return summary, fmt.Errorf("list existing items: %w", err)
	}
	existingByName := make(map[string]bool, len(existing))
	for _, row := range existing {
		existingByName[strings.TrimSpace(norm.NFKC.String(row.NameZh))] = true
	}

	seeds, err := s.source.FetchItemList(ctx)
	if err != nil {
		return summary, fmt.Errorf("fetch item list: %w", err)
	}
	summary.Fetched = len(seeds)

	targetNamesOrdered, targetNameSet := normalizeTargetNames(req.Names)
	selected := make([]wiki52poke.ItemSeed, 0, len(seeds))
	matchedNames := make(map[string]bool, len(targetNameSet))

	for _, seed := range seeds {
		normName := strings.TrimSpace(norm.NFKC.String(seed.NameZh))
		switch mode {
		case "all":
			selected = append(selected, seed)
		case "missing":
			if !existingByName[normName] {
				selected = append(selected, seed)
			}
		case "targeted":
			if len(targetNameSet) > 0 && targetNameSet[normName] {
				selected = append(selected, seed)
				matchedNames[normName] = true
			}
		}
	}

	// Allow direct detail fetch for newly announced items (e.g. new Mega Stones) missing from list page.
	if mode == "targeted" {
		for _, name := range targetNamesOrdered {
			if !matchedNames[strings.TrimSpace(norm.NFKC.String(name))] {
				selected = append(selected, wiki52poke.ItemSeed{NameZh: name})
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
		detail, err := s.source.FetchItemDetail(ctx, seed)
		if err != nil {
			recordSyncError(s.logf, "ITEM-SYNC", &summary.Errors, fmt.Sprintf("%s: %v", seed.NameZh, err))
			continue
		}
		if detail == nil || strings.TrimSpace(detail.NameZh) == "" {
			continue
		}
		if req.DryRun {
			summary.Upserted++
			continue
		}
		srcURL, srcTitle, srcFetchedAt := sourceMetaFromRawPage(detail.Source)
		model := store.ItemModel{
			NameZh:               detail.NameZh,
			NameJa:               nullableStringPtr(detail.NameJa),
			NameEn:               nullableStringPtr(detail.NameEn),
			Category:             nullableStringPtr(detail.Category),
			EffectSummary:        nullableStringPtr(detail.EffectSummary),
			EffectDetail:         nullableStringPtr(detail.EffectDetail),
			IntroducedGeneration: detail.IntroducedGeneration,
			ImageURL:             nullableStringPtr(detail.ImageURL),
			SourceURL:            srcURL,
			SourceTitle:          srcTitle,
			SourceFetchedAt:      srcFetchedAt,
		}
		genRows := toStoreGenerationRecords(detail.Generations)
		if err := s.repo.WithTx(ctx, func(tx ItemSyncRepo) error {
			itemID, err := tx.UpsertItem(ctx, &model)
			if err != nil {
				return err
			}
			return tx.UpsertItemGenerationRecords(ctx, itemID, genRows)
		}); err != nil {
			recordSyncError(s.logf, "ITEM-SYNC", &summary.Errors, fmt.Sprintf("%s: %v", detail.NameZh, err))
			continue
		}
		summary.Upserted++
	}

	s.logf("[ITEM-SYNC] mode=%s fetched=%d matched=%d upserted=%d errors=%d dryRun=%v",
		mode, summary.Fetched, summary.Matched, summary.Upserted, len(summary.Errors), req.DryRun)
	return summary, nil
}
