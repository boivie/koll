package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// A database reaches the latest schema by two paths: a new one is created
// from schema.sql, and every existing one runs the migrations from wherever
// it was. The tests here hold the two to one result, and give each
// migration's own test a database at any version to seed and migrate
// (migrateFrom).

// baselineFile is the schema at BaselineVersion: the one migration 0.1.0
// shipped, byte for byte. It is where every migrated database starts, so it
// is never edited, not for a comment and not to follow schema.sql.
// TestBaselineIsNeverEdited pins it.
var baselineFile = filepath.Join("testdata", "baseline-v1.sql")

const baselineSHA256 = "9fbfd440871ea571b426e1139a978c89b27b64d771ccce5c2e0e71d73b3a358a"

func TestBaselineIsNeverEdited(t *testing.T) {
	body, err := os.ReadFile(baselineFile)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	if got := hex.EncodeToString(sum[:]); got != baselineSHA256 {
		t.Fatalf("%s changed (sha256 %s): the baseline is where every migration starts and is never edited; "+
			"a schema change is a migration appended in migrate.go, and schema.sql's new shape", baselineFile, got)
	}
	if BaselineVersion != 1 {
		t.Fatalf("BaselineVersion is %d but %s is the schema at 1", BaselineVersion, baselineFile)
	}
}

// TestMigratedEqualsFresh: a database created at the baseline and migrated to
// the latest version has the schema a new database gets: every table, index
// and trigger, column for column. A schema change edits schema.sql and
// appends the migration that makes the same change; this test fails when
// they disagree, naming the object.
func TestMigratedEqualsFresh(t *testing.T) {
	assertMigratedEqualsFresh(t, migrations)
}

func assertMigratedEqualsFresh(t *testing.T, list []Migration) {
	t.Helper()
	fresh := freshDB(t, list)
	migrated := migrateFrom(t, list, BaselineVersion, nil, latestVersion(list))
	if diff := schemaDiff(schemaOf(t, fresh), schemaOf(t, migrated)); len(diff) > 0 {
		t.Fatalf("a migrated database differs from a fresh one (fresh → migrated):\n  %s",
			strings.Join(diff, "\n  "))
	}
}

// The comparison is not vacuous: a migration schema.sql does not match shows
// up, by name.
func TestMigratedEqualsFresh_SeesADifference(t *testing.T) {
	list := append(append([]Migration{}, migrations...),
		Migration{Version: SchemaVersion() + 1, Name: "a table schema.sql lacks", SQL: `CREATE TABLE m1 (id INTEGER PRIMARY KEY) STRICT`},
		Migration{Version: SchemaVersion() + 2, Name: "a column schema.sql lacks", SQL: `ALTER TABLE boards ADD COLUMN extra TEXT`},
	)
	fresh := freshDB(t, list)
	migrated := migrateFrom(t, list, BaselineVersion, nil, latestVersion(list))
	diff := strings.Join(schemaDiff(schemaOf(t, fresh), schemaOf(t, migrated)), "\n")
	for _, want := range []string{"table m1", "table boards"} {
		if !strings.Contains(diff, want) {
			t.Errorf("the diff does not name %s:\n%s", want, diff)
		}
	}
}

// Comments, layout and identifier quoting are not schema.
func TestNormalizeSQL(t *testing.T) {
	a := "CREATE TABLE x (\n    id   TEXT PRIMARY KEY, -- the id\n    /* note */ v TEXT DEFAULT '--not a comment'\n) STRICT"
	b := `CREATE TABLE "x"(id TEXT PRIMARY KEY,v TEXT DEFAULT '--not a comment')STRICT`
	if na, nb := normalizeSQL(a), normalizeSQL(b); na != nb {
		t.Errorf("normalized differently:\n%s\n%s", na, nb)
	}
	if normalizeSQL("CHECK (x IN ('a b'))") == normalizeSQL("CHECK (x IN ('ab'))") {
		t.Error("whitespace inside a string literal was dropped")
	}
}

// TestMigrateFrom_SeedsAtAVersionAndMigrates is the helper's own test, and the
// shape a migration's test takes: seed rows the way the version before it
// stored them, migrate, assert the transform.
func TestMigrateFrom_SeedsAtAVersionAndMigrates(t *testing.T) {
	list := []Migration{
		{Version: BaselineVersion + 1, Name: "add notes", SQL: `CREATE TABLE notes (id INTEGER PRIMARY KEY, body TEXT NOT NULL) STRICT`},
		{Version: BaselineVersion + 2, Name: "upper-case notes", SQL: `UPDATE notes SET body = upper(body)`},
	}
	db := migrateFrom(t, list, BaselineVersion+1, func(t *testing.T, db *sql.DB) {
		if _, err := db.Exec(`INSERT INTO notes VALUES (1, 'hello')`); err != nil {
			t.Fatal(err)
		}
	}, BaselineVersion+2)

	var body string
	if err := db.QueryRow(`SELECT body FROM notes WHERE id = 1`).Scan(&body); err != nil || body != "HELLO" {
		t.Errorf("body = %q (%v), want HELLO", body, err)
	}
	if v := userVersion(t, db); v != BaselineVersion+2 {
		t.Errorf("user_version = %d, want %d", v, BaselineVersion+2)
	}
}

