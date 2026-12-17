package crawler

import (
	"database/sql"
	"encoding/json"
	"strings"
	"testing"
)

func TestURLsAndCacheCompat(t *testing.T) {
	if !strings.Contains(ChampionsSeasonsURL, "%E8%B5%9B%E5%AD%A3%EF%BC%88Champions%EF%BC%89") {
		t.Errorf("ChampionsSeasonsURL mismatch: %s", ChampionsSeasonsURL)
	}
	if !strings.Contains(ChampionsRegulationsURL, "%E8%B5%9B%E5%88%B6%EF%BC%88Champions%EF%BC%89") {
		t.Errorf("ChampionsRegulationsURL mismatch: %s", ChampionsRegulationsURL)
	}
	if PokechamdbSnapshotBaseURL != "https://pokechamdb.com/snapshots" {
		t.Errorf("PokechamdbSnapshotBaseURL mismatch: %s", PokechamdbSnapshotBaseURL)
	}
	if u := BuildItemPageURL("吃剩的东西"); !strings.HasSuffix(u, "%E5%90%83%E5%89%A9%E7%9A%84%E4%B8%9C%E8%A5%BF%EF%BC%88%E9%81%93%E5%85%B7%EF%BC%89") {
		t.Errorf("BuildItemPageURL missing （道具） suffix: %s", u)
	}
	if u := BuildLearnsetPageURL("喷火龙", 9); !strings.Contains(u, "%E7%AC%AC%E4%B9%9D%E4%B8%96%E4%BB%A3%E6%8B%9B%E5%BC%8F%E8%A1%A8") {
		t.Errorf("BuildLearnsetPageURL gen9 wrong: %s", u)
	}
	if u := BuildLearnsetPageURL("喷火龙", 99); !strings.Contains(u, "Champions%E6%8B%9B%E5%BC%8F%E8%A1%A8") {
		t.Errorf("BuildLearnsetPageURL champions wrong: %s", u)
	}
	if got := NormalizeMediaURL("//media.52poke.com/wiki/thumb/a/ab/HOME_006.png/200px-HOME_006.png"); got != "https://media.52poke.com/wiki/a/ab/HOME_006.png" {
		t.Errorf("NormalizeMediaURL failed: %s", got)
	}
	if got := LearnsetCacheKey(6, 9); got != "pokemon-0006-gen-9-moves" {
		t.Errorf("LearnsetCacheKey mismatch: %s", got)
	}

	// Legacy Python RawPage cache uses "fetchedAt"
	var p RawPage
	if err := json.Unmarshal([]byte(`{"url":"https://x","title":"T","fetchedAt":"2026-05-01T00:00:00Z","html":"<p>ok</p>"}`), &p); err != nil {
		t.Fatalf("unmarshal legacy RawPage failed: %v", err)
	}
	if p.FetchedAt != "2026-05-01T00:00:00Z" {
		t.Errorf("expected FetchedAt from fetchedAt, got %q", p.FetchedAt)
	}
}

