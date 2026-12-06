package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jonboulle/clockwork"
)

// testMigrations builds a migration list from SQL bodies, version 1 first,
// through the same loader the embedded files go through.
func testMigrations(t *testing.T, bodies ...string) []migration {
	t.Helper()
	fsys := fstest.MapFS{}
	for i, b := range bodies {
		fsys[fmt.Sprintf("%04d_test.sql", i+1)] = &fstest.MapFile{Data: []byte(b)}
	}
	list, err := loadMigrations(fsys)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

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

func (d testDB) open(t *testing.T, list []migration) (*Store, error) {
	t.Helper()
	s, err := open(context.Background(), d.path, Options{BackupsDir: d.backups, Clock: d.clock}, list)
	if err == nil {
		t.Cleanup(func() { s.Close() }) //nolint:errcheck
	}
	return s, err
}

func (d testDB) mustOpen(t *testing.T, list []migration) *Store {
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

func version(t *testing.T, s *Store) int {
	t.Helper()
	v, err := s.SchemaVersion(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func hasTable(t *testing.T, s *Store, name string) bool {
	t.Helper()
	var n int
	if err := s.read.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, name).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n == 1
}

func TestOpen_FreshDatabaseGetsTheEmbeddedSchema(t *testing.T) {
	d := newTestDB(t)
	s, err := Open(context.Background(), d.path, Options{BackupsDir: d.backups, Clock: d.clock})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close() //nolint:errcheck
	if got, want := version(t, s), SchemaVersion(); got != want {
		t.Fatalf("version %d, want %d", got, want)
	}
	if !hasTable(t, s, "history") {
		t.Fatal("no history table")
	}
	if c := d.copies(t); len(c) != 0 {
		t.Fatalf("a fresh database was copied: %v", c)
	}
}

func TestOpen_FreshDatabaseRunsEveryMigration(t *testing.T) {
	d := newTestDB(t)
	s := d.mustOpen(t, testMigrations(t, `CREATE TABLE a (x INTEGER)`, `CREATE TABLE b (y INTEGER)`))
	if version(t, s) != 2 || !hasTable(t, s, "a") || !hasTable(t, s, "b") {
		t.Fatal("not every migration ran")
	}
}

func TestOpen_UpgradeCopiesFirstAndKeepsTheNewestThree(t *testing.T) {
	d := newTestDB(t)
	s := d.mustOpen(t, testMigrations(t, `CREATE TABLE a (x INTEGER); INSERT INTO a VALUES (42)`))
	s.Close() //nolint:errcheck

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

	s = d.mustOpen(t, testMigrations(t, `CREATE TABLE a (x INTEGER); INSERT INTO a VALUES (42)`, `CREATE TABLE b (y INTEGER)`))
	if version(t, s) != 2 || !hasTable(t, s, "b") {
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
	cp, err := sql.Open("sqlite", "file:"+filepath.Join(d.backups, "koll-v1-20270301T090000Z.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer cp.Close() //nolint:errcheck
	var v, x int
	if err := cp.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		t.Fatal(err)
	}
	if err := cp.QueryRow(`SELECT x FROM a`).Scan(&x); err != nil {
		t.Fatal(err)
	}
	if v != 1 || x != 42 {
		t.Fatalf("copy is at version %d with x=%d, want 1 and 42", v, x)
	}
}

func TestOpen_NewerDatabaseIsRefused(t *testing.T) {
	d := newTestDB(t)
	s := d.mustOpen(t, testMigrations(t, `CREATE TABLE a (x INTEGER)`, `CREATE TABLE b (y INTEGER)`))
	s.Close() //nolint:errcheck

	_, err := d.open(t, testMigrations(t, `CREATE TABLE a (x INTEGER)`))
	if err == nil {
		t.Fatal("a database from a newer binary was opened")
	}
	if !strings.Contains(err.Error(), "schema version 2, newer than 1") {
		t.Fatalf("error does not name both versions: %v", err)
	}
	if c := d.copies(t); len(c) != 0 {
		t.Fatalf("a refused database was copied: %v", c)
	}
}

func TestOpen_FailedMigrationLeavesThePreviousVersion(t *testing.T) {
	d := newTestDB(t)
	s := d.mustOpen(t, testMigrations(t, `CREATE TABLE a (x INTEGER)`))
	s.Close() //nolint:errcheck

	_, err := d.open(t, testMigrations(t, `CREATE TABLE a (x INTEGER)`, `CREATE TABLE b (y INTEGER); SELECT nonsense FROM nowhere`))
	if err == nil || !strings.Contains(err.Error(), "still at schema version 1") {
		t.Fatalf("want a failed migration naming version 1, got %v", err)
	}

	s = d.mustOpen(t, testMigrations(t, `CREATE TABLE a (x INTEGER)`))
	if version(t, s) != 1 || hasTable(t, s, "b") {
		t.Fatal("the failed migration left changes behind")
	}
}

func TestOpen_UnversionedDatabaseWithTablesIsRefused(t *testing.T) {
	d := newTestDB(t)
	raw, err := sql.Open("sqlite", "file:"+d.path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`CREATE TABLE other (x INTEGER)`); err != nil {
		t.Fatal(err)
	}
	raw.Close() //nolint:errcheck

	if _, err := d.open(t, testMigrations(t, `CREATE TABLE a (x INTEGER)`)); err == nil ||
		!strings.Contains(err.Error(), "not a Koll database") {
		t.Fatalf("want a refusal, got %v", err)
	}
}

func TestLoadMigrations_RejectsGapsAndBadNames(t *testing.T) {
	for name, fsys := range map[string]fstest.MapFS{
		"gap":      {"0001_a.sql": {}, "0003_c.sql": {}},
		"bad name": {"0001-a.sql": {}},
		"none":     {},
	} {
		if _, err := loadMigrations(fsys); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestTx_RollsBackOnError(t *testing.T) {
	d := newTestDB(t)
	s := d.mustOpen(t, testMigrations(t, `CREATE TABLE a (x INTEGER)`))
	ctx := context.Background()
	boom := errors.New("boom")
	err := s.Tx(ctx, func(tx *Tx) error {
		if _, err := tx.tx.ExecContext(ctx, `INSERT INTO a VALUES (1)`); err != nil {
			t.Fatal(err)
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("got %v, want boom", err)
	}
	var n int
	if err := s.read.QueryRow(`SELECT COUNT(*) FROM a`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatal("the insert survived the rollback")
	}
}

func TestReadPoolCannotWrite(t *testing.T) {
	d := newTestDB(t)
	s := d.mustOpen(t, testMigrations(t, `CREATE TABLE a (x INTEGER)`))
	if _, err := s.read.Exec(`INSERT INTO a VALUES (1)`); err == nil {
		t.Fatal("the read pool wrote")
	}
}

func TestOpen_NoMigrateRefusesAnotherVersion(t *testing.T) {
	d := newTestDB(t)
	one := testMigrations(t, `CREATE TABLE a (x INTEGER)`)
	two := testMigrations(t, `CREATE TABLE a (x INTEGER)`, `CREATE TABLE b (y INTEGER)`)
	d.mustOpen(t, one).Close() //nolint:errcheck

	s, err := open(context.Background(), d.path, Options{BackupsDir: d.backups, Clock: d.clock, NoMigrate: true}, two)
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
	s, err = open(context.Background(), d.path, Options{BackupsDir: d.backups, Clock: d.clock, NoMigrate: true}, one)
	if err != nil {
		t.Fatal(err)
	}
	s.Close() //nolint:errcheck
}
