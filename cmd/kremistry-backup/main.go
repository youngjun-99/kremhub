// kremistry-backup creates and verifies consistent filesystem registry backups.
// Run backup and restore while registry writes are stopped. PostgreSQL and
// MySQL credentials are inherited only through KREMISTRY_DATABASE_URL.
package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/distribution/distribution/v3/console/store"
	"github.com/distribution/distribution/v3/internal/legacyenv"
)

type fileRecord struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}
type backupManifest struct {
	Version   int          `json:"version"`
	Database  string       `json:"database"`
	CreatedAt time.Time    `json:"createdAt"`
	Files     []fileRecord `json:"files"`
}

func main() {
	if len(os.Args) < 2 {
		fatal("usage: kremistry-backup <backup|verify|restore> [flags]")
	}
	var err error
	switch os.Args[1] {
	case "backup":
		err = backup(os.Args[2:])
	case "verify":
		err = verifyCommand(os.Args[2:])
	case "restore":
		err = restore(os.Args[2:])
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fatal(err.Error())
	}
}
func fatal(message string) { fmt.Fprintln(os.Stderr, message); os.Exit(1) }

func backup(args []string) error {
	f := flag.NewFlagSet("backup", flag.ContinueOnError)
	out := f.String("output", "", "new backup directory")
	root := f.String("storage-root", "", "filesystem storage root")
	sqlitePath := f.String("sqlite", "", "console SQLite path")
	offline := f.Bool("offline", false, "confirm registry writes are stopped")
	if err := f.Parse(args); err != nil {
		return err
	}
	if !*offline {
		return errors.New("backup requires --offline confirmation")
	}
	if *out == "" || *root == "" {
		return errors.New("--output and --storage-root are required")
	}
	rootPath, err := validateManagedPath("--storage-root", *root)
	if err != nil {
		return err
	}
	outputPath, err := validateManagedPath("--output", *out)
	if err != nil {
		return err
	}
	if overlap, err := pathsOverlap(rootPath, outputPath); err != nil {
		return err
	} else if overlap {
		return errors.New("--output and --storage-root must not overlap")
	}
	*root, *out = rootPath, outputPath
	if *sqlitePath != "" {
		path, err := validateAbsolutePath("--sqlite", *sqlitePath)
		if err != nil {
			return err
		}
		*sqlitePath = path
	}
	if _, err := os.Stat(*out); !os.IsNotExist(err) {
		return errors.New("output already exists")
	}
	parent := filepath.Dir(*out)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, ".kremistry-backup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	excludes := map[string]bool{}
	if legacyenv.Getenv("KREMISTRY_DATABASE_URL") == "" && *sqlitePath != "" {
		for _, path := range []string{*sqlitePath, *sqlitePath + "-wal", *sqlitePath + "-shm"} {
			absolute, err := filepath.Abs(path)
			if err != nil {
				return err
			}
			excludes[absolute] = true
		}
	}
	if err := copyTreeExcept(*root, filepath.Join(tmp, "blobs"), excludes); err != nil {
		return fmt.Errorf("copy registry blobs: %w", err)
	}
	database := "sqlite"
	if databaseURL := legacyenv.Getenv("KREMISTRY_DATABASE_URL"); databaseURL != "" && store.DialectForURL(databaseURL) == store.MySQL {
		database = "mysql"
		if err := dumpMySQL(context.Background(), databaseURL, filepath.Join(tmp, mysqlDumpFile)); err != nil {
			return fmt.Errorf("MySQL dump failed: %w", err)
		}
	} else if databaseURL != "" {
		database = "postgres"
		postgresEnv, _, err := postgresCommandConfig(databaseURL)
		if err != nil {
			return err
		}
		cmd := exec.CommandContext(context.Background(), "pg_dump", "--format=custom", "--file", filepath.Join(tmp, "console.pgdump"))
		cmd.Env = append(os.Environ(), postgresEnv...)
		if output, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("pg_dump failed: %w: %s", err, strings.TrimSpace(string(output)))
		}
	} else {
		if *sqlitePath == "" {
			return errors.New("--sqlite is required when KREMISTRY_DATABASE_URL is unset")
		}
		info, err := os.Stat(*sqlitePath)
		if err != nil {
			return fmt.Errorf("open SQLite source: %w", err)
		}
		if !info.Mode().IsRegular() {
			return errors.New("SQLite source is not a regular file")
		}
		db, err := sql.Open("sqlite", "file:"+*sqlitePath+"?_pragma=busy_timeout(5000)")
		if err != nil {
			return err
		}
		dest := filepath.Join(tmp, "console.sqlite")
		statement := `VACUUM INTO '` + strings.ReplaceAll(dest, "'", "''") + `'`
		_, err = db.Exec(statement)
		closeErr := db.Close()
		if err != nil {
			return fmt.Errorf("SQLite VACUUM INTO: %w", err)
		}
		if closeErr != nil {
			return closeErr
		}
	}
	manifest, err := buildManifest(tmp, database)
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, "manifest.json"), append(raw, '\n'), 0600); err != nil {
		return err
	}
	if err := verifyBackup(tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, *out); err != nil {
		return fmt.Errorf("publish backup atomically: %w", err)
	}
	return nil
}

