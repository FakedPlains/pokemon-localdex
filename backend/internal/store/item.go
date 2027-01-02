package store

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ── GORM Table Model: items ──

type ItemModel struct {
	ID                   int     `gorm:"column:id;primaryKey"`
	NameZh               string  `gorm:"column:name_zh"`
	NameJa               *string `gorm:"column:name_ja"`
	NameEn               *string `gorm:"column:name_en"`
	Category             *string `gorm:"column:category"`
	EffectSummary        *string `gorm:"column:effect_summary"`
	EffectDetail         *string `gorm:"column:effect_detail"`
	IntroducedGeneration *int    `gorm:"column:introduced_generation"`
	ImageURL             *string `gorm:"column:image_url"`
	SourceURL            *string `gorm:"column:source_url"`
	SourceTitle          *string `gorm:"column:source_title"`
	SourceFetchedAt      *string `gorm:"column:source_fetched_at"`
}

func (ItemModel) TableName() string { return "items" }

type ItemQueryFilter struct {
	Query    string
	Category string
	Limit    *int
	Offset   int
}

func applyItemFilter(tx *gorm.DB, f ItemQueryFilter) *gorm.DB {
	if f.Query != "" {
		v := likeContains(f.Query)
		tx = tx.Where(`(name_zh LIKE ? ESCAPE '\' OR name_ja LIKE ? ESCAPE '\' OR LOWER(name_en) LIKE LOWER(?) ESCAPE '\' OR effect_summary LIKE ? ESCAPE '\')`, v, v, v, v)
	}
	if f.Category != "" {
		tx = tx.Where("category = ?", f.Category)
	}
	return tx
}

// ── Single-Table Queries ──

func (s *Store) ListItems(ctx context.Context, filter ItemQueryFilter) ([]ItemModel, error) {
	tx := applyItemFilter(s.gdb.WithContext(ctx).Model(&ItemModel{}), filter).
		Select("id", "name_zh", "name_ja", "name_en", "category", "effect_summary", "image_url").
		Order("id ASC")
	if filter.Limit != nil {
		tx = tx.Limit(*filter.Limit).Offset(filter.Offset)
	}
	var rows []ItemModel
	err := tx.Find(&rows).Error
	return rows, err
}

func (s *Store) FindItemByIDOrName(ctx context.Context, idOrName string) (*ItemModel, error) {
	return findByIDOrName[ItemModel](ctx, s.gdb, idOrName)
}

func (s *Store) ListItemGenerationRecords(ctx context.Context, itemID int) ([]GenerationRecordRow, error) {
	return s.listGenerationRecords(ctx, "item_generation_records", "item_id", itemID)
}

func (s *Store) PositionItemByID(ctx context.Context, id int, filter ItemQueryFilter) (*int, error) {
	return s.positionByID(ctx, &ItemModel{}, id, func(tx *gorm.DB) *gorm.DB {
		return applyItemFilter(tx, filter)
	})
}

func (s *Store) FindItemsByIDs(ctx context.Context, itemIDs []int) ([]ItemModel, error) {
	ids := uniqueInts(itemIDs)
	out := make([]ItemModel, 0, len(ids))
	for _, chunk := range chunkInts(ids, inChunkSize) {
		var rows []ItemModel
		if err := s.gdb.WithContext(ctx).
			Select("id", "name_zh", "name_en", "image_url").
			Where("id IN ?", chunk).
			Find(&rows).Error; err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return out, nil
}

func (s *Store) ListAllItemsForResolve(ctx context.Context) ([]ItemModel, error) {
	var rows []ItemModel
	err := s.gdb.WithContext(ctx).Select("id", "name_zh", "name_ja", "name_en", "image_url").Order("id ASC").Find(&rows).Error
	return rows, err
}

func (s *Store) SearchItems(ctx context.Context, query string, limit int) ([]ItemModel, error) {
	v := likeContains(query)
	var rows []ItemModel
	err := s.gdb.WithContext(ctx).
		Select("id", "name_zh", "name_en", "effect_summary", "image_url").
		Where(`name_zh LIKE ? ESCAPE '\' OR LOWER(name_en) LIKE LOWER(?) ESCAPE '\' OR name_ja LIKE ? ESCAPE '\' OR effect_summary LIKE ? ESCAPE '\'`, v, v, v, v).
		Order("id ASC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

func (s *Store) FindItemNameEn(ctx context.Context, id int, nameZh string) (string, error) {
	db := s.gdb.WithContext(ctx)
	if id > 0 {
		var row ItemModel
		err := db.Select("name_en").Where("id = ?", id).Take(&row).Error
		if err == nil && row.NameEn != nil && *row.NameEn != "" {
			return *row.NameEn, nil
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return "", err
		}
	}
	if nameZh != "" {
		var row ItemModel
		err := db.Select("name_en").Where("name_zh = ?", nameZh).Take(&row).Error
		if err == nil && row.NameEn != nil && *row.NameEn != "" {
			return *row.NameEn, nil
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return "", err
		}
	}
	return "", nil
}

func (s *Store) FindItemIDByNameZh(ctx context.Context, nameZh string) (int, error) {
	var row ItemModel
	err := s.gdb.WithContext(ctx).Select("id").Where("name_zh = ?", nameZh).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return row.ID, nil
}

// ── Single-Table Writes ──

// UpsertItem writes one item row keyed by its unique Simplified Chinese name (`name_zh`),
// preserving non-null metadata fields when incoming values are nil.
func (s *Store) UpsertItem(ctx context.Context, row *ItemModel) (int, error) {
	cp := *row
	cp.ID = 0
	err := s.gdb.WithContext(ctx).
		Clauses(
			clause.OnConflict{
				Columns: []clause.Column{{Name: "name_zh"}},
				DoUpdates: clause.Assignments(map[string]any{
					"name_ja":               gorm.Expr("COALESCE(EXCLUDED.name_ja, items.name_ja)"),
					"name_en":               gorm.Expr("COALESCE(EXCLUDED.name_en, items.name_en)"),
					"category":              gorm.Expr("COALESCE(EXCLUDED.category, items.category)"),
					"effect_summary":        gorm.Expr("COALESCE(EXCLUDED.effect_summary, items.effect_summary)"),
					"effect_detail":         gorm.Expr("COALESCE(EXCLUDED.effect_detail, items.effect_detail)"),
					"introduced_generation": gorm.Expr("COALESCE(EXCLUDED.introduced_generation, items.introduced_generation)"),
					"image_url":             gorm.Expr("COALESCE(EXCLUDED.image_url, items.image_url)"),
					"source_url":            gorm.Expr("COALESCE(EXCLUDED.source_url, items.source_url)"),
					"source_title":          gorm.Expr("COALESCE(EXCLUDED.source_title, items.source_title)"),
					"source_fetched_at":     gorm.Expr("COALESCE(EXCLUDED.source_fetched_at, items.source_fetched_at)"),
				}),
			},
			clause.Returning{Columns: []clause.Column{{Name: "id"}}},
		).
		Create(&cp).Error
	if err != nil {
		return 0, err
	}
	row.ID = cp.ID
	return cp.ID, nil
}

func (s *Store) UpsertItemGenerationRecords(ctx context.Context, itemID int, rows []GenerationRecordUpsert) error {
	return s.upsertGenerationRecords(ctx, "item_generation_records", "item_id", itemID, rows)
}
