package store

import (
	"context"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ── Single-Table Writes: Pokemon & Forms ──

// UpsertPokemon writes one species row keyed by National Dex id, preserving existing
// non-null metadata when incoming fields are nil.
func (s *Store) UpsertPokemon(ctx context.Context, row *PokemonModel) (int, error) {
	if row.ID <= 0 {
		return 0, fmt.Errorf("pokemon id must be positive (got %d)", row.ID)
	}
	cp := *row
	err := s.gdb.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "id"}},
			DoUpdates: clause.Assignments(map[string]any{
				"name_zh":               gorm.Expr("EXCLUDED.name_zh"),
				"name_ja":               gorm.Expr("COALESCE(EXCLUDED.name_ja, pokemon.name_ja)"),
				"name_en":               gorm.Expr("COALESCE(EXCLUDED.name_en, pokemon.name_en)"),
				"category":              gorm.Expr("COALESCE(EXCLUDED.category, pokemon.category)"),
				"height_m":              gorm.Expr("COALESCE(EXCLUDED.height_m, pokemon.height_m)"),
				"weight_kg":             gorm.Expr("COALESCE(EXCLUDED.weight_kg, pokemon.weight_kg)"),
				"introduced_generation": gorm.Expr("COALESCE(EXCLUDED.introduced_generation, pokemon.introduced_generation)"),
				"source_url":            gorm.Expr("COALESCE(EXCLUDED.source_url, pokemon.source_url)"),
				"source_title":          gorm.Expr("COALESCE(EXCLUDED.source_title, pokemon.source_title)"),
				"source_fetched_at":     gorm.Expr("COALESCE(EXCLUDED.source_fetched_at, pokemon.source_fetched_at)"),
			}),
		}).
		Create(&cp).Error
	if err != nil {
		return 0, err
	}
	return cp.ID, nil
}

// UpsertPokemonForm updates an existing form by id (when row.ID > 0) or upserts by
// (pokemon_id, form_type). Existing non-empty name_en and required_item_id are always preserved.
func (s *Store) UpsertPokemonForm(ctx context.Context, row *PokemonFormModel) (int, error) {
	db := s.gdb.WithContext(ctx)
	if row.ID > 0 {
		nameEnVal := ""
		if row.NameEn != nil {
			nameEnVal = *row.NameEn
		}
		updates := map[string]any{
			"form_type":       row.FormType,
			"form_category":   row.FormCategory,
			"name_zh":         row.NameZh,
			"display_name_zh": row.DisplayNameZh,
			"name_en":         gorm.Expr("COALESCE(NULLIF(?, ''), name_en)", nameEnVal),
			"is_default":      row.IsDefault,
			"sort_order":      row.SortOrder,
		}
		if row.Category != nil {
			updates["category"] = row.Category
		}
		if row.HeightM != nil {
			updates["height_m"] = row.HeightM
		}
		if row.WeightKg != nil {
			updates["weight_kg"] = row.WeightKg
		}
		if row.IntroducedGeneration != nil {
			updates["introduced_generation"] = row.IntroducedGeneration
		}
		err := db.Model(&PokemonFormModel{}).
			Where("id = ?", row.ID).
			Updates(updates).Error
		if err != nil {
			return 0, err
		}
		return row.ID, nil
	}

	cp := *row
	cp.ID = 0
	err := db.Clauses(
		clause.OnConflict{
			Columns: []clause.Column{{Name: "pokemon_id"}, {Name: "form_type"}},
			DoUpdates: clause.Assignments(map[string]any{
				"form_category":         gorm.Expr("EXCLUDED.form_category"),
				"name_zh":               gorm.Expr("EXCLUDED.name_zh"),
				"display_name_zh":       gorm.Expr("EXCLUDED.display_name_zh"),
				"name_en":               gorm.Expr("COALESCE(NULLIF(EXCLUDED.name_en, ''), pokemon_forms.name_en)"),
				"is_default":            gorm.Expr("EXCLUDED.is_default"),
				"sort_order":            gorm.Expr("EXCLUDED.sort_order"),
				"category":              gorm.Expr("COALESCE(EXCLUDED.category, pokemon_forms.category)"),
				"height_m":              gorm.Expr("COALESCE(EXCLUDED.height_m, pokemon_forms.height_m)"),
				"weight_kg":             gorm.Expr("COALESCE(EXCLUDED.weight_kg, pokemon_forms.weight_kg)"),
				"introduced_generation": gorm.Expr("COALESCE(EXCLUDED.introduced_generation, pokemon_forms.introduced_generation)"),
			}),
		},
		clause.Returning{Columns: []clause.Column{{Name: "id"}}},
	).Create(&cp).Error
	if err != nil {
		return 0, err
	}
	row.ID = cp.ID
	return cp.ID, nil
}

