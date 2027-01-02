package snapshot

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestClientSecurityAndRateLimit(t *testing.T) {
	for _, bad := range []string{
		"", "-o /tmp/pwn", "--help", "file:///etc/passwd", "ftp://example.com/a",
		"https://user:pass@wiki.52poke.com/wiki/Pikachu",
	} {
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

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type countingReader struct {
	remaining int64
	readBytes int64
}

func (r *countingReader) Read(p []byte) (int, error) {
	if r.remaining <= 0 {
		return 0, io.EOF
	}
	n := int64(len(p))
	if n > r.remaining {
		n = r.remaining
	}
	for i := int64(0); i < n; i++ {
		p[i] = 'x'
	}
	r.remaining -= n
	r.readBytes += n
	return int(n), nil
}

func (r *countingReader) Close() error { return nil }

func TestClientAllowedHostsAndRedirectGuards(t *testing.T) {
	c := &Client{AllowedHosts: []string{".52poke.com"}}
	for _, okURL := range []string{
		"https://wiki.52poke.com/wiki/Pikachu",
		"https://52poke.com/",
		"https://WIKI.52POKE.COM:443/wiki/Pikachu",
		"http://wiki.52poke.com:80/wiki/Pikachu",
	} {
		if err := c.validateTargetURL(okURL); err != nil {
			t.Fatalf("validateTargetURL(%q) unexpected error: %v", okURL, err)
		}
	}
	for _, badURL := range []string{
		"https://52poke.com.evil.com/wiki/Pikachu",
		"https://evil-52poke.com/wiki/Pikachu",
		"http://169.254.169.254/latest/meta-data/",
		"https://wiki.52poke.com:8443/wiki/Pikachu",
		"http://wiki.52poke.com:443/wiki/Pikachu",
		"https://user:pass@wiki.52poke.com/wiki/Pikachu",
	} {
		if err := c.validateTargetURL(badURL); err == nil {
			t.Fatalf("validateTargetURL(%q) = nil, want error", badURL)
		}
	}

	exactClient := &Client{AllowedHosts: []string{"wiki.52poke.com"}}
	if err := exactClient.validateTargetURL("https://wiki.52poke.com/a"); err != nil {
		t.Fatalf("exact allowlist rejected wiki.52poke.com: %v", err)
	}
	if err := exactClient.validateTargetURL("https://s1.52poke.com/a"); err == nil {
		t.Fatal("exact allowlist unexpectedly allowed subdomain s1.52poke.com")
	}

	// Redirect to off-allowlist host must be blocked immediately with zero retries and zero curl fallback.
	var firstHopHits atomic.Int32
	var secondHopHit atomic.Bool
	redirectClient := &Client{
		AllowedHosts: []string{".52poke.com"},
		MaxRetries:   3,
		CurlFallback: true,
		HTTPClient: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if req.URL.Hostname() == "wiki.52poke.com" {
					firstHopHits.Add(1)
					return &http.Response{
						StatusCode: http.StatusFound,
						Header:     http.Header{"Location": []string{"http://169.254.169.254/latest/meta-data/"}},
						Body:       io.NopCloser(strings.NewReader("")),
						Request:    req,
					}, nil
				}
				secondHopHit.Store(true)
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader("secret")),
					Request:    req,
				}, nil
			}),
		},
	}
	_, err := redirectClient.Fetch(context.Background(), "https://wiki.52poke.com/wiki/Test")
	if !errors.Is(err, errRedirectBlocked) {
		t.Fatalf("expected errRedirectBlocked, got: %v", err)
	}
	if strings.Contains(err.Error(), "curl:") {
		t.Fatalf("Fetch unexpectedly fell back to curl on blocked redirect: %v", err)
	}
	if firstHopHits.Load() != 1 {
		t.Fatalf("expected immediate abort without retries (1 attempt), got %d attempts", firstHopHits.Load())
	}
	if secondHopHit.Load() {
		t.Fatal("redirect target was unexpectedly requested")
	}

	// Oversized Go HTTP response must also abort immediately without retrying or falling back to curl.
	var oversizedHits atomic.Int32
	oversizedClient := &Client{
		MaxRetries:   3,
		CurlFallback: true,
		maxBodyBytes: 64,
		HTTPClient: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				oversizedHits.Add(1)
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(strings.Repeat("B", 128))),
					Request:    req,
				}, nil
			}),
		},
	}
	_, err = oversizedClient.Fetch(context.Background(), "https://example.com/big")
	if !errors.Is(err, errResponseTooLarge) {
		t.Fatalf("expected errResponseTooLarge, got: %v", err)
	}
	if strings.Contains(err.Error(), "curl:") || oversizedHits.Load() != 1 {
		t.Fatalf("expected no retry / no curl fallback on oversized response: hits=%d err=%v", oversizedHits.Load(), err)
	}

	// Redirect hop cap must stop redirect loops after maxRedirects hops.
	loopClient := &Client{
		HTTPClient: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusFound,
					Header:     http.Header{"Location": []string{"https://example.com/loop"}},
					Body:       io.NopCloser(strings.NewReader("")),
					Request:    req,
				}, nil
			}),
		},
	}
	if _, err := loopClient.Fetch(context.Background(), "https://example.com/loop"); err == nil || !strings.Contains(err.Error(), "stopped after") {
		t.Fatalf("expected max redirect error, got: %v", err)
	}
}

