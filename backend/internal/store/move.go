package store

import (
	"context"
	"errors"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/utils"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// UnnumberedMoveIDBase is the reserved primary-key floor for unnumbered moves (e.g. G-Max moves).
	UnnumberedMoveIDBase = 10001
	// StubMoveIDBase is the reserved primary-key floor for placeholder moves created from learnsets.
	StubMoveIDBase = 900001
)

// ── GORM Table Model: moves ──

type MoveModel struct {
	ID                   int     `gorm:"column:id;primaryKey"`
	NameZh               string  `gorm:"column:name_zh"`
	NameJa               *string `gorm:"column:name_ja"`
	NameEn               *string `gorm:"column:name_en"`
	TypeName             *string `gorm:"column:type_name"`
	Category             *string `gorm:"column:category"`
	Power                *int    `gorm:"column:power"`
	Accuracy             *int    `gorm:"column:accuracy"`
	PP                   *int    `gorm:"column:pp"`
	Description          *string `gorm:"column:description"`
	EffectDetail         *string `gorm:"column:effect_detail"`
	IntroducedGeneration *int    `gorm:"column:introduced_generation"`
	SourceURL            *string `gorm:"column:source_url"`
	SourceTitle          *string `gorm:"column:source_title"`
	SourceFetchedAt      *string `gorm:"column:source_fetched_at"`
}

func (MoveModel) TableName() string { return "moves" }

type MoveQueryFilter struct {
	Query      string
	Type       string
	Category   string
	Generation *int
	Limit      *int
	Offset     int
}

func applyMoveFilter(tx *gorm.DB, f MoveQueryFilter) *gorm.DB {
	if f.Query != "" {
		v := likeContains(f.Query)
		tx = tx.Where(`(name_zh LIKE ? ESCAPE '\' OR name_ja LIKE ? ESCAPE '\' OR LOWER(name_en) LIKE LOWER(?) ESCAPE '\' OR CAST(id AS TEXT) LIKE ? ESCAPE '\')`, v, v, v, v)
	}
	if f.Type != "" {
		tx = tx.Where("type_name = ?", f.Type)
	}
	if f.Category != "" {
		tx = tx.Where("category = ?", f.Category)
	}
	if f.Generation != nil && *f.Generation > 0 {
		tx = tx.Where("introduced_generation = ?", *f.Generation)
	}
	return tx
}

// ── Single-Table Queries ──

func (s *Store) ListMoves(ctx context.Context, filter MoveQueryFilter) ([]MoveModel, error) {
	tx := applyMoveFilter(s.gdb.WithContext(ctx).Model(&MoveModel{}), filter).
		Select("id", "name_zh", "name_ja", "name_en", "type_name", "category", "power", "accuracy", "pp", "description", "introduced_generation").
		Order("id ASC")
	if filter.Limit != nil {
		tx = tx.Limit(*filter.Limit).Offset(filter.Offset)
	}
	var rows []MoveModel
	err := tx.Find(&rows).Error
	return rows, err
}

func (s *Store) FindMoveByIDOrName(ctx context.Context, idOrName string) (*MoveModel, error) {
	return findByIDOrName[MoveModel](ctx, s.gdb, idOrName)
}

func (s *Store) ListMoveGenerationRecords(ctx context.Context, moveID int) ([]GenerationRecordRow, error) {
	return s.listGenerationRecords(ctx, "move_generation_records", "move_id", moveID)
}

func (s *Store) PositionMoveByID(ctx context.Context, id int, filter MoveQueryFilter) (*int, error) {
	return s.positionByID(ctx, &MoveModel{}, id, func(tx *gorm.DB) *gorm.DB {
		return applyMoveFilter(tx, filter)
	})
}

