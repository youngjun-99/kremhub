package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// testStore opens an empty, migrated store: SQLite by default, or a fresh
// MySQL database when EnvMySQLAdminURL is set.
func testStore(t *testing.T) *Store {
	t.Helper()
	dialect, dsn := SQLite, filepath.Join(t.TempDir(), "console.db")
	if os.Getenv(EnvMySQLAdminURL) != "" {
		dialect, dsn = MySQL, freshMySQLURL(t)
	}
	s, err := Open(context.Background(), dialect, dsn)
	if err != nil {
		t.Fatalf("open %s store: %v", dialect, err)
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

func TestTagImmutabilityRules(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	rule := &TagImmutabilityRule{RepositoryGlob: "release/*", TagGlob: "v[0-9]*"}
	if err := s.CreateTagImmutabilityRule(ctx, rule); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		repo, tag string
		want      bool
	}{
		{"release/api", "v12", true}, {"release/api", "latest", false}, {"dev/api", "v12", false},
	} {
		got, err := s.IsTagImmutable(ctx, tc.repo, tc.tag)
		if err != nil || got != tc.want {
			t.Fatalf("IsTagImmutable(%q,%q)=%t,%v want %t", tc.repo, tc.tag, got, err, tc.want)
		}
	}
	rule.TagGlob = "stable"
	if err := s.UpdateTagImmutabilityRule(ctx, rule); err != nil {
		t.Fatal(err)
	}
	if immutable, _ := s.IsTagImmutable(ctx, "release/api", "v12"); immutable {
		t.Fatal("updated rule still matched old glob")
	}
	if err := s.DeleteTagImmutabilityRule(ctx, rule.ID); err != nil {
		t.Fatal(err)
	}
	if rules, err := s.ListTagImmutabilityRules(ctx); err != nil || len(rules) != 0 {
		t.Fatalf("rules after delete=%v,%v", rules, err)
	}
	if err := ValidateTagGlob("["); err == nil {
		t.Fatal("invalid glob accepted")
	}
}

func TestRecursiveTagGlob(t *testing.T) {
	for _, tc := range []struct {
		pattern, value string
		want           bool
	}{
		{"org/**/service", "org/service", true},
		{"org/**/service", "org/team/platform/service", true},
		{"org/*/service", "org/team/platform/service", false},
		{"org/*/service", "org/team/service", true},
		{"**", "org/team/service", true},
	} {
		got, err := MatchTagGlob(tc.pattern, tc.value)
		if err != nil || got != tc.want {
			t.Fatalf("MatchTagGlob(%q,%q)=%t,%v want %t", tc.pattern, tc.value, got, err, tc.want)
		}
	}
	if _, err := MatchTagGlob("org/**suffix", "org/x"); err == nil {
		t.Fatal("partial recursive wildcard accepted")
	}
}

func TestOperationalTablesHaveRequiredTimestamps(t *testing.T) {
	s := testStore(t)
	for _, table := range []string{"tag_immutability_rule", "garbage_collection_run", "webhook_endpoint", "webhook_delivery", "artifact_scan", "credential_pull_repository", "tag_retention_rule", "registry_manifest_state", "registry_tag_state", "repository_quota", "repository_quota_blob", "repository_quota_reservation", "trusted_push_ip"} {
		if s.Dialect() == MySQL {
			var notNull int
			if err := s.queryRow(context.Background(), `SELECT COUNT(*) FROM information_schema.columns
				WHERE table_schema = DATABASE() AND table_name = ? AND column_name IN ('created_at', 'updated_at')
				AND is_nullable = 'NO' AND data_type = 'datetime'`, table).Scan(&notNull); err != nil {
				t.Fatal(err)
			}
			if notNull != 2 {
				t.Fatalf("%s has %d NOT NULL DATETIME timestamps, want 2", table, notNull)
			}
			continue
		}
		rows, err := s.query(context.Background(), `PRAGMA table_info(`+table+`)`)
		if err != nil {
			t.Fatal(err)
		}
		columns := map[string]bool{}
		for rows.Next() {
			var cid int
			var name, typ string
			var notNull int
			var defaultValue any
			var primaryKey int
			if err := rows.Scan(&cid, &name, &typ, &notNull, &defaultValue, &primaryKey); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			if (name == "created_at" || name == "updated_at") && notNull == 1 {
				columns[name] = true
			}
		}
		rows.Close()
		if !columns["created_at"] || !columns["updated_at"] {
			t.Fatalf("%s missing NOT NULL timestamps: %v", table, columns)
		}
	}
}

func TestOperationalMigrationConstraints(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	now := time.Now().UTC()
	rule := &TagImmutabilityRule{RepositoryGlob: "prod/**", TagGlob: "v*"}
	if err := s.CreateTagImmutabilityRule(ctx, rule); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateTagImmutabilityRule(ctx, &TagImmutabilityRule{RepositoryGlob: rule.RepositoryGlob, TagGlob: rule.TagGlob}); err == nil {
		t.Fatal("duplicate immutability rule accepted")
	}
	if _, err := s.exec(ctx, `INSERT INTO garbage_collection_run (id,status,dry_run,created_at,updated_at) VALUES (?,?,?,?,?)`, "bad-gc", "unknown", true, now, now); err == nil {
		t.Fatal("invalid GC status accepted")
	}
	if _, err := s.exec(ctx, `INSERT INTO webhook_endpoint (id,name,url,events,signing_secret,enabled,allow_private,timeout_seconds,created_at,updated_at) VALUES (?,?,?,?,?,?,?,?,?,?)`, "bad-hook", "hook", "https://example.test", "push", "x", true, false, 0, now, now); err == nil {
		t.Fatal("invalid webhook timeout accepted")
	}
	if _, err := s.exec(ctx, `INSERT INTO artifact_scan (id,repository,reference,status,critical_count,created_at,updated_at) VALUES (?,?,?,?,?,?,?)`, "bad-scan", "org/app", "v1", "queued", -1, now, now); err == nil {
		t.Fatal("negative scan count accepted")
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

	cred := &RegistryCredential{Username: "github-action", Description: "ci", PasswordHash: "h1", PushScope: PushScopeSelected,
		PushRepositories: []string{"org/team/image", "org/team/image", "another/image"}}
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
	if !got.CanPush || got.PushScope != PushScopeSelected || got.Disabled() || got.PasswordHash != "h1" ||
		!reflect.DeepEqual(got.PushRepositories, []string{"another/image", "org/team/image"}) {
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
	if got.PasswordHash != "h2" || got.LastUsedAt == nil || got.PushScope != PushScopeSelected {
		t.Fatalf("rotate/touch not persisted: %+v", got)
	}

	if err := s.UpdateCredentialPushAccess(ctx, cred.ID, PushScopeAll, nil); err != nil {
		t.Fatalf("update push scope: %v", err)
	}
	got, _ = s.GetCredential(ctx, cred.ID)
	if got.PushScope != PushScopeAll || len(got.PushRepositories) != 0 {
		t.Fatalf("push scope update mismatch: %+v", got)
	}
	if err := s.UpdateCredentialPushAccess(ctx, cred.ID, PushScopeSelected, nil); err == nil {
		t.Fatal("empty selected scope accepted")
	}
	if err := s.UpdateCredentialPushAccess(ctx, cred.ID, PushScopeNone, []string{"repo"}); err == nil {
		t.Fatal("repository list accepted for none scope")
	}

	if err := s.DeleteCredential(ctx, cred.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := s.GetCredential(ctx, cred.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound after delete, got %v", err)
	}
}

func TestDeleteCredentialCascadesPushRepositories(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	cred := &RegistryCredential{Username: "ci", PasswordHash: "h", PushScope: PushScopeSelected,
		PushRepositories: []string{"org/team/image"}}
	if err := s.CreateCredential(ctx, cred); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteCredential(ctx, cred.ID); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := s.queryRow(ctx, `SELECT COUNT(*) FROM credential_push_repository WHERE credential_id = ?`, cred.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("push repository rows after credential delete = %d", count)
	}
}

func TestCredentialPushScopeMigrationPreservesLegacyCanPush(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	statements := []string{
		`CREATE TABLE schema_migration (version TEXT PRIMARY KEY, created_at TIMESTAMP WITH TIME ZONE NOT NULL, updated_at TIMESTAMP WITH TIME ZONE NOT NULL)`,
		`CREATE TABLE registry_credential (
			id TEXT PRIMARY KEY, username TEXT NOT NULL UNIQUE, description TEXT NOT NULL DEFAULT '', password_hash TEXT NOT NULL,
			can_push BOOLEAN NOT NULL DEFAULT FALSE, scope TEXT NOT NULL DEFAULT '*', is_system BOOLEAN NOT NULL DEFAULT FALSE,
			disabled_at TIMESTAMP WITH TIME ZONE, expires_at TIMESTAMP WITH TIME ZONE, last_used_at TIMESTAMP WITH TIME ZONE,
			created_at TIMESTAMP WITH TIME ZONE NOT NULL, updated_at TIMESTAMP WITH TIME ZONE NOT NULL,
			can_pull BOOLEAN NOT NULL DEFAULT TRUE, name TEXT NOT NULL DEFAULT '', credential_type TEXT NOT NULL DEFAULT 'secret',
			pull_scope TEXT NOT NULL DEFAULT 'all')`,
		`CREATE TABLE credential_pull_repository (
			credential_id TEXT NOT NULL, repository TEXT NOT NULL, created_at TIMESTAMP WITH TIME ZONE NOT NULL,
			updated_at TIMESTAMP WITH TIME ZONE NOT NULL, PRIMARY KEY (credential_id, repository))`,
	}
	for _, statement := range statements {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	for _, migration := range []string{"0001_init.sql", "0002_audit_log.sql", "0003_can_pull.sql", "0004_pull_always.sql", "0005_repo_policy.sql", "0007_registry_operations.sql", "0008_roles_robots_audit.sql", "0011_guest_registration.sql", removeGuestRegistrationMigration, finalGuestRemovalMigration} {
		if _, err := db.ExecContext(ctx, `INSERT INTO schema_migration VALUES (?, ?, ?)`, migration, now, now); err != nil {
			t.Fatal(err)
		}
	}
	for _, row := range []struct {
		id, username string
		canPush      bool
	}{{"push", "push", true}, {"pull", "pull", false}} {
		if _, err := db.ExecContext(ctx, `INSERT INTO registry_credential
			(id, username, password_hash, can_push, can_pull, created_at, updated_at) VALUES (?, ?, 'h', ?, TRUE, ?, ?)`,
			row.id, row.username, row.canPush, now, now); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	s, err := Open(ctx, SQLite, path)
	if err != nil {
		t.Fatalf("open migrated store: %v", err)
	}
	defer s.Close()
	push, err := s.GetCredentialByUsername(ctx, "push")
	if err != nil || push.PushScope != PushScopeAll {
		t.Fatalf("legacy can_push=true migrated to %+v, %v", push, err)
	}
	pull, err := s.GetCredentialByUsername(ctx, "pull")
	if err != nil || pull.PushScope != PushScopeNone {
		t.Fatalf("legacy can_push=false migrated to %+v, %v", pull, err)
	}
}

func TestPostgresCredentialPushScope(t *testing.T) {
	dsn := os.Getenv("KREMISTRY_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("KREMISTRY_TEST_POSTGRES_URL is not set")
	}
	ctx := context.Background()
	s, err := Open(ctx, Postgres, dsn)
	if err != nil {
		t.Fatalf("open postgres store: %v", err)
	}
	defer s.Close()
	cred := &RegistryCredential{
		Username:         fmt.Sprintf("postgres-ci-%d", time.Now().UnixNano()),
		PasswordHash:     "h",
		PushScope:        PushScopeSelected,
		PushRepositories: []string{"org/team/image"},
	}
	if err := s.CreateCredential(ctx, cred); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.DeleteCredential(context.Background(), cred.ID) })
	got, err := s.GetCredentialByUsername(ctx, cred.Username)
	if err != nil || got.PushScope != PushScopeSelected || !reflect.DeepEqual(got.PushRepositories, []string{"org/team/image"}) {
		t.Fatalf("postgres roundtrip = %+v, %v", got, err)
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
	backupAdmin := &ConsoleUser{Username: "backup-admin", DisplayName: "Backup", PasswordHash: "h", Role: RoleAdmin}
	if err := s.CreateUser(ctx, backupAdmin); err != nil {
		t.Fatalf("create backup admin: %v", err)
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

func TestLastAdminCannotBeDemotedOrDeleted(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	admin := &ConsoleUser{Username: "only-admin", PasswordHash: "hash", Role: RoleAdmin}
	if err := s.CreateUser(ctx, admin); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateUserRole(ctx, admin.ID, RoleDeveloper); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("demote last admin=%v", err)
	}
	if err := s.DeleteUser(ctx, admin.ID); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("delete last admin=%v", err)
	}
	second := &ConsoleUser{Username: "second-admin", PasswordHash: "hash", Role: RoleAdmin}
	if err := s.CreateUser(ctx, second); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateUserRole(ctx, admin.ID, RoleDeveloper); err != nil {
		t.Fatalf("demote with replacement=%v", err)
	}
	if n, err := s.CountAdmins(ctx); err != nil || n != 1 {
		t.Fatalf("admins=%d err=%v", n, err)
	}
}

func TestUserIdentityIsNormalizedAndUnique(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	first := &ConsoleUser{
		Username: " Mixed.User ", Email: " USER@Example.Test ",
		PasswordHash: "hash", Role: RoleDeveloper,
	}
	if err := s.CreateUser(ctx, first); err != nil {
		t.Fatal(err)
	}
	if first.Username != "mixed.user" || first.Email != "user@example.test" {
		t.Fatalf("identity was not normalized: username=%q email=%q", first.Username, first.Email)
	}
	if err := s.CreateUser(ctx, &ConsoleUser{
		Username: "other-user", Email: "user@EXAMPLE.test", PasswordHash: "hash", Role: RoleDeveloper,
	}); err == nil {
		t.Fatal("case-insensitive duplicate email was accepted")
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
