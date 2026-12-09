// What a wait step or a timer says about itself, as rules with no React:
// where it stands, how far it has got towards its due, and the few words a
// row says about it. Kept apart so they can be tested under node.

import { dayIndex, moment, shortDate } from '../time.ts';

export type StepKind = 'work' | 'wait' | 'timer';

type WaitLike = {
  kind?: StepKind;
  state: 'open' | 'running' | 'waiting' | 'done' | 'dropped';
  ready?: boolean;
  started_at?: string;
  due?: string;
  wait?: {
    flavor: 'ask' | 'wait';
    created_at?: string;
    due?: string;
    look?: boolean;
  } | null;
};

// watches says whether a step is watched rather than worked: a wait step
// or a timer. Their marks are diamonds, whoever owns them.
export function watches(step: { kind?: StepKind }): boolean {
  return step.kind === 'wait' || step.kind === 'timer';
}

// waitOverdue: a wait step that has started and is past its due, still to
// happen. Timers never are (the clock completes them at their due), nor
// work steps here: their due makes no events.
export function waitOverdue(step: WaitLike, now: Date): boolean {
  return (
    step.kind === 'wait' &&
    !!step.started_at &&
    !!step.due &&
    new Date(step.due) <= now &&
    (step.state === 'open' || step.state === 'waiting')
  );
}

// askOverdue: the step is paused on an ask whose due has passed.
export function askOverdue(step: WaitLike, now: Date): boolean {
  return (
    step.state === 'waiting' &&
    step.wait?.flavor === 'ask' &&
    !!step.wait.due &&
    new Date(step.wait.due) <= now
  );
}

export type WaitPhase =
  | 'before' // its turn has not come
  | 'waiting' // waiting until its next look, or a timer until its due
  | 'look' // its owner's turn to look: did it happen?
  | 'overdue'
  | 'asked' // paused on an ask
  | 'done'
  | 'dropped';

// waitPhase is where a wait step or timer stands.
export function waitPhase(step: WaitLike, now: Date): WaitPhase {
  if (step.state === 'done' || step.state === 'dropped') return step.state;
  if (step.state === 'waiting' && step.wait?.flavor === 'ask') return 'asked';
  if (waitOverdue(step, now)) return 'overdue';
  if (step.state === 'waiting') return 'waiting';
  if (!step.started_at) return 'before';
  return step.kind === 'timer' ? 'waiting' : 'look';
}

// dueFraction is how far a started wait has got from its turn to its due,
// from 0 to 1: how full its diamond is drawn.
export function dueFraction(
  step: { started_at?: string; due?: string },
  now: Date
): number {
  if (!step.started_at || !step.due) return 0;
  const start = new Date(step.started_at).getTime();
  const span = new Date(step.due).getTime() - start;
  if (span <= 0) return 1;
  return Math.min(1, Math.max(0, (now.getTime() - start) / span));
}

const units: Record<string, [string, string]> = {
  m: ['minute', 'minutes'],
  h: ['hour', 'hours'],
  d: ['day', 'days'],
  w: ['week', 'weeks'],
};

// durationWords reads a duration as Koll keeps one (30m, 2h, 5d, 1w) as
// words: "5 days". Anything else is given back as it is.
export function durationWords(d: string | undefined): string {
  const m = /^(\d+)([mhdw])$/.exec(d ?? '');
  if (!m) return d ?? '';
  const n = Number(m[1]);
  return `${n} ${units[m[2]][n === 1 ? 0 : 1]}`;
}

// spanWords is a length of time, roughly, in its largest whole unit:
// "6 days", "3 hours", "20 minutes", "a moment".
export function spanWords(ms: number): string {
  const min = Math.floor(ms / 60_000);
  const plural = (n: number, u: string) => `${n} ${u}${n === 1 ? '' : 's'}`;
  if (min < 1) return 'a moment';
  if (min < 60) return plural(min, 'minute');
  const h = Math.floor(min / 60);
  if (h < 24) return plural(h, 'hour');
  return plural(Math.floor(h / 24), 'day');
}

// lateWords says how late an overdue wait is: "2 days late".
export function lateWords(due: string, now: Date): string {
  const ms = now.getTime() - new Date(due).getTime();
  return ms < 60_000 ? 'Late' : `${spanWords(ms)} late`;
}

// tookWords says how long a finished wait took from its turn.
export function tookWords(
  started: string | undefined,
  finished: string | undefined
): string | undefined {
  if (!started || !finished) return undefined;
  const ms = new Date(finished).getTime() - new Date(started).getTime();
  return `Took ${spanWords(Math.max(0, ms))}`;
}

// dayOf counts calendar days from a wait's turn to its due: "Day 3 of 5".
// A wait of less than two days has no days to count, and says nothing.
export function dayOf(
  started: string,
  due: string,
  now: Date,
  tz: string
): string | undefined {
  const first = dayIndex(new Date(started), tz);
  const total = dayIndex(new Date(due), tz) - first;
  if (total < 2) return undefined;
  const day = Math.min(total, dayIndex(now, tz) - first + 1);
  return `Day ${day} of ${total}`;
}

// lastLook is when the owner last said "not yet": the current wait is a
// look's.
export function lastLook(step: WaitLike): string | undefined {
  const w = step.wait;
  if (step.state !== 'waiting' || w?.flavor !== 'wait' || !w.look) {
    return undefined;
  }
  return w.created_at;
}

// lookedWords: "looked today", "looked Tue".
export function lookedWords(at: string, now: Date, tz: string): string {
  return `looked ${shortDate(new Date(at), now, tz)}`;
}

// untilWords: when a timer ends, or a wait's next look: "Until Thu 14:00".
export function untilWords(at: string, now: Date, tz: string): string {
  return `Until ${moment(new Date(at), now, tz)}`;
}

export type TimeGroup = 'late' | 'today' | 'week' | 'later';

// timeGroup sorts a time into the Waiting view's groups: already passed,
// later today, within the coming week, or after that.
export function timeGroup(
  at: string | undefined,
  now: Date,
  tz: string
): TimeGroup {
  if (!at) return 'later';
  const t = new Date(at);
  if (t <= now) return 'late';
  const days = dayIndex(t, tz) - dayIndex(now, tz);
  if (days === 0) return 'today';
  if (days < 7) return 'week';
  return 'later';
}

type WaitingLike = {
  kind: 'wait' | 'ask' | 'running';
  overdue?: boolean;
  look_due?: boolean;
  since: string;
  until?: string;
  due?: string;
};

// waitingWhen is the time that places a Waiting item: a wait's next look
// (a timer's end), or when its look came; an ask's due; the due of a step
// others hold.
export function waitingWhen(it: WaitingLike): string | undefined {
  if (it.kind !== 'wait') return it.due;
  if (it.look_due) return it.since;
  return it.until ?? it.due;
}

// waitingGroup places a Waiting item: anything past its due is late; a
// wait step whose look has come, and not yet late, is today's, as it is
// its owner's to answer now.
export function waitingGroup(
  it: WaitingLike,
  now: Date,
  tz: string
): TimeGroup {
  if (it.overdue) return 'late';
  if (it.look_due) return 'today';
  return timeGroup(waitingWhen(it), now, tz);
}
