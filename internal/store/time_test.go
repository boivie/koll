package store

import (
	"database/sql"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

// openTimeTable opens a real database with one strict table to store instants
// in, so the tests go through the driver rather than calling Value directly.
func openTimeTable(t *testing.T) *sql.DB {
	t.Helper()
	d, err := openSQL(writeDSN(filepath.Join(t.TempDir(), "koll.db")), 1)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { d.Close() }) //nolint:errcheck
	if _, err := d.Exec(`CREATE TABLE times (id INTEGER PRIMARY KEY, at TEXT) STRICT`); err != nil {
		t.Fatalf("create: %v", err)
	}
	return d
}

func storeTime(t *testing.T, d *sql.DB, v any) string {
	t.Helper()
	res, err := d.Exec(`INSERT INTO times (at) VALUES (?)`, v)
	if err != nil {
		t.Fatalf("insert %v: %v", v, err)
	}
	id, _ := res.LastInsertId()
	var s sql.NullString
	if err := d.QueryRow(`SELECT at FROM times WHERE id = ?`, id).Scan(&s); err != nil {
		t.Fatalf("read back: %v", err)
	}
	return s.String
}

func TestTime_RoundTrip(t *testing.T) {
	d := openTimeTable(t)
	want := time.Date(2026, 11, 21, 15, 4, 5, 123456789, time.UTC)
	if _, err := d.Exec(`INSERT INTO times (at) VALUES (?)`, T(want)); err != nil {
		t.Fatal(err)
	}
	var got Time
	if err := d.QueryRow(`SELECT at FROM times`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if !got.Equal(want) {
		t.Fatalf("got %v, want %v", got.Time, want)
	}
}

func TestTime_NonUTCIsStoredWithZ(t *testing.T) {
	d := openTimeTable(t)
	cet := time.FixedZone("CET", 3600)
	got := storeTime(t, d, T(time.Date(2026, 11, 21, 16, 4, 5, 0, cet)))
	if want := "2026-11-21T15:04:05.000000000Z"; got != want {
		t.Fatalf("stored %q, want %q", got, want)
	}
}

func TestTime_WidthIsAlways30(t *testing.T) {
	d := openTimeTable(t)
	for _, ns := range []int{0, 1, 500000000, 120000000, 999999999} {
		got := storeTime(t, d, T(time.Date(2026, 1, 2, 3, 4, 5, ns, time.UTC)))
		if len(got) != 30 {
			t.Errorf("ns=%d: stored %q, width %d", ns, got, len(got))
		}
	}
}

// TestTime_TextOrderIsTimeOrder is the reason the layout keeps trailing zeros:
// under RFC3339Nano "…05.5Z" sorts before "…05Z".
func TestTime_TextOrderIsTimeOrder(t *testing.T) {
	d := openTimeTable(t)
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	instants := []time.Time{
		base.Add(500 * time.Millisecond),
		base,
		base.Add(time.Second),
		base.Add(50 * time.Millisecond),
		base.Add(time.Nanosecond),
	}
	for _, in := range instants {
		storeTime(t, d, T(in))
	}
	rows, err := d.Query(`SELECT at FROM times ORDER BY at`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close() //nolint:errcheck
	var got []time.Time
	for rows.Next() {
		var v Time
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		got = append(got, v.Time)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !sort.SliceIsSorted(got, func(i, j int) bool { return got[i].Before(got[j]) }) {
		t.Fatalf("text order is not time order: %v", got)
	}
}

func TestTime_ScanAcceptsAnyRFC3339(t *testing.T) {
	d := openTimeTable(t)
	want := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, s := range []string{
		want.Format(time.RFC3339),
		want.Format(time.RFC3339Nano),
		want.Format("2006-01-02T15:04:05.000Z07:00"),
		want.In(time.FixedZone("CET", 3600)).Format(time.RFC3339),
	} {
		if _, err := d.Exec(`DELETE FROM times`); err != nil {
			t.Fatal(err)
		}
		if _, err := d.Exec(`INSERT INTO times (at) VALUES (?)`, s); err != nil {
			t.Fatal(err)
		}
		var got Time
		if err := d.QueryRow(`SELECT at FROM times`).Scan(&got); err != nil {
			t.Fatalf("scan %q: %v", s, err)
		}
		if !got.Equal(want) {
			t.Errorf("scan %q: got %v, want %v", s, got.Time, want)
		}
	}
}

func TestTime_ZeroIsRefused(t *testing.T) {
	d := openTimeTable(t)
	if _, err := d.Exec(`INSERT INTO times (at) VALUES (?)`, T(time.Time{})); err == nil {
		t.Fatal("storing the zero Time succeeded")
	}
	if _, err := d.Exec(`INSERT INTO times (at) VALUES (?)`, NullTime{Valid: true}); err == nil {
		t.Fatal("storing a Valid zero NullTime succeeded")
	}
}

func TestNullTime(t *testing.T) {
	d := openTimeTable(t)
	if _, err := d.Exec(`INSERT INTO times (at) VALUES (?)`, NullTime{}); err != nil {
		t.Fatal(err)
	}
	var isNull bool
	if err := d.QueryRow(`SELECT at IS NULL FROM times`).Scan(&isNull); err != nil {
		t.Fatal(err)
	}
	if !isNull {
		t.Fatal("NullTime{} was not stored as NULL")
	}
	var n NullTime
	if err := d.QueryRow(`SELECT at FROM times`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n.Valid {
		t.Fatalf("NULL scanned as Valid: %v", n.Time)
	}
	var tt Time
	if err := d.QueryRow(`SELECT at FROM times`).Scan(&tt); err == nil {
		t.Fatal("NULL scanned into store.Time without an error")
	}

	want := time.Date(2026, 1, 2, 3, 4, 5, 6, time.UTC)
	got := storeTime(t, d, NullTime{Time: want, Valid: true})
	if got != FormatTime(want) {
		t.Fatalf("stored %q, want %q", got, FormatTime(want))
	}
	if err := d.QueryRow(`SELECT at FROM times WHERE at IS NOT NULL`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if !n.Valid || !n.Time.Equal(want) {
		t.Fatalf("scanned %+v, want %v", n, want)
	}
}
