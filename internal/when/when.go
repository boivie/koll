// Package when reads points in time the way people and agents write them:
// absolute dates and times, offsets from now, and weekdays, in the caller's
// time zone. It reads no clock of its own; the caller passes now.
package when

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Help lists the forms Parse reads, for error messages and help text.
const Help = "2027-03-01, 2027-03-01 09:00, 2027-03-01T09:00:00Z, +2h, +3d, +1w, today 17:00, tomorrow, fri, fri 09:00"

var relative = regexp.MustCompile(`^\+(\d+)([mhdw])$`)

var weekdays = map[string]time.Weekday{
	"sun": time.Sunday, "sunday": time.Sunday, "mon": time.Monday, "monday": time.Monday,
	"tue": time.Tuesday, "tuesday": time.Tuesday, "wed": time.Wednesday, "wednesday": time.Wednesday,
	"thu": time.Thursday, "thursday": time.Thursday, "fri": time.Friday, "friday": time.Friday,
	"sat": time.Saturday, "saturday": time.Saturday,
}

// Error is an input Parse cannot read. Its message says which forms it
// can.
type Error struct{ Input string }

func (e *Error) Error() string {
	return fmt.Sprintf("cannot read %q as a time; use one of: %s", e.Input, Help)
}

// Parse reads s as a point in time and answers it in UTC. Anything without
// an explicit offset is read in loc, the caller's time zone, so the web UI
// and the CLI agree on what "fri 09:00" means. A date alone is the start of
// that day; a weekday is the next such day after today. +Nm and +Nh are
// exact durations; +Nd and +Nw keep the wall-clock time, so "+1d" across a
// daylight-saving change is still the same time tomorrow.
func Parse(s string, now time.Time, loc *time.Location) (time.Time, error) {
	in := strings.ToLower(strings.TrimSpace(s))
	bad := &Error{Input: s}
	if in == "" {
		return time.Time{}, bad
	}
	up := strings.ToUpper(in)
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04Z07:00"} {
		if t, err := time.Parse(layout, up); err == nil {
			return t.UTC(), nil
		}
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, up, loc); err == nil {
			return t.UTC(), nil
		}
	}
	local := now.In(loc)
	if m := relative.FindStringSubmatch(in); m != nil {
		n, err := strconv.Atoi(m[1])
		if err != nil || n > 100000 {
			return time.Time{}, bad
		}
		switch m[2] {
		case "m":
			return now.Add(time.Duration(n) * time.Minute).UTC(), nil
		case "h":
			return now.Add(time.Duration(n) * time.Hour).UTC(), nil
		case "d":
			return local.AddDate(0, 0, n).UTC(), nil
		default:
			return local.AddDate(0, 0, 7*n).UTC(), nil
		}
	}
	day, clock, _ := strings.Cut(in, " ")
	hour, minute := 0, 0
	if clock != "" {
		t, err := time.Parse("15:04", strings.TrimSpace(clock))
		if err != nil {
			return time.Time{}, bad
		}
		hour, minute = t.Hour(), t.Minute()
	}
	at := func(d time.Time) time.Time {
		return time.Date(d.Year(), d.Month(), d.Day(), hour, minute, 0, 0, loc).UTC()
	}
	switch day {
	case "today":
		return at(local), nil
	case "tomorrow":
		return at(local.AddDate(0, 0, 1)), nil
	}
	if wd, ok := weekdays[day]; ok {
		ahead := (int(wd) - int(local.Weekday()) + 7) % 7
		if ahead == 0 {
			ahead = 7
		}
		return at(local.AddDate(0, 0, ahead)), nil
	}
	return time.Time{}, bad
}

// DurationHelp lists the forms ReadDuration reads.
const DurationHelp = "30m, 2h, 3d, 1w"

var duration = regexp.MustCompile(`^(\d+)([mhdw])$`)

// DurationError is a duration ReadDuration cannot read.
type DurationError struct{ Input string }

func (e *DurationError) Error() string {
	return fmt.Sprintf("cannot read %q as a duration; use one of: %s", e.Input, DurationHelp)
}

// ReadDuration checks a duration as people write one (30m, 2h, 3d, 1w) and
// answers it as it is kept: trimmed and in lower case. It is kept as written,
// not as a length of time, because a day is read where it is added (After),
// in a time zone.
func ReadDuration(s string) (string, error) {
	in := strings.ToLower(strings.TrimSpace(s))
	m := duration.FindStringSubmatch(in)
	if m == nil {
		return "", &DurationError{Input: s}
	}
	if n, err := strconv.Atoi(m[1]); err != nil || n < 1 || n > 100000 {
		return "", &DurationError{Input: s}
	}
	return in, nil
}

// After answers the time d (as ReadDuration reads it) after from, read in
// loc as Parse reads +d: minutes and hours are exact, days and weeks keep
// the wall-clock time across a daylight-saving change.
func After(d string, from time.Time, loc *time.Location) (time.Time, error) {
	in, err := ReadDuration(d)
	if err != nil {
		return time.Time{}, err
	}
	return Parse("+"+in, from, loc)
}
