package store

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/utils"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ── GORM Table Models: Champions Ranked Usage ──

type ChampionsUsagePokemonModel struct {
	ID          int       `gorm:"column:id;primaryKey"`
	SeasonID    int       `gorm:"column:season_id"`
	Format      string    `gorm:"column:format"`
	EventID     string    `gorm:"column:event_id"`
	PokemonID   *int      `gorm:"column:pokemon_id"`
	FormID      *int      `gorm:"column:form_id"`
	PokemonSlug string    `gorm:"column:pokemon_slug"`
	Rank        int       `gorm:"column:rank"`
	FetchedAt   time.Time `gorm:"column:fetched_at;type:timestamptz"`
}

func (ChampionsUsagePokemonModel) TableName() string { return "champions_usage_pokemon" }

type ChampionsUsageRankDailyModel struct {
	UsagePokemonID int       `gorm:"column:usage_pokemon_id;primaryKey"`
	SnapshotDate   time.Time `gorm:"column:snapshot_date;type:date;primaryKey"`
	Rank           int       `gorm:"column:rank"`
	FetchedAt      time.Time `gorm:"column:fetched_at;type:timestamptz"`
}

func (ChampionsUsageRankDailyModel) TableName() string { return "champions_usage_rank_daily" }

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
		Select("id", "pokemon_id", "form_id", "rank").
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

func (s *Store) ListChampionsUsageRankDailyByUsageID(ctx context.Context, usagePokemonID int, limitDays int) ([]ChampionsUsageRankDailyModel, error) {
	var rows []ChampionsUsageRankDailyModel
	tx := s.gdb.WithContext(ctx).
		Where("usage_pokemon_id = ?", usagePokemonID).
		Order("snapshot_date DESC")
	if limitDays > 0 {
		tx = tx.Limit(limitDays)
	}
	err := tx.Find(&rows).Error
	return rows, err
}

func (s *Store) FindLatestUsageRankDates(ctx context.Context, usagePokemonIDs []int, limit int) ([]time.Time, error) {
	ids := uniqueInts(usagePokemonIDs)
	if len(ids) == 0 || limit <= 0 {
		return nil, nil
	}
	seen := make(map[string]time.Time)
	for _, chunk := range chunkInts(ids, inChunkSize) {
		var dates []time.Time
		err := s.gdb.WithContext(ctx).
			Model(&ChampionsUsageRankDailyModel{}).
			Distinct("snapshot_date").
			Where("usage_pokemon_id IN ?", chunk).
			Order("snapshot_date DESC").
			Limit(limit).
			Pluck("snapshot_date", &dates).Error
		if err != nil {
			return nil, err
		}
		for _, d := range dates {
			norm := utils.ShanghaiDate(d)
			seen[utils.FormatShanghaiDate(norm)] = norm
		}
	}
	out := make([]time.Time, 0, len(seen))
	for _, d := range seen {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].After(out[j])
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s *Store) ListChampionsUsageRankDailyByUsageIDsAndDates(ctx context.Context, usagePokemonIDs []int, dates []time.Time) ([]ChampionsUsageRankDailyModel, error) {
	ids := uniqueInts(usagePokemonIDs)
	if len(ids) == 0 || len(dates) == 0 {
		return nil, nil
	}
	normDates := make([]time.Time, 0, len(dates))
	for _, d := range dates {
		normDates = append(normDates, utils.ShanghaiDate(d))
	}
	var out []ChampionsUsageRankDailyModel
	for _, chunk := range chunkInts(ids, inChunkSize) {
		var part []ChampionsUsageRankDailyModel
		err := s.gdb.WithContext(ctx).
			Where("usage_pokemon_id IN ? AND snapshot_date IN ?", chunk, normDates).
			Find(&part).Error
		if err != nil {
			return nil, err
		}
		out = append(out, part...)
	}
	return out, nil
}

// ── Single-Table Writes & Sync/Relink Operations ──

