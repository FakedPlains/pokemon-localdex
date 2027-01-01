package wiki52poke

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/fakedplains/pokemon-localdex/internal/source/snapshot"
)

func TestURLsAndHelpers(t *testing.T) {
	if !strings.Contains(ChampionsSeasonsURL, "%E8%B5%9B%E5%AD%A3%EF%BC%88Champions%EF%BC%89") {
		t.Errorf("ChampionsSeasonsURL mismatch: %s", ChampionsSeasonsURL)
	}
	if !strings.Contains(ChampionsRegulationsURL, "%E8%B5%9B%E5%88%B6%EF%BC%88Champions%EF%BC%89") {
		t.Errorf("ChampionsRegulationsURL mismatch: %s", ChampionsRegulationsURL)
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
	if got := ToSimplified("噴火龍（超級進化Ｘ）"); !strings.Contains(got, "喷火龙") || !strings.Contains(got, "超级进化X") {
		t.Errorf("ToSimplified unexpected: %q", got)
	}
	if got := NormalizeTypeName("超能属性"); got != "超能力" {
		t.Errorf("NormalizeTypeName expected 超能力, got %q", got)
	}
}

func TestChampionsRegulationAndMSPParser(t *testing.T) {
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
</div>`

	regs := ParseChampionsRegulationsPage(cardHTML)
	if len(regs) != 1 || len(regs[0].Pokemon) != 5 {
		t.Fatalf("expected 1 regulation with 5 pokemon, got %+v", regs)
	}
	byKey := map[string]ChampionsPokemonEntry{}
	for _, p := range regs[0].Pokemon {
		byKey[p.MSPCode+"|"+p.NameZh] = p
	}
	if _, ok := byKey["0026A|雷丘（阿罗拉的样子）"]; !ok {
		t.Errorf("alolan raichu missing: %+v", regs[0].Pokemon)
	}
	if _, ok := byKey["0006MX|喷火龙（超级进化X）"]; !ok {
		t.Errorf("mega charizard X missing: %+v", regs[0].Pokemon)
	}

	const mspHTML = `
<div class="mw-parser-output">
  <h2>赛制M-A</h2>
  <table><tr><th>赛制M-A</th></tr><tr><th>期间</th><td>2026年4月8日 ~ 2026年6月17日9:59</td></tr></table>
  <div><span data-msp="0003\妙蛙花,0026A\雷丘"></span></div>
</div>`
	mspRegs := ParseChampionsRegulationsPage(mspHTML)
	if len(mspRegs) != 1 || len(mspRegs[0].Pokemon) != 2 || mspRegs[0].Pokemon[1].FormCode != "A" {
		t.Fatalf("unexpected msp parse result: %+v", mspRegs)
	}
}

func TestFormRulesAndStatTabMatching(t *testing.T) {
	if got := InferFormTypeFromLabel("阿勃梭鲁（超级进化Z）"); got != "mega-z" {
		t.Errorf("expected mega-z, got %q", got)
	}
	if got := ResolveFormNameEn("Indeedee", "雌性的样子", false, "", "female", "alternate"); got != "Indeedee-F" {
		t.Errorf("expected Indeedee-F, got %q", got)
	}
	if got := ResolveFormNameEn("Minior", "小陨星", true, "", "default", "default"); got != "Minior-Meteor" {
		t.Errorf("expected Minior-Meteor, got %q", got)
	}
	if scoreFormStatTabMatch("伽勒尔的样子达摩模式", "达摩模式") != 0 {
		t.Errorf("Galarian Zen Mode must not match Unova Zen Mode tab")
	}
	if scoreFormStatTabMatch("伽勒尔的样子达摩模式", "伽勒尔的样子(达摩模式)") <= 0 {
		t.Errorf("expected Galarian Zen Mode match")
	}
}

func TestGeneration10PlusAndUnnumberedAbilityParsing(t *testing.T) {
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
		{"第十世代", 10}, {"第十一世代", 11}, {"第10世代", 10}, {"Gen 10", 10}, {"Pokémon Champions", 99}, {"宝可梦冠军", 99},
	} {
		if got := ParseGenerationFromText(tc.text); got == nil || *got != tc.want {
			t.Errorf("ParseGenerationFromText(%q) = %v, want %d", tc.text, got, tc.want)
		}
	}
	if g, _, ok := DetectGenerationMarker("第十世代"); !ok || g != 10 {
		t.Errorf("DetectGenerationMarker(第十世代) = (%d, %v)", g, ok)
	}
	changes := ExtractAbilityChanges(`第十世代</a>前特性为<a title="飘浮（特性）">飘浮</a>。`)
	if len(changes) != 1 || changes[0].BeforeGeneration != 10 || changes[0].Ability != "飘浮" {
		t.Errorf("ExtractAbilityChanges(Gen10) = %+v", changes)
	}

	seeds := ParsePokemonListPage(`<table><tr><td>#1026</td><td><a href="/wiki/新宝可梦">新宝可梦</a></td><td>シンポケ</td><td>Newmon</td></tr></table>`)
	if len(seeds) != 1 || seeds[0].DexNumber != 1026 || len(seeds[0].Generations) != 1 || seeds[0].Generations[0] != 10 {
		t.Errorf("ParsePokemonListPage(#1026) = %+v", seeds)
	}

	abHTML := `
	<div class="mw-parser-output">
	  <h2>第九世代</h2>
	  <table><tr><th>编号</th><th>中文名</th><th>日文名</th><th>英文名</th><th>说明</th></tr>
	    <tr><td>310</td><td><a href="/wiki/毒锁链（特性）">毒锁链</a></td><td>どくのくさり</td><td>Toxic Chain</td><td>剧毒。</td></tr>
	  </table>
	  <h2>第十世代</h2>
	  <table><tr><th>编号</th><th>中文名</th><th>日文名</th><th>英文名</th><th>说明</th></tr>
	    <tr><td>320</td><td><a href="/wiki/新风（特性）">新风</a></td><td>しんぷう</td><td>New Gale</td><td>第十世代新特性。</td></tr>
	  </table>
	  <h2>Pokémon Champions</h2>
	  <table><tr><th>编号</th><th>中文名</th><th>日文名</th><th>英文名</th><th>说明</th></tr>
	    <tr><td>—</td><td><a href="/wiki/冠军之力（特性）">冠军之力</a></td><td>チャンピオンパワー</td><td>Champion Power</td><td>Champions专属。</td></tr>
	  </table>
	  <h3>宝可梦冠军补充</h3>
	  <table><tr><th>中文名</th><th>英文名</th><th>说明</th></tr>
	    <tr><td><a href="/wiki/无编号特性（特性）">无编号特性</a></td><td>Unnumbered Trait</td><td>无编号列。</td></tr>
	  </table>
	</div>`
	abSeeds := ParseAbilityListPage(abHTML)
	if len(abSeeds) != 4 {
		t.Fatalf("expected 4 abilities, got %d: %+v", len(abSeeds), abSeeds)
	}
	byName := map[string]AbilitySeed{}
	for _, s := range abSeeds {
		byName[s.NameZh] = s
	}
	if s := byName["冠军之力"]; s.Number != nil || s.IntroducedGeneration == nil || *s.IntroducedGeneration != 99 {
		t.Errorf("unexpected Champions ability: %+v", s)
	}
	if s := byName["无编号特性"]; s.Number != nil || s.IntroducedGeneration == nil || *s.IntroducedGeneration != 99 {
		t.Errorf("unexpected no-num Champions ability: %+v", s)
	}
}

func TestNormalizePokemonDetailPageMegaDoesNotInheritBaseAbilities(t *testing.T) {
	html := `
	<div class="mw-parser-output">
	  <table><tr>
	    <th class="_toggler_show-form1 bgl-电">雷丘</th>
	    <th class="_toggler_show-form2 bgl-电">超级雷丘X</th>
	    <th class="_toggler_show-form3 bgl-电">外观异色形态</th>
	  </tr></table>
	  <div class="_toggle form1"><table class="fulltable"><tr><td><a title="特性">特性</a>
	    <table class="bgwhite"><tr><td><a title="静电（特性）">静电</a></td><td><a title="避雷针（特性）">避雷针</a><small>隐藏特性</small></td></tr></table>
	  </td></tr></table></div>
	  <div class="_toggle form2"><table class="fulltable"><tr><td>无特性展示（Legends: Z-A）</td></tr></table></div>
	  <div class="_toggle form3"><table class="fulltable"><tr><td>纯外观变体</td></tr></table></div>
	</div>`

	payload := NormalizePokemonDetailPage(&snapshot.RawPage{HTML: html}, PokemonSeed{DexNumber: 26, NameZh: "雷丘", NameEn: "Raichu"})
	if len(payload.Forms) != 3 {
		t.Fatalf("expected 3 forms, got %d", len(payload.Forms))
	}
	byName := map[string]FormPayload{}
	for _, f := range payload.Forms {
		byName[f.NameZh] = f
	}
	if mega := byName["超级雷丘X"]; mega.FormCategory != "mega" || len(mega.Abilities) != 0 || mega.HiddenAbility != "" {
		t.Fatalf("ability-less Mega must not inherit base abilities: %+v", mega)
	}
	if cosmetic := byName["外观异色形态"]; len(cosmetic.Abilities) != 1 || cosmetic.HiddenAbility != "避雷针" {
		t.Fatalf("cosmetic alternate should inherit base abilities: %+v", cosmetic)
	}
}

func TestLearnsetAndCatalogParsers(t *testing.T) {
	champToggleHTML := `
	<div id="mw-content-text">
	  <span class="toggle-pchampions toggle-p-1champions">雄性</span>
	  <span class="toggle-pchampions toggle-p-2champions">雌性</span>
	  <h4>《Champions》</h4>
	  <h5>可学会的招式</h5>
	  <div class="toggle-content toggle-cchampions toggle-1champions">
	    <table><tr><th>等级</th><th>招式</th><th>PP</th></tr>
	      <tr><td>1</td><td><a title="戏法空间（招式）">戏法空间</a></td><td>5</td></tr>
	    </table>
	  </div>
	  <div class="toggle-content toggle-cchampions toggle-2champions">
	    <table><tr><th>等级</th><th>招式</th><th>PP</th></tr>
	      <tr><td>1</td><td><a title="看我嘛（招式）">看我嘛</a></td><td>20</td></tr>
	    </table>
	  </div>
	</div>`
	ct := ParseLearnsetPage(&snapshot.RawPage{HTML: champToggleHTML}, 99)
	if len(ct["雄性"]) != 1 || ct["雄性"][0].GameVersionCode != "CHAMP" || len(ct["雌性"]) != 1 {
		t.Fatalf("champions learnset parse mismatch: %+v", ct)
	}

	if len(AllFieldEffectSeeds) != 33 {
		t.Fatalf("expected 33 field effect seeds, got %d", len(AllFieldEffectSeeds))
	}
}

func TestSourceLayerHasNoDatabaseImports(t *testing.T) {
	// Architectural guard: internal/source/* must remain pure fetch/parse adapters
	// with zero direct database/SQL/store/service/datasync/battle dependencies.
	forbidden := regexp.MustCompile(`"(database/sql|gorm\.io/[^"]+|github\.com/dop251/goja[^"]*|github\.com/fakedplains/pokemon-localdex/internal/(store|service|datasync|battle|api|worker))"`)
	sourceRoot := filepath.Join("..")
	err := filepath.WalkDir(sourceRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".go") {
			return err
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if m := forbidden.FindString(string(data)); m != "" {
			t.Errorf("%s violates source-layer isolation (imports %s)", path, m)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk source dir: %v", err)
	}
}
