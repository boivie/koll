package store

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Release fixtures: one SQL dump per schema version a release shipped, in
// testdata/releases/v<N>.sql, holding the schema the release created and a
// row in every table. TestReleaseFixtures_MigrateToHead opens each through
// Open and holds it to keeping every row.
//
// A dump rather than a .db file: a diff of one is readable in review (which
// rows a fixture holds, and that it was not regenerated), it is a few
// kilobytes of text instead of a page-padded binary, and loading it needs
// nothing but the SQL the release's own sqlite_master recorded.
//
// Named by schema version, not by tag: two releases at the same version would
// commit the same file. Before tagging a release whose schema version has no
// fixture yet:
//
//	go test ./internal/store -run TestWriteReleaseFixture -release-fixture
//
// writes v<SchemaVersion>.sql from a new database seeded with
// releaseFixtureSeed. The release workflow runs this package with -release,
// which fails while that file is missing. A committed fixture is never
// regenerated or edited, since some database somewhere looks like it, so the
// writer refuses to overwrite one.
var (
	writeReleaseFixture = flag.Bool("release-fixture", false,
		"write testdata/releases/v<SchemaVersion>.sql from a new database seeded with releaseFixtureSeed")
	checkRelease = flag.Bool("release", false,
		"fail unless testdata/releases/v<SchemaVersion>.sql exists, as a release needs")
)

func releaseFixturePath(version int) string {
	return filepath.Join("testdata", "releases", "v"+strconv.Itoa(version)+".sql")
}

// fixtureTableFates names the tables a migration dropped or renamed since a
// fixture was written, so TestReleaseFixtures_MigrateToHead checks a renamed
// table's rows under its new name and skips a dropped one's. A migration that
// drops or renames a table adds its line here with it: old name → new name,
// or "" for dropped.
var fixtureTableFates = map[string]string{}

// fixtureRowLoss names the tables whose rows a migration deliberately
// deletes, with the migration that does it; their row count may go down.
// Every other table keeps every row.
var fixtureRowLoss = map[string]string{}

// TestReleaseFixtures_MigrateToHead: every release's database opens with this
// binary, migrated, with no orphan and with every row it had.
func TestReleaseFixtures_MigrateToHead(t *testing.T) {
	fixtures, err := filepath.Glob(filepath.Join("testdata", "releases", "v*.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if len(fixtures) == 0 {
		t.Fatal("no release fixture in testdata/releases")
	}
	for _, fixture := range fixtures {
		t.Run(filepath.Base(fixture), func(t *testing.T) {
			d := newTestDB(t)
			loadSQLDump(t, fixture, d.path)
			raw := rawDB(t, d.path)
			from := userVersion(t, raw)
			if from < BaselineVersion || from > SchemaVersion() {
				t.Fatalf("fixture is at schema version %d, outside %d..%d", from, BaselineVersion, SchemaVersion())
			}
			before := rowCounts(t, raw)
			raw.Close() //nolint:errcheck

			s, err := Open(context.Background(), d.path, d.opts())
			if err != nil {
				t.Fatalf("Open a v%d database: %v", from, err)
			}
			defer s.Close() //nolint:errcheck
			if v := userVersion(t, s.read); v != SchemaVersion() {
				t.Fatalf("user_version = %d after Open, want %d", v, SchemaVersion())
			}
			orphans, err := foreignKeyCheck(context.Background(), s.read)
			if err != nil {
				t.Fatal(err)
			}
			for _, o := range orphans {
				t.Errorf("%d %s row(s) whose %s is gone", o.count, o.table, o.parent)
			}
			for table, n := range before {
				now := table
				if fate, ok := fixtureTableFates[table]; ok {
					if fate == "" {
						continue
					}
					now = fate
				}
				got := count(t, s.read, now)
				if got == n {
					continue
				}
				if _, ok := fixtureRowLoss[table]; ok && got < n {
					continue
				}
				t.Errorf("%s had %d row(s) at v%d and has %d at v%d", now, n, from, got, SchemaVersion())
			}
		})
	}
}

// TestReleaseFixture_ForThisRelease runs with -release, as the release
// workflow does: the schema a release ships has a fixture, so the releases
// after it are tested against it.
func TestReleaseFixture_ForThisRelease(t *testing.T) {
	if !*checkRelease {
		t.Skip("only with -release")
	}
	path := releaseFixturePath(SchemaVersion())
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("this release ships schema version %d and %s is missing (%v): write it with "+
			"go test ./internal/store -run TestWriteReleaseFixture -release-fixture, and commit it",
			SchemaVersion(), path, err)
	}
}

