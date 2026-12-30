package store

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

// ── Battle Effect Modifier Single-Table Queries ──

type BattleEffectModifierRow struct {
	EntityID      int      `gorm:"column:entity_id"`
	ModifierValue *float64 `gorm:"column:modifier_value"`
	EffectType    int      `gorm:"column:effect_type"`
	AffectedStat  *int     `gorm:"column:affected_stat"`
}

func battleEffectTableAndCol(kind string) (table, idCol string, ok bool) {
	switch kind {
	case "ability":
		return "ability_battle_effects", "ability_id", true
	case "item":
		return "item_battle_effects", "item_id", true
	default:
		return "", "", false
	}
}

func (s *Store) FindBattleEffectModifier(ctx context.Context, kind string, entityID int, generation int) (*BattleEffectModifierRow, error) {
	effectTable, idCol, ok := battleEffectTableAndCol(kind)
	if !ok {
		return nil, nil
	}

	tx := s.gdb.WithContext(ctx).Table(effectTable).
		Select(idCol+" AS entity_id", "modifier_value", "effect_type", "affected_stat").
		Where(idCol+" = ? AND modifier_type = 1 AND effect_type IN ?", entityID, []int{101, 201, 202, 203, 204, 305})
	if generation > 0 {
		tx = tx.Where("generation_start <= ? AND (generation_end IS NULL OR generation_end >= ?)", generation, generation)
	} else {
		// Champions (Gen 0) uses current/latest mechanics; avoid picking superseded historical generation rows.
		tx = tx.Where("generation_end IS NULL")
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

// FindBattleEffectModifiersByIDs batch-fetches the highest-priority (lowest priority value)
// damage/stat modifier per entity ID for a generation via chunked IN queries.
func (s *Store) FindBattleEffectModifiersByIDs(ctx context.Context, kind string, entityIDs []int, generation int) (map[int]BattleEffectModifierRow, error) {
	effectTable, idCol, ok := battleEffectTableAndCol(kind)
	if !ok {
		return make(map[int]BattleEffectModifierRow), nil
	}
	ids := uniqueInts(entityIDs)
	out := make(map[int]BattleEffectModifierRow, len(ids))
	if len(ids) == 0 {
		return out, nil
	}

	effectTypes := []int{101, 201, 202, 203, 204, 305}
	for _, chunk := range chunkInts(ids, inChunkSize) {
		tx := s.gdb.WithContext(ctx).Table(effectTable).
			Select(idCol+" AS entity_id", "modifier_value", "effect_type", "affected_stat").
			Where(idCol+" IN ? AND modifier_type = 1 AND effect_type IN ?", chunk, effectTypes)
		if generation > 0 {
			tx = tx.Where("generation_start <= ? AND (generation_end IS NULL OR generation_end >= ?)", generation, generation)
		} else {
			// Champions (Gen 0) uses current/latest mechanics; avoid picking superseded historical generation rows.
			tx = tx.Where("generation_end IS NULL")
		}
		var rows []BattleEffectModifierRow
		if err := tx.Order("priority ASC").Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			if _, exists := out[r.EntityID]; !exists {
				out[r.EntityID] = r
			}
		}
	}
	return out, nil
}
