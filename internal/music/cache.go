package music

import (
	"sync"
	"time"
)

type cacheEntry struct {
	value     any
	expiresAt time.Time
}

type ttlCache struct {
	mu      sync.RWMutex
	entries map[string]cacheEntry
	now     func() time.Time
}

func newTTLCache() *ttlCache {
	return &ttlCache{entries: map[string]cacheEntry{}, now: time.Now}
}

func (c *ttlCache) get(key string) (any, bool) {
	c.mu.RLock()
	entry, ok := c.entries[key]
	c.mu.RUnlock()
	if !ok || (!entry.expiresAt.IsZero() && !c.now().Before(entry.expiresAt)) {
		return nil, false
	}
	return entry.value, true
}

func (c *ttlCache) set(key string, value any, ttl time.Duration) {
	c.mu.Lock()
	c.entries[key] = cacheEntry{value: value, expiresAt: c.now().Add(ttl)}
	c.mu.Unlock()
}

func (c *ttlCache) forever(key string, value any) {
	c.mu.Lock()
	c.entries[key] = cacheEntry{value: value}
	c.mu.Unlock()
}

func cached[T any](c *ttlCache, key string, ttl time.Duration, fetch func() (T, error)) (T, error) {
	if value, ok := c.get(key); ok {
		if typed, ok := value.(T); ok {
			return typed, nil
		}
	}
	value, err := fetch()
	if err == nil {
		c.set(key, value, ttl)
	}
	return value, err
}
