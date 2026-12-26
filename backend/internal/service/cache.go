package service

import (
	"sync"
	"time"
)

type cacheEntry[V any] struct {
	value     V
	expiresAt time.Time
	createdAt time.Time
}

// ttlCache is a lightweight, bounded, concurrency-safe in-memory TTL cache.
// Why: On 1C1G hosts, static dictionaries and usage lookups repeat heavily across
// damage calculations and page navigation, while unbounded caches risk OOM.
type ttlCache[V any] struct {
	mu         sync.RWMutex
	entries    map[string]cacheEntry[V]
	ttl        time.Duration
	maxEntries int
}

func newTTLCache[V any](ttl time.Duration, maxEntries int) *ttlCache[V] {
	if maxEntries <= 0 {
		maxEntries = 128
	}
	return &ttlCache[V]{
		entries:    make(map[string]cacheEntry[V], min(maxEntries, 64)),
		ttl:        ttl,
		maxEntries: maxEntries,
	}
}

func (c *ttlCache[V]) Get(key string) (V, bool) {
	var zero V
	if c == nil {
		return zero, false
	}
	now := time.Now()
	c.mu.RLock()
	entry, ok := c.entries[key]
	c.mu.RUnlock()
	if !ok {
		return zero, false
	}
	if !now.Before(entry.expiresAt) {
		c.mu.Lock()
		if cur, exists := c.entries[key]; exists && !now.Before(cur.expiresAt) {
			delete(c.entries, key)
		}
		c.mu.Unlock()
		return zero, false
	}
	return entry.value, true
}

func (c *ttlCache[V]) Set(key string, value V) {
	if c == nil || c.ttl <= 0 {
		return
	}
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, exists := c.entries[key]; !exists && len(c.entries) >= c.maxEntries {
		// First sweep expired items; if still at capacity, evict the oldest entry.
		for k, e := range c.entries {
			if !now.Before(e.expiresAt) {
				delete(c.entries, k)
			}
		}
		if len(c.entries) >= c.maxEntries {
			var oldestKey string
			var oldestTime time.Time
			first := true
			for k, e := range c.entries {
				if first || e.createdAt.Before(oldestTime) {
					oldestKey = k
					oldestTime = e.createdAt
					first = false
				}
			}
			if !first {
				delete(c.entries, oldestKey)
			}
		}
	}

	c.entries[key] = cacheEntry[V]{
		value:     value,
		expiresAt: now.Add(c.ttl),
		createdAt: now,
	}
}