func verifyCommand(args []string) error {
	f := flag.NewFlagSet("verify", flag.ContinueOnError)
	dir := f.String("backup", "", "backup directory")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *dir == "" {
		return errors.New("--backup is required")
	}
	return verifyBackup(*dir)
}

func restore(args []string) error {
	f := flag.NewFlagSet("restore", flag.ContinueOnError)
	dir := f.String("backup", "", "verified backup directory")
	root := f.String("storage-root", "", "filesystem storage root")
	sqlitePath := f.String("sqlite", "", "console SQLite path")
	confirm := f.String("confirm", "", "must be RESTORE")
	offline := f.Bool("offline", false, "confirm registry is stopped")
	if err := f.Parse(args); err != nil {
		return err
	}
	if !*offline || *confirm != "RESTORE" {
		return errors.New("restore requires --offline and --confirm RESTORE")
	}
	if *dir == "" || *root == "" {
		return errors.New("--backup and --storage-root are required")
	}
	rootPath, err := validateManagedPath("--storage-root", *root)
	if err != nil {
		return err
	}
	backupPath, err := validateManagedPath("--backup", *dir)
	if err != nil {
		return err
	}
	if overlap, err := pathsOverlap(rootPath, backupPath); err != nil {
		return err
	} else if overlap {
		return errors.New("--backup and --storage-root must not overlap")
	}
	*root, *dir = rootPath, backupPath
	if *sqlitePath != "" {
		path, err := validateAbsolutePath("--sqlite", *sqlitePath)
		if err != nil {
			return err
		}
		*sqlitePath = path
		if overlap, err := pathsOverlap(*dir, *sqlitePath); err != nil {
			return err
		} else if overlap {
			return errors.New("--sqlite restore destination and --backup must not overlap")
		}
	}
	stagedPath, err := canonicalPath(*root + ".restore-tmp")
	if err != nil {
		return err
	}
	if overlap, err := pathsOverlap(stagedPath, *dir); err != nil {
		return err
	} else if overlap {
		return errors.New("restore staging path and --backup must not overlap")
	}
	if err := verifyBackup(*dir); err != nil {
		return err
	}
	raw, err := os.ReadFile(filepath.Join(*dir, "manifest.json"))
	if err != nil {
		return err
	}
	var manifest backupManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return err
	}
	if manifest.Database == "postgres" && legacyenv.Getenv("KREMISTRY_DATABASE_URL") == "" {
		return errors.New("KREMISTRY_DATABASE_URL is required for PostgreSQL restore")
	}
	if manifest.Database == "mysql" && store.DialectForURL(legacyenv.Getenv("KREMISTRY_DATABASE_URL")) != store.MySQL {
		return errors.New("KREMISTRY_DATABASE_URL must be a mysql:// URL for MySQL restore")
	}
	if manifest.Database == "sqlite" && *sqlitePath == "" {
		return errors.New("--sqlite is required for SQLite restore")
	}
	var postgresEnv []string
	var postgresDatabase string
	if manifest.Database == "postgres" {
		postgresEnv, postgresDatabase, err = postgresCommandConfig(legacyenv.Getenv("KREMISTRY_DATABASE_URL"))
		if err != nil {
			return err
		}
	}
	var mysqlTarget *mysqlRestore
	if manifest.Database == "mysql" {
		mysqlTarget, err = prepareMySQLRestore(context.Background(), legacyenv.Getenv("KREMISTRY_DATABASE_URL"), filepath.Join(*dir, mysqlDumpFile))
		if err != nil {
			return fmt.Errorf("MySQL restore: %w", err)
		}
		defer mysqlTarget.Close()
	}
	dbTmp := ""
	if manifest.Database == "sqlite" {
		stagingFile, err := os.CreateTemp(filepath.Dir(*root), ".kremistry-db-restore-")
		if err != nil {
			return err
		}
		dbTmp = stagingFile.Name()
		if err := stagingFile.Close(); err != nil {
			return err
		}
		if err := os.Remove(dbTmp); err != nil {
			return err
		}
		if err := copyFile(filepath.Join(*dir, "console.sqlite"), dbTmp, 0600); err != nil {
			return err
		}
		defer os.Remove(dbTmp)
		if err := verifySQLite(dbTmp); err != nil {
			return fmt.Errorf("verify staged SQLite database: %w", err)
		}
	}
	staged := *root + ".restore-tmp"
	if _, err := os.Stat(staged); !os.IsNotExist(err) {
		return errors.New("staging path already exists")
	}
	if err := copyTree(filepath.Join(*dir, "blobs"), staged); err != nil {
		return err
	}
	defer os.RemoveAll(staged)
	suffix := time.Now().UTC().Format("20060102T150405Z")
	previous := *root + ".pre-restore-" + suffix
	_, rootErr := os.Stat(*root)
	rootExisted := rootErr == nil
	if rootErr != nil && !os.IsNotExist(rootErr) {
		return rootErr
	}
	if _, err := os.Stat(previous); !os.IsNotExist(err) {
		return errors.New("pre-restore storage path already exists")
	}
	if rootExisted {
		if err := os.Rename(*root, previous); err != nil {
			return err
		}
	}
	rollbackStorage := func() {
		_ = os.RemoveAll(*root)
		if rootExisted {
			_ = os.Rename(previous, *root)
		}
	}
	if err := os.Rename(staged, *root); err != nil {
		if rootExisted {
			_ = os.Rename(previous, *root)
		}
		return err
	}
	if manifest.Database == "postgres" {
		cmd := exec.CommandContext(context.Background(), "pg_restore", "--dbname", postgresDatabase, "--clean", "--if-exists", "--exit-on-error", "--single-transaction", filepath.Join(*dir, "console.pgdump"))
		cmd.Env = append(os.Environ(), postgresEnv...)
		if output, err := cmd.CombinedOutput(); err != nil {
			rollbackStorage()
			return fmt.Errorf("pg_restore failed: %w: %s", err, strings.TrimSpace(string(output)))
		}
	} else if manifest.Database == "mysql" {
		if err := mysqlTarget.apply(context.Background()); err != nil {
			rollbackStorage()
			return fmt.Errorf("MySQL restore failed, the database may be partially restored and running restore again starts over: %w", err)
		}
	} else {
		old := *sqlitePath + ".pre-restore-" + suffix
		databaseInsideRoot, err := pathWithin(*root, *sqlitePath)
		if err != nil {
			rollbackStorage()
			return err
		}
		if !databaseInsideRoot {
			if _, err := os.Stat(old); !os.IsNotExist(err) {
				rollbackStorage()
				return errors.New("pre-restore database path already exists")
			}
			if err := os.Rename(*sqlitePath, old); err != nil && !os.IsNotExist(err) {
				rollbackStorage()
				return err
			}
		}
		if err := os.MkdirAll(filepath.Dir(*sqlitePath), 0700); err != nil {
			rollbackStorage()
			return err
		}
		if err := os.Rename(dbTmp, *sqlitePath); err != nil {
			if !databaseInsideRoot {
				_ = os.Rename(old, *sqlitePath)
			}
			rollbackStorage()
			return err
		}
	}
	return nil
}

