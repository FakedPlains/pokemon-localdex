package api

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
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

func TestImageProxyValidationAndCaching(t *testing.T) {
	var upstreamHits atomic.Int32
	var seenReferer string

	mockClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			upstreamHits.Add(1)
			seenReferer = req.Header.Get("Referer")

			if req.URL.Path == "/wiki/notfound.png" {
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Header:     http.Header{"Content-Type": []string{"text/plain"}},
					Body:       io.NopCloser(bytes.NewReader([]byte("not found"))),
				}, nil
			}
			if req.URL.Path == "/wiki/cf-block.png" {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"text/html; charset=utf-8"}},
					Body:       io.NopCloser(bytes.NewReader([]byte("<html>blocked</html>"))),
				}, nil
			}
			if req.URL.Path == "/wiki/xss.svg" {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"image/svg+xml"}},
					Body:       io.NopCloser(bytes.NewReader([]byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"></svg>`))),
				}, nil
			}
			if req.URL.Path == "/wiki/spoofed.png" {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"image/png"}},
					Body:       io.NopCloser(bytes.NewReader([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`))),
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"image/png"}},
				Body:       io.NopCloser(bytes.NewReader(samplePNG)),
			}, nil
		}),
	}

	cacheDir := t.TempDir()
	srv := NewServer(nil, Config{
		ImageCacheDir:    cacheDir,
		ImageProxyClient: mockClient,
	})
	h := srv.Handler()

	// 1. Reject missing or non-whitelisted URLs (SSRF / XSS host protection)
	badURLs := []string{
		"/api/image-proxy",
		"/api/image-proxy?url=http://127.0.0.1:3030/health",
		"/api/image-proxy?url=https://evil.example.com/a.png",
		"/api/image-proxy?url=https://raw.githubusercontent.com/attacker/repo/main/xss.svg",
		"/api/image-proxy?url=file:///etc/passwd",
		"/api/image-proxy?url=https://s1.52poke.com:8443/wiki/a.png",
		"/api/image-proxy?url=https://user:pass@s1.52poke.com/wiki/a.png",
	}
	for _, u := range badURLs {
		req := httptest.NewRequest(http.MethodGet, u, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("GET %s => %d, want 400", u, rec.Code)
		}
	}

	// 2. First valid request hits upstream with 52poke Referer and caches to disk
	target := "/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2F1%2F10%2FHOME_001.png"
	req1 := httptest.NewRequest(http.MethodGet, target, nil)
	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("GET first image => %d: %s", rec1.Code, rec1.Body.String())
	}
	if seenReferer != imageProxyReferer52P {
		t.Fatalf("upstream Referer = %q, want %q", seenReferer, imageProxyReferer52P)
	}
	if rec1.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("Content-Type = %q, want image/png", rec1.Header().Get("Content-Type"))
	}
	if rec1.Header().Get("Content-Security-Policy") != imageProxyCSPHeader {
		t.Fatalf("Content-Security-Policy = %q, want %q", rec1.Header().Get("Content-Security-Policy"), imageProxyCSPHeader)
	}
	if !bytes.Equal(rec1.Body.Bytes(), samplePNG) {
		t.Fatalf("response body mismatch")
	}
	if upstreamHits.Load() != 1 {
		t.Fatalf("upstreamHits = %d, want 1", upstreamHits.Load())
	}
	etag := rec1.Header().Get("ETag")
	if etag == "" {
		t.Fatalf("expected non-empty ETag header")
	}

	// 3. Second request is served from disk cache (no upstream hit)
	req2 := httptest.NewRequest(http.MethodGet, target, nil)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK || !bytes.Equal(rec2.Body.Bytes(), samplePNG) {
		t.Fatalf("cached GET failed: %d", rec2.Code)
	}
	if upstreamHits.Load() != 1 {
		t.Fatalf("upstreamHits after cache hit = %d, want 1", upstreamHits.Load())
	}

	// 4. Conditional GET returns 304 Not Modified
	req3 := httptest.NewRequest(http.MethodGet, target, nil)
	req3.Header.Set("If-None-Match", etag)
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusNotModified {
		t.Fatalf("If-None-Match => %d, want 304", rec3.Code)
	}

	// 5. Non-image HTML, SVG, and spoofed image/png responses are rejected with 502 and never cached
	for _, rejected := range []string{
		"/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2Fcf-block.png",
		"/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2Fxss.svg",
		"/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2Fspoofed.png",
	} {
		reqBad := httptest.NewRequest(http.MethodGet, rejected, nil)
		recBad := httptest.NewRecorder()
		h.ServeHTTP(recBad, reqBad)
		if recBad.Code != http.StatusBadGateway {
			t.Fatalf("GET %s => %d, want 502", rejected, recBad.Code)
		}
	}

	// 6. Upstream 404 propagates as 404
	req404 := httptest.NewRequest(http.MethodGet, "/api/image-proxy?url=https%3A%2F%2Fmedia.52poke.com%2Fwiki%2Fnotfound.png", nil)
	rec404 := httptest.NewRecorder()
	h.ServeHTTP(rec404, req404)
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("upstream 404 => %d, want 404", rec404.Code)
	}

	// 7. Cross-origin request returns CORS header and Vary: Origin so cached non-CORS responses never poison Canvas reads
	reqCORS := httptest.NewRequest(http.MethodGet, target, nil)
	reqCORS.Header.Set("Origin", "https://dex.example.com")
	recCORS := httptest.NewRecorder()
	h.ServeHTTP(recCORS, reqCORS)
	if recCORS.Code != http.StatusOK {
		t.Fatalf("CORS GET => %d, want 200", recCORS.Code)
	}
	if got := recCORS.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want *", got)
	}
	if !bytes.Contains([]byte(recCORS.Header().Get("Vary")), []byte("Origin")) {
		t.Fatalf("Vary = %q, want to contain Origin", recCORS.Header().Get("Vary"))
	}

	// 8. HEAD against cached image returns 200 with Content-Type and empty body without upstream hit
	hitsBeforeHead := upstreamHits.Load()
	reqHead := httptest.NewRequest(http.MethodHead, target, nil)
	recHead := httptest.NewRecorder()
	h.ServeHTTP(recHead, reqHead)
	if recHead.Code != http.StatusOK {
		t.Fatalf("HEAD cached => %d, want 200", recHead.Code)
	}
	if recHead.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("HEAD Content-Type = %q, want image/png", recHead.Header().Get("Content-Type"))
	}
	if recHead.Body.Len() != 0 {
		t.Fatalf("HEAD body len = %d, want 0", recHead.Body.Len())
	}
	if upstreamHits.Load() != hitsBeforeHead {
		t.Fatalf("upstreamHits after HEAD = %d, want %d (no upstream hit)", upstreamHits.Load(), hitsBeforeHead)
	}

	// 9. Query string variants are stripped and hit the exact same disk cache entry (cache-busting DoS guard)
	targetWithQuery := "/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2F1%2F10%2FHOME_001.png%3Fv%3D999"
	reqQuery := httptest.NewRequest(http.MethodGet, targetWithQuery, nil)
	recQuery := httptest.NewRecorder()
	h.ServeHTTP(recQuery, reqQuery)
	if recQuery.Code != http.StatusOK || upstreamHits.Load() != hitsBeforeHead {
		t.Fatalf("query variant should reuse disk cache: code=%d hits=%d want=%d", recQuery.Code, upstreamHits.Load(), hitsBeforeHead)
	}

	// 10. Weak ETag and multi-ETag If-None-Match return 304 Not Modified
	reqWeak := httptest.NewRequest(http.MethodGet, target, nil)
	reqWeak.Header.Set("If-None-Match", `"other", W/`+etag)
	recWeak := httptest.NewRecorder()
	h.ServeHTTP(recWeak, reqWeak)
	if recWeak.Code != http.StatusNotModified {
		t.Fatalf("weak multi-ETag If-None-Match => %d, want 304", recWeak.Code)
	}
}

func TestImageProxyIPRateLimit(t *testing.T) {
	mockClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"image/png"}},
				Body:       io.NopCloser(bytes.NewReader(samplePNG)),
			}, nil
		}),
	}
	srv := NewServer(nil, Config{
		ImageCacheDir:       t.TempDir(),
		ImageProxyClient:    mockClient,
		ImageProxyRateLimit: 1, // burst=2
	})
	h := srv.Handler()
	target := "/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2F1%2F10%2FHOME_001.png"

	var saw429 bool
	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.RemoteAddr = "203.0.113.10:12345"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			saw429 = true
			break
		}
	}
	if !saw429 {
		t.Fatalf("expected 429 Too Many Requests when exceeding per-IP rate limit")
	}
}

func TestImageProxyConcurrencyLimitAndDiskPruning(t *testing.T) {
	var inFlight atomic.Int32
	var maxObserved atomic.Int32

	mockClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			cur := inFlight.Add(1)
			for {
				prev := maxObserved.Load()
				if cur <= prev || maxObserved.CompareAndSwap(prev, cur) {
					break
				}
			}
			time.Sleep(40 * time.Millisecond)
			inFlight.Add(-1)
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"image/png"}},
				Body:       io.NopCloser(bytes.NewReader(samplePNG)),
			}, nil
		}),
	}

	cacheDir := t.TempDir()
	srv := NewServer(nil, Config{
		ImageCacheDir:            cacheDir,
		ImageProxyClient:         mockClient,
		ImageProxyMaxConcurrency: 2,
		ImageCacheMaxBytes:       int64(len(samplePNG) * 2),
	})
	h := srv.Handler()

	// Fire 4 distinct uncached images concurrently; upstream concurrency must stay <= 2.
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			target := fmt.Sprintf("/api/image-proxy?url=https%%3A%%2F%%2Fs1.52poke.com%%2Fwiki%%2Fimg_%d.png", idx)
			req := httptest.NewRequest(http.MethodGet, target, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Errorf("GET img_%d => %d", idx, rec.Code)
			}
		}(i)
	}
	wg.Wait()
	if got := maxObserved.Load(); got > 2 {
		t.Fatalf("max concurrent upstream fetches = %d, want <= 2", got)
	}

	// Verify pruneDiskCache trims disk usage below maxCacheBytes.
	srv.imgProxy.pruneDiskCache()
	var binCount int
	var totalBytes int64
	entries, _ := os.ReadDir(cacheDir)
	for _, sub := range entries {
		if !sub.IsDir() {
			continue
		}
		files, _ := os.ReadDir(cacheDir + string(os.PathSeparator) + sub.Name())
		for _, f := range files {
			if info, err := f.Info(); err == nil && len(f.Name()) > 4 && f.Name()[len(f.Name())-4:] == ".bin" {
				binCount++
				totalBytes += info.Size()
			}
		}
	}
	if binCount == 0 || totalBytes > int64(len(samplePNG)*2) {
		t.Fatalf("after prune: binCount=%d totalBytes=%d, want 1..%d bytes", binCount, totalBytes, len(samplePNG)*2)
	}
}
