package store

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

// ── GORM Table Models: Champions Ranked Usage ──

type ChampionsUsagePokemonModel struct {
	ID          int    `gorm:"column:id;primaryKey"`
	SeasonID    int    `gorm:"column:season_id"`
	Format      string `gorm:"column:format"`
	EventID     string `gorm:"column:event_id"`
	PokemonID   *int   `gorm:"column:pokemon_id"`
	FormID      *int   `gorm:"column:form_id"`
	PokemonSlug string `gorm:"column:pokemon_slug"`
	Rank        int    `gorm:"column:rank"`
}

func (ChampionsUsagePokemonModel) TableName() string { return "champions_usage_pokemon" }

type ChampionsUsageAbilityModel struct {
	ID             int     `gorm:"column:id;primaryKey"`
	UsagePokemonID int     `gorm:"column:usage_pokemon_id"`
	AbilityID      *int    `gorm:"column:ability_id"`
	AbilityNameZh  string  `gorm:"column:ability_name_zh"`
	Rank           int     `gorm:"column:rank"`
	Percentage     float64 `gorm:"column:percentage"`
}

func (ChampionsUsageAbilityModel) TableName() string { return "champions_usage_abilities" }

type ChampionsUsageItemModel struct {
	ID             int     `gorm:"column:id;primaryKey"`
	UsagePokemonID int     `gorm:"column:usage_pokemon_id"`
	ItemID         *int    `gorm:"column:item_id"`
	ItemNameZh     string  `gorm:"column:item_name_zh"`
	Rank           int     `gorm:"column:rank"`
	Percentage     float64 `gorm:"column:percentage"`
}

func (ChampionsUsageItemModel) TableName() string { return "champions_usage_items" }

type ChampionsUsageNatureModel struct {
	ID             int     `gorm:"column:id;primaryKey"`
	UsagePokemonID int     `gorm:"column:usage_pokemon_id"`
	NatureID       int     `gorm:"column:nature_id"`
	Rank           int     `gorm:"column:rank"`
	Percentage     float64 `gorm:"column:percentage"`
}

func (ChampionsUsageNatureModel) TableName() string { return "champions_usage_natures" }

type ChampionsUsageMoveModel struct {
	ID             int     `gorm:"column:id;primaryKey"`
	UsagePokemonID int     `gorm:"column:usage_pokemon_id"`
	MoveID         *int    `gorm:"column:move_id"`
	MoveNameZh     string  `gorm:"column:move_name_zh"`
	Rank           int     `gorm:"column:rank"`
	Percentage     float64 `gorm:"column:percentage"`
}

func (ChampionsUsageMoveModel) TableName() string { return "champions_usage_moves" }

type ChampionsUsageEvSpreadModel struct {
	ID             int     `gorm:"column:id;primaryKey"`
	UsagePokemonID int     `gorm:"column:usage_pokemon_id"`
	Rank           int     `gorm:"column:rank"`
	Percentage     float64 `gorm:"column:percentage"`
	HP             int     `gorm:"column:hp"`
	Atk            int     `gorm:"column:atk"`
	Def            int     `gorm:"column:def"`
	SpA            int     `gorm:"column:sp_atk"`
	SpD            int     `gorm:"column:sp_def"`
	Spe            int     `gorm:"column:speed"`
}

func (ChampionsUsageEvSpreadModel) TableName() string { return "champions_usage_ev_spreads" }

type ChampionsUsagePartnerModel struct {
	ID               int    `gorm:"column:id;primaryKey"`
	UsagePokemonID   int    `gorm:"column:usage_pokemon_id"`
	PartnerPokemonID *int   `gorm:"column:partner_pokemon_id"`
	PartnerFormID    *int   `gorm:"column:partner_form_id"`
	PartnerSlug      string `gorm:"column:partner_slug"`
	Rank             int    `gorm:"column:rank"`
}

func (ChampionsUsagePartnerModel) TableName() string { return "champions_usage_partners" }

// ── Single-Table Queries ──

func (s *Store) ListChampionsUsagePokemon(ctx context.Context, seasonID int, format string) ([]ChampionsUsagePokemonModel, error) {
	var rows []ChampionsUsagePokemonModel
	err := s.gdb.WithContext(ctx).
		Select("pokemon_id", "form_id", "rank").
		Where("season_id = ? AND format = ? AND event_id = ?", seasonID, format, "").
		Order("rank ASC").
		Find(&rows).Error
	return rows, err
}

func (s *Store) FindChampionsUsagePokemon(ctx context.Context, seasonID int, format string, pokemonID int, formID *int) (*ChampionsUsagePokemonModel, error) {
	tx := s.gdb.WithContext(ctx).Where("season_id = ? AND format = ? AND event_id = ?", seasonID, format, "")
	if formID != nil && *formID > 0 {
		tx = tx.Where("form_id = ?", *formID)
	} else {
		tx = tx.Where("pokemon_id = ?", pokemonID)
	}
	var usage ChampionsUsagePokemonModel
	err := tx.First(&usage).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &usage, nil
}

func (s *Store) ListChampionsUsageAbilities(ctx context.Context, usagePokemonID int) ([]ChampionsUsageAbilityModel, error) {
	var rows []ChampionsUsageAbilityModel
	err := s.gdb.WithContext(ctx).Where("usage_pokemon_id = ?", usagePokemonID).Order("rank ASC").Find(&rows).Error
	return rows, err
}

func (s *Store) ListChampionsUsageItems(ctx context.Context, usagePokemonID int) ([]ChampionsUsageItemModel, error) {
	var rows []ChampionsUsageItemModel
	err := s.gdb.WithContext(ctx).Where("usage_pokemon_id = ?", usagePokemonID).Order("rank ASC").Find(&rows).Error
	return rows, err
}

func (s *Store) ListChampionsUsageNatures(ctx context.Context, usagePokemonID int) ([]ChampionsUsageNatureModel, error) {
	var rows []ChampionsUsageNatureModel
	err := s.gdb.WithContext(ctx).Where("usage_pokemon_id = ?", usagePokemonID).Order("rank ASC").Find(&rows).Error
	return rows, err
}

func (s *Store) ListChampionsUsageMoves(ctx context.Context, usagePokemonID int) ([]ChampionsUsageMoveModel, error) {
	var rows []ChampionsUsageMoveModel
	err := s.gdb.WithContext(ctx).Where("usage_pokemon_id = ?", usagePokemonID).Order("rank ASC").Find(&rows).Error
	return rows, err
}

func (s *Store) ListChampionsUsageEvSpreads(ctx context.Context, usagePokemonID int) ([]ChampionsUsageEvSpreadModel, error) {
	var rows []ChampionsUsageEvSpreadModel
	err := s.gdb.WithContext(ctx).Where("usage_pokemon_id = ?", usagePokemonID).Order("rank ASC").Find(&rows).Error
	return rows, err
}

func (s *Store) ListChampionsUsagePartners(ctx context.Context, usagePokemonID int) ([]ChampionsUsagePartnerModel, error) {
	var rows []ChampionsUsagePartnerModel
	err := s.gdb.WithContext(ctx).Where("usage_pokemon_id = ?", usagePokemonID).Order("rank ASC").Find(&rows).Error
	return rows, err
}
