// Package cache is a tiny generic in-memory TTL store.
//
// Why generics? With Go 1.18+ we can keep one `Cache[V]` for both
// *github.Repo and []github.Commit without duplicating the code.
// Without generics we'd either (a) store `any` and lose type-safety,
// or (b) write the same struct three times.
//
// Why not redis? At 60 req/hr (anonymous) we just need a 5-minute
// breather between identical lookups. A Redis dependency adds an extra
// container, a network hop, and a config knob — overkill for a demo.
// If this scaled to many users, swap this package out for a Redis
// client behind the same `Get`/`Set` API.
package cache

import (
	"sync"
	"time"
)

// entry holds a value alongside its absolute expiry time. Storing the
// expiry up-front (rather than insertion time + duration) means Get
// only does ONE time.Now() — fewer syscalls under hot paths.
type entry[V any] struct {
	val       V
	expiresAt time.Time
}

// Cache is a goroutine-safe TTL map keyed by string. RWMutex (rather
// than plain Mutex) lets parallel Get calls run concurrently — the
// common case is many readers, few writers.
type Cache[V any] struct {
	mu  sync.RWMutex
	ttl time.Duration
	m   map[string]entry[V]
}

// New returns a cache with the given TTL. ttl ≤ 0 disables caching
// (every Get returns miss) — useful for tests.
func New[V any](ttl time.Duration) *Cache[V] {
	return &Cache[V]{
		ttl: ttl,
		m:   make(map[string]entry[V]),
	}
}

// Get returns (value, true) on a fresh hit, (zero, false) otherwise.
// Expired entries are NOT removed here — that would require upgrading
// the read lock to a write lock and is rarely worth the contention.
// A janitor goroutine could sweep them; for this app the dataset is
// small enough that we don't bother.
func (c *Cache[V]) Get(key string) (V, bool) {
	c.mu.RLock()
	e, ok := c.m[key]
	c.mu.RUnlock()
	var zero V
	if !ok {
		return zero, false
	}
	if time.Now().After(e.expiresAt) {
		return zero, false
	}
	return e.val, true
}

// Set stores a value with the cache's configured TTL.
func (c *Cache[V]) Set(key string, v V) {
	if c.ttl <= 0 {
		return
	}
	c.mu.Lock()
	c.m[key] = entry[V]{val: v, expiresAt: time.Now().Add(c.ttl)}
	c.mu.Unlock()
}
