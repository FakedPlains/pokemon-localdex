package store

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

// ── GORM Table Model: evolution_chains ──

type EvolutionChainModel struct {
	ID                 int     `gorm:"column:id;primaryKey"`
	ChainID            int     `gorm:"column:chain_id"`
	FromPokemonID      *int    `gorm:"column:from_pokemon_id"`
	ToPokemonID        int     `gorm:"column:to_pokemon_id"`
	FromFormID         *int    `gorm:"column:from_form_id"`
	ToFormID           *int    `gorm:"column:to_form_id"`
	Stage              int     `gorm:"column:stage"`
	SortOrder          int     `gorm:"column:sort_order"`
	EvolutionMethod    *string `gorm:"column:evolution_method"`
	EvolutionCondition *string `gorm:"column:evolution_condition"`
	EvolutionItem      *string `gorm:"column:evolution_item"`
	EvolutionLevel     *int    `gorm:"column:evolution_level"`
	Notes              *string `gorm:"column:notes"`
}

func (EvolutionChainModel) TableName() string { return "evolution_chains" }

// ── Single-Table Queries ──

func (s *Store) FindEvolutionChainID(ctx context.Context, pokemonID int) (int, bool, error) {
	var row struct {
		ChainID int `gorm:"column:chain_id"`
	}
	err := s.gdb.WithContext(ctx).
		Model(&EvolutionChainModel{}).
		Select("chain_id").
		Where("to_pokemon_id = ? OR from_pokemon_id = ?", pokemonID, pokemonID).
		Group("chain_id").
		Order("COUNT(*) DESC, chain_id ASC").
		Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return row.ChainID, true, nil
}

func (s *Store) ListEvolutionStepsByChainID(ctx context.Context, chainID int) ([]EvolutionChainModel, error) {
	var rows []EvolutionChainModel
	err := s.gdb.WithContext(ctx).
		Where("chain_id = ?", chainID).
		Order("sort_order ASC").
		Find(&rows).Error
	return rows, err
}

// ── Single-Table Writes ──

// ReplaceEvolutionChain replaces all evolution_chains edges belonging to chainID.
// Guards against empty rows before deleting so a transient/empty parse never wipes existing chains.
func (s *Store) ReplaceEvolutionChain(ctx context.Context, chainID int, rows []EvolutionChainModel) (int, error) {
	if chainID <= 0 || len(rows) == 0 {
		return 0, nil
	}
	db := s.gdb.WithContext(ctx)
	if err := db.Where("chain_id = ?", chainID).Delete(&EvolutionChainModel{}).Error; err != nil {
		return 0, err
	}
	prepared := make([]EvolutionChainModel, len(rows))
	for i, r := range rows {
		r.ID = 0
		r.ChainID = chainID
		prepared[i] = r
	}
	for _, batch := range chunkSlice(prepared, inChunkSize) {
		if err := db.Create(&batch).Error; err != nil {
			return 0, err
		}
	}
	return len(prepared), nil
}

// UpsertFormChangeChainRow upserts one synthetic form-change edge (mega/gigantamax/primal/fusion/ultra-burst).
func (s *Store) UpsertFormChangeChainRow(ctx context.Context, row *EvolutionChainModel) error {
	db := s.gdb.WithContext(ctx)
	var existing EvolutionChainModel
	q := db.Select("id").
		Where("chain_id = ? AND from_pokemon_id = ? AND to_pokemon_id = ? AND to_form_id = ? AND evolution_method = ?",
			row.ChainID, row.FromPokemonID, row.ToPokemonID, row.ToFormID, row.EvolutionMethod)
	if row.FromFormID == nil {
		q = q.Where("from_form_id IS NULL")
	} else {
		q = q.Where("from_form_id = ?", *row.FromFormID)
	}
	err := q.Take(&existing).Error
	if err == nil && existing.ID > 0 {
		return db.Model(&EvolutionChainModel{}).
			Where("id = ?", existing.ID).
			Updates(map[string]any{
				"sort_order":          row.SortOrder,
				"evolution_condition": row.EvolutionCondition,
				"evolution_item":      row.EvolutionItem,
			}).Error
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	cp := *row
	cp.ID = 0
	return db.Create(&cp).Error
}
