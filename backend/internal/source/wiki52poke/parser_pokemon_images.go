package wiki52poke

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

var (
	reThumbPxPrefix = regexp.MustCompile(`^\d+px-`)
	reImageExt      = regexp.MustCompile(`(?i)\.(png|jpe?g|webp|gif|svg)$`)
	reNoiseImage    = regexp.MustCompile(`(?i)favicon|logo|spritecss|wiki\.png|commons-logo|poweredby_mediawiki|blank\.png`)
	reShinyMarker   = regexp.MustCompile(`(?i)(?:^|[_\-\s])s(?:[_\-.]|$)|spr_[0-9]+s_|shiny|色违|異色|异色`)
	reSpriteMarker  = regexp.MustCompile(`(?i)^(spr|mspr)|sprite|icon`)
	reOfficialMark  = regexp.MustCompile(`(?i)artwork|official|home|poke_capture|cap\d+`)
	reRegionFormImg = regexp.MustCompile(`(?i)mega|alola|galar|hisui|paldea`)
	reNonAlphaNum   = regexp.MustCompile(`[^A-Za-z0-9]+`)
)

// ExtractFileName returns the base media file name stripped of query params and MediaWiki px prefix.
func ExtractFileName(rawURL string) string {
	s := rawURL
	if i := strings.IndexByte(s, '?'); i >= 0 {
		s = s[:i]
	}
	if i := strings.IndexByte(s, '#'); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimRight(s, "/")
	if i := strings.LastIndexByte(s, '/'); i >= 0 {
		s = s[i+1:]
	}
	return reThumbPxPrefix.ReplaceAllString(s, "")
}

// ExtractImageCandidates collects normalized candidate image URLs from <img> and <source> tags.
func ExtractImageCandidates(html string) []string {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil
	}
	return extractImageCandidatesFromDoc(doc)
}

func extractImageCandidatesFromDoc(doc *goquery.Document) []string {
	seen := make(map[string]bool)
	doc.Find("img, source").Each(func(_ int, sel *goquery.Selection) {
		var values []string
		for _, attr := range []string{"src", "data-src"} {
			if v, ok := sel.Attr(attr); ok && strings.TrimSpace(v) != "" {
				values = append(values, v)
			}
		}
		if srcset, ok := sel.Attr("srcset"); ok && srcset != "" {
			for _, part := range strings.Split(srcset, ",") {
				fields := strings.Fields(strings.TrimSpace(part))
				if len(fields) > 0 {
					values = append(values, fields[0])
				}
			}
		}
		for _, val := range values {
			norm := NormalizeMediaURL(strings.TrimSpace(val))
			if norm == "" {
				continue
			}
			fname := ExtractFileName(norm)
			if !reImageExt.MatchString(fname) || reNoiseImage.MatchString(fname) {
				continue
			}
			seen[norm] = true
		}
	})
	urls := make([]string, 0, len(seen))
	for u := range seen {
		urls = append(urls, u)
	}
	sort.Strings(urls)
	return urls
}

// ResolvePokemonImageAssets resolves base (official, shinyOfficial, sprite, shinySprite)
// and per-form (official, shinyOfficial) images from a 52Poké Pokemon detail page.
func ResolvePokemonImageAssets(
	html string,
	dexNumber int,
	nameZh, nameEn string,
	forms []FormPayload,
) (map[string]ImageAsset, map[string]map[string]ImageAsset) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return map[string]ImageAsset{}, map[string]map[string]ImageAsset{}
	}
	return resolvePokemonImageAssetsFromDoc(doc, dexNumber, nameZh, nameEn, forms)
}

