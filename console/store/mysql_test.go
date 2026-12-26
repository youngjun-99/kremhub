package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
)

// EnvMySQLAdminURL names a mysql:// URL (any database in the path) whose
// user may create and drop databases. When it is set, testStore runs every
// store test against a fresh MySQL database of its own instead of SQLite,
// and the MySQL-only tests below stop skipping:
//
//	KREMHUB_TEST_MYSQL_ADMIN_URL=mysql://root:root@127.0.0.1:3306/mysql go test ./console/store/
const EnvMySQLAdminURL = "KREMHUB_TEST_MYSQL_ADMIN_URL"

// freshMySQLURL creates an empty database on the EnvMySQLAdminURL server,
// drops it when the test ends, and returns a URL for it.
func freshMySQLURL(t testing.TB) string {
	t.Helper()
	admin := os.Getenv(EnvMySQLAdminURL)
	if admin == "" {
		t.Skip(EnvMySQLAdminURL + " is not set")
	}
	cfg, err := MySQLConfig(admin)
	if err != nil {
		t.Fatal(err)
	}
	cfg.DBName = ""
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		t.Fatal(err)
	}
	db := sql.OpenDB(connector)
	suffix := make([]byte, 6)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatal(err)
	}
	name := "kremhub_test_" + hex.EncodeToString(suffix)
	if _, err := db.Exec("CREATE DATABASE " + name); err != nil {
		db.Close()
		t.Fatalf("create MySQL test database: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec("DROP DATABASE IF EXISTS " + name); err != nil {
			t.Errorf("drop MySQL test database %s: %v", name, err)
		}
		db.Close()
	})
	u, err := url.Parse(admin)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	return u.String()
}

