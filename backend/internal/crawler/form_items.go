package crawler

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// FormItemBinding represents a required held-item binding for a Pokemon form.
type FormItemBinding struct {
	PokemonNameZh string `json:"pokemonNameZh"`
	FormNameZh    string `json:"formNameZh"`
	ItemNameZh    string `json:"itemNameZh"`
	FormType      string `json:"formType"`
	Source        string `json:"source"`
}

// FormItemApplyResult summarizes applying form-item bindings to PostgreSQL.
type FormItemApplyResult struct {
	Bindings     int               `json:"bindings"`
	Derived      int               `json:"derived"`
	Matched      int               `json:"matched"`
	Updated      int               `json:"updated"`
	Unchanged    int               `json:"unchanged"`
	DryRun       bool              `json:"dryRun"`
	MissingItems []FormItemBinding `json:"missing_items"`
	MissingForms []FormItemBinding `json:"missing_forms"`
}

var (
	reMegaStoneText = regexp.MustCompile(`(.{2,6}?)进化石([XYZ])?`)
	megaNoItemSet   = map[string]bool{
		"烈空坐|超级烈空坐": true,
	}
)

func textKey(s string) string {
	s = ToSimplified(NormalizeNFKC(s))
	s = reWhitespace.ReplaceAllString(s, "")
	return strings.ToLower(s)
}

func dedupeBindings(bindings []FormItemBinding) []FormItemBinding {
	seen := make(map[string]bool)
	var out []FormItemBinding
	for _, b := range bindings {
		key := textKey(b.PokemonNameZh) + "|" + textKey(b.FormNameZh) + "|" + textKey(b.ItemNameZh)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, b)
	}
	return out
}

// ExtractMegaBindings parses Mega Stone bindings from 52Poké 超级进化 page.
func ExtractMegaBindings(html, sourceURL string) []FormItemBinding {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil
	}
	var bindings []FormItemBinding

	doc.Find("table.Pokemon").Each(func(_ int, table *goquery.Selection) {
		var headers []string
		table.Find("th").Each(func(_ int, th *goquery.Selection) {
			headers = append(headers, ToSimplified(CleanInlineText(th.Text())))
		})
		pokeCol, itemCol, formCol := -1, -1, -1
		for i, h := range headers {
			switch {
			case strings.Contains(h, "宝可梦") || strings.Contains(h, "名称"):
				pokeCol = i
			case strings.Contains(h, "进化石") || strings.Contains(h, "道具"):
				itemCol = i
			case strings.Contains(h, "超级进化") || strings.Contains(h, "形态"):
				formCol = i
			}
		}
		if itemCol == -1 {
			return
		}
		maxCol := itemCol
		if pokeCol > maxCol {
			maxCol = pokeCol
		}
		table.Find("tr").Each(func(_ int, tr *goquery.Selection) {
			cells := tr.Find("td, th")
			if cells.Length() <= maxCol {
				return
			}
			var pokeName, itemName, formName string
			if pokeCol >= 0 {
				pokeName = ToSimplified(CleanInlineText(cells.Eq(pokeCol).Text()))
			}
			if itemCol >= 0 {
				itemName = ToSimplified(CleanInlineText(cells.Eq(itemCol).Text()))
			}
			if formCol >= 0 && formCol < cells.Length() {
				formName = ToSimplified(CleanInlineText(cells.Eq(formCol).Text()))
			}
			if pokeName == "" || itemName == "" {
				return
			}
			if formName == "" {
				formName = "超级" + pokeName
			}
			bindings = append(bindings, FormItemBinding{
				PokemonNameZh: pokeName,
				FormNameZh:    formName,
				ItemNameZh:    itemName,
				FormType:      "mega",
				Source:        sourceURL,
			})
		})
	})

	if len(bindings) == 0 {
		text := ToSimplified(doc.Text())
		seen := make(map[string]bool)
		for _, m := range reMegaStoneText.FindAllStringSubmatch(text, -1) {
			poke := strings.TrimSpace(m[1])
			suffix := m[2]
			item := poke + "进化石" + suffix
			form := "超级" + poke + suffix
			k := poke + "|" + form + "|" + item
			if seen[k] {
				continue
			}
			seen[k] = true
			bindings = append(bindings, FormItemBinding{
				PokemonNameZh: poke,
				FormNameZh:    form,
				ItemNameZh:    item,
				FormType:      "mega",
				Source:        sourceURL,
			})
		}
	}
	return bindings
}