func (s *Store) FindMovesByIDs(ctx context.Context, moveIDs []int) ([]MoveModel, error) {
	ids := uniqueInts(moveIDs)
	out := make([]MoveModel, 0, len(ids))
	for _, chunk := range chunkInts(ids, inChunkSize) {
		var rows []MoveModel
		if err := s.gdb.WithContext(ctx).
			Select("id", "name_zh", "name_en", "type_name", "category", "power", "accuracy", "pp", "description").
			Where("id IN ?", chunk).
			Find(&rows).Error; err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return out, nil
}

func (s *Store) ListAllMovesForResolve(ctx context.Context) ([]MoveModel, error) {
	var rows []MoveModel
	err := s.gdb.WithContext(ctx).
		Select("id", "name_zh", "name_ja", "name_en", "type_name", "category", "power").
		Order("id ASC").
		Find(&rows).Error
	return rows, err
}

func (s *Store) SearchMoves(ctx context.Context, query string, limit int) ([]MoveModel, error) {
	v := likeContains(query)
	var rows []MoveModel
	err := s.gdb.WithContext(ctx).
		Select("id", "name_zh", "name_en", "type_name", "category", "power").
		Where(`name_zh LIKE ? ESCAPE '\' OR LOWER(name_en) LIKE LOWER(?) ESCAPE '\' OR name_ja LIKE ? ESCAPE '\'`, v, v, v).
		Order("id ASC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

func (s *Store) FindMoveNameEn(ctx context.Context, id int, nameZh string) (string, error) {
	db := s.gdb.WithContext(ctx)
	if id > 0 {
		var row MoveModel
		err := db.Select("name_en").Where("id = ?", id).Take(&row).Error
		if err == nil && row.NameEn != nil && *row.NameEn != "" {
			return *row.NameEn, nil
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return "", err
		}
	}
	if nameZh != "" {
		var row MoveModel
		err := db.Select("name_en").Where("name_zh = ?", nameZh).Take(&row).Error
		if err == nil && row.NameEn != nil && *row.NameEn != "" {
			return *row.NameEn, nil
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return "", err
		}
	}
	return "", nil
}

// ── Single-Table Writes ──

// UpsertMove writes one move row using its canonical ID (row.ID > 0) or allocating
// a stable unnumbered ID in [UnnumberedMoveIDBase, StubMoveIDBase) when row.ID <= 0.
// When an official or unnumbered move promotes an older temporary/stub row of the same
// name_zh, all logical foreign keys are migrated to the new ID before deleting the old row.
func (s *Store) UpsertMove(ctx context.Context, row *MoveModel) (int, error) {
	cp := *row
	db := s.gdb.WithContext(ctx)
	if cp.ID <= 0 {
		var existing MoveModel
		// Prefer reusing an existing canonical or unnumbered row; stubs (>= StubMoveIDBase)
		// are promoted into a freshly allocated unnumbered ID below.
		err := db.Select("id").
			Where("name_zh = ? AND id < ?", cp.NameZh, StubMoveIDBase).
			Order("id ASC").
			Take(&existing).Error
		if err == nil && existing.ID > 0 {
			cp.ID = existing.ID
		} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, err
		} else {
			var maxID *int
			if err := db.Model(&MoveModel{}).
				Select("MAX(id)").
				Where("id >= ? AND id < ?", UnnumberedMoveIDBase, StubMoveIDBase).
				Scan(&maxID).Error; err != nil {
				return 0, err
			}
			cp.ID = UnnumberedMoveIDBase
			if maxID != nil && *maxID >= cp.ID {
				cp.ID = *maxID + 1
			}
		}
	}

	err := db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "id"}},
		DoUpdates: clause.Assignments(map[string]any{
			"name_zh":               gorm.Expr("EXCLUDED.name_zh"),
			"name_ja":               gorm.Expr("COALESCE(EXCLUDED.name_ja, moves.name_ja)"),
			"name_en":               gorm.Expr("COALESCE(EXCLUDED.name_en, moves.name_en)"),
			"type_name":             gorm.Expr("COALESCE(EXCLUDED.type_name, moves.type_name)"),
			"category":              gorm.Expr("COALESCE(EXCLUDED.category, moves.category)"),
			"power":                 gorm.Expr("COALESCE(EXCLUDED.power, moves.power)"),
			"accuracy":              gorm.Expr("COALESCE(EXCLUDED.accuracy, moves.accuracy)"),
			"pp":                    gorm.Expr("COALESCE(EXCLUDED.pp, moves.pp)"),
			"description":           gorm.Expr("COALESCE(EXCLUDED.description, moves.description)"),
			"effect_detail":         gorm.Expr("COALESCE(EXCLUDED.effect_detail, moves.effect_detail)"),
			"introduced_generation": gorm.Expr("COALESCE(EXCLUDED.introduced_generation, moves.introduced_generation)"),
			"source_url":            gorm.Expr("COALESCE(EXCLUDED.source_url, moves.source_url)"),
			"source_title":          gorm.Expr("COALESCE(EXCLUDED.source_title, moves.source_title)"),
			"source_fetched_at":     gorm.Expr("COALESCE(EXCLUDED.source_fetched_at, moves.source_fetched_at)"),
		}),
	}).Create(&cp).Error
	if err != nil {
		return 0, err
	}

	// Promote any temporary/stub rows matching name_zh when writing a higher-authority ID.
	promoteFloor := 0
	switch {
	case cp.ID > 0 && cp.ID < UnnumberedMoveIDBase:
		promoteFloor = UnnumberedMoveIDBase
	case cp.ID >= UnnumberedMoveIDBase && cp.ID < StubMoveIDBase:
		promoteFloor = StubMoveIDBase
	}
	if promoteFloor > 0 && cp.NameZh != "" {
		if err := promoteTemporaryMoveIDs(db, cp.NameZh, cp.ID, promoteFloor); err != nil {
			return 0, err
		}
	}

	row.ID = cp.ID
	return cp.ID, nil
}

