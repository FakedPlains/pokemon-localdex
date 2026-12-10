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
