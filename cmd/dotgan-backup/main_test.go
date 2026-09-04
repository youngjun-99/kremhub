package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
