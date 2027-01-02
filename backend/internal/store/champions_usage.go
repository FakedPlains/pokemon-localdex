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
	ID        int       `gorm:"column:id;primaryKey"`
	SeasonID  int       `gorm:"column:season_id"`
	Format    string    `gorm:"column:format"`
	EventID   string    `gorm:"column:event_id"`
	PokemonID int       `gorm:"column:pokemon_id"`
	FormID    int       `gorm:"column:form_id"`
	Rank      int       `gorm:"column:rank"`
	FetchedAt time.Time `gorm:"column:fetched_at;type:timestamptz"`
}

func (ChampionsUsagePokemonModel) TableName() string { return "champions_usage_pokemon" }

type ChampionsUsageRankDailyModel struct {
	UsagePokemonID int       `gorm:"column:usage_pokemon_id;primaryKey"`
	SnapshotDate   time.Time `gorm:"column:snapshot_date;type:date;primaryKey"`
	Rank           int       `gorm:"column:rank"`
	FetchedAt      time.Time `gorm:"column:fetched_at;type:timestamptz"`
}

func (ChampionsUsageRankDailyModel) TableName() string { return "champions_usage_rank_daily" }

type ChampionsUsageRankDailySummary struct {
	UsagePokemonID int       `gorm:"column:usage_pokemon_id"`
	StartDate      time.Time `gorm:"column:start_date"`
	EndDate        time.Time `gorm:"column:end_date"`
	PointCount     int       `gorm:"column:point_count"`
	BestRank       int       `gorm:"column:best_rank"`
	WorstRank      int       `gorm:"column:worst_rank"`
}

type ChampionsUsageAbilityModel struct {
	ID             int     `gorm:"column:id;primaryKey"`
	UsagePokemonID int     `gorm:"column:usage_pokemon_id"`
	AbilityID      int     `gorm:"column:ability_id"`
	Rank           int     `gorm:"column:rank"`
	Percentage     float64 `gorm:"column:percentage"`
}

func (ChampionsUsageAbilityModel) TableName() string { return "champions_usage_abilities" }