// TestWriteReleaseFixture writes testdata/releases/v<SchemaVersion>.sql when
// run with -release-fixture; otherwise it only checks that the seed still
// fills every table of a new database, so a new table or a new NOT NULL
// column shows up here rather than at release time.
func TestWriteReleaseFixture(t *testing.T) {
	d := newTestDB(t)
	s := d.mustOpen(t, migrations)
	if _, err := s.write.Exec(releaseFixtureSeed); err != nil {
		t.Fatalf("seed: %v", err)
	}
	orphans, err := foreignKeyCheck(context.Background(), s.read)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range orphans {
		t.Errorf("the seed leaves %d %s row(s) whose %s is missing", o.count, o.table, o.parent)
	}
	tables, err := userTables(s.read)
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range tables {
		if count(t, s.read, table) == 0 {
			t.Errorf("releaseFixtureSeed writes no %s row: a release fixture holds a row in every table", table)
		}
	}
	if t.Failed() || !*writeReleaseFixture {
		return
	}

	dest := releaseFixturePath(SchemaVersion())
	if _, err := os.Stat(dest); err == nil {
		t.Fatalf("%s exists: a committed release fixture is never regenerated", dest)
	} else if !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	dump, err := dumpSQL(s.read)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, []byte(dump), 0o644); err != nil { //nolint:gosec // a committed test fixture
		t.Fatal(err)
	}
	t.Logf("wrote %s", dest)
}

// dumpSQL renders db as a fixture: its schema version, the DDL its
// sqlite_master holds (in creation order) and every row as an INSERT naming
// its columns, tables in creation order and rows in key order.
func dumpSQL(db *sql.DB) (string, error) {
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "-- A release's database at schema version %d: its schema and a row in every table.\n", version)
	b.WriteString("-- Written by TestWriteReleaseFixture (release_fixture_test.go); never edited.\n\n")
	fmt.Fprintf(&b, "PRAGMA user_version = %d;\n\n", version)

	ddl, err := db.Query(`SELECT sql FROM sqlite_master WHERE sql IS NOT NULL AND name NOT LIKE 'sqlite_%' ORDER BY rowid`)
	if err != nil {
		return "", err
	}
	for ddl.Next() {
		var s string
		if err := ddl.Scan(&s); err != nil {
			ddl.Close() //nolint:errcheck
			return "", err
		}
		b.WriteString(s + ";\n\n")
	}
	ddl.Close() //nolint:errcheck
	if err := ddl.Err(); err != nil {
		return "", err
	}

	tables, err := userTables(db)
	if err != nil {
		return "", err
	}
	for _, table := range tables {
		if err := dumpRows(db, table, &b); err != nil {
			return "", fmt.Errorf("%s: %w", table, err)
		}
	}
	return b.String(), nil
}

func dumpRows(db *sql.DB, table string, b *strings.Builder) error {
	cols, err := columnNames(db, table)
	if err != nil {
		return err
	}
	order := make([]string, len(cols))
	for i := range cols {
		order[i] = strconv.Itoa(i + 1)
	}
	rows, err := db.Query(fmt.Sprintf("SELECT * FROM %q ORDER BY %s", table, strings.Join(order, ", ")))
	if err != nil {
		return err
	}
	defer rows.Close() //nolint:errcheck
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		lits := make([]string, len(vals))
		for i, v := range vals {
			lit, err := sqlLiteral(v)
			if err != nil {
				return fmt.Errorf("%s: %w", cols[i], err)
			}
			lits[i] = lit
		}
		fmt.Fprintf(b, "INSERT INTO %s (%s) VALUES (%s);\n", table, strings.Join(cols, ", "), strings.Join(lits, ", "))
	}
	return rows.Err()
}

func sqlLiteral(v any) (string, error) {
	switch v := v.(type) {
	case nil:
		return "NULL", nil
	case int64:
		return strconv.FormatInt(v, 10), nil
	case float64:
		s := strconv.FormatFloat(v, 'g', -1, 64)
		if !strings.ContainsAny(s, ".eEn") {
			s += ".0"
		}
		return s, nil
	case string:
		return "'" + strings.ReplaceAll(v, "'", "''") + "'", nil
	case []byte:
		return "X'" + hex.EncodeToString(v) + "'", nil
	}
	return "", fmt.Errorf("cannot render a %T", v)
}

