package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/distribution/distribution/v3/console/api"
	"github.com/distribution/distribution/v3/console/session"
	"github.com/distribution/distribution/v3/console/store"
	_ "github.com/jackc/pgx/v5/stdlib"
	"golang.org/x/crypto/bcrypt"
)

func TestBackupManifestRoundTripAndTamperDetection(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "blobs"), 0700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "console.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE sample (value TEXT)`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "blobs", "layer"), []byte("blob"), 0600); err != nil {
		t.Fatal(err)
	}
	m, err := buildManifest(dir, "sqlite")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := verifyBackup(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "blobs", "layer"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := verifyBackup(dir); err == nil {
		t.Fatal("tampered backup verified")
	}
}

func TestSQLiteBackupRestoreRoundTrip(t *testing.T) {
	base := t.TempDir()
	storage := filepath.Join(base, "registry")
	if err := os.MkdirAll(storage, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storage, "blob"), []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(storage, "console.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE sample (value TEXT); INSERT INTO sample VALUES ('original')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	backupDir := filepath.Join(base, "backup")
	if err := backup([]string{"--offline", "--output", backupDir, "--storage-root", storage, "--sqlite", dbPath}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storage, "blob"), []byte("mutated"), 0o600); err != nil {
		t.Fatal(err)
	}
	db, err = sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE sample SET value='mutated'`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := restore([]string{"--offline", "--confirm", "RESTORE", "--backup", backupDir, "--storage-root", storage, "--sqlite", dbPath}); err != nil {
		t.Fatal(err)
	}
	blob, err := os.ReadFile(filepath.Join(storage, "blob"))
	if err != nil {
		t.Fatal(err)
	}
	if string(blob) != "original" {
		t.Fatalf("restored blob=%q", blob)
	}
	db, err = sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var value string
	if err := db.QueryRow(`SELECT value FROM sample`).Scan(&value); err != nil {
		t.Fatal(err)
	}
	if value != "original" {
		t.Fatalf("restored database value=%q", value)
	}
}

func TestPostgresBackupRestoreRoundTrip(t *testing.T) {
	sourceDSN := os.Getenv("KREMISTRY_TEST_POSTGRES_SOURCE_URL")
	restoreDSN := os.Getenv("KREMISTRY_TEST_POSTGRES_RESTORE_URL")
	if sourceDSN == "" || restoreDSN == "" {
		t.Skip("KREMISTRY_TEST_POSTGRES_SOURCE_URL and KREMISTRY_TEST_POSTGRES_RESTORE_URL are required")
	}
	if sourceDSN == restoreDSN {
		t.Fatal("source and restore PostgreSQL databases must be different")
	}
	for _, tool := range []string{"pg_dump", "pg_restore"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is unavailable; skipping PostgreSQL integration test", tool)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	openDB := func(dsn string) *sql.DB {
		t.Helper()
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.PingContext(ctx); err != nil {
			db.Close()
			t.Skipf("PostgreSQL is unavailable: %v", err)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
	sourceDB, restoreDB := openDB(sourceDSN), openDB(restoreDSN)
	resetSchema := func(resetCtx context.Context, db *sql.DB) {
		t.Helper()
		if _, err := db.ExecContext(resetCtx, `DROP SCHEMA IF EXISTS public CASCADE; CREATE SCHEMA public`); err != nil {
			t.Fatal(err)
		}
	}
	resetSchema(ctx, sourceDB)
	resetSchema(ctx, restoreDB)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		resetSchema(cleanupCtx, sourceDB)
		resetSchema(cleanupCtx, restoreDB)
	})

	s, err := store.Open(ctx, store.Postgres, sourceDSN)
	if err != nil {
		t.Fatalf("migrate PostgreSQL: %v", err)
	}

	randomValue := func(size int) []byte {
		t.Helper()
		value := make([]byte, size)
		if _, err := rand.Read(value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	consolePassword := base64.RawURLEncoding.EncodeToString(randomValue(32))
	consolePasswordHash, err := bcrypt.GenerateFromPassword([]byte(consolePassword), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	operator := &store.ConsoleUser{
		Username: "backup-admin", DisplayName: "Backup Administrator", Role: store.RoleAdmin,
		PasswordHash: string(consolePasswordHash),
	}
	if err := s.CreateUser(ctx, operator); err != nil {
		t.Fatal(err)
	}
	registryPassword := base64.RawURLEncoding.EncodeToString(randomValue(32))
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(registryPassword), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	credential := &store.RegistryCredential{
		Username: "backup-ci", Description: "backup integration", PasswordHash: string(passwordHash),
		PushScope: store.PushScopeSelected, PushRepositories: []string{"release/service"},
	}
	if err := s.CreateCredential(ctx, credential); err != nil {
		t.Fatal(err)
	}
	rule := &store.TagImmutabilityRule{RepositoryGlob: "release/**", TagGlob: "v*"}
	if err := s.CreateTagImmutabilityRule(ctx, rule); err != nil {
		t.Fatal(err)
	}
	webhookSecret := base64.RawURLEncoding.EncodeToString(randomValue(32))
	webhook := &store.WebhookEndpoint{
		Name: "backup-hook", URL: "https://example.test/kremistry", Events: []string{"push", "scan"},
		SigningSecret: webhookSecret, Enabled: true, TimeoutSeconds: 17,
	}
	if err := s.CreateWebhookEndpoint(ctx, webhook); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting(ctx, store.SettingScanOnPush, "true"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting(ctx, store.SettingScanTimeoutSeconds, "321"); err != nil {
		t.Fatal(err)
	}
	if _, err := session.NewManager(ctx, s); err != nil {
		t.Fatalf("create source session manager: %v", err)
	}
	sourceJWTSecret, err := s.GetSetting(ctx, "jwt_secret")
	if err != nil || sourceJWTSecret == "" {
		t.Fatalf("load source session signing secret: %v", err)
	}
	scan := &store.ArtifactScan{Repository: "release/service", Reference: "v17", Digest: "sha256:backup-test"}
	if err := s.CreateArtifactScan(ctx, scan); err != nil {
		t.Fatal(err)
	}
	audit := &store.AuditLog{
		ID: "postgres-backup-roundtrip", Source: store.AuditSourceConsole,
		Actor: "integration-test", Action: "backup.verify", Detail: "roundtrip", IP: "127.0.0.1",
		TargetRepository: "release/service", Outcome: "success",
	}
	if err := s.CreateAuditLog(ctx, audit); err != nil {
		s.Close()
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	base := t.TempDir()
	storage := filepath.Join(base, "registry")
	if err := os.MkdirAll(storage, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storage, "blob"), []byte("postgres-roundtrip"), 0o600); err != nil {
		t.Fatal(err)
	}
	backupDir := filepath.Join(base, "backup")
	t.Setenv("KREMISTRY_DATABASE_URL", sourceDSN)
	if err := backup([]string{"--offline", "--output", backupDir, "--storage-root", storage}); err != nil {
		t.Fatalf("backup PostgreSQL: %v", err)
	}
	if err := verifyCommand([]string{"--backup", backupDir}); err != nil {
		t.Fatalf("verify PostgreSQL backup: %v", err)
	}
	manifestRaw, err := os.ReadFile(filepath.Join(backupDir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest backupManifest
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Database != "postgres" {
		t.Fatalf("backup manifest database=%q", manifest.Database)
	}
	for _, file := range manifest.Files {
		t.Logf("backup file: %s, %d bytes", file.Path, file.Size)
	}
	dumpPath := filepath.Join(backupDir, "console.pgdump")
	dump, err := os.ReadFile(dumpPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(dump) < 5 || string(dump[:5]) != "PGDMP" {
		t.Fatal("PostgreSQL backup is not a custom-format archive")
	}
	t.Logf("PostgreSQL archive: custom PGDMP, %d bytes", len(dump))
	listOutput, err := exec.Command("pg_restore", "--list", dumpPath).CombinedOutput()
	if err != nil {
		t.Fatalf("list PostgreSQL archive: %v", err)
	}
	archiveList := string(listOutput)
	for _, table := range []string{
		"artifact_scan", "audit_log", "console_session", "console_setting", "console_user",
		"credential_pull_repository", "credential_push_repository", "garbage_collection_run",
		"registry_credential", "registry_manifest_state", "registry_tag_state", "repo_policy",
		"repository_quota", "repository_quota_blob", "repository_quota_reservation",
		"schema_migration", "tag_immutability_rule", "tag_retention_rule", "trusted_push_ip", "webhook_delivery", "webhook_endpoint",
	} {
		if !strings.Contains(archiveList, "TABLE DATA public "+table) {
			t.Fatalf("PostgreSQL archive does not contain table data for %s", table)
		}
	}
	t.Log("PostgreSQL archive contains table data for all 21 console schema tables")

	var tablesBefore int
	if err := restoreDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='public'`).Scan(&tablesBefore); err != nil {
		t.Fatal(err)
	}
	if tablesBefore != 0 {
		t.Fatalf("restore database is not empty: %d tables", tablesBefore)
	}
	if err := os.WriteFile(filepath.Join(storage, "blob"), []byte("mutated"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KREMISTRY_DATABASE_URL", restoreDSN)
	if err := restore([]string{"--offline", "--confirm", "RESTORE", "--backup", backupDir, "--storage-root", storage}); err != nil {
		t.Fatalf("restore PostgreSQL: %v", err)
	}

	var migrations int
	if err := restoreDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migration`).Scan(&migrations); err != nil {
		t.Fatal(err)
	}
	if migrations != 10 {
		t.Fatalf("restored migration count=%d, want 10", migrations)
	}
	restoredStore, err := store.Open(ctx, store.Postgres, restoreDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer restoredStore.Close()
	restoredJWTSecret, err := restoredStore.GetSetting(ctx, "jwt_secret")
	if err != nil || restoredJWTSecret != sourceJWTSecret {
		t.Fatal("restored session signing secret mismatch")
	}
	restoredCredential, err := restoredStore.GetCredential(ctx, credential.ID)
	if err != nil {
		t.Fatal(err)
	}
	if restoredCredential.Username != credential.Username || restoredCredential.Description != credential.Description ||
		restoredCredential.PushScope != store.PushScopeSelected || !reflect.DeepEqual(restoredCredential.PushRepositories, []string{"release/service"}) {
		t.Fatalf("restored credential metadata mismatch: %+v", restoredCredential)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(restoredCredential.PasswordHash), []byte(registryPassword)); err != nil {
		t.Fatal("restored registry credential no longer authenticates")
	}
	rules, err := restoredStore.ListTagImmutabilityRules(ctx)
	if err != nil || len(rules) != 1 || rules[0].RepositoryGlob != rule.RepositoryGlob || rules[0].TagGlob != rule.TagGlob {
		t.Fatalf("restored immutability rule mismatch: %+v, %v", rules, err)
	}
	restoredWebhook, err := restoredStore.GetWebhookEndpoint(ctx, webhook.ID)
	if err != nil {
		t.Fatal(err)
	}
	if restoredWebhook.Name != webhook.Name || restoredWebhook.URL != webhook.URL ||
		!reflect.DeepEqual(restoredWebhook.Events, webhook.Events) || restoredWebhook.SigningSecret != webhookSecret {
		t.Fatal("restored webhook values mismatch")
	}
	for key, want := range map[string]string{store.SettingScanOnPush: "true", store.SettingScanTimeoutSeconds: "321"} {
		got, err := restoredStore.GetSetting(ctx, key)
		if err != nil || got != want {
			t.Fatalf("restored scan setting %s=%q,%v want %q", key, got, err, want)
		}
	}
	restoredScan, err := restoredStore.GetArtifactScan(ctx, scan.ID)
	if err != nil || restoredScan.Repository != scan.Repository || restoredScan.Reference != scan.Reference || restoredScan.Digest != scan.Digest {
		t.Fatalf("restored scan mismatch: %+v, %v", restoredScan, err)
	}
	logs, err := restoredStore.ListAuditLogs(ctx, store.AuditLogFilter{Actor: audit.Actor, Limit: 10})
	if err != nil || len(logs) != 1 {
		t.Fatalf("restored audit logs mismatch: %+v, %v", logs, err)
	}
	got := logs[0]
	if got.ID != audit.ID || got.Action != audit.Action || got.Detail != audit.Detail || got.IP != audit.IP ||
		got.TargetRepository != audit.TargetRepository || got.Outcome != audit.Outcome {
		t.Fatalf("restored audit row mismatch: %+v", got)
	}
	var sequenceCount int
	if err := restoreDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.sequences WHERE sequence_schema='public'`).Scan(&sequenceCount); err != nil {
		t.Fatal(err)
	}
	if sequenceCount != 0 {
		t.Fatalf("unexpected PostgreSQL sequences in UUID-keyed schema: %d", sequenceCount)
	}
	if err := restoredStore.CreateAuditLog(ctx, &store.AuditLog{Source: store.AuditSourceConsole, Actor: "post-restore", Action: "write.verify"}); err != nil {
		t.Fatalf("post-restore insert failed: %v", err)
	}
	if _, err := restoreDB.ExecContext(ctx, `INSERT INTO webhook_delivery (id,endpoint_id,event_type,payload,status,attempts,error,created_at,updated_at) VALUES ('invalid-fk','missing','push','{}','queued',0,'',NOW(),NOW())`); err == nil {
		t.Fatal("restored foreign key constraint did not reject invalid endpoint")
	}
	blob, err := os.ReadFile(filepath.Join(storage, "blob"))
	if err != nil {
		t.Fatal(err)
	}
	if string(blob) != "postgres-roundtrip" {
		t.Fatalf("restored blob=%q", blob)
	}

	sessionManager, err := session.NewManager(ctx, restoredStore)
	if err != nil {
		t.Fatalf("start restored console session manager: %v", err)
	}
	consoleURL := ""
	closeConsole := func() {}
	if registryBinary := os.Getenv("KREMISTRY_TEST_REGISTRY_BINARY"); registryBinary != "" {
		freeAddress := func() string {
			t.Helper()
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			address := listener.Addr().String()
			if err := listener.Close(); err != nil {
				t.Fatal(err)
			}
			return address
		}
		consoleAddress, registryAddress, debugAddress := freeAddress(), freeAddress(), freeAddress()
		command := exec.Command(registryBinary, "serve", filepath.Join("..", "registry", "config-dev.yml"))
		command.Env = append(os.Environ(),
			"KREMISTRY_CONSOLE_ADDR="+consoleAddress,
			"REGISTRY_HTTP_ADDR="+registryAddress,
			"REGISTRY_HTTP_DEBUG_ADDR="+debugAddress,
			"REGISTRY_STORAGE_FILESYSTEM_ROOTDIRECTORY="+storage,
		)
		command.Stdout, command.Stderr = io.Discard, io.Discard
		if err := command.Start(); err != nil {
			t.Fatalf("start restored registry console: %v", err)
		}
		closeConsole = func() {
			_ = command.Process.Kill()
			_ = command.Wait()
		}
		consoleURL = "http://" + consoleAddress
		ready := false
		for range 50 {
			response, err := http.Get(consoleURL + "/healthz")
			if err == nil {
				_, _ = io.Copy(io.Discard, response.Body)
				response.Body.Close()
				if response.StatusCode == http.StatusOK {
					ready = true
					break
				}
			}
			time.Sleep(100 * time.Millisecond)
		}
		if !ready {
			closeConsole()
			t.Fatal("restored registry console did not become healthy")
		}
		t.Log("restored registry binary started and reported healthy")
	} else {
		consoleServer := httptest.NewServer(api.New(restoredStore, sessionManager, "127.0.0.1:1", false, ""))
		closeConsole = consoleServer.Close
		consoleURL = consoleServer.URL
	}
	defer closeConsole()
	loginBody, err := json.Marshal(map[string]string{"username": operator.Username, "password": consolePassword})
	if err != nil {
		t.Fatal(err)
	}
	httpClient := &http.Client{Timeout: 5 * time.Second}
	loginResponse, err := httpClient.Post(consoleURL+"/api/auth/login", "application/json", bytes.NewReader(loginBody))
	if err != nil {
		t.Fatalf("login to restored console: %v", err)
	}
	_, _ = io.Copy(io.Discard, loginResponse.Body)
	loginResponse.Body.Close()
	if loginResponse.StatusCode != http.StatusOK || len(loginResponse.Cookies()) == 0 {
		t.Fatalf("login to restored console returned HTTP %d", loginResponse.StatusCode)
	}
	cookie := loginResponse.Cookies()[0]
	for _, query := range []struct {
		path, marker string
	}{
		{"/api/secrets", credential.Username},
		{"/api/tag-immutability-rules", rule.RepositoryGlob},
		{"/api/webhooks", webhook.Name},
		{"/api/scans", scan.Repository},
		{"/api/logs?actor=" + audit.Actor, audit.Action},
	} {
		req, err := http.NewRequest(http.MethodGet, consoleURL+query.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(cookie)
		response, err := httpClient.Do(req)
		if err != nil {
			t.Fatalf("query restored console %s: %v", query.path, err)
		}
		body, readErr := io.ReadAll(response.Body)
		response.Body.Close()
		if readErr != nil {
			t.Fatal(readErr)
		}
		if response.StatusCode != http.StatusOK || !strings.Contains(string(body), query.marker) {
			t.Fatalf("restored console list %s failed with HTTP %d", query.path, response.StatusCode)
		}
		if strings.Contains(string(body), webhookSecret) {
			t.Fatalf("restored console list %s exposed webhook secret", query.path)
		}
	}
}

func TestManagedPathRejectsBroadAndAmbiguousTargets(t *testing.T) {
	for _, value := range []string{".", string(filepath.Separator)} {
		if _, err := validateManagedPath("path", value); err == nil {
			t.Fatalf("unsafe path %q accepted", value)
		}
	}
	if cwd, err := os.Getwd(); err == nil {
		if _, err := validateManagedPath("path", cwd); err == nil {
			t.Fatal("current workspace accepted as managed target")
		}
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if _, err := validateManagedPath("path", home); err == nil {
			t.Fatal("home directory accepted as managed target")
		}
	}
}

func TestBackupRejectsDestinationNestedInStorage(t *testing.T) {
	root := t.TempDir()
	err := backup([]string{"--offline", "--storage-root", root, "--output", filepath.Join(root, "backup"), "--sqlite", filepath.Join(root, "console.db")})
	if err == nil || !strings.Contains(err.Error(), "must not overlap") {
		t.Fatalf("overlap error=%v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "backup")); !os.IsNotExist(err) {
		t.Fatal("unsafe nested output was created")
	}
}

func TestRestoreRejectsBackupNestedInStorageBeforeReadingIt(t *testing.T) {
	root := t.TempDir()
	err := restore([]string{"--offline", "--confirm", "RESTORE", "--storage-root", root, "--backup", filepath.Join(root, "backup"), "--sqlite", filepath.Join(root, "console.db")})
	if err == nil || !strings.Contains(err.Error(), "must not overlap") {
		t.Fatalf("overlap error=%v", err)
	}
}

func TestRestoreRejectsSQLiteDestinationInsideBackup(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "storage")
	backupPath := filepath.Join(parent, "backup")
	err := restore([]string{"--offline", "--confirm", "RESTORE", "--storage-root", root, "--backup", backupPath, "--sqlite", filepath.Join(backupPath, "console.sqlite")})
	if err == nil || !strings.Contains(err.Error(), "must not overlap") {
		t.Fatalf("SQLite overlap error=%v", err)
	}
}

func TestCopyTreeRejectsOverlappingSourceAndDestination(t *testing.T) {
	root := t.TempDir()
	if err := copyTree(root, filepath.Join(root, "nested")); err == nil {
		t.Fatal("recursive copy target accepted")
	}
	if err := copyTree(filepath.Join(root, "nested"), root); err == nil {
		t.Fatal("overlapping source target accepted")
	}
}
