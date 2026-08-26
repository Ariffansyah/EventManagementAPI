package cache

import (
	"sync"
	"time"
)

type entry struct {
	data      []byte
	expiresAt time.Time
}

type Cache struct {
	mu      sync.RWMutex
	entries map[string]entry
	ttl     time.Duration
	version uint64
}

func New(ttl time.Duration) *Cache {
	c := &Cache{entries: make(map[string]entry), ttl: ttl}

	go func() {
		for range time.Tick(ttl) {
			c.mu.Lock()
			now := time.Now()
			for k, e := range c.entries {
				if now.After(e.expiresAt) {
					delete(c.entries, k)
				}
			}
			c.mu.Unlock()
		}
	}()

	return c
}

func (c *Cache) Get(key string) ([]byte, bool) {
	c.mu.RLock()
	e, ok := c.entries[key]
	c.mu.RUnlock()
	if !ok || time.Now().After(e.expiresAt) {
		return nil, false
	}
	return e.data, true
}

// Version returns the current invalidation generation. Read it before loading
// the data that will be cached, then pass it back to Set.
func (c *Cache) Version() uint64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.version
}

// Set stores data under key, unless the cache was cleared since version was
// read. A write that commits while a reader is still assembling its response
// would otherwise be undone by that reader caching its pre-write snapshot.
func (c *Cache) Set(key string, data []byte, version uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if version != c.version {
		return
	}
	c.entries[key] = entry{data: data, expiresAt: time.Now().Add(c.ttl)}
}

func (c *Cache) Clear() {
	c.mu.Lock()
	c.entries = make(map[string]entry)
	c.version++
	c.mu.Unlock()
}