func postgresCommandConfig(databaseURL string) ([]string, string, error) {
	u, err := url.Parse(databaseURL)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Hostname() == "" {
		return nil, "", errors.New("KREMISTRY_DATABASE_URL must be a valid PostgreSQL URL")
	}
	database, err := url.PathUnescape(strings.TrimPrefix(u.EscapedPath(), "/"))
	if err != nil || database == "" || strings.Contains(database, "/") {
		return nil, "", errors.New("KREMISTRY_DATABASE_URL must include one database name")
	}
	port := u.Port()
	if port == "" {
		port = "5432"
	}
	if _, err := net.LookupPort("tcp", port); err != nil {
		return nil, "", errors.New("KREMISTRY_DATABASE_URL contains an invalid port")
	}
	env := []string{"PGHOST=" + u.Hostname(), "PGPORT=" + port, "PGDATABASE=" + database}
	if u.User != nil {
		env = append(env, "PGUSER="+u.User.Username())
		if password, ok := u.User.Password(); ok {
			env = append(env, "PGPASSWORD="+password)
		}
	}
	queryEnv := map[string]string{
		"application_name": "PGAPPNAME",
		"connect_timeout":  "PGCONNECT_TIMEOUT",
		"options":          "PGOPTIONS",
		"sslcert":          "PGSSLCERT",
		"sslcrl":           "PGSSLCRL",
		"sslkey":           "PGSSLKEY",
		"sslmode":          "PGSSLMODE",
		"sslrootcert":      "PGSSLROOTCERT",
	}
	for key, values := range u.Query() {
		envName, ok := queryEnv[key]
		if !ok {
			return nil, "", fmt.Errorf("KREMISTRY_DATABASE_URL query option %q is unsupported by backup", key)
		}
		if len(values) != 1 {
			return nil, "", fmt.Errorf("KREMISTRY_DATABASE_URL query option %q must appear once", key)
		}
		env = append(env, envName+"="+values[0])
	}
	return env, database, nil
}

