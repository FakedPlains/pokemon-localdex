package crawler

import (
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/utils"
)

// PokechamdbNameZhAliases maps pokechamdb Chinese names that differ from 52Poké standard names.
var PokechamdbNameZhAliases = map[string]string{
	"仆斩将军": "仆刀将军",
	"谜拟Ｑ":  "谜拟丘",
	"流氓熊猫": "霸道熊猫",
}

// SlugFormOverrides maps pokechamdb slugs to non-default form English names.
var SlugFormOverrides = map[string]string{
	"floette":              "floette-eternal",
	"greninja-battle-bond": "greninja-ash",
}

// PokechamdbJaAliases maps pokechamdb Japanese spellings to 52Poké Japanese spellings.
var PokechamdbJaAliases = map[string]string{
	"すなかくれ":    "すながくれ",
	"ヘビーメタル":   "ヘヴィメタル",
	"きょうそうしん":  "とうそうしん",
	"かたいし":     "かたいいし",
	"プテラナイト":   "リプテラナイト",
	"カラマネナイト":  "カラマネロナイト",
	"ヒードランナイト": "ヒードラナイト",
}

var natureZhToID = map[string]int{
	"勤奋": 1, "怕寂寞": 2, "固执": 3, "顽皮": 4, "勇敢": 5,
	"大胆": 6, "坦率": 7, "淘气": 8, "乐天": 9, "悠闲": 10,
	"胆小": 11, "急躁": 12, "认真": 13, "爽朗": 14, "天真": 15,
	"内敛": 16, "慢吞吞": 17, "害羞": 18, "马虎": 19, "冷静": 20,
	"温和": 21, "温顺": 22, "慎重": 23, "浮躁": 24, "自大": 25,
}

var natureEnToID = map[string]int{
	"hardy": 1, "lonely": 2, "adamant": 3, "naughty": 4, "brave": 5,
	"bold": 6, "docile": 7, "impish": 8, "lax": 9, "relaxed": 10,
	"timid": 11, "hasty": 12, "serious": 13, "jolly": 14, "naive": 15,
	"modest": 16, "mild": 17, "bashful": 18, "rash": 19, "quiet": 20,
	"calm": 21, "gentle": 22, "careful": 23, "quirky": 24, "sassy": 25,
}

var natureJaToID = map[string]int{
	"がんばりや": 1, "さみしがり": 2, "いじっぱり": 3, "やんちゃ": 4, "ゆうかん": 5,
	"ずぶとい": 6, "すなお": 7, "わんぱく": 8, "のうてんき": 9, "のんき": 10,
	"おくびょう": 11, "せっかち": 12, "まじめ": 13, "ようき": 14, "むじゃき": 15,
	"ひかえめ": 16, "おっとり": 17, "てれや": 18, "うっかりや": 19, "れいせい": 20,
	"おだやか": 21, "おとなしい": 22, "しんちょう": 23, "きまぐれ": 24, "なまいき": 25,
}

// ResolveNatureID resolves Chinese, Japanese, or English nature names to ID (1..25).
func ResolveNatureID(name string) *int {
	if id, ok := natureZhToID[name]; ok {
		return &id
	}
	if id, ok := natureJaToID[name]; ok {
		return &id
	}
	if id, ok := natureEnToID[strings.ToLower(name)]; ok {
		return &id
	}
	return nil
}

// ResolveLatestChampionsSeason picks the latest active season from champions_seasons
// whose start_at <= now (so pre-populated future seasons are not crawled prematurely),
// falling back to the most recent season overall if no season has started yet.
func ResolveLatestChampionsSeason(db *sql.DB, now time.Time) (int64, string, error) {
	at := now.In(utils.ShanghaiLocation)
	var id int64
	var code string
	err := db.QueryRow(`
		SELECT id, season_code
		FROM champions_seasons
		WHERE start_at IS NOT NULL AND start_at <= ?
		ORDER BY start_at DESC, id DESC
		LIMIT 1
	`, at).Scan(&id, &code)
	if err == nil && code != "" {
		return id, code, nil
	}
	err = db.QueryRow(`
		SELECT id, season_code
		FROM champions_seasons
		ORDER BY start_at DESC NULLS LAST, id DESC
		LIMIT 1
	`).Scan(&id, &code)
	if err != nil {
		return 0, "", fmt.Errorf("no season found in champions_seasons (run 'champions' subcommand first): %w", err)
	}
	return id, code, nil
}

func nullableTime(t *time.Time) any {
	if t == nil || t.IsZero() {
		return nil
	}
	return t.In(utils.ShanghaiLocation)
}

