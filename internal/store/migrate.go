package store

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"go.uber.org/zap"
)

// schema is the schema at SchemaVersion, what a new database is created with
// (createFresh). An existing database reaches the same shape through the
// migrations instead, and TestMigratedEqualsFresh holds the two to one result.
//
//go:embed schema.sql
var schema string

// BaselineVersion is the schema version of 0.1.0, the first release, and the
// oldest database Open migrates. testdata/baseline-v1.sql is that schema, as
// the release created it; every migration starts from it.
const BaselineVersion = 1

// Migration moves a database from Version-1 to Version. Exactly one of SQL and
// Go is set.
type Migration struct {
	// Version is the schema version the database is at once this migration
	// has committed: BaselineVersion+1 for the first, one more for each after.
	Version int
	// Name says what the migration does, in a few words; every error from it
	// names it.
	Name string

	// SQL is run as one Exec (several statements are fine) inside the
	// migration's transaction.
	SQL string
	// Go runs inside the migration's transaction, for what SQL cannot express.
	// now is the time the migration runs at, from the store's clock, for rows
	// it writes.
	Go func(ctx context.Context, tx *sql.Tx, now time.Time) error

	// DisableForeignKeys turns foreign-key enforcement off on the migration's
	// connection before its transaction begins and back on after it ends:
	// PRAGMA foreign_keys is a no-op inside a transaction, so the migration
	// cannot do it itself. A table rebuild (create the new table, copy, drop
	// the old one, rename) needs it, or dropping a parent fails on its
	// children's references. PRAGMA foreign_key_check runs before the
	// migration commits, and one that leaves an orphan is rolled back.
	DisableForeignKeys bool
}