// migrateFrom answers a database at schema version to that was at version at
// when seed wrote into it: the baseline file, then list's migrations up to
// at, then seed (nil for none), then the migrations up to to, each step
// through the runner Open uses, foreign keys on as in production. A
// migration's test seeds rows the way the version before it stored them and
// asserts what the migration made of them.
func migrateFrom(t *testing.T, list []Migration, at int, seed func(t *testing.T, db *sql.DB), to int) *sql.DB {
	t.Helper()
	if latest := latestVersion(list); at < BaselineVersion || at > to || to > latest {
		t.Fatalf("migrateFrom(%d, %d): versions must run %d ≤ at ≤ to ≤ %d", at, to, BaselineVersion, latest)
	}
	d := newTestDB(t)
	db := rawDB(t, d.path)
	body, err := os.ReadFile(baselineFile)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(body)); err != nil {
		t.Fatalf("create the baseline: %v", err)
	}
	if _, err := db.Exec(fmt.Sprintf("PRAGMA user_version = %d", BaselineVersion)); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := migrateDB(ctx, db, d.path, d.opts().withDefaults(), list[:at-BaselineVersion]); err != nil {
		t.Fatalf("migrate to %d: %v", at, err)
	}
	if seed != nil {
		seed(t, db)
	}
	if err := migrateDB(ctx, db, d.path, d.opts().withDefaults(), list[:to-BaselineVersion]); err != nil {
		t.Fatalf("migrate from %d to %d: %v", at, to, err)
	}
	return db
}

// freshDB is a new database created by open with list.
func freshDB(t *testing.T, list []Migration) *sql.DB {
	t.Helper()
	d := newTestDB(t)
	d.mustOpen(t, list).Close() //nolint:errcheck
	return rawDB(t, d.path)
}

// schemaOf is everything about db's schema the two paths must agree on, keyed
// by object: each object's normalized SQL, and for a table its columns, keys,
// foreign keys and indexes as SQLite reports them (which catch what SQL text
// cannot, such as the column order ALTER TABLE ADD COLUMN produces), its
// strict and without-rowid flags, plus the file's user_version.
func schemaOf(t *testing.T, db *sql.DB) map[string]string {
	t.Helper()
	out := map[string]string{"pragma user_version": fmt.Sprint(userVersion(t, db))}

	rows, err := db.Query(`SELECT type, name, COALESCE(sql, '') FROM sqlite_master WHERE name NOT LIKE 'sqlite_%'`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var typ, name, text string
		if err := rows.Scan(&typ, &name, &text); err != nil {
			t.Fatal(err)
		}
		out[typ+" "+name] = normalizeSQL(text)
		if typ == "table" {
			tables = append(tables, name)
		}
	}
	rows.Close() //nolint:errcheck
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	for _, table := range tables {
		out["table "+table+" columns"] = pragmaRows(t, db,
			`SELECT cid, name, type, "notnull", COALESCE(dflt_value, 'NULL'), pk, hidden FROM pragma_table_xinfo(?) ORDER BY cid`, table)
		out["table "+table+" foreign keys"] = pragmaRows(t, db,
			`SELECT id, seq, "table", "from", COALESCE("to", ''), on_update, on_delete, "match" FROM pragma_foreign_key_list(?) ORDER BY id, seq`, table)
		out["table "+table+" indexes"] = pragmaRows(t, db,
			`SELECT name, "unique", origin, partial FROM pragma_index_list(?) WHERE name NOT LIKE 'sqlite_autoindex_%' ORDER BY name`, table)
		out["table "+table+" kind"] = pragmaRows(t, db,
			`SELECT type, ncol, wr, strict FROM pragma_table_list(?) WHERE schema = 'main'`, table)
	}
	return out
}

func pragmaRows(t *testing.T, db *sql.DB, q, table string) string {
	t.Helper()
	rows, err := db.Query(q, table)
	if err != nil {
		t.Fatalf("%s: %v", table, err)
	}
	defer rows.Close() //nolint:errcheck
	cols, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		parts := make([]string, len(vals))
		for i, v := range vals {
			if b, ok := v.([]byte); ok {
				v = string(b)
			}
			parts[i] = fmt.Sprint(v)
		}
		lines = append(lines, strings.Join(parts, "|"))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(lines, "; ")
}

// schemaDiff lists, sorted, every key whose value differs between want and
// got, or that only one has.
func schemaDiff(want, got map[string]string) []string {
	keys := map[string]bool{}
	for k := range want {
		keys[k] = true
	}
	for k := range got {
		keys[k] = true
	}
	var diff []string
	for k := range keys {
		w, inW := want[k]
		g, inG := got[k]
		switch {
		case !inG:
			diff = append(diff, fmt.Sprintf("%s: only in the fresh database", k))
		case !inW:
			diff = append(diff, fmt.Sprintf("%s: only in the migrated database", k))
		case w != g:
			diff = append(diff, fmt.Sprintf("%s:\n      fresh:    %s\n      migrated: %s", k, w, g))
		}
	}
	sort.Strings(diff)
	return diff
}

// normalizeSQL drops what is not schema from a CREATE statement: comments,
// layout, and double quotes around identifiers (a RENAME COLUMN writes the new
// name quoted). String literals are kept byte for byte.
func normalizeSQL(s string) string {
	const punct = "(),;="
	var b []byte
	space := false // whitespace (or a comment) since the last byte written
	emit := func(c byte) {
		if space && len(b) > 0 && strings.IndexByte(punct, b[len(b)-1]) < 0 && strings.IndexByte(punct, c) < 0 {
			b = append(b, ' ')
		}
		space = false
		b = append(b, c)
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\'':
			emit(c)
			for i++; i < len(s); i++ {
				b = append(b, s[i])
				if s[i] != '\'' {
					continue
				}
				if i+1 < len(s) && s[i+1] == '\'' {
					i++
					b = append(b, '\'')
					continue
				}
				break
			}
		case c == '-' && i+1 < len(s) && s[i+1] == '-':
			for i < len(s) && s[i] != '\n' {
				i++
			}
			space = true
		case c == '/' && i+1 < len(s) && s[i+1] == '*':
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				i = len(s)
			} else {
				i += end + 3
			}
			space = true
		case c == '"':
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			space = true
		default:
			emit(c)
		}
	}
	return string(b)
}

