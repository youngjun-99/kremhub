package session

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/distribution/distribution/v3/console/store"
)

func testManager(t *testing.T) (*Manager, *store.Store) {
	t.Helper()
	ctx := context.Background()
	s, err := store.Open(ctx, store.SQLite, filepath.Join(t.TempDir(), "console.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { s.Close() })

	m, err := NewManager(ctx, s)
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}
	return m, s
}

func addUser(t *testing.T, s *store.Store, username, password string) *store.ConsoleUser {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	u := &store.ConsoleUser{Username: username, PasswordHash: string(hash)}
	if err := s.CreateUser(context.Background(), u); err != nil {
		t.Fatal(err)
	}
	return u
}

func TestJWTSecretPersists(t *testing.T) {
	ctx := context.Background()
	s, err := store.Open(ctx, store.SQLite, filepath.Join(t.TempDir(), "console.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	m1, err := NewManager(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	m2, err := NewManager(ctx, s) // simulated restart
	if err != nil {
		t.Fatal(err)
	}
	if string(m1.secret) != string(m2.secret) {
		t.Fatal("jwt secret changed across restarts — sessions would drop")
	}
}

func TestLoginVerifyLogout(t *testing.T) {
	ctx := context.Background()
	m, s := testManager(t)
	addUser(t, s, "admin", "hunter22")

	if _, _, err := m.Login(ctx, "admin", "wrong", "ua", "::1"); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("wrong password: %v", err)
	}
	if _, _, err := m.Login(ctx, "ghost", "x", "ua", "::1"); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("unknown user: %v", err)
	}

	p, token, err := m.Login(ctx, "admin", "hunter22", "ua", "::1")
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	got, err := m.Verify(ctx, token)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if got.User.Username != "admin" || got.Session.ID != p.Session.ID {
		t.Fatalf("verify mismatch: %+v", got)
	}

	if _, err := m.Verify(ctx, "garbage.token.here"); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("garbage token: %v", err)
	}

	if err := m.Logout(ctx, p.Session.ID); err != nil {
		t.Fatalf("logout: %v", err)
	}
	if _, err := m.Verify(ctx, token); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("verify after logout: %v", err)
	}
}

func TestExpiredSessionRejected(t *testing.T) {
	ctx := context.Background()
	m, s := testManager(t)
	addUser(t, s, "admin", "hunter22")

	p, token, err := m.Login(ctx, "admin", "hunter22", "ua", "::1")
	if err != nil {
		t.Fatal(err)
	}
	// Force the idle expiry into the past (cache is empty until first Verify).
	if err := s.TouchSession(ctx, p.Session.ID, time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Verify(ctx, token); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("expired session accepted: %v", err)
	}
}

func TestRevokeUserSessionsKeepsCurrent(t *testing.T) {
	ctx := context.Background()
	m, s := testManager(t)
	addUser(t, s, "admin", "hunter22")

	_, t1, _ := m.Login(ctx, "admin", "hunter22", "ua1", "::1")
	p2, t2, _ := m.Login(ctx, "admin", "hunter22", "ua2", "::1")

	// prime the cache for t1 so we prove revocation evicts it
	if _, err := m.Verify(ctx, t1); err != nil {
		t.Fatal(err)
	}

	if err := m.RevokeUserSessions(ctx, p2.User.ID, p2.Session.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Verify(ctx, t1); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("revoked session (cached) accepted: %v", err)
	}
	if _, err := m.Verify(ctx, t2); err != nil {
		t.Fatalf("kept session rejected: %v", err)
	}
}
