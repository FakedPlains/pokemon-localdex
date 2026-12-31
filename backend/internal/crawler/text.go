package crawler

import (
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/longbridgeapp/opencc"
	"golang.org/x/text/unicode/norm"
)

var (
	openccOnce sync.Once
	openccConv *opencc.OpenCC

	reWhitespace      = regexp.MustCompile(`\s+`)
	reRefTag          = regexp.MustCompile(`\[\d+\]|\[注\s*\d+\]|\[来源请求\]`)
	reMultiNewline    = regexp.MustCompile(`\n{3,}`)
	reNonSlug         = regexp.MustCompile(`[^\p{L}\p{N}]+`)
	reGenCN           = regexp.MustCompile(`第([一二三四五六七八九十\d]+)世代`)
	reGenNum          = regexp.MustCompile(`(?i)gen(?:eration)?\s*(\d+)`)
	reIntExtract      = regexp.MustCompile(`-?\d+`)
	reFloatExtract    = regexp.MustCompile(`-?\d+(?:\.\d+)?`)
	reEditBracket     = regexp.MustCompile(`\[编辑\]`)
	reZeroWidth       = regexp.MustCompile("[\u200b\u200c\u200d\u200e\u200f\ufeff]")
)

func getOpenCC() *opencc.OpenCC {
	openccOnce.Do(func() {
		if cc, err := opencc.New("t2s"); err == nil {
			openccConv = cc
		}
	})
	return openccConv
}

// ToSimplified converts Traditional Chinese to Simplified Chinese via OpenCC (t2s)
// after NFKC normalization.
func ToSimplified(s string) string {
	if s == "" {
		return ""
	}
	normalized := norm.NFKC.String(s)
	cc := getOpenCC()
	if cc == nil {
		return normalized
	}
	out, err := cc.Convert(normalized)
	if err != nil {
		return normalized
	}
	return out
}

// NormalizeNFKC applies Unicode NFKC normalization.
func NormalizeNFKC(s string) string {
	return norm.NFKC.String(s)
}

// CleanInlineText strips zero-width chars, collapses whitespace, and trims.
func CleanInlineText(s string) string {
	if s == "" {
		return ""
	}
	s = norm.NFKC.String(s)
	s = reZeroWidth.ReplaceAllString(s, "")
	s = reEditBracket.ReplaceAllString(s, "")
	s = reWhitespace.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// CleanBlockText cleans multi-line wiki text, removing citation tags and normalizing blank lines.
func CleanBlockText(s string) string {
	if s == "" {
		return ""
	}
	s = norm.NFKC.String(s)
	s = reZeroWidth.ReplaceAllString(s, "")
	s = reRefTag.ReplaceAllString(s, "")
	s = reEditBracket.ReplaceAllString(s, "")
	lines := strings.Split(s, "\n")
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		line = reWhitespace.ReplaceAllString(line, " ")
		line = strings.TrimSpace(line)
		cleaned = append(cleaned, line)
	}
	joined := strings.Join(cleaned, "\n")
	joined = reMultiNewline.ReplaceAllString(joined, "\n\n")
	return strings.TrimSpace(joined)
}