func (s *Store) UpsertChampionsUsagePokemon(ctx context.Context, row *ChampionsUsagePokemonModel) (int, error) {
	if row.FetchedAt.IsZero() {
		row.FetchedAt = utils.NowShanghai()
	} else {
		row.FetchedAt = row.FetchedAt.In(utils.ShanghaiLocation)
	}
	err := s.gdb.WithContext(ctx).
		Clauses(
			clause.OnConflict{
				Columns: []clause.Column{
					{Name: "season_id"},
					{Name: "format"},
					{Name: "event_id"},
					{Name: "pokemon_slug"},
				},
				DoUpdates: clause.Assignments(map[string]any{
					"pokemon_id": gorm.Expr("COALESCE(EXCLUDED.pokemon_id, champions_usage_pokemon.pokemon_id)"),
					"form_id":    gorm.Expr("COALESCE(EXCLUDED.form_id, champions_usage_pokemon.form_id)"),
					"rank":       gorm.Expr("EXCLUDED.rank"),
					"fetched_at": gorm.Expr("EXCLUDED.fetched_at"),
				}),
			},
			clause.Returning{Columns: []clause.Column{{Name: "id"}}},
		).
		Create(row).Error
	if err != nil {
		return 0, err
	}
	return row.ID, nil
}

func (s *Store) UpsertChampionsUsageRankDaily(ctx context.Context, rows []ChampionsUsageRankDailyModel) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	normalized := make([]ChampionsUsageRankDailyModel, len(rows))
	for i, r := range rows {
		fetched := r.FetchedAt
		if fetched.IsZero() {
			fetched = utils.NowShanghai()
		} else {
			fetched = fetched.In(utils.ShanghaiLocation)
		}
		snap := r.SnapshotDate
		if snap.IsZero() {
			snap = utils.ShanghaiPrevDate(fetched)
		} else {
			snap = utils.ShanghaiDate(snap)
		}
		normalized[i] = ChampionsUsageRankDailyModel{
			UsagePokemonID: r.UsagePokemonID,
			SnapshotDate:   snap,
			Rank:           r.Rank,
			FetchedAt:      fetched,
		}
	}
	for start := 0; start < len(normalized); start += inChunkSize {
		end := start + inChunkSize
		if end > len(normalized) {
			end = len(normalized)
		}
		batch := normalized[start:end]
		err := s.gdb.WithContext(ctx).
			Clauses(clause.OnConflict{
				Columns: []clause.Column{
					{Name: "usage_pokemon_id"},
					{Name: "snapshot_date"},
				},
				DoUpdates: clause.AssignmentColumns([]string{"rank", "fetched_at"}),
			}).
			Create(&batch).Error
		if err != nil {
			return 0, err
		}
	}
	return len(normalized), nil
}

func (s *Store) UpsertAndPruneUsageMoves(ctx context.Context, parentID int, rows []ChampionsUsageMoveModel) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	keep := make([]string, 0, len(rows))
	for i := range rows {
		r := rows[i]
		r.UsagePokemonID = parentID
		err := s.gdb.WithContext(ctx).
			Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "usage_pokemon_id"}, {Name: "move_name_zh"}},
				DoUpdates: clause.Assignments(map[string]any{
					"move_id":    gorm.Expr("COALESCE(EXCLUDED.move_id, champions_usage_moves.move_id)"),
					"rank":       gorm.Expr("EXCLUDED.rank"),
					"percentage": gorm.Expr("EXCLUDED.percentage"),
				}),
			}).
			Create(&r).Error
		if err != nil {
			return 0, err
		}
		keep = append(keep, r.MoveNameZh)
	}
	if err := s.gdb.WithContext(ctx).
		Where("usage_pokemon_id = ? AND move_name_zh NOT IN ?", parentID, keep).
		Delete(&ChampionsUsageMoveModel{}).Error; err != nil {
		return 0, err
	}
	return len(rows), nil
}

