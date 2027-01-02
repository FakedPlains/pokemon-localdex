package api

import (
	"container/list"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultImageProxyRateLimit = 30 // req/s per client IP for upstream misses (burst = 2x)
	// Disk/negative cache hits receive a wider per-IP budget (4x miss rate/burst)
	// so cold CDN PoPs backfilling already-cached images for one user never hit 429,
	// while still bounding single-IP disk bandwidth floods.
	imageProxyHitRateMultiplier  = 4
	defaultBattleDamageRateLimit = 10 // req/s per client IP for single damage calc (burst = 20)
	defaultBattleQuickRateLimit  = 2  // req/s per client IP for quick meta calc (up to 64 evals, burst = 4)
	maxRateLimiterIPs            = 4096
)

type ipTokenBucket struct {
	ip         string
	tokens     float64
	lastRefill time.Time
}

// ipRateLimiter enforces a bounded per-IP token bucket with O(1) LRU eviction,
// avoiding O(N) full-map scans under lock when client IP cardinality spikes.
type ipRateLimiter struct {
	mu         sync.Mutex
	rate       float64
	burst      float64
	maxEntries int
	buckets    map[string]*list.Element
	lru        *list.List // front = most recently seen, back = least recently seen
}

func resolveRateLimitEnv(override int, envKey string, defaultRate int) int {
	if override > 0 {
		return override
	}
	if override < 0 {
		return 0
	}
	if raw := strings.TrimSpace(os.Getenv(envKey)); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			if n <= 0 {
				return 0
			}
			return n
		}
	}
	return defaultRate
}

func resolveImageProxyRateLimit(override int) int {
	return resolveRateLimitEnv(override, "IMAGE_PROXY_RATE_LIMIT", defaultImageProxyRateLimit)
}

func resolveBattleDamageRateLimit(override int) int {
	return resolveRateLimitEnv(override, "BATTLE_DAMAGE_RATE_LIMIT", defaultBattleDamageRateLimit)
}

func resolveBattleQuickRateLimit(override int) int {
	return resolveRateLimitEnv(override, "BATTLE_QUICK_RATE_LIMIT", defaultBattleQuickRateLimit)
}

func newIPRateLimiter(ratePerSec int) *ipRateLimiter {
	return newIPRateLimiterWithCap(ratePerSec, maxRateLimiterIPs)
}

func newIPRateLimiterWithCap(ratePerSec, maxEntries int) *ipRateLimiter {
	if ratePerSec <= 0 {
		return nil
	}
	if maxEntries <= 0 {
		maxEntries = maxRateLimiterIPs
	}
	burst := float64(ratePerSec * 2)
	if burst < 2 {
		burst = 2
	}
	return &ipRateLimiter{
		rate:       float64(ratePerSec),
		burst:      burst,
		maxEntries: maxEntries,
		buckets:    make(map[string]*list.Element, 64),
		lru:        list.New(),
	}
}

func (l *ipRateLimiter) allow(ip string) bool {
	if l == nil {
		return true
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	if elem, ok := l.buckets[ip]; ok {
		b := elem.Value.(*ipTokenBucket)
		l.lru.MoveToFront(elem)
		elapsed := now.Sub(b.lastRefill).Seconds()
		if elapsed > 0 {
			b.tokens += elapsed * l.rate
			if b.tokens > l.burst {
				b.tokens = l.burst
			}
			b.lastRefill = now
		}
		if b.tokens < 1 {
			return false
		}
		b.tokens -= 1
		return true
	}

	if len(l.buckets) >= l.maxEntries {
		if oldest := l.lru.Back(); oldest != nil {
			l.lru.Remove(oldest)
			delete(l.buckets, oldest.Value.(*ipTokenBucket).ip)
		}
	}
	b := &ipTokenBucket{ip: ip, tokens: l.burst - 1, lastRefill: now}
	l.buckets[ip] = l.lru.PushFront(b)
	return true
}
