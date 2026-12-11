package pokechamdb

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/andybalholm/brotli"
	"github.com/fakedplains/pokemon-localdex/internal/crawler"
)

func TestClientReadsCachedListAndDetailSnapshots(t *testing.T) {
	dir := t.TempDir()

	listRaw := `{"entries":[{"rank":1,"pokemonJa":"ピカチュウ","pokemonSlug":"pikachu"}]}`
	writeCacheFile(t, dir, "pokechamdb-ranking-m-9-single.json", listRaw, "2026-12-10T04:00:00Z")

	detailRaw := `{
		"slug":"pikachu",
		"variants":{
			"M-9:single":{
				"moves":[{"name":"１０まんボルト","rank":1,"rate":82.5}],
				"items":[{"name":"でんきだま","rank":1,"rate":95.0}],
				"abilities":[{"name":"せいでんき","rank":1,"rate":60.0}],
				"natures":[{"name":"ようき","rank":1,"rate":55.0}],
				"partners":[{"name":"ピカチュウ","rank":1}],
				"evs":[{"rank":1,"rate":40.0,"hp":4,"atk":252,"def":0,"spa":0,"spd":0,"spe":252}]
			}
		}
	}`
	writeCacheFile(t, dir, "pokechamdb-pokemon-pikachu.json", detailRaw, "2026-12-10T04:00:05Z")

	client := NewClient(dir, false, time.Millisecond)

	snap, err := client.FetchUsageList(context.Background(), "M-9", "single", "")
	if err != nil {
		t.Fatalf("FetchUsageList: %v", err)
	}
	if snap.FetchedAt != "2026-12-10T04:00:00Z" || len(snap.Entries) != 1 || snap.Entries[0].Slug != "pikachu" {
		t.Fatalf("unexpected list snapshot: %+v", snap)
	}

	jaToSlug := map[string]string{"ピカチュウ": "pikachu"}
	detail, err := client.FetchPokemonDetail(context.Background(), "pikachu", "M-9", "single", "", jaToSlug)
	if err != nil {
		t.Fatalf("FetchPokemonDetail: %v", err)
	}
	if len(detail.Moves) != 1 || detail.Moves[0].NameZh != "１０まんボルト" || len(detail.Partners) != 1 || detail.Partners[0].Slug != "pikachu" {
		t.Fatalf("unexpected detail: %+v", detail)
	}
}

func TestClientFetchDecodesBrotliGzipAndPlainAndCaches(t *testing.T) {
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

	client := NewClient(t.TempDir(), true, time.Millisecond)
	client.HTTPClient = srv.Client()

	for _, tc := range []struct {
		key  string
		path string
	}{
		{"br-key", "/br"},
		{"gzip-key", "/gzip"},
		{"plain-key", "/plain"},
	} {
		page, err := client.loadOrFetch(context.Background(), tc.key, srv.URL+tc.path)
		if err != nil {
			t.Fatalf("loadOrFetch(%s): %v", tc.path, err)
		}
		if page.HTML != payload {
			t.Fatalf("loadOrFetch(%s) body = %q, want %q", tc.path, page.HTML, payload)
		}
	}

	if hits.Load() != 3 {
		t.Fatalf("expected 3 HTTP requests, got %d", hits.Load())
	}

	// Second call in the same cycle should reuse the cached snapshot without hitting the server.
	page, err := client.loadOrFetch(context.Background(), "br-key", srv.URL+"/br")
	if err != nil || page.HTML != payload {
		t.Fatalf("cached loadOrFetch failed: page=%+v err=%v", page, err)
	}
	if hits.Load() != 3 {
		t.Fatalf("expected cache hit with 3 total requests, got %d", hits.Load())
	}
}

func TestClientFetchMaps404AndServerErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/missing":
			http.Error(w, "not found", http.StatusNotFound)
		case "/boom":
			http.Error(w, "internal error", http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	client := NewClient(t.TempDir(), true, time.Millisecond)
	client.HTTPClient = srv.Client()

	_, err := client.fetch(context.Background(), srv.URL+"/missing")
	if !errors.Is(err, crawler.ErrPageNotFound) {
		t.Fatalf("expected ErrPageNotFound for 404, got %v", err)
	}

	_, err = client.fetch(context.Background(), srv.URL+"/boom")
	if err == nil || errors.Is(err, crawler.ErrPageNotFound) {
		t.Fatalf("expected non-404 error for 500, got %v", err)
	}
}

func TestClientFetchRespectsContextCancel(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer srv.Close()

	client := NewClient(t.TempDir(), true, time.Millisecond)
	client.HTTPClient = srv.Client()

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		_, err := client.fetch(ctx, srv.URL+"/slow")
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
		t.Fatal("fetch did not abort promptly on context cancellation")
	}
}

func TestClientWaitRateLimitRespectsContextCancel(t *testing.T) {
	client := NewClient(t.TempDir(), true, 10*time.Second)
	client.lastFetch = time.Now()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	start := time.Now()
	err := client.waitRateLimit(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded, got %v", err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("waitRateLimit did not abort promptly on context cancellation")
	}
}

func TestDecodeResponseBodyRejectsUnsupportedEncoding(t *testing.T) {
	if _, err := decodeResponseBody(bytes.NewReader([]byte("raw")), "zstd"); err == nil {
		t.Fatal("expected error for unsupported encoding")
	}
}

func writeCacheFile(t *testing.T, dir, filename, body, fetchedAt string) {
	t.Helper()
	raw, err := json.Marshal(crawler.RawPage{
		URL:       "https://example.invalid/" + filename,
		Title:     filename,
		FetchedAt: fetchedAt,
		HTML:      body,
	})
	if err != nil {
		t.Fatalf("marshal cache page: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, filename), raw, 0o644); err != nil {
		t.Fatalf("write cache file: %v", err)
	}
}
