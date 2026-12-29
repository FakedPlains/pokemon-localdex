package api

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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

func TestImageProxySemaphoreCancelDoesNotPoisonWaiters(t *testing.T) {
	blockerStarted := make(chan struct{})
	releaseBlocker := make(chan struct{})
	var sharedHits atomic.Int32

	mockClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Path == "/wiki/blocker.png" {
				close(blockerStarted)
				<-releaseBlocker
			} else if req.URL.Path == "/wiki/shared.png" {
				sharedHits.Add(1)
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"image/png"}},
				Body:       io.NopCloser(bytes.NewReader(samplePNG)),
			}, nil
		}),
	}

	srv := NewServer(nil, Config{
		ImageCacheDir:            t.TempDir(),
		ImageProxyClient:         mockClient,
		ImageProxyMaxConcurrency: 1,
		ImageProxyRateLimit:      -1,
	})
	h := srv.Handler()

	// Occupy the sole upstream semaphore slot.
	blockerDone := make(chan struct{})
	go func() {
		defer close(blockerDone)
		req := httptest.NewRequest(http.MethodGet, "/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2Fblocker.png", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
	}()
	<-blockerStarted

	sharedURL := "/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2Fshared.png"

	// Caller A starts the shared flight and blocks waiting on upstreamSem.
	ctxA, cancelA := context.WithCancel(context.Background())
	recA := httptest.NewRecorder()
	doneA := make(chan struct{})
	go func() {
		defer close(doneA)
		req := httptest.NewRequest(http.MethodGet, sharedURL, nil).WithContext(ctxA)
		h.ServeHTTP(recA, req)
	}()

	// Wait until flight is registered for shared.png, then attach Caller B.
	key, _ := imageCacheKey("https://s1.52poke.com/wiki/shared.png")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		srv.imgProxy.mu.Lock()
		_, ok := srv.imgProxy.inflight[key]
		srv.imgProxy.mu.Unlock()
		if ok {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	recB := httptest.NewRecorder()
	doneB := make(chan struct{})
	go func() {
		defer close(doneB)
		req := httptest.NewRequest(http.MethodGet, sharedURL, nil)
		h.ServeHTTP(recB, req)
	}()

	// Wait until Caller B increments waiters to 2.
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		srv.imgProxy.mu.Lock()
		f := srv.imgProxy.inflight[key]
		w := 0
		if f != nil {
			w = f.waiters
		}
		srv.imgProxy.mu.Unlock()
		if w >= 2 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	// Cancel Caller A while semaphore is still held; Caller A fails with 504 no-store.
	cancelA()
	<-doneA
	if recA.Code != http.StatusGatewayTimeout {
		t.Fatalf("cancelled caller A => %d, want 504", recA.Code)
	}
	if recA.Header().Get("Cache-Control") != imageProxyNoStoreCacheHdr {
		t.Fatalf("cancelled caller A Cache-Control = %q, want %q", recA.Header().Get("Cache-Control"), imageProxyNoStoreCacheHdr)
	}

	// Release semaphore; Caller B must still succeed with 200 and only one upstream hit.
	close(releaseBlocker)
	<-blockerDone
	<-doneB
	if recB.Code != http.StatusOK || !bytes.Equal(recB.Body.Bytes(), samplePNG) {
		t.Fatalf("waiter B => %d (len=%d), want 200 with samplePNG", recB.Code, recB.Body.Len())
	}
	if got := sharedHits.Load(); got != 1 {
		t.Fatalf("shared upstream hits = %d, want 1", got)
	}
}

func TestImageProxyTrustedProxiesAndLRURateLimiter(t *testing.T) {
	mockClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"image/png"}},
				Body:       io.NopCloser(bytes.NewReader(samplePNG)),
			}, nil
		}),
	}
	target := "/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2Fratelimit.png"

	// 1. Default (TrustedProxies empty): spoofed X-Forwarded-For must be ignored.
	srvNoTrust := NewServer(nil, Config{
		ImageCacheDir:       t.TempDir(),
		ImageProxyClient:    mockClient,
		ImageProxyRateLimit: 1, // burst=2
	})
	hNoTrust := srvNoTrust.Handler()
	var saw429 bool
	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.RemoteAddr = "198.51.100.7:54321"
		req.Header.Set("X-Forwarded-For", fmt.Sprintf("1.2.3.%d", i+1))
		rec := httptest.NewRecorder()
		hNoTrust.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			saw429 = true
			if got := rec.Header().Get("Cache-Control"); got != imageProxyNoStoreCacheHdr {
				t.Fatalf("429 Cache-Control = %q, want %q", got, imageProxyNoStoreCacheHdr)
			}
			break
		}
	}
	if !saw429 {
		t.Fatalf("expected 429 when spoofing X-Forwarded-For with TrustedProxies disabled")
	}

	// 2. Trusted Docker bridge CIDR: right-most non-private XFF IP (real client) is used,
	// ignoring attacker-forged leftmost XFF values.
	srvTrusted := NewServer(nil, Config{
		ImageCacheDir:       t.TempDir(),
		ImageProxyClient:    mockClient,
		ImageProxyRateLimit: 1, // burst=2
		TrustedProxies:      []string{"172.16.0.0/12"},
	})
	hTrusted := srvTrusted.Handler()
	saw429 = false
	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.RemoteAddr = "172.18.0.2:44321"
		req.Header.Set("X-Forwarded-For", fmt.Sprintf("9.9.9.%d, 203.0.113.55", i+1))
		rec := httptest.NewRecorder()
		hTrusted.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			saw429 = true
			break
		}
	}
	if !saw429 {
		t.Fatalf("expected 429 for real client IP 203.0.113.55 even when leftmost XFF is rotated")
	}

	// Distinct client IP through trusted Caddy proxy still has its own bucket.
	reqOther := httptest.NewRequest(http.MethodGet, target, nil)
	reqOther.RemoteAddr = "172.18.0.3:44322"
	reqOther.Header.Set("X-Forwarded-For", "203.0.113.88")
	recOther := httptest.NewRecorder()
	hTrusted.ServeHTTP(recOther, reqOther)
	if recOther.Code != http.StatusOK {
		t.Fatalf("distinct client through trusted proxy => %d, want 200", recOther.Code)
	}

	// 3. O(1) LRU eviction in ipRateLimiter keeps capacity bounded and evicts least recently used IP.
	lim := newIPRateLimiterWithCap(1, 2)
	lim.allow("10.0.0.1") // lru: [1]
	lim.allow("10.0.0.2") // lru: [2, 1]
	lim.allow("10.0.0.1") // touch 1 -> lru: [1, 2]
	lim.allow("10.0.0.3") // evicts 2 -> lru: [3, 1]
	if len(lim.buckets) != 2 {
		t.Fatalf("limiter buckets len = %d, want 2", len(lim.buckets))
	}
	if _, ok := lim.buckets["10.0.0.2"]; ok {
		t.Fatalf("expected least recently used IP 10.0.0.2 to be evicted")
	}
	if _, ok := lim.buckets["10.0.0.1"]; !ok {
		t.Fatalf("expected recently used IP 10.0.0.1 to remain in limiter")
	}
}