func parseSourceFetchedTime(raw any) any {
	s, ok := raw.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return nil
	}
	parsed, err := utils.ParseTimestampShanghai(s)
	if err != nil {
		return nil
	}
	return parsed
}

// --- Champions Regulations & Seasons Upsert ---

// UpsertChampionsData writes Champions regulations, seasons, eligible Pokemon, and items.
func UpsertChampionsData(db *sql.DB, p ChampionsPayload) (map[string]int, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	regURL, regTitle, regFetchedRaw := sourceFields(p.RegulationsSource)
	seaURL, seaTitle, seaFetchedRaw := sourceFields(p.SeasonsSource)
	regFetched := parseSourceFetchedTime(regFetchedRaw)
	seaFetched := parseSourceFetchedTime(seaFetchedRaw)

	regIDs := make(map[string]int64)
	totalPokemon := 0
	for _, reg := range p.Regulations {
		var regID int64
		if err := tx.QueryRow("SELECT id FROM champions_regulations WHERE regulation_code = ?", reg.RegulationCode).Scan(&regID); err == nil {
			_, err = tx.Exec(`
				UPDATE champions_regulations
				SET name = ?, start_at = ?, end_at = ?,
				    special_feature = ?, held_item_rule = ?, battle_time = ?,
				    source_url = COALESCE(?, source_url),
				    source_title = COALESCE(?, source_title),
				    source_fetched_at = COALESCE(?, source_fetched_at)
				WHERE id = ?
			`, reg.Name, nullableTime(reg.StartAt), nullableTime(reg.EndAt),
				nullableStr(reg.SpecialFeature), nullableStr(reg.HeldItemRule), nullableStr(reg.BattleTime),
				regURL, regTitle, regFetched, regID)
			if err != nil {
				return nil, err
			}
		} else {
			if err := tx.QueryRow(`
				INSERT INTO champions_regulations
				  (regulation_code, name, start_at, end_at,
				   special_feature, held_item_rule, battle_time,
				   source_url, source_title, source_fetched_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				RETURNING id
			`, reg.RegulationCode, reg.Name, nullableTime(reg.StartAt), nullableTime(reg.EndAt),
				nullableStr(reg.SpecialFeature), nullableStr(reg.HeldItemRule), nullableStr(reg.BattleTime),
				regURL, regTitle, regFetched).Scan(&regID); err != nil {
				return nil, err
			}
		}
		regIDs[reg.RegulationCode] = regID
		totalPokemon += len(reg.Pokemon)

		if err := replaceChampionsRegPokemonTx(tx, regID, reg.Pokemon); err != nil {
			return nil, err
		}
	}

	type linkedItem struct {
		id        int64
		sortOrder int
	}
	var linkedItems []linkedItem
	seenItem := make(map[int64]bool)
	for _, item := range p.Items {
		if !item.IsBattleItem {
			continue
		}
		iid := lookupItemID(tx, item.NameZh)
		if iid == nil || seenItem[*iid] {
			continue
		}
		seenItem[*iid] = true
		linkedItems = append(linkedItems, linkedItem{id: *iid, sortOrder: item.SortOrder})
	}

	for _, reg := range p.Regulations {
		regID := regIDs[reg.RegulationCode]
		if regID == 0 {
			continue
		}
		for _, li := range linkedItems {
			_, err := tx.Exec(`
				INSERT INTO champions_regulation_items (regulation_id, item_id, sort_order)
				VALUES (?, ?, ?)
				ON CONFLICT(regulation_id, item_id) DO UPDATE SET sort_order = excluded.sort_order
			`, regID, li.id, li.sortOrder)
			if err != nil {
				return nil, err
			}
		}
		if len(linkedItems) > 0 {
			args := make([]any, 0, len(linkedItems)+1)
			args = append(args, regID)
			ph := make([]string, len(linkedItems))
			for i, li := range linkedItems {
				ph[i] = "?"
				args = append(args, li.id)
			}
			_, err := tx.Exec("DELETE FROM champions_regulation_items WHERE regulation_id = ? AND item_id NOT IN ("+strings.Join(ph, ",")+")", args...)
			if err != nil {
				return nil, err
			}
		}
	}

	for _, s := range p.Seasons {
		var regID any
		if id, ok := regIDs[s.RegulationCode]; ok {
			regID = id
		}
		var sID int64
		if err := tx.QueryRow("SELECT id FROM champions_seasons WHERE season_code = ?", s.SeasonCode).Scan(&sID); err == nil {
			_, err = tx.Exec(`
				UPDATE champions_seasons
				SET regulation_id = COALESCE(?, regulation_id), regulation_code = ?, start_at = ?, end_at = ?,
				    source_url = COALESCE(?, source_url),
				    source_title = COALESCE(?, source_title),
				    source_fetched_at = COALESCE(?, source_fetched_at)
				WHERE id = ?
			`, regID, s.RegulationCode, nullableTime(s.StartAt), nullableTime(s.EndAt),
				seaURL, seaTitle, seaFetched, sID)
			if err != nil {
				return nil, err
			}
		} else {
			_, err = tx.Exec(`
				INSERT INTO champions_seasons
				  (season_code, regulation_id, regulation_code, start_at, end_at,
				   source_url, source_title, source_fetched_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			`, s.SeasonCode, regID, s.RegulationCode, nullableTime(s.StartAt), nullableTime(s.EndAt),
				seaURL, seaTitle, seaFetched)
			if err != nil {
				return nil, err
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return map[string]int{
		"seasons":     len(p.Seasons),
		"regulations": len(p.Regulations),
		"pokemon":     totalPokemon,
		"items":       len(p.Items),
		"linkedItems": len(linkedItems),
	}, nil
}

func replaceChampionsRegPokemonTx(tx *sql.Tx, regID int64, entries []ChampionsPokemonEntry) error {
	keepKeys := make(map[string]bool)
	for _, entry := range entries {
		pokeID := lookupChampionsPokemonIDTx(tx, entry.DexNumber, entry.NameZh)
		formID := lookupChampionsFormIDTx(tx, pokeID, entry.NameZh, entry.FormCode)
		_, err := tx.Exec(`
			INSERT INTO champions_regulation_pokemon
			  (regulation_id, pokemon_id, form_id, msp_code, form_code, name_zh, sort_order)
			VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(regulation_id, msp_code, name_zh) DO UPDATE SET
			  pokemon_id = COALESCE(excluded.pokemon_id, champions_regulation_pokemon.pokemon_id),
			  form_id = COALESCE(excluded.form_id, champions_regulation_pokemon.form_id),
			  form_code = excluded.form_code,
			  sort_order = excluded.sort_order
		`, regID, pokeID, formID, entry.MSPCode, nullableStr(entry.FormCode), entry.NameZh, entry.SortOrder)
		if err != nil {
			return err
		}
		keepKeys[entry.MSPCode+"|"+entry.NameZh] = true
	}

	if len(keepKeys) > 0 {
		rows, err := tx.Query("SELECT id, msp_code, name_zh FROM champions_regulation_pokemon WHERE regulation_id = ?", regID)
		if err != nil {
			return err
		}
		var stale []any
		for rows.Next() {
			var id int64
			var msp, name string
			if err := rows.Scan(&id, &msp, &name); err == nil {
				if !keepKeys[msp+"|"+name] {
					stale = append(stale, id)
				}
			}
		}
		rows.Close()
		if len(stale) > 0 {
			ph := strings.Repeat("?,", len(stale))
			ph = ph[:len(ph)-1]
			if _, err := tx.Exec("DELETE FROM champions_regulation_pokemon WHERE id IN ("+ph+")", stale...); err != nil {
				return err
			}
		}
	}
	return nil
}

func lookupChampionsPokemonIDTx(tx *sql.Tx, dex *int, nameZh string) *int64 {
	var id int64
	if dex != nil {
		if err := tx.QueryRow("SELECT id FROM pokemon WHERE id = ? LIMIT 1", *dex).Scan(&id); err == nil {
			return &id
		}
	}
	if err := tx.QueryRow("SELECT id FROM pokemon WHERE name_zh = ? LIMIT 1", nameZh).Scan(&id); err == nil {
		return &id
	}
	return nil
}

func lookupChampionsFormIDTx(tx *sql.Tx, pokemonID *int64, nameZh, formCode string) *int64 {
	if pokemonID == nil {
		return nil
	}
	var speciesName string
	_ = tx.QueryRow("SELECT name_zh FROM pokemon WHERE id = ?", *pokemonID).Scan(&speciesName)
	defID := defaultFormIDTx(tx, *pokemonID)
	normName := strings.TrimSpace(NormalizeNFKC(nameZh))
	if speciesName == normName && formCode == "" {
		return defID
	}

	formType := ChampionsFormCodeToFormType(formCode, normName)
	checkType := formType
	if checkType == "" {
		checkType = formCode
	}
	var id int64
	if err := tx.QueryRow(`
		SELECT id FROM pokemon_forms
		WHERE pokemon_id = ? AND (name_zh = ? OR display_name_zh = ? OR form_type = ?)
		LIMIT 1
	`, *pokemonID, normName, normName, checkType).Scan(&id); err == nil {
		return &id
	}

	if matched := resolveLearnsetFormIDTx(tx, *pokemonID, normName); matched != nil && (defID == nil || *matched != *defID) {
		return matched
	}
	if formType != "" {
		if err := tx.QueryRow("SELECT id FROM pokemon_forms WHERE pokemon_id = ? AND form_type = ? LIMIT 1", *pokemonID, formType).Scan(&id); err == nil {
			return &id
		}
	}
	return defID
}

// --- Usage Data Upsert & Relink ---

type formEnRow struct {
	pokemonID int64
	formID    int64
	nameEn    string
	nameZh    string
	formType  string
	isDefault bool
}

type usageResolver struct {
	formsByEnKey map[string][]formEnRow
	allForms     []formEnRow
	catalogByJa  map[string]map[string]catalogHit
}

type catalogHit struct {
	id     int64
	nameZh string
}

func newUsageResolver(db *sql.DB) *usageResolver {
	r := &usageResolver{
		formsByEnKey: make(map[string][]formEnRow),
		catalogByJa:  make(map[string]map[string]catalogHit),
	}
	rows, err := db.Query(`
		SELECT pokemon_id, id, COALESCE(name_en, ''), COALESCE(name_zh, ''), is_default, COALESCE(form_type, '')
		FROM pokemon_forms
		WHERE name_en IS NOT NULL AND name_en != ''
	`)
	if err == nil {
		for rows.Next() {
			var fr formEnRow
			var isDef int
			if scanErr := rows.Scan(&fr.pokemonID, &fr.formID, &fr.nameEn, &fr.nameZh, &isDef, &fr.formType); scanErr == nil {
				fr.isDefault = isDef == 1
				k := EnKey(fr.nameEn)
				if k != "" {
					r.formsByEnKey[k] = append(r.formsByEnKey[k], fr)
					r.allForms = append(r.allForms, fr)
				}
			}
		}
		rows.Close()
	}

	for _, table := range []string{"moves", "items", "abilities"} {
		idx := make(map[string]catalogHit)
		cRows, cErr := db.Query("SELECT id, name_zh, COALESCE(name_ja, '') FROM " + table)
		if cErr == nil {
			for cRows.Next() {
				var id int64
				var zh, ja string
				if scanErr := cRows.Scan(&id, &zh, &ja); scanErr == nil {
					if zh != "" {
						idx[JaKey(zh)] = catalogHit{id: id, nameZh: zh}
					}
					if ja != "" {
						idx[JaKey(ja)] = catalogHit{id: id, nameZh: zh}
					}
				}
			}
			cRows.Close()
		}
		r.catalogByJa[table] = idx
	}
	return r
}

func pickFormEnRow(rows []formEnRow) formEnRow {
	for _, r := range rows {
		if r.isDefault {
			return r
		}
	}
	return rows[0]
}

// LookupBySlug resolves a pokechamdb slug into (pokemonID, formID).
func (r *usageResolver) LookupBySlug(tx *sql.Tx, slug string) (*int64, *int64) {
	if slug == "" {
		return nil, nil
	}
	if override, ok := SlugFormOverrides[slug]; ok {
		var pid, fid int64
		if err := tx.QueryRow("SELECT pokemon_id, id FROM pokemon_forms WHERE LOWER(name_en) = ? LIMIT 1", override).Scan(&pid, &fid); err == nil {
			return &pid, &fid
		}
	}
	var pid, fid int64
	if err := tx.QueryRow("SELECT pokemon_id, id FROM pokemon_forms WHERE LOWER(name_en) = ? LIMIT 1", strings.ToLower(slug)).Scan(&pid, &fid); err == nil {
		return &pid, &fid
	}
	if strings.Contains(slug, "-female") {
		norm := strings.ReplaceAll(strings.ToLower(slug), "-female", "-f")
		if err := tx.QueryRow("SELECT pokemon_id, id FROM pokemon_forms WHERE LOWER(name_en) = ? LIMIT 1", norm).Scan(&pid, &fid); err == nil {
			return &pid, &fid
		}
	}

	key := EnKey(slug)
	if strings.HasSuffix(key, "-plumage") {
		key = strings.TrimRight(strings.TrimSuffix(key, "-plumage"), "-")
	}

	femaleSuffix := ""
	if strings.HasSuffix(key, "-female") {
		femaleSuffix = "-female"
	} else if strings.HasSuffix(key, "-f") {
		femaleSuffix = "-f"
	}
	if femaleSuffix != "" {
		baseKey := strings.TrimRight(strings.TrimSuffix(key, femaleSuffix), "-")
		if baseRows := r.formsByEnKey[baseKey]; len(baseRows) > 0 {
			basePID := pickFormEnRow(baseRows).pokemonID
			for _, item := range r.allForms {
				if item.pokemonID == basePID && (item.formType == "female" || strings.Contains(item.nameZh, "雌")) {
					p, f := item.pokemonID, item.formID
					return &p, &f
				}
			}
		}
	}

	matches := append([]formEnRow(nil), r.formsByEnKey[key]...)
	if len(matches) == 0 {
		prefix := key + "-"
		for ck, cRows := range r.formsByEnKey {
			if strings.HasPrefix(ck, prefix) {
				matches = append(matches, cRows...)
			}
		}
	}
	if len(matches) > 0 {
		picked := pickFormEnRow(matches)
		p, f := picked.pokemonID, picked.formID
		return &p, &f
	}
	return nil, nil
}

// ResolveCatalogName resolves a Chinese or Japanese name against moves/items/abilities.
func (r *usageResolver) ResolveCatalogName(table, name string) (*int64, string) {
	idx, ok := r.catalogByJa[table]
	if !ok || name == "" {
		return nil, name
	}
	normText := strings.TrimSpace(NormalizeNFKC(name))
	candidates := []string{
		name,
		normText,
		ToFullwidthAlnum(normText),
		PokechamdbJaAliases[name],
		PokechamdbJaAliases[normText],
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if hit, exists := idx[JaKey(c)]; exists {
			id := hit.id
			return &id, hit.nameZh
		}
	}
	if normText != "" {
		return nil, normText
	}
	return nil, name
}

var (
	reASCIIslug = regexp.MustCompile(`^[a-z0-9-]+$`)
	reBracketZh = regexp.MustCompile(`^(.+?)[（(](.+?)[）)]$`)
)

func (r *usageResolver) LookupPartnerPokemonID(tx *sql.Tx, slug, nameZh string) (*int64, *int64) {
	if slug != "" && reASCIIslug.MatchString(slug) {
		if pid, fid := r.LookupBySlug(tx, slug); pid != nil {
			return pid, fid
		}
	}
	if nameZh == "" {
		return nil, nil
	}
	normName := nameZh
	if alias, ok := PokechamdbNameZhAliases[nameZh]; ok {
		normName = alias
	}
	if pid := lookupPokemonByName(tx, normName); pid != nil {
		return pid, defaultFormIDTx(tx, *pid)
	}
	var pid, fid int64
	if err := tx.QueryRow("SELECT pokemon_id, id FROM pokemon_forms WHERE name_zh = ? LIMIT 1", normName).Scan(&pid, &fid); err == nil {
		return &pid, &fid
	}
	if err := tx.QueryRow("SELECT pokemon_id, id FROM pokemon_forms WHERE display_name_zh = ? LIMIT 1", normName).Scan(&pid, &fid); err == nil {
		return &pid, &fid
	}
	if m := reBracketZh.FindStringSubmatch(normName); len(m) == 3 {
		base, form := m[1], m[2]
		if bpid := lookupPokemonByName(tx, base); bpid != nil {
			if err := tx.QueryRow(`
				SELECT id FROM pokemon_forms
				WHERE pokemon_id = ? AND display_name_zh = ?
				LIMIT 1
			`, *bpid, form).Scan(&fid); err == nil {
				return bpid, &fid
			}
			return bpid, defaultFormIDTx(tx, *bpid)
		}
	}
	if err := tx.QueryRow("SELECT id FROM pokemon WHERE name_ja = ? LIMIT 1", normName).Scan(&pid); err == nil {
		return &pid, defaultFormIDTx(tx, pid)
	}
	if bpid := lookupPokemonByName(tx, normName); bpid != nil {
		var nullFid sql.NullInt64
		if err := tx.QueryRow(`
			SELECT form_id FROM champions_usage_pokemon
			WHERE pokemon_id = ?
			LIMIT 1
		`, *bpid).Scan(&nullFid); err == nil {
			if nullFid.Valid {
				f := nullFid.Int64
				return bpid, &f
			}
			return bpid, nil
		}
	}
	return nil, nil
}

// UpsertUsagePokemon writes top-level usage rankings and returns slug -> usage_pokemon.id.
func UpsertUsagePokemon(db *sql.DB, seasonID int64, fmtName, eventID string, entries []UsagePokemonEntry, fetchedAt string) (map[string]int64, error) {
	if fetchedAt == "" {
		fetchedAt = utils.NowShanghai().Format(time.RFC3339)
	}
	resolver := newUsageResolver(db)
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	slugToID := make(map[string]int64, len(entries))
	for _, entry := range entries {
		pid, fid := resolver.LookupBySlug(tx, entry.Slug)
		if pid == nil && entry.NameZh != "" {
			pid = lookupPokemonByName(tx, entry.NameZh)
			if pid != nil {
				fid = defaultFormIDTx(tx, *pid)
			}
		}
		var id int64
		err := tx.QueryRow(`
			INSERT INTO champions_usage_pokemon
			  (season_id, format, event_id, pokemon_id, form_id, pokemon_slug, rank, fetched_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(season_id, format, event_id, pokemon_slug) DO UPDATE SET
			  pokemon_id = COALESCE(excluded.pokemon_id, champions_usage_pokemon.pokemon_id),
			  form_id = COALESCE(excluded.form_id, champions_usage_pokemon.form_id),
			  rank = excluded.rank,
			  fetched_at = excluded.fetched_at
			RETURNING id
		`, seasonID, fmtName, eventID, pid, fid, entry.Slug, entry.Rank, fetchedAt).Scan(&id)
		if err != nil {
			return nil, err
		}
		slugToID[entry.Slug] = id
	}
	return slugToID, tx.Commit()
}

// UpsertUsageDetail writes all child usage tables for one usage_pokemon row.
func UpsertUsageDetail(db *sql.DB, usagePokemonID int64, detail UsagePokemonDetail) (map[string]int, error) {
	resolver := newUsageResolver(db)
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	stats := make(map[string]int)
	if stats["moves"], err = upsertUsageNamedTx(tx, resolver, "champions_usage_moves", "move_id", "move_name_zh", "moves", usagePokemonID, detail.Moves); err != nil {
		return nil, err
	}
	if stats["items"], err = upsertUsageNamedTx(tx, resolver, "champions_usage_items", "item_id", "item_name_zh", "items", usagePokemonID, detail.Items); err != nil {
		return nil, err
	}
	if stats["abilities"], err = upsertUsageNamedTx(tx, resolver, "champions_usage_abilities", "ability_id", "ability_name_zh", "abilities", usagePokemonID, detail.Abilities); err != nil {
		return nil, err
	}
	if stats["natures"], err = upsertUsageNaturesTx(tx, usagePokemonID, detail.Natures); err != nil {
		return nil, err
	}
	if stats["partners"], err = upsertUsagePartnersTx(tx, resolver, usagePokemonID, detail.Partners); err != nil {
		return nil, err
	}
	if stats["ev_spreads"], err = upsertUsageEVsTx(tx, usagePokemonID, detail.EvSpreads); err != nil {
		return nil, err
	}

	return stats, tx.Commit()
}

func upsertUsageNamedTx(tx *sql.Tx, resolver *usageResolver, table, idCol, nameCol, catalog string, parentID int64, entries []UsageNamedEntry) (int, error) {
	var keep []any
	keep = append(keep, parentID)
	count := 0
	for _, e := range entries {
		cid, nameZh := resolver.ResolveCatalogName(catalog, e.NameZh)
		_, err := tx.Exec(fmt.Sprintf(`
			INSERT INTO %s (usage_pokemon_id, %s, %s, rank, percentage)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(usage_pokemon_id, %s) DO UPDATE SET
			  %s = COALESCE(excluded.%s, %s.%s),
			  rank = excluded.rank,
			  percentage = excluded.percentage
		`, table, idCol, nameCol, nameCol, idCol, idCol, table, idCol),
			parentID, cid, nameZh, e.Rank, e.Percentage)
		if err != nil {
			return 0, err
		}
		keep = append(keep, nameZh)
		count++
	}
	if len(keep) > 1 {
		ph := strings.Repeat("?,", len(keep)-1)
		ph = ph[:len(ph)-1]
		if _, err := tx.Exec(fmt.Sprintf("DELETE FROM %s WHERE usage_pokemon_id = ? AND %s NOT IN (%s)", table, nameCol, ph), keep...); err != nil {
			return 0, err
		}
	}
	return count, nil
}

func upsertUsageNaturesTx(tx *sql.Tx, parentID int64, entries []UsageNamedEntry) (int, error) {
	keep := []any{parentID}
	count := 0
	for _, e := range entries {
		nid := ResolveNatureID(e.NameZh)
		if nid == nil {
			continue
		}
		_, err := tx.Exec(`
			INSERT INTO champions_usage_natures (usage_pokemon_id, nature_id, rank, percentage)
			VALUES (?, ?, ?, ?)
			ON CONFLICT(usage_pokemon_id, nature_id) DO UPDATE SET
			  rank = excluded.rank,
			  percentage = excluded.percentage
		`, parentID, *nid, e.Rank, e.Percentage)
		if err != nil {
			return 0, err
		}
		keep = append(keep, *nid)
		count++
	}
	if len(keep) > 1 {
		ph := strings.Repeat("?,", len(keep)-1)
		ph = ph[:len(ph)-1]
		if _, err := tx.Exec("DELETE FROM champions_usage_natures WHERE usage_pokemon_id = ? AND nature_id NOT IN ("+ph+")", keep...); err != nil {
			return 0, err
		}
	}
	return count, nil
}

func upsertUsagePartnersTx(tx *sql.Tx, resolver *usageResolver, parentID int64, entries []UsagePartnerEntry) (int, error) {
	keep := []any{parentID}
	count := 0
	for _, e := range entries {
		pid, fid := resolver.LookupPartnerPokemonID(tx, e.Slug, e.NameZh)
		_, err := tx.Exec(`
			INSERT INTO champions_usage_partners
			  (usage_pokemon_id, partner_pokemon_id, partner_form_id, partner_slug, rank)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(usage_pokemon_id, partner_slug) DO UPDATE SET
			  partner_pokemon_id = COALESCE(excluded.partner_pokemon_id, champions_usage_partners.partner_pokemon_id),
			  partner_form_id = COALESCE(excluded.partner_form_id, champions_usage_partners.partner_form_id),
			  rank = excluded.rank
		`, parentID, pid, fid, e.Slug, e.Rank)
		if err != nil {
			return 0, err
		}
		keep = append(keep, e.Slug)
		count++
	}
	if len(keep) > 1 {
		ph := strings.Repeat("?,", len(keep)-1)
		ph = ph[:len(ph)-1]
		if _, err := tx.Exec("DELETE FROM champions_usage_partners WHERE usage_pokemon_id = ? AND partner_slug NOT IN ("+ph+")", keep...); err != nil {
			return 0, err
		}
	}
	return count, nil
}

func upsertUsageEVsTx(tx *sql.Tx, parentID int64, entries []UsageEvSpreadEntry) (int, error) {
	keep := make(map[string]bool)
	count := 0
	for _, e := range entries {
		_, err := tx.Exec(`
			INSERT INTO champions_usage_ev_spreads
			  (usage_pokemon_id, rank, percentage, hp, atk, def, sp_atk, sp_def, speed)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(usage_pokemon_id, hp, atk, def, sp_atk, sp_def, speed) DO UPDATE SET
			  rank = excluded.rank,
			  percentage = excluded.percentage
		`, parentID, e.Rank, e.Percentage, e.HP, e.Atk, e.Def, e.SpAtk, e.SpDef, e.Speed)
		if err != nil {
			return 0, err
		}
		keep[fmt.Sprintf("%d|%d|%d|%d|%d|%d", e.HP, e.Atk, e.Def, e.SpAtk, e.SpDef, e.Speed)] = true
		count++
	}
	if len(keep) > 0 {
		rows, err := tx.Query("SELECT id, hp, atk, def, sp_atk, sp_def, speed FROM champions_usage_ev_spreads WHERE usage_pokemon_id = ?", parentID)
		if err != nil {
			return 0, err
		}
		var stale []any
		for rows.Next() {
			var id int64
			var hp, atk, def, spa, spd, spe int
			if err := rows.Scan(&id, &hp, &atk, &def, &spa, &spd, &spe); err == nil {
				k := fmt.Sprintf("%d|%d|%d|%d|%d|%d", hp, atk, def, spa, spd, spe)
				if !keep[k] {
					stale = append(stale, id)
				}
			}
		}
		rows.Close()
		if len(stale) > 0 {
			ph := strings.Repeat("?,", len(stale))
			ph = ph[:len(ph)-1]
			if _, err := tx.Exec("DELETE FROM champions_usage_ev_spreads WHERE id IN ("+ph+")", stale...); err != nil {
				return 0, err
			}
		}
	}
	return count, nil
}

// RelinkUsageRecords backfills missing pokemon/form/move/item/ability IDs in usage tables
// and deduplicates Japanese/Chinese synonym rows.
func RelinkUsageRecords(db *sql.DB) (map[string]int, error) {
	resolver := newUsageResolver(db)
	stats := map[string]int{
		"pokemon":       0,
		"partners":      0,
		"moves":         0,
		"items":         0,
		"abilities":     0,
		"deleted_dupes": 0,
	}

	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// 1. champions_usage_pokemon
	type upRow struct {
		id   int64
		slug string
		pid  sql.NullInt64
		fid  sql.NullInt64
	}
	var upRows []upRow
	q1, err := tx.Query("SELECT id, pokemon_slug, pokemon_id, form_id FROM champions_usage_pokemon")
	if err != nil {
		return nil, err
	}
	for q1.Next() {
		var r upRow
		if err := q1.Scan(&r.id, &r.slug, &r.pid, &r.fid); err == nil {
			upRows = append(upRows, r)
		}
	}
	q1.Close()

	for _, r := range upRows {
		pid, fid := resolver.LookupBySlug(tx, r.slug)
		if pid == nil {
			continue
		}
		samePID := r.pid.Valid && r.pid.Int64 == *pid
		sameFID := (!r.fid.Valid && fid == nil) || (r.fid.Valid && fid != nil && r.fid.Int64 == *fid)
		if !samePID || !sameFID {
			if _, err := tx.Exec("UPDATE champions_usage_pokemon SET pokemon_id = ?, form_id = ? WHERE id = ?", *pid, fid, r.id); err != nil {
				return nil, err
			}
			stats["pokemon"]++
		}
	}

	// 2. champions_usage_partners
	var ptRows []upRow
	q2, err := tx.Query("SELECT id, partner_slug, partner_pokemon_id, partner_form_id FROM champions_usage_partners")
	if err != nil {
		return nil, err
	}
	for q2.Next() {
		var r upRow
		if err := q2.Scan(&r.id, &r.slug, &r.pid, &r.fid); err == nil {
			ptRows = append(ptRows, r)
		}
	}
	q2.Close()

	for _, r := range ptRows {
		pid, fid := resolver.LookupPartnerPokemonID(tx, r.slug, r.slug)
		if pid == nil {
			continue
		}
		samePID := r.pid.Valid && r.pid.Int64 == *pid
		sameFID := (!r.fid.Valid && fid == nil) || (r.fid.Valid && fid != nil && r.fid.Int64 == *fid)
		if !samePID || !sameFID {
			if _, err := tx.Exec("UPDATE champions_usage_partners SET partner_pokemon_id = ?, partner_form_id = ? WHERE id = ?", *pid, fid, r.id); err != nil {
				return nil, err
			}
			stats["partners"]++
		}
	}

	// 3. moves, items, abilities child tables
	for _, spec := range [][4]string{
		{"champions_usage_moves", "move_id", "move_name_zh", "moves"},
		{"champions_usage_items", "item_id", "item_name_zh", "items"},
		{"champions_usage_abilities", "ability_id", "ability_name_zh", "abilities"},
	} {
		upd, del, err := relinkNamedChildTx(tx, resolver, spec[0], spec[1], spec[2], spec[3])
		if err != nil {
			return nil, err
		}
		stats[spec[3]] += upd
		stats["deleted_dupes"] += del
	}

	return stats, tx.Commit()
}

func relinkNamedChildTx(tx *sql.Tx, resolver *usageResolver, table, idCol, nameCol, catalog string) (int, int, error) {
	type cRow struct {
		id       int64
		parentID int64
		refID    sql.NullInt64
		name     string
	}
	var list []cRow
	rows, err := tx.Query(fmt.Sprintf("SELECT id, usage_pokemon_id, %s, %s FROM %s", idCol, nameCol, table))
	if err != nil {
		return 0, 0, err
	}
	for rows.Next() {
		var r cRow
		if err := rows.Scan(&r.id, &r.parentID, &r.refID, &r.name); err == nil {
			list = append(list, r)
		}
	}
	rows.Close()

	updated, deleted := 0, 0
	for _, r := range list {
		newID, newZh := resolver.ResolveCatalogName(catalog, r.name)
		if newID == nil {
			continue
		}
		if r.refID.Valid && r.refID.Int64 == *newID && newZh == r.name {
			continue
		}
		if newZh != r.name {
			var conflictID int64
			err := tx.QueryRow(
				fmt.Sprintf("SELECT id FROM %s WHERE usage_pokemon_id = ? AND %s = ? AND id != ?", table, nameCol),
				r.parentID, newZh, r.id,
			).Scan(&conflictID)
			if err == nil {
				if _, err := tx.Exec(fmt.Sprintf("DELETE FROM %s WHERE id = ?", table), r.id); err != nil {
					return 0, 0, err
				}
				deleted++
				continue
			}
		}
		if _, err := tx.Exec(fmt.Sprintf("UPDATE %s SET %s = ?, %s = ? WHERE id = ?", table, idCol, nameCol), *newID, newZh, r.id); err != nil {
			return 0, 0, err
		}
		updated++
	}
	return updated, deleted, nil
}