func resolvePokemonImageAssetsFromDoc(
	doc *goquery.Document,
	dexNumber int,
	nameZh, nameEn string,
	forms []FormPayload,
) (map[string]ImageAsset, map[string]map[string]ImageAsset) {
	urls := extractImageCandidatesFromDoc(doc)
	var shinyURLs, shinyOfficialURLs []string
	for _, u := range urls {
		fn := ExtractFileName(u)
		if hasShinyMarker(fn) {
			shinyURLs = append(shinyURLs, u)
			if !hasSpriteMarker(fn) {
				shinyOfficialURLs = append(shinyOfficialURLs, u)
			}
		}
	}

	dex3 := fmt.Sprintf("%03d", dexNumber)
	dex4 := fmt.Sprintf("%04d", dexNumber)
	english := strings.ToLower(reNonAlphaNum.ReplaceAllString(nameEn, ""))

	base := make(map[string]ImageAsset)
	if u := pickBestImageURL(urls, func(fn string) int { return scoreBaseImage(fn, dex3, dex4, english, "official") }); u != "" {
		base["official"] = ImageAsset{URL: NormalizeMediaURL(u), Alt: nameZh + "官方图"}
	}
	if u := pickBestImageURL(shinyOfficialURLs, func(fn string) int { return scoreBaseImage(fn, dex3, dex4, english, "shinyOfficial") }); u != "" {
		base["shinyOfficial"] = ImageAsset{URL: NormalizeMediaURL(u), Alt: nameZh + "闪光官方图"}
	}
	if u := pickBestImageURL(urls, func(fn string) int { return scoreBaseImage(fn, dex3, dex4, english, "sprite") }); u != "" {
		base["sprite"] = ImageAsset{URL: NormalizeMediaURL(u), Alt: nameZh + "图像"}
	}
	if u := pickBestImageURL(shinyURLs, func(fn string) int { return scoreBaseImage(fn, dex3, dex4, english, "shinySprite") }); u != "" {
		base["shinySprite"] = ImageAsset{URL: NormalizeMediaURL(u), Alt: nameZh + "闪光图像"}
	}

	formImages := make(map[string]map[string]ImageAsset)
	for _, f := range forms {
		if f.IsDefault || f.NameZh == "" {
			continue
		}
		m := make(map[string]ImageAsset)
		if u := pickBestImageURL(urls, func(fn string) int { return scoreFormImage(fn, dex3, dex4, english, f.NameZh, "official") }); u != "" {
			m["official"] = ImageAsset{URL: NormalizeMediaURL(u), Alt: f.NameZh + "官方图"}
		}
		if u := pickBestImageURL(shinyURLs, func(fn string) int { return scoreFormImage(fn, dex3, dex4, english, f.NameZh, "shinyOfficial") }); u != "" {
			m["shinyOfficial"] = ImageAsset{URL: NormalizeMediaURL(u), Alt: f.NameZh + "闪光官方图"}
		}
		if len(m) > 0 {
			formImages[f.NameZh] = m
		}
	}

	return base, formImages
}

func pickBestImageURL(urls []string, scorer func(fileName string) int) string {
	type cand struct {
		score int
		flen  int
		url   string
	}
	var ranked []cand
	for _, u := range urls {
		fn := ExtractFileName(u)
		s := scorer(fn)
		if s > 0 {
			ranked = append(ranked, cand{score: s, flen: len(fn), url: u})
		}
	}
	if len(ranked) == 0 {
		return ""
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		if ranked[i].flen != ranked[j].flen {
			return ranked[i].flen < ranked[j].flen
		}
		return ranked[i].url < ranked[j].url
	})
	return ranked[0].url
}

func hasShinyMarker(fileName string) bool {
	return reShinyMarker.MatchString(fileName)
}

func hasSpriteMarker(fileName string) bool {
	return reSpriteMarker.MatchString(fileName)
}

func hasOfficialMarker(fileName string) bool {
	return reOfficialMark.MatchString(fileName)
}

func isASCIIAlpha(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
			return false
		}
	}
	return true
}

func scoreBaseImage(fileName, dex3, dex4, english, kind string) int {
	norm := strings.ToLower(fileName)
	score := 0
	if strings.Contains(norm, dex3) {
		score += 5
	}
	if strings.Contains(norm, dex4) {
		score += 5
	}
	if english != "" && strings.Contains(norm, english) {
		score += 6
	}
	if hasSpriteMarker(fileName) {
		if strings.Contains(strings.ToLower(kind), "sprite") {
			score += 7
		} else {
			score -= 4
		}
	}
	if hasOfficialMarker(fileName) {
		if strings.Contains(strings.ToLower(kind), "official") {
			score += 7
		} else {
			score -= 2
		}
	}
	if strings.Contains(norm, "dream") {
		score -= 3
	}
	if strings.Contains(norm, "home") {
		score += 1
	}
	if reRegionFormImg.MatchString(norm) {
		score -= 4
	}
	if hasShinyMarker(fileName) {
		if strings.HasPrefix(kind, "shiny") {
			score += 8
		} else {
			score -= 6
		}
	}
	if kind == "official" && !hasSpriteMarker(fileName) && !hasShinyMarker(fileName) {
		score += 4
	}
	return score
}

