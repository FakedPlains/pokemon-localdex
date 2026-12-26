package store

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

// ── GORM Table Model: moves ──

type MoveModel struct {
	ID                   int     `gorm:"column:id;primaryKey"`
	NameZh               string  `gorm:"column:name_zh"`
	NameJa               *string `gorm:"column:name_ja"`
	NameEn               *string `gorm:"column:name_en"`
	TypeName             *string `gorm:"column:type_name"`
	Category             *string `gorm:"column:category"`
	Power                *int    `gorm:"column:power"`
	Accuracy             *int    `gorm:"column:accuracy"`
	PP                   *int    `gorm:"column:pp"`
	Description          *string `gorm:"column:description"`
	EffectDetail         *string `gorm:"column:effect_detail"`
	IntroducedGeneration *int    `gorm:"column:introduced_generation"`
	SourceURL            *string `gorm:"column:source_url"`
	SourceTitle          *string `gorm:"column:source_title"`
	SourceFetchedAt      *string `gorm:"column:source_fetched_at"`
}

func (MoveModel) TableName() string { return "moves" }

type MoveQueryFilter struct {
	Query      string
	Type       string
	Category   string
	Generation *int
	Limit      *int
	Offset     int
}

func applyMoveFilter(tx *gorm.DB, f MoveQueryFilter) *gorm.DB {
	if f.Query != "" {
		v := likeContains(f.Query)
		tx = tx.Where(`(name_zh LIKE ? ESCAPE '\' OR name_ja LIKE ? ESCAPE '\' OR LOWER(name_en) LIKE LOWER(?) ESCAPE '\' OR CAST(id AS TEXT) LIKE ? ESCAPE '\')`, v, v, v, v)
	}
	if f.Type != "" {
		tx = tx.Where("type_name = ?", f.Type)
	}
	if f.Category != "" {
		tx = tx.Where("category = ?", f.Category)
	}
	if f.Generation != nil && *f.Generation > 0 {
		tx = tx.Where("introduced_generation = ?", *f.Generation)
	}
	return tx
}

// ── Single-Table Queries ──

func (s *Store) ListMoves(ctx context.Context, filter MoveQueryFilter) ([]MoveModel, error) {
	tx := applyMoveFilter(s.gdb.WithContext(ctx).Model(&MoveModel{}), filter).
		Select("id", "name_zh", "name_ja", "name_en", "type_name", "category", "power", "accuracy", "pp", "description", "introduced_generation").
		Order("id ASC")
	if filter.Limit != nil {
		tx = tx.Limit(*filter.Limit).Offset(filter.Offset)
	}
	var rows []MoveModel
	err := tx.Find(&rows).Error
	return rows, err
}

func (s *Store) FindMoveByIDOrName(ctx context.Context, idOrName string) (*MoveModel, error) {
	return findByIDOrName[MoveModel](ctx, s.gdb, idOrName)
}

func (s *Store) ListMoveGenerationRecords(ctx context.Context, moveID int) ([]GenerationRecordRow, error) {
	return s.listGenerationRecords(ctx, "move_generation_records", "move_id", moveID)
}

func (s *Store) PositionMoveByID(ctx context.Context, id int, filter MoveQueryFilter) (*int, error) {
	return s.positionByID(ctx, &MoveModel{}, id, func(tx *gorm.DB) *gorm.DB {
		return applyMoveFilter(tx, filter)
	})
}

func (s *Store) FindMovesByIDs(ctx context.Context, moveIDs []int) ([]MoveModel, error) {
	ids := uniqueInts(moveIDs)
	out := make([]MoveModel, 0, len(ids))
	for _, chunk := range chunkInts(ids, inChunkSize) {
		var rows []MoveModel
		if err := s.gdb.WithContext(ctx).
			Select("id", "name_zh", "name_en", "type_name", "category", "power", "accuracy", "pp", "description").
			Where("id IN ?", chunk).
			Find(&rows).Error; err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return out, nil
}

func (s *Store) ListAllMovesForResolve(ctx context.Context) ([]MoveModel, error) {
	var rows []MoveModel
	err := s.gdb.WithContext(ctx).
		Select("id", "name_zh", "name_ja", "name_en", "type_name", "category", "power").
		Find(&rows).Error
	return rows, err
}

func (s *Store) SearchMoves(ctx context.Context, query string, limit int) ([]MoveModel, error) {
	v := likeContains(query)
	var rows []MoveModel
	err := s.gdb.WithContext(ctx).
		Select("id", "name_zh", "name_en", "type_name", "category", "power").
		Where(`name_zh LIKE ? ESCAPE '\' OR LOWER(name_en) LIKE LOWER(?) ESCAPE '\' OR name_ja LIKE ? ESCAPE '\'`, v, v, v).
		Order("id ASC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

func (s *Store) FindMoveNameEn(ctx context.Context, id int, nameZh string) (string, error) {
	db := s.gdb.WithContext(ctx)
	if id > 0 {
		var row MoveModel
		err := db.Select("name_en").Where("id = ?", id).Take(&row).Error
		if err == nil && row.NameEn != nil && *row.NameEn != "" {
			return *row.NameEn, nil
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return "", err
		}
	}
	if nameZh != "" {
		var row MoveModel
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
