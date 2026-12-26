package crawler

import (
	"bytes"
	"compress/gzip"
	"context"
	"sync"
	"testing"
	"time"
)

func TestSnapshotClientSecurityAndRateLimit(t *testing.T) {
	// 1. validateHTTPURL blocks argument injection and non-HTTP schemes.
	for _, bad := range []string{"", "-o /tmp/pwn", "--help", "file:///etc/passwd", "ftp://example.com/a"} {
		if err := validateHTTPURL(bad); err == nil {
			t.Fatalf("validateHTTPURL(%q) = nil, want error", bad)
		}
	}
	if err := validateHTTPURL("https://wiki.52poke.com/wiki/Pikachu"); err != nil {
		t.Fatalf("validateHTTPURL valid failed: %v", err)
	}

	// 2. validateCacheKey blocks path traversal.
	for _, bad := range []string{"", "../secret", "a/b", `a\b`} {
		if err := validateCacheKey(bad); err == nil {
			t.Fatalf("validateCacheKey(%q) = nil, want error", bad)
		}
	}
	if err := validateCacheKey("pokemon_25"); err != nil {
		t.Fatalf("validateCacheKey valid failed: %v", err)
	}

	// 3. DecodeResponseBody decompresses valid gzip safely.
	var gzBuf bytes.Buffer
	gw := gzip.NewWriter(&gzBuf)
	_, _ = gw.Write([]byte("hello localdex"))
	_ = gw.Close()
	out, err := DecodeResponseBody(&gzBuf, "gzip")
	if err != nil || string(out) != "hello localdex" {
		t.Fatalf("DecodeResponseBody(gzip) = (%q, %v)", string(out), err)
	}

	// 4. Concurrent WaitRateLimit serializes callers at RequestInterval spacing.
	client := &SnapshotClient{RequestInterval: 35 * time.Millisecond}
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
	elapsed := time.Since(start)
	// 3 calls spaced by 35ms require at least ~60ms total elapsed time (0ms, 35ms, 70ms).
	if elapsed < 55*time.Millisecond {
		t.Fatalf("WaitRateLimit did not serialize concurrent callers: elapsed=%v", elapsed)
	}
}
