package wiki52poke

import (
	"context"
	"testing"
	"time"
)

func TestResolveWikiHrefAndBuildWikiURLSecurity(t *testing.T) {
	validHrefs := map[string]string{
		"/wiki/皮卡丘":                               "https://wiki.52poke.com/wiki/皮卡丘",
		"皮卡丘":                                     "https://wiki.52poke.com/wiki/皮卡丘",
		"//wiki.52poke.com/wiki/皮卡丘":              "https://wiki.52poke.com/wiki/皮卡丘",
		"https://wiki.52poke.com/wiki/皮卡丘":        "https://wiki.52poke.com/wiki/皮卡丘",
		"https://WIKI.52POKE.COM:443/wiki/皮卡丘":    "https://WIKI.52POKE.COM:443/wiki/皮卡丘",
		"http://wiki.52poke.com:80/wiki/皮卡丘":      "http://wiki.52poke.com:80/wiki/皮卡丘",
	}
	for input, want := range validHrefs {
		if got := ResolveWikiHref(input); got != want {
			t.Errorf("ResolveWikiHref(%q) = %q, want %q", input, got, want)
		}
	}

	blockedHrefs := []string{
		"",
		"#section",
		"javascript:alert(1)",
		"JavaScript:alert(1)",
		"data:text/html,hi",
		"mailto:test@example.com",
		"file:///etc/passwd",
		"ftp://wiki.52poke.com/file",
		"https://evil.com/wiki/皮卡丘",
		"HTTP://evil.com/wiki/皮卡丘",
		"//evil.com/wiki/皮卡丘",
		"https://52poke.com.evil.com/wiki/皮卡丘",
		"https://evil-52poke.com/wiki/皮卡丘",
		"http://169.254.169.254/latest/meta-data/",
		"http://127.0.0.1:3030/api/health",
		"https://media.52poke.com/wiki/a.png",
		"https://user:pass@wiki.52poke.com/wiki/皮卡丘",
		"https://wiki.52poke.com:8443/wiki/皮卡丘",
		"http://wiki.52poke.com:443/wiki/皮卡丘",
	}
	for _, bad := range blockedHrefs {
		if got := ResolveWikiHref(bad); got != "" {
			t.Errorf("ResolveWikiHref(%q) = %q, want empty", bad, got)
		}
	}

	if got := BuildWikiURL("https://wiki.52poke.com/wiki/Pikachu"); got != "https://wiki.52poke.com/wiki/Pikachu" {
		t.Errorf("BuildWikiURL valid wiki URL failed: %q", got)
	}
	for _, bad := range []string{
		"https://evil.com/wiki/Pikachu",
		"HTTP://52poke.com.evil.com/wiki/Pikachu",
		"https://wiki.52poke.com:8443/wiki/Pikachu",
	} {
		if got := BuildWikiURL(bad); got != "" {
			t.Errorf("BuildWikiURL(%q) = %q, want empty", bad, got)
		}
	}
}

func TestNormalizeMediaURLSecurity(t *testing.T) {
	valid := map[string]string{
		"//media.52poke.com/wiki/thumb/a/ab/HOME_025.png/200px-HOME_025.png": "https://media.52poke.com/wiki/a/ab/HOME_025.png",
		"https://s1.52poke.com/wiki/thumb/1/10/025.png/120px-025.png":        "https://s1.52poke.com/wiki/1/10/025.png",
		"/wiki/thumb/1/10/025.png/120px-025.png":                             "https://wiki.52poke.com/wiki/1/10/025.png",
	}
	for input, want := range valid {
		if got := NormalizeMediaURL(input); got != want {
			t.Errorf("NormalizeMediaURL(%q) = %q, want %q", input, got, want)
		}
	}

	for _, bad := range []string{
		"https://evil.com/wiki/thumb/a/ab/025.png/200px-025.png",
		"//52poke.com.evil.com/a.png",
		"http://127.0.0.1/a.png",
		"https://s1.52poke.com:8443/a.png",
	} {
		if got := NormalizeMediaURL(bad); got != "" {
			t.Errorf("NormalizeMediaURL(%q) = %q, want empty", bad, got)
		}
	}
}

func TestWithZhHansVariantDomainCheck(t *testing.T) {
	if got := WithZhHansVariant("https://wiki.52poke.com/wiki/Pikachu"); got != "https://wiki.52poke.com/wiki/Pikachu?variant=zh-hans" {
		t.Errorf("WithZhHansVariant wiki URL = %q", got)
	}
	if got := WithZhHansVariant("https://WIKI.52POKE.COM/wiki/Pikachu"); got != "https://WIKI.52POKE.COM/wiki/Pikachu?variant=zh-hans" {
		t.Errorf("WithZhHansVariant uppercase host = %q", got)
	}
	for _, untouched := range []string{
		"https://52poke.com.evil.com/wiki/Pikachu",
		"https://evil-52poke.com/wiki/Pikachu",
		"https://example.com/wiki/Pikachu",
		"https://wiki.52poke.com/wiki/Pikachu?variant=zh-tw",
	} {
		if got := WithZhHansVariant(untouched); got != untouched {
			t.Errorf("WithZhHansVariant(%q) = %q, want untouched", untouched, got)
		}
	}
}

func TestWikiClientsEnforceDefaultAllowedHosts(t *testing.T) {
	c := NewClient(t.TempDir(), true, time.Millisecond)
	if _, err := c.Fetch(context.Background(), "http://127.0.0.1:8080/secret"); err == nil {
		t.Fatal("expected NewClient to reject non-52poke host by default")
	}
	cc := NewChampionsClient(t.TempDir(), true, time.Millisecond)
	if _, err := cc.Fetch(context.Background(), "https://evil.example/champions"); err == nil {
		t.Fatal("expected NewChampionsClient to reject non-52poke host by default")
	}
}
