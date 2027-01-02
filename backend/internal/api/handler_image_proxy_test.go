package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"

	"github.com/fakedplains/pokemon-localdex/internal/imageproxy"
	"github.com/gin-gonic/gin"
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

func TestImageProxyHTTPProtocolAndHeaders(t *testing.T) {
	var upstreamHits atomic.Int32

	mockClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			upstreamHits.Add(1)
			switch req.URL.Path {
			case "/wiki/notfound.png":
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Header:     http.Header{"Content-Type": []string{"text/plain"}},
					Body:       io.NopCloser(bytes.NewReader([]byte("not found"))),
				}, nil
			case "/wiki/waf.png":
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"text/html"}},
					Body:       io.NopCloser(bytes.NewReader([]byte("<html>blocked</html>"))),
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
		ImageProxy: imageproxy.New(imageproxy.Config{
			CacheDir: t.TempDir(),
			Client:   mockClient,
		}),
		ImageProxyRateLimit: -1,
	})
	h := srv.Handler()

	// 1. Validation failure returns 400 + Cache-Control: no-store.
	recBad := httptest.NewRecorder()
	h.ServeHTTP(recBad, httptest.NewRequest(http.MethodGet, "/api/image-proxy?url=https://evil.example.com/a.png", nil))
	if recBad.Code != http.StatusBadRequest || recBad.Header().Get("Cache-Control") != imageProxyNoStoreCacheHdr {
		t.Fatalf("bad url => code=%d cc=%q, want 400 + no-store", recBad.Code, recBad.Header().Get("Cache-Control"))
	}

	// 2. First valid GET streams image bytes with security, cache, CORS, and Vary headers.
	target := "/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2F1%2F10%2FHOME_001.png"
	req1 := httptest.NewRequest(http.MethodGet, target, nil)
	req1.Header.Set("Origin", "https://dex.example.com")
	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK || !bytes.Equal(rec1.Body.Bytes(), samplePNG) {
		t.Fatalf("GET image => code=%d bodyLen=%d", rec1.Code, rec1.Body.Len())
	}
	if rec1.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("Content-Type = %q, want image/png", rec1.Header().Get("Content-Type"))
	}
	if rec1.Header().Get("Cache-Control") != imageProxyCacheHeader {
		t.Fatalf("Cache-Control = %q, want %q", rec1.Header().Get("Cache-Control"), imageProxyCacheHeader)
	}
	if rec1.Header().Get("Content-Security-Policy") != imageProxyCSPHeader {
		t.Fatalf("CSP = %q, want %q", rec1.Header().Get("Content-Security-Policy"), imageProxyCSPHeader)
	}
	if rec1.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("ACAO = %q, want *", rec1.Header().Get("Access-Control-Allow-Origin"))
	}
	if !bytes.Contains([]byte(rec1.Header().Get("Vary")), []byte("Origin")) {
		t.Fatalf("Vary = %q, want Origin", rec1.Header().Get("Vary"))
	}
	etag := rec1.Header().Get("ETag")
	if etag == "" {
		t.Fatalf("expected non-empty ETag")
	}

	// 3. Weak & multi-ETag If-None-Match short-circuits to 304 without upstream hit.
	hitsAfterFirst := upstreamHits.Load()
	req304 := httptest.NewRequest(http.MethodGet, target, nil)
	req304.Header.Set("If-None-Match", `"other", W/`+etag)
	rec304 := httptest.NewRecorder()
	h.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified || rec304.Body.Len() != 0 {
		t.Fatalf("304 => code=%d bodyLen=%d", rec304.Code, rec304.Body.Len())
	}

	// 4. HEAD returns 200 + metadata with empty body and no upstream hit.
	recHead := httptest.NewRecorder()
	h.ServeHTTP(recHead, httptest.NewRequest(http.MethodHead, target, nil))
	if recHead.Code != http.StatusOK || recHead.Body.Len() != 0 || recHead.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("HEAD => code=%d bodyLen=%d ct=%q", recHead.Code, recHead.Body.Len(), recHead.Header().Get("Content-Type"))
	}
	if upstreamHits.Load() != hitsAfterFirst {
		t.Fatalf("expected no upstream hit for 304/HEAD")
	}

	// 5. Upstream 404 sets short edge/browser Cache-Control and HEAD omits body.
	rec404 := httptest.NewRecorder()
	h.ServeHTTP(rec404, httptest.NewRequest(http.MethodGet, "/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2Fnotfound.png", nil))
	if rec404.Code != http.StatusNotFound || rec404.Header().Get("Cache-Control") != imageProxyNotFoundCacheHdr {
		t.Fatalf("404 => code=%d cc=%q", rec404.Code, rec404.Header().Get("Cache-Control"))
	}
	rec404Head := httptest.NewRecorder()
	h.ServeHTTP(rec404Head, httptest.NewRequest(http.MethodHead, "/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2Fnotfound.png", nil))
	if rec404Head.Code != http.StatusNotFound || rec404Head.Body.Len() != 0 || rec404Head.Header().Get("Cache-Control") != imageProxyNotFoundCacheHdr {
		t.Fatalf("HEAD 404 => code=%d bodyLen=%d cc=%q", rec404Head.Code, rec404Head.Body.Len(), rec404Head.Header().Get("Cache-Control"))
	}

	// 6. Upstream 502 explicitly sets Cache-Control: no-store.
	rec502 := httptest.NewRecorder()
	h.ServeHTTP(rec502, httptest.NewRequest(http.MethodGet, "/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2Fwaf.png", nil))
	if rec502.Code != http.StatusBadGateway || rec502.Header().Get("Cache-Control") != imageProxyNoStoreCacheHdr {
		t.Fatalf("502 => code=%d cc=%q", rec502.Code, rec502.Header().Get("Cache-Control"))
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

	// 1. Default (TrustedProxies empty): spoofed X-Forwarded-For must be ignored on uncached misses.
	srvNoTrust := NewServer(nil, Config{
		ImageProxy:          imageproxy.New(imageproxy.Config{CacheDir: t.TempDir(), Client: mockClient}),
		ImageProxyRateLimit: 1, // miss burst=2, hit burst=8
	})
	hNoTrust := srvNoTrust.Handler()
	var saw429 bool
	for i := 0; i < 5; i++ {
		missURL := fmt.Sprintf("/api/image-proxy?url=https%%3A%%2F%%2Fs1.52poke.com%%2Fwiki%%2Fmiss-notrust-%d.png", i)
		req := httptest.NewRequest(http.MethodGet, missURL, nil)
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
		ImageProxy:          imageproxy.New(imageproxy.Config{CacheDir: t.TempDir(), Client: mockClient}),
		ImageProxyRateLimit: 1, // miss burst=2, hit burst=8
		TrustedProxies:      []string{"172.16.0.0/12"},
	})
	hTrusted := srvTrusted.Handler()
	saw429 = false
	for i := 0; i < 5; i++ {
		missURL := fmt.Sprintf("/api/image-proxy?url=https%%3A%%2F%%2Fs1.52poke.com%%2Fwiki%%2Fmiss-trusted-%d.png", i)
		req := httptest.NewRequest(http.MethodGet, missURL, nil)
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

	// 2b. Disk cache hits receive the wider 4x hit budget (passing strict miss burst=2
	// without 429) while still enforcing flood protection beyond hit burst=8.
	primeReq := httptest.NewRequest(http.MethodGet, target, nil)
	primeReq.RemoteAddr = "172.18.0.3:44322"
	primeReq.Header.Set("X-Forwarded-For", "203.0.113.88")
	primeRec := httptest.NewRecorder()
	hTrusted.ServeHTTP(primeRec, primeReq)
	if primeRec.Code != http.StatusOK {
		t.Fatalf("distinct client initial fetch => %d, want 200", primeRec.Code)
	}
	// Requests 2..8 hit disk cache and must all succeed (well past strict miss burst=2).
	for i := 0; i < 7; i++ {
		hitReq := httptest.NewRequest(http.MethodGet, target, nil)
		hitReq.RemoteAddr = "172.18.0.3:44322"
		hitReq.Header.Set("X-Forwarded-For", "203.0.113.88")
		hitRec := httptest.NewRecorder()
		hTrusted.ServeHTTP(hitRec, hitReq)
		if hitRec.Code != http.StatusOK {
			t.Fatalf("disk-cache hit #%d => %d, want 200 under 4x hit burst", i+2, hitRec.Code)
		}
	}
	// Request 9 exceeds hit burst=8 and returns 429 with Cache-Control: no-store.
	floodReq := httptest.NewRequest(http.MethodGet, target, nil)
	floodReq.RemoteAddr = "172.18.0.3:44322"
	floodReq.Header.Set("X-Forwarded-For", "203.0.113.88")
	floodRec := httptest.NewRecorder()
	hTrusted.ServeHTTP(floodRec, floodReq)
	if floodRec.Code != http.StatusTooManyRequests || floodRec.Header().Get("Cache-Control") != imageProxyNoStoreCacheHdr {
		t.Fatalf("disk-cache flood => code=%d cc=%q, want 429 + no-store", floodRec.Code, floodRec.Header().Get("Cache-Control"))
	}

	// 3. O(1) LRU eviction in ipRateLimiter keeps capacity bounded and evicts least recently used IP.
	lim := newIPRateLimiterWithCap(1, 2)
	lim.allow("10.0.0.1")
	lim.allow("10.0.0.2")
	lim.allow("10.0.0.1") // touch 1 -> 2 is LRU
	lim.allow("10.0.0.3") // evicts 2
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

func TestImageProxyStaleCacheAutoRefetchAndSingleVaryOrigin(t *testing.T) {
	var hits atomic.Int32
	mockClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			hits.Add(1)
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"image/png"}},
				Body:       io.NopCloser(bytes.NewReader(samplePNG)),
			}, nil
		}),
	}
	cacheDir := t.TempDir()
	srv := NewServer(nil, Config{
		ImageProxy:          imageproxy.New(imageproxy.Config{CacheDir: cacheDir, Client: mockClient}),
		ImageProxyRateLimit: -1,
		AllowedOrigins:      []string{"https://pokechampdex.win"},
	})
	h := srv.Handler()
	target := "/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2Fselfheal.png"

	// 1. Prime cache and verify Vary: Origin is not duplicated under whitelist CORS.
	req1 := httptest.NewRequest(http.MethodGet, target, nil)
	req1.Header.Set("Origin", "https://pokechampdex.win")
	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("initial GET => %d, want 200", rec1.Code)
	}
	varyVals := strings.Join(rec1.Header().Values("Vary"), ",")
	if strings.Count(strings.ToLower(varyVals), "origin") != 1 {
		t.Fatalf("Vary = %q, want exactly one Origin token", varyVals)
	}

	// 2. Corrupt the cached .bin file on disk; next GET must self-heal via transparent re-fetch.
	var binPath string
	_ = filepath.Walk(cacheDir, func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && strings.HasSuffix(path, ".bin") {
			binPath = path
		}
		return nil
	})
	if binPath == "" {
		t.Fatalf("expected cached .bin file in %s", cacheDir)
	}
	if err := os.WriteFile(binPath, []byte("<html>corrupted</html>"), 0o644); err != nil {
		t.Fatalf("corrupt bin: %v", err)
	}

	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, target, nil))
	if rec2.Code != http.StatusOK || !bytes.Equal(rec2.Body.Bytes(), samplePNG) {
		t.Fatalf("self-heal GET => code=%d bodyLen=%d, want 200 with samplePNG", rec2.Code, rec2.Body.Len())
	}
	if hits.Load() != 2 {
		t.Fatalf("upstream hits after corruption self-heal = %d, want 2", hits.Load())
	}
}

