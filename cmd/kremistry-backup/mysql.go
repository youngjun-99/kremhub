package main

// MySQL backups are a logical dump written by this tool rather than by
// mysqldump, so the image needs no MySQL client and the format is checked
// end to end by verify. A dump is JSON Lines: a header, then for every base
// table its SHOW CREATE TABLE statement followed by its rows, then a
// trailer that counts both. Every value travels as the server's own text
// form (or null), which reproduces the column types the console schema
// uses exactly.

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"

	"github.com/distribution/distribution/v3/console/store"
)

const (
	mysqlDumpFile   = "console.mysql.jsonl"
	mysqlDumpFormat = "kremistry-mysql-dump"
	// legacyMySQLDumpFormat marks dumps written before the project was renamed.
	legacyMySQLDumpFormat = "dotgan-mysql-dump"
	mysqlDumpVersion      = 1

	// Rows are restored in multi-row INSERTs bounded by count and size, far
	// below MySQL's placeholder limit and default max_allowed_packet.
	mysqlInsertBatchRows  = 500
	mysqlInsertBatchBytes = 4 << 20
)

type mysqlDumpRecord struct {
	Kind    string    `json:"kind"` // header, table, row or end
	Format  string    `json:"format,omitempty"`
	Version int       `json:"version,omitempty"`
	Table   string    `json:"table,omitempty"`
	Create  string    `json:"create,omitempty"`
	Columns []string  `json:"columns,omitempty"`
	Values  []*string `json:"values,omitempty"`
	Tables  int       `json:"tables,omitempty"`
	Rows    int64     `json:"rows,omitempty"`
}

type mysqlDumpTable struct {
	Name    string
	Create  string
	Columns []string
}

// openMySQL opens the database a mysql:// KREMISTRY_DATABASE_URL names, with
// the console's session settings but reading times as text.
func openMySQL(databaseURL string) (*sql.DB, error) {
	cfg, err := store.MySQLConfig(databaseURL)
	if err != nil {
		return nil, err
	}
	cfg.ParseTime = false
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, err
	}
	return sql.OpenDB(connector), nil
}