// ExtractPrimalBindings extracts Primal Orb bindings.
func ExtractPrimalBindings(html, sourceURL string) []FormItemBinding {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil
	}
	text := ToSimplified(doc.Text())
	var out []FormItemBinding
	if strings.Contains(text, "靛蓝色宝珠") || strings.Contains(text, "蓝色宝珠") {
		out = append(out, FormItemBinding{"盖欧卡", "原始盖欧卡", "靛蓝色宝珠", "primal", sourceURL})
	}
	if strings.Contains(text, "深红色宝珠") || strings.Contains(text, "红色宝珠") {
		out = append(out, FormItemBinding{"固拉多", "原始固拉多", "朱红色宝珠", "primal", sourceURL})
	}
	return out
}

// ExtractSilvallyBindings extracts Memory item bindings for Silvally.
func ExtractSilvallyBindings(html, sourceURL string) []FormItemBinding {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil
	}
	text := ToSimplified(doc.Text())
	memories := []string{
		"火焰", "水流", "电击", "青草", "冰冻", "格斗", "毒击", "大地", "飞翔",
		"精神", "虫蛀", "岩石", "幽灵", "龙之", "恶之", "钢铁", "妖精",
	}
	var out []FormItemBinding
	for _, m := range memories {
		item := m + "记忆碟"
		if strings.Contains(text, item) || strings.Contains(text, m+"记忆") {
			out = append(out, FormItemBinding{"银伴战兽", m + "驾驭形态", item, "memory", sourceURL})
		}
	}
	return out
}

// ExtractArceusBindings extracts Plate item bindings for Arceus.
func ExtractArceusBindings(html, sourceURL string) []FormItemBinding {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil
	}
	text := ToSimplified(doc.Text())
	plates := [][2]string{
		{"火焰石板", "火焰石板形态"}, {"水滴石板", "水滴石板形态"}, {"雷电石板", "雷电石板形态"},
		{"碧绿石板", "碧绿石板形态"}, {"冰柱石板", "冰柱石板形态"}, {"拳头石板", "拳头石板形态"},
		{"剧毒石板", "剧毒石板形态"}, {"大地石板", "大地石板形态"}, {"青空石板", "青空石板形态"},
		{"神奇石板", "神奇石板形态"}, {"玉虫石板", "玉虫石板形态"}, {"岩石石板", "岩石石板形态"},
		{"妖怪石板", "妖怪石板形态"}, {"龙之石板", "龙之石板形态"}, {"恶颜石板", "恶颜石板形态"},
		{"钢铁石板", "钢铁石板形态"}, {"妖精石板", "妖精石板形态"},
	}
	var out []FormItemBinding
	for _, p := range plates {
		if strings.Contains(text, p[0]) {
			out = append(out, FormItemBinding{"阿尔宙斯", p[1], p[0], "plate", sourceURL})
		}
	}
	return out
}

// ExtractGenesectBindings extracts Drive item bindings for Genesect.
func ExtractGenesectBindings(html, sourceURL string) []FormItemBinding {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil
	}
	text := ToSimplified(doc.Text())
	drives := [][2]string{
		{"火烧卡带", "火烧驱动形态"}, {"闪电卡带", "闪电驱动形态"},
		{"冰冻卡带", "冰冻驱动形态"}, {"水流卡带", "水流驱动形态"},
	}
	var out []FormItemBinding
	for _, d := range drives {
		if strings.Contains(text, d[0]) {
			out = append(out, FormItemBinding{"盖诺赛克特", d[1], d[0], "drive", sourceURL})
		}
	}
	return out
}

// ExtractAllFormItemBindings extracts form-item bindings from the 5 wiki pages.
func ExtractAllFormItemBindings(fetcher *PageFetcher, rawDir string) []FormItemBinding {
	pages := []struct {
		key string
		url string
		fn  func(string, string) []FormItemBinding
	}{
		{"mega_evolution", MegaEvolutionPageURL, ExtractMegaBindings},
		{"primal_reversion", PrimalReversionPageURL, ExtractPrimalBindings},
		{"silvally", SilvallyPageURL, ExtractSilvallyBindings},
		{"arceus", ArceusPageURL, ExtractArceusBindings},
		{"genesect", GenesectPageURL, ExtractGenesectBindings},
	}

	var all []FormItemBinding
	for _, p := range pages {
		var page *RawPage
		if fetcher != nil {
			var err error
			page, err = fetcher.LoadOrFetch(p.key, p.url)
			if err != nil {
				fmt.Printf("  [warn] fetch failed: %s (%v)\n", p.url, err)
				continue
			}
		} else if rawDir != "" {
			if data, err := os.ReadFile(filepath.Join(rawDir, p.key+".json")); err == nil {
				var rp RawPage
				if json.Unmarshal(data, &rp) == nil {
					page = &rp
				}
			}
		}
		if page != nil {
			bindings := p.fn(page.HTML, page.URL)
			all = append(all, bindings...)
			fmt.Printf("  ✓ %s: %d bindings\n", p.key, len(bindings))
		}
	}
	return all
}

