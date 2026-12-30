package imageproxy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type countingReader struct {
	r    io.Reader
	read atomic.Int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.read.Add(int64(n))
	return n, err
}

func TestConcurrencyLimitAndDiskPruning(t *testing.T) {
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
	p := New(Config{
		CacheDir:       cacheDir,
		Client:         mockClient,
		MaxConcurrency: 2,
		MaxCacheBytes:  int64(len(samplePNG) * 2),
	})

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			target := fmt.Sprintf("https://s1.52poke.com/wiki/img_%d.png", idx)
			if _, err := p.Resolve(context.Background(), target); err != nil {
				t.Errorf("Resolve img_%d => %v", idx, err)
			}
		}(i)
	}
	wg.Wait()
	if got := maxObserved.Load(); got > 2 {
		t.Fatalf("max concurrent upstream fetches = %d, want <= 2", got)
	}

	p.PruneDiskCache()
	var binCount int
	var totalBytes int64
	entries, _ := os.ReadDir(cacheDir)
	for _, sub := range entries {
		if !sub.IsDir() {
			continue
		}
		files, _ := os.ReadDir(filepath.Join(cacheDir, sub.Name()))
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

func TestSemaphoreCancelDoesNotPoisonWaiters(t *testing.T) {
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

	p := New(Config{
		CacheDir:       t.TempDir(),
		Client:         mockClient,
		MaxConcurrency: 1,
	})

	blockerDone := make(chan struct{})
	go func() {
		defer close(blockerDone)
		_, _ = p.Resolve(context.Background(), "https://s1.52poke.com/wiki/blocker.png")
	}()
	<-blockerStarted

	const sharedURL = "https://s1.52poke.com/wiki/shared.png"
	ctxA, cancelA := context.WithCancel(context.Background())
	var errA error
	doneA := make(chan struct{})
	go func() {
		defer close(doneA)
		_, errA = p.Resolve(ctxA, sharedURL)
	}()

	key, _ := cacheKey(sharedURL)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		p.mu.Lock()
		_, ok := p.inflight[key]
		p.mu.Unlock()
		if ok {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	var resB *Result
	var errB error
	doneB := make(chan struct{})
	go func() {
		defer close(doneB)
		resB, errB = p.Resolve(context.Background(), sharedURL)
	}()

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		p.mu.Lock()
		f := p.inflight[key]
		w := 0
		if f != nil {
			w = f.waiters
		}
		p.mu.Unlock()
		if w >= 2 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	cancelA()
	<-doneA
	if !errors.Is(errA, ErrTimeout) {
		t.Fatalf("cancelled caller A err = %v, want ErrTimeout", errA)
	}

	close(releaseBlocker)
	<-blockerDone
	<-doneB
	if errB != nil || resB == nil {
		t.Fatalf("waiter B err=%v res=%v, want success", errB, resB)
	}
	if got := sharedHits.Load(); got != 1 {
		t.Fatalf("shared upstream hits = %d, want 1", got)
	}
}

func TestDiskCacheLRUEvictionAndStaleTmpCleanup(t *testing.T) {
	mockClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"image/png"}},
				Body:       io.NopCloser(bytes.NewReader(samplePNG)),
			}, nil
		}),
	}
	p := New(Config{
		CacheDir:      t.TempDir(),
		Client:        mockClient,
		MaxCacheBytes: int64(len(samplePNG) * 2),
	})
	p.touchInterval = 10 * time.Millisecond
	p.recentProtectAge = 0

	urls := []string{
		"https://s1.52poke.com/wiki/hot_a.png",
		"https://s1.52poke.com/wiki/cold_b.png",
		"https://s1.52poke.com/wiki/fresh_c.png",
	}
	for _, raw := range urls {
		if _, err := p.Resolve(context.Background(), raw); err != nil {
			t.Fatalf("Resolve %s => %v", raw, err)
		}
	}

	keyA, _ := cacheKey(urls[0])
	keyB, _ := cacheKey(urls[1])
	pathA, _ := p.cachePaths(keyA)
	pathB, _ := p.cachePaths(keyB)
	tOldest := time.Now().Add(-3 * time.Hour)
	tOlder := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(pathA, tOldest, tOldest); err != nil {
		t.Fatalf("chtimes A: %v", err)
	}
	if err := os.Chtimes(pathB, tOlder, tOlder); err != nil {
		t.Fatalf("chtimes B: %v", err)
	}

	staleTmp := filepath.Join(filepath.Dir(pathA), ".tmp-orphan")
	if err := os.WriteFile(staleTmp, []byte("partial"), 0o644); err != nil {
		t.Fatalf("write stale tmp: %v", err)
	}
	staleTime := time.Now().Add(-10 * time.Minute)
	_ = os.Chtimes(staleTmp, staleTime, staleTime)

	orphanCT := filepath.Join(filepath.Dir(pathA), "orphan.ct")
	if err := os.WriteFile(orphanCT, []byte("image/png"), 0o644); err != nil {
		t.Fatalf("write orphan ct: %v", err)
	}
	_ = os.Chtimes(orphanCT, staleTime, staleTime)

	// Access hot_a to trigger asynchronous pseudo-LRU mtime touch.
	if _, err := p.Resolve(context.Background(), urls[0]); err != nil {
		t.Fatalf("hot_a hit => %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		info, err := os.Stat(pathA)
		if err == nil && info.ModTime().After(tOlder) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	p.PruneDiskCache()

	if _, err := os.Stat(pathA); err != nil {
		t.Fatalf("expected hot image hot_a to survive LRU prune, err=%v", err)
	}
	if _, err := os.Stat(pathB); !os.IsNotExist(err) {
		t.Fatalf("expected cold image cold_b to be evicted, err=%v", err)
	}
	if _, err := os.Stat(staleTmp); !os.IsNotExist(err) {
		t.Fatalf("expected stale .tmp-orphan to be removed, err=%v", err)
	}
	if _, err := os.Stat(orphanCT); !os.IsNotExist(err) {
		t.Fatalf("expected orphan .ct without .bin to be removed, err=%v", err)
	}
}

func TestContentLengthAndStreamingGuards(t *testing.T) {
	var clBody *countingReader
	var htmlBody *countingReader

	mockClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Path {
			case "/wiki/huge-cl.png":
				clBody = &countingReader{r: bytes.NewReader(make([]byte, 1024))}
				return &http.Response{
					StatusCode:    http.StatusOK,
					ContentLength: MaxImageBytes + 1,
					Header:        http.Header{"Content-Type": []string{"image/png"}},
					Body:          io.NopCloser(clBody),
				}, nil
			case "/wiki/huge-chunked.png":
				payload := make([]byte, MaxImageBytes+64)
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

	p := New(Config{
		CacheDir: t.TempDir(),
		Client:   mockClient,
	})

	if _, err := p.Resolve(context.Background(), "https://s1.52poke.com/wiki/huge-cl.png"); !errors.Is(err, ErrUpstream) {
		t.Fatalf("huge Content-Length err = %v, want ErrUpstream", err)
	}
	if clBody.read.Load() != 0 {
		t.Fatalf("bytes read on oversized Content-Length = %d, want 0", clBody.read.Load())
	}

	if _, err := p.Resolve(context.Background(), "https://s1.52poke.com/wiki/huge-chunked.png"); !errors.Is(err, ErrUpstream) {
		t.Fatalf("huge chunked err = %v, want ErrUpstream", err)
	}
	keyChunked, _ := cacheKey("https://s1.52poke.com/wiki/huge-chunked.png")
	dataPath, _ := p.cachePaths(keyChunked)
	if _, err := os.Stat(dataPath); !os.IsNotExist(err) {
		t.Fatalf("oversized streamed file should not be committed to disk")
	}

	if _, err := p.Resolve(context.Background(), "https://s1.52poke.com/wiki/big-html.png"); !errors.Is(err, ErrUpstream) {
		t.Fatalf("big HTML err = %v, want ErrUpstream", err)
	}
	if htmlBody.read.Load() > 512 {
		t.Fatalf("non-image HTML read %d bytes, want <= 512", htmlBody.read.Load())
	}
}
