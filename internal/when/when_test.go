package when

import (
	"testing"
	"time"
)

func stockholm(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Stockholm")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestParse(t *testing.T) {
	loc := stockholm(t)
	// Monday 1 March 2027, 10:30 in Stockholm (09:30 UTC).
	now := time.Date(2027, 3, 1, 9, 30, 0, 0, time.UTC)
	for in, want := range map[string]time.Time{
		"2027-03-05":                time.Date(2027, 3, 4, 23, 0, 0, 0, time.UTC),
		"2027-03-05 09:00":          time.Date(2027, 3, 5, 8, 0, 0, 0, time.UTC),
		"2027-03-05T09:00":          time.Date(2027, 3, 5, 8, 0, 0, 0, time.UTC),
		"2027-03-05T09:00:00Z":      time.Date(2027, 3, 5, 9, 0, 0, 0, time.UTC),
		"2027-03-05T09:00Z":         time.Date(2027, 3, 5, 9, 0, 0, 0, time.UTC),
		"2027-03-05T09:00:00+05:00": time.Date(2027, 3, 5, 4, 0, 0, 0, time.UTC),
		"+2h":                       time.Date(2027, 3, 1, 11, 30, 0, 0, time.UTC),
		"+30m":                      time.Date(2027, 3, 1, 10, 0, 0, 0, time.UTC),
		"+3d":                       time.Date(2027, 3, 4, 9, 30, 0, 0, time.UTC),
		"+1w":                       time.Date(2027, 3, 8, 9, 30, 0, 0, time.UTC),
		"today 17:00":               time.Date(2027, 3, 1, 16, 0, 0, 0, time.UTC),
		"tomorrow":                  time.Date(2027, 3, 1, 23, 0, 0, 0, time.UTC),
		"fri 09:00":                 time.Date(2027, 3, 5, 8, 0, 0, 0, time.UTC),
		"Friday":                    time.Date(2027, 3, 4, 23, 0, 0, 0, time.UTC),
		"mon":                       time.Date(2027, 3, 7, 23, 0, 0, 0, time.UTC), // today is Monday: next week's
	} {
		got, err := Parse(in, now, loc)
		if err != nil || !got.Equal(want) {
			t.Errorf("%q: got %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "soon", "fri 25:00", "+3y", "2027-13-01", "+999999d"} {
		_, err := Parse(in, now, loc)
		if _, ok := err.(*Error); !ok {
			t.Errorf("%q: got %v, want an *Error", in, err)
		}
	}
}

// TestParse_DST covers the nights Stockholm changes clocks in 2027: summer
// time starts on 28 March (02:00 becomes 03:00, UTC+1 to UTC+2) and ends on
// 31 October (03:00 becomes 02:00). Wall-clock forms keep the local time;
// hours and minutes are exact durations.
func TestParse_DST(t *testing.T) {
	loc := stockholm(t)
	spring := time.Date(2027, 3, 27, 9, 0, 0, 0, time.UTC)  // Saturday 10:00 local, UTC+1
	autumn := time.Date(2027, 10, 30, 8, 0, 0, 0, time.UTC) // Saturday 10:00 local, UTC+2
	for _, c := range []struct {
		in   string
		now  time.Time
		want time.Time
	}{
		{"+1d", spring, time.Date(2027, 3, 28, 8, 0, 0, 0, time.UTC)},  // 10:00 local again: 23 hours later
		{"+24h", spring, time.Date(2027, 3, 28, 9, 0, 0, 0, time.UTC)}, // 11:00 local
		{"tomorrow 10:00", spring, time.Date(2027, 3, 28, 8, 0, 0, 0, time.UTC)},
		{"sun 09:00", spring, time.Date(2027, 3, 28, 7, 0, 0, 0, time.UTC)},
		{"tomorrow", spring, time.Date(2027, 3, 27, 23, 0, 0, 0, time.UTC)}, // midnight is still UTC+1
		{"2027-03-29 09:00", spring, time.Date(2027, 3, 29, 7, 0, 0, 0, time.UTC)},
		{"+1w", spring, time.Date(2027, 4, 3, 8, 0, 0, 0, time.UTC)},
		{"+1d", autumn, time.Date(2027, 10, 31, 9, 0, 0, 0, time.UTC)}, // 10:00 local again: 25 hours later
		{"+24h", autumn, time.Date(2027, 10, 31, 8, 0, 0, 0, time.UTC)},
		{"sun 09:00", autumn, time.Date(2027, 10, 31, 8, 0, 0, 0, time.UTC)},
		{"2027-11-01", autumn, time.Date(2027, 10, 31, 23, 0, 0, 0, time.UTC)},
	} {
		got, err := Parse(c.in, c.now, loc)
		if err != nil || !got.Equal(c.want) {
			t.Errorf("%q from %v: got %v, %v; want %v", c.in, c.now, got, err, c.want)
		}
	}
}

func TestReadDuration(t *testing.T) {
	for in, want := range map[string]string{"30m": "30m", " 2H ": "2h", "3d": "3d", "1w": "1w"} {
		if got, err := ReadDuration(in); err != nil || got != want {
			t.Errorf("ReadDuration(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "+3d", "0d", "3", "d", "1y", "2 days", "100001d"} {
		if _, err := ReadDuration(in); err == nil {
			t.Errorf("ReadDuration(%q) took it", in)
		}
	}
}

func TestAfter_KeepsTheTimeOfDayAcrossDaylightSaving(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Stockholm")
	if err != nil {
		t.Skip(err)
	}
	from := time.Date(2027, 3, 27, 9, 0, 0, 0, loc) // the day before clocks go forward
	got, err := After("2d", from, loc)
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2027, 3, 29, 9, 0, 0, 0, loc); !got.Equal(want) {
		t.Errorf("After(2d) = %v, want %v", got.In(loc), want)
	}
	if got, _ := After("90m", from, loc); !got.Equal(from.Add(90 * time.Minute)) {
		t.Errorf("After(90m) = %v", got)
	}
}