func TestImageProxyDiskCacheLRUEviction(t *testing.T) {
	mockClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"image/png"}},
				Body:       io.NopCloser(bytes.NewReader(samplePNG)),
			}, nil
		}),
	}
	cacheDir := t.TempDir()
	srv := NewServer(nil, Config{
		ImageCacheDir:       cacheDir,
		ImageProxyClient:    mockClient,
		ImageCacheMaxBytes:  int64(len(samplePNG) * 2),
		ImageProxyRateLimit: -1,
	})
	srv.imgProxy.touchInterval = 10 * time.Millisecond
	srv.imgProxy.recentProtectAge = 0
	h := srv.Handler()

	urls := []string{
		"https://s1.52poke.com/wiki/hot_a.png",
		"https://s1.52poke.com/wiki/cold_b.png",
		"https://s1.52poke.com/wiki/fresh_c.png",
	}
	for _, raw := range urls {
		req := httptest.NewRequest(http.MethodGet, "/api/image-proxy?url="+strings.ReplaceAll(raw, ":", "%3A"), nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s => %d, want 200", raw, rec.Code)
		}
	}

	// Backdate hot_a (oldest) and cold_b (second oldest) so FIFO would evict hot_a first.
	keyA, _ := imageCacheKey(urls[0])
	keyB, _ := imageCacheKey(urls[1])
	pathA, _ := srv.imgProxy.cachePaths(keyA)
	pathB, _ := srv.imgProxy.cachePaths(keyB)
	tOldest := time.Now().Add(-3 * time.Hour)
	tOlder := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(pathA, tOldest, tOldest); err != nil {
		t.Fatalf("chtimes A: %v", err)
	}
	if err := os.Chtimes(pathB, tOlder, tOlder); err != nil {
		t.Fatalf("chtimes B: %v", err)
	}

	// Also plant a stale orphaned .tmp-* file to verify prune cleans it up.
	staleTmp := filepath.Join(filepath.Dir(pathA), ".tmp-orphan")
	if err := os.WriteFile(staleTmp, []byte("partial"), 0o644); err != nil {
		t.Fatalf("write stale tmp: %v", err)
	}
	staleTime := time.Now().Add(-10 * time.Minute)
	_ = os.Chtimes(staleTmp, staleTime, staleTime)

	// Access hot_a to trigger asynchronous pseudo-LRU mtime touch.
	reqHit := httptest.NewRequest(http.MethodGet, "/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2Fhot_a.png", nil)
	recHit := httptest.NewRecorder()
	h.ServeHTTP(recHit, reqHit)
	if recHit.Code != http.StatusOK {
		t.Fatalf("hot_a hit => %d", recHit.Code)
	}

	// Wait for async touch goroutine to refresh hot_a mtime.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		info, err := os.Stat(pathA)
		if err == nil && info.ModTime().After(tOlder) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	srv.imgProxy.pruneDiskCache()

	if _, err := os.Stat(pathA); err != nil {
		t.Fatalf("expected hot image hot_a to survive LRU prune, got err=%v", err)
	}
	if _, err := os.Stat(pathB); !os.IsNotExist(err) {
		t.Fatalf("expected cold image cold_b to be evicted, stat err=%v", err)
	}
	if _, err := os.Stat(staleTmp); !os.IsNotExist(err) {
		t.Fatalf("expected stale .tmp-orphan to be cleaned up, stat err=%v", err)
	}
}