func verifySQLite(path string) error {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return err
	}
	defer db.Close()
	var result string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("integrity_check: %s", result)
	}
	return nil
}

func copyTree(src, dst string) error { return copyTreeExcept(src, dst, nil) }
func copyTreeExcept(src, dst string, excludes map[string]bool) error {
	overlap, err := pathsOverlap(src, dst)
	if err != nil {
		return err
	}
	if overlap {
		return errors.New("copy source and destination must not overlap")
	}
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		absolute, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		if excludes[absolute] {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink is not allowed: %s", rel)
		}
		if d.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm())
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unsupported file type: %s", rel)
		}
		return copyFile(path, target, info.Mode().Perm())
	})
}

func pathWithin(parent, child string) (bool, error) {
	parentAbs, err := filepath.Abs(parent)
	if err != nil {
		return false, err
	}
	childAbs, err := filepath.Abs(child)
	if err != nil {
		return false, err
	}
	rel, err := filepath.Rel(parentAbs, childAbs)
	if err != nil {
		return false, err
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)), nil
}

func validateManagedPath(label, value string) (string, error) {
	path, err := validateAbsolutePath(label, value)
	if err != nil {
		return "", err
	}
	if path == string(filepath.Separator) {
		return "", fmt.Errorf("%s must not be the filesystem root", label)
	}
	protected := []string{}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		protected = append(protected, home)
	}
	if cwd, err := os.Getwd(); err == nil && cwd != "" {
		protected = append(protected, cwd)
	}
	for _, base := range protected {
		base, err = canonicalPath(base)
		if err != nil {
			continue
		}
		contains, err := pathWithin(path, base)
		if err != nil {
			return "", err
		}
		if contains {
			return "", fmt.Errorf("%s is too broad and contains protected path %s", label, base)
		}
	}
	return path, nil
}

func validateAbsolutePath(label, value string) (string, error) {
	if value == "" {
		return "", fmt.Errorf("%s is required", label)
	}
	if !filepath.IsAbs(value) {
		return "", fmt.Errorf("%s must be an absolute path", label)
	}
	return canonicalPath(value)
}

func canonicalPath(value string) (string, error) {
	abs, err := filepath.Abs(value)
	if err != nil {
		return "", err
	}
	abs = filepath.Clean(abs)
	probe := abs
	var suffix []string
	for {
		if _, err := os.Lstat(probe); err == nil {
			break
		} else if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			break
		}
		suffix = append([]string{filepath.Base(probe)}, suffix...)
		probe = parent
	}
	resolved, err := filepath.EvalSymlinks(probe)
	if err != nil {
		return "", err
	}
	for _, element := range suffix {
		resolved = filepath.Join(resolved, element)
	}
	return filepath.Clean(resolved), nil
}

