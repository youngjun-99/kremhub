package store

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/go-sql-driver/mysql"
)

// migrations/*.sql is portable DDL for PostgreSQL and SQLite. MySQL cannot
// run it unchanged (TEXT keys, partial indexes, TIMESTAMP WITH TIME ZONE),
// so migrations/mysql holds a MySQL form of every file under the same name.
// Both sets record the same versions, and TestMySQLMigrationsMirrorPortableOnes
// keeps them in step.
//
//go:embed migrations/*.sql migrations/mysql/*.sql
var migrationFS embed.FS

func (s *Store) migrationDir() string {
	if s.dialect == MySQL {
		return "migrations/mysql"
	}
	return "migrations"
}

func (s *Store) schemaMigrationDDL() string {
	if s.dialect == MySQL {
		return `CREATE TABLE IF NOT EXISTS schema_migration (
			version    VARCHAR(255) NOT NULL PRIMARY KEY,
			created_at DATETIME(6) NOT NULL,
			updated_at DATETIME(6) NOT NULL
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin`
	}
	return `CREATE TABLE IF NOT EXISTS schema_migration (
			version    TEXT PRIMARY KEY,
			created_at TIMESTAMP WITH TIME ZONE NOT NULL,
			updated_at TIMESTAMP WITH TIME ZONE NOT NULL
		)`
}

// migrationNames lists the migration files of dir in the order they apply.
func migrationNames(dir string) ([]string, error) {
	entries, err := migrationFS.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

// migrationStatements splits a migration file on `;` and drops the pieces
// that hold only comments, which MySQL rejects as an empty query.
func migrationStatements(raw string) []string {
	var out []string
	for _, stmt := range strings.Split(raw, ";") {
		stmt = strings.TrimSpace(stmt)
		code := false
		for _, line := range strings.Split(stmt, "\n") {
			line = strings.TrimSpace(line)
			if line != "" && !strings.HasPrefix(line, "--") {
				code = true
				break
			}
		}
		if code {
			out = append(out, stmt)
		}
	}
	return out
}

// migrate applies embedded migrations in filename order. Each file may hold
// multiple statements separated by `;`. Applied versions are recorded in
// schema_migration so reruns are no-ops.
func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, s.schemaMigrationDDL()); err != nil {
		return fmt.Errorf("create schema_migration: %w", err)
	}

	dir := s.migrationDir()
	names, err := migrationNames(dir)
	if err != nil {
		return err
	}

	applied := map[string]bool{}
	rows, err := s.db.QueryContext(ctx, `SELECT version FROM schema_migration`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return err
		}
		applied[v] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for _, name := range names {
		if applied[name] {
			continue
		}
		raw, err := migrationFS.ReadFile(dir + "/" + name)
		if err != nil {
			return err
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		// pgx's extended protocol rejects multi-statement Exec — run one at a time.
		for _, stmt := range migrationStatements(string(raw)) {
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				if s.alreadyApplied(err) {
					continue
				}
				tx.Rollback()
				return fmt.Errorf("apply %s: %w\nstatement: %s", name, err, stmt)
			}
		}
		now := utcNow()
		if _, err := tx.ExecContext(ctx, s.rebind(`INSERT INTO schema_migration (version, created_at, updated_at) VALUES (?, ?, ?)`),
			name, now, now); err != nil {
			tx.Rollback()
			return fmt.Errorf("record %s: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit %s: %w", name, err)
		}
	}
	return nil
}

// alreadyApplied reports whether a failed MySQL DDL statement failed only
// because an earlier, interrupted run of the same migration already did its
// work. MySQL commits every DDL statement on its own, so a migration that
// stops halfway keeps its first statements but is not recorded, and the next
// start runs it again from the top. Only the errors that mean "this object
// already exists" are skipped. Data statements in these migrations are safe
// to repeat.
func (s *Store) alreadyApplied(err error) bool {
	if s.dialect != MySQL {
		return false
	}
	var mysqlErr *mysql.MySQLError
	if !errors.As(err, &mysqlErr) {
		return false
	}
	switch mysqlErr.Number {
	case 1050, // ER_TABLE_EXISTS_ERROR
		1060, // ER_DUP_FIELDNAME: column already added
		1061: // ER_DUP_KEYNAME: index already created
		return true
	}
	return false
}
