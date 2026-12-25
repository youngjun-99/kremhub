// Package session implements console login sessions the nginx-proxy-guard way:
// a signed JWT carries only a session id, while a revocable console_session
// row in the database is the source of truth. There is no HA, so a small
// in-process cache stands in for Valkey/Redis.
package session

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/distribution/distribution/v3/console/store"
	"github.com/distribution/distribution/v3/internal/legacyenv"
)

const (
	// EnvJWTSecret overrides the signing secret. When unset, a secret is
	// generated on first boot and persisted in console_setting so sessions
	// survive restarts.
	EnvJWTSecret = "KREMISTRY_JWT_SECRET"

	settingJWTSecret = "jwt_secret"

	// DefaultIdleTTL is the sliding-expiry default: a session untouched for
	// this long expires. Every verified request slides it forward, so active
	// use keeps the session alive (up to AbsoluteTTL). Adjustable at runtime
	// via the console settings page (persisted in console_setting).
	DefaultIdleTTL = 30 * time.Minute
	// MinIdleMinutes / MaxIdleMinutes bound the configurable range.
	MinIdleMinutes = 5
	MaxIdleMinutes = 7 * 24 * 60 // one week
	// AbsoluteTTL caps a session's total lifetime regardless of activity and
	// bounds the JWT/cookie lifetime.
	AbsoluteTTL = 30 * 24 * time.Hour

	settingIdleMinutes = "session_idle_minutes"

	// cacheTTL bounds how stale a cached session view may be. Revocations from
	// this process evict immediately; cacheTTL only matters for out-of-band
	// database edits.
	cacheTTL = 60 * time.Second
	// touchInterval limits how often the sliding expiry is written back.
	touchInterval = time.Minute
)

// ErrUnauthorized is returned for missing/invalid/expired/revoked sessions.
var ErrUnauthorized = errors.New("session: unauthorized")

// Principal is the authenticated console user attached to a request.
type Principal struct {
	User    *store.ConsoleUser
	Session *store.ConsoleSession
}

// Manager issues, verifies and revokes console sessions.
type Manager struct {
	store     *store.Store
	secret    []byte
	cache     *principalCache
	idleNanos atomic.Int64 // configurable sliding-expiry window
}

// NewManager builds a Manager, resolving the JWT secret from the environment
// or console_setting (generating one on first boot) and loading the
// configured idle TTL.
func NewManager(ctx context.Context, s *store.Store) (*Manager, error) {
	secret, err := resolveSecret(ctx, s)
	if err != nil {
		return nil, err
	}
	m := &Manager{store: s, secret: secret, cache: newPrincipalCache(cacheTTL)}

	idle := DefaultIdleTTL
	if v, err := s.GetSetting(ctx, settingIdleMinutes); err == nil {
		if minutes, err := strconv.Atoi(v); err == nil &&
			minutes >= MinIdleMinutes && minutes <= MaxIdleMinutes {
			idle = time.Duration(minutes) * time.Minute
		}
	}
	m.idleNanos.Store(int64(idle))
	return m, nil
}

// IdleTTL returns the current sliding-expiry window.
func (m *Manager) IdleTTL() time.Duration {
	return time.Duration(m.idleNanos.Load())
}

// SetIdleTTL validates, persists and applies a new sliding-expiry window.
// Takes effect immediately for new logins and for every session touch.
func (m *Manager) SetIdleTTL(ctx context.Context, minutes int) error {
	if minutes < MinIdleMinutes || minutes > MaxIdleMinutes {
		return fmt.Errorf("session: idle minutes must be between %d and %d", MinIdleMinutes, MaxIdleMinutes)
	}
	if err := m.store.SetSetting(ctx, settingIdleMinutes, strconv.Itoa(minutes)); err != nil {
		return err
	}
	m.idleNanos.Store(int64(time.Duration(minutes) * time.Minute))
	return nil
}

func resolveSecret(ctx context.Context, s *store.Store) ([]byte, error) {
	if v := legacyenv.Getenv(EnvJWTSecret); v != "" {
		return []byte(v), nil
	}
	v, err := s.GetSetting(ctx, settingJWTSecret)
	if err == nil {
		return []byte(v), nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return nil, fmt.Errorf("session: load jwt secret: %w", err)
	}
	var b [48]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nil, err
	}
	generated := base64.RawURLEncoding.EncodeToString(b[:])
	if err := s.SetSetting(ctx, settingJWTSecret, generated); err != nil {
		return nil, fmt.Errorf("session: persist jwt secret: %w", err)
	}
	return []byte(generated), nil
}

