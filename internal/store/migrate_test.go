package store

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jonboulle/clockwork"
)

type testDB struct {
	path    string
	backups string
	clock   *clockwork.FakeClock
}

func newTestDB(t *testing.T) testDB {
	dir := t.TempDir()
	return testDB{
		path:    filepath.Join(dir, "koll.db"),
		backups: filepath.Join(dir, "backups"),
		clock:   clockwork.NewFakeClockAt(time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)),
	}
}

func (d testDB) opts() Options { return Options{BackupsDir: d.backups, Clock: d.clock} }

func (d testDB) open(t *testing.T, list []Migration) (*Store, error) {
	t.Helper()
	s, err := open(context.Background(), d.path, d.opts(), list)
	if err == nil {
		t.Cleanup(func() { s.Close() }) //nolint:errcheck
	}
	return s, err
}

func (d testDB) mustOpen(t *testing.T, list []Migration) *Store {
	t.Helper()
	s, err := d.open(t, list)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return s
}

func (d testDB) copies(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(d.backups)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names
}

// rawDB opens the database at path as the write pool does (foreign keys on)
// without migrating it, closed when the test ends.
func rawDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := openSQL(writeDSN(path), 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() }) //nolint:errcheck
	return db
}

// baselineDB is a database at BaselineVersion, created from the baseline file
// as 0.1.0 created it, holding one member.
func baselineDB(t *testing.T) testDB {
	t.Helper()
	d := newTestDB(t)
	db, err := openSQL(writeDSN(d.path), 1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close() //nolint:errcheck
	body, err := os.ReadFile(baselineFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		string(body),
		"PRAGMA user_version = " + strconv.Itoa(BaselineVersion),
		`INSERT INTO members (handle, display_name, kind, created_at) VALUES ('ada', 'Ada', 'human', '2027-01-01T00:00:00.000000000Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("create the baseline: %v", err)
		}
	}
	return d
}

func userVersion(t *testing.T, db *sql.DB) int {
	t.Helper()
	var v int
	if err := db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func fileVersion(t *testing.T, path string) int {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close() //nolint:errcheck
	return userVersion(t, db)
}

func hasTable(t *testing.T, db *sql.DB, name string) bool {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, name).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n == 1
}

func count(t *testing.T, db *sql.DB, table string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM "` + table + `"`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestMigrations_AreValid(t *testing.T) {
	if err := validateMigrations(migrations); err != nil {
		t.Fatal(err)
	}
}

func TestValidateMigrations_RefusesABadList(t *testing.T) {
	noop := func(context.Context, *sql.Tx, time.Time) error { return nil }
	for name, list := range map[string][]Migration{
		"gap":       {{Version: BaselineVersion + 2, Name: "x", SQL: "SELECT 1"}},
		"no name":   {{Version: BaselineVersion + 1, SQL: "SELECT 1"}},
		"neither":   {{Version: BaselineVersion + 1, Name: "x"}},
		"both":      {{Version: BaselineVersion + 1, Name: "x", SQL: "SELECT 1", Go: noop}},
		"duplicate": {{Version: BaselineVersion + 1, Name: "a", SQL: "SELECT 1"}, {Version: BaselineVersion + 1, Name: "b", SQL: "SELECT 1"}},
	} {
		if err := validateMigrations(list); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestOpen_FreshDatabaseGetsTheSchema(t *testing.T) {
	d := newTestDB(t)
	s, err := Open(context.Background(), d.path, d.opts())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close() //nolint:errcheck
	if got, want := userVersion(t, s.read), SchemaVersion(); got != want {
		t.Fatalf("version %d, want %d", got, want)
	}
	if !hasTable(t, s.read, "history") || count(t, s.read, "instance_settings") != 1 {
		t.Fatal("the schema was not created")
	}
	if c := d.copies(t); len(c) != 0 {
		t.Fatalf("a fresh database was copied: %v", c)
	}
}

// A new database gets schema.sql and the latest version, never the
// migrations, which start from a baseline it never had.
func TestOpen_FreshDatabaseRunsNoMigration(t *testing.T) {
	d := newTestDB(t)
	ran := false
	s := d.mustOpen(t, []Migration{{
		Version: BaselineVersion + 1, Name: "must not run",
		Go: func(context.Context, *sql.Tx, time.Time) error { ran = true; return nil },
	}})
	if ran {
		t.Error("a fresh database ran a migration")
	}
	if got := userVersion(t, s.read); got != BaselineVersion+1 {
		t.Errorf("user_version = %d, want %d", got, BaselineVersion+1)
	}
}

func TestOpen_EqualVersionOpensWithoutACopy(t *testing.T) {
	d := baselineDB(t)
	s := d.mustOpen(t, nil)
	if count(t, s.read, "members") != 1 {
		t.Fatal("the member is gone")
	}
	if c := d.copies(t); len(c) != 0 {
		t.Fatalf("copied: %v", c)
	}
}

// Both kinds of migration run, in order, and each stamps its own version: a
// Go migration sees the version before it.
func TestOpen_RunsPendingMigrationsInOrder(t *testing.T) {
	d := baselineDB(t)
	var seen []int
	stamp := func(ctx context.Context, tx *sql.Tx, _ time.Time) error {
		var v int
		if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v); err != nil {
			return err
		}
		seen = append(seen, v)
		return nil
	}
	s := d.mustOpen(t, []Migration{
		{Version: BaselineVersion + 1, Name: "add a table", SQL: `CREATE TABLE m1 (id INTEGER PRIMARY KEY) STRICT`},
		{Version: BaselineVersion + 2, Name: "look", Go: stamp},
		{Version: BaselineVersion + 3, Name: "fill it", SQL: `INSERT INTO m1 VALUES (7)`},
		{Version: BaselineVersion + 4, Name: "look again", Go: stamp},
	})
	if got := userVersion(t, s.read); got != BaselineVersion+4 {
		t.Errorf("user_version = %d, want %d", got, BaselineVersion+4)
	}
	if want := []int{BaselineVersion + 1, BaselineVersion + 3}; len(seen) != 2 || seen[0] != want[0] || seen[1] != want[1] {
		t.Errorf("the Go migrations saw versions %v, want %v", seen, want)
	}
	if count(t, s.read, "m1") != 1 {
		t.Error("the migrations did not all run")
	}
}

func TestOpen_UpgradeCopiesFirstAndKeepsTheNewestThree(t *testing.T) {
	d := baselineDB(t)

	// Older copies from earlier upgrades, and a file that is not a copy.
	if err := os.MkdirAll(d.backups, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"koll-v1-20260101T000000Z.db",
		"koll-v1-20260201T000000Z.db",
		"koll-v1-20260301T000000Z.db",
		"notes.txt",
	} {
		if err := os.WriteFile(filepath.Join(d.backups, name), []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	s := d.mustOpen(t, []Migration{{Version: BaselineVersion + 1, Name: "add a table", SQL: `CREATE TABLE m1 (id INTEGER PRIMARY KEY) STRICT`}})
	if userVersion(t, s.read) != BaselineVersion+1 || !hasTable(t, s.read, "m1") {
		t.Fatal("the pending migration did not run")
	}

	want := []string{
		"koll-v1-20260201T000000Z.db",
		"koll-v1-20260301T000000Z.db",
		"koll-v1-20270301T090000Z.db",
		"notes.txt",
	}
	if got := d.copies(t); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("backups dir holds %v, want %v", got, want)
	}

	// The copy is the database as it was before migrating.
	cp := rawDB(t, filepath.Join(d.backups, "koll-v1-20270301T090000Z.db"))
	if v := userVersion(t, cp); v != BaselineVersion || hasTable(t, cp, "m1") || count(t, cp, "members") != 1 {
		t.Fatalf("the copy is at version %d with m1=%v, want the database before migrating", v, hasTable(t, cp, "m1"))
	}
}

func TestOpen_NewerDatabaseIsRefused(t *testing.T) {
	d := baselineDB(t)
	d.mustOpen(t, []Migration{{Version: BaselineVersion + 1, Name: "add a table", SQL: `CREATE TABLE m1 (id INTEGER PRIMARY KEY) STRICT`}}).Close() //nolint:errcheck
	before := d.copies(t)

	_, err := d.open(t, nil)
	if err == nil {
		t.Fatal("a database from a newer binary was opened")
	}
	for _, want := range []string{"schema version 2, newer than 1", "only go forward"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal %q does not say %q", err, want)
		}
	}
	if fileVersion(t, d.path) != BaselineVersion+1 {
		t.Error("the refused database's version changed")
	}
	if got := d.copies(t); len(got) != len(before) {
		t.Fatalf("a refused database was copied: %v", got)
	}
}

// The migration that fails is undone whole (its writes and its stamp), the
// ones before it stay, and the error names it and the copy.
func TestOpen_FailedMigrationRollsBack(t *testing.T) {
	d := baselineDB(t)
	_, err := d.open(t, []Migration{
		{Version: BaselineVersion + 1, Name: "good", SQL: `CREATE TABLE m1 (id INTEGER PRIMARY KEY) STRICT`},
		{Version: BaselineVersion + 2, Name: "half done", Go: func(ctx context.Context, tx *sql.Tx, _ time.Time) error {
			if _, err := tx.ExecContext(ctx, `CREATE TABLE m2 (id INTEGER PRIMARY KEY) STRICT`); err != nil {
				return err
			}
			return errors.New("boom")
		}},
		{Version: BaselineVersion + 3, Name: "never reached", SQL: `CREATE TABLE m3 (id INTEGER PRIMARY KEY) STRICT`},
	})
	if err == nil {
		t.Fatal("open succeeded through a failing migration")
	}
	for _, want := range []string{
		"migration 3 (half done)", "boom", "still at schema version 2",
		filepath.Join(d.backups, "koll-v1-20270301T090000Z.db"),
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %q", err, want)
		}
	}
	db := rawDB(t, d.path)
	if got := userVersion(t, db); got != BaselineVersion+1 {
		t.Errorf("user_version = %d, want %d (the last migration that committed)", got, BaselineVersion+1)
	}
	if !hasTable(t, db, "m1") || hasTable(t, db, "m2") || hasTable(t, db, "m3") {
		t.Error("want m1 and neither m2 nor m3 after the failure")
	}
}

func TestOpen_UnversionedDatabaseWithTablesIsRefused(t *testing.T) {
	d := newTestDB(t)
	if _, err := rawDB(t, d.path).Exec(`CREATE TABLE other (x INTEGER)`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.open(t, nil); err == nil || !strings.Contains(err.Error(), "not a Koll database") {
		t.Fatalf("want a refusal, got %v", err)
	}
}

// With DisableForeignKeys a parent table can be dropped and rebuilt while its
// children still point at it, and foreign keys are back on afterwards.
func TestOpen_ForeignKeysOffForARebuild(t *testing.T) {
	d := baselineDB(t)
	s := d.mustOpen(t, []Migration{
		{Version: BaselineVersion + 1, Name: "parent and child", SQL: `
			CREATE TABLE p (id INTEGER PRIMARY KEY) STRICT;
			CREATE TABLE c (id INTEGER PRIMARY KEY, p_id INTEGER NOT NULL REFERENCES p(id)) STRICT;
			INSERT INTO p VALUES (1);
			INSERT INTO c VALUES (1, 1), (2, 1);`},
		{Version: BaselineVersion + 2, Name: "rebuild the parent", DisableForeignKeys: true, SQL: `
			CREATE TABLE p_new (id INTEGER PRIMARY KEY, extra TEXT NOT NULL DEFAULT '') STRICT;
			INSERT INTO p_new (id) SELECT id FROM p;
			DROP TABLE p;
			ALTER TABLE p_new RENAME TO p;`},
	})
	if n := count(t, s.read, "c"); n != 2 {
		t.Errorf("c has %d rows after rebuilding its parent, want 2", n)
	}
	var on int
	if err := s.write.QueryRow(`PRAGMA foreign_keys`).Scan(&on); err != nil || on != 1 {
		t.Errorf("foreign_keys = %d (%v) on the write connection after open, want 1", on, err)
	}
}

// The foreign_key_check before commit refuses a migration that broke a
// reference.
func TestOpen_ForeignKeysOffMigrationLeavingOrphansRollsBack(t *testing.T) {
	d := baselineDB(t)
	_, err := d.open(t, []Migration{
		{Version: BaselineVersion + 1, Name: "parent and child", SQL: `
			CREATE TABLE p (id INTEGER PRIMARY KEY) STRICT;
			CREATE TABLE c (id INTEGER PRIMARY KEY, p_id INTEGER NOT NULL REFERENCES p(id)) STRICT;
			INSERT INTO p VALUES (1);
			INSERT INTO c VALUES (1, 1);`},
		{Version: BaselineVersion + 2, Name: "drop the parent row", DisableForeignKeys: true, SQL: `DELETE FROM p`},
	})
	if err == nil {
		t.Fatal("open accepted a migration that left an orphan")
	}
	if !strings.Contains(err.Error(), "drop the parent row") || !strings.Contains(err.Error(), "1 c row(s) whose p is gone") {
		t.Errorf("error %q does not name the migration and the orphan", err)
	}
	db := rawDB(t, d.path)
	if got := userVersion(t, db); got != BaselineVersion+1 {
		t.Errorf("user_version = %d, want %d", got, BaselineVersion+1)
	}
	if n := count(t, db, "p"); n != 1 {
		t.Errorf("p has %d rows, want the rolled-back 1", n)
	}
}

// With less free space than twice the database, open refuses before the copy,
// naming both amounts, and the database is untouched.
func TestOpen_RefusesAMigrationTheDiskCannotHold(t *testing.T) {
	d := baselineDB(t)
	list := []Migration{{Version: BaselineVersion + 1, Name: "add a table", SQL: `CREATE TABLE m1 (id INTEGER PRIMARY KEY) STRICT`}}
	var asked string
	saved := freeDiskSpace
	freeDiskSpace = func(dir string) (uint64, bool, error) { asked = dir; return 1536, true, nil }
	t.Cleanup(func() { freeDiskSpace = saved })

	_, err := d.open(t, list)
	if err == nil {
		t.Fatal("open migrated with 1.5 KiB free")
	}
	for _, want := range []string{"not enough free disk space", filepath.Dir(d.path), "1.5 KiB is free", "migrating needs"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal %q does not name %q", err, want)
		}
	}
	if asked != filepath.Dir(d.path) {
		t.Errorf("asked about %q, want the data dir %q", asked, filepath.Dir(d.path))
	}
	if got := fileVersion(t, d.path); got != BaselineVersion {
		t.Errorf("user_version = %d, want %d", got, BaselineVersion)
	}
	if c := d.copies(t); len(c) != 0 {
		t.Fatalf("copied: %v", c)
	}

	// Where the platform cannot say, the check is skipped.
	freeDiskSpace = func(string) (uint64, bool, error) { return 0, false, nil }
	d.mustOpen(t, list)
}

func TestDiskFree_AnswersForTheTempDir(t *testing.T) {
	free, known, err := diskFree(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if known && free == 0 {
		t.Error("diskFree reports a known 0 bytes free for the temp dir")
	}
}

func TestFormatBytes(t *testing.T) {
	for n, want := range map[uint64]string{42: "42 B", 1536: "1.5 KiB", 3 << 30: "3.0 GiB"} {
		if got := formatBytes(n); got != want {
			t.Errorf("formatBytes(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestOpen_NoMigrateRefusesAnotherVersion(t *testing.T) {
	d := baselineDB(t)
	two := []Migration{{Version: BaselineVersion + 1, Name: "add a table", SQL: `CREATE TABLE m1 (id INTEGER PRIMARY KEY) STRICT`}}
	opts := d.opts()
	opts.NoMigrate = true

	s, err := open(context.Background(), d.path, opts, two)
	if err == nil || !strings.Contains(err.Error(), "start koll serve with this binary first") {
		t.Fatalf("got %v", err)
	}
	if s != nil {
		s.Close() //nolint:errcheck
	}
	if c := d.copies(t); len(c) != 0 {
		t.Fatalf("copied: %v", c)
	}
	// At the same version it opens.
	s, err = open(context.Background(), d.path, opts, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.Close() //nolint:errcheck
}

func TestTx_RollsBackOnError(t *testing.T) {
	d := newTestDB(t)
	s := d.mustOpen(t, migrations)
	ctx := context.Background()
	boom := errors.New("boom")
	err := s.Tx(ctx, func(tx *Tx) error {
		if _, err := tx.tx.ExecContext(ctx, `INSERT INTO boards (slug, name, created_at) VALUES ('b', 'B', '2027-01-01T00:00:00.000000000Z')`); err != nil {
			t.Fatal(err)
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("got %v, want boom", err)
	}
	if count(t, s.read, "boards") != 0 {
		t.Fatal("the insert survived the rollback")
	}
}

func TestReadPoolCannotWrite(t *testing.T) {
	d := newTestDB(t)
	s := d.mustOpen(t, migrations)
	if _, err := s.read.Exec(`INSERT INTO boards (slug, name, created_at) VALUES ('b', 'B', '2027-01-01T00:00:00.000000000Z')`); err == nil {
		t.Fatal("the read pool wrote")
	}
}
