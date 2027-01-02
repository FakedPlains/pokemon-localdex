package store

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// UnnumberedAbilityIDBase is the reserved primary-key floor for abilities without an official index.
const UnnumberedAbilityIDBase = 10001

// ── GORM Table Model: abilities ──

type AbilityModel struct {
	ID                   int     `gorm:"column:id;primaryKey"`
	NameZh               string  `gorm:"column:name_zh"`
	NameJa               *string `gorm:"column:name_ja"`
	NameEn               *string `gorm:"column:name_en"`
	Description          *string `gorm:"column:description"`
	EffectDetail         *string `gorm:"column:effect_detail"`
	IntroducedGeneration *int    `gorm:"column:introduced_generation"`
	SourceURL            *string `gorm:"column:source_url"`
	SourceTitle          *string `gorm:"column:source_title"`
	SourceFetchedAt      *string `gorm:"column:source_fetched_at"`
}

func (AbilityModel) TableName() string { return "abilities" }

type AbilityQueryFilter struct {
	Query      string
	Generation *int
	Limit      *int
	Offset     int
}

func applyAbilityFilter(tx *gorm.DB, f AbilityQueryFilter) *gorm.DB {
	if f.Query != "" {
		v := likeContains(f.Query)
		tx = tx.Where(`(name_zh LIKE ? ESCAPE '\' OR name_ja LIKE ? ESCAPE '\' OR LOWER(name_en) LIKE LOWER(?) ESCAPE '\')`, v, v, v)
	}
	if f.Generation != nil && *f.Generation > 0 {
		tx = tx.Where("introduced_generation = ?", *f.Generation)
	}
	return tx
}

// ── Single-Table Queries ──

func (s *Store) ListAbilities(ctx context.Context, filter AbilityQueryFilter) ([]AbilityModel, error) {
	tx := applyAbilityFilter(s.gdb.WithContext(ctx).Model(&AbilityModel{}), filter).
		Select("id", "name_zh", "name_ja", "name_en", "description", "introduced_generation").
		Order("id ASC")
	if filter.Limit != nil {
		tx = tx.Limit(*filter.Limit).Offset(filter.Offset)
	}
	var rows []AbilityModel
	err := tx.Find(&rows).Error
	return rows, err
}

func (s *Store) FindAbilityByIDOrName(ctx context.Context, idOrName string) (*AbilityModel, error) {
	return findByIDOrName[AbilityModel](ctx, s.gdb, idOrName)
}

func (s *Store) ListAbilityGenerationRecords(ctx context.Context, abilityID int) ([]GenerationRecordRow, error) {
	return s.listGenerationRecords(ctx, "ability_generation_records", "ability_id", abilityID)
}

func (s *Store) PositionAbilityByID(ctx context.Context, id int, filter AbilityQueryFilter) (*int, error) {
	return s.positionByID(ctx, &AbilityModel{}, id, func(tx *gorm.DB) *gorm.DB {
		return applyAbilityFilter(tx, filter)
	})
}

