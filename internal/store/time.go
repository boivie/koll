package store

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"time"
)

// TimeLayout is the one format an instant is stored in: UTC, a literal Z and
// always nine fraction digits, so every stored instant is 30 bytes wide and
// text order is time order. time.RFC3339Nano trims trailing zeros, which makes
// "…05.5Z" sort before "…05Z"; a zone layout (…Z07:00) writes "+01:00" for a
// non-UTC time. Both break a comparison or an ORDER BY over the column.
const TimeLayout = "2006-01-02T15:04:05.000000000Z"

// errZeroTime is what writing the zero time returns. A zero time reaching a
// column is always a bug upstream: absence is NULL, through NullTime.
var errZeroTime = errors.New("store: refusing to store the zero time; use store.NullTime for an absent instant")

// Time is an instant as a query argument or a scan destination. Writing one
// formats it with TimeLayout, so the canonical format is the only one a column
// gets; reading accepts any RFC 3339 string, so a row written before the format
// was canonical still reads.
type Time struct{ time.Time }

// T wraps t for a query argument.
func T(t time.Time) Time { return Time{t} }

// Value implements driver.Valuer. It refuses the zero time.
func (t Time) Value() (driver.Value, error) {
	if t.IsZero() {
		return nil, errZeroTime
	}
	return FormatTime(t.Time), nil
}

// Scan implements sql.Scanner. It refuses NULL: a nullable column scans into
// NullTime.
func (t *Time) Scan(src any) error {
	if src == nil {
		return errors.New("store: cannot scan NULL into store.Time; use store.NullTime")
	}
	v, err := scanTime(src)
	if err != nil {
		return err
	}
	t.Time = v
	return nil
}

// NullTime is a nullable instant: NULL exactly when !Valid. It exists because
// sql.Null[Time] cannot be used: database/sql rejects the non-driver value
// Null's Value would hand it.
type NullTime struct {
	Time  time.Time
	Valid bool
}

// Value implements driver.Valuer: NULL when !Valid, otherwise as Time does,
// refusing a Valid zero time.
func (n NullTime) Value() (driver.Value, error) {
	if !n.Valid {
		return nil, nil
	}
	return Time{n.Time}.Value()
}

// Scan implements sql.Scanner.
func (n *NullTime) Scan(src any) error {
	if src == nil {
		n.Time, n.Valid = time.Time{}, false
		return nil
	}
	v, err := scanTime(src)
	if err != nil {
		return err
	}
	n.Time, n.Valid = v, true
	return nil
}

// FormatTime is TimeLayout applied to t in UTC, for code that builds a stored
// string outside a query argument (an archive import, a document whose field
// later becomes a column). A query argument is store.T(t) instead.
func FormatTime(t time.Time) string {
	return t.UTC().Format(TimeLayout)
}

// ParseTime parses any RFC 3339 string, with or without a fraction, the way
// Scan reads a column.
func ParseTime(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("store: stored instant %q: %w", s, err)
	}
	return t, nil
}

func scanTime(src any) (time.Time, error) {
	switch v := src.(type) {
	case string:
		return ParseTime(v)
	case []byte:
		return ParseTime(string(v))
	default:
		return time.Time{}, fmt.Errorf("store: cannot scan %T into an instant", src)
	}
}