// Login verifies a console user's password and opens a new session, returning
// the signed token to be set as a cookie.
func (m *Manager) Login(ctx context.Context, username, password, userAgent, ip string) (*Principal, string, error) {
	user, err := m.store.GetUserByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			// Equalize timing between unknown and known users.
			_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
			return nil, "", ErrUnauthorized
		}
		return nil, "", err
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return nil, "", ErrUnauthorized
	}

	return m.Open(ctx, user, userAgent, ip)
}

// Open starts a session for a user who has already proved who they are, by
// password or through the single sign-on provider.
func (m *Manager) Open(ctx context.Context, user *store.ConsoleUser, userAgent, ip string) (*Principal, string, error) {
	sess := &store.ConsoleSession{
		UserID:    user.ID,
		ExpiresAt: time.Now().UTC().Add(m.IdleTTL()),
		UserAgent: userAgent,
		IP:        ip,
	}
	if err := m.store.CreateSession(ctx, sess); err != nil {
		return nil, "", err
	}

	token, err := m.sign(sess)
	if err != nil {
		return nil, "", err
	}
	return &Principal{User: user, Session: sess}, token, nil
}

func (m *Manager) sign(sess *store.ConsoleSession) (string, error) {
	now := time.Now().UTC()
	claims := jwt.RegisteredClaims{
		Subject:   sess.UserID,
		ID:        sess.ID,
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(sess.CreatedAt.Add(AbsoluteTTL)),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
}

// Verify authenticates a token: signature → session row (cached) → liveness.
// It also slides the idle expiry forward, at most once per touchInterval.
func (m *Manager) Verify(ctx context.Context, token string) (*Principal, error) {
	claims := &jwt.RegisteredClaims{}
	_, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) { return m.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil || claims.ID == "" {
		return nil, ErrUnauthorized
	}

	p, fresh := m.cache.get(claims.ID)
	if p == nil {
		sess, err := m.store.GetSession(ctx, claims.ID)
		if err != nil {
			return nil, ErrUnauthorized
		}
		user, err := m.store.GetUser(ctx, sess.UserID)
		if err != nil {
			return nil, ErrUnauthorized
		}
		p = &Principal{User: user, Session: sess}
		m.cache.put(p)
		fresh = true
	}

	now := time.Now().UTC()
	if !p.Session.Active(now) || now.After(p.Session.CreatedAt.Add(AbsoluteTTL)) {
		m.cache.evict(claims.ID)
		return nil, ErrUnauthorized
	}

	if now.Sub(p.Session.LastSeenAt) > touchInterval {
		expires := now.Add(m.IdleTTL())
		if cap := p.Session.CreatedAt.Add(AbsoluteTTL); expires.After(cap) {
			expires = cap
		}
		p.Session.LastSeenAt = now
		p.Session.ExpiresAt = expires
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = m.store.TouchSession(ctx, p.Session.ID, expires)
		}()
	}
	_ = fresh
	return p, nil
}

// DeriveKey returns a signing key for another purpose, bound to the session
// secret but useless for signing sessions.
func (m *Manager) DeriveKey(purpose string) []byte {
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte(purpose))
	return mac.Sum(nil)
}

// Logout revokes the session and evicts it from the cache.
func (m *Manager) Logout(ctx context.Context, sessionID string) error {
	m.cache.evict(sessionID)
	if err := m.store.RevokeSession(ctx, sessionID); err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	return nil
}

// Revoke revokes any session by id (own-session management UI).
func (m *Manager) Revoke(ctx context.Context, sessionID string) error {
	m.cache.evict(sessionID)
	return m.store.RevokeSession(ctx, sessionID)
}

// RevokeUserSessions revokes all sessions of a user except exceptID and
// clears the cache. Used on password change and user deletion.
func (m *Manager) RevokeUserSessions(ctx context.Context, userID, exceptID string) error {
	m.cache.evictUser(userID, exceptID)
	return m.store.RevokeUserSessions(ctx, userID, exceptID)
}

// InvalidateUser drops the user's cached principals without revoking
// sessions — used after profile edits (e.g. username change) so the next
// request sees fresh data immediately.
func (m *Manager) InvalidateUser(userID string) {
	m.cache.evictUser(userID, "")
}

var dummyHash = func() []byte {
	h, err := bcrypt.GenerateFromPassword([]byte("kremistry-dummy-password"), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}
	return h
}()