type countingReader struct {
	r    io.Reader
	read atomic.Int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.read.Add(int64(n))
	return n, err
}

func TestImageProxyContentLengthAndStreamingGuards(t *testing.T) {
	var clBody *countingReader
	var htmlBody *countingReader

	mockClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Path {
			case "/wiki/huge-cl.png":
				clBody = &countingReader{r: bytes.NewReader(make([]byte, 1024))}
				return &http.Response{
					StatusCode:    http.StatusOK,
					ContentLength: maxImageProxyBytes + 1,
					Header:        http.Header{"Content-Type": []string{"image/png"}},
					Body:          io.NopCloser(clBody),
				}, nil
			case "/wiki/huge-chunked.png":
				// Valid PNG prefix followed by > maxImageProxyBytes payload with ContentLength = -1.
				payload := make([]byte, maxImageProxyBytes+64)
				copy(payload, samplePNG)
				return &http.Response{
					StatusCode:    http.StatusOK,
					ContentLength: -1,
					Header:        http.Header{"Content-Type": []string{"image/png"}},
					Body:          io.NopCloser(bytes.NewReader(payload)),
				}, nil
			case "/wiki/big-html.png":
				buf := append([]byte("<html><body>blocked"), make([]byte, 64<<10)...)
				htmlBody = &countingReader{r: bytes.NewReader(buf)}
				return &http.Response{
					StatusCode:    http.StatusOK,
					ContentLength: int64(len(buf)),
					Header:        http.Header{"Content-Type": []string{"text/html"}},
					Body:          io.NopCloser(htmlBody),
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

	cacheDir := t.TempDir()
	srv := NewServer(nil, Config{
		ImageCacheDir:       cacheDir,
		ImageProxyClient:    mockClient,
		ImageProxyRateLimit: -1,
	})
	h := srv.Handler()

	// 1. Oversized Content-Length is rejected before reading any body bytes.
	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2Fhuge-cl.png", nil))
	if rec1.Code != http.StatusBadGateway {
		t.Fatalf("huge Content-Length => %d, want 502", rec1.Code)
	}
	if rec1.Header().Get("Cache-Control") != imageProxyNoStoreCacheHdr {
		t.Fatalf("502 Cache-Control = %q, want %q", rec1.Header().Get("Cache-Control"), imageProxyNoStoreCacheHdr)
	}
	if clBody.read.Load() != 0 {
		t.Fatalf("bytes read on oversized Content-Length = %d, want 0", clBody.read.Load())
	}

	// 2. Chunked oversized response is rejected during disk streaming without committing cache files.
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2Fhuge-chunked.png", nil))
	if rec2.Code != http.StatusBadGateway {
		t.Fatalf("huge chunked => %d, want 502", rec2.Code)
	}
	keyChunked, _ := imageCacheKey("https://s1.52poke.com/wiki/huge-chunked.png")
	dataPath, _ := srv.imgProxy.cachePaths(keyChunked)
	if _, err := os.Stat(dataPath); !os.IsNotExist(err) {
		t.Fatalf("oversized streamed file should not be committed to disk")
	}

	// 3. Large HTML/WAF response is rejected after sniffing at most 512 bytes.
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, httptest.NewRequest(http.MethodGet, "/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2Fbig-html.png", nil))
	if rec3.Code != http.StatusBadGateway {
		t.Fatalf("big HTML => %d, want 502", rec3.Code)
	}
	if htmlBody.read.Load() > 512 {
		t.Fatalf("non-image HTML read %d bytes, want <= 512", htmlBody.read.Load())
	}
}

func TestImageProxyNegativeCacheAndErrorHeaders(t *testing.T) {
	var hits404 atomic.Int32
	var hits502 atomic.Int32

	mockClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Path {
			case "/wiki/missing.png":
				hits404.Add(1)
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Header:     http.Header{"Content-Type": []string{"text/plain"}},
					Body:       io.NopCloser(bytes.NewReader([]byte("404"))),
				}, nil
			case "/wiki/waf.png":
				hits502.Add(1)
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"text/html"}},
					Body:       io.NopCloser(bytes.NewReader([]byte("<html>challenge</html>"))),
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

	srv := NewServer(nil, Config{
		ImageCacheDir:       t.TempDir(),
		ImageProxyClient:    mockClient,
		ImageProxyRateLimit: -1,
	})
	h := srv.Handler()

	// 1. 400 validation error emits Cache-Control: no-store.
	recBad := httptest.NewRecorder()
	h.ServeHTTP(recBad, httptest.NewRequest(http.MethodGet, "/api/image-proxy", nil))
	if recBad.Code != http.StatusBadRequest || recBad.Header().Get("Cache-Control") != imageProxyNoStoreCacheHdr {
		t.Fatalf("400 => code=%d cc=%q, want 400 + no-store", recBad.Code, recBad.Header().Get("Cache-Control"))
	}

	// 2. First 404 hits upstream and sets short edge/browser Cache-Control.
	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2Fmissing.png", nil))
	if rec1.Code != http.StatusNotFound {
		t.Fatalf("first 404 => %d, want 404", rec1.Code)
	}
	if rec1.Header().Get("Cache-Control") != imageProxyNotFoundCacheHdr {
		t.Fatalf("404 Cache-Control = %q, want %q", rec1.Header().Get("Cache-Control"), imageProxyNotFoundCacheHdr)
	}
	if hits404.Load() != 1 {
		t.Fatalf("hits404 = %d, want 1", hits404.Load())
	}

	// 3. Subsequent 404 (including cache-busting query variant & HEAD) hits negative cache without upstream call.
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2Fmissing.png%3Fr%3D999", nil))
	if rec2.Code != http.StatusNotFound || rec2.Header().Get("Cache-Control") != imageProxyNotFoundCacheHdr {
		t.Fatalf("neg-cached 404 => code=%d cc=%q", rec2.Code, rec2.Header().Get("Cache-Control"))
	}
	recHead := httptest.NewRecorder()
	h.ServeHTTP(recHead, httptest.NewRequest(http.MethodHead, "/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2Fmissing.png", nil))
	if recHead.Code != http.StatusNotFound || recHead.Body.Len() != 0 {
		t.Fatalf("HEAD neg-cached 404 => code=%d bodyLen=%d", recHead.Code, recHead.Body.Len())
	}
	if hits404.Load() != 1 {
		t.Fatalf("hits404 after negative cache hits = %d, want 1", hits404.Load())
	}

	// 4. Non-image 502 (e.g. transient upstream WAF challenge) returns no-store and is NOT negatively cached.
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2Fwaf.png", nil))
		if rec.Code != http.StatusBadGateway || rec.Header().Get("Cache-Control") != imageProxyNoStoreCacheHdr {
			t.Fatalf("502 attempt %d => code=%d cc=%q", i, rec.Code, rec.Header().Get("Cache-Control"))
		}
	}
	if hits502.Load() != 2 {
		t.Fatalf("502 should not be negatively cached: hits502=%d, want 2", hits502.Load())
	}
}