// CleanWikiSummary cleans inline summary text and strips wiki reference markers.
func CleanWikiSummary(s string) string {
	s = CleanInlineText(s)
	s = reRefTag.ReplaceAllString(s, "")
	s = reWhitespace.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// Slugify produces a filesystem/URL-safe lowercase slug preserving Unicode letters/digits.
func Slugify(s string) string {
	s = strings.ToLower(norm.NFKC.String(strings.TrimSpace(s)))
	s = reNonSlug.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}

// NormalizeTypeName normalizes a Chinese type name (or returns "" if invalid).
func NormalizeTypeName(s string) string {
	s = ToSimplified(CleanInlineText(s))
	s = strings.TrimSuffix(s, "属性")
	s = strings.TrimSuffix(s, "系")
	s = strings.TrimSpace(s)
	if alias, ok := TypeZhAliases[s]; ok {
		s = alias
	}
	if TypeZhSet[s] {
		return s
	}
	return ""
}

// ParseNullableInt parses the first integer in s or returns nil for dashes/empty strings.
func ParseNullableInt(s string) *int {
	s = CleanInlineText(s)
	if s == "" || s == "-" || s == "—" || s == "―" || s == "？" || s == "?" || s == "变化" {
		return nil
	}
	m := reIntExtract.FindString(s)
	if m == "" {
		return nil
	}
	v, err := strconv.Atoi(m)
	if err != nil {
		return nil
	}
	return &v
}

// ParseNullableFloat parses the first float in s or returns nil.
func ParseNullableFloat(s string) *float64 {
	s = CleanInlineText(s)
	if s == "" || s == "-" || s == "—" || s == "？" || s == "?" {
		return nil
	}
	m := reFloatExtract.FindString(s)
	if m == "" {
		return nil
	}
	v, err := strconv.ParseFloat(m, 64)
	if err != nil {
		return nil
	}
	return &v
}

// parseChineseGenNum parses Chinese numerals 1..20 (一..二十) or Arabic digits 1..20.
func parseChineseGenNum(token string) (int, bool) {
	if n, err := strconv.Atoi(token); err == nil && n >= 1 && n <= 20 {
		return n, true
	}
	if n, ok := GenerationLabelToNum[token]; ok && n > 0 {
		return n, true
	}
	runes := []rune(token)
	if len(runes) == 2 && runes[0] == '十' {
		if ones, ok := GenerationLabelToNum[string(runes[1])]; ok && ones >= 1 && ones <= 9 {
			return 10 + ones, true
		}
	}
	if token == "二十" {
		return 20, true
	}
	return 0, false
}

// ParseGenerationFromText extracts a generation number from text like "第一世代", "第十世代", "Gen 10", "Champions".
func ParseGenerationFromText(s string) *int {
	cleaned := ToSimplified(CleanInlineText(s))
	if cleaned == "" {
		return nil
	}
	lower := strings.ToLower(cleaned)
	if strings.Contains(lower, "champions") || strings.Contains(cleaned, "宝可梦冠军") {
		v := 99
		return &v
	}
	if m := reGenCN.FindStringSubmatch(cleaned); len(m) == 2 {
		if n, ok := parseChineseGenNum(m[1]); ok {
			return &n
		}
	}
	if m := reGenNum.FindStringSubmatch(cleaned); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && ((n >= 1 && n <= 20) || n == 99) {
			return &n
		}
	}
	if n, ok := GenerationLabelToNum[cleaned]; ok {
		return &n
	}
	return nil
}

// ExtractGameVersionCode detects a standard game version code from label text.
func ExtractGameVersionCode(s string) string {
	cleaned := ToSimplified(CleanInlineText(s))
	if cleaned == "" {
		return ""
	}
	for _, kv := range VersionKeywords {
		if strings.Contains(cleaned, kv.Keyword) {
			return kv.Code
		}
	}
	return ""
}

// ToFullwidthAlnum converts ASCII alphanumerics to fullwidth variants (for 52Poké item/move matching).
func ToFullwidthAlnum(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r - 'A' + 'Ａ')
		case r >= 'a' && r <= 'z':
			b.WriteRune(r - 'a' + 'ａ')
		case r >= '0' && r <= '9':
			b.WriteRune(r - '0' + '０')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// EnKey normalizes an English Pokemon/form name or slug into a comparable kebab-case key.
func EnKey(value string) string {
	s := strings.ToLower(norm.NFKC.String(value))
	s = strings.ReplaceAll(s, "♀", "-f")
	s = strings.ReplaceAll(s, "♂", "-m")
	for _, ch := range []string{"’", "‘", "'", "`", "."} {
		s = strings.ReplaceAll(s, ch, "")
	}
	var b strings.Builder
	prevDash := false
	for _, r := range s {
		if unicode.IsSpace(r) || r == '_' || r == '-' {
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
			continue
		}
		b.WriteRune(r)
		prevDash = false
	}
	return strings.Trim(b.String(), "-")
}

// JaKey normalizes a Japanese name: NFKC + katakana->hiragana + strip prolonged sound mark & spaces.
func JaKey(value string) string {
	s := strings.TrimSpace(norm.NFKC.String(value))
	s = reZeroWidth.ReplaceAllString(s, "")
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r >= 0x30A1 && r <= 0x30F6 {
			r -= 0x60
		}
		if r == 'ー' || unicode.IsSpace(r) {
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}
