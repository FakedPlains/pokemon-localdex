package crawler

import (
	"database/sql"
	"fmt"
)

// EnsureMove returns the existing move ID by Chinese name (matching both halfwidth and fullwidth alnum)
// or inserts a stub row in the reserved StubMoveIDBase (>= 900001) range.
func EnsureMove(tx *sql.Tx, name string) (int64, error) {
	if name == "" {
		return 0, fmt.Errorf("move name is required")
	}
	fw := ToFullwidthAlnum(name)
	var id int64
	if err := tx.QueryRow("SELECT id FROM moves WHERE name_zh IN (?, ?) ORDER BY id LIMIT 1", name, fw).Scan(&id); err == nil {
		return id, nil
	}
	var maxStub sql.NullInt64
	if err := tx.QueryRow("SELECT MAX(id) FROM moves WHERE id >= ?", StubMoveIDBase).Scan(&maxStub); err != nil {
		return 0, err
	}
	nextID := int64(StubMoveIDBase)
	if maxStub.Valid && maxStub.Int64 >= nextID {
		nextID = maxStub.Int64 + 1
	}
	if _, err := tx.Exec("INSERT INTO moves (id, name_zh) VALUES (?, ?)", nextID, name); err != nil {
		return 0, err
	}
	return nextID, nil
}

// UpsertMoveDetail upserts a move using its canonical move ID (official number 1..920+,
// or reserved >= 10001 range for unnumbered moves such as G-Max moves) and replaces its generation records.
func UpsertMoveDetail(db *sql.DB, p MovePayload) (int64, error) {
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	srcURL, srcTitle, srcFetched := sourceFields(p.Source)
	typeName := nullableStr(NormalizeTypeName(p.Type))

	var moveID int64
	if p.Number != nil && *p.Number > 0 {
		moveID = int64(*p.Number)
	} else {
		if err := tx.QueryRow("SELECT id FROM moves WHERE name_zh = ? ORDER BY id LIMIT 1", p.NameZh).Scan(&moveID); err != nil {
			var maxHigh sql.NullInt64
			if err := tx.QueryRow("SELECT MAX(id) FROM moves WHERE id >= ? AND id < ?", UnnumberedMoveIDBase, StubMoveIDBase).Scan(&maxHigh); err != nil {
				return 0, err
			}
			moveID = int64(UnnumberedMoveIDBase)
			if maxHigh.Valid && maxHigh.Int64 >= moveID {
				moveID = maxHigh.Int64 + 1
			}
		}
	}

	_, err = tx.Exec(`
		INSERT INTO moves
		  (id, name_zh, name_ja, name_en, type_name, category, power, accuracy, pp,
		   description, effect_detail, introduced_generation,
		   source_url, source_title, source_fetched_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
		  name_zh = excluded.name_zh,
		  name_ja = COALESCE(excluded.name_ja, moves.name_ja),
		  name_en = COALESCE(excluded.name_en, moves.name_en),
		  type_name = COALESCE(excluded.type_name, moves.type_name),
		  category = COALESCE(excluded.category, moves.category),
		  power = COALESCE(excluded.power, moves.power),
		  accuracy = COALESCE(excluded.accuracy, moves.accuracy),
		  pp = COALESCE(excluded.pp, moves.pp),
		  description = COALESCE(excluded.description, moves.description),
		  effect_detail = COALESCE(excluded.effect_detail, moves.effect_detail),
		  introduced_generation = COALESCE(excluded.introduced_generation, moves.introduced_generation),
		  source_url = COALESCE(excluded.source_url, moves.source_url),
		  source_title = COALESCE(excluded.source_title, moves.source_title),
		  source_fetched_at = COALESCE(excluded.source_fetched_at, moves.source_fetched_at)
	`, moveID, p.NameZh, nullableStr(p.NameJa), nullableStr(p.NameEn),
		typeName, nullableStr(p.Category), p.Power, p.Accuracy, p.PP,
		nullableStr(p.Description), nullableStr(p.EffectDetail), p.IntroducedGeneration,
		srcURL, srcTitle, srcFetched)
	if err != nil {
		return 0, err
	}

	for _, rec := range p.Generations {
		verEx := 0
		if rec.VersionExclusive {
			verEx = 1
		}
		_, err := tx.Exec(`
			INSERT INTO move_generation_records
			  (move_id, generation, game_version_code, description, notes, version_exclusive)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(move_id, generation, game_version_code) DO UPDATE SET
			  description = excluded.description,
			  notes = excluded.notes,
			  version_exclusive = excluded.version_exclusive
		`, moveID, rec.Generation, rec.GameVersionCode, rec.Description, nullableStr(rec.Notes), verEx)
		if err != nil {
			return 0, err
		}
	}

	return moveID, tx.Commit()
}

