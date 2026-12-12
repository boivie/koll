// Where a task's time went, as rules with no React: the strip the server
// reads from history, drawn on to now, and the few words under it.

import { spanWords } from './waits.ts';

export type TimeKind = 'work' | 'ask' | 'world' | 'queue' | 'nothing';

export type Segment = {
  kind: TimeKind;
  from: string;
  to: string;
  steps: SegmentStep[];
};

// A step in a stretch, with the round it was in then: a gate's turn n is
// round n once it has been pushed back, and rework is in its round.
export type SegmentStep = { path: string; title: string; round?: number };

export type Strip = {
  from: string;
  to: string;
  ended: boolean;
  segments: Segment[];
};

// The kinds by precedence: what a moment counts as when several apply.
export const timeKinds: TimeKind[] = [
  'work',
  'ask',
  'world',
  'queue',
  'nothing',
];

export const kindLabel: Record<TimeKind, string> = {
  work: 'Work',
  ask: 'Ask',
  world: 'World',
  queue: 'Queue',
  nothing: 'Nothing',
};

// What a stretch was, in a sentence's opening words.
export const kindWords: Record<TimeKind, string> = {
  work: 'Worked on',
  ask: 'Waiting on an answer',
  world: 'Waiting on the world',
  queue: 'Ready, nobody on it',
  nothing: 'Nothing going on',
};

// stepsWords names a stretch's steps, each with its round, so a gate's
// turns read apart: "PR approved (round 2), Address the review (round 2)".
export function stepsWords(steps: SegmentStep[]): string {
  return steps
    .map((x) => (x.round ? `${x.title} (round ${x.round})` : x.title))
    .join(', ');
}

// drawnTo carries an open task's strip on to now: what the task is doing
// as the server answered goes on until the page hears otherwise. A
// finished task's strip ends where it ended.
export function drawnTo(strip: Strip, now: Date): Segment[] {
  const segs = strip.segments;
  if (strip.ended || segs.length === 0) return segs;
  const last = segs[segs.length - 1];
  if (new Date(last.to) >= now) return segs;
  return [...segs.slice(0, -1), { ...last, to: now.toISOString() }];
}

export function spanMs(s: { from: string; to: string }): number {
  return Math.max(0, new Date(s.to).getTime() - new Date(s.from).getTime());
}

// totals sums the time spent each way.
export function totals(segs: Segment[]): Record<TimeKind, number> {
  const out: Record<TimeKind, number> = {
    work: 0,
    ask: 0,
    world: 0,
    queue: 0,
    nothing: 0,
  };
  for (const s of segs) out[s.kind] += spanMs(s);
  return out;
}

// workShare is the share of the whole that was work, as a whole percent:
// "34% work". A share above 0 is never shown as 0.
export function workShare(t: Record<TimeKind, number>): number {
  const all = timeKinds.reduce((n, k) => n + t[k], 0);
  if (all <= 0 || t.work <= 0) return 0;
  return Math.max(1, Math.round((100 * t.work) / all));
}

// queueWords says how long ready steps waited for someone, in days once it
// is a day or more: "2.5 days in a queue", "3 hours in a queue".
export function queueWords(ms: number): string {
  if (ms < 60_000) return 'No time in a queue';
  return `${lengthWords(ms)} in a queue`;
}

// lengthWords is a length of time, in days to a tenth once it is a day or
// more ("1.7 days"), else as spanWords has it ("3 hours").
export function lengthWords(ms: number): string {
  const days = ms / 86_400_000;
  if (days < 1) return spanWords(ms);
  const d = Math.round(days * 10) / 10;
  return `${d} ${d === 1 ? 'day' : 'days'}`;
}

// readyWords is a ready step's queue age on its row, once it has waited an
// hour: "Ready 3 days". Less than that says nothing.
export function readyWords(
  since: string | undefined,
  now: Date
): string | undefined {
  if (!since) return undefined;
  const ms = now.getTime() - new Date(since).getTime();
  if (ms < 3_600_000) return undefined;
  return `Ready ${spanWords(ms)}`;
}
