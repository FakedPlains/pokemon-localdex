package store

import (
	"context"
	"errors"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/utils"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ── GORM Table Models: Champions Regulations & Seasons ──

type ChampionsRegulationModel struct {
	ID              int        `gorm:"column:id;primaryKey"`
	RegulationCode  string     `gorm:"column:regulation_code"`
	Name            *string    `gorm:"column:name"`
	StartAt         *time.Time `gorm:"column:start_at;type:timestamptz"`
	EndAt           *time.Time `gorm:"column:end_at;type:timestamptz"`
	SpecialFeature  *string    `gorm:"column:special_feature"`
	HeldItemRule    *string    `gorm:"column:held_item_rule"`
	BattleTime      *string    `gorm:"column:battle_time"`
	SourceURL       *string    `gorm:"column:source_url"`
	SourceTitle     *string    `gorm:"column:source_title"`
	SourceFetchedAt *time.Time `gorm:"column:source_fetched_at;type:timestamptz"`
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
	ID              int        `gorm:"column:id;primaryKey"`
	SeasonCode      string     `gorm:"column:season_code"`
	RegulationID    *int       `gorm:"column:regulation_id"`
	RegulationCode  string     `gorm:"column:regulation_code"`
	StartAt         *time.Time `gorm:"column:start_at;type:timestamptz"`
	EndAt           *time.Time `gorm:"column:end_at;type:timestamptz"`
	SourceURL       *string    `gorm:"column:source_url"`
	SourceTitle     *string    `gorm:"column:source_title"`
	SourceFetchedAt *time.Time `gorm:"column:source_fetched_at;type:timestamptz"`
}

func (ChampionsSeasonModel) TableName() string { return "champions_seasons" }

type ChampionsRegulationPokemonModel struct {
	ID           int     `gorm:"column:id;primaryKey"`
	RegulationID int     `gorm:"column:regulation_id"`
	PokemonID    *int    `gorm:"column:pokemon_id"`
	FormID       *int    `gorm:"column:form_id"`
	MSPCode      string  `gorm:"column:msp_code"`
	FormCode     *string `gorm:"column:form_code"`
	NameZh       string  `gorm:"column:name_zh"`
	SortOrder    int     `gorm:"column:sort_order"`
}

func (ChampionsRegulationPokemonModel) TableName() string { return "champions_regulation_pokemon" }

// ── Single-Table Queries ──

func (s *Store) ListChampionsSeasons(ctx context.Context) ([]ChampionsSeasonModel, error) {
	var rows []ChampionsSeasonModel
	err := s.gdb.WithContext(ctx).Order("start_at DESC NULLS LAST, id DESC").Find(&rows).Error
	return rows, err
}

func (s *Store) ListAllChampionsRegulations(ctx context.Context) ([]ChampionsRegulationModel, error) {
	var rows []ChampionsRegulationModel
	err := s.gdb.WithContext(ctx).Order("start_at DESC NULLS LAST, id DESC").Find(&rows).Error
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

// FindLatestActiveChampionsSeason returns the active season covering now (start_at <= now <= end_at,
// or open-ended end_at IS NULL), ordered by start_at DESC, id DESC.
// If no season covers now (e.g. brief off-season gap), it falls back to the latest started season
// (start_at <= now) so future pre-populated seasons are never picked prematurely.
func (s *Store) FindLatestActiveChampionsSeason(ctx context.Context, now time.Time) (*ChampionsSeasonModel, error) {
	at := now.In(utils.ShanghaiLocation)
	var season ChampionsSeasonModel
	err := s.gdb.WithContext(ctx).
		Where("start_at IS NOT NULL AND start_at <= ? AND (end_at IS NULL OR end_at >= ?)", at, at).
		Order("start_at DESC, id DESC").
		First(&season).Error
	if err == nil {
		return &season, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	err = s.gdb.WithContext(ctx).
		Where("start_at IS NOT NULL AND start_at <= ?", at).
		Order("start_at DESC, id DESC").
		First(&season).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &season, nil
}

// FindLatestChampionsSeasonEndAt returns the maximum non-null end_at in champions_seasons.
func (s *Store) FindLatestChampionsSeasonEndAt(ctx context.Context) (*time.Time, error) {
	var row ChampionsSeasonModel
	err := s.gdb.WithContext(ctx).
		Select("end_at").
		Where("end_at IS NOT NULL").
		Order("end_at DESC, id DESC").
		First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if row.EndAt == nil {
		return nil, nil
	}
	t := row.EndAt.In(utils.ShanghaiLocation)
	return &t, nil
}

// FindLatestChampionsRegulationEndAt returns the maximum non-null end_at in champions_regulations.
func (s *Store) FindLatestChampionsRegulationEndAt(ctx context.Context) (*time.Time, error) {
	var row ChampionsRegulationModel
	err := s.gdb.WithContext(ctx).
		Select("end_at").
		Where("end_at IS NOT NULL").
		Order("end_at DESC, id DESC").
		First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if row.EndAt == nil {
		return nil, nil
	}
	t := row.EndAt.In(utils.ShanghaiLocation)
	return &t, nil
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

func (s *Store) CountChampionsRegulationPokemonByRegIDs(ctx context.Context, regIDs []int) (map[int]int, error) {
	ids := uniqueInts(regIDs)
	out := make(map[int]int, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	type countRow struct {
		RegulationID int `gorm:"column:regulation_id"`
		Cnt          int `gorm:"column:cnt"`
	}
	for _, chunk := range chunkInts(ids, inChunkSize) {
		var rows []countRow
		if err := s.gdb.WithContext(ctx).
			Model(&ChampionsRegulationPokemonModel{}).
			Select("regulation_id, COUNT(*) AS cnt").
			Where("regulation_id IN ?", chunk).
			Group("regulation_id").
			Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			out[r.RegulationID] = r.Cnt
		}
	}
	return out, nil
}

func (s *Store) ListChampionsRegulationPokemonByRegIDs(ctx context.Context, regIDs []int) ([]ChampionsRegulationPokemonModel, error) {
	ids := uniqueInts(regIDs)
	if len(ids) == 0 {
		return nil, nil
	}
	var out []ChampionsRegulationPokemonModel
	for _, chunk := range chunkInts(ids, inChunkSize) {
		var rows []ChampionsRegulationPokemonModel
		if err := s.gdb.WithContext(ctx).
			Where("regulation_id IN ?", chunk).
			Order("regulation_id ASC, sort_order ASC, id ASC").
			Find(&rows).Error; err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return out, nil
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

func (s *Store) ListChampionsRegulationItemsByRegIDs(ctx context.Context, regIDs []int) ([]ChampionsRegulationItemModel, error) {
	ids := uniqueInts(regIDs)
	if len(ids) == 0 {
		return nil, nil
	}
	var out []ChampionsRegulationItemModel
	for _, chunk := range chunkInts(ids, inChunkSize) {
		var rows []ChampionsRegulationItemModel
		if err := s.gdb.WithContext(ctx).
			Where("regulation_id IN ?", chunk).
			Order("regulation_id ASC, sort_order ASC, id ASC").
			Find(&rows).Error; err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return out, nil
}

// ── Single-Table Writes: Champions Regulations & Seasons ──

func (s *Store) UpsertChampionsRegulation(ctx context.Context, row *ChampionsRegulationModel) (int, error) {
	cp := *row
	cp.StartAt = utils.NormalizeTimePtrShanghai(cp.StartAt)
	cp.EndAt = utils.NormalizeTimePtrShanghai(cp.EndAt)
	cp.SourceFetchedAt = utils.NormalizeTimePtrShanghai(cp.SourceFetchedAt)

	err := s.gdb.WithContext(ctx).
		Clauses(
			clause.OnConflict{
				Columns: []clause.Column{{Name: "regulation_code"}},
				DoUpdates: clause.Assignments(map[string]any{
					"name":              gorm.Expr("EXCLUDED.name"),
					"start_at":          gorm.Expr("EXCLUDED.start_at"),
					"end_at":            gorm.Expr("EXCLUDED.end_at"),
					"special_feature":   gorm.Expr("EXCLUDED.special_feature"),
					"held_item_rule":    gorm.Expr("EXCLUDED.held_item_rule"),
					"battle_time":       gorm.Expr("EXCLUDED.battle_time"),
					"source_url":        gorm.Expr("COALESCE(EXCLUDED.source_url, champions_regulations.source_url)"),
					"source_title":      gorm.Expr("COALESCE(EXCLUDED.source_title, champions_regulations.source_title)"),
					"source_fetched_at": gorm.Expr("COALESCE(EXCLUDED.source_fetched_at, champions_regulations.source_fetched_at)"),
				}),
			},
			clause.Returning{Columns: []clause.Column{{Name: "id"}}},
		).
		Create(&cp).Error
	if err != nil {
		return 0, err
	}
	row.ID = cp.ID
	return cp.ID, nil
}

func (s *Store) UpsertChampionsSeason(ctx context.Context, row *ChampionsSeasonModel) (int, error) {
	cp := *row
	cp.StartAt = utils.NormalizeTimePtrShanghai(cp.StartAt)
	cp.EndAt = utils.NormalizeTimePtrShanghai(cp.EndAt)
	cp.SourceFetchedAt = utils.NormalizeTimePtrShanghai(cp.SourceFetchedAt)

	err := s.gdb.WithContext(ctx).
		Clauses(
			clause.OnConflict{
				Columns: []clause.Column{{Name: "season_code"}},
				DoUpdates: clause.Assignments(map[string]any{
					"regulation_id":     gorm.Expr("COALESCE(EXCLUDED.regulation_id, champions_seasons.regulation_id)"),
					"regulation_code":   gorm.Expr("EXCLUDED.regulation_code"),
					"start_at":          gorm.Expr("EXCLUDED.start_at"),
					"end_at":            gorm.Expr("EXCLUDED.end_at"),
					"source_url":        gorm.Expr("COALESCE(EXCLUDED.source_url, champions_seasons.source_url)"),
					"source_title":      gorm.Expr("COALESCE(EXCLUDED.source_title, champions_seasons.source_title)"),
					"source_fetched_at": gorm.Expr("COALESCE(EXCLUDED.source_fetched_at, champions_seasons.source_fetched_at)"),
				}),
			},
			clause.Returning{Columns: []clause.Column{{Name: "id"}}},
		).
		Create(&cp).Error
	if err != nil {
		return 0, err
	}
	row.ID = cp.ID
	return cp.ID, nil
}

func (s *Store) UpsertAndPruneChampionsRegulationPokemon(ctx context.Context, regID int, rows []ChampionsRegulationPokemonModel) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	keepKeys := make(map[string]bool, len(rows))
	normalized := make([]ChampionsRegulationPokemonModel, len(rows))
	for i := range rows {
		r := rows[i]
		r.ID = 0
		r.RegulationID = regID
		normalized[i] = r
		keepKeys[r.MSPCode+"|"+r.NameZh] = true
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
					{Name: "regulation_id"},
					{Name: "msp_code"},
					{Name: "name_zh"},
				},
				DoUpdates: clause.Assignments(map[string]any{
					"pokemon_id": gorm.Expr("COALESCE(EXCLUDED.pokemon_id, champions_regulation_pokemon.pokemon_id)"),
					"form_id":    gorm.Expr("COALESCE(EXCLUDED.form_id, champions_regulation_pokemon.form_id)"),
					"form_code":  gorm.Expr("EXCLUDED.form_code"),
					"sort_order": gorm.Expr("EXCLUDED.sort_order"),
				}),
			}).
			Create(&batch).Error
		if err != nil {
			return 0, err
		}
	}

	var existing []ChampionsRegulationPokemonModel
	if err := s.gdb.WithContext(ctx).
		Select("id", "msp_code", "name_zh").
		Where("regulation_id = ?", regID).
		Find(&existing).Error; err != nil {
		return 0, err
	}
	var staleIDs []int
	for _, r := range existing {
		if !keepKeys[r.MSPCode+"|"+r.NameZh] {
			staleIDs = append(staleIDs, r.ID)
		}
	}
	for _, chunk := range chunkInts(staleIDs, inChunkSize) {
		if err := s.gdb.WithContext(ctx).Where("id IN ?", chunk).Delete(&ChampionsRegulationPokemonModel{}).Error; err != nil {
			return 0, err
		}
	}
	return len(normalized), nil
}

func (s *Store) UpsertAndPruneChampionsRegulationItems(ctx context.Context, regID int, rows []ChampionsRegulationItemModel) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	keepIDs := make([]int, 0, len(rows))
	normalized := make([]ChampionsRegulationItemModel, len(rows))
	for i := range rows {
		r := rows[i]
		r.ID = 0
		r.RegulationID = regID
		normalized[i] = r
		keepIDs = append(keepIDs, r.ItemID)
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
					{Name: "regulation_id"},
					{Name: "item_id"},
				},
				DoUpdates: clause.AssignmentColumns([]string{"sort_order"}),
			}).
			Create(&batch).Error
		if err != nil {
			return 0, err
		}
	}

	if err := s.gdb.WithContext(ctx).
		Where("regulation_id = ? AND item_id NOT IN ?", regID, keepIDs).
		Delete(&ChampionsRegulationItemModel{}).Error; err != nil {
		return 0, err
	}
	return len(normalized), nil
}
