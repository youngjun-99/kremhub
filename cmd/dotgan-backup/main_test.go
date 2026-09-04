package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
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
