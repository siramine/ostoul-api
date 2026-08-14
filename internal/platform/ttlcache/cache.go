// Package ttlcache provides a small in-process TTL map for hot-path lookups.
package ttlcache

import (
	"strings"
	"sync"
	"time"
)

// Cache is a coarse TTL cache keyed by string.
type Cache[T any] struct {
	ttl   time.Duration
	mu    sync.RWMutex
	items map[string]entry[T]
}

type entry[T any] struct {
	val T
	exp time.Time
}

// New returns a cache. ttl <= 0 disables caching (always miss).
func New[T any](ttl time.Duration) *Cache[T] {
	return &Cache[T]{ttl: ttl, items: make(map[string]entry[T])}
}

// Get returns a cached value when present and unexpired.
func (c *Cache[T]) Get(key string) (T, bool) {
	var zero T
	if c == nil || c.ttl <= 0 || key == "" {
		return zero, false
	}
	now := time.Now()
	c.mu.RLock()
	e, ok := c.items[key]
	c.mu.RUnlock()
	if !ok || !e.exp.After(now) {
		return zero, false
	}
	return e.val, true
}

// Set stores a value until TTL elapses.
func (c *Cache[T]) Set(key string, val T) {
	if c == nil || c.ttl <= 0 || key == "" {
		return
	}
	c.mu.Lock()
	c.items[key] = entry[T]{val: val, exp: time.Now().Add(c.ttl)}
	c.mu.Unlock()
}

// Delete removes a key.
func (c *Cache[T]) Delete(key string) {
	if c == nil || key == "" {
		return
	}
	c.mu.Lock()
	delete(c.items, key)
	c.mu.Unlock()
}

// DeletePrefix removes all keys with the given prefix.
func (c *Cache[T]) DeletePrefix(prefix string) {
	if c == nil || prefix == "" {
		return
	}
	c.mu.Lock()
	for k := range c.items {
		if strings.HasPrefix(k, prefix) {
			delete(c.items, k)
		}
	}
	c.mu.Unlock()
}

// InvalidateAll clears the cache.
func (c *Cache[T]) InvalidateAll() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.items = make(map[string]entry[T])
	c.mu.Unlock()
}