func scoreFormImage(fileName, dex3, dex4, english, formNameZh, kind string) int {
	norm := strings.ToLower(fileName)
	hints, antiHints := formImageHints(formNameZh)
	score := 0
	if strings.Contains(norm, dex3) {
		score += 5
	}
	if strings.Contains(norm, dex4) {
		score += 5
	}
	if english != "" && strings.Contains(norm, english) {
		score += 6
	}
	dexSuffix := extractDexSuffix(norm, dex3, dex4)
	hintMatched := false
	for _, hint := range hints {
		if len(hint) <= 2 && isASCIIAlpha(hint) {
			if dexSuffix != "" && dexSuffix == hint {
				score += 10
				hintMatched = true
			}
		} else if strings.Contains(norm, hint) {
			score += 8
			hintMatched = true
		}
	}
	if len(hints) > 0 && !hintMatched {
		score -= 10
	}
	for _, anti := range antiHints {
		if len(anti) <= 2 && isASCIIAlpha(anti) {
			if dexSuffix != "" && dexSuffix == anti {
				score -= 15
			}
		} else if strings.Contains(norm, anti) {
			score -= 15
		}
	}
	if hasOfficialMarker(fileName) {
		score += 7
	}
	if strings.Contains(norm, "home") {
		score += 5
	}
	if strings.Contains(norm, "dream") {
		score -= 5
	}
	if hasSpriteMarker(fileName) {
		if kind == "shinyOfficial" {
			score -= 3
		} else {
			score -= 12
		}
	}
	if hasShinyMarker(fileName) {
		if kind == "shinyOfficial" {
			score += 7
		} else {
			score -= 6
		}
	} else if kind == "shinyOfficial" {
		score -= 5
	}
	return score
}

// extractDexSuffix scans normalizedName for a 1–3 lowercase ASCII form suffix
// immediately following dex4 or dex3 (before '_', '.', or end-of-string), skipping
// MediaWiki "px" width tokens without compiling per-call regular expressions.
func extractDexSuffix(normalizedName, dex3, dex4 string) string {
	for _, dex := range []string{dex4, dex3} {
		if dex == "" {
			continue
		}
		search := normalizedName
		for {
			idx := strings.Index(search, dex)
			if idx < 0 {
				break
			}
			rest := search[idx+len(dex):]
			n := 0
			for n < len(rest) && n < 4 && rest[n] >= 'a' && rest[n] <= 'z' {
				n++
			}
			if n >= 1 && n <= 3 && (n == len(rest) || rest[n] == '_' || rest[n] == '.') {
				suf := rest[:n]
				if suf != "px" {
					return suf
				}
			}
			search = search[idx+1:]
		}
	}
	return ""
}