func (s *Store) FindAbilitiesByIDs(ctx context.Context, abilityIDs []int) ([]AbilityModel, error) {
	ids := uniqueInts(abilityIDs)
	out := make([]AbilityModel, 0, len(ids))
	for _, chunk := range chunkInts(ids, inChunkSize) {
		var rows []AbilityModel
		if err := s.gdb.WithContext(ctx).
			Select("id", "name_zh", "name_en", "description").
			Where("id IN ?", chunk).
			Find(&rows).Error; err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return out, nil
}

func (s *Store) ListAllAbilitiesForResolve(ctx context.Context) ([]AbilityModel, error) {
	var rows []AbilityModel
	err := s.gdb.WithContext(ctx).Select("id", "name_zh", "name_ja", "name_en").Order("id ASC").Find(&rows).Error
	return rows, err
}

func (s *Store) SearchAbilities(ctx context.Context, query string, limit int) ([]AbilityModel, error) {
	v := likeContains(query)
	var rows []AbilityModel
	err := s.gdb.WithContext(ctx).
		Select("id", "name_zh", "name_en", "description").
		Where(`name_zh LIKE ? ESCAPE '\' OR LOWER(name_en) LIKE LOWER(?) ESCAPE '\' OR name_ja LIKE ? ESCAPE '\'`, v, v, v).
		Order("id ASC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

func (s *Store) FindAbilityNameEn(ctx context.Context, id int, nameZh string) (string, error) {
	db := s.gdb.WithContext(ctx)
	if id > 0 {
		var row AbilityModel
		err := db.Select("name_en").Where("id = ?", id).Take(&row).Error
		if err == nil && row.NameEn != nil && *row.NameEn != "" {
			return *row.NameEn, nil
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return "", err
		}
	}
	if nameZh != "" {
		var row AbilityModel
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

func (s *Store) FindAbilityIDByNameZh(ctx context.Context, nameZh string) (int, error) {
	var row AbilityModel
	err := s.gdb.WithContext(ctx).Select("id").Where("name_zh = ?", nameZh).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return row.ID, nil
}

// BatchFindAbilityIDsByNameZh resolves a set of Simplified Chinese ability names to IDs in batches.
func (s *Store) BatchFindAbilityIDsByNameZh(ctx context.Context, names []string) (map[string]int, error) {
	out := make(map[string]int, len(names))
	seen := make(map[string]struct{}, len(names))
	unique := make([]string, 0, len(names))
	for _, n := range names {
		if n == "" {
			continue
		}
		if _, ok := seen[n]; !ok {
			seen[n] = struct{}{}
			unique = append(unique, n)
		}
	}
	for _, chunk := range chunkSlice(unique, inChunkSize) {
		var rows []AbilityModel
		if err := s.gdb.WithContext(ctx).
			Select("id", "name_zh").
			Where("name_zh IN ?", chunk).
			Order("id ASC").
			Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			if _, exists := out[r.NameZh]; !exists {
				out[r.NameZh] = r.ID
			}
		}
	}
	return out, nil
}

// ── Single-Table Writes ──

// UpsertAbility writes one ability row using its canonical ID (row.ID > 0) or allocating
// a stable unnumbered ID >= UnnumberedAbilityIDBase when row.ID <= 0.
// When an official numbered ability promotes an older unnumbered row (>= UnnumberedAbilityIDBase)
// of the same name_zh, all logical foreign keys are migrated before deleting the old row.
func (s *Store) UpsertAbility(ctx context.Context, row *AbilityModel) (int, error) {
	cp := *row
	db := s.gdb.WithContext(ctx)
	if cp.ID <= 0 {
		existingID, err := s.FindAbilityIDByNameZh(ctx, cp.NameZh)
		if err != nil {
			return 0, err
		}
		if existingID > 0 {
			cp.ID = existingID
		} else {
			var maxID *int
			if err := db.Model(&AbilityModel{}).
				Select("MAX(id)").
				Where("id >= ?", UnnumberedAbilityIDBase).
				Scan(&maxID).Error; err != nil {
				return 0, err
			}
			cp.ID = UnnumberedAbilityIDBase
			if maxID != nil && *maxID >= cp.ID {
				cp.ID = *maxID + 1
			}
		}
	}

	err := db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "id"}},
		DoUpdates: clause.Assignments(map[string]any{
			"name_zh":               gorm.Expr("EXCLUDED.name_zh"),
			"name_ja":               gorm.Expr("COALESCE(EXCLUDED.name_ja, abilities.name_ja)"),
			"name_en":               gorm.Expr("COALESCE(EXCLUDED.name_en, abilities.name_en)"),
			"description":           gorm.Expr("COALESCE(EXCLUDED.description, abilities.description)"),
			"effect_detail":         gorm.Expr("COALESCE(EXCLUDED.effect_detail, abilities.effect_detail)"),
			"introduced_generation": gorm.Expr("COALESCE(EXCLUDED.introduced_generation, abilities.introduced_generation)"),
			"source_url":            gorm.Expr("COALESCE(EXCLUDED.source_url, abilities.source_url)"),
			"source_title":          gorm.Expr("COALESCE(EXCLUDED.source_title, abilities.source_title)"),
			"source_fetched_at":     gorm.Expr("COALESCE(EXCLUDED.source_fetched_at, abilities.source_fetched_at)"),
		}),
	}).Create(&cp).Error
	if err != nil {
		return 0, err
	}

	if cp.ID > 0 && cp.ID < UnnumberedAbilityIDBase && cp.NameZh != "" {
		if err := promoteTemporaryAbilityIDs(db, cp.NameZh, cp.ID); err != nil {
			return 0, err
		}
	}

	row.ID = cp.ID
	return cp.ID, nil
}