func TestImageProxyDesensitizedErrorsAndTimeoutMapping(t *testing.T) {
	mockClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Path == "/wiki/timeout.png" {
				return nil, context.DeadlineExceeded
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"image/png"}},
				Body:       io.NopCloser(bytes.NewReader(samplePNG)),
			}, nil
		}),
	}

	// Point CacheDir at a regular file so streamToDisk fails with an os.PathError
	// containing a real local filesystem path, verifying 502 response is desensitized.
	blockingFile := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blockingFile, []byte("x"), 0o644); err != nil {
		t.Fatalf("create blocking file: %v", err)
	}
	srv := NewServer(nil, Config{
		ImageProxy:          imageproxy.New(imageproxy.Config{CacheDir: blockingFile, Client: mockClient}),
		ImageProxyRateLimit: -1,
	})
	h := srv.Handler()

	// 1. 502 must return fixed desensitized message and never leak blockingFile path.
	rec502 := httptest.NewRecorder()
	h.ServeHTTP(rec502, httptest.NewRequest(http.MethodGet, "/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2Fdiskfail.png", nil))
	if rec502.Code != http.StatusBadGateway {
		t.Fatalf("disk error => %d, want 502", rec502.Code)
	}
	var body502 map[string]string
	if err := json.Unmarshal(rec502.Body.Bytes(), &body502); err != nil {
		t.Fatalf("decode 502 json: %v", err)
	}
	if body502["error"] != msgImageProxyUpstreamError || strings.Contains(rec502.Body.String(), "not-a-dir") {
		t.Fatalf("502 leaked internal details: %s", rec502.Body.String())
	}

	// 2. Upstream timeout maps to 504 with fixed desensitized message and no-store.
	rec504 := httptest.NewRecorder()
	h.ServeHTTP(rec504, httptest.NewRequest(http.MethodGet, "/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2Ftimeout.png", nil))
	if rec504.Code != http.StatusGatewayTimeout || rec504.Header().Get("Cache-Control") != imageProxyNoStoreCacheHdr {
		t.Fatalf("timeout => code=%d cc=%q, want 504 + no-store", rec504.Code, rec504.Header().Get("Cache-Control"))
	}
	var body504 map[string]string
	_ = json.Unmarshal(rec504.Body.Bytes(), &body504)
	if body504["error"] != msgImageProxyTimeout {
		t.Fatalf("504 error = %q, want %q", body504["error"], msgImageProxyTimeout)
	}

	// 3. Cacheable 404 must emit Vary: Origin so non-Origin misses cannot poison CORS CDN cache.
	notFoundClient := &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusNotFound,
				Header:     http.Header{"Content-Type": []string{"text/plain"}},
				Body:       io.NopCloser(strings.NewReader("missing")),
			}, nil
		}),
	}
	srv404 := NewServer(nil, Config{
		ImageProxy:          imageproxy.New(imageproxy.Config{CacheDir: t.TempDir(), Client: notFoundClient}),
		ImageProxyRateLimit: -1,
		AllowedOrigins:      []string{"https://pokechampdex.win"},
	})
	rec404 := httptest.NewRecorder()
	srv404.Handler().ServeHTTP(rec404, httptest.NewRequest(http.MethodGet, "/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fwiki%2F404.png", nil))
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("404 => code=%d, want 404", rec404.Code)
	}
	if rec404.Header().Get("Cache-Control") != imageProxyNotFoundCacheHdr {
		t.Fatalf("404 Cache-Control = %q, want %q", rec404.Header().Get("Cache-Control"), imageProxyNotFoundCacheHdr)
	}
	hasVaryOrigin := false
	for _, v := range rec404.Header().Values("Vary") {
		for _, part := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(part), "Origin") {
				hasVaryOrigin = true
			}
		}
	}
	if !hasVaryOrigin {
		t.Fatalf("404 missing Vary: Origin header (Vary=%v)", rec404.Header().Values("Vary"))
	}
}