func formImageHints(nameZh string) (hints []string, antiHints []string) {
	// Gigantamax must be checked before Mega
	if strings.Contains(nameZh, "超极巨") {
		hints = append(hints, "gm", "gigantamax")
	} else if strings.Contains(nameZh, "超级") {
		if strings.Contains(nameZh, "Ｚ") || strings.Contains(nameZh, "Z") {
			hints = append(hints, "mz")
			antiHints = append(antiHints, "m")
		} else {
			hints = append(hints, "m", "mega")
		}
	}

	// Regional forms
	if strings.Contains(nameZh, "阿罗拉") {
		hints = append(hints, "a", "alola")
	}
	if strings.Contains(nameZh, "伽勒尔") {
		hints = append(hints, "g", "galar")
	}
	if strings.Contains(nameZh, "洗翠") {
		hints = append(hints, "h", "hisui")
	}
	if strings.Contains(nameZh, "帕底亚") {
		hints = append(hints, "p", "paldea")
		if strings.Contains(nameZh, "斗战种") {
			hints = []string{"pa"}
			antiHints = append(antiHints, "pb", "pc")
		} else if strings.Contains(nameZh, "火炽种") {
			hints = []string{"pb"}
			antiHints = append(antiHints, "pa", "pc")
		} else if strings.Contains(nameZh, "水澜种") {
			hints = []string{"pc"}
			antiHints = append(antiHints, "pa", "pb")
		}
	}

	// Mega X / Y
	if strings.Contains(nameZh, "X") || strings.Contains(nameZh, "Ｘ") {
		hints = append(hints, "mx", "mega_x", "mega x")
		antiHints = append(antiHints, "my", "mega_y", "mega y")
	} else if strings.Contains(nameZh, "Y") || strings.Contains(nameZh, "Ｙ") {
		hints = append(hints, "my", "mega_y", "mega y")
		antiHints = append(antiHints, "mx", "mega_x", "mega x")
	}

	// Legendary / Special forms
	if strings.Contains(nameZh, "剑之王") || strings.Contains(nameZh, "盾之王") {
		hints = append(hints, "c", "crowned")
	}
	if strings.Contains(nameZh, "起源") {
		hints = append(hints, "o", "origin")
	}
	if strings.Contains(nameZh, "原始") {
		hints = append(hints, "p", "primal")
	}
	if strings.Contains(nameZh, "灵兽") {
		hints = append(hints, "t", "therian")
	}
	if strings.Contains(nameZh, "解放") || strings.Contains(nameZh, "究极") {
		hints = append(hints, "u", "unbound")
	}
	if strings.Contains(nameZh, "骑白马") {
		hints = append(hints, "i", "ice_rider", "ice rider")
		antiHints = append(antiHints, "s", "shadow_rider", "shadow rider")
	} else if strings.Contains(nameZh, "骑黑马") {
		hints = append(hints, "s", "shadow_rider", "shadow rider")
		antiHints = append(antiHints, "i", "ice_rider", "ice rider")
	}
	if strings.Contains(nameZh, "连击流") {
		if strings.Contains(nameZh, "超极巨") {
			hints = []string{"rgm"}
			antiHints = append(antiHints, "gm")
		} else {
			hints = append(hints, "r", "rapid_strike")
		}
	}
	if strings.Contains(nameZh, "黄昏之鬃") {
		hints = append(hints, "dm", "dusk_mane")
		antiHints = append(antiHints, "dw")
	} else if strings.Contains(nameZh, "拂晓之翼") {
		hints = append(hints, "dw", "dawn_wings")
		antiHints = append(antiHints, "dm")
	}
	if strings.Contains(nameZh, "暗黑") {
		hints = append(hints, "b", "black")
		antiHints = append(antiHints, "w")
	} else if strings.Contains(nameZh, "焰白") {
		hints = append(hints, "w", "white")
		antiHints = append(antiHints, "b")
	}
	if strings.Contains(nameZh, "雌性") {
		hints = append(hints, "_f", "female")
	}
	if strings.Contains(nameZh, "太阳的样子") {
		hints = append(hints, "s", "sunny")
		antiHints = append(antiHints, "r", "h")
	} else if strings.Contains(nameZh, "雨水的样子") {
		hints = append(hints, "r", "rainy")
		antiHints = append(antiHints, "s", "h")
	} else if strings.Contains(nameZh, "雪云的样子") {
		hints = append(hints, "h", "snowy")
		antiHints = append(antiHints, "s", "r")
	}
	if strings.Contains(nameZh, "攻击形态") {
		hints = append(hints, "a", "attack")
		antiHints = append(antiHints, "d", "s")
	} else if strings.Contains(nameZh, "防御形态") {
		hints = append(hints, "d", "defense")
		antiHints = append(antiHints, "a", "s")
	} else if strings.Contains(nameZh, "速度形态") {
		hints = append(hints, "s", "speed")
		antiHints = append(antiHints, "a", "d")
	}
	if strings.Contains(nameZh, "砂土蓑衣") {
		hints = append(hints, "s", "sandy")
		antiHints = append(antiHints, "g")
	} else if strings.Contains(nameZh, "垃圾蓑衣") {
		hints = append(hints, "g", "trash")
		antiHints = append(antiHints, "s")
	}
	if strings.Contains(nameZh, "晴天形态") {
		hints = append(hints, "s", "sunshine")
	}
	if strings.Contains(nameZh, "东海") {
		hints = append(hints, "e", "east")
	}
	if strings.Contains(nameZh, "加热") {
		hints = append(hints, "h", "heat")
		antiHints = append(antiHints, "w", "fa", "f", "m")
	} else if strings.Contains(nameZh, "清洗") {
		hints = append(hints, "w", "wash")
		antiHints = append(antiHints, "h", "fa", "f", "m")
	} else if strings.Contains(nameZh, "结冰") {
		hints = append(hints, "f", "frost")
		antiHints = append(antiHints, "h", "w", "fa", "m")
	} else if strings.Contains(nameZh, "旋转") {
		hints = append(hints, "fa", "fan")
		antiHints = append(antiHints, "h", "w", "f", "m")
	} else if strings.Contains(nameZh, "切割") {
		hints = append(hints, "m", "mow")
		antiHints = append(antiHints, "h", "w", "f", "fa")
	}
	if strings.Contains(nameZh, "天空形态") {
		hints = append(hints, "s", "sky")
	}
	if strings.Contains(nameZh, "蓝条纹") {
		hints = append(hints, "b", "blue")
		antiHints = append(antiHints, "w")
	} else if strings.Contains(nameZh, "白条纹") {
		hints = append(hints, "w", "white_stripe")
		antiHints = append(antiHints, "b")
	}
	if strings.Contains(nameZh, "达摩模式") {
		if strings.Contains(nameZh, "伽勒尔") {
			hints = append(hints, "gz")
			antiHints = append(antiHints, "z", "g")
		} else {
			hints = append(hints, "z", "zen")
			antiHints = append(antiHints, "gz")
		}
	}
	if strings.Contains(nameZh, "夏天的样子") {
		hints = append(hints, "s", "summer")
		antiHints = append(antiHints, "a", "w")
	} else if strings.Contains(nameZh, "秋天的样子") {
		hints = append(hints, "a", "autumn")
		antiHints = append(antiHints, "s", "w")
	} else if strings.Contains(nameZh, "冬天的样子") {
		hints = append(hints, "w", "winter")
		antiHints = append(antiHints, "s", "a")
	}
	if strings.Contains(nameZh, "觉悟") {
		hints = append(hints, "r", "resolute")
	}
	if strings.Contains(nameZh, "舞步") {
		hints = append(hints, "p", "pirouette")
	}
	if strings.Contains(nameZh, "牵绊变身") {
		hints = append(hints, "a", "ash")
	}
	if strings.Contains(nameZh, "永恒之花") {
		hints = append(hints, "e", "eternal")
	}
	if strings.Contains(nameZh, "刀剑形态") {
		hints = append(hints, "b", "blade")
	}
	if strings.Contains(nameZh, "小颗种") {
		hints = append(hints, "sm", "small")
		antiHints = append(antiHints, "la", "su")
	} else if strings.Contains(nameZh, "大颗种") {
		hints = append(hints, "la", "large")
		antiHints = append(antiHints, "sm", "su")
	} else if strings.Contains(nameZh, "巨颗种") {
		hints = append(hints, "su", "super")
		antiHints = append(antiHints, "sm", "la")
	}
	if strings.Contains(nameZh, "放松模式") {
		hints = append(hints, "n", "neutral")
	}
	if strings.Contains(nameZh, "１０％") || strings.Contains(nameZh, "10%") {
		hints = append(hints, "t", "ten")
		antiHints = append(antiHints, "c")
	} else if strings.Contains(nameZh, "完全体") {
		hints = append(hints, "c", "complete")
		antiHints = append(antiHints, "t")
	}
	if strings.Contains(nameZh, "啪滋啪滋") {
		hints = append(hints, "po")
		antiHints = append(antiHints, "pa", "se")
	} else if strings.Contains(nameZh, "呼拉呼拉") {
		hints = append(hints, "pa")
		antiHints = append(antiHints, "po", "se")
	} else if strings.Contains(nameZh, "轻盈轻盈") {
		hints = append(hints, "se")
		antiHints = append(antiHints, "pa", "po")
	}
	if strings.Contains(nameZh, "黑夜的样子") {
		hints = append(hints, "mn", "midnight")
		antiHints = append(antiHints, "d")
	} else if strings.Contains(nameZh, "黄昏的样子") {
		hints = append(hints, "d", "dusk")
		antiHints = append(antiHints, "mn")
	}
	if strings.Contains(nameZh, "鱼群") {
		hints = append(hints, "sc", "school")
	}
	if strings.Contains(nameZh, "核心") {
		hints = append(hints, "r", "core")
	}
	if strings.Contains(nameZh, "现形") {
		hints = append(hints, "b", "busted")
	}
	if strings.Contains(nameZh, "５００年前") || strings.Contains(nameZh, "500年前") {
		if strings.Contains(nameZh, "超级") {
			hints = append(hints, "om")
			antiHints = append(antiHints, "m", "o")
		} else {
			hints = append(hints, "o", "original")
			antiHints = append(antiHints, "om")
		}
	}
	if strings.Contains(nameZh, "一口吞") {
		hints = append(hints, "go", "gorging")
		antiHints = append(antiHints, "gu")
	} else if strings.Contains(nameZh, "大口吞") {
		hints = append(hints, "gu", "gulping")
		antiHints = append(antiHints, "go")
	}
	if strings.Contains(nameZh, "低调") {
		hints = append(hints, "l", "low_key")
	}
	if strings.Contains(nameZh, "解冻头") {
		hints = append(hints, "nf", "noice")
	}
	if strings.Contains(nameZh, "空腹花纹") {
		hints = append(hints, "hm", "hangry")
	}
	if strings.Contains(nameZh, "无极巨化") {
		hints = append(hints, "e", "eternamax")
	}
	if strings.Contains(nameZh, "阿爸") {
		hints = append(hints, "d", "dada")
	}
	if strings.Contains(nameZh, "赫月") {
		hints = append(hints, "b", "bloodmoon")
	}
	if strings.Contains(nameZh, "四只家庭") {
		hints = append(hints, "f", "family")
	}
	if strings.Contains(nameZh, "蓝羽毛") {
		hints = append(hints, "b", "blue")
		antiHints = append(antiHints, "y", "w")
	} else if strings.Contains(nameZh, "黄羽毛") {
		hints = append(hints, "y", "yellow")
		antiHints = append(antiHints, "b", "w")
	} else if strings.Contains(nameZh, "白羽毛") {
		hints = append(hints, "w", "white")
		antiHints = append(antiHints, "b", "y")
	}
	if strings.Contains(nameZh, "全能形态") {
		hints = append(hints, "h", "hero")
	}
	if strings.Contains(nameZh, "下垂姿势") {
		if strings.Contains(nameZh, "超级") {
			hints = append(hints, "dm")
			antiHints = append(antiHints, "sm", "m", "d", "s")
		} else {
			hints = append(hints, "d", "droopy")
			antiHints = append(antiHints, "s")
		}
	} else if strings.Contains(nameZh, "平挺姿势") {
		if strings.Contains(nameZh, "超级") {
			hints = append(hints, "sm")
			antiHints = append(antiHints, "dm", "m", "d", "s")
		} else {
			hints = append(hints, "s", "stretchy")
			antiHints = append(antiHints, "d")
		}
	}
	if strings.Contains(nameZh, "三节形态") {
		hints = append(hints, "th", "three")
	}
	if strings.Contains(nameZh, "徒步形态") {
		hints = append(hints, "r", "roaming")
	}
	if strings.Contains(nameZh, "水井面具") {
		hints = append(hints, "w", "wellspring")
		antiHints = append(antiHints, "h", "hearthflame", "c", "cornerstone")
	} else if strings.Contains(nameZh, "火灶面具") {
		hints = append(hints, "h", "hearthflame")
		antiHints = append(antiHints, "w", "wellspring", "c", "cornerstone")
	} else if strings.Contains(nameZh, "础石面具") {
		hints = append(hints, "c", "cornerstone")
		antiHints = append(antiHints, "w", "wellspring", "h", "hearthflame")
	}
	if strings.Contains(nameZh, "太晶形态") {
		hints = append(hints, "t", "terastal")
		antiHints = append(antiHints, "s", "stellar")
	} else if strings.Contains(nameZh, "星晶形态") {
		hints = append(hints, "s", "stellar")
		antiHints = append(antiHints, "t", "terastal")
	}
	return hints, antiHints
}