// UpdatePokemonFormRequiredItem binds required_item_id on a single pokemon_forms row.
func (s *Store) UpdatePokemonFormRequiredItem(ctx context.Context, formID, itemID int) error {
	if formID <= 0 || itemID <= 0 {
		return fmt.Errorf("formID and itemID must be positive")
	}
	return s.gdb.WithContext(ctx).
		Model(&PokemonFormModel{}).
		Where("id = ?", formID).
		Update("required_item_id", itemID).Error
}

// ListAllPokemonFormsWithMeta returns every pokemon_forms row with category/sort/required_item_id
// for form-item binding and form-change chain derivation.
func (s *Store) ListAllPokemonFormsWithMeta(ctx context.Context) ([]PokemonFormModel, error) {
	var rows []PokemonFormModel
	err := s.gdb.WithContext(ctx).
		Select("id", "pokemon_id", "form_type", "form_category", "name_zh", "display_name_zh", "name_en", "is_default", "sort_order", "required_item_id").
		Order("pokemon_id ASC, sort_order ASC, id ASC").
		Find(&rows).Error
	return rows, err
}

// UpsertPokemonFormStats batch-upserts form base stat snapshots keyed by (form_id, generation, game_version_code).
func (s *Store) UpsertPokemonFormStats(ctx context.Context, rows []PokemonFormStatModel) error {
	if len(rows) == 0 {
		return nil
	}
	type statKey struct {
		formID int
		gen    int
		gv     string
	}
	dedupIdx := make(map[statKey]int, len(rows))
	deduped := make([]PokemonFormStatModel, 0, len(rows))
	for _, r := range rows {
		r.ID = 0
		k := statKey{formID: r.FormID, gen: r.Generation, gv: r.GameVersionCode}
		if idx, exists := dedupIdx[k]; exists {
			deduped[idx] = r
		} else {
			dedupIdx[k] = len(deduped)
			deduped = append(deduped, r)
		}
	}
	for _, batch := range chunkSlice(deduped, inChunkSize) {
		if err := s.gdb.WithContext(ctx).
			Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "form_id"}, {Name: "generation"}, {Name: "game_version_code"}},
				DoUpdates: clause.Assignments(map[string]any{
					"hp":  gorm.Expr("EXCLUDED.hp"),
					"atk": gorm.Expr("EXCLUDED.atk"),
					"def": gorm.Expr("EXCLUDED.def"),
					"spa": gorm.Expr("EXCLUDED.spa"),
					"spd": gorm.Expr("EXCLUDED.spd"),
					"spe": gorm.Expr("EXCLUDED.spe"),
				}),
			}).
			Create(&batch).Error; err != nil {
			return err
		}
	}
	return nil
}

// UpsertPokemonFormTypes upserts type slots for a single (formID, generation, gameVersionCode)
// snapshot and prunes stale higher slots (e.g. dual-type -> mono-type) within that slice only.
func (s *Store) UpsertPokemonFormTypes(ctx context.Context, formID, generation int, gameVersionCode string, rows []PokemonFormTypeModel) error {
	if formID <= 0 || len(rows) == 0 {
		return nil
	}
	maxSlot := 0
	prepared := make([]PokemonFormTypeModel, 0, len(rows))
	for _, r := range rows {
		r.ID = 0
		r.FormID = formID
		r.Generation = generation
		r.GameVersionCode = gameVersionCode
		if r.Slot > maxSlot {
			maxSlot = r.Slot
		}
		prepared = append(prepared, r)
	}
	db := s.gdb.WithContext(ctx)
	if err := db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "form_id"}, {Name: "generation"}, {Name: "game_version_code"}, {Name: "slot"}},
		DoUpdates: clause.Assignments(map[string]any{
			"type_name": gorm.Expr("EXCLUDED.type_name"),
		}),
	}).Create(&prepared).Error; err != nil {
		return err
	}
	if maxSlot > 0 {
		return db.Where(
			"form_id = ? AND generation = ? AND game_version_code = ? AND slot > ?",
			formID, generation, gameVersionCode, maxSlot,
		).Delete(&PokemonFormTypeModel{}).Error
	}
	return nil
}

// ReplacePokemonFormMainlineTypes replaces mainline (game_version_code = '' AND generation < 99)
// type rows for formID while preserving Champions (gen=99) and version-specific override rows.
func (s *Store) ReplacePokemonFormMainlineTypes(ctx context.Context, formID int, rows []PokemonFormTypeModel) error {
	if formID <= 0 || len(rows) == 0 {
		return nil
	}
	db := s.gdb.WithContext(ctx)
	if err := db.Where("form_id = ? AND game_version_code = '' AND generation < 99", formID).
		Delete(&PokemonFormTypeModel{}).Error; err != nil {
		return err
	}
	type typeKey struct {
		gen  int
		gv   string
		slot int
	}
	dedupIdx := make(map[typeKey]int, len(rows))
	deduped := make([]PokemonFormTypeModel, 0, len(rows))
	for _, r := range rows {
		r.ID = 0
		r.FormID = formID
		k := typeKey{gen: r.Generation, gv: r.GameVersionCode, slot: r.Slot}
		if idx, exists := dedupIdx[k]; exists {
			deduped[idx] = r
		} else {
			dedupIdx[k] = len(deduped)
			deduped = append(deduped, r)
		}
	}
	for _, batch := range chunkSlice(deduped, inChunkSize) {
		if err := db.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "form_id"}, {Name: "generation"}, {Name: "game_version_code"}, {Name: "slot"}},
			DoUpdates: clause.Assignments(map[string]any{
				"type_name": gorm.Expr("EXCLUDED.type_name"),
			}),
		}).Create(&batch).Error; err != nil {
			return err
		}
	}
	return nil
}