func TestImageProxyURLCanonicalizationAndMemoryFallback(t *testing.T) {
	var upstreamHits atomic.Int32
	var seenURL string

	mockClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			upstreamHits.Add(1)
			seenURL = req.URL.String()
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
		ImageProxyRateLimit: -1,
	})
	h := srv.Handler()

	// http, uppercase host, explicit :80, query & fragment all normalize to canonical https URL.
	variants := []string{
		"/api/image-proxy?url=http%3A%2F%2FS1.52POKE.COM%3A80%2Fwiki%2F1%2F10%2FHOME_025.png%3Fv%3D1%23top",
		"/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%3A443%2Fwiki%2F1%2F10%2FHOME_025.png",
		"/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2F1%2F10%2FHOME_025.png",
	}
	for _, u := range variants {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, u, nil))
		if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), samplePNG) {
			t.Fatalf("GET %s => %d", u, rec.Code)
		}
	}
	if seenURL != "https://s1.52poke.com/wiki/1/10/HOME_025.png" {
		t.Fatalf("upstream URL = %q, want canonical https URL", seenURL)
	}
	if upstreamHits.Load() != 1 {
		t.Fatalf("all canonical URL variants should share one cache entry, hits=%d", upstreamHits.Load())
	}

	// Mismatched scheme/port combinations are rejected.
	for _, bad := range []string{
		"/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%3A80%2Fwiki%2Fa.png",
		"/api/image-proxy?url=http%3A%2F%2Fs1.52poke.com%3A443%2Fwiki%2Fa.png",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, bad, nil))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("GET %s => %d, want 400", bad, rec.Code)
		}
	}

	// In-memory fallback still works cleanly when cacheDir is empty.
	srvMem := NewServer(nil, Config{
		ImageCacheDir:       "",
		ImageProxyClient:    mockClient,
		ImageProxyRateLimit: -1,
	})
	recMem := httptest.NewRecorder()
	srvMem.Handler().ServeHTTP(recMem, httptest.NewRequest(http.MethodGet, "/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2Fmem.png", nil))
	if recMem.Code != http.StatusOK || !bytes.Equal(recMem.Body.Bytes(), samplePNG) {
		t.Fatalf("in-memory fallback GET => %d", recMem.Code)
	}
}
