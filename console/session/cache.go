package session

import (
	"sync"
	"time"
)

// principalCache is the local stand-in for a shared session store (Valkey in
// nginx-proxy-guard). Single instance → in-process cache is authoritative for
// revocations made through this process.
type principalCache struct {
	mu      sync.Mutex
	ttl     time.Duration
	entries map[string]cacheEntry // session id → entry
}

type cacheEntry struct {
	p       *Principal
	fetched time.Time
}

func newPrincipalCache(ttl time.Duration) *principalCache {
	return &principalCache{ttl: ttl, entries: make(map[string]cacheEntry)}
}

// get returns the cached principal and whether it was freshly fetched.
func (c *principalCache) get(sessionID string) (*Principal, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[sessionID]
	if !ok {
		return nil, false
	}
	if time.Since(e.fetched) > c.ttl {
		delete(c.entries, sessionID)
		return nil, false
	}
	return e.p, false
}

func (c *principalCache) put(p *Principal) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) > 1024 { // bound growth; sessions are few in practice
		now := time.Now()
		for k, e := range c.entries {
			if now.Sub(e.fetched) > c.ttl {
				delete(c.entries, k)
			}
		}
	}
	c.entries[p.Session.ID] = cacheEntry{p: p, fetched: time.Now()}
}

func (c *principalCache) evict(sessionID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, sessionID)
}

func (c *principalCache) evictUser(userID, exceptID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, e := range c.entries {
		if e.p.User.ID == userID && k != exceptID {
			delete(c.entries, k)
		}
	}
}