// ReplacePokemonFormMainlineAbilities replaces mainline (game_version_code = '' AND generation < 99)
// ability rows for formID while preserving Champions (gen=99) and version-specific override rows.
func (s *Store) ReplacePokemonFormMainlineAbilities(ctx context.Context, formID int, rows []PokemonFormAbilityModel) error {
	if formID <= 0 || len(rows) == 0 {
		return nil
	}
	db := s.gdb.WithContext(ctx)
	if err := db.Where("form_id = ? AND game_version_code = '' AND generation < 99", formID).
		Delete(&PokemonFormAbilityModel{}).Error; err != nil {
		return err
	}
	return s.upsertFormAbilityBatch(db, formID, rows)
}

// ReplacePokemonFormScopedAbilities replaces ability rows strictly within one
// (formID, generation, gameVersionCode) slice (e.g. Champions gen=99 ability overrides).
func (s *Store) ReplacePokemonFormScopedAbilities(ctx context.Context, formID, generation int, gameVersionCode string, rows []PokemonFormAbilityModel) error {
	if formID <= 0 || len(rows) == 0 {
		return nil
	}
	db := s.gdb.WithContext(ctx)
	if err := db.Where("form_id = ? AND generation = ? AND game_version_code = ?", formID, generation, gameVersionCode).
		Delete(&PokemonFormAbilityModel{}).Error; err != nil {
		return err
	}
	prepared := make([]PokemonFormAbilityModel, len(rows))
	for i, r := range rows {
		r.Generation = generation
		r.GameVersionCode = gameVersionCode
		prepared[i] = r
	}
	return s.upsertFormAbilityBatch(db, formID, prepared)
}

func (s *Store) upsertFormAbilityBatch(db *gorm.DB, formID int, rows []PokemonFormAbilityModel) error {
	type abKey struct {
		gen  int
		gv   string
		slot int
	}
	dedupIdx := make(map[abKey]int, len(rows))
	deduped := make([]PokemonFormAbilityModel, 0, len(rows))
	for _, r := range rows {
		r.ID = 0
		r.FormID = formID
		k := abKey{gen: r.Generation, gv: r.GameVersionCode, slot: r.Slot}
		if idx, exists := dedupIdx[k]; exists {
			deduped[idx] = r
		} else {
			dedupIdx[k] = len(deduped)
			deduped = append(deduped, r)
		}
	}
	for _, batch := range chunkSlice(deduped, inChunkSize) {
		if err := db.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "form_id"}, {Name: "generation"}, {Name: "game_version_code"}, {Name: "slot"}},
			DoUpdates: clause.Assignments(map[string]any{
				"ability_id":      gorm.Expr("EXCLUDED.ability_id"),
				"ability_name_zh": gorm.Expr("EXCLUDED.ability_name_zh"),
				"is_hidden":       gorm.Expr("EXCLUDED.is_hidden"),
			}),
		}).Create(&batch).Error; err != nil {
			return err
		}
	}
	return nil
}

// UpsertPokemonFormImages batch-upserts form image URLs keyed by (form_id, image_kind).
func (s *Store) UpsertPokemonFormImages(ctx context.Context, rows []PokemonFormImageModel) error {
	if len(rows) == 0 {
		return nil
	}
	type imgKey struct {
		formID int
		kind   string
	}
	dedupIdx := make(map[imgKey]int, len(rows))
	deduped := make([]PokemonFormImageModel, 0, len(rows))
	for _, r := range rows {
		if r.FormID <= 0 || r.ImageKind == "" || r.URL == "" {
			continue
		}
		r.ID = 0
		k := imgKey{formID: r.FormID, kind: r.ImageKind}
		if idx, exists := dedupIdx[k]; exists {
			deduped[idx] = r
		} else {
			dedupIdx[k] = len(deduped)
			deduped = append(deduped, r)
		}
	}
	for _, batch := range chunkSlice(deduped, inChunkSize) {
		if err := s.gdb.WithContext(ctx).
			Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "form_id"}, {Name: "image_kind"}},
				DoUpdates: clause.Assignments(map[string]any{
					"url": gorm.Expr("EXCLUDED.url"),
					"alt": gorm.Expr("EXCLUDED.alt"),
				}),
			}).
			Create(&batch).Error; err != nil {
			return err
		}
	}
	return nil
}
