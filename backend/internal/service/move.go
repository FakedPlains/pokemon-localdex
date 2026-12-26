package service

import (
	"context"
	"strconv"

	"github.com/fakedplains/pokemon-localdex/internal/store"
)

// ── Move DTOs ──

type MoveSummary struct {
	ID                   string `json:"id"`
	Number               *int   `json:"number,omitempty"`
	NameZh               string `json:"nameZh"`
	NameJa               string `json:"nameJa,omitempty"`
	NameEn               string `json:"nameEn,omitempty"`
	Type                 string `json:"type,omitempty"`
	Category             string `json:"category,omitempty"`
	Power                *int   `json:"power,omitempty"`
	Accuracy             *int   `json:"accuracy,omitempty"`
	PP                   *int   `json:"pp,omitempty"`
	Description          string `json:"description,omitempty"`
	IntroducedGeneration *int   `json:"introducedGeneration,omitempty"`
}

type MoveEntry struct {
	MoveSummary
	EffectDetail string             `json:"effectDetail,omitempty"`
	Generations  []GenerationRecord `json:"generations"`
	Source       *SourceMeta        `json:"source,omitempty"`
}

type MoveListFilters struct {
	Query      string
	Type       string
	Category   string
	Generation *int
	Limit      *int
	Offset     int
}

type PokemonByMoveEntry struct {
	ID            int      `json:"id"`
	DexNumber     int      `json:"dexNumber"`
	NameZh        string   `json:"nameZh"`
	NameJa        string   `json:"nameJa,omitempty"`
	NameEn        string   `json:"nameEn,omitempty"`
	PrimaryType   string   `json:"primaryType,omitempty"`
	SecondaryType string   `json:"secondaryType,omitempty"`
	Image         string   `json:"image,omitempty"`
	LearnMethods  []string `json:"learnMethods"`
}

func toMoveSummary(m store.MoveModel) MoveSummary {
	return MoveSummary{
		ID:                   strconv.Itoa(m.ID),
		Number:               canonicalCatalogNumber(m.ID),
		NameZh:               m.NameZh,
		NameJa:               derefStr(m.NameJa),
		NameEn:               derefStr(m.NameEn),
		Type:                 derefStr(m.TypeName),
		Category:             derefStr(m.Category),
		Power:                m.Power,
		Accuracy:             m.Accuracy,
		PP:                   m.PP,
		Description:          derefStr(m.Description),
		IntroducedGeneration: m.IntroducedGeneration,
	}
}

// ── Service Methods ──

func (s *Service) ListMoves(ctx context.Context, filters MoveListFilters) (Paginated[MoveSummary], error) {
	offset, limit := normalizePagination(filters.Offset, filters.Limit)
	var fetchLimit *int
	if limit != nil {
		n := *limit + 1
		fetchLimit = &n
	}
	rows, err := s.store.ListMoves(ctx, store.MoveQueryFilter{
		Query:      filters.Query,
		Type:       filters.Type,
		Category:   filters.Category,
		Generation: filters.Generation,
		Limit:      fetchLimit,
		Offset:     offset,
	})
	if err != nil {
		return Paginated[MoveSummary]{}, err
	}

	hasMore := false
	if limit != nil && len(rows) > *limit {
		hasMore = true
		rows = rows[:*limit]
	}

	items := make([]MoveSummary, 0, len(rows))
	for _, r := range rows {
		items = append(items, toMoveSummary(r))
	}
	return Paginated[MoveSummary]{Items: items, HasMore: hasMore}, nil
}

func (s *Service) GetMove(ctx context.Context, idOrName string) (*MoveEntry, error) {
	m, err := s.store.FindMoveByIDOrName(ctx, idOrName)
	if err != nil || m == nil {
		return nil, err
	}

	recModels, err := s.store.ListMoveGenerationRecords(ctx, m.ID)
	if err != nil {
		return nil, err
	}

	return &MoveEntry{
		MoveSummary:  toMoveSummary(*m),
		EffectDetail: derefStr(m.EffectDetail),
		Generations:  mapGenerationRecords(recModels),
		Source:       buildSourceMetaPtr(m.SourceURL, m.SourceTitle, m.SourceFetchedAt),
	}, nil
}

func (s *Service) GetMovePosition(ctx context.Context, moveID int, filters MoveListFilters) (*int, error) {
	return s.store.PositionMoveByID(ctx, moveID, store.MoveQueryFilter{
		Query:      filters.Query,
		Type:       filters.Type,
		Category:   filters.Category,
		Generation: filters.Generation,
	})
}
