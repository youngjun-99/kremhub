package store

import (
	"context"
	"errors"
	"math/rand/v2"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
)

// mysqlSQLMode is forced on every MySQL session so the server behaves the
// same whatever its configured default:
//   - TRADITIONAL rejects values that do not fit a column instead of
//     truncating them, as PostgreSQL does.
//   - ANSI_QUOTES makes "identifier" quoting mean the same as on PostgreSQL
//     and SQLite, so a column named after a MySQL keyword ("key") can be
//     quoted the same way in every dialect.
const mysqlSQLMode = "TRADITIONAL,ONLY_FULL_GROUP_BY,ANSI_QUOTES"

var errMySQLURL = errors.New("store: KREMISTRY_DATABASE_URL must look like mysql://user:password@host:3306/database")

// MySQLConfig turns a mysql://user:password@host:port/database?option=value
// URL into a driver configuration. Query options are go-sql-driver/mysql DSN
// parameters (tls, timeout, ...) or session variables. The options the store
// depends on are always overridden: times are parsed and sent in UTC with
// microsecond precision, sql_mode and time_zone are pinned, and UPDATE
// reports matched rows like PostgreSQL and SQLite do.
func MySQLConfig(databaseURL string) (*mysql.Config, error) {
	// url.Parse errors quote the input, password included, so they are
	// never returned.
	u, err := url.Parse(databaseURL)
	if err != nil || !strings.EqualFold(u.Scheme, "mysql") || u.Hostname() == "" || u.Opaque != "" {
		return nil, errMySQLURL
	}
	database, err := url.PathUnescape(strings.TrimPrefix(u.EscapedPath(), "/"))
	if err != nil || database == "" || strings.Contains(database, "/") {
		return nil, errMySQLURL
	}
	port := u.Port()
	if port == "" {
		port = "3306"
	}
	// ParseDSN validates the query options. The address, user and password
	// are set on the result instead of being spliced into the DSN string,
	// where characters such as '@' or '/' would change its meaning.
	cfg, err := mysql.ParseDSN("tcp(" + net.JoinHostPort(u.Hostname(), port) + ")/?" + u.RawQuery)
	if err != nil {
		return nil, errors.New("store: KREMISTRY_DATABASE_URL has an invalid MySQL option: " + err.Error())
	}
	cfg.DBName = database
	if u.User != nil {
		cfg.User = u.User.Username()
		cfg.Passwd, _ = u.User.Password()
	}
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	// Without CLIENT_FOUND_ROWS, an UPDATE that leaves a row as it was
	// reports zero rows and would read as ErrNotFound.
	cfg.ClientFoundRows = true
	cfg.MultiStatements = false
	if cfg.Params == nil {
		cfg.Params = map[string]string{}
	}
	cfg.Params["sql_mode"] = "'" + mysqlSQLMode + "'"
	cfg.Params["time_zone"] = "'+00:00'"
	// DATETIME(6) keeps microseconds and the server rounds anything finer.
	// Truncating first stores what PostgreSQL would.
	if err := cfg.Apply(mysql.TimeTruncate(time.Microsecond)); err != nil {
		return nil, err
	}
	return cfg, nil
}

// maxConflictAttempts bounds retryConflicts.
const maxConflictAttempts = 5

// retryConflicts runs fn, a function that runs one whole transaction, again
// when the database aborted that transaction to resolve a conflict with a
// concurrent one. Pushes that several kremistry processes sharing one database
// record for the same repository at the same moment hit this on the registry
// tag state: InnoDB resolves the gap locks of two SERIALIZABLE inserts as a
// deadlock, and PostgreSQL reports a serialization failure for the same
// overlap. Within one process the retention engine already applies registry
// events one at a time.
func (s *Store) retryConflicts(ctx context.Context, fn func() error) error {
	for attempt := 1; ; attempt++ {
		err := fn()
		if err == nil || attempt == maxConflictAttempts || !isTransactionConflict(err) {
			return err
		}
		// The jitter keeps the transactions that lost from colliding again
		// on the same schedule.
		backoff := time.Duration(attempt)*5*time.Millisecond + rand.N(10*time.Millisecond)
		select {
		case <-ctx.Done():
			return err
		case <-time.After(backoff):
		}
	}
}

func isTransactionConflict(err error) bool {
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) {
		return mysqlErr.Number == 1213 // ER_LOCK_DEADLOCK
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "40001" || pgErr.Code == "40P01" // serialization_failure, deadlock_detected
	}
	return false
}
