package wiki52poke

import (
	"fmt"
	"net/url"
	"strings"
)

func is52PokeHost(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	return h == "52poke.com" || strings.HasSuffix(h, ".52poke.com")
}

func isAllowed52PokeURL(raw string, wikiOnly bool) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return false
	}
	if parsed.User != nil {
		return false
	}
	port := parsed.Port()
	if port != "" && !((scheme == "http" && port == "80") || (scheme == "https" && port == "443")) {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if wikiOnly {
		return host == "wiki.52poke.com"
	}
	return is52PokeHost(host)
}

func resolveAllowedHref(href string, wikiOnly bool) string {
	href = strings.TrimSpace(href)
	if href == "" || strings.HasPrefix(href, "#") {
		return ""
	}
	lower := strings.ToLower(href)
	if strings.HasPrefix(lower, "javascript:") || strings.HasPrefix(lower, "data:") || strings.HasPrefix(lower, "mailto:") {
		return ""
	}
	var candidate string
	switch {
	case strings.HasPrefix(href, "//"):
		candidate = "https:" + href
	case strings.HasPrefix(lower, "http://"), strings.HasPrefix(lower, "https://"):
		candidate = href
	case strings.HasPrefix(href, "/"):
		candidate = BaseWikiURL + href
	default:
		if strings.Contains(href, "://") {
			return ""
		}
		candidate = BaseWikiURL + "/wiki/" + href
	}
	if !isAllowed52PokeURL(candidate, wikiOnly) {
		return ""
	}
	return candidate
}

// BuildWikiURL constructs a 52Poké Wiki URL for a page title.
// Full http(s) URLs are accepted only if they point to wiki.52poke.com.
func BuildWikiURL(title string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		return ""
	}
	lower := strings.ToLower(title)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		if !isAllowed52PokeURL(title, true) {
			return ""
		}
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
// Absolute URLs are restricted to wiki.52poke.com to prevent SSRF via untrusted HTML links.
func ResolveWikiHref(href string) string {
	return resolveAllowedHref(href, true)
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
// Absolute URLs are restricted to 52poke.com and its subdomains (e.g. media/s1/s2.52poke.com).
func NormalizeMediaURL(rawURL string) string {
	absolute := resolveAllowedHref(rawURL, false)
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
	if !is52PokeHost(parsed.Hostname()) {
		return rawURL
	}
	q := parsed.Query()
	if q.Get("variant") == "" {
		q.Set("variant", "zh-hans")
		parsed.RawQuery = q.Encode()
	}
	return parsed.String()
}
