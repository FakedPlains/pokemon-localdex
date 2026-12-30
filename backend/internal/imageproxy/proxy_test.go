package imageproxy

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

// 1x1 transparent PNG
var samplePNG = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
	0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
	0x89, 0x00, 0x00, 0x00, 0x0a, 0x49, 0x44, 0x41,
	0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00,
	0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae,
	0x42, 0x60, 0x82,
}

func TestValidateURLAndCanonicalization(t *testing.T) {
	badURLs := []string{
		"",
		"http://127.0.0.1:3030/health",
		"https://evil.example.com/a.png",
		"https://raw.githubusercontent.com/attacker/repo/main/xss.svg",
		"file:///etc/passwd",
		"https://s1.52poke.com:8443/wiki/a.png",
		"https://s1.52poke.com:80/wiki/a.png",
		"http://s1.52poke.com:443/wiki/a.png",
		"https://user:pass@s1.52poke.com/wiki/a.png",
	}
	for _, raw := range badURLs {
		_, err := ValidateURL(raw)
		if !errors.Is(err, ErrInvalidURL) {
			t.Fatalf("ValidateURL(%q) err = %v, want ErrInvalidURL", raw, err)
		}
	}

	variants := []string{
		"http://S1.52POKE.COM:80/wiki/1/10/HOME_025.png?v=1#top",
		"https://s1.52poke.com:443/wiki/1/10/HOME_025.png?foo=bar",
		"https://s1.52poke.com/wiki/1/10/HOME_025.png",
	}
	const want = "https://s1.52poke.com/wiki/1/10/HOME_025.png"
	for _, raw := range variants {
		parsed, err := ValidateURL(raw)
		if err != nil {
			t.Fatalf("ValidateURL(%q) unexpected err: %v", raw, err)
		}
		if parsed.String() != want {
			t.Fatalf("ValidateURL(%q) = %q, want %q", raw, parsed.String(), want)
		}
	}
}

