package crawler

import (
	"database/sql"
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// PokemonRow is a lightweight selector row from the pokemon table.
type PokemonRow struct {
	ID        int64
	DexNumber int
	NameZh    string
	SourceURL string
}

// PokemonSourceURL returns the wiki URL for a PokemonRow.
func (r PokemonRow) PokemonSourceURL() string {
	if r.SourceURL != "" {
		return r.SourceURL
	}
	return BaseWikiURL + "/wiki/" + url.PathEscape(r.NameZh)
}

// SelectPokemon queries pokemon rows filtered by dex range, names, and limit.
func SelectPokemon(db *sql.DB, startDex, endDex, limit *int, names []string) ([]PokemonRow, error) {
	var clauses []string
	var args []any

	if startDex != nil {
		clauses = append(clauses, "id >= ?")
		args = append(args, *startDex)
	}
	if endDex != nil {
		clauses = append(clauses, "id <= ?")
		args = append(args, *endDex)
	}
	if len(names) > 0 {
		ph := make([]string, len(names))
		for i, n := range names {
			ph[i] = "?"
			args = append(args, n)
		}
		clauses = append(clauses, "name_zh IN ("+strings.Join(ph, ",")+")")
	}

	q := "SELECT id, name_zh, COALESCE(source_url, '') FROM pokemon"
	if len(clauses) > 0 {
		q += " WHERE " + strings.Join(clauses, " AND ")
	}
	q += " ORDER BY id ASC"
	if limit != nil {
		q += " LIMIT ?"
		args = append(args, *limit)
	}

	rows, err := db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []PokemonRow
	for rows.Next() {
		var r PokemonRow
		if err := rows.Scan(&r.ID, &r.NameZh, &r.SourceURL); err != nil {
			return nil, err
		}
		r.DexNumber = int(r.ID)
		result = append(result, r)
	}
	return result, rows.Err()
}

// UpsertPokemonDetail writes a Pokemon and its forms/stats/types/abilities/images,
// preserving existing non-empty form name_en values.
func UpsertPokemonDetail(db *sql.DB, p PokemonPayload) (int64, error) {
	if p.DexNumber <= 0 {
		return 0, fmt.Errorf("pokemon dex number must be positive (got %d for %q)", p.DexNumber, p.NameZh)
	}
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var introGen *int
	if len(p.Generations) > 0 {
		minG := p.Generations[0]
		for _, g := range p.Generations[1:] {
			if g < minG {
				minG = g
			}
		}
		if minG > 0 {
			introGen = &minG
		}
	}
	srcURL, srcTitle, srcFetched := sourceFields(p.Source)

	pokemonID := int64(p.DexNumber)
	_, err = tx.Exec(`
		INSERT INTO pokemon
		  (id, name_zh, name_ja, name_en, category, height_m, weight_kg,
		   introduced_generation, source_url, source_title, source_fetched_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
		  name_zh = excluded.name_zh,
		  name_ja = COALESCE(excluded.name_ja, pokemon.name_ja),
		  name_en = COALESCE(excluded.name_en, pokemon.name_en),
		  category = COALESCE(excluded.category, pokemon.category),
		  height_m = COALESCE(excluded.height_m, pokemon.height_m),
		  weight_kg = COALESCE(excluded.weight_kg, pokemon.weight_kg),
		  introduced_generation = COALESCE(excluded.introduced_generation, pokemon.introduced_generation),
		  source_url = COALESCE(excluded.source_url, pokemon.source_url),
		  source_title = COALESCE(excluded.source_title, pokemon.source_title),
		  source_fetched_at = COALESCE(excluded.source_fetched_at, pokemon.source_fetched_at)
	`, pokemonID, p.NameZh, nullableStr(p.NameJa), nullableStr(p.NameEn),
		nullableStr(p.Category), p.HeightM, p.WeightKg, introGen,
		srcURL, srcTitle, srcFetched)
	if err != nil {
		return 0, err
	}

	if err := upsertPokemonFormsTx(tx, pokemonID, p); err != nil {
		return 0, err
	}

	return pokemonID, tx.Commit()
}

func upsertPokemonFormsTx(tx *sql.Tx, pokemonID int64, p PokemonPayload) error {
	// Load existing forms for non-destructive upsert (preserving id, name_en, and required_item_id)
	type existingFormRow struct {
		id        int64
		formType  string
		nameZh    string
		displayZh string
		nameEn    string
		isDefault bool
	}
	var existingForms []existingFormRow
	existingByType := make(map[string]existingFormRow)
	existingByLabel := make(map[string]existingFormRow)
	var existingDefault *existingFormRow
	existingNameEn := make(map[string]string)

	if rows, err := tx.Query(`
		SELECT id, form_type, name_zh, COALESCE(display_name_zh, ''), COALESCE(name_en, ''), is_default
		FROM pokemon_forms
		WHERE pokemon_id = ?
	`, pokemonID); err == nil {
		for rows.Next() {
			var r existingFormRow
			var isDef int
			if err := rows.Scan(&r.id, &r.formType, &r.nameZh, &r.displayZh, &r.nameEn, &isDef); err == nil {
				r.isDefault = isDef == 1
				existingForms = append(existingForms, r)
				if r.formType != "" {
					existingByType[r.formType] = r
				}
				if r.displayZh != "" {
					existingByLabel[r.displayZh] = r
				}
				if r.nameZh != "" {
					if _, exists := existingByLabel[r.nameZh]; !exists {
						existingByLabel[r.nameZh] = r
					}
				}
				if r.isDefault {
					cp := r
					existingDefault = &cp
				}
				if r.nameEn != "" {
					if r.formType != "" {
						existingNameEn[r.formType] = r.nameEn
					}
					if r.displayZh != "" {
						existingNameEn[r.displayZh] = r.nameEn
					}
				}
			}
		}
		rows.Close()
	}

	forms := p.Forms
	if len(forms) == 0 {
		forms = []FormPayload{
			{
				NameZh:        p.NameZh,
				NameEn:        p.NameEn,
				FormType:      "default",
				FormCategory:  "default",
				IsDefault:     true,
				SortOrder:     0,
				PrimaryType:   p.PrimaryType,
				SecondaryType: p.SecondaryType,
				Abilities:     p.Abilities,
				HiddenAbility: p.HiddenAbility,
				BaseStats:     p.BaseStats,
				Images:        p.Images,
			},
		}
	}

	usedFormTypes := make(map[string]bool)
	matchedExistingIDs := make(map[int64]bool)
	for _, form := range forms {
		displayZh := form.NameZh
		existingEn := form.NameEn
		if existingEn == "" {
			existingEn = existingNameEn[displayZh]
		}
		if existingEn == "" {
			existingEn = existingNameEn[form.FormType]
		}

		label := displayZh
		if label == "" {
			label = form.FormType
		}
		formNameEn := ResolveFormNameEn(p.NameEn, label, form.IsDefault, existingEn, form.FormType, form.FormCategory)
		formType := DeriveFormType(p.NameEn, formNameEn, label, form.IsDefault)
		if usedFormTypes[formType] {
			suffix := 2
			for usedFormTypes[fmt.Sprintf("%s-%d", formType, suffix)] {
				suffix++
			}
			formType = fmt.Sprintf("%s-%d", formType, suffix)
		}
		usedFormTypes[formType] = true

		hint := form.FormCategory
		if hint == "" {
			hint = form.FormType
		}
		formCategory := DeriveFormCategory(formType, hint)
		canonicalZh := CanonicalFormNameZh(p.NameZh, displayZh, formType, formCategory, form.IsDefault)
		isDefInt := 0
		if form.IsDefault {
			isDefInt = 1
		}

		// Non-destructive upsert: match existing row to preserve pokemon_forms.id, name_en, and required_item_id
		var matchedID int64
		if form.IsDefault && existingDefault != nil && !matchedExistingIDs[existingDefault.id] {
			matchedID = existingDefault.id
		} else if ex, ok := existingByType[formType]; ok && !matchedExistingIDs[ex.id] {
			matchedID = ex.id
		} else if ex, ok := existingByLabel[displayZh]; ok && !matchedExistingIDs[ex.id] {
			matchedID = ex.id
		} else if ex, ok := existingByLabel[canonicalZh]; ok && !matchedExistingIDs[ex.id] {
			matchedID = ex.id
		} else if !form.IsDefault {
			compact := NormalizeFormMatch(displayZh, p.NameZh)
			if compact != "" {
				for _, ex := range existingForms {
					if ex.isDefault || matchedExistingIDs[ex.id] {
						continue
					}
					if NormalizeFormMatch(ex.displayZh, p.NameZh) == compact || NormalizeFormMatch(ex.nameZh, p.NameZh) == compact {
						matchedID = ex.id
						break
					}
				}
			}
		}

		var formID int64
		if matchedID > 0 {
			matchedExistingIDs[matchedID] = true
			if _, err := tx.Exec(`
				UPDATE pokemon_forms
				SET form_type = ?,
				    form_category = ?,
				    name_zh = ?,
				    display_name_zh = ?,
				    name_en = COALESCE(NULLIF(?, ''), name_en),
				    is_default = ?,
				    sort_order = ?
				WHERE id = ?
			`, formType, formCategory, canonicalZh, nullableStr(displayZh), formNameEn, isDefInt, form.SortOrder, matchedID); err != nil {
				return err
			}
			formID = matchedID
		} else {
			if err := tx.QueryRow(`
				INSERT INTO pokemon_forms
				  (pokemon_id, form_type, form_category, name_zh, display_name_zh, name_en, is_default, sort_order)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)
				RETURNING id
			`, pokemonID, formType, formCategory, canonicalZh, nullableStr(displayZh), nullableStr(formNameEn), isDefInt, form.SortOrder).Scan(&formID); err != nil {
				return err
			}
		}

		// Upsert child stats in-place for this form_id without wiping existing historical rows
		if len(form.StatVariants) > 0 {
			for _, v := range form.StatVariants {
				if err := upsertFormStatRowTx(tx, formID, v.GenerationStart, v.GenerationEnd, v.HP, v.Atk, v.Def, v.SpA, v.SpD, v.Spe); err != nil {
					return err
				}
			}
		} else if form.BaseStats != nil {
			s := form.BaseStats
			if err := upsertFormStatRowTx(tx, formID, nil, nil, s.HP, s.Atk, s.Def, s.SpA, s.SpD, s.Spe); err != nil {
				return err
			}
		}

		// Types (upsert current slots in-place; preserve historical generation_start IS NOT NULL variants)
		if NormalizeTypeName(form.PrimaryType) != "" || NormalizeTypeName(form.SecondaryType) != "" {
			slotCount := 0
			for slotIdx, rawType := range []string{form.PrimaryType, form.SecondaryType} {
				normType := NormalizeTypeName(rawType)
				if normType == "" {
					continue
				}
				slot := slotIdx + 1
				slotCount = slot
				var existingTypeID int64
				err := tx.QueryRow(`
					SELECT id FROM pokemon_form_types
					WHERE form_id = ? AND slot = ? AND generation_start IS NULL
					LIMIT 1
				`, formID, slot).Scan(&existingTypeID)
				if err == nil {
					_, err = tx.Exec(`
						UPDATE pokemon_form_types
						SET type_name = ?, generation_end = NULL
						WHERE id = ?
					`, normType, existingTypeID)
				} else {
					_, err = tx.Exec(`
						INSERT INTO pokemon_form_types
						  (form_id, type_name, slot, generation_start, generation_end)
						VALUES (?, ?, ?, NULL, NULL)
					`, formID, normType, slot)
				}
				if err != nil {
					return err
				}
			}
			if slotCount == 1 {
				if _, err := tx.Exec("DELETE FROM pokemon_form_types WHERE form_id = ? AND generation_start IS NULL AND slot > 1", formID); err != nil {
					return err
				}
			}
		}

		// Abilities (only replace when parsed abilities are non-empty)
		if len(form.Abilities) > 0 || form.HiddenAbility != "" {
			var changes []AbilityChange
			if form.IsDefault {
				changes = p.AbilityChanges
			}
			if _, err := replaceFormAbilitiesTx(tx, formID, form.Abilities, form.HiddenAbility, changes); err != nil {
				return err
			}
		}

		// Images (upsert per image_kind, preserving other kinds if not re-parsed)
		for kind, img := range form.Images {
			if img.URL == "" {
				continue
			}
			_, err := tx.Exec(`
				INSERT INTO pokemon_form_images (form_id, image_kind, url, alt)
				VALUES (?, ?, ?, ?)
				ON CONFLICT(form_id, image_kind) DO UPDATE SET
				  url = excluded.url,
				  alt = excluded.alt
			`, formID, kind, img.URL, nullableStr(img.Alt))
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func upsertFormStatRowTx(tx *sql.Tx, formID int64, genStart, genEnd *int, hp, atk, def, spa, spd, spe int) error {
	var existingID int64
	var err error
	if genStart == nil {
		err = tx.QueryRow(`
			SELECT id FROM pokemon_form_stats
			WHERE form_id = ? AND generation_start IS NULL
			LIMIT 1
		`, formID).Scan(&existingID)
	} else {
		err = tx.QueryRow(`
			SELECT id FROM pokemon_form_stats
			WHERE form_id = ? AND generation_start = ?
			LIMIT 1
		`, formID, *genStart).Scan(&existingID)
	}
	if err == nil {
		_, err = tx.Exec(`
			UPDATE pokemon_form_stats
			SET generation_end = ?, hp = ?, atk = ?, def = ?, spa = ?, spd = ?, spe = ?
			WHERE id = ?
		`, genEnd, hp, atk, def, spa, spd, spe, existingID)
		return err
	}
	_, err = tx.Exec(`
		INSERT INTO pokemon_form_stats
		  (form_id, generation_start, generation_end, hp, atk, def, spa, spd, spe)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, formID, genStart, genEnd, hp, atk, def, spa, spd, spe)
	return err
}

func replaceFormAbilitiesTx(tx *sql.Tx, formID int64, abilities []string, hiddenAbility string, changes []AbilityChange) ([]string, error) {
	if _, err := tx.Exec("DELETE FROM pokemon_form_abilities WHERE form_id = ?", formID); err != nil {
		return nil, err
	}

	// Determine if current abilities have a generation_start due to historical ability changes
	var currentGenStart *int
	for _, ch := range changes {
		if ch.BeforeGeneration > 0 {
			g := ch.BeforeGeneration
			if currentGenStart == nil || g > *currentGenStart {
				currentGenStart = &g
			}
		}
	}

	var unknown []string
	slot := 1
	for _, abName := range abilities {
		abID := lookupAbilityID(tx, abName)
		if abID == nil {
			unknown = append(unknown, abName)
		}
		if _, err := tx.Exec(`
			INSERT INTO pokemon_form_abilities
			  (form_id, ability_id, ability_name_zh, slot, is_hidden, generation_start, generation_end)
			VALUES (?, ?, ?, ?, 0, ?, NULL)
		`, formID, abID, abName, slot, currentGenStart); err != nil {
			return nil, err
		}
		slot++
	}
	if hiddenAbility != "" {
		abID := lookupAbilityID(tx, hiddenAbility)
		if abID == nil {
			unknown = append(unknown, hiddenAbility)
		}
		if _, err := tx.Exec(`
			INSERT INTO pokemon_form_abilities
			  (form_id, ability_id, ability_name_zh, slot, is_hidden, generation_start, generation_end)
			VALUES (?, ?, ?, ?, 1, NULL, NULL)
		`, formID, abID, hiddenAbility, slot); err != nil {
			return nil, err
		}
		slot++
	}
	// Historical pre-change abilities (generation_end = before_generation - 1)
	for _, ch := range changes {
		if ch.BeforeGeneration <= 1 || ch.Ability == "" {
			continue
		}
		endGen := ch.BeforeGeneration - 1
		abID := lookupAbilityID(tx, ch.Ability)
		if abID == nil {
			unknown = append(unknown, ch.Ability)
		}
		if _, err := tx.Exec(`
			INSERT INTO pokemon_form_abilities
			  (form_id, ability_id, ability_name_zh, slot, is_hidden, generation_start, generation_end)
			VALUES (?, ?, ?, ?, 0, NULL, ?)
		`, formID, abID, ch.Ability, slot, endGen); err != nil {
			return nil, err
		}
		slot++
	}
	return unknown, nil
}

// UpsertPokemonAbilities updates the default form's abilities for a Pokemon.
func UpsertPokemonAbilities(db *sql.DB, row PokemonRow, page *RawPage, parsed ParsedPokemonAbilities) ([]string, error) {
	unknown, _, err := UpsertPokemonFormAbilities(db, row, page, ParsedAllPokemonAbilities{Default: parsed})
	return unknown, err
}

// UpsertPokemonFormAbilities updates abilities for BOTH the default form and all matched alternate forms.
func UpsertPokemonFormAbilities(db *sql.DB, row PokemonRow, page *RawPage, parsed ParsedAllPokemonAbilities) ([]string, int, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback()

	srcURL, srcTitle, srcFetched := sourceFields(page)
	if _, err := tx.Exec("UPDATE pokemon SET source_url = ?, source_title = ?, source_fetched_at = ? WHERE id = ?",
		srcURL, srcTitle, srcFetched, row.ID); err != nil {
		return nil, 0, err
	}

	var unknown []string
	formsUpdated := 0

	// 1. Default form
	if len(parsed.Default.Abilities) > 0 || parsed.Default.HiddenAbility != "" {
		var formID int64
		if err := tx.QueryRow("SELECT id FROM pokemon_forms WHERE pokemon_id = ? AND is_default = 1 LIMIT 1", row.ID).Scan(&formID); err != nil {
			if insErr := tx.QueryRow(`
				INSERT INTO pokemon_forms (pokemon_id, form_type, form_category, name_zh, display_name_zh, is_default, sort_order)
				VALUES (?, 'default', 'default', ?, ?, 1, 0)
				RETURNING id
			`, row.ID, row.NameZh, row.NameZh).Scan(&formID); insErr != nil {
				return nil, 0, insErr
			}
		}
		unk, err := replaceFormAbilitiesTx(tx, formID, parsed.Default.Abilities, parsed.Default.HiddenAbility, parsed.Default.Changes)
		if err != nil {
			return nil, 0, err
		}
		unknown = append(unknown, unk...)
		formsUpdated++
	}

	// 2. Alternate forms (matched non-destructively against existing pokemon_forms rows)
	if len(parsed.Forms) > 0 {
		type fRow struct {
			id        int64
			formType  string
			nameZh    string
			displayZh string
			isDefault bool
		}
		var existing []fRow
		if rows, qErr := tx.Query(`
			SELECT id, form_type, name_zh, COALESCE(display_name_zh, ''), is_default
			FROM pokemon_forms
			WHERE pokemon_id = ? AND is_default = 0
			ORDER BY sort_order, id
		`, row.ID); qErr == nil {
			for rows.Next() {
				var r fRow
				var isDef int
				if rows.Scan(&r.id, &r.formType, &r.nameZh, &r.displayZh, &isDef) == nil {
					r.isDefault = isDef == 1
					existing = append(existing, r)
				}
			}
			rows.Close()
		}

		usedFormIDs := make(map[int64]bool)
		for _, fa := range parsed.Forms {
			if len(fa.Abilities) == 0 && fa.HiddenAbility == "" {
				continue
			}
			var targetID int64
			// Match 1: exact form_type
			if fa.FormType != "" && fa.FormType != "default" && fa.FormType != "alternate" {
				for _, ex := range existing {
					if !usedFormIDs[ex.id] && ex.formType == fa.FormType {
						targetID = ex.id
						break
					}
				}
			}
			// Match 2: exact display_name_zh or name_zh
			if targetID == 0 {
				for _, ex := range existing {
					if !usedFormIDs[ex.id] && (ex.displayZh == fa.NameZh || ex.nameZh == fa.NameZh) {
						targetID = ex.id
						break
					}
				}
			}
			// Match 3: normalized form match (ignoring species name / punctuation)
			if targetID == 0 {
				compact := NormalizeFormMatch(fa.NameZh, row.NameZh)
				if compact != "" {
					for _, ex := range existing {
						if usedFormIDs[ex.id] {
							continue
						}
						c1 := NormalizeFormMatch(ex.displayZh, row.NameZh)
						c2 := NormalizeFormMatch(ex.nameZh, row.NameZh)
						if c1 == compact || c2 == compact ||
							(c1 != "" && (strings.Contains(c1, compact) || strings.Contains(compact, c1))) ||
							(c2 != "" && (strings.Contains(c2, compact) || strings.Contains(compact, c2))) {
							targetID = ex.id
							break
						}
					}
				}
			}
			if targetID == 0 {
				continue
			}
			usedFormIDs[targetID] = true
			unk, err := replaceFormAbilitiesTx(tx, targetID, fa.Abilities, fa.HiddenAbility, nil)
			if err != nil {
				return nil, 0, err
			}
			unknown = append(unknown, unk...)
			formsUpdated++
		}
	}

	return uniqueStrings(unknown), formsUpdated, tx.Commit()
}

// UpsertEvolutionChains replaces evolution_chains entries for chain_id = pokemonID.
func UpsertEvolutionChains(db *sql.DB, pokemonID int64, steps []EvolutionStep) (int, error) {
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	if _, err := tx.Exec("DELETE FROM evolution_chains WHERE chain_id = ?", pokemonID); err != nil {
		return 0, err
	}
	if len(steps) == 0 {
		return 0, tx.Commit()
	}

	count := 0
	for i, step := range steps {
		fromID := lookupPokemonByName(tx, step.FromName)
		toID := lookupPokemonByName(tx, step.ToName)
		if toID == nil {
			continue
		}
		fromFormID := lookupFormIDByNameTx(tx, fromID, step.FromForm)
		toFormID := lookupFormIDByNameTx(tx, toID, step.ToForm)

		_, err := tx.Exec(`
			INSERT INTO evolution_chains
			  (chain_id, from_pokemon_id, to_pokemon_id, from_form_id, to_form_id,
			   stage, sort_order, evolution_method, evolution_condition,
			   evolution_item, evolution_level, notes)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, pokemonID, fromID, toID, fromFormID, toFormID,
			step.Stage, i+1, nullableStr(step.Method), nullableStr(step.Condition),
			nullableStr(step.Item), step.Level, nullableStr(step.Notes))
		if err != nil {
			return 0, err
		}
		count++
	}
	return count, tx.Commit()
}

func lookupFormIDByNameTx(tx *sql.Tx, pokemonID *int64, formName string) *int64 {
	if pokemonID == nil || formName == "" {
		return nil
	}
	type fRow struct {
		id        int64
		formType  string
		nameZh    string
		displayZh string
		isDefault bool
	}
	rows, err := tx.Query("SELECT id, form_type, name_zh, COALESCE(display_name_zh, ''), is_default FROM pokemon_forms WHERE pokemon_id = ?", *pokemonID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var list []fRow
	for rows.Next() {
		var r fRow
		var isDef int
		if err := rows.Scan(&r.id, &r.formType, &r.nameZh, &r.displayZh, &isDef); err == nil {
			r.isDefault = isDef == 1
			list = append(list, r)
		}
	}
	if len(list) == 0 {
		return nil
	}
	for _, r := range list {
		if r.formType == formName || r.nameZh == formName || r.displayZh == formName {
			return &r.id
		}
	}
	prefix := strings.ReplaceAll(formName, "的样子", "")
	if prefix != "" && prefix != formName {
		for _, r := range list {
			if !r.isDefault && (strings.Contains(r.nameZh, prefix) || strings.Contains(r.displayZh, prefix)) {
				return &r.id
			}
		}
	}
	for _, r := range list {
		if !r.isDefault && (strings.Contains(r.nameZh, formName) || strings.Contains(r.displayZh, formName)) {
			return &r.id
		}
	}
	var nonDef []fRow
	for _, r := range list {
		if !r.isDefault {
			nonDef = append(nonDef, r)
		}
	}
	if len(nonDef) == 1 {
		return &nonDef[0].id
	}
	for _, r := range list {
		if r.isDefault {
			return &r.id
		}
	}
	return &list[0].id
}

// GenerateFormChangeChains creates evolution_chains records for mega/gigantamax/primal/fusion/ultra-burst forms.
func GenerateFormChangeChains(db *sql.DB, dryRun bool) (map[string]int, error) {
	rows, err := db.Query(`
		SELECT id, pokemon_id, COALESCE(display_name_zh, name_zh),
		       form_type, form_category, required_item_id
		FROM pokemon_forms
		WHERE is_default = 0
		  AND form_category NOT IN ('default', 'regional-alola', 'regional-galar', 'regional-hisui', 'regional-paldea', 'terastal')
		ORDER BY pokemon_id, sort_order
	`)
	if err != nil {
		return nil, err
	}
	type fcRow struct {
		formID         int64
		pokemonID      int64
		formName       string
		formType       string
		formCategory   string
		requiredItemID sql.NullInt64
		pokemonName    string
		itemName       string
	}
	var list []fcRow
	for rows.Next() {
		var r fcRow
		if err := rows.Scan(&r.formID, &r.pokemonID, &r.formName, &r.formType, &r.formCategory, &r.requiredItemID); err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, r)
	}
	rows.Close()

	stats := map[string]int{"total": 0}
	if len(list) == 0 {
		return stats, nil
	}

	pokeNames := make(map[int64]string)
	if pRows, err := db.Query("SELECT id, name_zh FROM pokemon"); err == nil {
		for pRows.Next() {
			var pid int64
			var name string
			if err := pRows.Scan(&pid, &name); err == nil {
				pokeNames[pid] = name
			}
		}
		pRows.Close()
	}
	itemNames := make(map[int64]string)
	if iRows, err := db.Query("SELECT id, name_zh FROM items"); err == nil {
		for iRows.Next() {
			var iid int64
			var name string
			if err := iRows.Scan(&iid, &name); err == nil {
				itemNames[iid] = name
			}
		}
		iRows.Close()
	}

	filtered := list[:0]
	for _, r := range list {
		pName, ok := pokeNames[r.pokemonID]
		if !ok {
			continue
		}
		r.pokemonName = pName
		if r.requiredItemID.Valid {
			r.itemName = itemNames[r.requiredItemID.Int64]
		}
		filtered = append(filtered, r)
	}
	list = filtered
	if len(list) == 0 {
		return stats, nil
	}

	defaultForms := make(map[int64]int64)
	for _, r := range list {
		if _, ok := defaultForms[r.pokemonID]; ok {
			continue
		}
		var dfID int64
		if err := db.QueryRow("SELECT id FROM pokemon_forms WHERE pokemon_id = ? AND is_default = 1 LIMIT 1", r.pokemonID).Scan(&dfID); err == nil {
			defaultForms[r.pokemonID] = dfID
		}
	}

	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	upserted := 0
	for _, r := range list {
		method := classifyFormChangeMethod(r.formCategory, r.formName, r.pokemonName)
		if method == "" {
			continue
		}
		cond := buildFormChangeCondition(method, r.formName, r.itemName)
		stats[method]++

		if dryRun {
			fmt.Printf("  [form-change] %s -> %s (%s, item=%s)\n", r.pokemonName, r.formName, method, r.itemName)
			continue
		}
		var fromFormID any
		if dfID, ok := defaultForms[r.pokemonID]; ok {
			fromFormID = dfID
		}
		var existingID int64
		err := tx.QueryRow(`
			SELECT id FROM evolution_chains
			WHERE chain_id = ? AND from_pokemon_id = ? AND to_pokemon_id = ?
			  AND COALESCE(from_form_id, -1) = COALESCE(?, -1)
			  AND to_form_id = ? AND evolution_method = ?
			LIMIT 1
		`, r.pokemonID, r.pokemonID, r.pokemonID, fromFormID, r.formID, method).Scan(&existingID)
		if err == nil {
			_, err = tx.Exec(`
				UPDATE evolution_chains
				SET sort_order = ?, evolution_condition = ?, evolution_item = ?
				WHERE id = ?
			`, 900+upserted, cond, nullableStr(r.itemName), existingID)
		} else {
			_, err = tx.Exec(`
				INSERT INTO evolution_chains
				  (chain_id, from_pokemon_id, to_pokemon_id, from_form_id, to_form_id,
				   stage, sort_order, evolution_method, evolution_condition,
				   evolution_item, evolution_level, notes)
				VALUES (?, ?, ?, ?, ?, 0, ?, ?, ?, ?, NULL, NULL)
			`, r.pokemonID, r.pokemonID, r.pokemonID, fromFormID, r.formID,
				900+upserted, method, cond, nullableStr(r.itemName))
		}
		if err != nil {
			return nil, err
		}
		upserted++
	}

	if !dryRun {
		if err := tx.Commit(); err != nil {
			return nil, err
		}
	}
	stats["total"] = upserted
	return stats, nil
}

func classifyFormChangeMethod(formCategory, formName, pokemonName string) string {
	switch formCategory {
	case "mega":
		return "mega"
	case "gigantamax":
		return "gigantamax"
	case "alternate":
		if strings.Contains(formName, "原始") {
			return "primal"
		}
		if strings.Contains(formName, "究极") && strings.Contains(pokemonName, "奈克洛兹玛") {
			return "ultra-burst"
		}
		fusions := []struct {
			poke string
			kws  []string
		}{
			{"酋雷姆", []string{"暗黑", "焰白"}},
			{"奈克洛兹玛", []string{"黄昏之鬃", "拂晓之翼"}},
			{"蕾冠王", []string{"骑白马", "骑黑马"}},
		}
		for _, f := range fusions {
			if strings.Contains(pokemonName, f.poke) {
				for _, kw := range f.kws {
					if strings.Contains(formName, kw) {
						return "fusion"
					}
				}
			}
		}
	}
	return ""
}

func buildFormChangeCondition(method, formName, itemName string) string {
	switch method {
	case "mega":
		if itemName != "" {
			return "携带 " + itemName + " 进行超级进化"
		}
		return "超级进化"
	case "gigantamax":
		return "超极巨化"
	case "primal":
		if itemName != "" {
			return "携带 " + itemName + " 原始回归"
		}
		return "原始回归"
	case "fusion":
		return "合体变为 " + formName
	case "ultra-burst":
		return "究极爆发"
	default:
		return formName
	}
}

// --- Learnset upsert with form resolution & default deduplication ---

var defaultLearnsetLabels = map[string]bool{
	"": true, "default": true, "一般": true, "一般形态": true,
	"通常形态": true, "普通形态": true, "草木蓑衣": true, "百战勇者": true, "惩戒胡帕": true,
}

func defaultFormIDTx(tx *sql.Tx, pokemonID int64) *int64 {
	var id int64
	if err := tx.QueryRow("SELECT id FROM pokemon_forms WHERE pokemon_id = ? AND is_default = 1 LIMIT 1", pokemonID).Scan(&id); err == nil {
		return &id
	}
	if err := tx.QueryRow("SELECT id FROM pokemon_forms WHERE pokemon_id = ? ORDER BY sort_order, id LIMIT 1", pokemonID).Scan(&id); err == nil {
		return &id
	}
	return nil
}

func resolveLearnsetFormIDTx(tx *sql.Tx, pokemonID int64, sourceLabel string) *int64 {
	var speciesName string
	_ = tx.QueryRow("SELECT name_zh FROM pokemon WHERE id = ?", pokemonID).Scan(&speciesName)

	type fRow struct {
		id        int64
		formType  string
		nameZh    string
		displayZh string
		nameEn    string
		isDefault bool
	}
	rows, err := tx.Query(`
		SELECT id, form_type, name_zh, COALESCE(display_name_zh, ''), COALESCE(name_en, ''), is_default
		FROM pokemon_forms
		WHERE pokemon_id = ?
		ORDER BY is_default DESC, sort_order, id
	`, pokemonID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var list []fRow
	for rows.Next() {
		var r fRow
		var isDef int
		if err := rows.Scan(&r.id, &r.formType, &r.nameZh, &r.displayZh, &r.nameEn, &isDef); err == nil {
			r.isDefault = isDef == 1
			list = append(list, r)
		}
	}
	if len(list) == 0 {
		return nil
	}

	defID := defaultFormIDTx(tx, pokemonID)
	label := strings.TrimSpace(NormalizeNFKC(sourceLabel))
	if defaultLearnsetLabels[label] || (speciesName != "" && label == speciesName) {
		return defID
	}

	normLabel := NormalizeIdentifier(label)
	for _, r := range list {
		if NormalizeIdentifier(r.formType) == normLabel ||
			NormalizeIdentifier(r.nameZh) == normLabel ||
			NormalizeIdentifier(r.displayZh) == normLabel ||
			NormalizeIdentifier(r.nameEn) == normLabel {
			return &r.id
		}
	}

	for _, pair := range [][2]string{
		{"阿罗拉", "alola"}, {"伽勒尔", "galar"}, {"洗翠", "hisui"}, {"帕底亚", "paldea"},
	} {
		if strings.Contains(label, pair[0]) {
			for _, r := range list {
				if strings.HasPrefix(NormalizeIdentifier(r.formType), pair[1]) ||
					strings.Contains(r.nameZh, pair[0]) ||
					strings.Contains(r.displayZh, pair[0]) {
					return &r.id
				}
			}
		}
	}

	compact := NormalizeFormMatch(label, speciesName)
	if compact != "" {
		for _, r := range list {
			if r.isDefault {
				continue
			}
			zh := NormalizeFormMatch(r.nameZh, speciesName)
			dz := NormalizeFormMatch(r.displayZh, speciesName)
			ft := NormalizeFormMatch(r.formType, speciesName)
			if zh == compact || dz == compact || ft == compact ||
				(zh != "" && (strings.Contains(zh, compact) || strings.Contains(compact, zh))) ||
				(dz != "" && (strings.Contains(dz, compact) || strings.Contains(compact, dz))) {
				return &r.id
			}
		}
	}

	return defID
}

func learnsetSignature(entries []LearnsetEntry) string {
	parts := make([]string, len(entries))
	for i, e := range entries {
		lv := -1
		if e.Level != nil {
			lv = *e.Level
		}
		parts[i] = fmt.Sprintf("%s|%s|%d|%s|%s|%s", e.MoveNameZh, e.LearnMethod, lv, e.GameVersionCode, e.TMNumber, e.Notes)
	}
	sort.Strings(parts)
	return strings.Join(parts, "\n")
}

// UpsertPokemonMoves replaces all learnset entries for (pokemonID, generation).
func UpsertPokemonMoves(db *sql.DB, pokemonID int64, generation int, formLearnsets map[string][]LearnsetEntry) (int, error) {
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	defID := defaultFormIDTx(tx, pokemonID)
	type resolvedItem struct {
		formID  int64
		entries []LearnsetEntry
	}
	var resolved []resolvedItem
	var defaultSig string
	hasDefault := false

	for label, entries := range formLearnsets {
		fID := resolveLearnsetFormIDTx(tx, pokemonID, label)
		if fID == nil {
			continue
		}
		resolved = append(resolved, resolvedItem{formID: *fID, entries: entries})
		if defID != nil && *fID == *defID {
			defaultSig = learnsetSignature(entries)
			hasDefault = true
		}
	}
	if len(resolved) == 0 {
		return 0, tx.Commit()
	}

	if _, err := tx.Exec("DELETE FROM pokemon_moves WHERE pokemon_id = ? AND generation = ?", pokemonID, generation); err != nil {
		return 0, err
	}

	inserted := 0
	for _, item := range resolved {
		if hasDefault && defID != nil && item.formID != *defID && learnsetSignature(item.entries) == defaultSig {
			continue
		}
		for i, rec := range item.entries {
			moveID, err := EnsureMove(tx, rec.MoveNameZh)
			if err != nil {
				return 0, err
			}
			_, err = tx.Exec(`
				INSERT INTO pokemon_moves
				  (pokemon_id, form_id, move_id, move_name_zh, generation,
				   game_version_code, learn_method, level, tm_number, sort_order, notes)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT DO NOTHING
			`, pokemonID, item.formID, moveID, rec.MoveNameZh, generation,
				nullableStr(rec.GameVersionCode), rec.LearnMethod, rec.Level,
				nullableStr(rec.TMNumber), i+1, nullableStr(rec.Notes))
			if err != nil {
				return 0, err
			}
			inserted++
		}
	}

	return inserted, tx.Commit()
}