// Migration 2 gives steps finished_by and finished_at. A step finished before
// it has neither, and finished_by references a member like the other member
// columns.
func TestMigration2_StepsRecordWhoFinishedThem(t *testing.T) {
	db := migrateFrom(t, migrations, 1, func(t *testing.T, db *sql.DB) {
		if _, err := db.Exec(`
INSERT INTO members (id, handle, display_name, kind, created_at) VALUES (1, 'ada', 'Ada', 'human', '2027-01-04T08:00:00.000000000Z');
INSERT INTO boards (id, slug, name, created_at) VALUES (1, 'home', 'Home', '2027-01-04T08:00:00.000000000Z');
INSERT INTO tasks (id, board_id, slug, title, state, driver_id, created_by, created_at, updated_at) VALUES
  (1, 1, 'gate', 'Fix the gate', 'active', 1, 1, '2027-01-04T09:00:00.000000000Z', '2027-01-04T09:00:00.000000000Z');
INSERT INTO sections (id, task_id, slug, title, position) VALUES (1, 1, 'main', '', 1);
INSERT INTO steps (id, task_id, slug, section_id, position, title, state, created_by, created_at, updated_at) VALUES
  (1, 1, 'hinges', 1, 1, 'Buy hinges', 'done', 1, '2027-01-04T09:00:00.000000000Z', '2027-01-04T15:00:00.000000000Z');
`); err != nil {
			t.Fatal(err)
		}
	}, 2)

	var state, title string
	var by sql.NullInt64
	var at sql.NullString
	if err := db.QueryRow(`SELECT state, title, finished_by, finished_at FROM steps WHERE id = 1`).Scan(&state, &title, &by, &at); err != nil {
		t.Fatal(err)
	}
	if state != "done" || title != "Buy hinges" || by.Valid || at.Valid {
		t.Errorf("step after migrating: %s %q by=%v at=%v, want the done step with neither set", state, title, by, at)
	}
	if _, err := db.Exec(`UPDATE steps SET finished_by = 99 WHERE id = 1`); err == nil {
		t.Error("finished_by took a member that does not exist")
	}
	if _, err := db.Exec(`UPDATE steps SET finished_by = 1, finished_at = '2027-01-04T15:00:00.000000000Z' WHERE id = 1`); err != nil {
		t.Errorf("record who finished it: %v", err)
	}
}

