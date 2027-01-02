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

// FindEvolutionChainID resolves the canonical evolution family chain_id containing pokemonID.
func (s *Store) FindEvolutionChainID(ctx context.Context, pokemonID int) (int, bool, error) {
	var row struct {
		ChainID int `gorm:"column:chain_id"`
	}
	err := s.gdb.WithContext(ctx).
		Model(&EvolutionChainModel{}).
		Select("chain_id").
		Where("to_pokemon_id = ? OR from_pokemon_id = ?", pokemonID, pokemonID).
		Order("chain_id ASC").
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
		Order("sort_order ASC, id ASC").
		Find(&rows).Error
	return rows, err
}

// ── Single-Table Writes & Merge Primitives ──

// ListEvolutionChainsOverlapping returns all existing chain_ids and rows overlapping chainID
// or any species in pokemonIDs (closing over transitive overlaps in legacy unmigrated tables).
func (s *Store) ListEvolutionChainsOverlapping(
	ctx context.Context,
	chainID int,
	pokemonIDs []int,
) ([]int, []EvolutionChainModel, error) {
	db := s.gdb.WithContext(ctx)

	queriedPIDs := make(map[int]bool, len(pokemonIDs)*2)
	pendingPIDs := uniqueInts(pokemonIDs)
	chainSet := make(map[int]bool)
	fetchedChains := make(map[int]bool)
	if chainID > 0 {
		chainSet[chainID] = true
	}

	var allRows []EvolutionChainModel
	// At most 3 passes to capture any transitive overlap across legacy split chain_ids.
	for pass := 0; pass < 3; pass++ {
		var batchPIDs []int
		for _, pid := range pendingPIDs {
			if pid > 0 && !queriedPIDs[pid] {
				queriedPIDs[pid] = true
				batchPIDs = append(batchPIDs, pid)
			}
		}
		pendingPIDs = nil

		for _, chunk := range chunkInts(batchPIDs, inChunkSize) {
			var found []int
			if err := db.Model(&EvolutionChainModel{}).
				Distinct("chain_id").
				Where("from_pokemon_id IN ? OR to_pokemon_id IN ?", chunk, chunk).
				Pluck("chain_id", &found).Error; err != nil {
				return nil, nil, err
			}
			for _, cid := range found {
				if cid > 0 {
					chainSet[cid] = true
				}
			}
		}

		var unfetched []int
		for cid := range chainSet {
			if !fetchedChains[cid] {
				fetchedChains[cid] = true
				unfetched = append(unfetched, cid)
			}
		}
		if len(unfetched) == 0 {
			break
		}

		for _, chunk := range chunkInts(unfetched, inChunkSize) {
			var rows []EvolutionChainModel
			if err := db.Where("chain_id IN ?", chunk).
				Order("chain_id ASC, sort_order ASC, id ASC").
				Find(&rows).Error; err != nil {
				return nil, nil, err
			}
			allRows = append(allRows, rows...)
			for _, r := range rows {
				if r.FromPokemonID != nil && *r.FromPokemonID > 0 && !queriedPIDs[*r.FromPokemonID] {
					pendingPIDs = append(pendingPIDs, *r.FromPokemonID)
				}
				if r.ToPokemonID > 0 && !queriedPIDs[r.ToPokemonID] {
					pendingPIDs = append(pendingPIDs, r.ToPokemonID)
				}
			}
		}
		if len(pendingPIDs) == 0 {
			break
		}
	}

	affected := make([]int, 0, len(chainSet))
	for cid := range chainSet {
		affected = append(affected, cid)
	}
	return uniqueInts(affected), allRows, nil
}

// ReplaceEvolutionChainsByIDs atomically deletes rows under deleteChainIDs and inserts newRows.
// Guards against empty valid newRows before deleting so transient/empty parses never wipe chains.
func (s *Store) ReplaceEvolutionChainsByIDs(
	ctx context.Context,
	deleteChainIDs []int,
	newRows []EvolutionChainModel,
) (int, error) {
	if len(newRows) == 0 {
		return 0, nil
	}

	prepared := make([]EvolutionChainModel, 0, len(newRows))
	delIDs := make([]int, 0, len(deleteChainIDs)+len(newRows))
	delIDs = append(delIDs, deleteChainIDs...)
	for _, r := range newRows {
		if r.ChainID <= 0 || r.FromPokemonID == nil || *r.FromPokemonID <= 0 || r.ToPokemonID <= 0 || *r.FromPokemonID == r.ToPokemonID {
			continue
		}
		r.ID = 0
		prepared = append(prepared, r)
		delIDs = append(delIDs, r.ChainID)
	}
	if len(prepared) == 0 {
		return 0, nil
	}

	db := s.gdb.WithContext(ctx)
	for _, chunk := range chunkInts(uniqueInts(delIDs), inChunkSize) {
		if err := db.Where("chain_id IN ?", chunk).Delete(&EvolutionChainModel{}).Error; err != nil {
			return 0, err
		}
	}
	for _, batch := range chunkSlice(prepared, inChunkSize) {
		if err := db.Create(&batch).Error; err != nil {
			return 0, err
		}
	}
	return len(prepared), nil
}