// loadSQLDump writes the dump at fixture into a new database file at path. It
// loads in one transaction with foreign keys deferred to the commit, since a
// dump's tables are in creation order and a child may come before its parent.
func loadSQLDump(t *testing.T, fixture, path string) {
	t.Helper()
	body, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	db, err := openSQL(writeDSN(path), 1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close() //nolint:errcheck
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback() //nolint:errcheck
	if _, err := tx.ExecContext(ctx, "PRAGMA defer_foreign_keys = ON"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, string(body)); err != nil {
		t.Fatalf("load %s: %v", fixture, err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("load %s: %v", fixture, err)
	}
}

// rowCounts is every user table's row count.
func rowCounts(t *testing.T, db *sql.DB) map[string]int {
	t.Helper()
	tables, err := userTables(db)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int{}
	for _, table := range tables {
		out[table] = count(t, db, table)
	}
	return out
}

// userTables lists the tables of db's schema, in creation order, without
// SQLite's own.
func userTables(db *sql.DB) ([]string, error) {
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close() //nolint:errcheck
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

func columnNames(db *sql.DB, table string) ([]string, error) {
	rows, err := db.Query(`SELECT name FROM pragma_table_info(?) ORDER BY cid`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close() //nolint:errcheck
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

// releaseFixtureSeed is a row in every table of the current schema, shaped
// the way the domain writes them: what a release's fixture is generated from.
// It tracks schema.sql (TestWriteReleaseFixture fails while it misses a table
// or a NOT NULL column) and is edited freely; the fixtures written from it
// are not. A new database already has its instance_settings row.
const releaseFixtureSeed = `
UPDATE instance_settings SET default_time_zone = 'Europe/Stockholm', public_url = 'https://koll.example.com' WHERE id = 1;
INSERT INTO members (id, handle, display_name, kind, is_admin, time_zone, created_at, disabled_at) VALUES
  (1, 'ada', 'Ada', 'human', 1, 'Europe/Stockholm', '2027-01-04T08:00:00.000000000Z', NULL),
  (2, 'scout', 'Scout', 'agent', 0, NULL, '2027-01-04T08:05:00.000000000Z', NULL),
  (3, 'bo', 'Bo', 'human', 0, NULL, '2027-01-04T08:10:00.000000000Z', '2027-01-20T12:00:00.000000000Z');
INSERT INTO boards (id, slug, name, created_at, archived_at) VALUES
  (1, 'home', 'Home', '2027-01-04T08:01:00.000000000Z', NULL);
INSERT INTO board_members (board_id, member_id, added_at) VALUES
  (1, 1, '2027-01-04T08:01:00.000000000Z'),
  (1, 2, '2027-01-04T08:06:00.000000000Z');
INSERT INTO api_tokens (id, member_id, token_hash, label, created_at, last_used_at, revoked_at, kind) VALUES
  (1, 2, '9b74c9897bac770ffc029102a200c5de9b74c9897bac770ffc029102a200c5de', 'laptop', '2027-01-04T08:06:00.000000000Z', '2027-01-05T10:00:00.000000000Z', NULL, 'session');
INSERT INTO sign_in_links (id, member_id, token_hash, created_at, expires_at, used_at) VALUES
  (1, 1, '2c26b46b68ffc68ff99b453c1d30413413422d706483bfa0f98a5e886266e7ae', '2027-01-04T08:00:00.000000000Z', '2027-01-04T08:15:00.000000000Z', '2027-01-04T08:02:00.000000000Z');
INSERT INTO sessions (id, member_id, token_hash, created_at, last_seen_at, revoked_at) VALUES
  (1, 1, 'fcde2b2edba56bf408601fb721fe9b5c338d10ee429ea04fae5511b68fbf8fb9', '2027-01-04T08:02:00.000000000Z', '2027-01-05T09:00:00.000000000Z', NULL);
INSERT INTO tasks (id, board_id, slug, title, description, summary, state, state_reason, driver_id, due, unattended, version, created_by, created_at, updated_at) VALUES
  (1, 1, 'fix-the-gate', 'Fix the gate', 'It sticks when it rains.', 'Hinges bought; asking about a painter.', 'active', '', 1,
   '2027-02-01T17:00:00.000000000Z', 0, 2, 1, '2027-01-04T09:00:00.000000000Z', '2027-01-05T10:00:00.000000000Z');
INSERT INTO task_sessions (id, member_id, task_id, token_id, label, created_at, last_seen_at, ended_at, ended_reason, ended_by, replaced_by, url) VALUES
  (1, 2, 1, 1, 'gate-a', '2027-01-05T08:00:00.000000000Z', '2027-01-05T08:30:00.000000000Z', '2027-01-05T08:55:00.000000000Z', 'taken_over', 2, 2, ''),
  (2, 2, 1, 1, 'gate-b', '2027-01-05T08:55:00.000000000Z', '2027-01-05T10:00:00.000000000Z', NULL, NULL, NULL, NULL, 'https://claude.ai/code/session_01abc');
INSERT INTO decisions (task_id, key, value, updated_by, updated_at) VALUES
  (1, 'paint', 'green', 1, '2027-01-04T09:30:00.000000000Z');
INSERT INTO sections (id, task_id, slug, title, position) VALUES
  (1, 1, 'prep', 'Preparation', 1);
INSERT INTO steps (id, task_id, slug, section_id, position, title, description, state, owner_kind, owner_member_id, due, claimed_by, claimed_at, drop_reason, ready, version, created_by, created_at, updated_at, finished_by, finished_at) VALUES
  (1, 1, 'buy-hinges', 1, 1, 'Buy hinges', 'Brass, two of them.', 'done', 'member', 1, NULL, 1, '2027-01-04T10:00:00.000000000Z', '', 0, 3, 1,
   '2027-01-04T09:00:00.000000000Z', '2027-01-04T15:00:00.000000000Z', 1, '2027-01-04T15:00:00.000000000Z'),
  (2, 1, 'find-a-painter', 1, 2, 'Find a painter', '', 'waiting', 'agent', NULL, '2027-01-20T17:00:00.000000000Z', 2, '2027-01-05T09:00:00.000000000Z', '', 0, 2, 1,
   '2027-01-04T09:00:00.000000000Z', '2027-01-05T10:00:00.000000000Z', NULL, NULL);
INSERT INTO step_after (step_id, after_step_id) VALUES
  (2, 1);
INSERT INTO step_fields (step_id, key, label, required, position, value, filled_by, filled_at) VALUES
  (1, 'receipt', 'Receipt number', 1, 1, 'K-1042', 1, '2027-01-04T15:00:00.000000000Z');
INSERT INTO history (id, board_id, task_id, step_id, actor_id, at, kind, reason, data, session_id) VALUES
  (1, 1, 1, NULL, 1, '2027-01-04T09:00:00.000000000Z', 'task.created', '', '{"title":"Fix the gate"}', NULL),
  (2, 1, 1, 1, NULL, '2027-01-04T14:00:00.000000000Z', 'step.resumed', 'the shop called', '{}', NULL),
  (3, 1, 1, 1, 1, '2027-01-04T15:00:00.000000000Z', 'step.completed', '', '{}', NULL),
  (4, 1, 1, 2, 2, '2027-01-05T10:00:00.000000000Z', 'step.asked', '', '{"wait_id":2}', 2),
  (5, 1, 1, 2, 2, '2027-01-05T10:00:00.000000000Z', 'attention.added', '', '{"member":"ada","reason":"mention"}', 2);
INSERT INTO attention (id, task_id, member_id, step_id, reason_kind, reason_text, source_history_id, created_at, cleared_at, cleared_by) VALUES
  (1, 1, 1, 2, 'mention', 'Which painter?', 5, '2027-01-05T10:00:00.000000000Z', NULL, NULL);
INSERT INTO waits (id, step_id, flavor, waiting_on, until, prompt, answer, created_by, created_at, resolved_at, resolved_by) VALUES
  (1, 1, 'wait', 'the hardware shop', '2027-01-04T14:00:00.000000000Z', 'Hinges on order', NULL, 1, '2027-01-04T11:00:00.000000000Z', '2027-01-04T14:00:00.000000000Z', NULL),
  (2, 2, 'ask', '', NULL, 'Which painter do we use?', NULL, 2, '2027-01-05T10:00:00.000000000Z', NULL, NULL);
INSERT INTO wait_targets (wait_id, member_id, pool) VALUES
  (2, 1, NULL),
  (2, NULL, 'human');
INSERT INTO comments (id, task_id, step_id, author_id, body, created_at) VALUES
  (1, 1, 2, 2, 'Two quotes so far; see the case file.', '2027-01-05T10:01:00.000000000Z');
INSERT INTO steps (id, task_id, slug, section_id, position, title, state, owner_kind, owner_member_id, version, created_by, created_at, updated_at, rework, params) VALUES
  (3, 1, 'ask-the-neighbours', 1, 3, 'Ask the neighbours', 'dropped', 'member', 1, 1, 1,
   '2027-01-05T10:02:00.000000000Z', '2027-01-05T10:03:00.000000000Z', '[{"title":"Ask again"}]',
   '[{"key":"street","value":"Storgatan"}]');
INSERT INTO step_groups (id, task_id, slug, title, description, version, created_by, created_at, updated_at) VALUES
  (1, 1, 'paint-the-gate', 'Paint the gate', 'Two coats, the old colour.', 1, 1, '2027-01-05T10:05:00.000000000Z', '2027-01-05T10:05:00.000000000Z');
INSERT INTO steps (id, task_id, slug, section_id, position, title, state, owner_kind, version, created_by, created_at, updated_at, group_id) VALUES
  (4, 1, 'paint-the-gate-prime', 1, 4, 'Prime it', 'open', 'human', 1, 1, '2027-01-05T10:05:00.000000000Z', '2027-01-05T10:05:00.000000000Z', 1),
  (5, 1, 'paint-the-gate-coats', 1, 5, 'Two coats', 'open', 'human', 1, 1, '2027-01-05T10:05:00.000000000Z', '2027-01-05T10:05:00.000000000Z', 1);
INSERT INTO pushbacks (id, task_id, gate_id, number, turn_started_at, pushed_back_at, pushed_back_by, comment_id, key) VALUES
  (1, 1, 2, 1, '2027-01-05T09:00:00.000000000Z', '2027-01-05T10:01:00.000000000Z', 2, 1, 'quote-7');
INSERT INTO round_steps (step_id, pushback_id) VALUES
  (3, 1);
INSERT INTO replacements (step_id, by_id) VALUES
  (3, 1);
INSERT INTO member_cursors (member_id, last_seen_history_id) VALUES
  (1, 3);
INSERT INTO blobs (sha256, size, created_at) VALUES
  ('3a6eb0790f39ac87c94f3856b2dd2c5d110e6811602261a9a923d3bb23adc8b7', 1234, '2027-01-04T15:00:00.000000000Z');
INSERT INTO artifacts (id, task_id, step_id, kind, title, url, note, blob_sha256, file_name, media_type, size, version, created_by, created_at, updated_at, deleted_at) VALUES
  (1, 1, NULL, 'note', 'Measurements', '', '', NULL, '', '', 0, 2, 1, '2027-01-04T09:10:00.000000000Z', '2027-01-04T09:20:00.000000000Z', NULL),
  (2, 1, 1, 'file', 'Receipt', '', '', '3a6eb0790f39ac87c94f3856b2dd2c5d110e6811602261a9a923d3bb23adc8b7', 'receipt.pdf', 'application/pdf', 1234, 1, 1,
   '2027-01-04T15:00:00.000000000Z', '2027-01-04T15:00:00.000000000Z', NULL),
  (3, 1, NULL, 'link', 'Hinge shop', 'https://example.com/hinges', 'the brass ones', NULL, '', '', 0, 1, 2,
   '2027-01-04T09:15:00.000000000Z', '2027-01-04T09:15:00.000000000Z', '2027-01-04T16:00:00.000000000Z');
INSERT INTO note_versions (artifact_id, version, body, created_by, created_at) VALUES
  (1, 1, 'The gate is 90 cm.', 1, '2027-01-04T09:10:00.000000000Z'),
  (1, 2, 'The gate is 92 cm.', 1, '2027-01-04T09:20:00.000000000Z');
INSERT INTO webhook_subscriptions (id, url, secret, board_ids, event_types, created_at, disabled_at) VALUES
  (1, 'https://example.com/koll-hook', 'whsec_0123456789abcdef', '[1]', '["step.completed"]', '2027-01-04T08:30:00.000000000Z', NULL);
INSERT INTO outbox (id, target, subscription_id, member_id, payload, attempts, created_at, next_attempt_at, delivered_at, failed_at, last_error) VALUES
  (1, 'webhook', 1, NULL, '[{"type":"step.completed","board":"home","task":"fix-the-gate","step":"buy-hinges"}]', 1,
   '2027-01-04T15:00:00.000000000Z', '2027-01-04T15:00:00.000000000Z', '2027-01-04T15:00:01.000000000Z', NULL, ''),
  (2, 'ntfy', NULL, 1, '[{"type":"attention.added","board":"home","task":"fix-the-gate"}]', 3,
   '2027-01-05T10:00:00.000000000Z', '2027-01-05T10:04:00.000000000Z', NULL, NULL, 'connection refused');
INSERT INTO ntfy_targets (member_id, url, token, created_at, disabled_at) VALUES
  (1, 'https://ntfy.example.com/koll-ada', 'tk_0123456789abcdef', '2027-01-04T08:20:00.000000000Z', NULL);
`