type ChampionsUsageItemModel struct {
	ID             int     `gorm:"column:id;primaryKey"`
	UsagePokemonID int     `gorm:"column:usage_pokemon_id"`
	ItemID         int     `gorm:"column:item_id"`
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
	MoveID         int     `gorm:"column:move_id"`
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
	ID               int `gorm:"column:id;primaryKey"`
	UsagePokemonID   int `gorm:"column:usage_pokemon_id"`
	PartnerPokemonID int `gorm:"column:partner_pokemon_id"`
	PartnerFormID    int `gorm:"column:partner_form_id"`
	Rank             int `gorm:"column:rank"`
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

// ListChampionsUsagePokemonTop fetches the top-ranked Champions usage entries bounded in SQL
// so quick-calc does not scan an entire season's roster.
func (s *Store) ListChampionsUsagePokemonTop(ctx context.Context, seasonID int, format string, limit int) ([]ChampionsUsagePokemonModel, error) {
	tx := s.gdb.WithContext(ctx).
		Select("id", "pokemon_id", "form_id", "rank").
		Where("season_id = ? AND format = ? AND event_id = ?", seasonID, format, "").
		Order("rank ASC, form_id ASC")
	if limit > 0 {
		tx = tx.Limit(limit)
	}
	var rows []ChampionsUsagePokemonModel
	err := tx.Find(&rows).Error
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
	// Order deterministically by rank ASC, form_id ASC so unscoped (formID == nil) lookups
	// for multi-form species always resolve to the top-ranked form instead of PK insertion order.
	err := tx.Order("rank ASC, form_id ASC").First(&usage).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &usage, nil
}

func (s *Store) ListChampionsUsagePokemonBySeasons(ctx context.Context, seasonIDs []int, format string, pokemonID int, formID *int) ([]ChampionsUsagePokemonModel, error) {
	ids := uniqueInts(seasonIDs)
	if len(ids) == 0 {
		return nil, nil
	}
	var out []ChampionsUsagePokemonModel
	for _, chunk := range chunkInts(ids, inChunkSize) {
		tx := s.gdb.WithContext(ctx).
			Where("season_id IN ? AND format = ? AND event_id = ?", chunk, format, "")
		if formID != nil && *formID > 0 {
			tx = tx.Where("form_id = ?", *formID)
		} else {
			tx = tx.Where("pokemon_id = ?", pokemonID)
		}
		var part []ChampionsUsagePokemonModel
		if err := tx.Order("season_id ASC, rank ASC, form_id ASC").Find(&part).Error; err != nil {
			return nil, err
		}
		out = append(out, part...)
	}
	return out, nil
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

func (s *Store) ListChampionsUsageAbilitiesByUsageIDs(ctx context.Context, usageIDs []int) ([]ChampionsUsageAbilityModel, error) {
	ids := uniqueInts(usageIDs)
	if len(ids) == 0 {
		return nil, nil
	}
	out := make([]ChampionsUsageAbilityModel, 0, len(ids)*2)
	for _, chunk := range chunkInts(ids, inChunkSize) {
		var rows []ChampionsUsageAbilityModel
		if err := s.gdb.WithContext(ctx).
			Where("usage_pokemon_id IN ?", chunk).
			Order("usage_pokemon_id ASC, rank ASC").
			Find(&rows).Error; err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return out, nil
}

func (s *Store) ListChampionsUsageItemsByUsageIDs(ctx context.Context, usageIDs []int) ([]ChampionsUsageItemModel, error) {
	ids := uniqueInts(usageIDs)
	if len(ids) == 0 {
		return nil, nil
	}
	out := make([]ChampionsUsageItemModel, 0, len(ids)*2)
	for _, chunk := range chunkInts(ids, inChunkSize) {
		var rows []ChampionsUsageItemModel
		if err := s.gdb.WithContext(ctx).
			Where("usage_pokemon_id IN ?", chunk).
			Order("usage_pokemon_id ASC, rank ASC").
			Find(&rows).Error; err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return out, nil
}

func (s *Store) ListChampionsUsageNaturesByUsageIDs(ctx context.Context, usageIDs []int) ([]ChampionsUsageNatureModel, error) {
	ids := uniqueInts(usageIDs)
	if len(ids) == 0 {
		return nil, nil
	}
	out := make([]ChampionsUsageNatureModel, 0, len(ids)*2)
	for _, chunk := range chunkInts(ids, inChunkSize) {
		var rows []ChampionsUsageNatureModel
		if err := s.gdb.WithContext(ctx).
			Where("usage_pokemon_id IN ?", chunk).
			Order("usage_pokemon_id ASC, rank ASC").
			Find(&rows).Error; err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return out, nil
}

func (s *Store) ListChampionsUsageMovesByUsageIDs(ctx context.Context, usageIDs []int) ([]ChampionsUsageMoveModel, error) {
	ids := uniqueInts(usageIDs)
	if len(ids) == 0 {
		return nil, nil
	}
	out := make([]ChampionsUsageMoveModel, 0, len(ids)*4)
	for _, chunk := range chunkInts(ids, inChunkSize) {
		var rows []ChampionsUsageMoveModel
		if err := s.gdb.WithContext(ctx).
			Where("usage_pokemon_id IN ?", chunk).
			Order("usage_pokemon_id ASC, rank ASC").
			Find(&rows).Error; err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return out, nil
}

func (s *Store) ListChampionsUsageEvSpreadsByUsageIDs(ctx context.Context, usageIDs []int) ([]ChampionsUsageEvSpreadModel, error) {
	ids := uniqueInts(usageIDs)
	if len(ids) == 0 {
		return nil, nil
	}
	out := make([]ChampionsUsageEvSpreadModel, 0, len(ids)*2)
	for _, chunk := range chunkInts(ids, inChunkSize) {
		var rows []ChampionsUsageEvSpreadModel
		if err := s.gdb.WithContext(ctx).
			Where("usage_pokemon_id IN ?", chunk).
			Order("usage_pokemon_id ASC, rank ASC").
			Find(&rows).Error; err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return out, nil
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

// ListChampionsUsageRankDailyByUsageIDs fetches recent daily rank snapshots across multiple
// usage_pokemon_id rows ordered by snapshot_date DESC, pushing LIMIT down to SQL so unbounded
// multi-season history is never pulled into memory.
func (s *Store) ListChampionsUsageRankDailyByUsageIDs(ctx context.Context, usagePokemonIDs []int, limit int) ([]ChampionsUsageRankDailyModel, error) {
	ids := uniqueInts(usagePokemonIDs)
	if len(ids) == 0 {
		return nil, nil
	}
	var out []ChampionsUsageRankDailyModel
	for _, chunk := range chunkInts(ids, inChunkSize) {
		tx := s.gdb.WithContext(ctx).
			Where("usage_pokemon_id IN ?", chunk).
			Order("snapshot_date DESC, usage_pokemon_id DESC")
		if limit > 0 {
			tx = tx.Limit(limit)
		}
		var part []ChampionsUsageRankDailyModel
		if err := tx.Find(&part).Error; err != nil {
			return nil, err
		}
		out = append(out, part...)
	}
	if len(ids) > inChunkSize {
		sort.Slice(out, func(i, j int) bool {
			if !out[i].SnapshotDate.Equal(out[j].SnapshotDate) {
				return out[i].SnapshotDate.After(out[j].SnapshotDate)
			}
			return out[i].UsagePokemonID > out[j].UsagePokemonID
		})
		if limit > 0 && len(out) > limit {
			out = out[:limit]
		}
	}
	return out, nil
}

// SummarizeChampionsUsageRankDailyByUsageIDs computes true full-season rank bounds and snapshot
// counts directly in PostgreSQL via a single-table GROUP BY on the primary key prefix,
// independent of any days window truncation on the daily series.
func (s *Store) SummarizeChampionsUsageRankDailyByUsageIDs(ctx context.Context, usagePokemonIDs []int) ([]ChampionsUsageRankDailySummary, error) {
	ids := uniqueInts(usagePokemonIDs)
	if len(ids) == 0 {
		return nil, nil
	}
	var out []ChampionsUsageRankDailySummary
	for _, chunk := range chunkInts(ids, inChunkSize) {
		var part []ChampionsUsageRankDailySummary
		err := s.gdb.WithContext(ctx).
			Model(&ChampionsUsageRankDailyModel{}).
			Select("usage_pokemon_id, MIN(snapshot_date) AS start_date, MAX(snapshot_date) AS end_date, COUNT(*) AS point_count, MIN(rank) AS best_rank, MAX(rank) AS worst_rank").
			Where("usage_pokemon_id IN ?", chunk).
			Group("usage_pokemon_id").
			Scan(&part).Error
		if err != nil {
			return nil, err
		}
		out = append(out, part...)
	}
	return out, nil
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

// ── Single-Table Writes & Sync Operations ──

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
					{Name: "form_id"},
				},
				DoUpdates: clause.AssignmentColumns([]string{"pokemon_id", "rank", "fetched_at"}),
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
	seen := make(map[int]bool, len(rows))
	keep := make([]int, 0, len(rows))
	batch := make([]ChampionsUsageMoveModel, 0, len(rows))
	for i := range rows {
		r := rows[i]
		if r.MoveID <= 0 || seen[r.MoveID] {
			continue
		}
		seen[r.MoveID] = true
		r.ID = 0
		r.UsagePokemonID = parentID
		batch = append(batch, r)
		keep = append(keep, r.MoveID)
	}
	if len(batch) == 0 {
		return 0, nil
	}
	for _, chunk := range chunkSlice(batch, inChunkSize) {
		err := s.gdb.WithContext(ctx).
			Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "usage_pokemon_id"}, {Name: "move_id"}},
				DoUpdates: clause.AssignmentColumns([]string{"rank", "percentage"}),
			}).
			Create(&chunk).Error
		if err != nil {
			return 0, err
		}
	}
	if err := s.gdb.WithContext(ctx).
		Where("usage_pokemon_id = ? AND move_id NOT IN ?", parentID, keep).
		Delete(&ChampionsUsageMoveModel{}).Error; err != nil {
		return 0, err
	}
	return len(keep), nil
}

func (s *Store) UpsertAndPruneUsageItems(ctx context.Context, parentID int, rows []ChampionsUsageItemModel) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	seen := make(map[int]bool, len(rows))
	keep := make([]int, 0, len(rows))
	batch := make([]ChampionsUsageItemModel, 0, len(rows))
	for i := range rows {
		r := rows[i]
		if r.ItemID <= 0 || seen[r.ItemID] {
			continue
		}
		seen[r.ItemID] = true
		r.ID = 0
		r.UsagePokemonID = parentID
		batch = append(batch, r)
		keep = append(keep, r.ItemID)
	}
	if len(batch) == 0 {
		return 0, nil
	}
	for _, chunk := range chunkSlice(batch, inChunkSize) {
		err := s.gdb.WithContext(ctx).
			Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "usage_pokemon_id"}, {Name: "item_id"}},
				DoUpdates: clause.AssignmentColumns([]string{"rank", "percentage"}),
			}).
			Create(&chunk).Error
		if err != nil {
			return 0, err
		}
	}
	if err := s.gdb.WithContext(ctx).
		Where("usage_pokemon_id = ? AND item_id NOT IN ?", parentID, keep).
		Delete(&ChampionsUsageItemModel{}).Error; err != nil {
		return 0, err
	}
	return len(keep), nil
}