// promoteTemporaryAbilityIDs migrates all logical FK references from unnumbered ability rows
// (>= UnnumberedAbilityIDBase) matching nameZh into targetID, then deletes the old rows.
func promoteTemporaryAbilityIDs(db *gorm.DB, nameZh string, targetID int) error {
	var oldIDs []int
	if err := db.Model(&AbilityModel{}).
		Where("name_zh = ? AND id >= ? AND id != ?", nameZh, UnnumberedAbilityIDBase, targetID).
		Pluck("id", &oldIDs).Error; err != nil {
		return err
	}
	if len(oldIDs) == 0 {
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		for _, oldID := range oldIDs {
			if err := tx.Exec(`UPDATE pokemon_form_abilities SET ability_id = ? WHERE ability_id = ?`, targetID, oldID).Error; err != nil {
				return err
			}
			if err := tx.Exec(`
				DELETE FROM ability_generation_records old
				USING ability_generation_records cur
				WHERE old.ability_id = ? AND cur.ability_id = ?
				  AND old.generation = cur.generation
				  AND old.game_version_code = cur.game_version_code`, oldID, targetID).Error; err != nil {
				return err
			}
			if err := tx.Exec(`UPDATE ability_generation_records SET ability_id = ? WHERE ability_id = ?`, targetID, oldID).Error; err != nil {
				return err
			}
			if err := tx.Exec(`UPDATE ability_battle_effects SET ability_id = ? WHERE ability_id = ?`, targetID, oldID).Error; err != nil {
				return err
			}
			if err := tx.Exec(`
				DELETE FROM field_effect_sources old
				USING field_effect_sources cur
				WHERE old.source_type = 1 AND cur.source_type = 1
				  AND old.source_id = ? AND cur.source_id = ?
				  AND old.field_effect_id = cur.field_effect_id
				  AND old.trigger_method = cur.trigger_method
				  AND COALESCE(old.condition_key, '') = COALESCE(cur.condition_key, '')`, oldID, targetID).Error; err != nil {
				return err
			}
			if err := tx.Exec(`UPDATE field_effect_sources SET source_id = ? WHERE source_type = 1 AND source_id = ?`, targetID, oldID).Error; err != nil {
				return err
			}
			if err := tx.Exec(`
				DELETE FROM champions_usage_abilities old
				USING champions_usage_abilities cur
				WHERE old.ability_id = ? AND cur.ability_id = ?
				  AND old.usage_pokemon_id = cur.usage_pokemon_id`, oldID, targetID).Error; err != nil {
				return err
			}
			if err := tx.Exec(`UPDATE champions_usage_abilities SET ability_id = ? WHERE ability_id = ?`, targetID, oldID).Error; err != nil {
				return err
			}
			if err := tx.Where("id = ?", oldID).Delete(&AbilityModel{}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) UpsertAbilityGenerationRecords(ctx context.Context, abilityID int, rows []GenerationRecordUpsert) error {
	return s.upsertGenerationRecords(ctx, "ability_generation_records", "ability_id", abilityID, rows)
}