func (s *Store) UpsertAndPruneUsageItems(ctx context.Context, parentID int, rows []ChampionsUsageItemModel) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	keep := make([]string, 0, len(rows))
	for i := range rows {
		r := rows[i]
		r.UsagePokemonID = parentID
		err := s.gdb.WithContext(ctx).
			Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "usage_pokemon_id"}, {Name: "item_name_zh"}},
				DoUpdates: clause.Assignments(map[string]any{
					"item_id":    gorm.Expr("COALESCE(EXCLUDED.item_id, champions_usage_items.item_id)"),
					"rank":       gorm.Expr("EXCLUDED.rank"),
					"percentage": gorm.Expr("EXCLUDED.percentage"),
				}),
			}).
			Create(&r).Error
		if err != nil {
			return 0, err
		}
		keep = append(keep, r.ItemNameZh)
	}
	if err := s.gdb.WithContext(ctx).
		Where("usage_pokemon_id = ? AND item_name_zh NOT IN ?", parentID, keep).
		Delete(&ChampionsUsageItemModel{}).Error; err != nil {
		return 0, err
	}
	return len(rows), nil
}

func (s *Store) UpsertAndPruneUsageAbilities(ctx context.Context, parentID int, rows []ChampionsUsageAbilityModel) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	keep := make([]string, 0, len(rows))
	for i := range rows {
		r := rows[i]
		r.UsagePokemonID = parentID
		err := s.gdb.WithContext(ctx).
			Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "usage_pokemon_id"}, {Name: "ability_name_zh"}},
				DoUpdates: clause.Assignments(map[string]any{
					"ability_id": gorm.Expr("COALESCE(EXCLUDED.ability_id, champions_usage_abilities.ability_id)"),
					"rank":       gorm.Expr("EXCLUDED.rank"),
					"percentage": gorm.Expr("EXCLUDED.percentage"),
				}),
			}).
			Create(&r).Error
		if err != nil {
			return 0, err
		}
		keep = append(keep, r.AbilityNameZh)
	}
	if err := s.gdb.WithContext(ctx).
		Where("usage_pokemon_id = ? AND ability_name_zh NOT IN ?", parentID, keep).
		Delete(&ChampionsUsageAbilityModel{}).Error; err != nil {
		return 0, err
	}
	return len(rows), nil
}

func (s *Store) UpsertAndPruneUsageNatures(ctx context.Context, parentID int, rows []ChampionsUsageNatureModel) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	keep := make([]int, 0, len(rows))
	for i := range rows {
		r := rows[i]
		r.UsagePokemonID = parentID
		err := s.gdb.WithContext(ctx).
			Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "usage_pokemon_id"}, {Name: "nature_id"}},
				DoUpdates: clause.AssignmentColumns([]string{"rank", "percentage"}),
			}).
			Create(&r).Error
		if err != nil {
			return 0, err
		}
		keep = append(keep, r.NatureID)
	}
	if err := s.gdb.WithContext(ctx).
		Where("usage_pokemon_id = ? AND nature_id NOT IN ?", parentID, keep).
		Delete(&ChampionsUsageNatureModel{}).Error; err != nil {
		return 0, err
	}
	return len(rows), nil
}

func (s *Store) UpsertAndPruneUsagePartners(ctx context.Context, parentID int, rows []ChampionsUsagePartnerModel) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	keep := make([]string, 0, len(rows))
	for i := range rows {
		r := rows[i]
		r.UsagePokemonID = parentID
		err := s.gdb.WithContext(ctx).
			Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "usage_pokemon_id"}, {Name: "partner_slug"}},
				DoUpdates: clause.Assignments(map[string]any{
					"partner_pokemon_id": gorm.Expr("COALESCE(EXCLUDED.partner_pokemon_id, champions_usage_partners.partner_pokemon_id)"),
					"partner_form_id":    gorm.Expr("COALESCE(EXCLUDED.partner_form_id, champions_usage_partners.partner_form_id)"),
					"rank":               gorm.Expr("EXCLUDED.rank"),
				}),
			}).
			Create(&r).Error
		if err != nil {
			return 0, err
		}
		keep = append(keep, r.PartnerSlug)
	}
	if err := s.gdb.WithContext(ctx).
		Where("usage_pokemon_id = ? AND partner_slug NOT IN ?", parentID, keep).
		Delete(&ChampionsUsagePartnerModel{}).Error; err != nil {
		return 0, err
	}
	return len(rows), nil
}

