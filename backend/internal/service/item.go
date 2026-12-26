package service

import (
	"context"
	"strconv"

	"github.com/fakedplains/pokemon-localdex/internal/store"
)

// ── Item DTOs ──

type ItemSummary struct {
	ID            string `json:"id"`
	NameZh        string `json:"nameZh"`
	NameJa        string `json:"nameJa,omitempty"`
	NameEn        string `json:"nameEn,omitempty"`
	Category      string `json:"category,omitempty"`
	EffectSummary string `json:"effectSummary,omitempty"`
	ImageURL      string `json:"imageUrl,omitempty"`
}

type ItemEntry struct {
	ItemSummary
	EffectDetail         string             `json:"effectDetail,omitempty"`
	IntroducedGeneration *int               `json:"introducedGeneration,omitempty"`
	Generations          []GenerationRecord `json:"generations"`
	Source               *SourceMeta        `json:"source,omitempty"`
}

type ItemListFilters struct {
	Query    string
	Category string
	Limit    *int
	Offset   int
}

func toItemSummary(it store.ItemModel) ItemSummary {
	return ItemSummary{
		ID:            strconv.Itoa(it.ID),
		NameZh:        it.NameZh,
		NameJa:        derefStr(it.NameJa),
		NameEn:        derefStr(it.NameEn),
		Category:      derefStr(it.Category),
		EffectSummary: derefStr(it.EffectSummary),
		ImageURL:      derefStr(it.ImageURL),
	}
}

// ── Service Methods ──

func (s *Service) ListItems(ctx context.Context, filters ItemListFilters) (Paginated[ItemSummary], error) {
	offset, limit := normalizePagination(filters.Offset, filters.Limit)
	var fetchLimit *int
	if limit != nil {
		n := *limit + 1
		fetchLimit = &n
	}
	rows, err := s.store.ListItems(ctx, store.ItemQueryFilter{
		Query:    filters.Query,
		Category: filters.Category,
		Limit:    fetchLimit,
		Offset:   offset,
	})
	if err != nil {
		return Paginated[ItemSummary]{}, err
	}

	hasMore := false
	if limit != nil && len(rows) > *limit {
		hasMore = true
		rows = rows[:*limit]
	}

	items := make([]ItemSummary, 0, len(rows))
	for _, r := range rows {
		items = append(items, toItemSummary(r))
	}
	return Paginated[ItemSummary]{Items: items, HasMore: hasMore}, nil
}

func (s *Service) GetItem(ctx context.Context, idOrName string) (*ItemEntry, error) {
	it, err := s.store.FindItemByIDOrName(ctx, idOrName)
	if err != nil || it == nil {
		return nil, err
	}

	recModels, err := s.store.ListItemGenerationRecords(ctx, it.ID)
	if err != nil {
		return nil, err
	}

	return &ItemEntry{
		ItemSummary:          toItemSummary(*it),
		EffectDetail:         derefStr(it.EffectDetail),
		IntroducedGeneration: it.IntroducedGeneration,
		Generations:          mapGenerationRecords(recModels),
		Source:               buildSourceMetaPtr(it.SourceURL, it.SourceTitle, it.SourceFetchedAt),
	}, nil
}

func (s *Service) GetItemPosition(ctx context.Context, itemID int, filters ItemListFilters) (*int, error) {
	return s.store.PositionItemByID(ctx, itemID, store.ItemQueryFilter{
		Query:    filters.Query,
		Category: filters.Category,
	})
}
