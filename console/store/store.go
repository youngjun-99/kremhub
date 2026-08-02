// Package store provides the persistence layer for the dotgan console and
// the dotgan auth backend. It speaks PostgreSQL when DOTGAN_DATABASE_URL is
// set and falls back to a local SQLite file otherwise, so a docker-compose
// without postgres still works out of the box.
package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	// database/sql drivers. modernc.org/sqlite is pure Go: the upstream
	// Dockerfile builds with CGO_ENABLED=0, so mattn/go-sqlite3 is not an option.
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

// Dialect identifies the SQL dialect the store is speaking.
type Dialect string

const (
	Postgres Dialect = "postgres"
	SQLite   Dialect = "sqlite"
)

const (
	// EnvDatabaseURL selects postgres when set (e.g. postgres://user:pw@host/db).
	// The DOTGAN_ prefix is deliberate: REGISTRY_* env vars are consumed by the
	// distribution configuration parser and would log noisy warnings.
	EnvDatabaseURL = "DOTGAN_DATABASE_URL"
	// EnvSQLitePath overrides the sqlite fallback location.
	EnvSQLitePath = "DOTGAN_SQLITE_PATH"

	defaultSQLitePath = "/var/lib/registry/console.db"
)

// Store wraps the shared database handle. A single Store instance is shared
// between the registry auth backend and the console API — one binary, one pool.
type Store struct {
	db      *sql.DB
	dialect Dialect
}

var (
	defaultStore *Store
	defaultErr   error
	defaultOnce  sync.Once
)

// Default returns the process-wide store, opening it (and running migrations)
// on first use based on DOTGAN_DATABASE_URL / DOTGAN_SQLITE_PATH.
func Default() (*Store, error) {
	defaultOnce.Do(func() {
		if url := os.Getenv(EnvDatabaseURL); url != "" {
			defaultStore, defaultErr = Open(context.Background(), Postgres, url)
			return
		}
		path := os.Getenv(EnvSQLitePath)
		if path == "" {
			path = defaultSQLitePath
		}
		defaultStore, defaultErr = Open(context.Background(), SQLite, path)
	})
	return defaultStore, defaultErr
}

// Open opens a store against the given dialect and runs pending migrations.
// dsn is a connection URL for postgres, or a file path for sqlite.
func Open(ctx context.Context, dialect Dialect, dsn string) (*Store, error) {
	var (
		db  *sql.DB
		err error
	)
	switch dialect {
	case Postgres:
		db, err = sql.Open("pgx", dsn)
	case SQLite:
		if err := os.MkdirAll(filepath.Dir(dsn), 0o700); err != nil {
			return nil, fmt.Errorf("store: create sqlite dir: %w", err)
		}
		// _pragma via DSN: modernc.org/sqlite applies these per connection.
		db, err = sql.Open("sqlite", "file:"+dsn+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
		if db != nil {
			// SQLite writes must be serialized; a single connection avoids
			// SQLITE_BUSY under concurrent console/auth traffic.
			db.SetMaxOpenConns(1)
		}
	default:
		return nil, fmt.Errorf("store: unknown dialect %q", dialect)
	}
	if err != nil {
		return nil, fmt.Errorf("store: open %s: %w", dialect, err)
	}

	s := &Store{db: db, dialect: dialect}
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		db.Close()
		return nil, fmt.Errorf("store: ping %s: %w", dialect, err)
	}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("store: migrate: %w", err)
	}
	return s, nil
}

// Close closes the underlying pool.
func (s *Store) Close() error { return s.db.Close() }

// Dialect reports which backend the store is using.
func (s *Store) Dialect() Dialect { return s.dialect }

// Ping checks database connectivity (used by /healthz).
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

// rebind converts `?` placeholders to `$N` for postgres. Queries in this
// package are always written with `?` and sequential arguments.
func (s *Store) rebind(query string) string {
	if s.dialect != Postgres {
		return query
	}
	var b strings.Builder
	b.Grow(len(query) + 8)
	n := 0
	for i := 0; i < len(query); i++ {
		if query[i] == '?' {
			n++
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(n))
			continue
		}
		b.WriteByte(query[i])
	}
	return b.String()
}

func (s *Store) exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return s.db.ExecContext(ctx, s.rebind(query), args...)
}

func (s *Store) query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return s.db.QueryContext(ctx, s.rebind(query), args...)
}

func (s *Store) queryRow(ctx context.Context, query string, args ...any) *sql.Row {
	return s.db.QueryRowContext(ctx, s.rebind(query), args...)
}

// Timestamps are stored as unix milliseconds (BIGINT) in both dialects —
// no timezone/format ambiguity between pgx and modernc/sqlite.

func millis(t time.Time) int64 { return t.UnixMilli() }

func millisPtr(t *time.Time) sql.NullInt64 {
	if t == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: t.UnixMilli(), Valid: true}
}

func fromMillis(v int64) time.Time { return time.UnixMilli(v).UTC() }

func fromMillisPtr(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := fromMillis(v.Int64)
	return &t
}