// openRawDB opens dsn without running migrations, the way the store's own
// sessions are configured.
func openRawDB(t testing.TB, dialect Dialect, dsn string) *sql.DB {
	t.Helper()
	var (
		db  *sql.DB
		err error
	)
	switch dialect {
	case MySQL:
		cfg, cfgErr := MySQLConfig(dsn)
		if cfgErr != nil {
			t.Fatal(cfgErr)
		}
		connector, connErr := mysql.NewConnector(cfg)
		if connErr != nil {
			t.Fatal(connErr)
		}
		db = sql.OpenDB(connector)
	case Postgres:
		db, err = sql.Open("pgx", dsn)
	default:
		db, err = sql.Open("sqlite", dsn)
	}
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func TestDialectForURL(t *testing.T) {
	for _, tc := range []struct {
		url  string
		want Dialect
	}{
		{"mysql://u:p@db:3306/kremhub", MySQL},
		{"MySQL://u:p@db/kremhub", MySQL},
		{"postgres://u:p@db/kremhub", Postgres},
		{"postgresql://u:p@db/kremhub", Postgres},
		{"host=db user=u dbname=kremhub", Postgres},
	} {
		if got := DialectForURL(tc.url); got != tc.want {
			t.Errorf("DialectForURL(%q)=%s want %s", tc.url, got, tc.want)
		}
	}
}

func TestMySQLConfig(t *testing.T) {
	cfg, err := MySQLConfig("mysql://dot%40gan:p%2Fw%3Ad@db.internal/kremhub?tls=skip-verify&timeout=5s&parseTime=false&innodb_lock_wait_timeout=7")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.User != "dot@gan" || cfg.Passwd != "p/w:d" || cfg.Addr != "db.internal:3306" || cfg.DBName != "kremhub" || cfg.Net != "tcp" {
		t.Fatalf("connection fields = %+v", cfg)
	}
	if cfg.TLSConfig != "skip-verify" || cfg.Timeout != 5*time.Second {
		t.Fatalf("driver options not kept: tls=%q timeout=%v", cfg.TLSConfig, cfg.Timeout)
	}
	if !cfg.ParseTime || cfg.Loc != time.UTC || !cfg.ClientFoundRows {
		t.Fatalf("required options not forced: parseTime=%t loc=%v foundRows=%t", cfg.ParseTime, cfg.Loc, cfg.ClientFoundRows)
	}
	if cfg.Params["innodb_lock_wait_timeout"] != "7" || cfg.Params["time_zone"] != "'+00:00'" ||
		!strings.Contains(cfg.Params["sql_mode"], "ANSI_QUOTES") {
		t.Fatalf("session variables = %v", cfg.Params)
	}
	for _, bad := range []string{
		"postgres://u:p@db/kremhub",
		"mysql://u:secret@db",
		"mysql://u:secret@db/a/b",
		"mysql://u:secret@/kremhub",
		"mysql://u:secret@db/kremhub?tls=no-such-config",
		"mysql://u:secret@db:port/kremhub",
	} {
		_, err := MySQLConfig(bad)
		if err == nil {
			t.Errorf("MySQLConfig(%q) accepted", bad)
			continue
		}
		if strings.Contains(err.Error(), "secret") {
			t.Errorf("MySQLConfig(%q) error leaks the password: %v", bad, err)
		}
	}
}

func TestMySQLMigrationsMirrorPortableOnes(t *testing.T) {
	portable, err := migrationNames("migrations")
	if err != nil {
		t.Fatal(err)
	}
	mysqlNames, err := migrationNames("migrations/mysql")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(portable, "\n") != strings.Join(mysqlNames, "\n") {
		t.Fatalf("migrations/mysql must hold a MySQL form of every portable migration under the same name\nportable: %v\nmysql:    %v", portable, mysqlNames)
	}
}

func TestMigrationStatementsSkipCommentOnlyPieces(t *testing.T) {
	got := migrationStatements("-- header\nCREATE TABLE a (x INT);\n-- trailing note\n;\n  \n-- lead\nUPDATE a SET x = 1;\n-- end\n")
	want := []string{"-- header\nCREATE TABLE a (x INT)", "-- lead\nUPDATE a SET x = 1"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("statements=%q want %q", got, want)
	}
}

// TestMySQLMigrationResumesAfterInterruption replays what a crash midway
// through a migration leaves behind on MySQL: the DDL before the crash is
// committed but the version is not recorded.
func TestMySQLMigrationResumesAfterInterruption(t *testing.T) {
	dsn := freshMySQLURL(t)
	ctx := context.Background()
	s, err := Open(ctx, MySQL, dsn)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	db := openRawDB(t, MySQL, dsn)
	defer db.Close()
	for _, version := range []string{"0008_roles_robots_audit.sql", "0010_repository_quota.sql", "0011_guest_registration.sql"} {
		if _, err := db.ExecContext(ctx, `DELETE FROM schema_migration WHERE version = ?`, version); err != nil {
			t.Fatal(err)
		}
	}
	s, err = Open(ctx, MySQL, dsn)
	if err != nil {
		t.Fatalf("rerun partially applied migrations: %v", err)
	}
	defer s.Close()
	var versions int
	if err := s.queryRow(ctx, `SELECT COUNT(*) FROM schema_migration`).Scan(&versions); err != nil {
		t.Fatal(err)
	}
	names, _ := migrationNames("migrations/mysql")
	if versions != len(names) {
		t.Fatalf("recorded versions=%d want %d", versions, len(names))
	}
}

func TestMySQLSchemaCollationAndKeyLimits(t *testing.T) {
	s := mysqlStore(t)
	ctx := context.Background()
	rows, err := s.query(ctx, `SELECT table_name, table_collation FROM information_schema.tables WHERE table_schema = DATABASE()`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	tables := 0
	for rows.Next() {
		var table, collation string
		if err := rows.Scan(&table, &collation); err != nil {
			t.Fatal(err)
		}
		tables++
		if collation != "utf8mb4_0900_bin" {
			t.Errorf("%s collation=%s want utf8mb4_0900_bin", table, collation)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if tables != 22 {
		t.Fatalf("MySQL schema has %d tables, want 22", tables)
	}

	// Tags differ by case and must not collide (MySQL's default collation
	// would compare them equal).
	now := time.Now().UTC()
	for _, tag := range []string{"v1", "V1", "v1 "} {
		if err := s.RecordManifestPush(ctx, "org/app", tag, "sha256:"+strings.TrimSpace(strings.ToLower(tag)), now); err != nil {
			t.Fatalf("push %q: %v", tag, err)
		}
	}
	states, err := s.ListRegistryTagStates(ctx, "org/app")
	if err != nil || len(states) != 3 {
		t.Fatalf("tag states=%d,%v want 3 distinct tags", len(states), err)
	}

	// Longest values the console accepts fit their columns.
	long := strings.Repeat("a", 255)
	if err := s.SetRepoPolicy(ctx, long, 3); err != nil {
		t.Fatalf("255-character repository: %v", err)
	}
	glob := strings.Repeat("g", 512)
	if err := s.CreateTagImmutabilityRule(ctx, &TagImmutabilityRule{RepositoryGlob: glob, TagGlob: glob}); err != nil {
		t.Fatalf("512-character globs: %v", err)
	}
	// Strict mode refuses what does not fit instead of truncating it.
	if err := s.SetRepoPolicy(ctx, long+"a", 3); err == nil {
		t.Fatal("256-character repository was stored")
	}
	// Audit events keep whatever a client sent.
	actor := strings.Repeat("x", 4096)
	if err := s.CreateAuditLog(ctx, &AuditLog{Source: AuditSourceRegistry, Actor: actor, Action: "login"}); err != nil {
		t.Fatalf("long audit actor: %v", err)
	}
	logs, err := s.ListAuditLogs(ctx, AuditLogFilter{Actor: actor})
	if err != nil || len(logs) != 1 {
		t.Fatalf("audit lookup by long actor=%d,%v", len(logs), err)
	}
}

func TestMySQLRobotNameUniqueOnlyAmongRobots(t *testing.T) {
	s := mysqlStore(t)
	ctx := context.Background()
	for _, c := range []*RegistryCredential{
		{Username: "secret-a", Name: "shared", PasswordHash: "h"},
		{Username: "secret-b", Name: "shared", PasswordHash: "h"},
		{Username: "robot$shared", Name: "shared", CredentialType: "robot", PasswordHash: "h"},
	} {
		if err := s.CreateCredential(ctx, c); err != nil {
			t.Fatalf("create %s: %v", c.Username, err)
		}
	}
	if err := s.CreateCredential(ctx, &RegistryCredential{Username: "robot$shared2", Name: "shared", CredentialType: "robot", PasswordHash: "h"}); err == nil {
		t.Fatal("second robot with the same name accepted")
	}
}

func TestMySQLTimestampsRoundTripInUTC(t *testing.T) {
	s := mysqlStore(t)
	ctx := context.Background()
	seoul := time.FixedZone("KST", 9*60*60)
	expires := time.Date(2099, 12, 31, 23, 59, 59, 123456789, seoul)
	sess := &ConsoleSession{UserID: "u", ExpiresAt: expires}
	if err := s.CreateSession(ctx, sess); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetSession(ctx, sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	if want := expires.UTC().Truncate(time.Microsecond); !got.ExpiresAt.Equal(want) || got.ExpiresAt.Location() != time.UTC {
		t.Fatalf("expires_at=%v want %v (UTC, microseconds)", got.ExpiresAt, want)
	}
}

// TestMySQLConcurrentPushesToOneRepository stands in for several kremhub
// processes sharing one database, each recording a push to the same
// repository at once. InnoDB aborts some of these transactions as
// deadlocks, and retryConflicts has to absorb that.
func TestMySQLConcurrentPushesToOneRepository(t *testing.T) {
	s := mysqlStore(t)
	ctx := context.Background()
	const pushes = 6
	start := make(chan struct{})
	errs := make(chan error, pushes)
	var wg sync.WaitGroup
	for i := 0; i < pushes; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			errs <- s.RecordManifestPush(ctx, "org/busy", fmt.Sprintf("t%02d", i), "sha256:same", time.Now().UTC())
		}(i)
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent push: %v", err)
		}
	}
	states, err := s.ListRegistryTagStates(ctx, "org/busy")
	if err != nil || len(states) != pushes {
		t.Fatalf("tag states=%d,%v want %d", len(states), err, pushes)
	}
}

func TestMySQLRepositoryQuotaSerializesConcurrentCommits(t *testing.T) {
	s := mysqlStore(t)
	ctx := context.Background()
	if err := s.SetRepositoryQuota(ctx, "quota/concurrent", 100, nil); err != nil {
		t.Fatal(err)
	}
	type result struct {
		reservation *QuotaReservation
		err         error
	}
	start := make(chan struct{})
	results := make(chan result, 2)
	for i := 0; i < 2; i++ {
		go func(i int) {
			<-start
			reservation, err := s.ReserveQuotaBlob(ctx, "quota/concurrent", fmt.Sprintf("sha256:%d", i), fmt.Sprintf("upload-%d", i), 60)
			results <- result{reservation, err}
		}(i)
	}
	close(start)
	var succeeded, denied int
	for i := 0; i < 2; i++ {
		r := <-results
		var exceeded *QuotaExceededError
		switch {
		case r.err == nil:
			succeeded++
			if err := s.FinalizeQuotaReservation(ctx, r.reservation); err != nil {
				t.Fatal(err)
			}
		case errors.As(r.err, &exceeded) && exceeded.CurrentBytes == 60:
			denied++
		default:
			t.Fatalf("unexpected concurrent error=%v", r.err)
		}
	}
	if succeeded != 1 || denied != 1 {
		t.Fatalf("succeeded=%d denied=%d", succeeded, denied)
	}
	// Finalizing a blob the repository already holds must not count it twice.
	again, err := s.ReserveQuotaBlob(ctx, "quota/concurrent", "sha256:0", "upload-again", 0)
	if err != nil {
		t.Fatal(err)
	}
	if again != nil {
		if err := s.FinalizeQuotaReservation(ctx, again); err != nil {
			t.Fatal(err)
		}
	}
	quota, err := s.GetRepositoryQuota(ctx, "quota/concurrent")
	if err != nil || quota.UsedBytes != 60 || quota.ReservedBytes != 0 {
		t.Fatalf("quota=%+v,%v", quota, err)
	}
}

// mysqlStore opens a migrated store on a fresh MySQL database, skipping the
// test when EnvMySQLAdminURL is unset.
func mysqlStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), MySQL, freshMySQLURL(t))
	if err != nil {
		t.Fatalf("open mysql store: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestMySQLForgetRepository(t *testing.T) {
	s, ctx := mysqlStore(t), context.Background()
	for _, repo := range []string{"team", "team/app"} {
		for _, err := range []error{
			s.RecordManifestPush(ctx, repo, "v1", "sha256:a", time.Now()),
			s.SetRepoPolicy(ctx, repo, 7),
			s.SetRepositoryQuota(ctx, repo, 100, map[string]int64{"sha256:a": 40}),
		} {
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := s.ForgetRepository(ctx, "team"); err != nil {
		t.Fatal(err)
	}
	for repo, want := range map[string]int{"team": 0, "team/app": 1} {
		states, err := s.ListRegistryTagStates(ctx, repo)
		if err != nil || len(states) != want {
			t.Errorf("%s: tag states %v %v, want %d", repo, states, err, want)
		}
		if _, err := s.GetRepoPolicy(ctx, repo); (err == nil) != (want == 1) {
			t.Errorf("%s: image limit: %v", repo, err)
		}
		quota, err := s.GetRepositoryQuota(ctx, repo)
		if err != nil || quota.LimitBytes != 100 || quota.UsedBytes != int64(40*want) {
			t.Errorf("%s: quota %+v %v", repo, quota, err)
		}
	}
}
