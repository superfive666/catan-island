package admin

import (
	"sync"
	"time"
)

// cacheMaxEntries bounds the report cache; the oldest entry is evicted first.
const cacheMaxEntries = 64

// Cache holds computed results for a TTL and runs concurrent misses for the same key once (single flight). Errors
// are never cached.
type Cache struct {
	now func() time.Time

	mu      sync.Mutex
	entries map[string]cacheEntry
	flights map[string]*flight
}

type cacheEntry struct {
	value any
	at    time.Time
	ttl   time.Duration
}

type flight struct {
	done  chan struct{}
	value any
	at    time.Time
	err   error
}

// NewCache returns an empty cache; now nil means the wall clock.
func NewCache(now func() time.Time) *Cache {
	if now == nil {
		now = time.Now
	}
	return &Cache{now: now, entries: map[string]cacheEntry{}, flights: map[string]*flight{}}
}

// Get returns the cached value for key if younger than ttl, else computes it with fn (once for concurrent callers).
// age is how old the returned value is.
func (c *Cache) Get(key string, ttl time.Duration, fn func() (any, error)) (any, time.Duration, error) {
	c.mu.Lock()
	now := c.now()
	if e, ok := c.entries[key]; ok && now.Sub(e.at) < ttl {
		c.mu.Unlock()
		return e.value, now.Sub(e.at), nil
	}
	if f, ok := c.flights[key]; ok {
		c.mu.Unlock()
		<-f.done
		return f.value, max(0, c.now().Sub(f.at)), f.err
	}
	f := &flight{done: make(chan struct{})}
	c.flights[key] = f
	c.mu.Unlock()

	f.value, f.err = fn()
	f.at = c.now()

	c.mu.Lock()
	delete(c.flights, key)
	if f.err == nil {
		c.store(key, cacheEntry{value: f.value, at: f.at, ttl: ttl})
	}
	c.mu.Unlock()
	close(f.done)
	return f.value, 0, f.err
}

func (c *Cache) store(key string, e cacheEntry) {
	if _, ok := c.entries[key]; !ok && len(c.entries) >= cacheMaxEntries {
		var oldest string
		var oldestAt time.Time
		for k, v := range c.entries {
			if c.now().Sub(v.at) >= v.ttl { // expired: evict it first
				oldest = k
				break
			}
			if oldest == "" || v.at.Before(oldestAt) {
				oldest, oldestAt = k, v.at
			}
		}
		delete(c.entries, oldest)
	}
	c.entries[key] = e
}

// Clear drops every entry (after a moderation write, so lists show the change at once).
func (c *Cache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.entries)
}