func TestClientErrorBodyDrainLimitAndCurlGuards(t *testing.T) {
	// Non-2xx error body drain must stop at maxErrorDrainBytes.
	cr := &countingReader{remaining: 1 << 20} // 1 MiB
	errClient := &Client{
		HTTPClient: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusInternalServerError,
					Body:       cr,
					Request:    req,
				}, nil
			}),
		},
	}
	if _, _, err := errClient.fetchOnce(context.Background(), "https://example.com/err"); err == nil {
		t.Fatal("expected error for HTTP 500")
	}
	if cr.readBytes > maxErrorDrainBytes {
		t.Fatalf("error body drain exceeded limit: read=%d max=%d", cr.readBytes, maxErrorDrainBytes)
	}

	// Verify curl arguments omit -L (manual hop-by-hop validation) and enforce protocol & size caps.
	c := &Client{Timeout: 10 * time.Second, maxBodyBytes: 1024}
	args := c.buildCurlArgs("https://wiki.52poke.com/wiki/Pikachu", "/tmp/hdr")
	if slices.Contains(args, "-L") || slices.Contains(args, "-fsSL") {
		t.Fatalf("curl args must not enable automatic -L redirect following: %v", args)
	}
	for _, pair := range [][2]string{
		{"--proto", "=http,https"},
		{"--max-filesize", "1024"},
		{"-D", "/tmp/hdr"},
	} {
		idx := slices.Index(args, pair[0])
		if idx < 0 || idx+1 >= len(args) || args[idx+1] != pair[1] {
			t.Fatalf("expected curl args to contain %s %s, got %v", pair[0], pair[1], args)
		}
	}

	// Verify parseCurlHeaderFile handles intermediate 100 Continue + final 302 Location blocks.
	hdrFile := t.TempDir() + "/hdr.txt"
	hdrRaw := "HTTP/1.1 100 Continue\r\n\r\nHTTP/1.1 302 Found\r\nLocation: https://wiki.52poke.com/wiki/Final\r\n\r\n"
	if err := os.WriteFile(hdrFile, []byte(hdrRaw), 0o600); err != nil {
		t.Fatalf("write temp header file: %v", err)
	}
	code, loc, err := parseCurlHeaderFile(hdrFile)
	if err != nil || code != http.StatusFound || loc != "https://wiki.52poke.com/wiki/Final" {
		t.Fatalf("parseCurlHeaderFile = (%d, %q, %v), want (302, https://wiki.52poke.com/wiki/Final, nil)", code, loc, err)
	}

	// Verify limitedBuffer caps retained bytes while reporting full writes.
	lb := &limitedBuffer{limit: 5}
	n, err := lb.Write([]byte("abcdefghij"))
	if err != nil || n != 10 || lb.String() != "abcde" {
		t.Fatalf("limitedBuffer unexpected: n=%d err=%v str=%q", n, err, lb.String())
	}

	// Off-allowlist host must be rejected by fetchViaCurl without invoking curl.
	restricted := &Client{AllowedHosts: []string{".52poke.com"}}
	if _, err := restricted.fetchViaCurl(context.Background(), "https://evil.example/pwn"); err == nil {
		t.Fatal("expected fetchViaCurl to reject off-allowlist host")
	}

	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl binary not available in PATH")
	}

	// Test both curl --max-filesize (chunked transfer) and Go StdoutPipe LimitReader (gzip expansion).
	var gzipBomb bytes.Buffer
	gzw := gzip.NewWriter(&gzipBomb)
	_, _ = gzw.Write(bytes.Repeat([]byte("A"), 8192)) // compresses to ~50 bytes (< 256)
	_ = gzw.Close()
	gzipBombBytes := gzipBomb.Bytes()

	// Secondary server that must never be contacted via blocked curl redirects.
	var blockedTargetHit atomic.Bool
	blockedTarget := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		blockedTargetHit.Store(true)
		_, _ = w.Write([]byte("should-not-be-reached"))
	}))
	defer blockedTarget.Close()
	blockedTargetWithUser := strings.Replace(blockedTarget.URL, "http://", "http://user:pass@", 1)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			_, _ = w.Write([]byte("small-ok"))
		case "/redir-ok":
			http.Redirect(w, r, "/ok", http.StatusFound)
		case "/redir-loop":
			http.Redirect(w, r, "/redir-loop", http.StatusFound)
		case "/redir-file":
			http.Redirect(w, r, "file:///etc/passwd", http.StatusFound)
		case "/redir-blocked-target":
			http.Redirect(w, r, blockedTargetWithUser+"/secret", http.StatusFound)
		case "/large-chunked":
			flusher, _ := w.(http.Flusher)
			chunk := bytes.Repeat([]byte("A"), 1024)
			for i := 0; i < 64; i++ {
				if _, err := w.Write(chunk); err != nil {
					return
				}
				if flusher != nil {
					flusher.Flush()
				}
			}
		case "/gzip-bomb":
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(gzipBombBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	curlClient := &Client{Timeout: 5 * time.Second, maxBodyBytes: 256}
	got, err := curlClient.fetchViaCurl(context.Background(), srv.URL+"/ok")
	if err != nil || got != "small-ok" {
		t.Fatalf("fetchViaCurl(/ok) = (%q, %v), want (small-ok, nil)", got, err)
	}
	got, err = curlClient.fetchViaCurl(context.Background(), srv.URL+"/redir-ok")
	if err != nil || got != "small-ok" {
		t.Fatalf("fetchViaCurl(/redir-ok) = (%q, %v), want (small-ok, nil)", got, err)
	}
	if _, err := curlClient.fetchViaCurl(context.Background(), srv.URL+"/redir-loop"); !errors.Is(err, errRedirectBlocked) {
		t.Fatalf("fetchViaCurl(/redir-loop) expected errRedirectBlocked, got: %v", err)
	}
	if _, err := curlClient.fetchViaCurl(context.Background(), srv.URL+"/redir-file"); !errors.Is(err, errRedirectBlocked) {
		t.Fatalf("fetchViaCurl(/redir-file) expected errRedirectBlocked, got: %v", err)
	}
	if _, err := curlClient.fetchViaCurl(context.Background(), srv.URL+"/redir-blocked-target"); !errors.Is(err, errRedirectBlocked) {
		t.Fatalf("fetchViaCurl(/redir-blocked-target) expected errRedirectBlocked, got: %v", err)
	}
	if blockedTargetHit.Load() {
		t.Fatal("blocked curl redirect target was unexpectedly contacted")
	}
	if _, err := curlClient.fetchViaCurl(context.Background(), srv.URL+"/missing"); !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("fetchViaCurl(/missing) expected ErrPageNotFound, got: %v", err)
	}
	if _, err := curlClient.fetchViaCurl(context.Background(), srv.URL+"/large-chunked"); err == nil || !strings.Contains(strings.ToLower(err.Error()), "exceed") {
		t.Fatalf("fetchViaCurl(/large-chunked) expected size limit error, got: %v", err)
	}
	if _, err := curlClient.fetchViaCurl(context.Background(), srv.URL+"/gzip-bomb"); err == nil || !strings.Contains(strings.ToLower(err.Error()), "exceed") {
		t.Fatalf("fetchViaCurl(/gzip-bomb) expected size limit error, got: %v", err)
	}

	// Also verify Go-side bounded decoder directly rejects oversized gzip payloads.
	if _, err := decodeResponseBodyWithLimit(bytes.NewReader(gzipBombBytes), "gzip", 256); err == nil || !strings.Contains(err.Error(), "response body exceeds 256 bytes limit") {
		t.Fatalf("decodeResponseBodyWithLimit(gzip) expected size limit error, got: %v", err)
	}
}

