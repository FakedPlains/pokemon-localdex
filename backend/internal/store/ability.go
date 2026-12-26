package store

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

// ── GORM Table Model: abilities ──

type AbilityModel struct {
	ID                   int     `gorm:"column:id;primaryKey"`
	NameZh               string  `gorm:"column:name_zh"`
	NameJa               *string `gorm:"column:name_ja"`
	NameEn               *string `gorm:"column:name_en"`
	Description          *string `gorm:"column:description"`
	EffectDetail         *string `gorm:"column:effect_detail"`
	IntroducedGeneration *int    `gorm:"column:introduced_generation"`
	SourceURL            *string `gorm:"column:source_url"`
	SourceTitle          *string `gorm:"column:source_title"`
	SourceFetchedAt      *string `gorm:"column:source_fetched_at"`
}

func (AbilityModel) TableName() string { return "abilities" }

type AbilityQueryFilter struct {
	Query      string
	Generation *int
	Limit      *int
	Offset     int
}

func applyAbilityFilter(tx *gorm.DB, f AbilityQueryFilter) *gorm.DB {
	if f.Query != "" {
		v := likeContains(f.Query)
		tx = tx.Where(`(name_zh LIKE ? ESCAPE '\' OR name_ja LIKE ? ESCAPE '\' OR LOWER(name_en) LIKE LOWER(?) ESCAPE '\')`, v, v, v)
	}
	if f.Generation != nil && *f.Generation > 0 {
		tx = tx.Where("introduced_generation = ?", *f.Generation)
	}
	return tx
}

// ── Single-Table Queries ──

func (s *Store) ListAbilities(ctx context.Context, filter AbilityQueryFilter) ([]AbilityModel, error) {
	tx := applyAbilityFilter(s.gdb.WithContext(ctx).Model(&AbilityModel{}), filter).
		Select("id", "name_zh", "name_ja", "name_en", "description", "introduced_generation").
		Order("id ASC")
	if filter.Limit != nil {
		tx = tx.Limit(*filter.Limit).Offset(filter.Offset)
	}
	var rows []AbilityModel
	err := tx.Find(&rows).Error
	return rows, err
}

func (s *Store) FindAbilityByIDOrName(ctx context.Context, idOrName string) (*AbilityModel, error) {
	return findByIDOrName[AbilityModel](ctx, s.gdb, idOrName)
}

func (s *Store) ListAbilityGenerationRecords(ctx context.Context, abilityID int) ([]GenerationRecordRow, error) {
	return s.listGenerationRecords(ctx, "ability_generation_records", "ability_id", abilityID)
}

func (s *Store) PositionAbilityByID(ctx context.Context, id int, filter AbilityQueryFilter) (*int, error) {
	return s.positionByID(ctx, &AbilityModel{}, id, func(tx *gorm.DB) *gorm.DB {
		return applyAbilityFilter(tx, filter)
	})
}

func (s *Store) FindAbilitiesByIDs(ctx context.Context, abilityIDs []int) ([]AbilityModel, error) {
	ids := uniqueInts(abilityIDs)
	out := make([]AbilityModel, 0, len(ids))
	for _, chunk := range chunkInts(ids, inChunkSize) {
		var rows []AbilityModel
		if err := s.gdb.WithContext(ctx).
			Select("id", "name_zh", "name_en", "description").
			Where("id IN ?", chunk).
			Find(&rows).Error; err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return out, nil
}

func (s *Store) ListAllAbilitiesForResolve(ctx context.Context) ([]AbilityModel, error) {
	var rows []AbilityModel
	err := s.gdb.WithContext(ctx).Select("id", "name_zh", "name_ja", "name_en").Find(&rows).Error
	return rows, err
}

func (s *Store) SearchAbilities(ctx context.Context, query string, limit int) ([]AbilityModel, error) {
	v := likeContains(query)
	var rows []AbilityModel
	err := s.gdb.WithContext(ctx).
		Select("id", "name_zh", "name_en", "description").
		Where(`name_zh LIKE ? ESCAPE '\' OR LOWER(name_en) LIKE LOWER(?) ESCAPE '\' OR name_ja LIKE ? ESCAPE '\'`, v, v, v).
		Order("id ASC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

func (s *Store) FindAbilityNameEn(ctx context.Context, id int, nameZh string) (string, error) {
	db := s.gdb.WithContext(ctx)
	if id > 0 {
		var row AbilityModel
		err := db.Select("name_en").Where("id = ?", id).Take(&row).Error
		if err == nil && row.NameEn != nil && *row.NameEn != "" {
			return *row.NameEn, nil
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return "", err
		}
	}
	if nameZh != "" {
		var row AbilityModel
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

func (s *Store) FindAbilityIDByNameZh(ctx context.Context, nameZh string) (int, error) {
	var row AbilityModel
	err := s.gdb.WithContext(ctx).Select("id").Where("name_zh = ?", nameZh).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return row.ID, nil
}
