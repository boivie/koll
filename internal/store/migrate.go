package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"go.uber.org/zap"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// migration moves a database from version-1 to version.
type migration struct {
	version int
	name    string
	sql     string
}

// migrationName is NNNN_what_it_does.sql.
var migrationName = regexp.MustCompile(`^(\d{4})_([a-z0-9_]+)\.sql$`)

func embeddedMigrations() ([]migration, error) {
	sub, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return nil, err
	}
	return loadMigrations(sub)
}

// SchemaVersion is the version a database is at once every embedded migration
// has run.
func SchemaVersion() int {
	list, err := embeddedMigrations()
	if err != nil {
		// The files are compiled in; a broken name is caught by the tests.
		panic(err)
	}
	return latestVersion(list)
}

// loadMigrations reads every .sql file in fsys's root. Versions must count up
// by one from 1, so a missing or doubled number is caught before anything
// runs rather than leaving a database between two shapes.
func loadMigrations(fsys fs.FS) ([]migration, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	var list []migration
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		m := migrationName.FindStringSubmatch(e.Name())
		if m == nil {
			return nil, fmt.Errorf("migration %q: want a name like 0001_init.sql", e.Name())
		}
		body, err := fs.ReadFile(fsys, e.Name())
		if err != nil {
			return nil, err
		}
		v, _ := strconv.Atoi(m[1])
		list = append(list, migration{version: v, name: m[2], sql: string(body)})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].version < list[j].version })
	for i, m := range list {
		if m.version != i+1 {
			return nil, fmt.Errorf("migration %04d_%s: versions must count up by one from 0001, want %04d", m.version, m.name, i+1)
		}
	}
	if len(list) == 0 {
		return nil, errors.New("no migrations")
	}
	return list, nil
}

func latestVersion(list []migration) int { return list[len(list)-1].version }

// migrateDB runs migrate on the pool's one connection.
func migrateDB(ctx context.Context, db *sql.DB, path string, opts Options, list []migration) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("open sqlite at %q: %w", path, err)
	}
	defer conn.Close() //nolint:errcheck
	return migrate(ctx, conn, path, opts, list)
}

// migrate brings the database to latestVersion(list), or refuses it:
//
//   - at the latest version: nothing to do.
//   - newer than the latest: refused, since migrations only go forward and
//     this binary does not know the newer schema.
//   - version 0 with no tables: a new database; every migration runs, and
//     there is nothing worth copying first.
//   - version 0 with tables: not a Koll database; refused.
//   - older: a copy is taken into the backups directory (keeping the newest
//     keepCopies), then each pending migration runs in its own transaction.
func migrate(ctx context.Context, conn *sql.Conn, path string, opts Options, list []migration) error {
	latest := latestVersion(list)
	var current int
	if err := conn.QueryRowContext(ctx, "PRAGMA user_version").Scan(&current); err != nil {
		return fmt.Errorf("read user_version: %w", err)
	}

	switch {
	case current == latest:
		return nil
	case opts.NoMigrate:
		return fmt.Errorf("the database %s has schema version %d, but this binary's is %d: "+
			"start koll serve with this binary first, so it migrates the database", path, current, latest)
	case current > latest:
		return fmt.Errorf("the database %s has schema version %d, newer than %d, the newest this binary knows: "+
			"run the newer koll that wrote it, or put back a copy from %s and run the koll that wrote that",
			path, current, latest, opts.BackupsDir)
	case current == 0:
		var tables int
		if err := conn.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`,
		).Scan(&tables); err != nil {
			return fmt.Errorf("look for tables: %w", err)
		}
		if tables > 0 {
			return fmt.Errorf("the database %s has tables but no schema version: it is not a Koll database", path)
		}
	default:
		copyPath, err := preMigrationCopy(ctx, conn, opts, current)
		if err != nil {
			return fmt.Errorf("copy the database before migrating from schema version %d: %w", current, err)
		}
		opts.Log.Info("copied the database before migrating",
			zap.String("copy", copyPath), zap.Int("from", current), zap.Int("to", latest))
	}

	for _, m := range list[current:] {
		if err := runMigration(ctx, conn, m); err != nil {
			return fmt.Errorf("migration %04d_%s: %w; the database is still at schema version %d",
				m.version, m.name, err, m.version-1)
		}
		opts.Log.Info("migrated the database", zap.Int("version", m.version), zap.String("migration", m.name))
	}
	return nil
}

// runMigration runs m and stamps its version in one transaction, so the
// database is at m.version-1 or m.version and never in between.
func runMigration(ctx context.Context, conn *sql.Conn, m migration) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	if _, err := tx.ExecContext(ctx, m.sql); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", m.version)); err != nil {
		return fmt.Errorf("record schema version: %w", err)
	}
	return tx.Commit()
}

// keepCopies is how many pre-migration copies are kept in the backups
// directory: enough to step back over a couple of upgrades without the copies
// growing forever on an instance nobody looks after.
const keepCopies = 3

// copyTimeLayout names a copy by when it was taken; it sorts as text in time
// order and has no characters a file system objects to.
const copyTimeLayout = "20060102T150405Z"

var copyName = regexp.MustCompile(`^koll-v\d+-(\d{8}T\d{6}Z)\.db$`)

// preMigrationCopy writes the database as it is to
// <backups>/koll-v<version>-<time>.db with VACUUM INTO, then deletes all but
// the newest keepCopies copies. Going back after an upgrade is: stop the
// server, put the copy in place of koll.db, run the binary that wrote it.
//
// The copy is written under a temporary name and renamed into place, so an
// interrupted VACUUM never leaves a half-written file under a name someone
// would restore from.
func preMigrationCopy(ctx context.Context, conn *sql.Conn, opts Options, version int) (string, error) {
	if err := os.MkdirAll(opts.BackupsDir, 0o700); err != nil {
		return "", err
	}
	name := fmt.Sprintf("koll-v%d-%s.db", version, opts.Clock.Now().UTC().Format(copyTimeLayout))
	dest := filepath.Join(opts.BackupsDir, name)
	tmp := dest + ".tmp"
	if err := os.Remove(tmp); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if _, err := conn.ExecContext(ctx, "VACUUM INTO ?", tmp); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("VACUUM INTO %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if err := pruneCopies(opts.BackupsDir, keepCopies); err != nil {
		return "", fmt.Errorf("prune older copies: %w", err)
	}
	return dest, nil
}

// pruneCopies deletes every pre-migration copy in dir but the newest keep.
// Files whose names are not a copy's are someone else's and left alone.
func pruneCopies(dir string, keep int) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	type copyFile struct{ name, at string }
	var copies []copyFile
	for _, e := range entries {
		if m := copyName.FindStringSubmatch(e.Name()); m != nil && !e.IsDir() {
			copies = append(copies, copyFile{e.Name(), m[1]})
		}
	}
	sort.Slice(copies, func(i, j int) bool {
		if copies[i].at != copies[j].at {
			return copies[i].at > copies[j].at
		}
		return strings.Compare(copies[i].name, copies[j].name) > 0
	})
	for i := keep; i < len(copies); i++ {
		if err := os.Remove(filepath.Join(dir, copies[i].name)); err != nil {
			return err
		}
	}
	return nil
}