// DeriveFormItemBindingsFromDB derives Mega/Primal required item bindings from pokemon_forms.
func DeriveFormItemBindingsFromDB(db *sql.DB) ([]FormItemBinding, error) {
	type pokeMeta struct {
		nameZh    string
		dexNumber int
	}
	pokeByID := make(map[int64]pokeMeta)
	pRows, err := db.Query("SELECT id, name_zh FROM pokemon")
	if err != nil {
		return nil, err
	}
	for pRows.Next() {
		var id int64
		var m pokeMeta
		if err := pRows.Scan(&id, &m.nameZh); err != nil {
			pRows.Close()
			return nil, err
		}
		m.dexNumber = int(id)
		pokeByID[id] = m
	}
	pRows.Close()
	if err := pRows.Err(); err != nil {
		return nil, err
	}

	rows, err := db.Query(`
		SELECT id, pokemon_id, name_zh, COALESCE(display_name_zh, ''), form_type, form_category, sort_order
		FROM pokemon_forms
		WHERE is_default = 0
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type formEntry struct {
		id          int64
		dexNumber   int
		sortOrder   int
		pokeName    string
		formName    string
		displayName string
		formType    string
		formCat     string
	}
	var entries []formEntry
	for rows.Next() {
		var e formEntry
		var pid int64
		if err := rows.Scan(&e.id, &pid, &e.formName, &e.displayName, &e.formType, &e.formCat, &e.sortOrder); err != nil {
			return nil, err
		}
		pm, ok := pokeByID[pid]
		if !ok {
			continue
		}
		e.pokeName = pm.nameZh
		e.dexNumber = pm.dexNumber
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].dexNumber != entries[j].dexNumber {
			return entries[i].dexNumber < entries[j].dexNumber
		}
		if entries[i].sortOrder != entries[j].sortOrder {
			return entries[i].sortOrder < entries[j].sortOrder
		}
		return entries[i].id < entries[j].id
	})

	var bindings []FormItemBinding
	for _, e := range entries {
		label := e.displayName
		if label == "" {
			label = e.formName
		}
		item := deriveRequiredItemName(e.pokeName, label, e.formType, e.formCat)
		if item == "" {
			continue
		}
		ft := e.formType
		if ft == "" {
			ft = e.formCat
		}
		if ft == "" {
			ft = "alternate"
		}
		bindings = append(bindings, FormItemBinding{
			PokemonNameZh: e.pokeName,
			FormNameZh:    label,
			ItemNameZh:    item,
			FormType:      ft,
			Source:        "database:pokemon_forms",
		})
	}
	return bindings, rows.Err()
}

func deriveRequiredItemName(pokeName, formName, formType, formCat string) string {
	if megaNoItemSet[pokeName+"|"+formName] {
		return ""
	}
	normType := strings.ToLower(NormalizeNFKC(formType))
	normCat := strings.ToLower(NormalizeNFKC(formCat))
	normForm := NormalizeNFKC(formName)

	isMega := normCat == "mega" || strings.Contains(normType, "mega") || strings.HasPrefix(normForm, "超级")
	if isMega {
		suffix := ""
		switch {
		case strings.HasSuffix(normType, "-x") || strings.HasSuffix(normForm, "X"):
			suffix = "Ｘ"
		case strings.HasSuffix(normType, "-y") || strings.HasSuffix(normForm, "Y"):
			suffix = "Ｙ"
		case strings.HasSuffix(normType, "-z") || strings.HasSuffix(normForm, "Z"):
			suffix = "Ｚ"
		}
		return pokeName + "进化石" + suffix
	}

	isPrimal := normType == "primal" || strings.HasPrefix(normForm, "原始")
	if isPrimal && pokeName == "盖欧卡" {
		return "靛蓝色宝珠"
	}
	if isPrimal && pokeName == "固拉多" {
		return "朱红色宝珠"
	}
	return ""
}

// CollectFormItemBindings combines derived DB bindings with wiki bindings and deduplicates.
func CollectFormItemBindings(db *sql.DB, wikiBindings []FormItemBinding, includeDerived bool) ([]FormItemBinding, int, error) {
	var all []FormItemBinding
	derivedCount := 0
	if includeDerived {
		derived, err := DeriveFormItemBindingsFromDB(db)
		if err != nil {
			return nil, 0, err
		}
		derivedCount = len(derived)
		all = append(all, derived...)
	}
	all = append(all, wikiBindings...)
	return dedupeBindings(all), derivedCount, nil
}

// ApplyFormItemBindings writes matched pokemon_forms.required_item_id values.
func ApplyFormItemBindings(db *sql.DB, wikiBindings []FormItemBinding, dryRun, includeDerived bool) (*FormItemApplyResult, error) {
	allBindings, derivedCount, err := CollectFormItemBindings(db, wikiBindings, includeDerived)
	if err != nil {
		return nil, err
	}

	itemByName := make(map[string]int64)
	iRows, err := db.Query("SELECT id, name_zh FROM items")
	if err != nil {
		return nil, err
	}
	for iRows.Next() {
		var id int64
		var name string
		if err := iRows.Scan(&id, &name); err == nil {
			itemByName[textKey(name)] = id
		}
	}
	iRows.Close()

	pokeNames := make(map[int64]string)
	pRows, err := db.Query("SELECT id, name_zh FROM pokemon")
	if err != nil {
		return nil, err
	}
	for pRows.Next() {
		var pid int64
		var pName string
		if err := pRows.Scan(&pid, &pName); err == nil {
			pokeNames[pid] = pName
		}
	}
	pRows.Close()

	type formRec struct {
		id             int64
		requiredItemID sql.NullInt64
	}
	formByName := make(map[string][]formRec)
	fRows, err := db.Query(`
		SELECT id, pokemon_id, name_zh, COALESCE(display_name_zh, ''), required_item_id
		FROM pokemon_forms
	`)
	if err != nil {
		return nil, err
	}
	for fRows.Next() {
		var id, pid int64
		var fName, dName string
		var reqID sql.NullInt64
		if err := fRows.Scan(&id, &pid, &fName, &dName, &reqID); err == nil {
			pName, ok := pokeNames[pid]
			if !ok {
				continue
			}
			rec := formRec{id: id, requiredItemID: reqID}
			k1 := textKey(pName) + "|" + textKey(fName)
			formByName[k1] = append(formByName[k1], rec)
			if dName != "" {
				k2 := textKey(pName) + "|" + textKey(dName)
				formByName[k2] = append(formByName[k2], rec)
			}
		}
	}
	fRows.Close()

	res := &FormItemApplyResult{
		Bindings: len(allBindings),
		Derived:  derivedCount,
		DryRun:   dryRun,
	}

	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	for _, b := range allBindings {
		itemID, ok := itemByName[textKey(b.ItemNameZh)]
		if !ok {
			res.MissingItems = append(res.MissingItems, b)
			continue
		}
		fk := textKey(b.PokemonNameZh) + "|" + textKey(b.FormNameZh)
		matches := formByName[fk]
		if len(matches) == 0 {
			res.MissingForms = append(res.MissingForms, b)
			continue
		}
		form := matches[0]
		res.Matched++
		if form.requiredItemID.Valid && form.requiredItemID.Int64 == itemID {
			res.Unchanged++
			continue
		}
		if dryRun {
			continue
		}
		if _, err := tx.Exec("UPDATE pokemon_forms SET required_item_id = ? WHERE id = ?", itemID, form.id); err != nil {
			return nil, err
		}
		res.Updated++
	}

	if !dryRun {
		if err := tx.Commit(); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// BindingsToJSON renders form-item bindings as pretty JSON.
func BindingsToJSON(bindings []FormItemBinding) string {
	b, _ := json.MarshalIndent(bindings, "", "  ")
	return string(b)
}

// BindingsToSQL renders form-item bindings as SQL UPDATE statements.
func BindingsToSQL(bindings []FormItemBinding) string {
	var lines []string
	lines = append(lines, "-- 形态绑定道具（爬虫自动提取）", "BEGIN TRANSACTION;", "")
	esc := func(s string) string { return strings.ReplaceAll(s, "'", "''") }
	for _, b := range bindings {
		lines = append(lines, fmt.Sprintf(
			"UPDATE pokemon_forms SET required_item_id = (SELECT id FROM items WHERE name_zh = '%s' LIMIT 1) "+
				"WHERE id = (SELECT pf.id FROM pokemon_forms pf JOIN pokemon p ON p.id = pf.pokemon_id "+
				"WHERE p.name_zh = '%s' AND (pf.name_zh = '%s' OR pf.display_name_zh = '%s') LIMIT 1);",
			esc(b.ItemNameZh), esc(b.PokemonNameZh), esc(b.FormNameZh), esc(b.FormNameZh),
		))
	}
	lines = append(lines, "", "COMMIT;")
	return strings.Join(lines, "\n")
}