// migrations is every schema change since BaselineVersion, in order. Open runs
// the ones a database has not had, each in its own transaction that also
// stamps PRAGMA user_version. A new database runs none of them: it gets
// schema.sql, which is already the latest shape, stamped with SchemaVersion.
//
// Append only. A migration that has shipped is never edited, reordered or
// removed: some database somewhere is at the version before it.
//
// A migration is self-contained. It will run, years from now, against a
// database written by a binary whose Go types have all changed since, so it
// never calls the rest of the package: a Go migration reads and writes rows
// through its own SQL, and SQL in a migration names tables and columns as
// they were at its Version, not as schema.sql spells them today.
var migrations = []Migration{
	{Version: 2, Name: "steps record who finished them", SQL: `
ALTER TABLE steps ADD COLUMN finished_by INTEGER REFERENCES members(id);
ALTER TABLE steps ADD COLUMN finished_at TEXT;
`},
	{Version: 3, Name: "steps have kinds", SQL: `
ALTER TABLE steps ADD COLUMN kind TEXT NOT NULL DEFAULT 'work' CHECK (kind IN ('work', 'wait', 'timer'))
                    CHECK (kind <> 'timer' OR owner_kind IS NULL);
ALTER TABLE steps ADD COLUMN started_at TEXT;
ALTER TABLE steps ADD COLUMN within TEXT CHECK (kind <> 'work' OR within IS NULL)
                    CHECK (kind = 'work' OR due IS NOT NULL OR within IS NOT NULL);
ALTER TABLE steps ADD COLUMN every TEXT CHECK (kind = 'wait' OR every IS NULL);
ALTER TABLE steps ADD COLUMN time_zone TEXT;
`},
	{Version: 4, Name: "pauses become wait steps and timers", Go: pausesBecomeSteps},
	// SQLite cannot change a CHECK in place, so attention is rebuilt to take
	// the overdue reason.
	{Version: 5, Name: "waits are reported past their due", DisableForeignKeys: true, SQL: `
ALTER TABLE steps ADD COLUMN overdue_at TEXT;
CREATE INDEX steps_wait_due ON steps(due)
    WHERE kind = 'wait' AND overdue_at IS NULL AND started_at IS NOT NULL AND state IN ('open', 'waiting');
CREATE TABLE attention_new (
    id                INTEGER PRIMARY KEY,
    task_id           INTEGER NOT NULL REFERENCES tasks(id),
    member_id         INTEGER NOT NULL REFERENCES members(id),
    step_id           INTEGER REFERENCES steps(id),
    reason_kind       TEXT    NOT NULL
                      CHECK (reason_kind IN ('mention', 'steering', 'unattended', 'driver', 'manual', 'overdue')),
    reason_text       TEXT    NOT NULL DEFAULT '',
    source_history_id INTEGER NOT NULL REFERENCES history(id),
    created_at        TEXT    NOT NULL,
    cleared_at        TEXT,
    cleared_by        INTEGER REFERENCES members(id)
) STRICT;
INSERT INTO attention_new SELECT id, task_id, member_id, step_id, reason_kind, reason_text, source_history_id,
    created_at, cleared_at, cleared_by FROM attention;
DROP TABLE attention;
ALTER TABLE attention_new RENAME TO attention;
CREATE INDEX attention_open_task ON attention(task_id) WHERE cleared_at IS NULL;
CREATE INDEX attention_open_member ON attention(member_id, task_id) WHERE cleared_at IS NULL;
`},
	{Version: 6, Name: "asks have dues", Go: asksHaveDues},
	{Version: 7, Name: "task sessions", SQL: `
ALTER TABLE api_tokens ADD COLUMN kind TEXT NOT NULL DEFAULT 'full' CHECK (kind IN ('full', 'session'));
CREATE TABLE task_sessions (
    id           INTEGER PRIMARY KEY,
    member_id    INTEGER NOT NULL REFERENCES members(id),
    task_id      INTEGER NOT NULL REFERENCES tasks(id),
    token_id     INTEGER REFERENCES api_tokens(id),
    label        TEXT    NOT NULL DEFAULT '',
    created_at   TEXT    NOT NULL,
    last_seen_at TEXT    NOT NULL,
    ended_at     TEXT,
    ended_reason TEXT    CHECK (ended_reason IN ('taken_over', 'switched', 'deactivated', 'ended', 'token_revoked')),
    ended_by     INTEGER REFERENCES members(id),
    replaced_by  INTEGER REFERENCES task_sessions(id),
    CHECK ((ended_at IS NULL) = (ended_reason IS NULL))
) STRICT;
CREATE UNIQUE INDEX task_sessions_live ON task_sessions(member_id, task_id) WHERE ended_at IS NULL;
CREATE INDEX task_sessions_task ON task_sessions(task_id) WHERE ended_at IS NULL;
CREATE INDEX task_sessions_token ON task_sessions(token_id) WHERE ended_at IS NULL;
ALTER TABLE steps ADD COLUMN session_id INTEGER REFERENCES task_sessions(id);
ALTER TABLE history ADD COLUMN session_id INTEGER REFERENCES task_sessions(id);
`},
	// attention is rebuilt, as in 5, to take the pushed_back reason.
	{Version: 8, Name: "pushbacks, rounds and prepared rework", DisableForeignKeys: true, SQL: `
ALTER TABLE steps ADD COLUMN rework TEXT;
CREATE TABLE pushbacks (
    id              INTEGER PRIMARY KEY,
    task_id         INTEGER NOT NULL REFERENCES tasks(id),
    gate_id         INTEGER NOT NULL REFERENCES steps(id),
    number          INTEGER NOT NULL CHECK (number >= 1),
    turn_started_at TEXT    NOT NULL,
    pushed_back_at  TEXT    NOT NULL,
    pushed_back_by  INTEGER NOT NULL REFERENCES members(id),
    comment_id      INTEGER NOT NULL REFERENCES comments(id),
    key             TEXT,
    UNIQUE (gate_id, number),
    UNIQUE (gate_id, key)
) STRICT;
CREATE INDEX pushbacks_task ON pushbacks(task_id);
CREATE TABLE round_steps (
    step_id     INTEGER PRIMARY KEY REFERENCES steps(id),
    pushback_id INTEGER NOT NULL REFERENCES pushbacks(id)
) STRICT;
CREATE INDEX round_steps_pushback ON round_steps(pushback_id);
CREATE TABLE replacements (
    step_id INTEGER NOT NULL REFERENCES steps(id),
    by_id   INTEGER NOT NULL REFERENCES steps(id),
    PRIMARY KEY (step_id, by_id)
) STRICT, WITHOUT ROWID;
CREATE TABLE attention_new (
    id                INTEGER PRIMARY KEY,
    task_id           INTEGER NOT NULL REFERENCES tasks(id),
    member_id         INTEGER NOT NULL REFERENCES members(id),
    step_id           INTEGER REFERENCES steps(id),
    reason_kind       TEXT    NOT NULL
                      CHECK (reason_kind IN ('mention', 'steering', 'unattended', 'driver', 'manual', 'overdue', 'pushed_back')),
    reason_text       TEXT    NOT NULL DEFAULT '',
    source_history_id INTEGER NOT NULL REFERENCES history(id),
    created_at        TEXT    NOT NULL,
    cleared_at        TEXT,
    cleared_by        INTEGER REFERENCES members(id)
) STRICT;
INSERT INTO attention_new SELECT id, task_id, member_id, step_id, reason_kind, reason_text, source_history_id,
    created_at, cleared_at, cleared_by FROM attention;
DROP TABLE attention;
ALTER TABLE attention_new RENAME TO attention;
CREATE INDEX attention_open_task ON attention(task_id) WHERE cleared_at IS NULL;
CREATE INDEX attention_open_member ON attention(member_id, task_id) WHERE cleared_at IS NULL;
`},
	{Version: 9, Name: "step params", SQL: `
ALTER TABLE steps ADD COLUMN params TEXT CHECK (kind <> 'timer' OR params IS NULL);
`},
	{Version: 10, Name: "groups of steps", SQL: `
CREATE TABLE step_groups (
    id          INTEGER PRIMARY KEY,
    task_id     INTEGER NOT NULL REFERENCES tasks(id),
    slug        TEXT    NOT NULL,
    title       TEXT    NOT NULL,
    description TEXT    NOT NULL DEFAULT '',
    version     INTEGER NOT NULL DEFAULT 1,
    created_by  INTEGER NOT NULL REFERENCES members(id),
    created_at  TEXT    NOT NULL,
    updated_at  TEXT    NOT NULL,
    UNIQUE (task_id, slug)
) STRICT;
ALTER TABLE steps ADD COLUMN group_id INTEGER REFERENCES step_groups(id);
CREATE INDEX steps_group ON steps(group_id) WHERE group_id IS NOT NULL;
`},
	{Version: 11, Name: "a task session's URL", SQL: `
ALTER TABLE task_sessions ADD COLUMN url TEXT NOT NULL DEFAULT '';
`},
}

