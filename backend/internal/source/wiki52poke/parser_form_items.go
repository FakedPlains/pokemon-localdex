package wiki52poke

import (
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// FormItemBinding represents a required held-item binding extracted from 52Poké Wiki HTML.
type FormItemBinding struct {
	PokemonNameZh string `json:"pokemonNameZh"`
	FormNameZh    string `json:"formNameZh"`
	ItemNameZh    string `json:"itemNameZh"`
	FormType      string `json:"formType"`
	Source        string `json:"source"`
}

var reMegaStoneText = regexp.MustCompile(`(.{2,6}?)进化石([XYZ])?`)

// ExtractMegaBindings parses Mega Stone bindings from the 52Poké 超级进化 page.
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
		maxCol := max(itemCol, pokeCol)
		table.Find("tr").Each(func(_ int, tr *goquery.Selection) {
			// Skip header-only rows (tr[0] / repeated section headers containing only <th>)
			// so column titles never produce spurious "宝可梦 -> 进化石" bindings.
			if tr.Find("td").Length() == 0 {
				return
			}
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
			if pokeName == "" || itemName == "" || pokeName == "宝可梦" || itemName == "进化石" {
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
