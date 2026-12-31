package crawler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

var testSchemaSeq atomic.Int64

func withSearchPath(baseDSN, schemaName string) string {
	lower := strings.ToLower(strings.TrimSpace(baseDSN))
	if strings.HasPrefix(lower, "postgres://") || strings.HasPrefix(lower, "postgresql://") {
		if u, err := url.Parse(baseDSN); err == nil {
			q := u.Query()
			q.Set("search_path", schemaName)
			u.RawQuery = q.Encode()
			return u.String()
		}
	}
	return baseDSN + " search_path=" + schemaName
}

// openEmptyTestSchema creates an isolated temporary PostgreSQL schema in TEST_DATABASE_URL / DATABASE_URL
// so crawler write tests never touch the shared `public` schema, and drops it on test cleanup.
func openEmptyTestSchema(t *testing.T) *sql.DB {
	t.Helper()
	baseURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if baseURL == "" {
		baseURL = strings.TrimSpace(os.Getenv("DATABASE_URL"))
	}
	if baseURL == "" {
		t.Skip("set TEST_DATABASE_URL or DATABASE_URL to run PostgreSQL crawler DB tests")
	}

	adminDB, err := OpenDB(baseURL)
	if err != nil {
		t.Fatalf("open postgres admin db: %v", err)
	}
	schemaName := fmt.Sprintf("_test_crawler_%d_%d_%d", os.Getpid(), time.Now().UnixNano(), testSchemaSeq.Add(1))
	if _, err := adminDB.Exec("CREATE SCHEMA " + schemaName); err != nil {
		_ = adminDB.Close()
		t.Fatalf("create isolated test schema %s: %v", schemaName, err)
	}
	t.Cleanup(func() {
		_, _ = adminDB.Exec("DROP SCHEMA IF EXISTS " + schemaName + " CASCADE")
		_ = adminDB.Close()
	})

	db, err := OpenDB(withSearchPath(baseURL, schemaName))
	if err != nil {
		t.Fatalf("open isolated test schema %s: %v", schemaName, err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// openTestDBFromSchema initializes an isolated temporary PostgreSQL schema directly from
// backend/schema/schema.postgres.sql (the sole DDL source of truth).
func openTestDBFromSchema(t *testing.T) *sql.DB {
	t.Helper()
	db := openEmptyTestSchema(t)

	schemaPath := filepath.Join("..", "..", "schema", "schema.postgres.sql")
	ddl, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatalf("read %s: %v", schemaPath, err)
	}
	if _, err := db.Exec(string(ddl)); err != nil {
		t.Fatalf("exec %s: %v", schemaPath, err)
	}
	return db
}

// --- Champions Parser Tests (ported from test_champions_parser.py) ---

const cardHTML = `
<div class="mw-parser-output">
  <h2>赛制M-C</h2>
  <table>
    <tr><th>赛制M-C</th></tr>
    <tr><th>期间</th><td>2026年9月9日 ~ 2026年12月2日9:59</td></tr>
  </table>
  <div class="roundy mw-collapsible">
    <div>可以使用的宝可梦</div>
    <div class="roundy">
      <a title="妙蛙花"><span class="sprite-pm sprite-icon sprite-icon-0003" title="妙蛙花"></span></a>
      <span><a title="妙蛙花">妙蛙花</a></span>
    </div>
    <div class="roundy">
      <a title="雷丘"><span class="sprite-pm sprite-icon sprite-icon-0026A" title="雷丘"></span></a>
      <span><a title="雷丘">雷丘</a><br /><small>阿罗拉的样子</small></span>
    </div>
    <div class="roundy">
      <a title="肯泰罗"><span class="sprite-pm sprite-icon sprite-icon-0128" title="肯泰罗"></span></a>
      <span><a title="肯泰罗">肯泰罗</a><br /><small>帕底亚斗战种</small></span>
    </div>
  </div>
  <div class="roundy mw-collapsible">
    <div>可以使用的超级进化宝可梦</div>
    <div class="roundy">
      <a title="喷火龙"><span class="sprite-pm sprite-icon sprite-icon-0006MX" title="喷火龙"></span></a>
      <span><a title="喷火龙">喷火龙</a><br /><small>超级进化Ｘ</small></span>
    </div>
    <div class="roundy">
      <a title="阿勃梭鲁"><span class="sprite-pm sprite-icon sprite-icon-0359" title="阿勃梭鲁"></span></a>
      <span><a title="阿勃梭鲁">阿勃梭鲁</a><br /><small>超级进化Z</small></span>
    </div>
  </div>
</div>
`

const mspHTML = `
<div class="mw-parser-output">
  <h2>赛制M-A</h2>
  <table>
    <tr><th>赛制M-A</th></tr>
    <tr><th>期间</th><td>2026年4月8日 ~ 2026年6月17日9:59</td></tr>
  </table>
  <div>
    <span data-msp="0003\妙蛙花,0026A\雷丘"></span>
  </div>
</div>
`

func TestChampionsRegulationParser(t *testing.T) {
	regs := ParseChampionsRegulationsPage(cardHTML)
	if len(regs) != 1 {
		t.Fatalf("expected 1 regulation, got %d", len(regs))
	}
	if len(regs[0].Pokemon) != 5 {
		t.Fatalf("expected 5 pokemon, got %d", len(regs[0].Pokemon))
	}

	byKey := map[string]ChampionsPokemonEntry{}
	for _, p := range regs[0].Pokemon {
		byKey[p.MSPCode+"|"+p.NameZh] = p
	}

	venusaur, ok := byKey["0003|妙蛙花"]
	if !ok || venusaur.FormCode != "" {
		t.Errorf("venusaur mismatch: %+v", venusaur)
	}
	alolan, ok := byKey["0026A|雷丘（阿罗拉的样子）"]
	if !ok || alolan.FormCode != "A" || alolan.DexNumber == nil || *alolan.DexNumber != 26 {
		t.Errorf("alolan raichu mismatch: %+v", alolan)
	}
	paldea, ok := byKey["0128|肯泰罗（帕底亚斗战种）"]
	if !ok {
		t.Errorf("paldea tauros missing")
	}
	megaX, ok := byKey["0006MX|喷火龙（超级进化X）"]
	if !ok || megaX.FormCode != "MX" {
		t.Errorf("mega charizard X mismatch: %+v", megaX)
	}
	megaZ, ok := byKey["0359|阿勃梭鲁（超级进化Z）"]
	if !ok {
		t.Errorf("mega absol Z missing: %+v", regs[0].Pokemon)
	}
	_ = paldea
	_ = megaZ
}

func TestChampionsMSPBackfill(t *testing.T) {
	regs := ParseChampionsRegulationsPage(mspHTML)
	if len(regs) != 1 || len(regs[0].Pokemon) != 2 {
		t.Fatalf("unexpected msp parse result: %+v", regs)
	}
	if regs[0].Pokemon[0].MSPCode != "0003" || regs[0].Pokemon[1].MSPCode != "0026A" || regs[0].Pokemon[1].NameZh != "雷丘" {
		t.Errorf("unexpected msp entries: %+v", regs[0].Pokemon)
	}
}

func TestInferMegaZFormType(t *testing.T) {
	if got := InferFormTypeFromLabel("阿勃梭鲁（超级进化Z）"); got != "mega-z" {
		t.Errorf("expected mega-z, got %q", got)
	}
	if got := InferFormTypeFromLabel("喷火龙（超级进化Ｘ）"); got != "mega-x" {
		t.Errorf("expected mega-x, got %q", got)
	}
}

func TestResolveFormNameEnSpecialSpecies(t *testing.T) {
	if got := ResolveFormNameEn("Indeedee", "雌性的样子", false, "", "female", "alternate"); got != "Indeedee-F" {
		t.Errorf("expected Indeedee-F, got %q", got)
	}
	if got := ResolveFormNameEn("Oinkologne", "雌性的样子", false, "", "female", "alternate"); got != "Oinkologne-F" {
		t.Errorf("expected Oinkologne-F, got %q", got)
	}
	if got := ResolveFormNameEn("Minior", "小陨星", true, "", "default", "default"); got != "Minior-Meteor" {
		t.Errorf("expected Minior-Meteor, got %q", got)
	}
	if got := ResolveFormNameEn("Minior", "核心", false, "", "core", "alternate"); got != "Minior" {
		t.Errorf("expected Minior for core form, got %q", got)
	}
}

func TestScoreFormStatTabMatch(t *testing.T) {
	// Primal Reversion
	if scoreFormStatTabMatch("原始盖欧卡", "原始回归") <= 0 {
		t.Errorf("expected 原始盖欧卡 to match 原始回归")
	}
	if scoreFormStatTabMatch("原始固拉多", "原始回归") <= 0 {
		t.Errorf("expected 原始固拉多 to match 原始回归")
	}
	// Rotom slash-separated tab
	for _, form := range []string{"加热洛托姆", "清洗洛托姆", "结冰洛托姆", "旋转洛托姆", "切割洛托姆"} {
		if scoreFormStatTabMatch(form, "加热／清洗／结冰／旋转／切割洛托姆") <= 0 {
			t.Errorf("expected %s to match Rotom combined stat tab", form)
		}
	}
	// Galarian Darmanitan Zen Mode must NOT match Unova Zen Mode or Galarian Standard Mode
	if scoreFormStatTabMatch("伽勒尔的样子达摩模式", "达摩模式") != 0 {
		t.Errorf("Galarian Zen Mode must not match Unova Zen Mode tab")
	}
	if scoreFormStatTabMatch("伽勒尔的样子达摩模式", "伽勒尔的样子") != 0 {
		t.Errorf("Galarian Zen Mode must not match Galarian Standard tab")
	}
	if scoreFormStatTabMatch("伽勒尔的样子达摩模式", "伽勒尔的样子(达摩模式)") <= 0 {
		t.Errorf("expected Galarian Zen Mode to match 伽勒尔的样子(达摩模式)")
	}
	if scoreFormStatTabMatch("伽勒尔的样子普通模式", "伽勒尔的样子(达摩模式)") != 0 {
		t.Errorf("Galarian Standard Mode must not match Galarian Zen Mode tab")
	}
	// Ash-Greninja & Eiscue Noice
	if scoreFormStatTabMatch("牵绊变身", "小智版") <= 0 {
		t.Errorf("expected 牵绊变身 to match 小智版")
	}
	if scoreFormStatTabMatch("解冻头", "解冻形态") <= 0 {
		t.Errorf("expected 解冻头 to match 解冻形态")
	}
}

// --- Pokechamdb Snapshot Tests (ported from test_pokechamdb_snapshot.py) ---

func TestPokechamdbSnapshotParser(t *testing.T) {
	rankingJSON, _ := json.Marshal(map[string]any{
		"seasonId": "M-6",
		"format":   "double",
		"entries": []map[string]any{
			{"rank": 1, "pokemonJa": "ゴリランダー", "pokemonSlug": "rillaboom"},
			{"rank": 2, "pokemonJa": "オオニューラ", "pokemonSlug": "sneasler"},
		},
	})
	entries := ParseUsageList(string(rankingJSON))
	if len(entries) != 2 || entries[0].Slug != "rillaboom" || entries[0].Rank != 1 || entries[0].NameJa != "ゴリランダー" {
		t.Fatalf("unexpected ranking parse: %+v", entries)
	}

	detailJSON, _ := json.Marshal(map[string]any{
		"slug": "rillaboom",
		"variants": map[string]any{
			"M-6:double": map[string]any{
				"seasonId":  "M-6",
				"format":    "double",
				"rank":      1,
				"moves":     []map[string]any{{"rank": 1, "percentage": 97.9, "name": "グラススライダー"}},
				"items":     []map[string]any{{"rank": 1, "percentage": 54.1, "name": "きせきのタネ"}},
				"abilities": []map[string]any{{"rank": 1, "percentage": 99.9, "name": "グラスメイカー"}},
				"natures":   []map[string]any{{"rank": 1, "percentage": 86.6, "name": "いじっぱり"}},
				"evs": []map[string]any{{
					"hp": 32, "atk": 32, "def": 0, "rank": 1, "spAtk": 0, "spDef": 2, "speed": 0, "percentage": 10.3,
				}},
				"partners": []map[string]any{{"rank": 1, "percentage": 0, "name": "ボーマンダ"}},
			},
		},
	})

	detail := ParseUsageDetail(string(detailJSON), "rillaboom", "M-6", "double", map[string]string{"ボーマンダ": "salamence"})
	if len(detail.Moves) != 1 || detail.Moves[0].Name != "グラススライダー" {
		t.Errorf("unexpected moves: %+v", detail.Moves)
	}
	if len(detail.EvSpreads) != 1 || detail.EvSpreads[0].HP != 32 || detail.EvSpreads[0].SpDef != 2 {
		t.Errorf("unexpected evs: %+v", detail.EvSpreads)
	}
	if len(detail.Partners) != 1 || detail.Partners[0].Slug != "salamence" {
		t.Errorf("unexpected partners: %+v", detail.Partners)
	}

	missing := ParseUsageDetail(string(detailJSON), "rillaboom", "M-3", "double", nil)
	if len(missing.Moves) != 0 || len(missing.Partners) != 0 {
		t.Errorf("expected empty detail for missing variant, got %+v", missing)
	}
}

// --- OpenCC + Form Name Protection Tests ---

func TestTextAndOpenCC(t *testing.T) {
	if got := ToSimplified("噴火龍（超級進化Ｘ）"); !strings.Contains(got, "喷火龙") || !strings.Contains(got, "超级进化X") {
		t.Errorf("ToSimplified unexpected: %q", got)
	}
	if got := NormalizeTypeName("超能属性"); got != "超能力" {
		t.Errorf("NormalizeTypeName expected 超能力, got %q", got)
	}
}

func TestGeneration10PlusParsing(t *testing.T) {
	if got := InferGenerationFromDex(1025); got != 9 {
		t.Errorf("InferGenerationFromDex(1025) = %d, want 9", got)
	}
	if got := InferGenerationFromDex(1026); got != 10 {
		t.Errorf("InferGenerationFromDex(1026) = %d, want 10", got)
	}

	for _, tc := range []struct {
		text string
		want int
	}{
		{"第十世代", 10},
		{"第十一世代", 11},
		{"第10世代", 10},
		{"Gen 10", 10},
		{"Pokémon Champions", 99},
		{"宝可梦冠军", 99},
	} {
		got := ParseGenerationFromText(tc.text)
		if got == nil || *got != tc.want {
			t.Errorf("ParseGenerationFromText(%q) = %v, want %d", tc.text, got, tc.want)
		}
	}

	if g, gv, ok := DetectGenerationMarker("第十世代"); !ok || g != 10 || gv != "" {
		t.Errorf("DetectGenerationMarker(第十世代) = (%d,%q,%v), want (10,\"\",true)", g, gv, ok)
	}

	changes := ExtractAbilityChanges(`第十世代</a>前特性为<a title="飘浮（特性）">飘浮</a>。`)
	if len(changes) != 1 || changes[0].BeforeGeneration != 10 || changes[0].Ability != "飘浮" {
		t.Errorf("ExtractAbilityChanges(Gen10) = %+v", changes)
	}

	listHTML := `<table><tr><td>#1026</td><td><a href="/wiki/%E6%96%B0%E5%AE%9D%E5%8F%AF%E6%A2%A6">新宝可梦</a></td><td>シンポケ</td><td>Newmon</td></tr></table>`
	seeds := ParsePokemonListPage(listHTML)
	if len(seeds) != 1 || seeds[0].DexNumber != 1026 || len(seeds[0].Generations) != 1 || seeds[0].Generations[0] != 10 {
		t.Errorf("ParsePokemonListPage(#1026) = %+v, want Generations=[10]", seeds)
	}
}

func TestParseAbilityListPageUnnumberedAndGen10(t *testing.T) {
	html := `
	<div class="mw-parser-output">
	  <h2>第九世代</h2>
	  <table>
	    <tr><th>编号</th><th>中文名</th><th>日文名</th><th>英文名</th><th>说明</th></tr>
	    <tr><td>310</td><td><a href="/wiki/毒锁链（特性）">毒锁链</a></td><td>どくのくさり</td><td>Toxic Chain</td><td>使对手陷入剧毒。</td></tr>
	  </table>
	  <h2>第十世代</h2>
	  <table>
	    <tr><th>编号</th><th>中文名</th><th>日文名</th><th>英文名</th><th>说明</th></tr>
	    <tr><td>320</td><td><a href="/wiki/新风（特性）">新风</a></td><td>しんぷう</td><td>New Gale</td><td>第十世代新特性。</td></tr>
	  </table>
	  <h2>Pokémon Champions</h2>
	  <table>
	    <tr><th>编号</th><th>中文名</th><th>日文名</th><th>英文名</th><th>说明</th></tr>
	    <tr><td>—</td><td><a href="/wiki/冠军之力（特性）">冠军之力</a></td><td>チャンピオンパワー</td><td>Champion Power</td><td>Champions专属新特性。</td></tr>
	  </table>
	  <h3>宝可梦冠军补充</h3>
	  <table>
	    <tr><th>中文名</th><th>英文名</th><th>说明</th></tr>
	    <tr><td><a href="/wiki/无编号特性（特性）">无编号特性</a></td><td>Unnumbered Trait</td><td>无编号列也应保留。</td></tr>
	  </table>
	</div>`

	seeds := ParseAbilityListPage(html)
	if len(seeds) != 4 {
		t.Fatalf("expected 4 abilities, got %d: %+v", len(seeds), seeds)
	}

	byName := make(map[string]AbilitySeed, len(seeds))
	for _, s := range seeds {
		byName[s.NameZh] = s
	}

	if s := byName["毒锁链"]; s.Number == nil || *s.Number != 310 || s.IntroducedGeneration == nil || *s.IntroducedGeneration != 9 {
		t.Errorf("unexpected Gen9 ability: %+v", s)
	}
	if s := byName["新风"]; s.Number == nil || *s.Number != 320 || s.IntroducedGeneration == nil || *s.IntroducedGeneration != 10 {
		t.Errorf("unexpected Gen10 ability: %+v", s)
	}
	if s := byName["冠军之力"]; s.Number != nil || s.IntroducedGeneration == nil || *s.IntroducedGeneration != 99 || s.NameEn != "Champion Power" {
		t.Errorf("expected unnumbered Champions ability (Number=nil, Gen=99), got %+v", s)
	}
	if s := byName["无编号特性"]; s.Number != nil || s.IntroducedGeneration == nil || *s.IntroducedGeneration != 99 {
		t.Errorf("expected no-number-column Champions ability (Number=nil, Gen=99), got %+v", s)
	}
}

func TestNormalizePokemonDetailPageMegaDoesNotInheritBaseAbilities(t *testing.T) {
	html := `
	<div class="mw-parser-output">
	  <table>
	    <tr>
	      <th class="_toggler_show-form1 bgl-电">雷丘</th>
	      <th class="_toggler_show-form2 bgl-电">超级雷丘X</th>
	      <th class="_toggler_show-form3 bgl-电">外观异色形态</th>
	    </tr>
	  </table>
	  <div class="_toggle form1">
	    <table class="fulltable">
	      <tr><td><a title="特性">特性</a>
	        <table class="bgwhite">
	          <tr><td><a title="静电（特性）">静电</a></td><td><a title="避雷针（特性）">避雷针</a><small>隐藏特性</small></td></tr>
	        </table>
	      </td></tr>
	    </table>
	  </div>
	  <div class="_toggle form2">
	    <table class="fulltable"><tr><td>无特性展示（Legends: Z-A）</td></tr></table>
	  </div>
	  <div class="_toggle form3">
	    <table class="fulltable"><tr><td>纯外观变体</td></tr></table>
	  </div>
	</div>`

	payload := NormalizePokemonDetailPage(&RawPage{HTML: html}, PokemonSeed{
		DexNumber: 26,
		NameZh:    "雷丘",
		NameEn:    "Raichu",
	})
	if len(payload.Forms) != 3 {
		t.Fatalf("expected 3 forms, got %d: %+v", len(payload.Forms), payload.Forms)
	}

	byName := make(map[string]FormPayload, len(payload.Forms))
	for _, f := range payload.Forms {
		byName[f.NameZh] = f
	}

	def := byName["雷丘"]
	if len(def.Abilities) != 1 || def.Abilities[0] != "静电" || def.HiddenAbility != "避雷针" {
		t.Fatalf("unexpected default abilities: %+v", def)
	}

	mega := byName["超级雷丘X"]
	if mega.FormCategory != "mega" {
		t.Fatalf("expected mega FormCategory, got %q", mega.FormCategory)
	}
	if len(mega.Abilities) != 0 || mega.HiddenAbility != "" {
		t.Fatalf("ability-less Mega form must NOT inherit base abilities, got abilities=%v hidden=%q", mega.Abilities, mega.HiddenAbility)
	}

	cosmetic := byName["外观异色形态"]
	if len(cosmetic.Abilities) != 1 || cosmetic.Abilities[0] != "静电" || cosmetic.HiddenAbility != "避雷针" {
		t.Fatalf("non-mega alternate form without explicit abilities should still inherit base abilities, got %+v", cosmetic)
	}
}

func TestUpsertPokemonProtectsExistingNameEn(t *testing.T) {
	db := openTestDBFromSchema(t)

	// First insert with custom name_en on an alternate form
	_, err := UpsertPokemonDetail(db, PokemonPayload{
		DexNumber: 6,
		NameZh:    "喷火龙",
		NameEn:    "Charizard",
		Forms: []FormPayload{
			{NameZh: "喷火龙", NameEn: "Charizard", IsDefault: true, PrimaryType: "火", SecondaryType: "飞行"},
			{NameZh: "特殊自定义形态", NameEn: "Charizard-Custom", IsDefault: false, PrimaryType: "火"},
		},
	})
	if err != nil {
		t.Fatalf("first upsert: %v", err)
	}

	// Second upsert with empty name_en on that form -> must preserve "Charizard-Custom"
	_, err = UpsertPokemonDetail(db, PokemonPayload{
		DexNumber: 6,
		NameZh:    "喷火龙",
		NameEn:    "Charizard",
		Forms: []FormPayload{
			{NameZh: "喷火龙", NameEn: "Charizard", IsDefault: true, PrimaryType: "火", SecondaryType: "飞行"},
			{NameZh: "特殊自定义形态", NameEn: "", IsDefault: false, PrimaryType: "火"},
		},
	})
	if err != nil {
		t.Fatalf("second upsert: %v", err)
	}

	var preserved string
	err = db.QueryRow("SELECT COALESCE(name_en, '') FROM pokemon_forms WHERE display_name_zh = '特殊自定义形态'").Scan(&preserved)
	if err != nil {
		t.Fatalf("query preserved form: %v", err)
	}
	if preserved != "Charizard-Custom" {
		t.Errorf("expected preserved name_en 'Charizard-Custom', got %q", preserved)
	}
}

func TestEvolutionChainLinearParse(t *testing.T) {
	html := `
	<h3>进化</h3>
	<table><tbody><tr>
		<td><table><tr><td class="textblack"><a href="/wiki/妙蛙种子">妙蛙种子</a></td></tr><tr><td><small>未进化</small></td></tr></table></td>
		<td>→ 等级16以上 →</td>
		<td><table><tr><td class="textblack"><a href="/wiki/妙蛙草">妙蛙草</a></td></tr><tr><td><small>1阶进化</small></td></tr></table></td>
		<td>→ 等级32以上 →</td>
		<td><table><tr><td class="textblack"><a href="/wiki/妙蛙花">妙蛙花</a></td></tr><tr><td><small>2阶进化</small></td></tr></table></td>
	</tr></tbody></table>
	`
	steps := ParseEvolutionChain(html, "妙蛙种子")
	if len(steps) != 2 {
		t.Fatalf("expected 2 steps, got %d: %+v", len(steps), steps)
	}
	if steps[0].FromName != "妙蛙种子" || steps[0].ToName != "妙蛙草" || steps[0].Level == nil || *steps[0].Level != 16 {
		t.Errorf("unexpected step 0: %+v", steps[0])
	}
	if steps[1].FromName != "妙蛙草" || steps[1].ToName != "妙蛙花" || steps[1].Level == nil || *steps[1].Level != 32 {
		t.Errorf("unexpected step 1: %+v", steps[1])
	}
}

func TestCollyPageFetcherCacheAndNotFound(t *testing.T) {
	var hits atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path == "/missing" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>皮卡丘 - 神奇宝贝百科</title></head><body><h1>皮卡丘</h1></body></html>`))
	}))
	defer ts.Close()

	cacheDir := t.TempDir()
	fetcher := NewPageFetcher(cacheDir, false)
	fetcher.RequestInterval = 0
	fetcher.collector = fetcher.newCollector()

	// First fetch hits Colly HTTP transport and populates cache
	res1, err := fetcher.LoadOrFetch("pikachu", ts.URL+"/pikachu")
	if err != nil {
		t.Fatalf("first fetch failed: %v", err)
	}
	if res1.Title != "皮卡丘 - 神奇宝贝百科" {
		t.Errorf("unexpected extracted title: %q", res1.Title)
	}
	if !strings.Contains(res1.HTML, "<h1>皮卡丘</h1>") {
		t.Errorf("unexpected HTML: %q", res1.HTML)
	}
	if hits.Load() != 1 {
		t.Errorf("expected 1 HTTP hit, got %d", hits.Load())
	}

	// Second fetch reads local JSON cache without hitting server
	res2, err := fetcher.LoadOrFetch("pikachu", ts.URL+"/pikachu")
	if err != nil {
		t.Fatalf("cached fetch failed: %v", err)
	}
	if !strings.Contains(res2.HTML, "<h1>皮卡丘</h1>") {
		t.Errorf("unexpected cached HTML: %q", res2.HTML)
	}
	if hits.Load() != 1 {
		t.Errorf("expected cache hit with still 1 HTTP hit, got %d", hits.Load())
	}

	// 404 maps to ErrPageNotFound
	_, err = fetcher.LoadOrFetch("missing", ts.URL+"/missing")
	if !errors.Is(err, ErrPageNotFound) {
		t.Errorf("expected ErrPageNotFound for 404, got %v", err)
	}
}

func TestRebindQuestionToDollar(t *testing.T) {
	in := "SELECT id FROM pokemon WHERE name_zh = ? AND note != 'why?''?' -- ignore ?\n AND dex_number = ?"
	want := "SELECT id FROM pokemon WHERE name_zh = $1 AND note != 'why?''?' -- ignore ?\n AND dex_number = $2"
	if got := rebindQuestionToDollar(in); got != want {
		t.Errorf("rebind mismatch:\n got: %s\nwant: %s", got, want)
	}
}

func TestIncrementalUpsert(t *testing.T) {
	// Schema initialized from backend/schema/schema.postgres.sql supports incremental DML upserts
	db := openTestDBFromSchema(t)
	num := 85
	moveID, err := UpsertMoveDetail(db, MovePayload{
		Number: &num, NameZh: "十万伏特", NameEn: "Thunderbolt", Type: "电", Category: "特殊",
		Generations: []GenerationRecord{
			{Generation: 1, GameVersionCode: "", Description: "Gen1 desc"},
			{Generation: 8, GameVersionCode: "", Description: "Gen8 desc"},
		},
	})
	if err != nil || moveID != 85 {
		t.Fatalf("first UpsertMoveDetail: id=%d err=%v (want id=85)", moveID, err)
	}

	// Same-name Z-move physical (622) & special (623) must coexist as distinct canonical IDs
	zPhys, zSpec := 622, 623
	id622, err := UpsertMoveDetail(db, MovePayload{Number: &zPhys, NameZh: "究极无敌大冲撞", Type: "一般", Category: "物理"})
	if err != nil || id622 != 622 {
		t.Fatalf("UpsertMoveDetail 622: id=%d err=%v", id622, err)
	}
	id623, err := UpsertMoveDetail(db, MovePayload{Number: &zSpec, NameZh: "究极无敌大冲撞", Type: "一般", Category: "特殊"})
	if err != nil || id623 != 623 {
		t.Fatalf("UpsertMoveDetail 623: id=%d err=%v", id623, err)
	}
	var zCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM moves WHERE name_zh = '究极无敌大冲撞'").Scan(&zCount); err != nil || zCount != 2 {
		t.Fatalf("expected 2 distinct Z-move rows (622 & 623), got count=%d err=%v", zCount, err)
	}

	// Unnumbered move gets >= UnnumberedMoveIDBase (10001), EnsureMove stub gets >= StubMoveIDBase (900001)
	gmaxID, err := UpsertMoveDetail(db, MovePayload{NameZh: "超极巨地狱灭焰", Type: "火", Category: "物理"})
	if err != nil || gmaxID != UnnumberedMoveIDBase {
		t.Fatalf("unnumbered move id=%d err=%v (want %d)", gmaxID, err, UnnumberedMoveIDBase)
	}
	tx, _ := db.Begin()
	stubID, err := EnsureMove(tx, "占位招式测试")
	if err != nil || stubID != StubMoveIDBase {
		t.Fatalf("EnsureMove stub id=%d err=%v (want %d)", stubID, err, StubMoveIDBase)
	}
	_ = tx.Commit()

	// Ability uses canonical official number directly as primary key `id`
	abNum := 315
	abID, err := UpsertAbilityDetail(db, AbilityPayload{Number: &abNum, NameZh: "超级日光", NameEn: "Mega Sol"})
	if err != nil || abID != 315 {
		t.Fatalf("UpsertAbilityDetail 315: id=%d err=%v", abID, err)
	}

	// Incremental update with only Gen 9 + updated Gen 8 must preserve Gen 1 without deleting existing rows
	_, err = UpsertMoveDetail(db, MovePayload{
		Number: &num, NameZh: "十万伏特", NameEn: "Thunderbolt", Type: "电", Category: "特殊",
		Generations: []GenerationRecord{
			{Generation: 8, GameVersionCode: "", Description: "Gen8 updated"},
			{Generation: 9, GameVersionCode: "", Description: "Gen9 desc"},
		},
	})
	if err != nil {
		t.Fatalf("second UpsertMoveDetail: %v", err)
	}

	var cnt int
	if err := db.QueryRow("SELECT COUNT(*) FROM move_generation_records WHERE move_id = ?", moveID).Scan(&cnt); err != nil || cnt != 3 {
		t.Fatalf("expected 3 preserved/upserted move_generation_records, got cnt=%d err=%v", cnt, err)
	}
	var gen8Desc string
	if err := db.QueryRow("SELECT description FROM move_generation_records WHERE move_id = ? AND generation = 8", moveID).Scan(&gen8Desc); err != nil || gen8Desc != "Gen8 updated" {
		t.Fatalf("expected Gen8 updated description, got %q (err=%v)", gen8Desc, err)
	}

	// FieldEffect incremental generation upsert (NULL game_version_code expression unique index)
	feID, err := UpsertFieldEffectDetail(db, FieldEffectPayload{
		Kind: KindWeather, Key: "sun", NameZh: "大晴天", NameEn: "Harsh Sunlight",
		Generations: []GenerationRecord{
			{Generation: 2, Description: "Gen2 sun"},
		},
	})
	if err != nil || feID == 0 {
		t.Fatalf("first UpsertFieldEffectDetail: id=%d err=%v", feID, err)
	}
	_, err = UpsertFieldEffectDetail(db, FieldEffectPayload{
		Kind: KindWeather, Key: "sun", NameZh: "大晴天", NameEn: "Harsh Sunlight",
		Generations: []GenerationRecord{
			{Generation: 2, Description: "Gen2 sun updated"},
			{Generation: 9, Description: "Gen9 sun"},
		},
	})
	if err != nil {
		t.Fatalf("second UpsertFieldEffectDetail: %v", err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM field_effect_generation_records WHERE field_effect_id = ?", feID).Scan(&cnt); err != nil || cnt != 2 {
		t.Fatalf("expected 2 field_effect_generation_records, got cnt=%d err=%v", cnt, err)
	}
}

func TestCrawlerHasNoDDLOrWholeTableClear(t *testing.T) {
	// Architectural guard: schema/schema.postgres.sql is the sole DDL source of truth.
	// Production crawler Go files must NOT create/drop/alter tables or clear whole tables.
	forbidden := []*regexp.Regexp{
		regexp.MustCompile(`(?i)\bCREATE\s+(TABLE|UNIQUE\s+INDEX|INDEX)\b`),
		regexp.MustCompile(`(?i)\bDROP\s+(TABLE|INDEX)\b`),
		regexp.MustCompile(`(?i)\bALTER\s+TABLE\b`),
		regexp.MustCompile(`(?i)DELETE\s+FROM\s+[a-z0-9_]+\s*["'\x60;]?$`),
	}
	dirs := []string{
		".",
		filepath.Join("..", "..", "cmd", "crawler"),
	}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read dir %s: %v", dir, err)
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			full := filepath.Join(dir, e.Name())
			data, err := os.ReadFile(full)
			if err != nil {
				t.Fatalf("read %s: %v", full, err)
			}
			for lineNo, line := range strings.Split(string(data), "\n") {
				trimmed := strings.TrimSpace(line)
				if strings.HasPrefix(trimmed, "//") {
					continue
				}
				for _, re := range forbidden {
					if re.MatchString(trimmed) {
						t.Errorf("%s:%d violates DML-only crawler policy (matched %q): %s", full, lineNo+1, re.String(), trimmed)
					}
				}
			}
		}
	}
}
