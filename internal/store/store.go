// Package store is Koll's SQLite access: opening the database, migrating it,
// and the transactions every domain command runs in.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/jonboulle/clockwork"
	"go.uber.org/zap"
	_ "modernc.org/sqlite"
)

// readConns is the size of the read pool. Reads in WAL mode never block the
// writer or each other; a household instance needs only a few.
const readConns = 4

// Store is an open, migrated database: one connection that writes and a small
// pool that only reads.
type Store struct {
	Reader // reads through the read pool
	write  *sql.DB
	read   *sql.DB
	path   string
}

// Options configures Open.
type Options struct {
	// BackupsDir is where the copy taken before migrating goes.
	BackupsDir string
	// Clock names that copy. Defaults to the real clock.
	Clock clockwork.Clock
	// Log reports the copy and each migration. Defaults to no logging.
	Log *zap.Logger
	// NoMigrate refuses a database at any schema version but this binary's
	// instead of migrating it, for a tool that runs beside a live server and
	// must not change the schema under it.
	NoMigrate bool
}

func (o Options) withDefaults() Options {
	if o.Clock == nil {
		o.Clock = clockwork.NewRealClock()
	}
	if o.Log == nil {
		o.Log = zap.NewNop()
	}
	return o
}

// Open opens (or creates) the database at path and brings it to
// SchemaVersion, refusing a database written by a newer binary.
func Open(ctx context.Context, path string, opts Options) (*Store, error) {
	return open(ctx, path, opts, migrations)
}

// open is Open with the migrations to run given, so tests can run their own.
func open(ctx context.Context, path string, opts Options, list []Migration) (*Store, error) {
	opts = opts.withDefaults()
	write, err := openSQL(writeDSN(path), 1)
	if err != nil {
		return nil, err
	}
	if err := migrateDB(ctx, write, path, opts, list); err != nil {
		_ = write.Close()
		return nil, err
	}
	// Opened only after migrating, so no read ever sees the old schema.
	read, err := openSQL(readDSN(path), readConns)
	if err != nil {
		_ = write.Close()
		return nil, err
	}
	return &Store{Reader: Reader{q: read}, write: write, read: read, path: path}, nil
}

// Close closes both pools.
func (s *Store) Close() error {
	return errors.Join(s.write.Close(), s.read.Close())
}

// SchemaVersion is the schema version recorded in the database.
func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	var v int
	if err := s.read.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v); err != nil {
		return 0, fmt.Errorf("read user_version: %w", err)
	}
	return v, nil
}

// Tx is a write transaction. Its methods are the only way the domain layer
// changes the database.
type Tx struct {
	Reader // reads inside the transaction, so they see its own writes
	tx     *sql.Tx
}

// Tx runs fn in one write transaction, started with BEGIN IMMEDIATE so it
// takes the write lock up front: a deferred transaction that reads and then
// writes can fail with SQLITE_BUSY at the write, after doing its work, where
// the busy timeout no longer helps. fn's error rolls everything back.
func (s *Store) Tx(ctx context.Context, fn func(*Tx) error) error {
	sqlTx, err := s.write.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer sqlTx.Rollback() //nolint:errcheck // a no-op after Commit
	if err := fn(&Tx{Reader: Reader{q: sqlTx}, tx: sqlTx}); err != nil {
		return err
	}
	if err := sqlTx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// querier is what both a pool and a transaction can run reads on.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Reader holds the queries that run the same on the read pool (Store) and in
// a write transaction (Tx), so a command and a query share one definition.
type Reader struct {
	q querier
}

// ErrNotFound is what a lookup of one row answers when there is none.
var ErrNotFound = errors.New("store: not found")

// pragmas are carried in the DSN, not executed after sql.Open, because they
// are per-connection settings and a pool may dial a replacement connection at
// any time; one dialled without them would run with foreign keys off.
var pragmas = []string{
	"journal_mode(WAL)",   // readers do not block the writer
	"synchronous(NORMAL)", // safe with WAL; faster than FULL
	"foreign_keys(1)",
	"busy_timeout(5000)", // wait up to 5s for a lock before SQLITE_BUSY
}

// dsn renders path as a SQLite URI filename. '?', '#' and '%' are escaped so a
// path containing them is not read as the start of the query or an escape.
func dsn(path string, extra ...string) string {
	params := make([]string, 0, len(pragmas)+len(extra))
	for _, p := range pragmas {
		params = append(params, "_pragma="+p)
	}
	params = append(params, extra...)
	return "file:" + escapePath(path) + "?" + strings.Join(params, "&")
}

func escapePath(path string) string {
	return strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(path)
}

func writeDSN(path string) string { return dsn(path, "_txlock=immediate") }

// readDSN makes the read pool unable to write, so a write that slips past the
// one write connection fails instead of competing with it for the lock.
func readDSN(path string) string { return dsn(path, "_pragma=query_only(1)") }

func openSQL(dsn string, conns int) (*sql.DB, error) {
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(conns)
	// Nothing dials until something asks, so a bad pragma or an unreadable
	// file would otherwise surface at the first request instead of at startup.
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	return db, nil
}
