// Times as a glance wants them, in the member's own time zone: "10:42" for
// today, "Fri" within a week, "12 Mar" further off, and the year only when it
// is not this one.

const DAY = 24 * 60 * 60 * 1000;

function parts(d: Date, tz: string) {
  const f = new Intl.DateTimeFormat('en-GB', {
    timeZone: tz,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).formatToParts(d);
  const get = (t: string) => Number(f.find((p) => p.type === t)?.value);
  return { y: get('year'), m: get('month'), d: get('day') };
}

// dayIndex numbers calendar days in tz, so two times can be compared by the
// days between them rather than by 24-hour spans.
export function dayIndex(d: Date, tz: string): number {
  const p = parts(d, tz);
  return Math.round(Date.UTC(p.y, p.m - 1, p.d) / DAY);
}

function fmt(d: Date, tz: string, opts: Intl.DateTimeFormatOptions): string {
  return new Intl.DateTimeFormat('en-GB', { timeZone: tz, ...opts }).format(d);
}

// shortDate is a day: "today", "tomorrow", "yesterday", a weekday within the
// coming week, else "12 Mar" (with the year when it differs).
export function shortDate(when: Date, now: Date, tz: string): string {
  const days = dayIndex(when, tz) - dayIndex(now, tz);
  if (days === 0) return 'today';
  if (days === 1) return 'tomorrow';
  if (days === -1) return 'yesterday';
  if (days > 1 && days < 7) return fmt(when, tz, { weekday: 'short' });
  const sameYear = parts(when, tz).y === parts(now, tz).y;
  return fmt(when, tz, {
    day: 'numeric',
    month: 'short',
    ...(sameYear ? {} : { year: 'numeric' }),
  });
}

// clock is a time of day, 24-hour.
export function clock(when: Date, tz: string): string {
  return fmt(when, tz, { hour: '2-digit', minute: '2-digit', hour12: false });
}

// moment is a point in time: "10:42" today, else its day and time
// ("Fri 09:00", "12 Mar 09:00").
export function moment(when: Date, now: Date, tz: string): string {
  const day = shortDate(when, now, tz);
  if (day === 'today') return clock(when, tz);
  return `${day} ${clock(when, tz)}`;
}

// ago is how long ago, compactly: "now", "5m", "3h", "2d", then a date.
export function ago(when: Date, now: Date, tz: string): string {
  const ms = now.getTime() - when.getTime();
  if (ms < 60_000) return 'now';
  if (ms < 3_600_000) return `${Math.floor(ms / 60_000)}m`;
  if (ms < DAY) return `${Math.floor(ms / 3_600_000)}h`;
  if (ms < 7 * DAY) return `${Math.floor(ms / DAY)}d`;
  return shortDate(when, now, tz);
}

// dueText says when something is due: "due today", "due Fri", "overdue
// since Tue".
export function dueText(due: Date, overdue: boolean, now: Date, tz: string) {
  const day = shortDate(due, now, tz);
  if (overdue) return day === 'today' ? 'overdue' : `overdue since ${day}`;
  return `due ${day}`;
}

// inputTime writes a time the way the server reads it back in the member's
// zone, for a field that edits it: "2027-03-01 09:00".
export function inputTime(when: Date, tz: string): string {
  const p = parts(when, tz);
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${p.y}-${pad(p.m)}-${pad(p.d)} ${clock(when, tz)}`;
}

// readableTimes puts the member's own reading of each RFC 3339 time in a
// text the server wrote for every reader ("due 2027-03-01T08:00:00Z and
// not done"): "due Mon 09:00 and not done".
export function readableTimes(text: string, now: Date, tz: string): string {
  return text.replace(
    /\b\d{4}-\d\d-\d\dT\d\d:\d\d(?::\d\d(?:\.\d+)?)?(?:Z|[+-]\d\d:\d\d)/g,
    (t) => {
      const d = new Date(t);
      return Number.isNaN(d.getTime()) ? t : moment(d, now, tz);
    }
  );
}