func TestClientLoadOrFetchLogsCacheWriteFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html><title>Ok</title><body>hello</body></html>"))
	}))
	defer srv.Close()

	dir := t.TempDir()
	// Pre-create a directory at the exact snapshot path so atomic rename/write fails on all OSes.
	if err := os.Mkdir(filepath.Join(dir, "blocked-key.json"), 0o755); err != nil {
		t.Fatalf("mkdir conflicting cache path: %v", err)
	}

	var warnings []string
	c := &Client{
		RawDir:     dir,
		RefreshRaw: true,
		HTTPClient: srv.Client(),
		Logf: func(format string, args ...any) {
			warnings = append(warnings, fmt.Sprintf(format, args...))
		},
	}

	page, err := c.LoadOrFetch(context.Background(), "blocked-key", srv.URL)
	if err != nil {
		t.Fatalf("LoadOrFetch should still succeed on best-effort cache write failure: %v", err)
	}
	if page == nil || !strings.Contains(page.HTML, "hello") {
		t.Fatalf("unexpected page payload: %+v", page)
	}
	if len(warnings) == 0 || !strings.Contains(warnings[0], "write cache") {
		t.Fatalf("expected cache write warning log, got: %v", warnings)
	}
	if c.refreshedKeys["blocked-key"] {
		t.Fatal("refreshedKeys must not be marked true when cache write failed")
	}
}
