package crawler

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/andybalholm/brotli"
)

func TestSnapshotClientDecodesBrotliGzipPlainAndCaches(t *testing.T) {
	payload := `{"ok":true,"name":"ガオガエン"}`
	var hits atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if got := r.Header.Get("Accept-Encoding"); got != "br, gzip" {
			t.Errorf("expected Accept-Encoding 'br, gzip', got %q", got)
		}
		switch r.URL.Path {
		case "/br":
			w.Header().Set("Content-Encoding", "br")
			bw := brotli.NewWriter(w)
			_, _ = bw.Write([]byte(payload))
			_ = bw.Close()
		case "/gzip":
			w.Header().Set("Content-Encoding", "gzip")
			gw := gzip.NewWriter(w)
			_, _ = gw.Write([]byte(payload))
			_ = gw.Close()
		case "/plain":
			_, _ = w.Write([]byte(payload))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := &SnapshotClient{
		RawDir:          t.TempDir(),
		RefreshRaw:      true,
		RequestInterval: time.Millisecond,
		HTTPClient:      srv.Client(),
	}

	for _, tc := range []struct {
		key  string
		path string
	}{
		{"br-key", "/br"},
		{"gzip-key", "/gzip"},
		{"plain-key", "/plain"},
	} {
		page, err := client.LoadOrFetch(context.Background(), tc.key, srv.URL+tc.path)
		if err != nil {
			t.Fatalf("LoadOrFetch(%s): %v", tc.path, err)
		}
		if page.HTML != payload {
			t.Fatalf("LoadOrFetch(%s) body = %q, want %q", tc.path, page.HTML, payload)
		}
	}

	if hits.Load() != 3 {
		t.Fatalf("expected 3 HTTP requests, got %d", hits.Load())
	}

	// Second call in the same cycle should reuse per-run cache without hitting server.
	page, err := client.LoadOrFetch(context.Background(), "br-key", srv.URL+"/br")
	if err != nil || page.HTML != payload {
		t.Fatalf("cached LoadOrFetch failed: page=%+v err=%v", page, err)
	}
	if hits.Load() != 3 {
		t.Fatalf("expected cache hit with 3 total requests, got %d", hits.Load())
	}
}

func TestSnapshotClientMaps404RetriesAndContextCancel(t *testing.T) {
	var flakyHits atomic.Int32
	started := make(chan struct{})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/missing":
			http.Error(w, "not found", http.StatusNotFound)
		case "/boom":
			http.Error(w, "internal error", http.StatusInternalServerError)
		case "/flaky":
			if flakyHits.Add(1) == 1 {
				http.Error(w, "temporary", http.StatusServiceUnavailable)
				return
			}
			_, _ = w.Write([]byte("<html><title>測試標題</title></html>"))
		case "/slow":
			close(started)
			<-r.Context().Done()
		}
	}))
	defer srv.Close()

	client := &SnapshotClient{
		RawDir:          t.TempDir(),
		RefreshRaw:      true,
		RequestInterval: time.Millisecond,
		HTTPClient:      srv.Client(),
		MaxRetries:      1,
	}

	if _, err := client.Fetch(context.Background(), srv.URL+"/missing"); !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("expected ErrPageNotFound for 404, got %v", err)
	}
	if _, err := client.Fetch(context.Background(), srv.URL+"/boom"); err == nil || errors.Is(err, ErrPageNotFound) {
		t.Fatalf("expected non-404 error for 500, got %v", err)
	}

	// Retry recovers from transient 503 and extracts simplified HTML title
	retryClient := &SnapshotClient{
		RawDir:          t.TempDir(),
		RefreshRaw:      true,
		RequestInterval: time.Millisecond,
		HTTPClient:      srv.Client(),
		MaxRetries:      2,
		ExtractTitle: func(_, body string) string {
			return ExtractHTMLTitle(body)
		},
	}
	page, err := retryClient.LoadOrFetch(context.Background(), "flaky", srv.URL+"/flaky")
	if err != nil {
		t.Fatalf("LoadOrFetch flaky: %v", err)
	}
	if flakyHits.Load() != 2 || page.Title != "测试标题" {
		t.Fatalf("expected 2 attempts and simplified title, got hits=%d title=%q", flakyHits.Load(), page.Title)
	}

	// Context cancellation aborts in-flight request promptly
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		_, err := client.Fetch(ctx, srv.URL+"/slow")
		errCh <- err
	}()
	<-started
	cancel()
	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Fetch did not abort promptly on context cancellation")
	}
}

func TestSnapshotClientWaitRateLimitRespectsContextCancel(t *testing.T) {
	client := &SnapshotClient{
		RequestInterval: 10 * time.Second,
		lastFetch:       time.Now(),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	start := time.Now()
	err := client.WaitRateLimit(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded, got %v", err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("WaitRateLimit did not abort promptly on context cancellation")
	}
}

func TestDecodeResponseBodyRejectsUnsupportedEncoding(t *testing.T) {
	if _, err := DecodeResponseBody(bytes.NewReader([]byte("raw")), "zstd"); err == nil {
		t.Fatal("expected error for unsupported encoding")
	}
}
