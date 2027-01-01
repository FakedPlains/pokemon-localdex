package snapshot

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestClientSecurityAndRateLimit(t *testing.T) {
	for _, bad := range []string{"", "-o /tmp/pwn", "--help", "file:///etc/passwd", "ftp://example.com/a"} {
		if err := validateHTTPURL(bad); err == nil {
			t.Fatalf("validateHTTPURL(%q) = nil, want error", bad)
		}
	}
	if err := validateHTTPURL("https://wiki.52poke.com/wiki/Pikachu"); err != nil {
		t.Fatalf("validateHTTPURL valid failed: %v", err)
	}

	for _, bad := range []string{"", "../secret", "a/b", `a\b`} {
		if err := validateCacheKey(bad); err == nil {
			t.Fatalf("validateCacheKey(%q) = nil, want error", bad)
		}
	}
	if err := validateCacheKey("pokemon_25"); err != nil {
		t.Fatalf("validateCacheKey valid failed: %v", err)
	}

	var gzBuf bytes.Buffer
	gw := gzip.NewWriter(&gzBuf)
	_, _ = gw.Write([]byte("hello localdex"))
	_ = gw.Close()
	out, err := DecodeResponseBody(&gzBuf, "gzip")
	if err != nil || string(out) != "hello localdex" {
		t.Fatalf("DecodeResponseBody(gzip) = (%q, %v)", string(out), err)
	}

	var p RawPage
	if err := json.Unmarshal([]byte(`{"url":"https://x","title":"T","fetchedAt":"2026-05-01T00:00:00Z","html":"<p>ok</p>"}`), &p); err != nil {
		t.Fatalf("unmarshal legacy RawPage failed: %v", err)
	}
	if p.FetchedAt != "2026-05-01T00:00:00Z" {
		t.Errorf("expected FetchedAt from fetchedAt, got %q", p.FetchedAt)
	}

	client := &Client{RequestInterval: 35 * time.Millisecond}
	var wg sync.WaitGroup
	start := time.Now()
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := client.WaitRateLimit(context.Background()); err != nil {
				t.Errorf("WaitRateLimit error: %v", err)
			}
		}()
	}
	wg.Wait()
	if elapsed := time.Since(start); elapsed < 55*time.Millisecond {
		t.Fatalf("WaitRateLimit did not serialize concurrent callers: elapsed=%v", elapsed)
	}
}

func TestClientMinRefreshAgeSkipsCrossInstanceRefetch(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte("<html><title>Test</title><body>ok</body></html>"))
	}))
	defer srv.Close()

	dir := t.TempDir()
	c1 := &Client{
		RawDir:        dir,
		RefreshRaw:    true,
		MinRefreshAge: 3 * time.Minute,
		HTTPClient:    srv.Client(),
	}
	if _, err := c1.LoadOrFetch(context.Background(), "page-1", srv.URL); err != nil {
		t.Fatalf("c1 LoadOrFetch: %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 HTTP hit, got %d", hits.Load())
	}

	// Second independent client instance with RefreshRaw=true reuses fresh on-disk snapshot.
	c2 := &Client{
		RawDir:        dir,
		RefreshRaw:    true,
		MinRefreshAge: 3 * time.Minute,
		HTTPClient:    srv.Client(),
	}
	if _, err := c2.LoadOrFetch(context.Background(), "page-1", srv.URL); err != nil {
		t.Fatalf("c2 LoadOrFetch: %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected MinRefreshAge cache hit without refetch, got %d HTTP hits", hits.Load())
	}

	// Without MinRefreshAge (0), RefreshRaw=true forces a fresh network fetch.
	c3 := &Client{
		RawDir:     dir,
		RefreshRaw: true,
		HTTPClient: srv.Client(),
	}
	if _, err := c3.LoadOrFetch(context.Background(), "page-1", srv.URL); err != nil {
		t.Fatalf("c3 LoadOrFetch: %v", err)
	}
	if hits.Load() != 2 {
		t.Fatalf("expected forced refetch with MinRefreshAge=0, got %d HTTP hits", hits.Load())
	}
}
