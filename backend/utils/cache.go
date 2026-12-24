package utils

import (
	"sort"
	"strings"
	"sync"
	"time"
)

const cacheMaxEntries = 1024

type CacheEntry struct {
	value     interface{}
	expiresAt time.Time
}

type CacheManager struct {
	cache      *sync.Map
	mu         sync.Mutex
	maxEntries int
}

var Cache *CacheManager

func InitCacheManager() {
	Cache = &CacheManager{
		cache:      &sync.Map{},
		maxEntries: cacheMaxEntries,
	}
}

func (c *CacheManager) Set(key string, value interface{}, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	c.cache.Store(key, CacheEntry{
		value:     value,
		expiresAt: now.Add(ttl),
	})
	c.prune(now)
}

// prune removes expired entries and drops the entries closest to expiry when
// the cache is still above its cap. The caller must hold c.mu.
func (c *CacheManager) prune(now time.Time) {
	maxEntries := c.maxEntries
	if maxEntries <= 0 {
		maxEntries = cacheMaxEntries
	}

	type entryRef struct {
		key       string
		expiresAt time.Time
	}
	live := make([]entryRef, 0, maxEntries+1)

	c.cache.Range(func(rawKey, rawValue interface{}) bool {
		key, ok := rawKey.(string)
		if !ok {
			c.cache.Delete(rawKey)
			return true
		}
		entry, ok := rawValue.(CacheEntry)
		if !ok || entry.expiresAt.Before(now) {
			c.cache.Delete(rawKey)
			return true
		}
		live = append(live, entryRef{key: key, expiresAt: entry.expiresAt})
		return true
	})

	if len(live) <= maxEntries {
		return
	}

	sort.Slice(live, func(i, j int) bool {
		return live[i].expiresAt.Before(live[j].expiresAt)
	})
	for i := 0; i < len(live)-maxEntries; i++ {
		c.cache.Delete(live[i].key)
	}
}

func (c *CacheManager) Get(key string) interface{} {
	entry, ok := c.cache.Load(key)
	if !ok {
		return nil
	}

	cacheEntry, ok := entry.(CacheEntry)
	if !ok {
		c.cache.Delete(key)
		return nil
	}
	if cacheEntry.expiresAt.Before(time.Now()) {
		c.cache.Delete(key)
		return nil
	}

	return cacheEntry.value
}

func (c *CacheManager) ClearPrefix(prefix string) {
	c.cache.Range(func(key, _ interface{}) bool {
		keyString, ok := key.(string)
		if ok && strings.HasPrefix(keyString, prefix) {
			c.cache.Delete(key)
		}
		return true
	})
}