// asksHaveDues is migration 6: asks get a due, reported once when it
// passes. The asks current at the upgrade are due two days after it, so an
// upgrade does not make every old ask overdue at once.
func asksHaveDues(ctx context.Context, tx *sql.Tx, now time.Time) error {
	_, err := tx.ExecContext(ctx, `
ALTER TABLE waits ADD COLUMN due TEXT CHECK (flavor = 'ask' OR due IS NULL);
ALTER TABLE waits ADD COLUMN overdue_at TEXT;
CREATE INDEX waits_ask_due ON waits(due) WHERE resolved_at IS NULL AND overdue_at IS NULL AND due IS NOT NULL;
UPDATE waits SET due = ? WHERE flavor = 'ask' AND resolved_at IS NULL;
`, now.UTC().Add(48*time.Hour).Format(TimeLayout))
	return err
}

// SchemaVersion is the version a database is at once every migration has run,
// and the version a new database is created at.
func SchemaVersion() int { return latestVersion(migrations) }

// latestVersion is the schema version list leads to: its last Version, or
// BaselineVersion when it is empty.
func latestVersion(list []Migration) int {
	if len(list) == 0 {
		return BaselineVersion
	}
	return list[len(list)-1].Version
}

// validateMigrations holds list to the shape the runner relies on: versions
// counting up by one from BaselineVersion+1, a name on each, exactly one of
// SQL and Go.
func validateMigrations(list []Migration) error {
	for i, m := range list {
		if want := BaselineVersion + 1 + i; m.Version != want {
			return fmt.Errorf("migration %d (%q) is at index %d, which is version %d: versions must count up by one from %d",
				m.Version, m.Name, i, want, BaselineVersion+1)
		}
		if strings.TrimSpace(m.Name) == "" {
			return fmt.Errorf("migration %d has no name", m.Version)
		}
		if (m.SQL == "") == (m.Go == nil) {
			return fmt.Errorf("migration %d (%s) must set exactly one of SQL and Go", m.Version, m.Name)
		}
	}
	return nil
}

