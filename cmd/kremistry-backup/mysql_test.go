package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/distribution/distribution/v3/console/session"
	"github.com/distribution/distribution/v3/console/store"
)

// freshMySQLDatabase creates an empty database on the server that
// KREMISTRY_TEST_MYSQL_ADMIN_URL names, drops it when the test ends, and
// returns its URL and an admin connection to it.
func freshMySQLDatabase(t *testing.T) (string, *sql.DB) {
	t.Helper()
	admin := os.Getenv("KREMISTRY_TEST_MYSQL_ADMIN_URL")
	if admin == "" {
		t.Skip("KREMISTRY_TEST_MYSQL_ADMIN_URL is not set")
	}
	suffix := make([]byte, 6)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatal(err)
	}
	name := "kremistry_backup_test_" + hex.EncodeToString(suffix)
	cfg, err := store.MySQLConfig(admin)
	if err != nil {
		t.Fatal(err)
	}
	cfg.DBName = ""
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		t.Fatal(err)
	}
	server := sql.OpenDB(connector)
	if _, err := server.Exec("CREATE DATABASE " + name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		server.Exec("DROP DATABASE IF EXISTS " + name)
		server.Close()
	})
	u, err := url.Parse(admin)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	db, err := openMySQL(u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return u.String(), db
}