func (s *Store) UpsertAndPruneUsageAbilities(ctx context.Context, parentID int, rows []ChampionsUsageAbilityModel) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	seen := make(map[int]bool, len(rows))
	keep := make([]int, 0, len(rows))
	batch := make([]ChampionsUsageAbilityModel, 0, len(rows))
	for i := range rows {
		r := rows[i]
		if r.AbilityID <= 0 || seen[r.AbilityID] {
			continue
		}
		seen[r.AbilityID] = true
		r.ID = 0
		r.UsagePokemonID = parentID
		batch = append(batch, r)
		keep = append(keep, r.AbilityID)
	}
	if len(batch) == 0 {
		return 0, nil
	}
	for _, chunk := range chunkSlice(batch, inChunkSize) {
		err := s.gdb.WithContext(ctx).
			Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "usage_pokemon_id"}, {Name: "ability_id"}},
				DoUpdates: clause.AssignmentColumns([]string{"rank", "percentage"}),
			}).
			Create(&chunk).Error
		if err != nil {
			return 0, err
		}
	}
	if err := s.gdb.WithContext(ctx).
		Where("usage_pokemon_id = ? AND ability_id NOT IN ?", parentID, keep).
		Delete(&ChampionsUsageAbilityModel{}).Error; err != nil {
		return 0, err
	}
	return len(keep), nil
}