// migrateDB runs migrate on the pool's one connection.
func migrateDB(ctx context.Context, db *sql.DB, path string, opts Options, list []Migration) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("open sqlite at %q: %w", path, err)
	}
	defer conn.Close() //nolint:errcheck
	return migrate(ctx, conn, path, opts, list)
}

// migrate brings the database to latestVersion(list), or refuses it:
//
//   - at the latest version: nothing to do. schema.sql is not run again: a
//     database at the latest version already has every table.
//   - newer than the latest: refused, since migrations only go forward and
//     this binary does not know the newer schema.
//   - version 0 with no tables: a new database. schema.sql is created and the
//     latest version stamped, in one transaction; no migration runs.
//   - version 0 with tables: not a Koll database; refused.
//   - older: the free space is checked (checkDiskSpace), a copy is taken into
//     the backups directory (keeping the newest keepCopies), then each pending
//     migration runs in its own transaction. schema.sql is not run: it is the
//     latest shape, and an index it names on a column an older table lacks
//     would fail before the migration that adds the column.
func migrate(ctx context.Context, conn *sql.Conn, path string, opts Options, list []Migration) error {
	if err := validateMigrations(list); err != nil {
		return err
	}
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
			"migrations only go forward, so run the newer koll that wrote it, or put back a copy from %s "+
			"and run the koll that wrote that",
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
		return createFresh(ctx, conn, latest)
	}

	if err := checkDiskSpace(ctx, conn, path); err != nil {
		return fmt.Errorf("migrate %s from schema version %d to %d: %w", path, current, latest, err)
	}
	copyPath, err := preMigrationCopy(ctx, conn, opts, current)
	if err != nil {
		return fmt.Errorf("copy the database before migrating from schema version %d: %w", current, err)
	}
	opts.Log.Info("copied the database before migrating",
		zap.String("copy", copyPath), zap.Int("from", current), zap.Int("to", latest))

	for _, m := range list[current-BaselineVersion:] {
		if err := runMigration(ctx, conn, m, opts.Clock.Now()); err != nil {
			return fmt.Errorf("migration %d (%s): %w; the database is still at schema version %d, "+
				"and the copy taken before migrating is %s", m.Version, m.Name, err, m.Version-1, copyPath)
		}
		opts.Log.Info("migrated the database", zap.Int("version", m.Version), zap.String("migration", m.Name))
	}
	return nil
}

// createFresh writes schema.sql into an empty database and stamps version, in
// one transaction, so a failure leaves no file claiming a schema it never got.
func createFresh(ctx context.Context, conn *sql.Conn, version int) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("create the schema: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	if _, err := tx.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("create the schema: %w", err)
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", version)); err != nil {
		return fmt.Errorf("record schema version: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("create the schema: %w", err)
	}
	return nil
}

// runMigration runs m and stamps its version in one transaction, so the
// database is at m.Version-1 or m.Version and never in between.
func runMigration(ctx context.Context, conn *sql.Conn, m Migration, now time.Time) (err error) {
	if m.DisableForeignKeys {
		if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
			return fmt.Errorf("turn foreign keys off: %w", err)
		}
		defer func() {
			if onErr := enableForeignKeys(ctx, conn); onErr != nil && err == nil {
				err = onErr
			}
		}()
	}

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	if m.SQL != "" {
		if _, err := tx.ExecContext(ctx, m.SQL); err != nil {
			return err
		}
	} else if err := m.Go(ctx, tx, now.UTC()); err != nil {
		return err
	}

	if m.DisableForeignKeys {
		orphans, err := foreignKeyCheck(ctx, tx)
		if err != nil {
			return err
		}
		if len(orphans) > 0 {
			parts := make([]string, len(orphans))
			for i, o := range orphans {
				parts[i] = fmt.Sprintf("%d %s row(s) whose %s is gone", o.count, o.table, o.parent)
			}
			return fmt.Errorf("it left orphaned rows: %s", strings.Join(parts, ", "))
		}
	}

	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", m.Version)); err != nil {
		return fmt.Errorf("record schema version: %w", err)
	}
	return tx.Commit()
}