func TestResolveValidationCachingAndMemoryFallback(t *testing.T) {
	var hits int
	var seenReferer string
	var seenURL string

	mockClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			hits++
			seenReferer = req.Header.Get("Referer")
			seenURL = req.URL.String()

			switch req.URL.Path {
			case "/wiki/notfound.png":
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Header:     http.Header{"Content-Type": []string{"text/plain"}},
					Body:       io.NopCloser(bytes.NewReader([]byte("not found"))),
				}, nil
			case "/wiki/cf-block.png":
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"text/html; charset=utf-8"}},
					Body:       io.NopCloser(bytes.NewReader([]byte("<html>blocked</html>"))),
				}, nil
			case "/wiki/xss.svg":
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"image/svg+xml"}},
					Body:       io.NopCloser(bytes.NewReader([]byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"></svg>`))),
				}, nil
			case "/wiki/spoofed.png":
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"image/png"}},
					Body:       io.NopCloser(bytes.NewReader([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`))),
				}, nil
			default:
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"image/png"}},
					Body:       io.NopCloser(bytes.NewReader(samplePNG)),
				}, nil
			}
		}),
	}

	p := New(Config{
		CacheDir: t.TempDir(),
		Client:   mockClient,
	})

	// 1. Canonicalized http/https variants hit upstream once with 52poke Referer.
	res, err := p.Resolve(context.Background(), "http://S1.52POKE.COM:80/wiki/1/10/HOME_001.png?v=1")
	if err != nil {
		t.Fatalf("Resolve first => err %v", err)
	}
	if seenReferer != referer52Poke || seenURL != "https://s1.52poke.com/wiki/1/10/HOME_001.png" {
		t.Fatalf("upstream referer=%q url=%q", seenReferer, seenURL)
	}
	rc, ct, err := res.Open()
	if err != nil {
		t.Fatalf("Open => err %v", err)
	}
	body, _ := io.ReadAll(rc)
	_ = rc.Close()
	if ct != "image/png" || !bytes.Equal(body, samplePNG) {
		t.Fatalf("opened ct=%q len=%d", ct, len(body))
	}

	// Second call with canonical https URL reuses disk cache.
	if _, err := p.Resolve(context.Background(), "https://s1.52poke.com/wiki/1/10/HOME_001.png"); err != nil {
		t.Fatalf("Resolve cached => err %v", err)
	}
	if hits != 1 {
		t.Fatalf("hits after cached resolve = %d, want 1", hits)
	}

	// 2. Non-image HTML, SVG, and spoofed image/png are rejected with ErrUpstream and NOT negatively cached.
	for _, raw := range []string{
		"https://s1.52poke.com/wiki/cf-block.png",
		"https://s1.52poke.com/wiki/xss.svg",
		"https://s1.52poke.com/wiki/spoofed.png",
	} {
		if _, err := p.Resolve(context.Background(), raw); !errors.Is(err, ErrUpstream) {
			t.Fatalf("Resolve(%s) err = %v, want ErrUpstream", raw, err)
		}
	}
	hitsBeforeRetry := hits
	if _, err := p.Resolve(context.Background(), "https://s1.52poke.com/wiki/cf-block.png"); !errors.Is(err, ErrUpstream) {
		t.Fatalf("retry cf-block err = %v, want ErrUpstream", err)
	}
	if hits != hitsBeforeRetry+1 {
		t.Fatalf("502 should not be negatively cached: hits=%d, want %d", hits, hitsBeforeRetry+1)
	}

	// 3. Upstream 404 returns ErrNotFound and hits bounded negative cache (including query-busting variants).
	hitsBefore404 := hits
	if _, err := p.Resolve(context.Background(), "https://media.52poke.com/wiki/notfound.png"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("first 404 err = %v, want ErrNotFound", err)
	}
	if _, err := p.Resolve(context.Background(), "https://media.52poke.com/wiki/notfound.png?r=999"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cached 404 err = %v, want ErrNotFound", err)
	}
	if hits != hitsBefore404+1 {
		t.Fatalf("404 should be negatively cached: hits=%d, want %d", hits, hitsBefore404+1)
	}

	// 4. In-memory fallback works cleanly when CacheDir is empty.
	pMem := New(Config{CacheDir: "", Client: mockClient})
	memRes, err := pMem.Resolve(context.Background(), "https://s1.52poke.com/wiki/mem.png")
	if err != nil {
		t.Fatalf("in-memory Resolve => err %v", err)
	}
	memRC, memCT, err := memRes.Open()
	if err != nil {
		t.Fatalf("in-memory Open => err %v", err)
	}
	memBytes, _ := io.ReadAll(memRC)
	_ = memRC.Close()
	if memCT != "image/png" || !bytes.Equal(memBytes, samplePNG) {
		t.Fatalf("in-memory content mismatch: ct=%q len=%d", memCT, len(memBytes))
	}
}

func TestNegCacheLRUAndExpiry(t *testing.T) {
	nc := newNegCache(2)
	nc.set("k1", "not found", time.Minute)
	nc.set("k2", "not found", time.Minute)
	// Touch k1 so k2 becomes least recently used.
	if _, ok := nc.get("k1"); !ok {
		t.Fatalf("expected k1 hit")
	}
	nc.set("k3", "not found", time.Minute)
	if _, ok := nc.get("k2"); ok {
		t.Fatalf("expected k2 to be evicted")
	}
	if _, ok := nc.get("k1"); !ok {
		t.Fatalf("expected k1 to remain")
	}

	nc.set("short", "not found", 15*time.Millisecond)
	time.Sleep(25 * time.Millisecond)
	if _, ok := nc.get("short"); ok {
		t.Fatalf("expected expired entry to miss")
	}
}

func TestBlockedRedirectReturnsUpstreamErrorNotInvalidURL(t *testing.T) {
	client := newDefaultHTTPClient(roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusFound,
			Header:     http.Header{"Location": []string{"https://evil.example.com/secret.png"}},
			Body:       io.NopCloser(bytes.NewReader(nil)),
			Request:    req,
		}, nil
	}))
	p := New(Config{
		CacheDir: t.TempDir(),
		Client:   client,
	})
	_, err := p.Resolve(context.Background(), "https://s1.52poke.com/wiki/redirect.png")
	if !errors.Is(err, ErrUpstream) {
		t.Fatalf("blocked redirect err = %v, want ErrUpstream", err)
	}
	if errors.Is(err, ErrInvalidURL) {
		t.Fatalf("blocked redirect must not unwrap to ErrInvalidURL (would misclassify as HTTP 400): %v", err)
	}
}