func TestServerRecoveryWrittenGuardAndTruncateLogURI(t *testing.T) {
	// 1. UTF-8 safe log URI truncation preserves rune boundaries and strips CR/LF.
	longZh := "/api/pokemon?q=" + strings.Repeat("皮卡丘", 40) + "\r\ninjected"
	truncated := truncateLogURI(longZh, 32)
	if !utf8.ValidString(truncated) {
		t.Fatalf("truncateLogURI produced invalid UTF-8: %q", truncated)
	}
	if !strings.HasSuffix(truncated, "...(truncated)") {
		t.Fatalf("expected truncation suffix, got %q", truncated)
	}
	shortCRLF := "/api/pokemon?q=a\r\nb"
	if got := truncateLogURI(shortCRLF, 64); strings.ContainsAny(got, "\r\n") {
		t.Fatalf("expected CR/LF to be sanitized, got %q", got)
	}

	// 2. Panic after streaming bytes have already been written must not append JSON envelope.
	srv := NewServer(nil, Config{ImageProxyRateLimit: -1})
	srv.Engine().GET("/test-stream-panic", func(c *gin.Context) {
		c.Status(http.StatusOK)
		_, _ = c.Writer.Write([]byte("BINARY_PREFIX"))
		panic("mid-stream boom")
	})
	srv.Engine().GET("/test-early-panic", func(c *gin.Context) {
		panic("before-write boom")
	})

	recStream := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recStream, httptest.NewRequest(http.MethodGet, "/test-stream-panic", nil))
	if recStream.Body.String() != "BINARY_PREFIX" {
		t.Fatalf("mid-stream panic corrupted response body: %q", recStream.Body.String())
	}

	recEarly := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recEarly, httptest.NewRequest(http.MethodGet, "/test-early-panic", nil))
	if !strings.Contains(recEarly.Body.String(), `"code":50000`) {
		t.Fatalf("early panic should return JSON envelope 50000, got: %s", recEarly.Body.String())
	}
}