func (s *Store) UpsertAndPruneUsageNatures(ctx context.Context, parentID int, rows []ChampionsUsageNatureModel) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	seen := make(map[int]bool, len(rows))
	keep := make([]int, 0, len(rows))
	batch := make([]ChampionsUsageNatureModel, 0, len(rows))
	for i := range rows {
		r := rows[i]
		if r.NatureID <= 0 || seen[r.NatureID] {
			continue
		}
		seen[r.NatureID] = true
		r.ID = 0
		r.UsagePokemonID = parentID
		batch = append(batch, r)
		keep = append(keep, r.NatureID)
	}
	if len(batch) == 0 {
		return 0, nil
	}
	for _, chunk := range chunkSlice(batch, inChunkSize) {
		err := s.gdb.WithContext(ctx).
			Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "usage_pokemon_id"}, {Name: "nature_id"}},
				DoUpdates: clause.AssignmentColumns([]string{"rank", "percentage"}),
			}).
			Create(&chunk).Error
		if err != nil {
			return 0, err
		}
	}
	if err := s.gdb.WithContext(ctx).
		Where("usage_pokemon_id = ? AND nature_id NOT IN ?", parentID, keep).
		Delete(&ChampionsUsageNatureModel{}).Error; err != nil {
		return 0, err
	}
	return len(keep), nil
}

func (s *Store) UpsertAndPruneUsagePartners(ctx context.Context, parentID int, rows []ChampionsUsagePartnerModel) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	seen := make(map[int]bool, len(rows))
	keep := make([]int, 0, len(rows))
	batch := make([]ChampionsUsagePartnerModel, 0, len(rows))
	for i := range rows {
		r := rows[i]
		if r.PartnerPokemonID <= 0 || r.PartnerFormID <= 0 || seen[r.PartnerFormID] {
			continue
		}
		seen[r.PartnerFormID] = true
		r.ID = 0
		r.UsagePokemonID = parentID
		batch = append(batch, r)
		keep = append(keep, r.PartnerFormID)
	}
	if len(batch) == 0 {
		return 0, nil
	}
	for _, chunk := range chunkSlice(batch, inChunkSize) {
		err := s.gdb.WithContext(ctx).
			Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "usage_pokemon_id"}, {Name: "partner_form_id"}},
				DoUpdates: clause.AssignmentColumns([]string{"partner_pokemon_id", "rank"}),
			}).
			Create(&chunk).Error
		if err != nil {
			return 0, err
		}
	}
	if err := s.gdb.WithContext(ctx).
		Where("usage_pokemon_id = ? AND partner_form_id NOT IN ?", parentID, keep).
		Delete(&ChampionsUsagePartnerModel{}).Error; err != nil {
		return 0, err
	}
	return len(keep), nil
}

func (s *Store) UpsertAndPruneUsageEvSpreads(ctx context.Context, parentID int, rows []ChampionsUsageEvSpreadModel) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	keep := make(map[string]bool, len(rows))
	batch := make([]ChampionsUsageEvSpreadModel, 0, len(rows))
	for i := range rows {
		r := rows[i]
		k := fmt.Sprintf("%d|%d|%d|%d|%d|%d", r.HP, r.Atk, r.Def, r.SpA, r.SpD, r.Spe)
		if keep[k] {
			continue
		}
		keep[k] = true
		r.ID = 0
		r.UsagePokemonID = parentID
		batch = append(batch, r)
	}
	if len(batch) == 0 {
		return 0, nil
	}
	for _, chunk := range chunkSlice(batch, inChunkSize) {
		err := s.gdb.WithContext(ctx).
			Clauses(clause.OnConflict{
				Columns: []clause.Column{
					{Name: "usage_pokemon_id"},
					{Name: "hp"}, {Name: "atk"}, {Name: "def"},
					{Name: "sp_atk"}, {Name: "sp_def"}, {Name: "speed"},
				},
				DoUpdates: clause.AssignmentColumns([]string{"rank", "percentage"}),
			}).
			Create(&chunk).Error
		if err != nil {
			return 0, err
		}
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
	return len(batch), nil
}