// Migration 4 turns the pauses of 0.2.0 into steps: a wait with only an
// until into a timer, any other wait into a wait step, each in front of its
// step, which comes after it and is open. Asks stay as they are.
func TestMigration4_PausesBecomeWaitStepsAndTimers(t *testing.T) {
	const at = "2027-01-04T09:00:00.000000000Z"
	db := migrateFrom(t, migrations, 2, func(t *testing.T, db *sql.DB) {
		if _, err := db.Exec(`
INSERT INTO members (id, handle, display_name, kind, created_at) VALUES
  (1, 'ada', 'Ada', 'human', '` + at + `'),
  (2, 'bot', 'Bot', 'agent', '` + at + `');
INSERT INTO boards (id, slug, name, created_at) VALUES (1, 'home', 'Home', '` + at + `');
INSERT INTO tasks (id, board_id, slug, title, state, driver_id, created_by, created_at, updated_at) VALUES
  (1, 1, 'paint', 'Paint the house', 'active', 1, 1, '` + at + `', '` + at + `');
INSERT INTO sections (id, task_id, slug, title, position) VALUES (1, 1, 'main', '', 1);
INSERT INTO steps (id, task_id, slug, section_id, position, title, state, owner_kind, owner_member_id, created_by, created_at, updated_at) VALUES
  (1, 1, 'buy', 1, 1, 'Buy paint', 'waiting', 'member', 1, 1, '` + at + `', '` + at + `'),
  (2, 1, 'quotes', 1, 2, 'Pick a painter', 'waiting', 'member', 1, 1, '` + at + `', '` + at + `'),
  (3, 1, 'quotes-wait', 1, 3, 'A step that has the slug', 'open', NULL, NULL, 1, '` + at + `', '` + at + `'),
  (4, 1, 'deploy', 1, 4, 'Ship it', 'waiting', 'member', 2, 2, '` + at + `', '` + at + `'),
  (5, 1, 'colour', 1, 5, 'Choose a colour', 'waiting', 'agent', NULL, 2, '` + at + `', '` + at + `');
INSERT INTO step_after (step_id, after_step_id) VALUES (2, 1);
INSERT INTO waits (id, step_id, flavor, waiting_on, until, prompt, created_by, created_at) VALUES
  (1, 1, 'wait', '', '2027-03-01T08:00:00.000000000Z', 'not before spring', 1, '2027-01-05T10:00:00.000000000Z'),
  (2, 2, 'wait', '3 painters for quotes', '2027-01-12T09:00:00.000000000Z', '', 1, '2027-01-05T11:00:00.000000000Z'),
  (3, 4, 'wait', 'production deploy', NULL, '', 2, '2027-01-05T12:00:00.000000000Z'),
  (4, 5, 'ask', '', NULL, 'Which colour?', 2, '2027-01-05T13:00:00.000000000Z');
INSERT INTO wait_targets (wait_id, member_id) VALUES (4, 1);
`); err != nil {
			t.Fatal(err)
		}
	}, 4)

	type row struct {
		slug, title, desc, state, kind, owner, due, started string
		position                                            int
	}
	got := map[string]row{}
	rows, err := db.Query(`SELECT slug, title, description, state, kind, COALESCE(owner_kind, '') || COALESCE(':' || owner_member_id, ''),
		COALESCE(due, ''), COALESCE(started_at, ''), position FROM steps`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.slug, &r.title, &r.desc, &r.state, &r.kind, &r.owner, &r.due, &r.started, &r.position); err != nil {
			t.Fatal(err)
		}
		got[r.slug] = r
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	// The clock of newTestDB: 2027-03-01 09:00 UTC; a week on is the 8th.
	want := map[string]row{
		"buy-timer":     {"buy-timer", "Until 2027-03-01 08:00 UTC", "not before spring", "waiting", "timer", "", "2027-03-01T08:00:00.000000000Z", "2027-01-05T10:00:00.000000000Z", 1},
		"buy":           {"buy", "Buy paint", "", "open", "work", "member:1", "", "", 2},
		"quotes-wait-2": {"quotes-wait-2", "3 painters for quotes", "", "waiting", "wait", "member:1", "2027-01-12T09:00:00.000000000Z", "2027-01-05T11:00:00.000000000Z", 3},
		"quotes":        {"quotes", "Pick a painter", "", "open", "work", "member:1", "", "", 4},
		"quotes-wait":   {"quotes-wait", "A step that has the slug", "", "open", "work", "", "", "", 5},
		"deploy-wait":   {"deploy-wait", "production deploy", "", "waiting", "wait", "member:2", "2027-03-08T09:00:00.000000000Z", "2027-01-05T12:00:00.000000000Z", 6},
		"deploy":        {"deploy", "Ship it", "", "open", "work", "member:2", "", "", 7},
		"colour":        {"colour", "Choose a colour", "", "waiting", "work", "agent", "", "", 8},
	}
	for sl, w := range want {
		if got[sl] != w {
			t.Errorf("step %s:\n got %+v\nwant %+v", sl, got[sl], w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("%d steps, want %d: %v", len(got), len(want), got)
	}

	// Each step comes after its new step, keeping what it came after.
	var after []string
	rows, err = db.Query(`SELECT s.slug || '>' || a.slug FROM step_after l JOIN steps s ON s.id = l.step_id
		JOIN steps a ON a.id = l.after_step_id ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var l string
		if err := rows.Scan(&l); err != nil {
			t.Fatal(err)
		}
		after = append(after, l)
	}
	rows.Close() //nolint:errcheck
	if w := "buy>buy-timer deploy>deploy-wait quotes>buy quotes>quotes-wait-2"; strings.Join(after, " ") != w {
		t.Errorf("after links: %s\nwant %s", strings.Join(after, " "), w)
	}

	// The old waits ended; the new steps wait until their due. The ask stays.
	var waits []string
	rows, err = db.Query(`SELECT s.slug || ' ' || w.flavor || ' ' || COALESCE(w.until, '-') || ' ' || IIF(w.resolved_at IS NULL, 'current', 'ended')
		FROM waits w JOIN steps s ON s.id = w.step_id ORDER BY w.id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var w string
		if err := rows.Scan(&w); err != nil {
			t.Fatal(err)
		}
		waits = append(waits, w)
	}
	rows.Close() //nolint:errcheck
	wantWaits := []string{
		"buy wait 2027-03-01T08:00:00.000000000Z ended",
		"quotes wait 2027-01-12T09:00:00.000000000Z ended",
		"deploy wait - ended",
		"colour ask - current",
		"buy-timer wait 2027-03-01T08:00:00.000000000Z current",
		"quotes-wait-2 wait 2027-01-12T09:00:00.000000000Z current",
		"deploy-wait wait 2027-03-08T09:00:00.000000000Z current",
	}
	if strings.Join(waits, "\n") != strings.Join(wantWaits, "\n") {
		t.Errorf("waits:\n%s\nwant\n%s", strings.Join(waits, "\n"), strings.Join(wantWaits, "\n"))
	}

	// History says so, by nobody: an added step and an edited one per pause.
	var kinds []string
	rows, err = db.Query(`SELECT kind || IIF(actor_id IS NULL, '', ' by someone') FROM history ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatal(err)
		}
		kinds = append(kinds, k)
	}
	rows.Close() //nolint:errcheck
	if w := "step.added step.edited step.added step.edited step.added step.edited"; strings.Join(kinds, " ") != w {
		t.Errorf("history: %s\nwant %s", strings.Join(kinds, " "), w)
	}

	// The kinds' rules hold from now on.
	for _, q := range []string{
		`UPDATE steps SET owner_kind = 'human' WHERE slug = 'buy-timer'`,
		`UPDATE steps SET due = NULL WHERE slug = 'deploy-wait'`,
		`UPDATE steps SET within = '3d' WHERE slug = 'buy'`,
		`UPDATE steps SET kind = 'sleep' WHERE slug = 'buy'`,
		`UPDATE steps SET every = '1d' WHERE slug = 'buy-timer'`,
	} {
		if _, err := db.Exec(q); err == nil {
			t.Errorf("%s: took it", q)
		}
	}
}

// Migration 5 rebuilds attention to take the overdue reason, keeping every
// item, open and cleared, and adds the column that reports a wait step past
// its due once.
func TestMigration5_WaitsAreReportedPastTheirDue(t *testing.T) {
	const at = "2027-01-04T09:00:00.000000000Z"
	db := migrateFrom(t, migrations, 4, func(t *testing.T, db *sql.DB) {
		if _, err := db.Exec(`
INSERT INTO members (id, handle, display_name, kind, created_at) VALUES (1, 'ada', 'Ada', 'human', '` + at + `');
INSERT INTO boards (id, slug, name, created_at) VALUES (1, 'home', 'Home', '` + at + `');
INSERT INTO tasks (id, board_id, slug, title, state, driver_id, created_by, created_at, updated_at) VALUES
  (1, 1, 'paint', 'Paint the house', 'active', 1, 1, '` + at + `', '` + at + `');
INSERT INTO sections (id, task_id, slug, title, position) VALUES (1, 1, 'main', '', 1);
INSERT INTO steps (id, task_id, slug, section_id, position, title, kind, due, created_by, created_at, updated_at) VALUES
  (1, 1, 'quotes', 1, 1, 'Quotes in', 'wait', '` + at + `', 1, '` + at + `', '` + at + `');
INSERT INTO history (id, board_id, task_id, actor_id, at, kind) VALUES (1, 1, 1, 1, '` + at + `', 'attention.added');
INSERT INTO attention (id, task_id, member_id, step_id, reason_kind, reason_text, source_history_id, created_at, cleared_at, cleared_by) VALUES
  (1, 1, 1, NULL, 'mention', 'look', 1, '` + at + `', NULL, NULL),
  (2, 1, 1, 1, 'manual', 'chase', 1, '` + at + `', '` + at + `', 1);
`); err != nil {
			t.Fatal(err)
		}
	}, 5)
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM attention WHERE (id = 1 AND cleared_at IS NULL AND reason_text = 'look')
		OR (id = 2 AND step_id = 1 AND cleared_by = 1)`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("kept %d items, %v", n, err)
	}
	if _, err := db.Exec(`INSERT INTO attention (task_id, member_id, step_id, reason_kind, source_history_id, created_at)
		VALUES (1, 1, 1, 'overdue', 1, '` + at + `')`); err != nil {
		t.Fatalf("an overdue item: %v", err)
	}
	var overdue sql.NullString
	if err := db.QueryRow(`SELECT overdue_at FROM steps WHERE id = 1`).Scan(&overdue); err != nil || overdue.Valid {
		t.Fatalf("overdue_at %v, %v", overdue, err)
	}
}

// Migration 6 gives the asks current at the upgrade a due two days after
// it; past asks and waits get none.
func TestMigration6_AsksHaveDues(t *testing.T) {
	const at = "2027-01-04T09:00:00.000000000Z"
	db := migrateFrom(t, migrations, 5, func(t *testing.T, db *sql.DB) {
		if _, err := db.Exec(`
INSERT INTO members (id, handle, display_name, kind, created_at) VALUES (1, 'ada', 'Ada', 'human', '` + at + `');
INSERT INTO boards (id, slug, name, created_at) VALUES (1, 'home', 'Home', '` + at + `');
INSERT INTO tasks (id, board_id, slug, title, state, driver_id, created_by, created_at, updated_at) VALUES
  (1, 1, 'paint', 'Paint the house', 'active', 1, 1, '` + at + `', '` + at + `');
INSERT INTO sections (id, task_id, slug, title, position) VALUES (1, 1, 'main', '', 1);
INSERT INTO steps (id, task_id, slug, section_id, position, title, state, created_by, created_at, updated_at) VALUES
  (1, 1, 'colour', 1, 1, 'Colour', 'waiting', 1, '` + at + `', '` + at + `'),
  (2, 1, 'budget', 1, 2, 'Budget', 'open', 1, '` + at + `', '` + at + `');
INSERT INTO steps (id, task_id, slug, section_id, position, title, state, kind, due, started_at, created_by, created_at, updated_at) VALUES
  (3, 1, 'quotes', 1, 3, 'Quotes', 'waiting', 'wait', '2027-02-01T00:00:00.000000000Z', '` + at + `', 1, '` + at + `', '` + at + `');
INSERT INTO waits (id, step_id, flavor, prompt, created_by, created_at, resolved_at) VALUES
  (1, 1, 'ask', 'Which?', 1, '` + at + `', NULL),
  (2, 2, 'ask', 'How much?', 1, '` + at + `', '` + at + `');
INSERT INTO waits (id, step_id, flavor, waiting_on, until, created_by, created_at) VALUES
  (3, 3, 'wait', 'Quotes', '2027-02-01T00:00:00.000000000Z', 1, '` + at + `');
INSERT INTO wait_targets (wait_id, member_id) VALUES (1, 1), (2, 1);
`); err != nil {
			t.Fatal(err)
		}
	}, 6)
	got := map[int]string{}
	rows, err := db.Query(`SELECT id, COALESCE(due, '') FROM waits`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id int
		var due string
		if err := rows.Scan(&id, &due); err != nil {
			t.Fatal(err)
		}
		got[id] = due
	}
	rows.Close() //nolint:errcheck
	want := map[int]string{1: "2027-03-03T09:00:00.000000000Z", 2: "", 3: ""}
	if !maps.Equal(got, want) {
		t.Fatalf("dues %v, want %v (two days after the upgrade)", got, want)
	}
	if _, err := db.Exec(`UPDATE waits SET due = '` + at + `' WHERE id = 3`); err == nil {
		t.Fatal("a wait took a due")
	}
}

// Migration 7 makes every existing token a full one, and adds task
// sessions, one live per member and task, which steps and history name.
func TestMigration7_TaskSessions(t *testing.T) {
	const at = "2027-01-04T09:00:00.000000000Z"
	db := migrateFrom(t, migrations, 6, func(t *testing.T, db *sql.DB) {
		if _, err := db.Exec(`
INSERT INTO members (id, handle, display_name, kind, created_at) VALUES (1, 'pm', 'PM', 'agent', '` + at + `');
INSERT INTO api_tokens (id, member_id, token_hash, label, created_at) VALUES (1, 1, 'h', 'ci', '` + at + `');
INSERT INTO boards (id, slug, name, created_at) VALUES (1, 'home', 'Home', '` + at + `');
INSERT INTO tasks (id, board_id, slug, title, state, driver_id, created_by, created_at, updated_at) VALUES
  (1, 1, 'paint', 'Paint the house', 'active', 1, 1, '` + at + `', '` + at + `');
INSERT INTO sections (id, task_id, slug, title, position) VALUES (1, 1, 'main', '', 1);
INSERT INTO steps (id, task_id, slug, section_id, position, title, state, claimed_by, claimed_at, created_by, created_at, updated_at) VALUES
  (1, 1, 'colour', 1, 1, 'Colour', 'running', 1, '` + at + `', 1, '` + at + `', '` + at + `');
INSERT INTO history (id, board_id, task_id, step_id, actor_id, at, kind) VALUES (1, 1, 1, 1, 1, '` + at + `', 'step.claimed');
`); err != nil {
			t.Fatal(err)
		}
	}, 7)
	var kind string
	if err := db.QueryRow(`SELECT kind FROM api_tokens WHERE id = 1`).Scan(&kind); err != nil || kind != "full" {
		t.Fatalf("token kind %q, %v; want full", kind, err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM steps s JOIN history h ON h.step_id = s.id
		WHERE s.session_id IS NULL AND h.session_id IS NULL`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("%d rows without a session, %v", n, err)
	}
	if _, err := db.Exec(`
INSERT INTO task_sessions (id, member_id, task_id, token_id, label, created_at, last_seen_at) VALUES (1, 1, 1, 1, 'wt', '` + at + `', '` + at + `');
UPDATE steps SET session_id = 1 WHERE id = 1;`); err != nil {
		t.Fatalf("a session: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO task_sessions (member_id, task_id, created_at, last_seen_at) VALUES (1, 1, '` + at + `', '` + at + `')`); err == nil {
		t.Fatal("a second live session on the same task")
	}
	if _, err := db.Exec(`UPDATE api_tokens SET kind = 'other' WHERE id = 1`); err == nil {
		t.Fatal("a token took an unknown kind")
	}
}

// Migration 8 adds pushbacks, rounds, replacements and prepared rework: a
// task from before reads with none of them, and a gate's keys are its own.
// It rebuilds attention to take the pushed_back reason, keeping every item.
func TestMigration8_PushbacksRoundsAndRework(t *testing.T) {
	const at = "2027-01-04T09:00:00.000000000Z"
	db := migrateFrom(t, migrations, 7, func(t *testing.T, db *sql.DB) {
		if _, err := db.Exec(`
INSERT INTO members (id, handle, display_name, kind, created_at) VALUES (1, 'ada', 'Ada', 'human', '` + at + `');
INSERT INTO boards (id, slug, name, created_at) VALUES (1, 'home', 'Home', '` + at + `');
INSERT INTO tasks (id, board_id, slug, title, state, driver_id, created_by, created_at, updated_at) VALUES
  (1, 1, 'paint', 'Paint the house', 'active', 1, 1, '` + at + `', '` + at + `');
INSERT INTO sections (id, task_id, slug, title, position) VALUES (1, 1, 'main', '', 1);
INSERT INTO steps (id, task_id, slug, section_id, position, title, state, created_by, created_at, updated_at) VALUES
  (1, 1, 'order', 1, 1, 'Order paint', 'done', 1, '` + at + `', '` + at + `');
INSERT INTO steps (id, task_id, slug, section_id, position, title, state, kind, due, started_at, created_by, created_at, updated_at) VALUES
  (2, 1, 'delivered', 1, 2, 'Paint delivered', 'waiting', 'wait', '2027-02-01T00:00:00.000000000Z', '` + at + `', 1, '` + at + `', '` + at + `');
INSERT INTO step_after (step_id, after_step_id) VALUES (2, 1);
INSERT INTO comments (id, task_id, step_id, author_id, body, created_at) VALUES (1, 1, 2, 1, 'Out of Falu red', '` + at + `');
INSERT INTO history (id, board_id, task_id, actor_id, at, kind) VALUES (1, 1, 1, 1, '` + at + `', 'attention.added');
INSERT INTO attention (id, task_id, member_id, step_id, reason_kind, reason_text, source_history_id, created_at, cleared_at, cleared_by) VALUES
  (1, 1, 1, NULL, 'mention', 'look', 1, '` + at + `', NULL, NULL),
  (2, 1, 1, 2, 'overdue', 'late', 1, '` + at + `', '` + at + `', 1);
`); err != nil {
			t.Fatal(err)
		}
	}, 8)
	ctx := context.Background()
	r := Reader{q: db}
	// Read as version 8 has them: Reader.Steps reads later columns too.
	type row struct {
		id           int64
		slug, rework string
	}
	var got []row
	rows, err := db.Query(`SELECT id, slug, COALESCE(rework, '') FROM steps ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var x row
		if err := rows.Scan(&x.id, &x.slug, &x.rework); err != nil {
			t.Fatal(err)
		}
		got = append(got, x)
	}
	if err := rows.Close(); err != nil || len(got) != 2 {
		t.Fatalf("%d steps, %v", len(got), err)
	}
	for _, x := range got {
		if x.rework != "" {
			t.Errorf("step %s has rework %q", x.slug, x.rework)
		}
		if in, err := r.InRound(ctx, x.id); err != nil || in {
			t.Errorf("step %s in a round: %v, %v", x.slug, in, err)
		}
	}
	if x, err := r.Replacements(ctx, 1); err != nil || len(x) != 0 {
		t.Errorf("replacements %v, %v", x, err)
	}
	if n := count(t, db, "pushbacks"); n != 0 {
		t.Errorf("%d pushbacks", n)
	}
	if _, err := db.Exec(`
UPDATE steps SET rework = '[{"title":"Find another store"}]' WHERE id = 2;
INSERT INTO pushbacks (id, task_id, gate_id, number, turn_started_at, pushed_back_at, pushed_back_by, comment_id, key) VALUES
  (1, 1, 2, 1, '` + at + `', '` + at + `', 1, 1, 'mail-1'),
  (2, 1, 2, 2, '` + at + `', '` + at + `', 1, 1, NULL),
  (3, 1, 2, 3, '` + at + `', '` + at + `', 1, 1, NULL);
INSERT INTO round_steps (step_id, pushback_id) VALUES (1, 1);
INSERT INTO replacements (step_id, by_id) VALUES (2, 1);`); err != nil {
		t.Fatalf("a pushback, a round and a replacement: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO pushbacks (task_id, gate_id, number, turn_started_at, pushed_back_at, pushed_back_by, comment_id, key)
		VALUES (1, 2, 4, '` + at + `', '` + at + `', 1, 1, 'mail-1')`); err == nil {
		t.Error("a gate took the same key twice")
	}
	if _, err := db.Exec(`INSERT INTO round_steps (step_id, pushback_id) VALUES (1, 2)`); err == nil {
		t.Error("a step went in two rounds")
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM attention WHERE (id = 1 AND cleared_at IS NULL AND reason_text = 'look')
		OR (id = 2 AND step_id = 2 AND reason_kind = 'overdue' AND cleared_by = 1)`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("kept %d items, %v", n, err)
	}
	if _, err := db.Exec(`INSERT INTO attention (task_id, member_id, step_id, reason_kind, source_history_id, created_at)
		VALUES (1, 1, 2, 'pushed_back', 1, '` + at + `')`); err != nil {
		t.Fatalf("a pushed_back item: %v", err)
	}
}

// Migration 9 adds step params: a step from before has none, and a timer
// takes none.
func TestMigration9_StepParams(t *testing.T) {
	const at = "2027-01-04T09:00:00.000000000Z"
	db := migrateFrom(t, migrations, 8, func(t *testing.T, db *sql.DB) {
		if _, err := db.Exec(`
INSERT INTO members (id, handle, display_name, kind, created_at) VALUES (1, 'ada', 'Ada', 'human', '` + at + `');
INSERT INTO boards (id, slug, name, created_at) VALUES (1, 'home', 'Home', '` + at + `');
INSERT INTO tasks (id, board_id, slug, title, state, driver_id, created_by, created_at, updated_at) VALUES
  (1, 1, 'paint', 'Paint the house', 'active', 1, 1, '` + at + `', '` + at + `');
INSERT INTO sections (id, task_id, slug, title, position) VALUES (1, 1, 'main', '', 1);
INSERT INTO steps (id, task_id, slug, section_id, position, title, state, created_by, created_at, updated_at, rework) VALUES
  (1, 1, 'order', 1, 1, 'Order paint', 'open', 1, '` + at + `', '` + at + `', '[{"title":"Order again"}]');
INSERT INTO steps (id, task_id, slug, section_id, position, title, state, kind, due, created_by, created_at, updated_at) VALUES
  (2, 1, 'dries', 1, 2, 'Paint dries', 'open', 'timer', '2027-02-01T00:00:00.000000000Z', 1, '` + at + `', '` + at + `');
`); err != nil {
			t.Fatal(err)
		}
	}, 9)
	// Read as version 9 has them: Reader.Steps reads later columns too.
	rows, err := db.Query(`SELECT slug, COALESCE(rework, ''), COALESCE(params, '') FROM steps ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	var reworks []string
	for rows.Next() {
		var sl, rework, params string
		if err := rows.Scan(&sl, &rework, &params); err != nil {
			t.Fatal(err)
		}
		if params != "" {
			t.Errorf("step %s has params %q", sl, params)
		}
		reworks = append(reworks, rework)
	}
	if err := rows.Close(); err != nil || len(reworks) != 2 {
		t.Fatalf("%d steps, %v", len(reworks), err)
	}
	if reworks[0] != `[{"title":"Order again"}]` {
		t.Errorf("rework %q", reworks[0])
	}
	if _, err := db.Exec(`UPDATE steps SET params = '[{"key":"pr_url","value":"https://example.com/1"}]' WHERE id = 1`); err != nil {
		t.Fatalf("params on a work step: %v", err)
	}
	if _, err := db.Exec(`UPDATE steps SET params = '[{"key":"x","value":"y"}]' WHERE id = 2`); err == nil {
		t.Error("a timer took params")
	}
}

// Migration 10 adds groups of steps: a task from before has none, and its
// steps keep their slugs, sections and positions.
func TestMigration10_GroupsOfSteps(t *testing.T) {
	const at = "2027-01-04T09:00:00.000000000Z"
	db := migrateFrom(t, migrations, 9, func(t *testing.T, db *sql.DB) {
		if _, err := db.Exec(`
INSERT INTO members (id, handle, display_name, kind, created_at) VALUES (1, 'ada', 'Ada', 'human', '` + at + `');
INSERT INTO boards (id, slug, name, created_at) VALUES (1, 'home', 'Home', '` + at + `');
INSERT INTO tasks (id, board_id, slug, title, state, driver_id, created_by, created_at, updated_at) VALUES
  (1, 1, 'paint', 'Paint the house', 'active', 1, 1, '` + at + `', '` + at + `');
INSERT INTO sections (id, task_id, slug, title, position) VALUES (1, 1, 'main', '', 1), (2, 1, 'later', 'Later', 2);
INSERT INTO steps (id, task_id, slug, section_id, position, title, state, created_by, created_at, updated_at, params) VALUES
  (1, 1, 'order', 1, 1, 'Order paint', 'done', 1, '` + at + `', '` + at + `', '[{"key":"shop","value":"north"}]'),
  (2, 1, 'paint', 1, 2, 'Paint', 'open', 1, '` + at + `', '` + at + `', NULL),
  (3, 1, 'tidy', 2, 1, 'Tidy up', 'open', 1, '` + at + `', '` + at + `', NULL);
INSERT INTO step_after (step_id, after_step_id) VALUES (2, 1), (3, 2);
`); err != nil {
			t.Fatal(err)
		}
	}, 10)
	ctx := context.Background()
	r := Reader{q: db}
	steps, err := r.Steps(ctx, 1)
	if err != nil || len(steps) != 3 {
		t.Fatalf("steps %v, %v", steps, err)
	}
	var got []string
	for _, s := range steps {
		got = append(got, fmt.Sprintf("%s:%d:%d:%d", s.Slug, s.SectionID, s.Position, s.GroupID))
	}
	if want := "order:1:1:0 paint:1:2:0 tidy:2:1:0"; strings.Join(got, " ") != want {
		t.Errorf("steps %q, want %q", strings.Join(got, " "), want)
	}
	if steps[0].Params != `[{"key":"shop","value":"north"}]` {
		t.Errorf("params %q", steps[0].Params)
	}
	if gs, err := r.Groups(ctx, 1); err != nil || len(gs) != 0 {
		t.Errorf("groups %v, %v", gs, err)
	}
	if taken, err := r.NameTaken(ctx, 1, "paint"); err != nil || !taken {
		t.Errorf("paint taken %v, %v", taken, err)
	}
	if _, err := db.Exec(`
INSERT INTO step_groups (id, task_id, slug, title, created_by, created_at, updated_at) VALUES (1, 1, 'walls', 'Paint the walls', 1, '` + at + `', '` + at + `');
UPDATE steps SET group_id = 1 WHERE id = 2;`); err != nil {
		t.Fatalf("a group: %v", err)
	}
	if taken, err := r.NameTaken(ctx, 1, "walls"); err != nil || !taken {
		t.Errorf("walls taken %v, %v", taken, err)
	}
	if _, err := db.Exec(`INSERT INTO step_groups (task_id, slug, title, created_by, created_at, updated_at)
		VALUES (1, 'walls', 'Again', 1, '` + at + `', '` + at + `')`); err == nil {
		t.Error("a task took a group slug twice")
	}
}

// Migration 11 gives a task session a URL: the sessions from before have
// none, live or ended.
func TestMigration11_SessionURL(t *testing.T) {
	const at = "2027-01-04T09:00:00.000000000Z"
	db := migrateFrom(t, migrations, 10, func(t *testing.T, db *sql.DB) {
		if _, err := db.Exec(`
INSERT INTO members (id, handle, display_name, kind, created_at) VALUES (1, 'pm', 'PM', 'agent', '` + at + `');
INSERT INTO boards (id, slug, name, created_at) VALUES (1, 'home', 'Home', '` + at + `');
INSERT INTO tasks (id, board_id, slug, title, state, driver_id, created_by, created_at, updated_at) VALUES
  (1, 1, 'paint', 'Paint the house', 'active', 1, 1, '` + at + `', '` + at + `');
INSERT INTO task_sessions (id, member_id, task_id, label, created_at, last_seen_at, ended_at, ended_reason) VALUES
  (1, 1, 1, 'wt-a', '` + at + `', '` + at + `', '` + at + `', 'deactivated'),
  (2, 1, 1, 'wt-b', '` + at + `', '` + at + `', NULL, NULL);
`); err != nil {
			t.Fatal(err)
		}
	}, 11)
	r := Reader{q: db}
	for _, id := range []int64{1, 2} {
		x, err := r.TaskSessionByID(context.Background(), id)
		if err != nil || x.URL != "" || x.Label == "" {
			t.Errorf("session %d: %+v, %v", id, x, err)
		}
	}
}