// UpsertAbilityDetail upserts an ability using its canonical official ability index as primary key `id`
// (or reserved >= 10001 range if unnumbered) and upserts its generation records.
func UpsertAbilityDetail(db *sql.DB, p AbilityPayload) (int64, error) {
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	srcURL, srcTitle, srcFetched := sourceFields(p.Source)

	var abilityID int64
	if p.Number != nil && *p.Number > 0 {
		abilityID = int64(*p.Number)
	} else {
		if err := tx.QueryRow("SELECT id FROM abilities WHERE name_zh = ? ORDER BY id LIMIT 1", p.NameZh).Scan(&abilityID); err != nil {
			var maxHigh sql.NullInt64
			if err := tx.QueryRow("SELECT MAX(id) FROM abilities WHERE id >= ?", UnnumberedAbilityIDBase).Scan(&maxHigh); err != nil {
				return 0, err
			}
			abilityID = int64(UnnumberedAbilityIDBase)
			if maxHigh.Valid && maxHigh.Int64 >= abilityID {
				abilityID = maxHigh.Int64 + 1
			}
		}
	}

	_, err = tx.Exec(`
		INSERT INTO abilities
		  (id, name_zh, name_ja, name_en, description, effect_detail,
		   introduced_generation, source_url, source_title, source_fetched_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
		  name_zh = excluded.name_zh,
		  name_ja = COALESCE(excluded.name_ja, abilities.name_ja),
		  name_en = COALESCE(excluded.name_en, abilities.name_en),
		  description = COALESCE(excluded.description, abilities.description),
		  effect_detail = COALESCE(excluded.effect_detail, abilities.effect_detail),
		  introduced_generation = COALESCE(excluded.introduced_generation, abilities.introduced_generation),
		  source_url = COALESCE(excluded.source_url, abilities.source_url),
		  source_title = COALESCE(excluded.source_title, abilities.source_title),
		  source_fetched_at = COALESCE(excluded.source_fetched_at, abilities.source_fetched_at)
	`, abilityID, p.NameZh, nullableStr(p.NameJa), nullableStr(p.NameEn),
		nullableStr(p.Description), nullableStr(p.EffectDetail), p.IntroducedGeneration,
		srcURL, srcTitle, srcFetched)
	if err != nil {
		return 0, err
	}

	for _, rec := range p.Generations {
		verEx := 0
		if rec.VersionExclusive {
			verEx = 1
		}
		_, err := tx.Exec(`
			INSERT INTO ability_generation_records
			  (ability_id, generation, game_version_code, description, notes, version_exclusive)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(ability_id, generation) DO UPDATE SET
			  game_version_code = excluded.game_version_code,
			  description = excluded.description,
			  notes = excluded.notes,
			  version_exclusive = excluded.version_exclusive
		`, abilityID, rec.Generation, nullableStr(rec.GameVersionCode), rec.Description, nullableStr(rec.Notes), verEx)
		if err != nil {
			return 0, err
		}
	}

	return abilityID, tx.Commit()
}

