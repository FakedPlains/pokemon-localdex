package wiki52poke

import (
	"fmt"
	"net/url"
	"strings"
)

// BuildWikiURL constructs a 52Poké Wiki URL for a page title.
func BuildWikiURL(title string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		return ""
	}
	if strings.HasPrefix(title, "http://") || strings.HasPrefix(title, "https://") {
		return title
	}
	title = strings.TrimPrefix(title, "/wiki/")
	title = strings.TrimPrefix(title, "/")
	parts := strings.Split(title, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(strings.ReplaceAll(p, " ", "_"))
	}
	return BaseWikiURL + "/wiki/" + strings.Join(parts, "/")
}

// ResolveWikiHref resolves a relative or absolute href from a 52Poké page.
func ResolveWikiHref(href string) string {
	href = strings.TrimSpace(href)
	if href == "" || strings.HasPrefix(href, "#") || strings.HasPrefix(href, "javascript:") {
		return ""
	}
	if strings.HasPrefix(href, "//") {
		return "https:" + href
	}
	if strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://") {
		return href
	}
	if strings.HasPrefix(href, "/") {
		return BaseWikiURL + href
	}
	return BaseWikiURL + "/wiki/" + href
}

// BuildMovePageURL builds the 52Poké detail page URL for a move.
func BuildMovePageURL(nameZh string) string {
	return BuildWikiURL(fmt.Sprintf("%s（招式）", strings.TrimSpace(nameZh)))
}

// BuildAbilityPageURL builds the 52Poké detail page URL for an ability.
func BuildAbilityPageURL(nameZh string) string {
	return BuildWikiURL(fmt.Sprintf("%s（特性）", strings.TrimSpace(nameZh)))
}

// BuildItemPageURL builds the 52Poké detail page URL for an item.
func BuildItemPageURL(nameZh string) string {
	return BuildWikiURL(fmt.Sprintf("%s（道具）", strings.TrimSpace(nameZh)))
}

// BuildLearnsetPageURL builds the 52Poké learnset subpage URL for a Pokemon and generation.
// Matches 52Poké's actual subpage naming: "<name>/第X世代招式表" and "<name>/Champions招式表".
func BuildLearnsetPageURL(pokemonNameZh string, generation int) string {
	name := strings.TrimSpace(pokemonNameZh)
	if name == "" {
		return ""
	}
	if generation == 99 {
		return BuildWikiURL(fmt.Sprintf("%s/Champions招式表", name))
	}
	genLabel, ok := GenerationNames[generation]
	if !ok {
		return ""
	}
	return BuildWikiURL(fmt.Sprintf("%s/%s招式表", name, genLabel))
}

// NormalizeMediaURL converts MediaWiki /thumb/ URLs to full-resolution media URLs.
func NormalizeMediaURL(rawURL string) string {
	absolute := ResolveWikiHref(rawURL)
	if absolute == "" || !strings.Contains(absolute, "/thumb/") {
		return absolute
	}
	idx := strings.Index(absolute, "/thumb/")
	prefix := absolute[:idx]
	tail := absolute[idx+len("/thumb/"):]
	parts := strings.Split(tail, "/")
	if len(parts) < 3 {
		return absolute
	}
	return fmt.Sprintf("%s/%s/%s/%s", prefix, parts[0], parts[1], parts[2])
}

// WithZhHansVariant ensures a 52Poké wiki URL requests Simplified Chinese (variant=zh-hans).
func WithZhHansVariant(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	if !strings.Contains(parsed.Host, "52poke.com") {
		return rawURL
	}
	q := parsed.Query()
	if q.Get("variant") == "" {
		q.Set("variant", "zh-hans")
		parsed.RawQuery = q.Encode()
	}
	return parsed.String()
}