func pathsOverlap(a, b string) (bool, error) {
	a, err := canonicalPath(a)
	if err != nil {
		return false, err
	}
	b, err = canonicalPath(b)
	if err != nil {
		return false, err
	}
	aContainsB, err := pathWithin(a, b)
	if err != nil {
		return false, err
	}
	bContainsA, err := pathWithin(b, a)
	if err != nil {
		return false, err
	}
	return aContainsB || bContainsA, nil
}
func copyFile(src, dst string, mode fs.FileMode) error {
	srcPath, err := canonicalPath(src)
	if err != nil {
		return err
	}
	dstPath, err := canonicalPath(dst)
	if err != nil {
		return err
	}
	if srcPath == dstPath {
		return errors.New("copy source and destination must differ")
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		out.Close()
		if !ok {
			os.Remove(dst)
		}
	}()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	if err := out.Sync(); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	ok = true
	return nil
}
func buildManifest(dir, database string) (backupManifest, error) {
	m := backupManifest{Version: 1, Database: database, CreatedAt: time.Now().UTC()}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		record, err := hashFile(path, filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		m.Files = append(m.Files, record)
		return nil
	})
	sort.Slice(m.Files, func(i, j int) bool { return m.Files[i].Path < m.Files[j].Path })
	return m, err
}
func hashFile(path, name string) (fileRecord, error) {
	f, err := os.Open(path)
	if err != nil {
		return fileRecord{}, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return fileRecord{}, err
	}
	return fileRecord{Path: name, Size: n, SHA256: hex.EncodeToString(h.Sum(nil))}, nil
}
func verifyBackup(dir string) error {
	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return err
	}
	var m backupManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return err
	}
	if m.Version != 1 {
		return fmt.Errorf("unsupported backup manifest version %d", m.Version)
	}
	if m.Database != "sqlite" && m.Database != "postgres" && m.Database != "mysql" {
		return errors.New("unsupported database backup type")
	}
	expected := make(map[string]fileRecord, len(m.Files))
	for _, want := range m.Files {
		if filepath.IsAbs(want.Path) || strings.HasPrefix(filepath.Clean(want.Path), "..") {
			return errors.New("unsafe manifest path")
		}
		if _, duplicate := expected[want.Path]; duplicate {
			return fmt.Errorf("duplicate manifest path %s", want.Path)
		}
		expected[want.Path] = want
		info, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(want.Path)))
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("backup entry is not a regular file: %s", want.Path)
		}
		got, err := hashFile(filepath.Join(dir, filepath.FromSlash(want.Path)), want.Path)
		if err != nil {
			return err
		}
		if got.Size != want.Size || got.SHA256 != want.SHA256 {
			return fmt.Errorf("verification failed for %s", want.Path)
		}
	}
	wantDatabase := "console.sqlite"
	switch m.Database {
	case "postgres":
		wantDatabase = "console.pgdump"
	case "mysql":
		wantDatabase = mysqlDumpFile
	}
	if _, ok := expected[wantDatabase]; !ok {
		return fmt.Errorf("backup is missing %s", wantDatabase)
	}
	if m.Database == "sqlite" {
		if err := verifySQLite(filepath.Join(dir, wantDatabase)); err != nil {
			return fmt.Errorf("SQLite integrity verification: %w", err)
		}
	} else if m.Database == "mysql" {
		if _, err := scanMySQLDump(filepath.Join(dir, wantDatabase), nil, nil); err != nil {
			return fmt.Errorf("MySQL dump verification: %w", err)
		}
	} else {
		cmd := exec.CommandContext(context.Background(), "pg_restore", "--list", filepath.Join(dir, wantDatabase))
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("PostgreSQL archive verification: %w", err)
		}
	}
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == dir || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "manifest.json" {
			return nil
		}
		if _, ok := expected[rel]; !ok {
			return fmt.Errorf("unrecorded backup file %s", rel)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return nil
}