func (s *Store) UpsertAndPruneUsageEvSpreads(ctx context.Context, parentID int, rows []ChampionsUsageEvSpreadModel) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	keep := make(map[string]bool, len(rows))
	for i := range rows {
		r := rows[i]
		r.UsagePokemonID = parentID
		err := s.gdb.WithContext(ctx).
			Clauses(clause.OnConflict{
				Columns: []clause.Column{
					{Name: "usage_pokemon_id"},
					{Name: "hp"}, {Name: "atk"}, {Name: "def"},
					{Name: "sp_atk"}, {Name: "sp_def"}, {Name: "speed"},
				},
				DoUpdates: clause.AssignmentColumns([]string{"rank", "percentage"}),
			}).
			Create(&r).Error
		if err != nil {
			return 0, err
		}
		keep[fmt.Sprintf("%d|%d|%d|%d|%d|%d", r.HP, r.Atk, r.Def, r.SpA, r.SpD, r.Spe)] = true
	}

	var existing []ChampionsUsageEvSpreadModel
	if err := s.gdb.WithContext(ctx).
		Select("id", "hp", "atk", "def", "sp_atk", "sp_def", "speed").
		Where("usage_pokemon_id = ?", parentID).
		Find(&existing).Error; err != nil {
		return 0, err
	}
	var staleIDs []int
	for _, r := range existing {
		k := fmt.Sprintf("%d|%d|%d|%d|%d|%d", r.HP, r.Atk, r.Def, r.SpA, r.SpD, r.Spe)
		if !keep[k] {
			staleIDs = append(staleIDs, r.ID)
		}
	}
	if len(staleIDs) > 0 {
		if err := s.gdb.WithContext(ctx).Where("id IN ?", staleIDs).Delete(&ChampionsUsageEvSpreadModel{}).Error; err != nil {
			return 0, err
		}
	}
	return len(rows), nil
}

// ── Single-Table Relink Helpers ──

func (s *Store) ListAllChampionsUsagePokemon(ctx context.Context) ([]ChampionsUsagePokemonModel, error) {
	var rows []ChampionsUsagePokemonModel
	err := s.gdb.WithContext(ctx).
		Select("id", "pokemon_slug", "pokemon_id", "form_id").
		Find(&rows).Error
	return rows, err
}

func (s *Store) UpdateChampionsUsagePokemonLinks(ctx context.Context, id, pokemonID int, formID *int) error {
	return s.gdb.WithContext(ctx).
		Model(&ChampionsUsagePokemonModel{}).
		Where("id = ?", id).
		Updates(map[string]any{"pokemon_id": pokemonID, "form_id": formID}).Error
}

func (s *Store) ListAllChampionsUsagePartners(ctx context.Context) ([]ChampionsUsagePartnerModel, error) {
	var rows []ChampionsUsagePartnerModel
	err := s.gdb.WithContext(ctx).
		Select("id", "partner_slug", "partner_pokemon_id", "partner_form_id").
		Find(&rows).Error
	return rows, err
}

func (s *Store) UpdateChampionsUsagePartnerLinks(ctx context.Context, id, pokemonID int, formID *int) error {
	return s.gdb.WithContext(ctx).
		Model(&ChampionsUsagePartnerModel{}).
		Where("id = ?", id).
		Updates(map[string]any{"partner_pokemon_id": pokemonID, "partner_form_id": formID}).Error
}

