package store

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

// ── GORM Table Models: Champions Regulations & Seasons ──

type ChampionsRegulationModel struct {
	ID             int     `gorm:"column:id;primaryKey"`
	RegulationCode string  `gorm:"column:regulation_code"`
	Name           *string `gorm:"column:name"`
	SpecialFeature *string `gorm:"column:special_feature"`
	HeldItemRule   *string `gorm:"column:held_item_rule"`
	BattleTime     *string `gorm:"column:battle_time"`
}

func (ChampionsRegulationModel) TableName() string { return "champions_regulations" }

type ChampionsRegulationItemModel struct {
	ID           int `gorm:"column:id;primaryKey"`
	RegulationID int `gorm:"column:regulation_id"`
	ItemID       int `gorm:"column:item_id"`
	SortOrder    int `gorm:"column:sort_order"`
}

func (ChampionsRegulationItemModel) TableName() string { return "champions_regulation_items" }

type ChampionsSeasonModel struct {
	ID             int     `gorm:"column:id;primaryKey"`
	SeasonCode     string  `gorm:"column:season_code"`
	RegulationID   *int    `gorm:"column:regulation_id"`
	RegulationCode string  `gorm:"column:regulation_code"`
	StartAt        *string `gorm:"column:start_at"`
	EndAt          *string `gorm:"column:end_at"`
	PeriodText     *string `gorm:"column:period_text"`
}

func (ChampionsSeasonModel) TableName() string { return "champions_seasons" }

type ChampionsRegulationPokemonModel struct {
	ID           int  `gorm:"column:id;primaryKey"`
	RegulationID int  `gorm:"column:regulation_id"`
	PokemonID    *int `gorm:"column:pokemon_id"`
	FormID       *int `gorm:"column:form_id"`
}

func (ChampionsRegulationPokemonModel) TableName() string { return "champions_regulation_pokemon" }

// ── Single-Table Queries ──

func (s *Store) ListChampionsSeasons(ctx context.Context) ([]ChampionsSeasonModel, error) {
	var rows []ChampionsSeasonModel
	err := s.gdb.WithContext(ctx).Order("start_at DESC, id DESC").Find(&rows).Error
	return rows, err
}

func (s *Store) FindChampionsSeasonByID(ctx context.Context, seasonID int) (*ChampionsSeasonModel, error) {
	var season ChampionsSeasonModel
	err := s.gdb.WithContext(ctx).Where("id = ?", seasonID).First(&season).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &season, nil
}

func (s *Store) FindChampionsSeasonByCode(ctx context.Context, seasonCode string) (*ChampionsSeasonModel, error) {
	var season ChampionsSeasonModel
	err := s.gdb.WithContext(ctx).Where("season_code = ?", seasonCode).First(&season).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &season, nil
}

// FindLatestActiveChampionsSeason returns the active season covering today, ordered by id DESC.
func (s *Store) FindLatestActiveChampionsSeason(ctx context.Context, today string) (*ChampionsSeasonModel, error) {
	var season ChampionsSeasonModel
	err := s.gdb.WithContext(ctx).
		Where("start_at <= ? AND end_at >= ?", today, today).
		Order("id DESC").
		First(&season).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &season, nil
}

func (s *Store) FindChampionsRegulationsByIDs(ctx context.Context, regIDs []int) ([]ChampionsRegulationModel, error) {
	ids := uniqueInts(regIDs)
	out := make([]ChampionsRegulationModel, 0, len(ids))
	for _, chunk := range chunkInts(ids, inChunkSize) {
		var rows []ChampionsRegulationModel
		if err := s.gdb.WithContext(ctx).Select("id", "name").Where("id IN ?", chunk).Find(&rows).Error; err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return out, nil
}

func (s *Store) FindChampionsRegulationByID(ctx context.Context, regID int) (*ChampionsRegulationModel, error) {
	var reg ChampionsRegulationModel
	err := s.gdb.WithContext(ctx).Where("id = ?", regID).First(&reg).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &reg, nil
}

func (s *Store) ListChampionsRegulationPokemon(ctx context.Context, regID int) ([]ChampionsRegulationPokemonModel, error) {
	var rows []ChampionsRegulationPokemonModel
	err := s.gdb.WithContext(ctx).
		Select("pokemon_id", "form_id").
		Where("regulation_id = ?", regID).
		Find(&rows).Error
	return rows, err
}

func (s *Store) ListChampionsRegulationPokemonForSpecies(ctx context.Context, regID, pokemonID int) ([]ChampionsRegulationPokemonModel, error) {
	var rows []ChampionsRegulationPokemonModel
	err := s.gdb.WithContext(ctx).
		Select("form_id").
		Where("regulation_id = ? AND pokemon_id = ?", regID, pokemonID).
		Find(&rows).Error
	return rows, err
}

func (s *Store) ListChampionsRegulationItems(ctx context.Context, regID int) ([]ChampionsRegulationItemModel, error) {
	var rows []ChampionsRegulationItemModel
	err := s.gdb.WithContext(ctx).
		Select("item_id").
		Where("regulation_id = ?", regID).
		Find(&rows).Error
	return rows, err
}
