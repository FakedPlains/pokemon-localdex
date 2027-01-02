package wiki52poke

import "testing"

func makeEvoCardHTML(name, formLabel, stageLabel string) string {
	formHTML := ""
	if formLabel != "" {
		formHTML = "<br/><small>" + formLabel + "</small>"
	}
	return `<table><tbody>
		<tr><td><small>` + stageLabel + `</small></td></tr>
		<tr><td class="textblack"><a href="/wiki/` + name + `">` + name + `</a>` + formHTML + `</td></tr>
	</tbody></table>`
}

func makeLinearEvoTableHTML(fromCard, condText, toCard string) string {
	return `<table class="roundy"><tbody><tr>
		<td>` + fromCard + `</td>
		<td>` + condText + `</td>
		<td>` + toCard + `</td>
	</tr></tbody></table>`
}

func TestParseEvolutionChain_MultipleRegionalTablesAndDivWrappers(t *testing.T) {
	// Classic MediaWiki <h3>进化</h3> with two regional tables separated by <h4> and a <div> wrapper
	// (modeling Wooper Johto/Paldea and Meowth Kanto/Alola/Galar multi-table pages).
	html := `<html><body><div class="mw-parser-output">
		<h3><span class="mw-headline" id="进化">进化</span></h3>
		<h4>关都的样子</h4>
		` + makeLinearEvoTableHTML(
		makeEvoCardHTML("喵喵", "", "未进化"),
		"等级28以上 →",
		makeEvoCardHTML("猫老大", "", "1阶进化"),
	) + `
		<div class="tabber">
			` + makeLinearEvoTableHTML(
		makeEvoCardHTML("喵喵", "阿罗拉的样子", "未进化"),
		"亲密度220以上 →",
		makeEvoCardHTML("猫老大", "阿罗拉的样子", "1阶进化"),
	) + `
			` + makeLinearEvoTableHTML(
		makeEvoCardHTML("喵喵", "伽勒尔的样子", "未进化"),
		"等级28以上 →",
		makeEvoCardHTML("喵头目", "", "1阶进化"),
	) + `
		</div>
		<h3><span class="mw-headline" id="属性相性">属性相性</span></h3>
		` + makeLinearEvoTableHTML(
		makeEvoCardHTML("错误泄漏源", "", "未进化"),
		"等级99 →",
		makeEvoCardHTML("错误泄漏目标", "", "1阶进化"),
	) + `
	</div></body></html>`

	steps := ParseEvolutionChain(html, "喵喵")
	if len(steps) != 3 {
		t.Fatalf("expected 3 regional evolution steps across all tables in section, got %d: %+v", len(steps), steps)
	}

	seen := map[string]bool{}
	for _, s := range steps {
		seen[evoStepKey(s.FromName, s.FromForm, s.ToName, s.ToForm)] = true
	}
	want := []string{
		evoStepKey("喵喵", "", "猫老大", ""),
		evoStepKey("喵喵", "阿罗拉的样子", "猫老大", "阿罗拉的样子"),
		evoStepKey("喵喵", "伽勒尔的样子", "喵头目", ""),
	}
	for _, k := range want {
		if !seen[k] {
			t.Fatalf("missing expected regional step %q in %+v", k, steps)
		}
	}
	if seen[evoStepKey("错误泄漏源", "", "错误泄漏目标", "")] {
		t.Fatalf("parser leaked past next <h3> section boundary: %+v", steps)
	}
}

func TestParseEvolutionChain_StopsAtNextSectionBoundaryAndSupportsMWHeadingWrapper(t *testing.T) {
	// Case 1: Empty <h3>进化</h3> must NOT leak into a later section's table.
	emptyHTML := `<html><body><div class="mw-parser-output">
		<h3><span class="mw-headline" id="进化">进化</span></h3>
		<p>该宝可梦不能进化。</p>
		<h3><span class="mw-headline" id="其他">其他</span></h3>
		` + makeLinearEvoTableHTML(
		makeEvoCardHTML("乌波", "", "未进化"),
		"等级20以上 →",
		makeEvoCardHTML("沼王", "", "1阶进化"),
	) + `
	</div></body></html>`

	if got := ParseEvolutionChain(emptyHTML, "百变怪"); len(got) != 0 {
		t.Fatalf("expected 0 steps when evolution section has no table, got %+v", got)
	}

	// Case 2: MediaWiki 1.42+ <div class="mw-heading mw-heading3"> wrapper with two regional tables.
	mw142HTML := `<html><body><div class="mw-parser-output">
		<div class="mw-heading mw-heading3"><h3 id="进化">进化</h3></div>
		` + makeLinearEvoTableHTML(
		makeEvoCardHTML("乌波", "", "未进化"),
		"等级20以上 →",
		makeEvoCardHTML("沼王", "", "1阶进化"),
	) + `
		` + makeLinearEvoTableHTML(
		makeEvoCardHTML("乌波", "帕底亚的样子", "未进化"),
		"等级20以上 →",
		makeEvoCardHTML("土王", "", "1阶进化"),
	) + `
		<div class="mw-heading mw-heading2"><h2 id="能力">能力</h2></div>
		` + makeLinearEvoTableHTML(
		makeEvoCardHTML("越界源", "", "未进化"),
		"等级10 →",
		makeEvoCardHTML("越界目标", "", "1阶进化"),
	) + `
	</div></body></html>`

	steps := ParseEvolutionChain(mw142HTML, "乌波")
	if len(steps) != 2 {
		t.Fatalf("expected 2 Wooper regional steps under mw-heading3 wrapper, got %d: %+v", len(steps), steps)
	}
}
