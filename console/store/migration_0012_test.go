package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
)

const removeGuestRegistrationMigration = "0012_remove_guest_registration.sql"

func TestFreshSQLiteAppliesGuestRegistrationRemoval(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fresh.db")
	s, err := Open(context.Background(), SQLite, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	assertRemovalMigrationApplied(t, s)
}

func TestSQLiteMigrationFrom0011PromotesGuestsAndRemovesSetting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "upgrade.db")
	s, err := Open(context.Background(), SQLite, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	testMigrationFrom0011(t, SQLite, path, "sqlite")
}

func TestPostgresGuestRegistrationRemovalMigration(t *testing.T) {
	dsn := os.Getenv("KREMISTRY_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("KREMISTRY_TEST_POSTGRES_URL is not set")
	}
	s, err := Open(context.Background(), Postgres, dsn)
	if err != nil {
		t.Fatal(err)
	}
	assertRemovalMigrationApplied(t, s)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	testMigrationFrom0011(t, Postgres, dsn, "postgres")
}

func TestMySQLGuestRegistrationRemovalMigration(t *testing.T) {
	dsn := freshMySQLURL(t)
	s, err := Open(context.Background(), MySQL, dsn)
	if err != nil {
		t.Fatal(err)
	}
	assertRemovalMigrationApplied(t, s)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	testMigrationFrom0011(t, MySQL, dsn, "mysql")
}

func assertRemovalMigrationApplied(t *testing.T, s *Store) {
	t.Helper()
	var count int
	if err := s.queryRow(context.Background(),
		`SELECT COUNT(*) FROM schema_migration WHERE version IN (?, ?)`,
		"0011_guest_registration.sql", removeGuestRegistrationMigration).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("0011/0012 migration count=%d", count)
	}
	if err := s.queryRow(context.Background(), `SELECT COUNT(*) FROM console_user WHERE role = 'guest'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("fresh database contains %d guest users", count)
	}
}

func testMigrationFrom0011(t *testing.T, dialect Dialect, dsn, suffix string) {
	t.Helper()
	ctx := context.Background()
	db := openRawDB(t, dialect, dsn)
	username := "legacy-guest-" + suffix + "-" + uuid.NewString()
	id := uuid.NewString()
	now := time.Now().UTC()
	binder := &Store{dialect: dialect}
	if _, err := db.ExecContext(ctx, binder.rebind(`DELETE FROM schema_migration WHERE version = ?`), removeGuestRegistrationMigration); err != nil {
		t.Fatal(err)
	}
	insertUser := `INSERT INTO console_user
		(id, username, email, display_name, role, password_hash, must_change_password, password_changed_at, created_at, updated_at)
		VALUES (?, ?, ?, '', 'guest', 'hash', FALSE, ?, ?, ?)`
	insertSetting := `INSERT INTO console_setting ("key", value, created_at, updated_at)
		VALUES ('registration_enabled', 'true', ?, ?)` +
		binder.upsert(`"key"`, `value = excluded.value, updated_at = excluded.updated_at`)
	if _, err := db.ExecContext(ctx, binder.rebind(insertUser), id, username, username+"@example.test", now, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, binder.rebind(insertSetting), now, now); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	s, err := Open(ctx, dialect, dsn)
	if err != nil {
		t.Fatalf("apply 0012 after 0011: %v", err)
	}
	defer s.Close()
	u, err := s.GetUserByUsername(ctx, username)
	if err != nil {
		t.Fatal(err)
	}
	if u.Role != RoleDeveloper {
		t.Fatalf("legacy guest role=%q, want developer", u.Role)
	}
	if _, err := s.GetSetting(ctx, "registration_enabled"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("registration setting still exists: %v", err)
	}
	assertRemovalMigrationApplied(t, s)
	if _, err := s.exec(ctx, `DELETE FROM console_user WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
}