func (s *Store) ListAllChampionsUsageMoves(ctx context.Context) ([]ChampionsUsageMoveModel, error) {
	var rows []ChampionsUsageMoveModel
	err := s.gdb.WithContext(ctx).
		Select("id", "usage_pokemon_id", "move_id", "move_name_zh").
		Find(&rows).Error
	return rows, err
}

func (s *Store) ExistsUsageMoveByName(ctx context.Context, parentID int, nameZh string, excludeID int) (bool, error) {
	var cnt int64
	err := s.gdb.WithContext(ctx).
		Model(&ChampionsUsageMoveModel{}).
		Where("usage_pokemon_id = ? AND move_name_zh = ? AND id != ?", parentID, nameZh, excludeID).
		Count(&cnt).Error
	return cnt > 0, err
}

func (s *Store) UpdateUsageMoveLink(ctx context.Context, id, moveID int, nameZh string) error {
	return s.gdb.WithContext(ctx).
		Model(&ChampionsUsageMoveModel{}).
		Where("id = ?", id).
		Updates(map[string]any{"move_id": moveID, "move_name_zh": nameZh}).Error
}

func (s *Store) DeleteUsageMoveByID(ctx context.Context, id int) error {
	return s.gdb.WithContext(ctx).Where("id = ?", id).Delete(&ChampionsUsageMoveModel{}).Error
}

func (s *Store) ListAllChampionsUsageItems(ctx context.Context) ([]ChampionsUsageItemModel, error) {
	var rows []ChampionsUsageItemModel
	err := s.gdb.WithContext(ctx).
		Select("id", "usage_pokemon_id", "item_id", "item_name_zh").
		Find(&rows).Error
	return rows, err
}

func (s *Store) ExistsUsageItemByName(ctx context.Context, parentID int, nameZh string, excludeID int) (bool, error) {
	var cnt int64
	err := s.gdb.WithContext(ctx).
		Model(&ChampionsUsageItemModel{}).
		Where("usage_pokemon_id = ? AND item_name_zh = ? AND id != ?", parentID, nameZh, excludeID).
		Count(&cnt).Error
	return cnt > 0, err
}

func (s *Store) UpdateUsageItemLink(ctx context.Context, id, itemID int, nameZh string) error {
	return s.gdb.WithContext(ctx).
		Model(&ChampionsUsageItemModel{}).
		Where("id = ?", id).
		Updates(map[string]any{"item_id": itemID, "item_name_zh": nameZh}).Error
}

func (s *Store) DeleteUsageItemByID(ctx context.Context, id int) error {
	return s.gdb.WithContext(ctx).Where("id = ?", id).Delete(&ChampionsUsageItemModel{}).Error
}

func (s *Store) ListAllChampionsUsageAbilities(ctx context.Context) ([]ChampionsUsageAbilityModel, error) {
	var rows []ChampionsUsageAbilityModel
	err := s.gdb.WithContext(ctx).
		Select("id", "usage_pokemon_id", "ability_id", "ability_name_zh").
		Find(&rows).Error
	return rows, err
}

func (s *Store) ExistsUsageAbilityByName(ctx context.Context, parentID int, nameZh string, excludeID int) (bool, error) {
	var cnt int64
	err := s.gdb.WithContext(ctx).
		Model(&ChampionsUsageAbilityModel{}).
		Where("usage_pokemon_id = ? AND ability_name_zh = ? AND id != ?", parentID, nameZh, excludeID).
		Count(&cnt).Error
	return cnt > 0, err
}

func (s *Store) UpdateUsageAbilityLink(ctx context.Context, id, abilityID int, nameZh string) error {
	return s.gdb.WithContext(ctx).
		Model(&ChampionsUsageAbilityModel{}).
		Where("id = ?", id).
		Updates(map[string]any{"ability_id": abilityID, "ability_name_zh": nameZh}).Error
}

func (s *Store) DeleteUsageAbilityByID(ctx context.Context, id int) error {
	return s.gdb.WithContext(ctx).Where("id = ?", id).Delete(&ChampionsUsageAbilityModel{}).Error
}