// UpsertItemDetail upserts an item and its generation records.
func UpsertItemDetail(db *sql.DB, p ItemPayload) (int64, error) {
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	srcURL, srcTitle, srcFetched := sourceFields(p.Source)

	var itemID int64
	if err := tx.QueryRow("SELECT id FROM items WHERE name_zh = ?", p.NameZh).Scan(&itemID); err == nil {
		_, err = tx.Exec(`
			UPDATE items
			SET name_zh = ?,
			    name_ja = COALESCE(?, name_ja),
			    name_en = COALESCE(?, name_en),
			    category = COALESCE(?, category),
			    effect_summary = COALESCE(?, effect_summary),
			    effect_detail = COALESCE(?, effect_detail),
			    introduced_generation = COALESCE(?, introduced_generation),
			    image_url = COALESCE(?, image_url),
			    source_url = COALESCE(?, source_url),
			    source_title = COALESCE(?, source_title),
			    source_fetched_at = COALESCE(?, source_fetched_at)
			WHERE id = ?
		`, p.NameZh, nullableStr(p.NameJa), nullableStr(p.NameEn),
			nullableStr(p.Category), nullableStr(p.EffectSummary), nullableStr(p.EffectDetail),
			p.IntroducedGeneration, nullableStr(p.ImageURL), srcURL, srcTitle, srcFetched, itemID)
		if err != nil {
			return 0, err
		}
	} else {
		if err := tx.QueryRow(`
			INSERT INTO items
			  (name_zh, name_ja, name_en, category, effect_summary,
			   effect_detail, introduced_generation, image_url,
			   source_url, source_title, source_fetched_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			RETURNING id
		`, p.NameZh, nullableStr(p.NameJa), nullableStr(p.NameEn),
			nullableStr(p.Category), nullableStr(p.EffectSummary), nullableStr(p.EffectDetail),
			p.IntroducedGeneration, nullableStr(p.ImageURL), srcURL, srcTitle, srcFetched).Scan(&itemID); err != nil {
			return 0, err
		}
	}

	for _, rec := range p.Generations {
		verEx := 0
		if rec.VersionExclusive {
			verEx = 1
		}
		_, err := tx.Exec(`
			INSERT INTO item_generation_records
			  (item_id, generation, game_version_code, description, notes, version_exclusive)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(item_id, generation) DO UPDATE SET
			  game_version_code = excluded.game_version_code,
			  description = excluded.description,
			  notes = excluded.notes,
			  version_exclusive = excluded.version_exclusive
		`, itemID, rec.Generation, nullableStr(rec.GameVersionCode), rec.Description, nullableStr(rec.Notes), verEx)
		if err != nil {
			return 0, err
		}
	}

	return itemID, tx.Commit()
}

// UpsertFieldEffectDetail upserts a field effect and its generation records.
func UpsertFieldEffectDetail(db *sql.DB, p FieldEffectPayload) (int64, error) {
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	srcURL, srcTitle, srcFetched := sourceFields(p.Source)

	var feID int64
	if err := tx.QueryRow("SELECT id FROM field_effects WHERE kind = ? AND key = ?", p.Kind, p.Key).Scan(&feID); err == nil {
		_, err = tx.Exec(`
			UPDATE field_effects
			SET name_zh = ?,
			    name_en = COALESCE(?, name_en),
			    name_ja = COALESCE(?, name_ja),
			    description = COALESCE(?, description),
			    introduced_generation = COALESCE(?, introduced_generation),
			    max_turns = COALESCE(?, max_turns),
			    max_layers = COALESCE(?, max_layers),
			    source_url = COALESCE(?, source_url),
			    source_title = COALESCE(?, source_title),
			    source_fetched_at = COALESCE(?, source_fetched_at)
			WHERE id = ?
		`, p.NameZh, nullableStr(p.NameEn), nullableStr(p.NameJa),
			nullableStr(p.Description), p.IntroducedGeneration, p.MaxTurns, p.MaxLayers,
			srcURL, srcTitle, srcFetched, feID)
		if err != nil {
			return 0, err
		}
	} else {
		if err := tx.QueryRow(`
			INSERT INTO field_effects
			  (kind, key, name_zh, name_en, name_ja, description,
			   introduced_generation, max_turns, max_layers,
			   source_url, source_title, source_fetched_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			RETURNING id
		`, p.Kind, p.Key, p.NameZh, nullableStr(p.NameEn), nullableStr(p.NameJa),
			nullableStr(p.Description), p.IntroducedGeneration, p.MaxTurns, p.MaxLayers,
			srcURL, srcTitle, srcFetched).Scan(&feID); err != nil {
			return 0, err
		}
	}

	for _, rec := range p.Generations {
		verEx := 0
		if rec.VersionExclusive {
			verEx = 1
		}
		var existingRecID int64
		err := tx.QueryRow(`
			SELECT id FROM field_effect_generation_records
			WHERE field_effect_id = ? AND generation = ? AND COALESCE(game_version_code, '') = COALESCE(?, '')
			LIMIT 1
		`, feID, rec.Generation, nullableStr(rec.GameVersionCode)).Scan(&existingRecID)
		if err == nil {
			_, err = tx.Exec(`
				UPDATE field_effect_generation_records
				SET description = ?, notes = ?, version_exclusive = ?
				WHERE id = ?
			`, rec.Description, nullableStr(rec.Notes), verEx, existingRecID)
		} else {
			_, err = tx.Exec(`
				INSERT INTO field_effect_generation_records
				  (field_effect_id, generation, game_version_code, description, notes, version_exclusive)
				VALUES (?, ?, ?, ?, ?, ?)
			`, feID, rec.Generation, nullableStr(rec.GameVersionCode), rec.Description, nullableStr(rec.Notes), verEx)
		}
		if err != nil {
			return 0, err
		}
	}

	return feID, tx.Commit()
}
