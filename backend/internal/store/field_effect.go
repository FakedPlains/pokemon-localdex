package store

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ── GORM Table Models: Field Effects ──

type FieldEffectModel struct {
	ID                   int     `gorm:"column:id;primaryKey"`
	Kind                 int     `gorm:"column:kind"`
	Key                  string  `gorm:"column:key"`
	NameZh               string  `gorm:"column:name_zh"`
	NameEn               *string `gorm:"column:name_en"`
	NameJa               *string `gorm:"column:name_ja"`
	Description          *string `gorm:"column:description"`
	IntroducedGeneration *int    `gorm:"column:introduced_generation"`
	MaxTurns             *int    `gorm:"column:max_turns"`
	MaxLayers            *int    `gorm:"column:max_layers"`
	SourceURL            *string `gorm:"column:source_url"`
	SourceTitle          *string `gorm:"column:source_title"`
	SourceFetchedAt      *string `gorm:"column:source_fetched_at"`
}

func (FieldEffectModel) TableName() string { return "field_effects" }

type FieldEffectModifierModel struct {
	ID                   int      `gorm:"column:id;primaryKey"`
	FieldEffectID        int      `gorm:"column:field_effect_id"`
	EffectType           int      `gorm:"column:effect_type"`
	Trigger              int      `gorm:"column:trigger"`
	Target               int      `gorm:"column:target"`
	ModifierType         int      `gorm:"column:modifier_type"`
	ModifierValue        *float64 `gorm:"column:modifier_value"`
	AffectedStat         *int     `gorm:"column:affected_stat"`
	AffectedType         *int     `gorm:"column:affected_type"`
	AffectedMoveFlag     *int     `gorm:"column:affected_move_flag"`
	AffectedMoveCategory *int     `gorm:"column:affected_move_category"`
	ConditionKey         *string  `gorm:"column:condition_key"`
	Params               *string  `gorm:"column:params"`
	GenerationStart      int      `gorm:"column:generation_start"`
	GenerationEnd        *int     `gorm:"column:generation_end"`
	Priority             int      `gorm:"column:priority"`
	Note                 *string  `gorm:"column:note"`
}

func (FieldEffectModifierModel) TableName() string { return "field_effect_modifiers" }

type FieldEffectSourceModel struct {
	ID              int      `gorm:"column:id;primaryKey"`
	FieldEffectID   int      `gorm:"column:field_effect_id"`
	SourceType      int      `gorm:"column:source_type"`
	SourceID        int      `gorm:"column:source_id"`
	TriggerMethod   int      `gorm:"column:trigger_method"`
	Layers          *int     `gorm:"column:layers"`
	TurnsOverride   *int     `gorm:"column:turns_override"`
	ConditionKey    *string  `gorm:"column:condition_key"`
	Probability     *float64 `gorm:"column:probability"`
	GenerationStart int      `gorm:"column:generation_start"`
	GenerationEnd   *int     `gorm:"column:generation_end"`
	Note            *string  `gorm:"column:note"`
}

func (FieldEffectSourceModel) TableName() string { return "field_effect_sources" }

// ── Single-Table Queries ──

func (s *Store) ListFieldEffects(ctx context.Context, kind *int, query string) ([]FieldEffectModel, error) {
	tx := s.gdb.WithContext(ctx).Model(&FieldEffectModel{})
	if kind != nil {
		tx = tx.Where("kind = ?", *kind)
	}
	if query != "" {
		v := likeContains(query)
		tx = tx.Where(`name_zh LIKE ? ESCAPE '\' OR LOWER(name_en) LIKE LOWER(?) ESCAPE '\' OR name_ja LIKE ? ESCAPE '\' OR description LIKE ? ESCAPE '\'`, v, v, v, v)
	}
	var rows []FieldEffectModel
	err := tx.Order("kind ASC, id ASC").Find(&rows).Error
	return rows, err
}

func (s *Store) FindFieldEffectByID(ctx context.Context, id int) (*FieldEffectModel, error) {
	var r FieldEffectModel
	err := s.gdb.WithContext(ctx).Where("id = ?", id).First(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *Store) ListFieldEffectModifiers(ctx context.Context, fieldEffectID int) ([]FieldEffectModifierModel, error) {
	var rows []FieldEffectModifierModel
	err := s.gdb.WithContext(ctx).Where("field_effect_id = ?", fieldEffectID).Order("priority ASC, id ASC").Find(&rows).Error
	return rows, err
}

func (s *Store) ListFieldEffectGenerationRecords(ctx context.Context, fieldEffectID int) ([]GenerationRecordRow, error) {
	return s.listGenerationRecords(ctx, "field_effect_generation_records", "field_effect_id", fieldEffectID)
}

func (s *Store) ListFieldEffectSources(ctx context.Context, fieldEffectID int) ([]FieldEffectSourceModel, error) {
	var rows []FieldEffectSourceModel
	err := s.gdb.WithContext(ctx).Where("field_effect_id = ?", fieldEffectID).Order("source_type ASC, source_id ASC").Find(&rows).Error
	return rows, err
}

func (s *Store) SearchFieldEffects(ctx context.Context, query string, limit int) ([]FieldEffectModel, error) {
	v := likeContains(query)
	var rows []FieldEffectModel
	err := s.gdb.WithContext(ctx).
		Select("id", "kind", "name_zh", "name_en", "description").
		Where(`name_zh LIKE ? ESCAPE '\' OR LOWER(name_en) LIKE LOWER(?) ESCAPE '\' OR name_ja LIKE ? ESCAPE '\' OR description LIKE ? ESCAPE '\'`, v, v, v, v).
		Order("kind ASC, id ASC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

// ── Single-Table Writes ──

// UpsertFieldEffect writes one field_effects row keyed by unique (kind, key).
func (s *Store) UpsertFieldEffect(ctx context.Context, row *FieldEffectModel) (int, error) {
	cp := *row
	cp.ID = 0
	err := s.gdb.WithContext(ctx).
		Clauses(
			clause.OnConflict{
				Columns: []clause.Column{{Name: "kind"}, {Name: "key"}},
				DoUpdates: clause.Assignments(map[string]any{
					"name_zh":               gorm.Expr("EXCLUDED.name_zh"),
					"name_en":               gorm.Expr("COALESCE(EXCLUDED.name_en, field_effects.name_en)"),
					"name_ja":               gorm.Expr("COALESCE(EXCLUDED.name_ja, field_effects.name_ja)"),
					"description":           gorm.Expr("COALESCE(EXCLUDED.description, field_effects.description)"),
					"introduced_generation": gorm.Expr("COALESCE(EXCLUDED.introduced_generation, field_effects.introduced_generation)"),
					"max_turns":             gorm.Expr("COALESCE(EXCLUDED.max_turns, field_effects.max_turns)"),
					"max_layers":            gorm.Expr("COALESCE(EXCLUDED.max_layers, field_effects.max_layers)"),
					"source_url":            gorm.Expr("COALESCE(EXCLUDED.source_url, field_effects.source_url)"),
					"source_title":          gorm.Expr("COALESCE(EXCLUDED.source_title, field_effects.source_title)"),
					"source_fetched_at":     gorm.Expr("COALESCE(EXCLUDED.source_fetched_at, field_effects.source_fetched_at)"),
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

func (s *Store) UpsertFieldEffectGenerationRecords(ctx context.Context, fieldEffectID int, rows []GenerationRecordUpsert) error {
	return s.upsertGenerationRecords(ctx, "field_effect_generation_records", "field_effect_id", fieldEffectID, rows)
}