const heatranMultiFormHTML = `
<div class="mw-parser-output">
  <table>
    <tr>
      <th class="_toggler_show-form1 bgl-火 bd-钢">席多蓝恩</th>
      <th class="_toggler_show-form2 bgl-火 bd-钢">超级席多蓝恩</th>
      <th class="_toggler_show-form3 hide bgl-火">隐藏占位</th>
      <th class="_toggler_show-form4 bgl-火">搭档席多蓝恩</th>
    </tr>
  </table>

  <div class="_toggle form1">
    <table class="fulltable">
      <tr><td><b><a title="属性">属性</a></b>
        <table class="bgwhite fulltable"><tr><td><a title="火（属性）">火</a></td><td><a title="钢（属性）">钢</a></td></tr></table>
      </td></tr>
      <tr><td><b><a title="特性">特性</a></b>
        <table class="bgwhite fulltable">
          <tr>
            <td><a title="引火（特性）">引火</a></td>
            <td><a title="火焰之躯（特性）">火焰之躯</a><br/><small>隐藏特性</small></td>
          </tr>
        </table>
      </td></tr>
    </table>
  </div>

  <div class="_toggle form2">
    <table class="fulltable">
      <tr><td><b><a title="特性">特性</a></b>
        <table class="bgwhite fulltable">
          <tr>
            <td><a title="遇水凝固（特性）">遇水凝固</a></td>
          </tr>
        </table>
      </td></tr>
    </table>
  </div>

  <p>在<a title="第七世代">第七世代</a>前，它的特性为<a title="飘浮（特性）">飘浮</a>。</p>

  <span class="toggle-pbase toggle-p-1base">席多蓝恩</span>
  <span class="toggle-pbase toggle-p-2base">超级进化</span>
  <div class="toggle-cbase toggle-1base">ＨＰ：91 攻击：90 防御：106 特攻：130 特防：106 速度：77</div>
  <div class="toggle-cbase toggle-2base">ＨＰ：91 攻击：110 防御：126 特攻：160 特防：126 速度：87</div>
</div>
`

func TestPokemonMultiFormToggleAndAbilities(t *testing.T) {
	// 1. Default abilities + historical change
	ab := ParsePokemonAbilities(heatranMultiFormHTML)
	if len(ab.Abilities) != 1 || ab.Abilities[0] != "引火" {
		t.Fatalf("expected default ability [引火], got %v", ab.Abilities)
	}
	if ab.HiddenAbility != "火焰之躯" {
		t.Fatalf("expected hidden ability 火焰之躯, got %q", ab.HiddenAbility)
	}
	if len(ab.Changes) != 1 || ab.Changes[0].BeforeGeneration != 7 || ab.Changes[0].Ability != "飘浮" {
		t.Fatalf("expected ability change Gen7 飘浮, got %+v", ab.Changes)
	}

	// 2. Per-form abilities (Heatran + Mega Heatran)
	allAb := ParsePokemonFormAbilities(heatranMultiFormHTML, "席多蓝恩")
	if len(allAb.Forms) != 1 {
		t.Fatalf("expected 1 alternate form with abilities (non-battle & hide filtered), got %+v", allAb.Forms)
	}
	if allAb.Forms[0].NameZh != "超级席多蓝恩" || len(allAb.Forms[0].Abilities) != 1 || allAb.Forms[0].Abilities[0] != "遇水凝固" {
		t.Fatalf("unexpected mega form abilities: %+v", allAb.Forms[0])
	}

	// 3. Full detail normalization
	seed := PokemonSeed{DexNumber: 485, NameZh: "席多蓝恩", NameEn: "Heatran"}
	payload := NormalizePokemonDetailPage(&RawPage{HTML: heatranMultiFormHTML}, seed)
	if payload.PrimaryType != "火" || payload.SecondaryType != "钢" {
		t.Fatalf("unexpected default types: %s/%s", payload.PrimaryType, payload.SecondaryType)
	}
	if len(payload.Forms) != 2 {
		t.Fatalf("expected 2 forms (default + mega), got %d: %+v", len(payload.Forms), payload.Forms)
	}
	mega := payload.Forms[1]
	if mega.NameZh != "超级席多蓝恩" || mega.FormType != "mega" {
		t.Fatalf("unexpected mega metadata: %+v", mega)
	}
	if len(mega.Abilities) != 1 || mega.Abilities[0] != "遇水凝固" {
		t.Fatalf("expected mega ability 遇水凝固, got %v", mega.Abilities)
	}
	if mega.BaseStats == nil || mega.BaseStats.SpA != 160 || mega.BaseStats.Spe != 87 {
		t.Fatalf("unexpected mega stats: %+v", mega.BaseStats)
	}
}

