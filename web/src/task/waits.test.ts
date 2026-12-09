import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  dayOf,
  dueFraction,
  durationWords,
  lastLook,
  waitingGroup,
  waitingWhen,
  lateWords,
  timeGroup,
  tookWords,
  waitPhase,
  watches,
} from './waits.ts';

const tz = 'Europe/Stockholm';
// A Wednesday, 10:00 in Stockholm.
const now = new Date('2027-03-03T09:00:00Z');

test('waits and timers are watched, work is not', () => {
  assert.equal(watches({ kind: 'wait' }), true);
  assert.equal(watches({ kind: 'timer' }), true);
  assert.equal(watches({ kind: 'work' }), false);
  assert.equal(watches({}), false);
});

test('waitPhase follows a wait step from its turn to its end', () => {
  const base = { kind: 'wait' as const, due: '2027-03-05T09:00:00Z' };
  assert.equal(waitPhase({ ...base, state: 'open' }, now), 'before');
  const started = { ...base, started_at: '2027-03-01T09:00:00Z' };
  assert.equal(
    waitPhase({ ...started, state: 'waiting', wait: { flavor: 'wait' } }, now),
    'waiting'
  );
  assert.equal(waitPhase({ ...started, state: 'open' }, now), 'look');
  assert.equal(
    waitPhase({ ...started, state: 'waiting', wait: { flavor: 'ask' } }, now),
    'asked'
  );
  assert.equal(
    waitPhase({ ...started, due: '2027-03-02T09:00:00Z', state: 'open' }, now),
    'overdue'
  );
  assert.equal(waitPhase({ ...started, state: 'done' }, now), 'done');
});

test('a timer that has started is waiting, never at a look or late', () => {
  const timer = {
    kind: 'timer' as const,
    started_at: '2027-03-01T09:00:00Z',
    due: '2027-03-02T09:00:00Z',
  };
  assert.equal(waitPhase({ ...timer, state: 'open' }, now), 'waiting');
  assert.equal(
    waitPhase({ kind: 'timer', state: 'open', due: timer.due }, now),
    'before'
  );
});

test('dueFraction is how far a wait has got to its due', () => {
  const s = {
    started_at: '2027-03-01T09:00:00Z',
    due: '2027-03-05T09:00:00Z',
  };
  assert.equal(dueFraction(s, now), 0.5);
  assert.equal(dueFraction({ ...s, due: '2027-03-02T09:00:00Z' }, now), 1);
  assert.equal(dueFraction({ due: s.due }, now), 0);
});

test('durations and spans read as words', () => {
  assert.equal(durationWords('5d'), '5 days');
  assert.equal(durationWords('1w'), '1 week');
  assert.equal(durationWords('30m'), '30 minutes');
  assert.equal(lateWords('2027-03-01T08:00:00Z', now), '2 days late');
  assert.equal(lateWords('2027-03-03T06:00:00Z', now), '3 hours late');
  assert.equal(
    tookWords('2027-02-25T09:00:00Z', '2027-03-03T09:00:00Z'),
    'Took 6 days'
  );
});

test('dayOf counts calendar days, only for waits of two days or more', () => {
  assert.equal(
    dayOf('2027-03-01T09:00:00Z', '2027-03-06T09:00:00Z', now, tz),
    'Day 3 of 5'
  );
  assert.equal(
    dayOf('2027-03-03T08:00:00Z', '2027-03-04T09:00:00Z', now, tz),
    undefined
  );
});

test('lastLook is a wait a look began', () => {
  const s = {
    state: 'waiting' as const,
    started_at: '2027-03-01T09:00:00Z',
  };
  assert.equal(
    lastLook({
      ...s,
      wait: { flavor: 'wait', created_at: '2027-03-01T09:00:00Z' },
    }),
    undefined
  );
  assert.equal(
    lastLook({
      ...s,
      wait: { flavor: 'wait', created_at: '2027-03-03T08:00:00Z', look: true },
    }),
    '2027-03-03T08:00:00Z'
  );
});

test('waitingGroup puts an overdue look in Late, a look due in Today', () => {
  const look = {
    kind: 'wait' as const,
    look_due: true,
    since: '2027-03-01T09:00:00Z',
    due: '2027-03-10T09:00:00Z',
  };
  assert.equal(waitingGroup(look, now, tz), 'today');
  assert.equal(waitingGroup({ ...look, overdue: true }, now, tz), 'late');
  assert.equal(waitingWhen(look), '2027-03-01T09:00:00Z');
  const waiting = {
    kind: 'wait' as const,
    since: '2027-03-01T09:00:00Z',
    until: '2027-03-20T09:00:00Z',
    due: '2027-03-25T09:00:00Z',
  };
  assert.equal(waitingGroup(waiting, now, tz), 'later');
});

test('timeGroup sorts times into late, today, this week and later', () => {
  assert.equal(timeGroup('2027-03-03T08:00:00Z', now, tz), 'late');
  assert.equal(timeGroup('2027-03-03T20:00:00Z', now, tz), 'today');
  assert.equal(timeGroup('2027-03-08T20:00:00Z', now, tz), 'week');
  assert.equal(timeGroup('2027-03-10T20:00:00Z', now, tz), 'later');
  assert.equal(timeGroup(undefined, now, tz), 'later');
});
