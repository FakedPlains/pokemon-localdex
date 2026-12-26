package service

import (
	"testing"
	"time"
)

func TestTTLCacheExpirationAndCapacity(t *testing.T) {
	c := newTTLCache[string](40*time.Millisecond, 2)

	c.Set("k1", "v1")
	time.Sleep(5 * time.Millisecond)
	c.Set("k2", "v2")

	if got, ok := c.Get("k1"); !ok || got != "v1" {
		t.Fatalf("Get(k1) = (%q, %v), want (v1, true)", got, ok)
	}

	// Exceeding maxEntries evicts the oldest entry (k1).
	c.Set("k3", "v3")
	if _, ok := c.Get("k1"); ok {
		t.Fatalf("expected oldest entry k1 to be evicted")
	}
	if got, ok := c.Get("k3"); !ok || got != "v3" {
		t.Fatalf("Get(k3) = (%q, %v), want (v3, true)", got, ok)
	}

	// Wait for TTL expiry.
	time.Sleep(50 * time.Millisecond)
	if _, ok := c.Get("k2"); ok {
		t.Fatalf("expected k2 to expire")
	}
	if _, ok := c.Get("k3"); ok {
		t.Fatalf("expected k3 to expire")
	}
}

func TestPaginateSliceGuardsNegativeAndZero(t *testing.T) {
	all := []int{1, 2, 3, 4, 5}
	negLimit := -5
	res := paginateSlice(all, -10, &negLimit)
	if len(res.Items) != 1 || res.Items[0] != 1 || !res.HasMore {
		t.Fatalf("negative limit/offset = %+v, want [1] hasMore=true", res)
	}

	zeroLimit := 0
	resZero := paginateSlice(all, 0, &zeroLimit)
	if len(resZero.Items) != 1 || !resZero.HasMore {
		t.Fatalf("zero limit = %+v, want clamped to 1 item", resZero)
	}
}