// enableForeignKeys turns enforcement back on and confirms it took: the
// connection is the write pool's only one, and with foreign keys off every
// later write would skip its reference checks.
func enableForeignKeys(ctx context.Context, conn *sql.Conn) error {
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil {
		return fmt.Errorf("turn foreign keys back on: %w", err)
	}
	var on int
	if err := conn.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&on); err != nil {
		return fmt.Errorf("read foreign_keys: %w", err)
	}
	if on != 1 {
		return errors.New("foreign keys did not turn back on")
	}
	return nil
}

// orphan is a table's rows whose reference to parent finds no row.
type orphan struct {
	table, parent string
	count         int
}

// foreignKeyCheck runs PRAGMA foreign_key_check and counts the broken
// references by table and parent.
func foreignKeyCheck(ctx context.Context, q querier) ([]orphan, error) {
	rows, err := q.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return nil, fmt.Errorf("foreign_key_check: %w", err)
	}
	defer rows.Close() //nolint:errcheck

	type key struct{ table, parent string }
	seen := map[key]int{}
	var order []key
	for rows.Next() {
		// table, rowid, parent, fkid; rowid is NULL for a WITHOUT ROWID table.
		var table, parent string
		var rowid sql.NullInt64
		var fkid int
		if err := rows.Scan(&table, &rowid, &parent, &fkid); err != nil {
			return nil, fmt.Errorf("foreign_key_check: %w", err)
		}
		k := key{table, parent}
		if _, ok := seen[k]; !ok {
			order = append(order, k)
		}
		seen[k]++
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("foreign_key_check: %w", err)
	}
	out := make([]orphan, len(order))
	for i, k := range order {
		out[i] = orphan{table: k.table, parent: k.parent, count: seen[k]}
	}
	return out, nil
}

// freeDiskSpace answers the bytes available to this process on the file
// system holding dir, and false where the platform cannot say (diskfree_*.go).
// A variable so tests can stand in a full disk.
var freeDiskSpace = diskFree

// checkDiskSpace refuses a migration the disk cannot hold. An upgrade writes
// the pre-migration copy (the database again) and a table rebuild briefly
// holds a second copy of its table, so it needs free space for the database
// twice over. Running out halfway is a failed migration rolled back, but a
// full disk under a running server is worse than a refused start.
func checkDiskSpace(ctx context.Context, conn *sql.Conn, path string) error {
	var pages, pageSize int64
	if err := conn.QueryRowContext(ctx, "PRAGMA page_count").Scan(&pages); err != nil {
		return fmt.Errorf("read page_count: %w", err)
	}
	if err := conn.QueryRowContext(ctx, "PRAGMA page_size").Scan(&pageSize); err != nil {
		return fmt.Errorf("read page_size: %w", err)
	}
	need := uint64(2 * pages * pageSize) //nolint:gosec // both are positive
	dir := filepath.Dir(path)
	free, known, err := freeDiskSpace(dir)
	if err != nil {
		return fmt.Errorf("check free disk space in %s: %w", dir, err)
	}
	if !known || free >= need {
		return nil
	}
	return fmt.Errorf("not enough free disk space in %s: migrating needs %s (twice the database's %s) and %s is free; "+
		"free up space and start again, nothing was changed",
		dir, formatBytes(need), formatBytes(need/2), formatBytes(free))
}

// formatBytes renders n in the largest binary unit under which it is at least
// one, to one decimal: 1.5 GiB, 512.0 KiB, 42 B.
func formatBytes(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := uint64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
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