func TestPokemonImageResolution(t *testing.T) {
	html := `
	<div>
	  <img src="//media.52poke.com/wiki/thumb/a/a1/HOME_006.png/200px-HOME_006.png"/>
	  <img src="//media.52poke.com/wiki/thumb/a/a2/HOME_006_s.png/200px-HOME_006_s.png"/>
	  <img src="//media.52poke.com/wiki/thumb/a/a3/Spr_5b_006.png/96px-Spr_5b_006.png"/>
	  <img src="//media.52poke.com/wiki/thumb/a/a4/Spr_5b_006_s.png/96px-Spr_5b_006_s.png"/>
	  <img src="//media.52poke.com/wiki/thumb/a/a5/HOME_006MX.png/200px-HOME_006MX.png"/>
	  <img src="//media.52poke.com/wiki/thumb/a/a6/HOME_006MX_s.png/200px-HOME_006MX_s.png"/>
	  <img src="//media.52poke.com/wiki/thumb/a/a7/HOME_006MY.png/200px-HOME_006MY.png"/>
	  <img src="//media.52poke.com/wiki/thumb/a/a8/HOME_006GM.png/200px-HOME_006GM.png"/>
	</div>`

	forms := []FormPayload{
		{NameZh: "喷火龙", IsDefault: true},
		{NameZh: "超级喷火龙X", IsDefault: false},
		{NameZh: "超级喷火龙Y", IsDefault: false},
		{NameZh: "超极巨化喷火龙", IsDefault: false},
	}
	base, formImgs := ResolvePokemonImageAssets(html, 6, "喷火龙", "Charizard", forms)
	if !strings.HasSuffix(base["official"].URL, "/HOME_006.png") {
		t.Errorf("base official mismatch: %+v", base["official"])
	}
	if !strings.HasSuffix(base["shinyOfficial"].URL, "/HOME_006_s.png") {
		t.Errorf("base shinyOfficial mismatch: %+v", base["shinyOfficial"])
	}
	if !strings.HasSuffix(base["sprite"].URL, "/Spr_5b_006.png") {
		t.Errorf("base sprite mismatch: %+v", base["sprite"])
	}
	if !strings.HasSuffix(base["shinySprite"].URL, "/Spr_5b_006_s.png") {
		t.Errorf("base shinySprite mismatch: %+v", base["shinySprite"])
	}
	if !strings.HasSuffix(formImgs["超级喷火龙X"]["official"].URL, "/HOME_006MX.png") {
		t.Errorf("mega X official mismatch: %+v", formImgs["超级喷火龙X"])
	}
	if !strings.HasSuffix(formImgs["超级喷火龙X"]["shinyOfficial"].URL, "/HOME_006MX_s.png") {
		t.Errorf("mega X shinyOfficial mismatch: %+v", formImgs["超级喷火龙X"])
	}
	if !strings.HasSuffix(formImgs["超级喷火龙Y"]["official"].URL, "/HOME_006MY.png") {
		t.Errorf("mega Y official mismatch: %+v", formImgs["超级喷火龙Y"])
	}
	if !strings.HasSuffix(formImgs["超极巨化喷火龙"]["official"].URL, "/HOME_006GM.png") {
		t.Errorf("gmax official mismatch: %+v", formImgs["超极巨化喷火龙"])
	}
}

