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

func TestNormalizePokemonDetailPagePerFormMetadataAndGigantamaxWeight(t *testing.T) {
	html := `
	<div class="mw-parser-output">
		<table class="roundy">
			<tr>
				<th class="_toggler_show-form1 bgl-火 bd-飞行">喷火龙</th>
				<th class="_toggler_show-form2 bgl-火 bd-龙">超级喷火龙X</th>
				<th class="_toggler_show-form3 bgl-火 bd-飞行">超极巨化喷火龙</th>
			</tr>
		</table>
		<div class="_toggle form1">
			<table class="fulltable">
				<tr><td><a title="分类">分类</a><table><tr><td>火焰宝可梦</td></tr></table></td></tr>
				<tr><td><a title="身高">身高</a><table><tr><td>1.7m</td></tr></table></td></tr>
				<tr><td><a title="体重">体重</a><table><tr><td>90.5kg</td></tr></table></td></tr>
			</table>
		</div>
		<div class="_toggle form2">
			<table class="fulltable">
				<tr><td><a title="分类">分类</a><table><tr><td>火焰宝可梦</td></tr></table></td></tr>
				<tr><td><a title="身高">身高</a><table><tr><td>1.7m</td></tr></table></td></tr>
				<tr><td><a title="体重">体重</a><table><tr><td>110.5kg</td></tr></table></td></tr>
			</table>
		</div>
		<div class="_toggle form3">
			<table class="fulltable">
				<tr><td><a title="分类">分类</a><table><tr><td>火焰宝可梦</td></tr></table></td></tr>
				<tr><td><a title="身高">身高</a><table><tr><td>28.0m+</td></tr></table></td></tr>
				<tr><td><a title="体重">体重</a><table><tr><td>???.?kg</td></tr></table></td></tr>
			</table>
		</div>
	</div>`
	payload := NormalizePokemonDetailPage(&snapshot.RawPage{HTML: html}, PokemonSeed{
		DexNumber: 6, NameZh: "喷火龙", NameEn: "Charizard", Generations: []int{1, 6, 8, 9},
	})
	if payload.HeightM == nil || *payload.HeightM != 1.7 || payload.WeightKg == nil || *payload.WeightKg != 90.5 {
		t.Fatalf("unexpected default species meta: height=%v weight=%v", payload.HeightM, payload.WeightKg)
	}
	byName := make(map[string]FormPayload, len(payload.Forms))
	for _, f := range payload.Forms {
		byName[f.NameZh] = f
	}
	def := byName["喷火龙"]
	if def.IntroducedGeneration == nil || *def.IntroducedGeneration != 1 || def.WeightKg == nil || *def.WeightKg != 90.5 {
		t.Fatalf("unexpected default form meta: %+v", def)
	}
	megaX := byName["超级喷火龙X"]
	if megaX.WeightKg == nil || *megaX.WeightKg != 110.5 || megaX.IntroducedGeneration == nil || *megaX.IntroducedGeneration != 6 {
		t.Fatalf("unexpected Mega X form meta: %+v", megaX)
	}
	gmax := byName["超极巨化喷火龙"]
	if gmax.HeightM == nil || *gmax.HeightM != 28.0 {
		t.Fatalf("expected Gigantamax height 28.0m, got %v", gmax.HeightM)
	}
	if gmax.WeightKg != nil {
		t.Fatalf("Gigantamax with ???.?kg must NOT inherit base weight, got %v", *gmax.WeightKg)
	}
	if gmax.IntroducedGeneration == nil || *gmax.IntroducedGeneration != 8 {
		t.Fatalf("expected Gigantamax introducedGeneration=8, got %v", gmax.IntroducedGeneration)
	}
}

