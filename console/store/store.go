// Package store provides the persistence layer for the kremistry console and
// the kremistry auth backend. It speaks PostgreSQL or MySQL when
// KREMISTRY_DATABASE_URL is set (a mysql:// URL selects MySQL) and falls back to
// a local SQLite file otherwise, so a docker-compose without a database
// server still works out of the box.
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
	"github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	"github.com/distribution/distribution/v3/internal/legacyenv"
)

// Dialect identifies the SQL dialect the store is speaking.
type Dialect string

const (
	Postgres Dialect = "postgres"
	MySQL    Dialect = "mysql"
	SQLite   Dialect = "sqlite"
)

const (
	// EnvDatabaseURL selects a database server when set: MySQL for a
	// mysql://user:pw@host:3306/db URL, PostgreSQL for anything else
	// (e.g. postgres://user:pw@host/db).
	// The KREMISTRY_ prefix is deliberate: REGISTRY_* env vars are consumed by the
	// distribution configuration parser and would log noisy warnings.
	EnvDatabaseURL = "KREMISTRY_DATABASE_URL"
	// EnvSQLitePath overrides the sqlite fallback location.
	EnvSQLitePath = "KREMISTRY_SQLITE_PATH"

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
// on first use based on KREMISTRY_DATABASE_URL / KREMISTRY_SQLITE_PATH.
func Default() (*Store, error) {
	defaultOnce.Do(func() {
		if url := legacyenv.Getenv(EnvDatabaseURL); url != "" {
			defaultStore, defaultErr = Open(context.Background(), DialectForURL(url), url)
			return
		}
		path := legacyenv.Getenv(EnvSQLitePath)
		if path == "" {
			path = defaultSQLitePath
		}
		defaultStore, defaultErr = Open(context.Background(), SQLite, path)
	})
	return defaultStore, defaultErr
}

// DialectForURL reports which server dialect a KREMISTRY_DATABASE_URL value
// selects: MySQL for a mysql:// URL, PostgreSQL for anything else, which keeps
// every value accepted before MySQL support (including libpq keyword DSNs).
func DialectForURL(databaseURL string) Dialect {
	scheme, _, ok := strings.Cut(databaseURL, "://")
	if ok && strings.EqualFold(scheme, "mysql") {
		return MySQL
	}
	return Postgres
}

// Open opens a store against the given dialect and runs pending migrations.
// dsn is a connection URL for postgres or mysql, or a file path for sqlite.
func Open(ctx context.Context, dialect Dialect, dsn string) (*Store, error) {
	var (
		db  *sql.DB
		err error
	)
	switch dialect {
	case Postgres:
		db, err = sql.Open("pgx", dsn)
	case MySQL:
		cfg, cfgErr := MySQLConfig(dsn)
		if cfgErr != nil {
			return nil, cfgErr
		}
		connector, connErr := mysql.NewConnector(cfg)
		if connErr != nil {
			return nil, fmt.Errorf("store: open mysql: %w", connErr)
		}
		db = sql.OpenDB(connector)
		// The server drops connections idle past wait_timeout. Recycling them
		// well before that keeps the pool from handing out dead ones.
		db.SetConnMaxLifetime(3 * time.Minute)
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
// package are always written with `?` and sequential arguments, which MySQL
// and SQLite take as they are.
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

// beginTx starts a transaction, adjusting opts where a dialect would give
// the requested isolation a different cost.
func (s *Store) beginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error) {
	if s.dialect == MySQL && opts != nil && opts.ReadOnly && opts.Isolation == sql.LevelSerializable {
		// InnoDB's SERIALIZABLE turns every read into a shared lock, which
		// would make credential lookups on the auth path wait behind writers.
		// A read-only transaction only needs one consistent snapshot, and
		// InnoDB's REPEATABLE READ reads from exactly that.
		opts = &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead}
	}
	return s.db.BeginTx(ctx, opts)
}

// upsert completes an `INSERT ... VALUES (...)` so that a row colliding on
// the conflict columns is updated with set instead. set refers to the
// incoming row as excluded.<column>, which MySQL reads through a row alias
// of the same name (MySQL 8.0.19 or later).
//
// Two MySQL rules shape what callers may pass. MySQL updates on a collision
// with any unique key, so conflict must be the table's only one. MySQL also
// applies the assignments left to right, each seeing the ones before it, so
// set must assign a column only after every expression that reads its old
// value.
func (s *Store) upsert(conflict, set string) string {
	if s.dialect == MySQL {
		return ` AS excluded ON DUPLICATE KEY UPDATE ` + set
	}
	return ` ON CONFLICT (` + conflict + `) DO UPDATE SET ` + set
}

// Timestamps are TIMESTAMP WITH TIME ZONE columns (DATETIME(6) on MySQL).
// pgx maps them natively, and the MySQL session runs in UTC and parses them
// into time.Time; modernc/sqlite stores whatever string format the driver
// emits. All values are normalized to UTC before binding so string
// comparisons in SQLite stay correct, and reads go through timestamp{}
// which parses both shapes.

func utcNow() time.Time { return time.Now().UTC() }

func nullTime(t *time.Time) sql.NullTime {
	if t == nil {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: t.UTC(), Valid: true}
}

// timestamp scans a TIMESTAMP WITH TIME ZONE column from any driver:
// pgx and go-sql-driver/mysql yield time.Time, modernc/sqlite yields a
// formatted string.
type timestamp struct {
	t     time.Time
	valid bool
}

var sqliteTimeFormats = []string{
	"2006-01-02 15:04:05.999999999 -0700 MST", // modernc/sqlite default (Go time.Time.String())
	time.RFC3339Nano,
	"2006-01-02 15:04:05.999999999-07:00",
	"2006-01-02 15:04:05.999999999Z07:00",
	"2006-01-02 15:04:05.999999999",
}

func (x *timestamp) Scan(v any) error {
	x.t, x.valid = time.Time{}, false
	switch v := v.(type) {
	case nil:
		return nil
	case time.Time:
		x.t, x.valid = v.UTC(), true
		return nil
	case []byte:
		return x.parse(string(v))
	case string:
		return x.parse(v)
	default:
		return fmt.Errorf("store: cannot scan %T into timestamp", v)
	}
}

func (x *timestamp) parse(s string) error {
	for _, layout := range sqliteTimeFormats {
		if t, err := time.Parse(layout, s); err == nil {
			x.t, x.valid = t.UTC(), true
			return nil
		}
	}
	return fmt.Errorf("store: unrecognized timestamp %q", s)
}

func (x *timestamp) Time() time.Time { return x.t }

func (x *timestamp) Ptr() *time.Time {
	if !x.valid {
		return nil
	}
	t := x.t
	return &t
}