func TestNonDestructiveUpsertAndMultiFormAbilities(t *testing.T) {
	db := openTestDBFromSchema(t)
	if _, err := db.Exec(`INSERT INTO abilities (id, name_zh) VALUES (18, '引火'), (49, '火焰之躯'), (316, '遇水凝固'), (26, '飘浮')`); err != nil {
		t.Fatalf("seed abilities: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO items (id, name_zh) VALUES (42, '席多蓝恩进化石')`); err != nil {
		t.Fatalf("seed items: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO moves (id, name_zh) VALUES (1, '喷烟')`); err != nil {
		t.Fatalf("seed moves: %v", err)
	}

	seed := PokemonSeed{DexNumber: 485, NameZh: "席多蓝恩", NameEn: "Heatran"}
	payload := NormalizePokemonDetailPage(&RawPage{HTML: heatranMultiFormHTML, URL: "https://wiki.52poke.com/wiki/席多蓝恩"}, seed)
	pid, err := UpsertPokemonDetail(db, payload)
	if err != nil {
		t.Fatalf("first UpsertPokemonDetail failed: %v", err)
	}

	var megaFormID int64
	if err := db.QueryRow("SELECT id FROM pokemon_forms WHERE pokemon_id = ? AND form_type = 'mega'", pid).Scan(&megaFormID); err != nil {
		t.Fatalf("query mega form id: %v", err)
	}
	// Attach required_item_id and a dependent pokemon_moves row referencing megaFormID
	_, _ = db.Exec("UPDATE pokemon_forms SET required_item_id = 42, name_en = 'Mega Heatran' WHERE id = ?", megaFormID)
	_, _ = db.Exec("INSERT INTO pokemon_moves (pokemon_id, form_id, move_id, move_name_zh, generation, learn_method) VALUES (?, ?, 1, '喷烟', 9, 'level-up')", pid, megaFormID)

	// Re-crawl UpsertPokemonDetail must NOT destroy megaFormID, name_en, required_item_id, or pokemon_moves!
	if _, err := UpsertPokemonDetail(db, payload); err != nil {
		t.Fatalf("second UpsertPokemonDetail failed: %v", err)
	}
	var afterID int64
	var afterEn string
	var afterItem sql.NullInt64
	if err := db.QueryRow("SELECT id, COALESCE(name_en,''), required_item_id FROM pokemon_forms WHERE pokemon_id = ? AND form_type = 'mega'", pid).
		Scan(&afterID, &afterEn, &afterItem); err != nil {
		t.Fatalf("re-query mega form: %v", err)
	}
	if afterID != megaFormID {
		t.Errorf("pokemon_forms.id changed across upsert: before=%d after=%d", megaFormID, afterID)
	}
	if afterEn != "Mega Heatran" {
		t.Errorf("name_en not preserved: %q", afterEn)
	}
	if !afterItem.Valid || afterItem.Int64 != 42 {
		t.Errorf("required_item_id wiped: %+v", afterItem)
	}
	var moveCnt int
	_ = db.QueryRow("SELECT COUNT(*) FROM pokemon_moves WHERE form_id = ?", megaFormID).Scan(&moveCnt)
	if moveCnt != 1 {
		t.Errorf("dependent pokemon_moves row was cascaded/deleted: cnt=%d", moveCnt)
	}

	// Verify UpsertPokemonFormAbilities updates BOTH default and Mega forms cleanly
	_, _ = db.Exec("DELETE FROM pokemon_form_abilities WHERE form_id = ?", megaFormID)
	parsedAll := ParsePokemonFormAbilities(heatranMultiFormHTML, "席多蓝恩")
	unk, formsUpdated, err := UpsertPokemonFormAbilities(db, PokemonRow{ID: pid, DexNumber: 485, NameZh: "席多蓝恩"}, &RawPage{URL: "u"}, parsedAll)
	if err != nil {
		t.Fatalf("UpsertPokemonFormAbilities failed: %v", err)
	}
	if len(unk) != 0 || formsUpdated != 2 {
		t.Errorf("expected unk=[] formsUpdated=2, got unk=%v formsUpdated=%d", unk, formsUpdated)
	}
	var megaAb string
	if err := db.QueryRow("SELECT ability_name_zh FROM pokemon_form_abilities WHERE form_id = ?", megaFormID).Scan(&megaAb); err != nil || megaAb != "遇水凝固" {
		t.Errorf("expected mega ability 遇水凝固, got %q (err=%v)", megaAb, err)
	}
}

func TestLearnsetVarformToggleAndFormChange(t *testing.T) {
	// Test toggle-N mode (Rotom) with h4 game version, TM fullwidth digits, sortbottom skip, and form-change dispatching
	rotomHTML := `
	<div id="mw-content-text">
	  <span class="toggle-p toggle-p-1"><b>洛托姆</b></span>
	  <span class="toggle-p toggle-p-2"><b>加热洛托姆</b></span>
	  <h4>《朱／紫》</h4>
	  <h5>可学会的招式</h5>
	  <div class="toggle-content toggle-1">
	    <table>
	      <tr><th>等级</th><th>招式</th><th>属性</th><th>分类</th><th>威力</th><th>命中</th><th>ＰＰ</th></tr>
	      <tr><td>1</td><td><a title="惊吓（招式）">惊吓</a></td><td>幽灵</td><td>物理</td><td>30</td><td>100</td><td>15</td></tr>
	      <tr><td>—</td><td><a title="电击（招式）">电击</a></td><td>电</td><td>特殊</td><td>40</td><td>100</td><td>30</td></tr>
	      <tr class="sortbottom"><td colspan="7">注释：<a title="写生（招式）">写生</a></td></tr>
	    </table>
	  </div>
	  <div class="toggle-content toggle-2">
	    <table>
	      <tr><th>等级</th><th>招式</th><th>属性</th><th>分类</th><th>威力</th><th>命中</th><th>ＰＰ</th></tr>
	      <tr><td>1</td><td><a title="惊吓（招式）">惊吓</a></td><td>幽灵</td><td>物理</td><td>30</td><td>100</td><td>15</td></tr>
	    </table>
	  </div>
	  <h5>招式学习器</h5>
	  <table>
	    <tr><th>编号</th><th>招式</th><th>属性</th><th>分类</th><th>威力</th><th>命中</th><th>PP</th></tr>
	    <tr><td>招式学习器０１２</td><td><a title="十万伏特（招式）">十万伏特</a></td><td>电</td><td>特殊</td><td>90</td><td>100</td><td>15</td></tr>
	  </table>
	  <h5>形态变化</h5>
	  <table>
	    <tr><th>事件</th><th>招式</th><th>属性</th><th>分类</th><th>威力</th><th>命中</th><th>PP</th></tr>
	    <tr><td>变为加热洛托姆</td><td><a title="过热（招式）">过热</a></td><td>火</td><td>特殊</td><td>130</td><td>90</td><td>5</td></tr>
	  </table>
	</div>`

	res := ParseLearnsetPage(&RawPage{HTML: rotomHTML}, 9)
	if len(res) != 2 {
		t.Fatalf("expected 2 forms in Rotom learnset, got %d", len(res))
	}
	baseMoves := res["洛托姆"]
	heatMoves := res["加热洛托姆"]

	// Check sortbottom "写生" skipped and evolution move parsed
	hasEvo, hasTM12, hasSketch, hasOverheatBase := false, false, false, false
	for _, m := range baseMoves {
		if m.MoveNameZh == "写生" {
			hasSketch = true
		}
		if m.MoveNameZh == "电击" && m.LearnMethod == "evolution" && m.GameVersionCode == "SV" {
			hasEvo = true
		}
		if m.MoveNameZh == "十万伏特" && m.LearnMethod == "tm" && m.TMNumber == "12" {
			hasTM12 = true
		}
		if m.MoveNameZh == "过热" {
			hasOverheatBase = true
		}
	}
	if hasSketch {
		t.Errorf("sortbottom row 写生 should have been skipped")
	}
	if !hasEvo || !hasTM12 || hasOverheatBase {
		t.Errorf("base Rotom checks failed: evo=%v tm12=%v overheatBase=%v moves=%+v", hasEvo, hasTM12, hasOverheatBase, baseMoves)
	}

	hasOverheatHeat := false
	for _, m := range heatMoves {
		if m.MoveNameZh == "过热" && m.LearnMethod == "form-change" {
			hasOverheatHeat = true
		}
	}
	if !hasOverheatHeat {
		t.Errorf("expected 过热 (form-change) dispatched to 加热洛托姆, got %+v", heatMoves)
	}

	// Test varform mode (Calyrex) + Legends Z-A "发动时间" table
	varformHTML := `
	<div id="mw-content-text">
	  <span class="_toggle varform1 textblack"><b>蕾冠王</b></span>
	  <span class="_toggle varform2 textblack"><b>骑白马的样子</b></span>
	  <h4>《传说 Z-A》</h4>
	  <h5>可学会的招式</h5>
	  <div class="_toggle varform1">
	    <table>
	      <tr><th>等级</th><th>招式</th><th>发动时间</th></tr>
	      <tr><td>1</td><td><a title="拍击（招式）">拍击</a></td><td>6</td></tr>
	    </table>
	  </div>
	  <div class="_toggle varform2">
	    <table>
	      <tr><th>等级</th><th>招式</th><th>发动时间</th></tr>
	      <tr><td>1</td><td><a title="雪矛（招式）">雪矛</a></td><td>10</td></tr>
	    </table>
	  </div>
	</div>`
	vf := ParseLearnsetPage(&RawPage{HTML: varformHTML}, 9)
	if len(vf["骑白马的样子"]) != 1 || vf["骑白马的样子"][0].MoveNameZh != "雪矛" || vf["骑白马的样子"][0].GameVersionCode != "ZA" {
		t.Fatalf("varform ZA learnset mismatch: %+v", vf)
	}

	// Test Champions multi-form toggle-Nchampions mode (e.g. Persian / Toxtricity / Indeedee)
	champToggleHTML := `
	<div id="mw-content-text">
	  <span class="toggle-pchampions toggle-p-1champions">雄性</span>
	  <span class="toggle-pchampions toggle-p-2champions">雌性</span>
	  <h4>《Champions》</h4>
	  <h5>可学会的招式</h5>
	  <div class="toggle-content toggle-cchampions toggle-1champions">
	    <table>
	      <tr><th>等级</th><th>招式</th><th>PP</th></tr>
	      <tr><td>1</td><td><a title="戏法空间（招式）">戏法空间</a></td><td>5</td></tr>
	    </table>
	  </div>
	  <div class="toggle-content toggle-cchampions toggle-2champions">
	    <table>
	      <tr><th>等级</th><th>招式</th><th>PP</th></tr>
	      <tr><td>1</td><td><a title="看我嘛（招式）">看我嘛</a></td><td>20</td></tr>
	    </table>
	  </div>
	</div>`
	ct := ParseLearnsetPage(&RawPage{HTML: champToggleHTML}, 99)
	if len(ct["雄性"]) != 1 || ct["雄性"][0].MoveNameZh != "戏法空间" || ct["雄性"][0].GameVersionCode != "CHAMP" {
		t.Fatalf("champions toggle-1champions male mismatch: %+v", ct)
	}
	if len(ct["雌性"]) != 1 || ct["雌性"][0].MoveNameZh != "看我嘛" || ct["雌性"][0].GameVersionCode != "CHAMP" {
		t.Fatalf("champions toggle-2champions female mismatch: %+v", ct)
	}
}

func TestCatalogParsersAndFieldEffects(t *testing.T) {
	// 1. Field effect seeds parity
	if len(AllFieldEffectSeeds) != 33 {
		t.Fatalf("expected 33 field effect seeds, got %d", len(AllFieldEffectSeeds))
	}
	seedByKey := map[string]FieldEffectSeed{}
	for _, s := range AllFieldEffectSeeds {
		seedByKey[s.Key] = s
	}
	if _, ok := seedByKey["harsh-sun"]; !ok {
		t.Errorf("missing harsh-sun key")
	}
	if _, ok := seedByKey["electric"]; !ok {
		t.Errorf("missing electric key")
	}
	if s, ok := seedByKey["infatuation"]; !ok || s.WikiTitle != "着迷（状态）" {
		t.Errorf("missing/wrong infatuation seed: %+v", s)
	}

	// 2. Item list category filtering (skips 邮件/糖果/精灵球)
	itemListHTML := `
	<div>
	  <h2>携带物品</h2>
	  <table>
	    <tr><th>图片</th><th>中文</th><th>日文</th><th>英文</th><th>道具说明</th></tr>
	    <tr><td></td><td><a href="/wiki/吃剩的东西">吃剩的东西</a></td><td>たべのこし</td><td>Leftovers</td><td>每回合回复HP</td></tr>
	  </table>
	  <h3>邮件</h3>
	  <table>
	    <tr><th>图片</th><th>中文</th><th>日文</th><th>英文</th><th>道具说明</th></tr>
	    <tr><td></td><td><a>草原邮件</a></td><td>グラスメール</td><td>Grass Mail</td><td>不能对战使用</td></tr>
	  </table>
	  <h2>超级石</h2>
	  <table>
	    <tr><th>图片</th><th>中文</th><th>日文</th><th>英文</th><th>道具说明</th></tr>
	    <tr><td></td><td><a>喷火龙进化石Ｘ</a></td><td>リザードナイトX</td><td>Charizardite X</td><td>让喷火龙超级进化</td></tr>
	  </table>
	</div>`
	items := ParseItemListPage(itemListHTML)
	if len(items) != 2 {
		t.Fatalf("expected 2 target items (邮件 excluded), got %d: %+v", len(items), items)
	}
	if items[0].NameZh != "吃剩的东西" || items[0].Category != "携带物品" || items[1].Category != "超级石" {
		t.Errorf("unexpected item seeds: %+v", items)
	}

	// 3. Item detail: h2 效果 excludes h3 效果变更, and h3 效果变更 parses h4 generation markers
	itemDetailHTML := `
	<div>
	  <h2>效果</h2>
	  <p>携带后冰属性招式威力提升20%。</p>
	  <h3>效果变更</h3>
	  <h4>第四世代</h4>
	  <ul><li>威力提升由 10% → 20%。</li></ul>
	  <img src="//media.52poke.com/wiki/a/a1/Pocket_icon_items.png"/>
	  <img src="//media.52poke.com/wiki/a/a2/Dream_Never-Melt_Ice_Sprite.png"/>
	</div>`
	itemPayload := NormalizeItemDetailPage(&RawPage{HTML: itemDetailHTML}, ItemSeed{
		NameZh: "不融冰", NameEn: "Never-Melt Ice", Category: "携带物品",
	})
	if strings.Contains(itemPayload.EffectDetail, "10%") {
		t.Errorf("h2 效果 should have excluded h3 效果变更: %q", itemPayload.EffectDetail)
	}
	if len(itemPayload.Generations) != 1 || itemPayload.Generations[0].Generation != 4 {
		t.Errorf("expected h3->h4 generation change Gen4, got %+v", itemPayload.Generations)
	}
	if !strings.HasSuffix(itemPayload.ImageURL, "Dream_Never-Melt_Ice_Sprite.png") {
		t.Errorf("expected Dream sprite image preferred over pocket_icon, got %q", itemPayload.ImageURL)
	}

	// 4. Ability detail: battle effect & generation changes with version_exclusive
	abDetailHTML := `
	<div>
	  <p>威吓（日文︰いかく，英文︰Intimidate）是一种特性。</p>
	  <h2>特性效果</h2>
	  <h3>对战中</h3>
	  <p>出场时降低对手攻击。</p>
	  <h3>对战外</h3>
	  <p>减少遇到低等级野生宝可梦。</p>
	  <h2>特性变更</h2>
	  <h3>仅在《传说 阿尔宙斯》中</h3>
	  <ul><li>没有特性机制。</li></ul>
	</div>`
	abPayload := NormalizeAbilityDetailPage(&RawPage{HTML: abDetailHTML}, AbilitySeed{NameZh: "威吓"})
	if abPayload.NameEn != "Intimidate" || abPayload.NameJa != "いかく" {
		t.Errorf("intro names mismatch: ja=%q en=%q", abPayload.NameJa, abPayload.NameEn)
	}
	if !strings.Contains(abPayload.EffectDetail, "出场时降低对手攻击") || strings.Contains(abPayload.EffectDetail, "对战外") {
		t.Errorf("battle effect should only contain 对战中: %q", abPayload.EffectDetail)
	}
	if len(abPayload.Generations) != 1 || abPayload.Generations[0].Generation != 8 ||
		abPayload.Generations[0].GameVersionCode != "LA" || !abPayload.Generations[0].VersionExclusive {
		t.Errorf("unexpected ability generation changes: %+v", abPayload.Generations)
	}

	// 5. Move detail: wgCategories fallback for incomplete stub moves
	moveDetailHTML := `
	<html><head><script>RLCONF={"wgCategories":["电属性招式","特殊招式","第一世代招式"]};</script></head>
	<body>
	  <table class="roundy"><tr><td>属性 电 威力 90 命中 100 ＰＰ 15</td></tr></table>
	  <h2>招式附加效果</h2><p>10%概率使目标麻痹。</p>
	</body></html>`
	mvPayload := NormalizeMoveDetailPage(&RawPage{HTML: moveDetailHTML}, MoveSeed{NameZh: "十万伏特"})
	if mvPayload.Type != "电" || mvPayload.Category != "特殊" || mvPayload.Power == nil || *mvPayload.Power != 90 ||
		mvPayload.IntroducedGeneration == nil || *mvPayload.IntroducedGeneration != 1 {
		t.Errorf("move HTML fallback mismatch: %+v", mvPayload)
	}

	// 6. Champions seasons yearless end date & items ticket filter
	seasonsHTML := `<table>
	  <tr><th>赛季</th><th>日期</th><th>赛制</th></tr>
	  <tr><td>M-3</td><td>2026年5月1日 ~ 6月1日9:59</td><td><a href="#">M-A</a></td></tr>
	</table>`
	seasons := ParseChampionsSeasonsPage(seasonsHTML)
	if len(seasons) != 1 || seasons[0].StartAt == nil || seasons[0].EndAt == nil ||
		seasons[0].StartAt.Format("2006-01-02T15:04:05-07:00") != "2026-05-01T10:00:00+08:00" ||
		seasons[0].EndAt.Format("2006-01-02T15:04:05-07:00") != "2026-06-01T09:59:59+08:00" {
		t.Errorf("champions season parse mismatch: %+v", seasons)
	}
	champItemsHTML := `<div class="mw-parser-output">
	  <h2>超级石</h2>
	  <table><tr><th>图</th><th>中文</th><th>日文</th><th>英文</th><th>说明</th></tr>
	    <tr><td></td><td><a>席多蓝恩进化石</a></td><td>ヒードランナイト</td><td>Heatranite</td><td>超级进化</td></tr>
	  </table>
	  <h2>票券</h2>
	  <table><tr><th>图</th><th>中文</th><th>日文</th><th>英文</th><th>说明</th></tr>
	    <tr><td></td><td><a>对战票券</a></td><td>チケット</td><td>Ticket</td><td>入场券</td></tr>
	  </table>
	</div>`
	champItems := ParseChampionsItemsPage(champItemsHTML)
	if len(champItems) != 2 || !champItems[0].IsBattleItem || champItems[1].IsBattleItem {
		t.Errorf("champions items battle flag mismatch: %+v", champItems)
	}
}