func TestMySQLBackupRestoreRoundTrip(t *testing.T) {
	sourceURL, sourceDB := freshMySQLDatabase(t)
	restoreURL, restoreDB := freshMySQLDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	s, err := store.Open(ctx, store.MySQL, sourceURL)
	if err != nil {
		t.Fatalf("migrate MySQL: %v", err)
	}
	operator := &store.ConsoleUser{Username: "backup-admin", Email: "ops@example.test", DisplayName: "백업 관리자", Role: store.RoleAdmin, PasswordHash: "hash"}
	if err := s.CreateUser(ctx, operator); err != nil {
		t.Fatal(err)
	}
	expires := time.Now().UTC().Add(90 * 24 * time.Hour).Truncate(time.Microsecond)
	credential := &store.RegistryCredential{
		Username: "backup-ci", Description: "line one\nline \"two\" ✓", PasswordHash: "$2a$10$hash",
		PushScope: store.PushScopeSelected, PushRepositories: []string{"release/service"}, ExpiresAt: &expires,
	}
	if err := s.CreateCredential(ctx, credential); err != nil {
		t.Fatal(err)
	}
	robot := &store.RegistryCredential{Username: "robot$deploy", Name: "deploy", CredentialType: "robot", PasswordHash: "h"}
	if err := s.CreateCredential(ctx, robot); err != nil {
		t.Fatal(err)
	}
	rule := &store.TagImmutabilityRule{RepositoryGlob: "release/**", TagGlob: "v*"}
	if err := s.CreateTagImmutabilityRule(ctx, rule); err != nil {
		t.Fatal(err)
	}
	webhook := &store.WebhookEndpoint{Name: "hook", URL: "https://example.test/kremistry", Events: []string{"push", "scan"}, SigningSecret: "secret", Enabled: true, TimeoutSeconds: 17}
	if err := s.CreateWebhookEndpoint(ctx, webhook); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateWebhookDelivery(ctx, &store.WebhookDelivery{EndpointID: webhook.ID, EventType: "push", Payload: `{"repository":"release/service"}`}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting(ctx, store.SettingScanTimeoutSeconds, "321"); err != nil {
		t.Fatal(err)
	}
	if _, err := session.NewManager(ctx, s); err != nil {
		t.Fatal(err)
	}
	jwtSecret, err := s.GetSetting(ctx, "jwt_secret")
	if err != nil {
		t.Fatal(err)
	}
	// A report larger than one insert batch and TEXT's 64 KiB limit.
	sbom := strings.Repeat(`{"name":"pkg","version":"1.0"},`, 200000)
	scan := &store.ArtifactScan{Repository: "release/service", Reference: "v17", Digest: "sha256:scan"}
	if err := s.CreateArtifactScan(ctx, scan); err != nil {
		t.Fatal(err)
	}
	scan.Status, scan.SBOM, scan.HighCount = "succeeded", sbom, 3
	if err := s.UpdateArtifactScan(ctx, scan); err != nil {
		t.Fatal(err)
	}
	pushedAt := time.Now().UTC().Truncate(time.Microsecond)
	if err := s.RecordManifestPush(ctx, "release/service", "v17", "sha256:manifest", pushedAt); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 1200; i++ {
		if err := s.CreateAuditLog(ctx, &store.AuditLog{Source: store.AuditSourceConsole, Actor: "integration", Action: "bulk", Detail: strings.Repeat("d", i%50)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	base := t.TempDir()
	storage := filepath.Join(base, "registry")
	if err := os.MkdirAll(storage, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storage, "blob"), []byte("mysql-roundtrip"), 0o600); err != nil {
		t.Fatal(err)
	}
	backupDir := filepath.Join(base, "backup")
	t.Setenv("KREMISTRY_DATABASE_URL", sourceURL)
	if err := backup([]string{"--offline", "--output", backupDir, "--storage-root", storage}); err != nil {
		t.Fatalf("backup MySQL: %v", err)
	}
	if err := verifyCommand([]string{"--backup", backupDir}); err != nil {
		t.Fatalf("verify MySQL backup: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(backupDir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest backupManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Database != "mysql" {
		t.Fatalf("manifest database=%q", manifest.Database)
	}
	tables, err := scanMySQLDump(filepath.Join(backupDir, mysqlDumpFile), nil, nil)
	if err != nil || len(tables) != 21 {
		t.Fatalf("dump tables=%d,%v want the 21 console schema tables", len(tables), err)
	}
	// restore keeps the replaced storage as <root>.pre-restore-<second>, so
	// back-to-back restores need the previous one cleared.
	clearPreRestore := func(t *testing.T) {
		t.Helper()
		old, _ := filepath.Glob(storage + ".pre-restore-*")
		for _, dir := range old {
			if err := os.RemoveAll(dir); err != nil {
				t.Fatal(err)
			}
		}
	}

	assertRestored := func(t *testing.T, databaseURL string, db *sql.DB) {
		t.Helper()
		restored, err := store.Open(ctx, store.MySQL, databaseURL)
		if err != nil {
			t.Fatal(err)
		}
		defer restored.Close()
		got, err := restored.GetCredential(ctx, credential.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Description != credential.Description || got.PasswordHash != credential.PasswordHash || got.PushScope != store.PushScopeSelected ||
			!reflect.DeepEqual(got.PushRepositories, []string{"release/service"}) || got.ExpiresAt == nil || !got.ExpiresAt.Equal(expires) {
			t.Fatalf("restored credential=%+v", got)
		}
		if secret, err := restored.GetSetting(ctx, "jwt_secret"); err != nil || secret != jwtSecret {
			t.Fatal("restored session signing secret mismatch")
		}
		if v, err := restored.GetSetting(ctx, store.SettingScanTimeoutSeconds); err != nil || v != "321" {
			t.Fatalf("restored setting=%q,%v", v, err)
		}
		u, err := restored.GetUserByUsername(ctx, operator.Username)
		if err != nil || u.DisplayName != operator.DisplayName || u.Email != operator.Email {
			t.Fatalf("restored user=%+v,%v", u, err)
		}
		gotScan, err := restored.GetArtifactScan(ctx, scan.ID)
		if err != nil || gotScan.SBOM != sbom || gotScan.HighCount != 3 {
			t.Fatalf("restored scan mismatch (sbom %d bytes), %v", len(gotScan.SBOM), err)
		}
		states, err := restored.ListRegistryTagStates(ctx, "release/service")
		if err != nil || len(states) != 1 || states[0].PushedAt == nil || !states[0].PushedAt.Equal(pushedAt) {
			t.Fatalf("restored tag state=%+v,%v", states, err)
		}
		logs, err := restored.ListAuditLogs(ctx, store.AuditLogFilter{Actor: "integration", Limit: 1000})
		if err != nil || len(logs) != 1000 {
			t.Fatalf("restored audit logs=%d,%v", len(logs), err)
		}
		var auditRows int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_log`).Scan(&auditRows); err != nil || auditRows != 1200 {
			t.Fatalf("restored audit rows=%d,%v", auditRows, err)
		}
		// Constraints and functional indexes come back with the tables.
		if _, err := db.ExecContext(ctx, `INSERT INTO webhook_delivery (id,endpoint_id,event_type,payload,status,attempts,created_at,updated_at)
			VALUES ('invalid-fk','missing','push','{}','queued',0,NOW(6),NOW(6))`); err == nil {
			t.Fatal("restored foreign key did not reject a missing endpoint")
		}
		if err := restored.CreateCredential(ctx, &store.RegistryCredential{Username: "robot$deploy2", Name: "deploy", CredentialType: "robot", PasswordHash: "h"}); err == nil {
			t.Fatal("restored robot name index did not reject a duplicate")
		}
		blob, err := os.ReadFile(filepath.Join(storage, "blob"))
		if err != nil || string(blob) != "mysql-roundtrip" {
			t.Fatalf("restored blob=%q,%v", blob, err)
		}
	}

	t.Run("in place", func(t *testing.T) {
		mutated, err := store.Open(ctx, store.MySQL, sourceURL)
		if err != nil {
			t.Fatal(err)
		}
		if err := mutated.DeleteCredential(ctx, credential.ID); err != nil {
			t.Fatal(err)
		}
		if err := mutated.SetSetting(ctx, store.SettingScanTimeoutSeconds, "9"); err != nil {
			t.Fatal(err)
		}
		mutated.Close()
		if err := os.WriteFile(filepath.Join(storage, "blob"), []byte("mutated"), 0o600); err != nil {
			t.Fatal(err)
		}
		clearPreRestore(t)
		t.Setenv("KREMISTRY_DATABASE_URL", sourceURL)
		if err := restore([]string{"--offline", "--confirm", "RESTORE", "--backup", backupDir, "--storage-root", storage}); err != nil {
			t.Fatalf("restore MySQL in place: %v", err)
		}
		assertRestored(t, sourceURL, sourceDB)
	})

	t.Run("into an empty database", func(t *testing.T) {
		clearPreRestore(t)
		t.Setenv("KREMISTRY_DATABASE_URL", restoreURL)
		if err := restore([]string{"--offline", "--confirm", "RESTORE", "--backup", backupDir, "--storage-root", storage}); err != nil {
			t.Fatalf("restore MySQL into a new database: %v", err)
		}
		assertRestored(t, restoreURL, restoreDB)
	})

	t.Run("refuses a database with tables the backup lacks", func(t *testing.T) {
		if _, err := restoreDB.ExecContext(ctx, `CREATE TABLE added_after_backup (id INT PRIMARY KEY)`); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(storage, "blob"), []byte("untouched"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("KREMISTRY_DATABASE_URL", restoreURL)
		err := restore([]string{"--offline", "--confirm", "RESTORE", "--backup", backupDir, "--storage-root", storage})
		if err == nil || !strings.Contains(err.Error(), "added_after_backup") {
			t.Fatalf("restore over an unknown table=%v", err)
		}
		if blob, _ := os.ReadFile(filepath.Join(storage, "blob")); string(blob) != "untouched" {
			t.Fatal("refused restore still replaced storage")
		}
	})

	t.Run("refuses a PostgreSQL URL", func(t *testing.T) {
		t.Setenv("KREMISTRY_DATABASE_URL", "postgres://u:p@127.0.0.1/kremistry")
		if err := restore([]string{"--offline", "--confirm", "RESTORE", "--backup", backupDir, "--storage-root", storage}); err == nil {
			t.Fatal("MySQL backup restored through a PostgreSQL URL")
		}
	})
}

func TestMySQLDumpVerificationRejectsDamage(t *testing.T) {
	dir := t.TempDir()
	write := func(lines ...string) string {
		path := filepath.Join(dir, "dump.jsonl")
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	header := `{"kind":"header","format":"kremistry-mysql-dump","version":1}`
	table := `{"kind":"table","table":"t","create":"CREATE TABLE t (a INT)","columns":["a"]}`
	row := `{"kind":"row","values":["1"]}`
	if _, err := scanMySQLDump(write(header, table, row, `{"kind":"end","tables":1,"rows":1}`), nil, nil); err != nil {
		t.Fatalf("valid dump rejected: %v", err)
	}
	legacy := strings.Replace(header, "kremistry", "dotgan", 1)
	if _, err := scanMySQLDump(write(legacy, table, row, `{"kind":"end","tables":1,"rows":1}`), nil, nil); err != nil {
		t.Fatalf("dump written before the rename rejected: %v", err)
	}
	other := strings.Replace(header, "kremistry", "other", 1)
	if _, err := scanMySQLDump(write(other, table, row, `{"kind":"end","tables":1,"rows":1}`), nil, nil); err == nil {
		t.Fatal("dump of an unknown format accepted")
	}
	for name, lines := range map[string][]string{
		"no trailer":       {header, table, row},
		"wrong counts":     {header, table, row, `{"kind":"end","tables":1,"rows":2}`},
		"short row":        {header, table, `{"kind":"row","values":[]}`, `{"kind":"end","tables":1,"rows":1}`},
		"row before table": {header, row, `{"kind":"end","tables":0,"rows":1}`},
		"no header":        {table, row, `{"kind":"end","tables":1,"rows":1}`},
		"after trailer":    {header, table, row, `{"kind":"end","tables":1,"rows":1}`, row},
		"unknown field":    {header, `{"kind":"row","values":["1"],"extra":1}`},
	} {
		if _, err := scanMySQLDump(write(lines...), nil, nil); err == nil {
			t.Errorf("%s: damaged dump accepted", name)
		}
	}
}
