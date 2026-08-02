package dotgan

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"sync"
	"time"
)

const verifyCacheTTL = 5 * time.Minute

// verifyCache remembers successful credential verifications so the bcrypt
// comparison runs at most once per TTL per credential. The registry runs as a
// single instance (no HA), so this in-process cache is authoritative: console
// mutations invalidate it directly via Invalidate/Reset.
type verifyCache struct {
	mu      sync.Mutex
	ttl     time.Duration
	entries map[[32]byte]verifyEntry
}

type verifyEntry struct {
	username string
	canPush  bool
	expires  time.Time
}

func newVerifyCache(ttl time.Duration) *verifyCache {
	c := &verifyCache{ttl: ttl, entries: make(map[[32]byte]verifyEntry)}
	registerCache(c)
	return c
}

func cacheKey(username, password string) [32]byte {
	h := sha256.New()
	h.Write([]byte(username))
	h.Write([]byte{0})
	h.Write([]byte(password))
	var key [32]byte
	copy(key[:], h.Sum(nil))
	return key
}

func (c *verifyCache) get(username, password string) (canPush, ok bool) {
	key := cacheKey(username, password)
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || time.Now().After(e.expires) {
		delete(c.entries, key)
		return false, false
	}
	return e.canPush, true
}

func (c *verifyCache) put(username, password string, canPush bool) {
	key := cacheKey(username, password)
	c.mu.Lock()
	defer c.mu.Unlock()
	// Opportunistically drop expired entries to bound growth.
	if len(c.entries) > 1024 {
		now := time.Now()
		for k, e := range c.entries {
			if now.After(e.expires) {
				delete(c.entries, k)
			}
		}
	}
	c.entries[key] = verifyEntry{username: username, canPush: canPush, expires: time.Now().Add(c.ttl)}
}

// invalidate drops all cached verifications for a username.
func (c *verifyCache) invalidate(username string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, e := range c.entries {
		if e.username == username {
			delete(c.entries, k)
		}
	}
}

// caches tracks every live verifyCache (in practice: one). The console calls
// the package-level Invalidate on credential create/delete/rotate.
var (
	cachesMu sync.Mutex
	caches   []*verifyCache
)

func registerCache(c *verifyCache) {
	cachesMu.Lock()
	defer cachesMu.Unlock()
	caches = append(caches, c)
}

// Invalidate evicts cached verifications for username from every controller
// instance in this process. Call after deleting, disabling or rotating a
// credential so the change takes effect immediately.
func Invalidate(username string) {
	cachesMu.Lock()
	defer cachesMu.Unlock()
	for _, c := range caches {
		c.invalidate(username)
	}
}

// SystemCredential returns the in-memory credential the console uses to call
// the registry's /v2/ API over loopback. It is generated once per process,
// never persisted, and never listed in the UI.
var systemCred = struct {
	once     sync.Once
	username string
	password string
}{}

func SystemCredential() (username, password string) {
	systemCred.once.Do(func() {
		var b [32]byte
		if _, err := rand.Read(b[:]); err != nil {
			panic(err) // crypto/rand failure is unrecoverable
		}
		systemCred.username = "__dotgan_console__"
		systemCred.password = base64.RawURLEncoding.EncodeToString(b[:])
	})
	return systemCred.username, systemCred.password
}
