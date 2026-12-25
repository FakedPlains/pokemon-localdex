package api

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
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
}