func TestExtractTypeAndAbilityChanges(t *testing.T) {
	// 1. Clefable: Gen 1-5 Normal -> Gen 6+ Fairy
	clefableHTML := `<div id="mw-content-text"><div class="mw-parser-output">
		<p><b>皮可西</b>是<a title="妖精（属性）">妖精属性</a>宝可梦。在<a title="第六世代">第六世代</a>前是<a title="一般（属性）">一般属性</a>的宝可梦。</p>
	</div></div>`
	tc := ExtractTypeChanges(clefableHTML, "皮可西")
	if len(tc) != 1 || tc[0].BeforeGeneration != 6 || tc[0].PrimaryType != "一般" || tc[0].SecondaryType != "" || tc[0].ApplyToAllForms {
		t.Fatalf("Clefable ExtractTypeChanges unexpected: %+v", tc)
	}

	// 2. Magnemite: Gen 1 Electric -> Gen 2+ Electric/Steel
	magnemiteHTML := `<div id="mw-content-text"><div class="mw-parser-output">
		<p><b>小磁怪</b>是电属性和钢属性宝可梦。在<a title="第一世代">第一世代</a>是电属性宝可梦。</p>
	</div></div>`
	tc = ExtractTypeChanges(magnemiteHTML, "小磁怪")
	if len(tc) != 1 || tc[0].BeforeGeneration != 2 || tc[0].PrimaryType != "电" || tc[0].SecondaryType != "" {
		t.Fatalf("Magnemite ExtractTypeChanges unexpected: %+v", tc)
	}

	// 3. Rotom: Gen 4 all forms Electric/Ghost -> Gen 5+ distinct secondary types
	rotomHTML := `<div id="mw-content-text"><div class="mw-parser-output">
		<p>在<a title="第四世代">第四世代</a>中，洛托姆的所有形态都是<a title="电（属性）">电属性</a>／<a title="幽灵（属性）">幽灵属性</a>组合。</p>
	</div></div>`
	tc = ExtractTypeChanges(rotomHTML, "洛托姆")
	if len(tc) != 1 || tc[0].BeforeGeneration != 5 || tc[0].PrimaryType != "电" || tc[0].SecondaryType != "幽灵" || !tc[0].ApplyToAllForms {
		t.Fatalf("Rotom ExtractTypeChanges unexpected: %+v", tc)
	}

	// 4. Gengar: Levitate before Gen 7 (normal ability) + Zapdos: Lightning Rod in Gen 5 (hidden ability)
	gengarHTML := `<div id="mw-content-text"><div class="mw-parser-output">
		<p>耿鬼在<a title="第七世代">第七世代</a>前，特性为<a title="飘浮（特性）">飘浮</a>。</p>
	</div></div>`
	ac := ExtractAbilityChanges(gengarHTML)
	if len(ac) != 1 || ac[0].BeforeGeneration != 7 || ac[0].Ability != "飘浮" || ac[0].IsHidden {
		t.Fatalf("Gengar ExtractAbilityChanges unexpected: %+v", ac)
	}

	zapdosHTML := `<div id="mw-content-text"><div class="mw-parser-output">
		<ul><li>在<a title="第五世代">第五世代</a>的内部数据中，隐藏特性为<a title="避雷针（特性）">避雷针</a>。</li>
		<li>直到<a title="第六世代">第六世代</a>才有获得隐藏特性的途径，但隐藏特性被改为<a title="静电（特性）">静电</a>。</li></ul>
	</div></div>`
	ac = ExtractAbilityChanges(zapdosHTML)
	if len(ac) != 1 || ac[0].BeforeGeneration != 6 || ac[0].Ability != "避雷针" || !ac[0].IsHidden {
		t.Fatalf("Zapdos ExtractAbilityChanges unexpected: %+v", ac)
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

func TestExtractGenerationChangesStructuredTablesNoDuplication(t *testing.T) {
	// Real 52Poké Wiki DOM pattern from 岩崩（招式）: plain Gen 2 bullet, nested Legends: Arceus
	// table with colspan/rowspan, and nested Champions KV table with mw-collapsible adjustment history.
	html := `
	<h2><span class="mw-headline" id="招式变更">招式变更</span></h2>
	<h3><span class="mw-headline" id="第二世代">第二世代</span></h3>
	<ul><li>增加效果：<b>岩崩有30%的几率使尚未行动的目标陷入畏缩状态。</b></li></ul>
	<h3><span class="mw-headline" id="仅在《传说_阿尔宙斯》中">仅在《传说 阿尔宙斯》中</span></h3>
	<table class="b-岩石 bgl-LA roundy"><tbody>
		<tr><td><b>传说 阿尔宙斯</b></td></tr>
		<tr><td>
			<table class="a-c"><tbody>
				<tr><th>ＰＰ</th><td> 10</td><td>迅疾</td><td>刚猛</td></tr>
				<tr><th>威力</th><td> 75</td><td> 60</td><td> 90</td></tr>
				<tr><th>命中</th><td colspan="2"> 90</td><td> 100</td></tr>
				<tr><th rowspan="3">效果</th><td colspan="3"><small>—</small></td></tr>
				<tr><td>迅疾</td><td colspan="2"><small>—</small></td></tr>
				<tr><td>刚猛</td><td colspan="2"><small>—</small></td></tr>
			</tbody></table>
		</td></tr>
	</tbody></table>
	<h3><span class="mw-headline" id="仅在《Champions》中">仅在《Champions》中</span></h3>
	<table class="b-岩石 roundy"><tbody>
		<tr><td><b>Champions</b><small>（赛制M-D起，版本1.3.0）</small></td></tr>
		<tr><td>
			<table class="a-c"><tbody>
				<tr><th>属性</th><td>岩石</td><th>分类</th><td>物理</td></tr>
				<tr><th>威力</th><td>75</td><th>命中</th><td>95</td></tr>
				<tr><th>PP</th><td>12</td><th>优先度</th><td>0</td></tr>
				<tr><th>效果</th><td colspan="3">攻击目标造成伤害。有20%的几率使目标陷入畏缩状态。</td></tr>
				<tr><td colspan="4"><div class="mw-collapsible mw-collapsed"><b>Champions调整历史</b><span class="mw-collapsible-toggle">[折叠]</span><div class="mw-collapsible-content">
					<p><b>赛制M-D起</b>（版本1.3.0），对照赛制M-C</p>
					<ul><li>命中：<b>90</b> → <b>95</b></li><li>畏缩概率：<b>30%</b> → <b>20%</b></li></ul>
				</div></div></td></tr>
			</tbody></table>
		</td></tr>
	</tbody></table>
	<h2>下一章节</h2>`

	recs := ExtractGenerationChanges(html, "招式变更", 2)
	if len(recs) != 3 {
		t.Fatalf("expected 3 generation records, got %d: %+v", len(recs), recs)
	}

	// 1. Plain list: no structured payload needed
	if recs[0].Generation != 2 || recs[0].Structured != nil {
		t.Fatalf("Gen 2 record should stay plain text without structured payload: %+v", recs[0])
	}
	if !strings.Contains(recs[0].Description, "岩崩有30%的几率") {
		t.Fatalf("unexpected Gen 2 description: %q", recs[0].Description)
	}

	// 2. Legends: Arceus nested table: structured table + no 3x duplication
	la := recs[1]
	if la.Generation != 8 || la.GameVersionCode != "LA" || !la.VersionExclusive {
		t.Fatalf("unexpected LA metadata: %+v", la)
	}
	if strings.Count(la.Description, "威力") != 1 || !strings.Contains(la.Description, "威力:75(迅疾 60 / 刚猛 90)") {
		t.Fatalf("LA description should be deduplicated and readable, got:\n%s", la.Description)
	}
	if la.Structured == nil || len(la.Structured.Blocks) != 1 || la.Structured.Blocks[0].Type != "table" {
		t.Fatalf("expected 1 structured table block for LA, got: %+v", la.Structured)
	}
	tbl := la.Structured.Blocks[0]
	if tbl.Title != "传说 阿尔宙斯" || len(tbl.Rows) != 6 {
		t.Fatalf("unexpected LA table title/rows: title=%q rows=%d", tbl.Title, len(tbl.Rows))
	}
	if tbl.Rows[2][1].ColSpan != 2 || tbl.Rows[3][0].RowSpan != 3 {
		t.Fatalf("expected colspan=2 on 命中 and rowspan=3 on 效果, got rows[2]=%+v rows[3]=%+v", tbl.Rows[2], tbl.Rows[3])
	}

	// 3. Champions nested KV table + collapsible history: no duplication & clean blocks
	ch := recs[2]
	if ch.Generation != 99 || ch.GameVersionCode != "CHAMP" || !ch.VersionExclusive {
		t.Fatalf("unexpected Champions metadata: %+v", ch)
	}
	if strings.Count(ch.Description, "属性:岩石") != 1 || strings.Count(ch.Description, "Champions调整历史") != 1 {
		t.Fatalf("Champions description duplicated or missing sections:\n%s", ch.Description)
	}
	if strings.Contains(ch.Description, "[折叠]") {
		t.Fatalf("Champions description leaked collapsible toggle text:\n%s", ch.Description)
	}
	if ch.Structured == nil || len(ch.Structured.Blocks) != 2 {
		t.Fatalf("expected 2 structured blocks (kv + collapsible) for Champions, got: %+v", ch.Structured)
	}
	kv, coll := ch.Structured.Blocks[0], ch.Structured.Blocks[1]
	if kv.Type != "kv" || len(kv.Pairs) != 7 || !kv.Pairs[6].Full || kv.Pairs[6].Label != "效果" {
		t.Fatalf("unexpected Champions KV block: %+v", kv)
	}
	if coll.Type != "collapsible" || coll.Title != "Champions调整历史" || len(coll.Children) != 2 {
		t.Fatalf("unexpected Champions collapsible block: %+v", coll)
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
