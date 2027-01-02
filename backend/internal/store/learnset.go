package store

import (
	"context"
	"errors"

	"github.com/fakedplains/pokemon-localdex/internal/utils"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ── GORM Table Model: pokemon_moves ──

type PokemonMoveModel struct {
	ID              int     `gorm:"column:id;primaryKey"`
	PokemonID       int     `gorm:"column:pokemon_id"`
	FormID          int     `gorm:"column:form_id"`
	MoveID          *int    `gorm:"column:move_id"`
	MoveNameZh      string  `gorm:"column:move_name_zh"`
	Generation      int     `gorm:"column:generation"`
	GameVersionCode *string `gorm:"column:game_version_code"`
	LearnMethod     string  `gorm:"column:learn_method"`
	Level           *int    `gorm:"column:level"`
	TMNumber        *string `gorm:"column:tm_number"`
	SortOrder       int     `gorm:"column:sort_order"`
	Notes           *string `gorm:"column:notes"`
}

func (PokemonMoveModel) TableName() string { return "pokemon_moves" }

type FormGenPair struct {
	FormID     int `gorm:"column:form_id"`
	Generation int `gorm:"column:generation"`
}

type GenVersionPair struct {
	Generation      int    `gorm:"column:generation"`
	GameVersionCode string `gorm:"column:game_version_code"`
}

type LearnMethodCount struct {
	LearnMethod string `gorm:"column:learn_method"`
	Count       int    `gorm:"column:cnt"`
}

type LearnsetFilter struct {
	PokemonID       int
	Generation      int
	FormID          int
	GameVersionCode *string
	LearnMethod     string
	Search          string
	Limit           *int
	Offset          int
}

func applyLearnsetVersionFilter(tx *gorm.DB, gameVersionCode *string) *gorm.DB {
	if gameVersionCode == nil {
		return tx
	}
	norm := utils.NormalizeGameVersionCode(*gameVersionCode)
	if norm == "" {
		return tx.Where("(game_version_code IS NULL OR game_version_code = '')")
	}
	return tx.Where("game_version_code = ?", norm)
}

// ── Single-Table Queries ──

func (s *Store) ListLearnsetGenerations(ctx context.Context, pokemonID int) ([]int, error) {
	gens := make([]int, 0)
	err := s.gdb.WithContext(ctx).
		Model(&PokemonMoveModel{}).
		Distinct("generation").
		Where("pokemon_id = ?", pokemonID).
		Order("generation ASC").
		Pluck("generation", &gens).Error
	return gens, err
}

func (s *Store) ListLearnsetFormGens(ctx context.Context, pokemonID int) ([]FormGenPair, error) {
	var rows []FormGenPair
	err := s.gdb.WithContext(ctx).
		Model(&PokemonMoveModel{}).
		Distinct("form_id", "generation").
		Where("pokemon_id = ?", pokemonID).
		Order("form_id ASC, generation ASC").
		Find(&rows).Error
	return rows, err
}

func (s *Store) ListLearnsetVersionsByGen(ctx context.Context, pokemonID int) ([]GenVersionPair, error) {
	var rows []GenVersionPair
	err := s.gdb.WithContext(ctx).
		Model(&PokemonMoveModel{}).
		Distinct("generation", "game_version_code").
		Where("pokemon_id = ? AND game_version_code IS NOT NULL AND game_version_code != ''", pokemonID).
		Order("generation ASC, game_version_code ASC").
		Find(&rows).Error
	return rows, err
}

func (s *Store) HasLearnsetForForm(ctx context.Context, pokemonID, generation, formID int, gameVersionCode *string) (bool, error) {
	var row PokemonMoveModel
	tx := applyLearnsetVersionFilter(
		s.gdb.WithContext(ctx).Select("id").Where("pokemon_id = ? AND generation = ? AND form_id = ?", pokemonID, generation, formID),
		gameVersionCode,
	)
	err := tx.First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (s *Store) FindAnyLearnsetFormID(ctx context.Context, pokemonID, generation int, gameVersionCode *string) (int, bool, error) {
	var row PokemonMoveModel
	tx := applyLearnsetVersionFilter(
		s.gdb.WithContext(ctx).Select("form_id").Where("pokemon_id = ? AND generation = ?", pokemonID, generation),
		gameVersionCode,
	)
	err := tx.First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return row.FormID, true, nil
}

func (s *Store) ListLearnsetMoves(ctx context.Context, filter LearnsetFilter) ([]PokemonMoveModel, error) {
	tx := applyLearnsetVersionFilter(
		s.gdb.WithContext(ctx).Model(&PokemonMoveModel{}).
			Select("move_id", "move_name_zh", "learn_method", "level", "tm_number").
			Where("pokemon_id = ? AND generation = ? AND form_id = ?", filter.PokemonID, filter.Generation, filter.FormID),
		filter.GameVersionCode,
	)
	if filter.LearnMethod != "" {
		tx = tx.Where("learn_method = ?", filter.LearnMethod)
	}
	if filter.Search != "" {
		tx = tx.Where(`move_name_zh LIKE ? ESCAPE '\'`, likeContains(filter.Search))
	}
	tx = tx.Order("learn_method ASC, sort_order ASC")
	if filter.Limit != nil {
		tx = tx.Limit(*filter.Limit).Offset(filter.Offset)
	}
	var rows []PokemonMoveModel
	err := tx.Find(&rows).Error
	return rows, err
}

func (s *Store) CountLearnsetByMethod(ctx context.Context, pokemonID, generation, formID int, gameVersionCode *string) ([]LearnMethodCount, error) {
	var rows []LearnMethodCount
	tx := applyLearnsetVersionFilter(
		s.gdb.WithContext(ctx).Model(&PokemonMoveModel{}).
			Select("learn_method, COUNT(*) AS cnt").
			Where("pokemon_id = ? AND generation = ? AND form_id = ?", pokemonID, generation, formID).
			Group("learn_method"),
		gameVersionCode,
	)
	err := tx.Find(&rows).Error
	return rows, err
}

func (s *Store) ListPokemonMovesByMoveID(ctx context.Context, moveID int) ([]PokemonMoveModel, error) {
	var rows []PokemonMoveModel
	err := s.gdb.WithContext(ctx).
		Select("pokemon_id", "learn_method").
		Where("move_id = ?", moveID).
		Find(&rows).Error
	return rows, err
}

// ── Single-Table Writes ──

// ReplacePokemonMovesForGeneration replaces all learnset rows for (pokemonID, generation).
// Callers must pass non-empty rows inside WithTx so partial/failed scrapes never wipe existing data.
func (s *Store) ReplacePokemonMovesForGeneration(ctx context.Context, pokemonID, generation int, rows []PokemonMoveModel) (int, error) {
	if pokemonID <= 0 || generation <= 0 || len(rows) == 0 {
		return 0, nil
	}
	db := s.gdb.WithContext(ctx)
	if err := db.Where("pokemon_id = ? AND generation = ?", pokemonID, generation).Delete(&PokemonMoveModel{}).Error; err != nil {
		return 0, err
	}
	prepared := make([]PokemonMoveModel, len(rows))
	for i, r := range rows {
		r.ID = 0
		r.PokemonID = pokemonID
		r.Generation = generation
		if r.GameVersionCode != nil {
			norm := utils.NormalizeGameVersionCode(*r.GameVersionCode)
			if norm == "" {
				r.GameVersionCode = nil
			} else {
				r.GameVersionCode = &norm
			}
		}
		prepared[i] = r
	}
	for _, batch := range chunkSlice(prepared, inChunkSize) {
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&batch).Error; err != nil {
			return 0, err
		}
	}
	return len(prepared), nil
}
