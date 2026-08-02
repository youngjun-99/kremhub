package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), SQLite, filepath.Join(t.TempDir(), "console.db"))
	if err != nil {
		t.Fatalf("open sqlite store: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestMigrateIsIdempotent(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	if err := s.migrate(ctx); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
}

func TestRebind(t *testing.T) {
	s := &Store{dialect: Postgres}
	got := s.rebind(`INSERT INTO t (a, b) VALUES (?, ?) ON CONFLICT DO UPDATE SET a = ?`)
	want := `INSERT INTO t (a, b) VALUES ($1, $2) ON CONFLICT DO UPDATE SET a = $3`
	if got != want {
		t.Errorf("rebind postgres:\n got %q\nwant %q", got, want)
	}
	s = &Store{dialect: SQLite}
	if q := s.rebind(`SELECT ?`); q != `SELECT ?` {
		t.Errorf("rebind sqlite changed query: %q", q)
	}
}

func TestCredentialLifecycle(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)

	cred := &RegistryCredential{Username: "github-action", Description: "ci", PasswordHash: "h1", CanPush: true}
	if err := s.CreateCredential(ctx, cred); err != nil {
		t.Fatalf("create: %v", err)
	}
	if cred.ID == "" || cred.Scope != "*" {
		t.Fatalf("defaults not applied: %+v", cred)
	}

	got, err := s.GetCredentialByUsername(ctx, "github-action")
	if err != nil {
		t.Fatalf("get by username: %v", err)
	}
	if !got.CanPush || got.Disabled() || got.PasswordHash != "h1" {
		t.Fatalf("roundtrip mismatch: %+v", got)
	}

	// duplicate username must violate UNIQUE
	if err := s.CreateCredential(ctx, &RegistryCredential{Username: "github-action", PasswordHash: "x"}); err == nil {
		t.Fatal("duplicate username accepted")
	}

	// system credentials are hidden from listings and protected from deletion
	sys := &RegistryCredential{Username: "sys", PasswordHash: "h", IsSystem: true}
	if err := s.CreateCredential(ctx, sys); err != nil {
		t.Fatalf("create system: %v", err)
	}
	list, err := s.ListCredentials(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 1 || list[0].Username != "github-action" {
		t.Fatalf("list should hide system creds: %+v", list)
	}
	if err := s.DeleteCredential(ctx, sys.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("system delete should be refused, got %v", err)
	}

	if err := s.UpdateCredentialPassword(ctx, cred.ID, "h2"); err != nil {
		t.Fatalf("rotate: %v", err)
	}
	if err := s.TouchCredentialLastUsed(ctx, "github-action", time.Now()); err != nil {
		t.Fatalf("touch: %v", err)
	}
	got, _ = s.GetCredential(ctx, cred.ID)
	if got.PasswordHash != "h2" || got.LastUsedAt == nil {
		t.Fatalf("rotate/touch not persisted: %+v", got)
	}

	if err := s.DeleteCredential(ctx, cred.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := s.GetCredential(ctx, cred.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound after delete, got %v", err)
	}
}

func TestUserAndSessionLifecycle(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)

	u := &ConsoleUser{Username: "admin", DisplayName: "Admin", PasswordHash: "h"}
	if err := s.CreateUser(ctx, u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	if n, _ := s.CountUsers(ctx); n != 1 {
		t.Fatalf("count = %d, want 1", n)
	}

	mk := func() *ConsoleSession {
		sess := &ConsoleSession{UserID: u.ID, ExpiresAt: time.Now().Add(time.Hour), UserAgent: "t", IP: "::1"}
		if err := s.CreateSession(ctx, sess); err != nil {
			t.Fatalf("create session: %v", err)
		}
		return sess
	}
	s1, s2, s3 := mk(), mk(), mk()

	if err := s.RevokeSession(ctx, s3.ID); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	got, _ := s.GetSession(ctx, s3.ID)
	if got.Active(time.Now()) {
		t.Fatal("revoked session still active")
	}

	// revoke all except s1 (password change semantics)
	if err := s.RevokeUserSessions(ctx, u.ID, s1.ID); err != nil {
		t.Fatalf("revoke user sessions: %v", err)
	}
	live, err := s.ListSessionsByUser(ctx, u.ID)
	if err != nil {
		t.Fatalf("list sessions: %v", err)
	}
	if len(live) != 1 || live[0].ID != s1.ID {
		t.Fatalf("want only s1 alive, got %+v", live)
	}
	if got, _ := s.GetSession(ctx, s2.ID); got.RevokedAt == nil {
		t.Fatal("s2 should be revoked")
	}

	// deleting the user removes sessions too
	if err := s.DeleteUser(ctx, u.ID); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	if _, err := s.GetSession(ctx, s1.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("sessions should be deleted with user, got %v", err)
	}
}

func TestSettings(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)

	if _, err := s.GetSetting(ctx, "jwt"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	if err := s.SetSetting(ctx, "jwt", "a"); err != nil {
		t.Fatalf("set: %v", err)
	}
	if err := s.SetSetting(ctx, "jwt", "b"); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	v, err := s.GetSetting(ctx, "jwt")
	if err != nil || v != "b" {
		t.Fatalf("get = %q, %v; want b", v, err)
	}
}