// promoteTemporaryMoveIDs migrates all logical FK references from temporary/stub move rows
// (>= minTempID) matching nameZh into targetID, then deletes the obsolete temporary rows.
func promoteTemporaryMoveIDs(db *gorm.DB, nameZh string, targetID, minTempID int) error {
	nameCands := []string{nameZh}
	if fw := utils.ToFullwidthAlnum(nameZh); fw != nameZh {
		nameCands = append(nameCands, fw)
	}
	var oldIDs []int
	if err := db.Model(&MoveModel{}).
		Where("name_zh IN ? AND id >= ? AND id != ?", nameCands, minTempID, targetID).
		Pluck("id", &oldIDs).Error; err != nil {
		return err
	}
	if len(oldIDs) == 0 {
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		for _, oldID := range oldIDs {
			if err := tx.Exec(`UPDATE pokemon_moves SET move_id = ? WHERE move_id = ?`, targetID, oldID).Error; err != nil {
				return err
			}
			if err := tx.Exec(`
				DELETE FROM move_generation_records old
				USING move_generation_records cur
				WHERE old.move_id = ? AND cur.move_id = ?
				  AND old.generation = cur.generation
				  AND old.game_version_code = cur.game_version_code`, oldID, targetID).Error; err != nil {
				return err
			}
			if err := tx.Exec(`UPDATE move_generation_records SET move_id = ? WHERE move_id = ?`, targetID, oldID).Error; err != nil {
				return err
			}
			if err := tx.Exec(`
				DELETE FROM move_flags old
				USING move_flags cur
				WHERE old.move_id = ? AND cur.move_id = ? AND old.flag = cur.flag`, oldID, targetID).Error; err != nil {
				return err
			}
			if err := tx.Exec(`UPDATE move_flags SET move_id = ? WHERE move_id = ?`, targetID, oldID).Error; err != nil {
				return err
			}
			if err := tx.Exec(`UPDATE move_battle_effects SET move_id = ? WHERE move_id = ?`, targetID, oldID).Error; err != nil {
				return err
			}
			if err := tx.Exec(`
				DELETE FROM field_effect_sources old
				USING field_effect_sources cur
				WHERE old.source_type = 2 AND cur.source_type = 2
				  AND old.source_id = ? AND cur.source_id = ?
				  AND old.field_effect_id = cur.field_effect_id
				  AND old.trigger_method = cur.trigger_method
				  AND COALESCE(old.condition_key, '') = COALESCE(cur.condition_key, '')`, oldID, targetID).Error; err != nil {
				return err
			}
			if err := tx.Exec(`UPDATE field_effect_sources SET source_id = ? WHERE source_type = 2 AND source_id = ?`, targetID, oldID).Error; err != nil {
				return err
			}
			if err := tx.Exec(`
				DELETE FROM champions_usage_moves old
				USING champions_usage_moves cur
				WHERE old.move_id = ? AND cur.move_id = ?
				  AND old.usage_pokemon_id = cur.usage_pokemon_id`, oldID, targetID).Error; err != nil {
				return err
			}
			if err := tx.Exec(`UPDATE champions_usage_moves SET move_id = ? WHERE move_id = ?`, targetID, oldID).Error; err != nil {
				return err
			}
			if err := tx.Where("id = ?", oldID).Delete(&MoveModel{}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) UpsertMoveGenerationRecords(ctx context.Context, moveID int, rows []GenerationRecordUpsert) error {
	return s.upsertGenerationRecords(ctx, "move_generation_records", "move_id", moveID, rows)
}

// EnsureMovesByNameZh resolves move IDs in batch (matching both halfwidth and fullwidth
// alphanumerics) and inserts placeholder rows (>= StubMoveIDBase) for any missing names.
func (s *Store) EnsureMovesByNameZh(ctx context.Context, names []string) (map[string]int, error) {
	out := make(map[string]int, len(names))
	unique := make([]string, 0, len(names))
	seen := make(map[string]struct{}, len(names))
	queryNames := make([]string, 0, len(names)*2)
	querySeen := make(map[string]struct{}, len(names)*2)
	for _, raw := range names {
		n := strings.TrimSpace(raw)
		if n == "" {
			continue
		}
		if _, ok := seen[n]; !ok {
			seen[n] = struct{}{}
			unique = append(unique, n)
		}
		for _, cand := range []string{n, utils.ToFullwidthAlnum(n)} {
			if _, ok := querySeen[cand]; !ok {
				querySeen[cand] = struct{}{}
				queryNames = append(queryNames, cand)
			}
		}
	}
	if len(unique) == 0 {
		return out, nil
	}

	db := s.gdb.WithContext(ctx)
	foundByName := make(map[string]int, len(unique))
	for _, chunk := range chunkSlice(queryNames, inChunkSize) {
		var rows []MoveModel
		if err := db.Select("id", "name_zh").Where("name_zh IN ?", chunk).Order("id ASC").Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			if _, exists := foundByName[r.NameZh]; !exists {
				foundByName[r.NameZh] = r.ID
			}
		}
	}

	var missing []string
	for _, n := range unique {
		if id, ok := foundByName[n]; ok {
			out[n] = id
		} else if id, ok := foundByName[utils.ToFullwidthAlnum(n)]; ok {
			out[n] = id
		} else {
			missing = append(missing, n)
		}
	}
	if len(missing) == 0 {
		return out, nil
	}

	var maxStub *int
	if err := db.Model(&MoveModel{}).Select("MAX(id)").Where("id >= ?", StubMoveIDBase).Scan(&maxStub).Error; err != nil {
		return nil, err
	}
	nextID := StubMoveIDBase
	if maxStub != nil && *maxStub >= nextID {
		nextID = *maxStub + 1
	}

	stubs := make([]MoveModel, 0, len(missing))
	for _, n := range missing {
		stubs = append(stubs, MoveModel{ID: nextID, NameZh: n})
		out[n] = nextID
		nextID++
	}
	for _, batch := range chunkSlice(stubs, inChunkSize) {
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&batch).Error; err != nil {
			return nil, err
		}
	}
	return out, nil
}