func quoteMySQLIdent(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

func mysqlBaseTables(ctx context.Context, conn *sql.Conn) ([]string, error) {
	rows, err := conn.QueryContext(ctx, `SELECT table_name FROM information_schema.tables
		WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE' ORDER BY table_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tables []string
	for rows.Next() {
		var table string
		if err := rows.Scan(&table); err != nil {
			return nil, err
		}
		tables = append(tables, table)
	}
	return tables, rows.Err()
}

// dumpMySQL writes every base table of the database to path from one
// consistent snapshot.
func dumpMySQL(ctx context.Context, databaseURL, path string) error {
	db, err := openMySQL(databaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `SET SESSION TRANSACTION ISOLATION LEVEL REPEATABLE READ`); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, `START TRANSACTION WITH CONSISTENT SNAPSHOT, READ ONLY`); err != nil {
		return err
	}
	defer conn.ExecContext(context.Background(), `ROLLBACK`)

	var others int
	if err := conn.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type <> 'BASE TABLE') +
		(SELECT COUNT(*) FROM information_schema.triggers WHERE trigger_schema = DATABASE()) +
		(SELECT COUNT(*) FROM information_schema.routines WHERE routine_schema = DATABASE()) +
		(SELECT COUNT(*) FROM information_schema.events WHERE event_schema = DATABASE())`).Scan(&others); err != nil {
		return err
	}
	if others > 0 {
		return errors.New("the database also holds views, triggers, routines or events, which kremistry-backup does not copy; give Kremistry a database of its own")
	}
	tables, err := mysqlBaseTables(ctx, conn)
	if err != nil {
		return err
	}
	if len(tables) == 0 {
		return errors.New("the database has no tables; is KREMISTRY_DATABASE_URL pointing at Kremistry's database?")
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	w := bufio.NewWriterSize(f, 1<<20)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(mysqlDumpRecord{Kind: "header", Format: mysqlDumpFormat, Version: mysqlDumpVersion}); err != nil {
		return err
	}
	var total int64
	for _, table := range tables {
		var name, create string
		if err := conn.QueryRowContext(ctx, `SHOW CREATE TABLE `+quoteMySQLIdent(table)).Scan(&name, &create); err != nil {
			return fmt.Errorf("read definition of %s: %w", table, err)
		}
		n, err := dumpMySQLTable(ctx, conn, enc, table, create)
		if err != nil {
			return fmt.Errorf("dump %s: %w", table, err)
		}
		total += n
	}
	if err := enc.Encode(mysqlDumpRecord{Kind: "end", Tables: len(tables), Rows: total}); err != nil {
		return err
	}
	if err := w.Flush(); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	return f.Close()
}

func dumpMySQLTable(ctx context.Context, conn *sql.Conn, enc *json.Encoder, table, create string) (int64, error) {
	rows, err := conn.QueryContext(ctx, `SELECT * FROM `+quoteMySQLIdent(table))
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return 0, err
	}
	if err := enc.Encode(mysqlDumpRecord{Kind: "table", Table: table, Create: create, Columns: columns}); err != nil {
		return 0, err
	}
	scanned := make([]sql.NullString, len(columns))
	dest := make([]any, len(columns))
	for i := range scanned {
		dest[i] = &scanned[i]
	}
	var n int64
	for rows.Next() {
		if err := rows.Scan(dest...); err != nil {
			return n, err
		}
		values := make([]*string, len(columns))
		for i, v := range scanned {
			if !v.Valid {
				continue
			}
			if !utf8.ValidString(v.String) {
				return n, fmt.Errorf("column %s holds binary data, which the dump format does not carry", columns[i])
			}
			s := v.String
			values[i] = &s
		}
		if err := enc.Encode(mysqlDumpRecord{Kind: "row", Values: values}); err != nil {
			return n, err
		}
		n++
	}
	return n, rows.Err()
}

// scanMySQLDump reads and validates a whole dump, calling onTable for each
// table definition and onRow for each of its rows when they are non-nil.
func scanMySQLDump(path string, onTable func(mysqlDumpTable) error, onRow func(mysqlDumpTable, []*string) error) ([]mysqlDumpTable, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	dec := json.NewDecoder(bufio.NewReaderSize(f, 1<<20))
	dec.DisallowUnknownFields()
	var (
		tables  []mysqlDumpTable
		current *mysqlDumpTable
		rows    int64
		seen    = map[string]bool{}
		header  bool
	)
	for {
		var rec mysqlDumpRecord
		if err := dec.Decode(&rec); err != nil {
			if errors.Is(err, io.EOF) {
				return nil, errors.New("MySQL dump ends without its trailer")
			}
			return nil, fmt.Errorf("MySQL dump is malformed: %w", err)
		}
		if !header {
			if rec.Kind != "header" || (rec.Format != mysqlDumpFormat && rec.Format != legacyMySQLDumpFormat) || rec.Version != mysqlDumpVersion {
				return nil, errors.New("not a kremistry MySQL dump of a supported version")
			}
			header = true
			continue
		}
		switch rec.Kind {
		case "table":
			if rec.Table == "" || rec.Create == "" || len(rec.Columns) == 0 || seen[rec.Table] {
				return nil, fmt.Errorf("MySQL dump has an invalid or repeated table %q", rec.Table)
			}
			seen[rec.Table] = true
			tables = append(tables, mysqlDumpTable{Name: rec.Table, Create: rec.Create, Columns: rec.Columns})
			current = &tables[len(tables)-1]
			if onTable != nil {
				if err := onTable(*current); err != nil {
					return nil, err
				}
			}
		case "row":
			if current == nil || len(rec.Values) != len(current.Columns) {
				return nil, errors.New("MySQL dump has a row that does not match its table")
			}
			rows++
			if onRow != nil {
				if err := onRow(*current, rec.Values); err != nil {
					return nil, err
				}
			}
		case "end":
			if rec.Tables != len(tables) || rec.Rows != rows {
				return nil, fmt.Errorf("MySQL dump trailer counts %d tables and %d rows, found %d and %d", rec.Tables, rec.Rows, len(tables), rows)
			}
			if dec.More() {
				return nil, errors.New("MySQL dump continues after its trailer")
			}
			return tables, nil
		default:
			return nil, fmt.Errorf("MySQL dump has an unknown record %q", rec.Kind)
		}
	}
}

// mysqlRestore holds a connection that has been checked against a dump and
// is ready to replace the database's tables with it.
type mysqlRestore struct {
	db     *sql.DB
	conn   *sql.Conn
	path   string
	tables []mysqlDumpTable
}

// prepareMySQLRestore validates the dump and the target database before any
// storage is touched. The target may hold nothing but the dump's tables:
// a table the backup does not know would survive the restore with data
// from after the backup, and later migrations would build on it.
func prepareMySQLRestore(ctx context.Context, databaseURL, path string) (*mysqlRestore, error) {
	tables, err := scanMySQLDump(path, nil, nil)
	if err != nil {
		return nil, err
	}
	db, err := openMySQL(databaseURL)
	if err != nil {
		return nil, err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		db.Close()
		return nil, err
	}
	r := &mysqlRestore{db: db, conn: conn, path: path, tables: tables}
	existing, err := mysqlBaseTables(ctx, conn)
	if err != nil {
		r.Close()
		return nil, err
	}
	known := map[string]bool{}
	for _, t := range tables {
		known[t.Name] = true
	}
	var extra []string
	for _, name := range existing {
		if !known[name] {
			extra = append(extra, name)
		}
	}
	if len(extra) > 0 {
		r.Close()
		sort.Strings(extra)
		return nil, fmt.Errorf("the target database holds tables the backup does not (%s); restore into an empty database or one that holds only Kremistry's tables", strings.Join(extra, ", "))
	}
	return r, nil
}

func (r *mysqlRestore) Close() {
	r.conn.Close()
	r.db.Close()
}

// apply drops and recreates the dump's tables, then loads every row in one
// transaction. MySQL commits DDL statements on their own, so a failure
// after the first DROP leaves the database partially restored. Running the
// restore again starts over and is the way out.
func (r *mysqlRestore) apply(ctx context.Context) error {
	if _, err := r.conn.ExecContext(ctx, `SET FOREIGN_KEY_CHECKS = 0`); err != nil {
		return err
	}
	for _, t := range r.tables {
		if _, err := r.conn.ExecContext(ctx, `DROP TABLE IF EXISTS `+quoteMySQLIdent(t.Name)); err != nil {
			return fmt.Errorf("drop %s: %w", t.Name, err)
		}
	}
	for _, t := range r.tables {
		if _, err := r.conn.ExecContext(ctx, t.Create); err != nil {
			return fmt.Errorf("create %s: %w", t.Name, err)
		}
	}
	tx, err := r.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	batch := &mysqlInsertBatch{tx: tx}
	if _, err := scanMySQLDump(r.path, func(mysqlDumpTable) error { return batch.flush(ctx) },
		func(t mysqlDumpTable, values []*string) error { return batch.add(ctx, t, values) }); err != nil {
		return err
	}
	if err := batch.flush(ctx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	_, err = r.conn.ExecContext(ctx, `SET FOREIGN_KEY_CHECKS = 1`)
	return err
}

type mysqlInsertBatch struct {
	tx    *sql.Tx
	table mysqlDumpTable
	rows  int
	size  int
	args  []any
}

func (b *mysqlInsertBatch) add(ctx context.Context, t mysqlDumpTable, values []*string) error {
	if b.rows > 0 && b.table.Name != t.Name {
		if err := b.flush(ctx); err != nil {
			return err
		}
	}
	b.table = t
	for _, v := range values {
		if v == nil {
			b.args = append(b.args, nil)
			continue
		}
		b.args = append(b.args, *v)
		b.size += len(*v)
	}
	b.rows++
	if b.rows >= mysqlInsertBatchRows || b.size >= mysqlInsertBatchBytes {
		return b.flush(ctx)
	}
	return nil
}

func (b *mysqlInsertBatch) flush(ctx context.Context) error {
	if b.rows == 0 {
		return nil
	}
	columns := make([]string, len(b.table.Columns))
	for i, c := range b.table.Columns {
		columns[i] = quoteMySQLIdent(c)
	}
	row := "(" + strings.TrimSuffix(strings.Repeat("?,", len(columns)), ",") + ")"
	query := `INSERT INTO ` + quoteMySQLIdent(b.table.Name) + ` (` + strings.Join(columns, ",") + `) VALUES ` +
		strings.TrimSuffix(strings.Repeat(row+",", b.rows), ",")
	if _, err := b.tx.ExecContext(ctx, query, b.args...); err != nil {
		return fmt.Errorf("load %s: %w", b.table.Name, err)
	}
	b.rows, b.size, b.args = 0, 0, b.args[:0]
	return nil
}
