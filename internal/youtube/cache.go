package youtube

import (
	"sync"
	"time"
)

// ttlCache is a small in-memory cache with per-entry expiry. Values must be
// treated as immutable by callers (they are shared).
type ttlCache struct {
	mu   sync.Mutex
	max  int
	data map[string]cacheEntry
}

type cacheEntry struct {
	val any
	exp time.Time
}

func newTTLCache(max int) *ttlCache {
	if max <= 0 {
		max = 2000
	}
	return &ttlCache{max: max, data: make(map[string]cacheEntry)}
}

func (c *ttlCache) get(key string) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.data[key]
	if !ok {
		return nil, false
	}
	if time.Now().After(e.exp) {
		delete(c.data, key)
		return nil, false
	}
	return e.val, true
}

func (c *ttlCache) set(key string, val any, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.data) >= c.max {
		now := time.Now()
		for k, e := range c.data {
			if now.After(e.exp) {
				delete(c.data, k)
			}
		}
		// still full: drop the entries closest to expiry (cheap approximation of LRU)
		for len(c.data) >= c.max {
			var oldestK string
			var oldest time.Time
			for k, e := range c.data {
				if oldestK == "" || e.exp.Before(oldest) {
					oldestK, oldest = k, e.exp
				}
			}
			delete(c.data, oldestK)
		}
	}
	c.data[key] = cacheEntry{val: val, exp: time.Now().Add(ttl)}
}

func (c *ttlCache) del(key string) {
	c.mu.Lock()
	delete(c.data, key)
	c.mu.Unlock()
}

// cached is a typed helper: it returns the cached value for key or calls fn
// and caches its result (errors are not cached).
func cached[T any](c *ttlCache, key string, ttl time.Duration, fn func() (T, error)) (T, error) {
	if v, ok := c.get(key); ok {
		if t, ok := v.(T); ok {
			return t, nil
		}
	}
	t, err := fn()
	if err != nil {
		return t, err
	}
	c.set(key, t, ttl)
	return t, nil
}
