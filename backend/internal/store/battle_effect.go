package store

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

// ── Battle Effect Modifier Single-Table Queries ──

type BattleEffectModifierRow struct {
	ModifierValue *float64 `gorm:"column:modifier_value"`
	EffectType    int      `gorm:"column:effect_type"`
	AffectedStat  *int     `gorm:"column:affected_stat"`
}

func (s *Store) FindBattleEffectModifier(ctx context.Context, kind string, entityID int, generation int) (*BattleEffectModifierRow, error) {
	var effectTable, idCol string
	switch kind {
	case "ability":
		effectTable = "ability_battle_effects"
		idCol = "ability_id"
	case "item":
		effectTable = "item_battle_effects"
		idCol = "item_id"
	default:
		return nil, nil
	}

	tx := s.gdb.WithContext(ctx).Table(effectTable).
		Select("modifier_value", "effect_type", "affected_stat").
		Where(idCol+" = ? AND modifier_type = 1 AND effect_type IN ?", entityID, []int{101, 201, 202, 203, 204, 305})
	if generation > 0 {
		tx = tx.Where("generation_start <= ? AND (generation_end IS NULL OR generation_end >= ?)", generation, generation)
	}

	var row BattleEffectModifierRow
	if err := tx.Order("priority ASC").Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}
