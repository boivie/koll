import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  drawnTo,
  queueWords,
  readyWords,
  stepsWords,
  totals,
  workShare,
  type Strip,
} from './strip.ts';

const now = new Date('2027-03-03T12:00:00Z');
const seg = (kind: 'work' | 'queue', from: string, to: string) => ({
  kind,
  from,
  to,
  steps: [],
});

test('an open task is drawn on to now, a finished one is not', () => {
  const strip: Strip = {
    from: '2027-03-03T09:00:00Z',
    to: '2027-03-03T10:00:00Z',
    ended: false,
    segments: [
      seg('queue', '2027-03-03T09:00:00Z', '2027-03-03T09:30:00Z'),
      seg('work', '2027-03-03T09:30:00Z', '2027-03-03T10:00:00Z'),
    ],
  };
  const drawn = drawnTo(strip, now);
  assert.equal(drawn[1].to, now.toISOString());
  assert.equal(totals(drawn).work, 2.5 * 3_600_000);
  assert.deepEqual(drawnTo({ ...strip, ended: true }, now), strip.segments);
});

test('the share of work and the time in a queue', () => {
  const t = { work: 1, ask: 0, world: 2, queue: 1, nothing: 0 };
  assert.equal(workShare(t), 25);
  assert.equal(workShare({ ...t, work: 0 }), 0);
  assert.equal(workShare({ ...t, work: 1, world: 10_000 }), 1);
  assert.equal(queueWords(0), 'No time in a queue');
  assert.equal(queueWords(3 * 3_600_000), '3 hours in a queue');
  assert.equal(queueWords(86_400_000), '1 day in a queue');
  assert.equal(queueWords(2.54 * 86_400_000), '2.5 days in a queue');
});

test('a ready row says how long it has waited, once it is an hour', () => {
  assert.equal(readyWords(undefined, now), undefined);
  assert.equal(readyWords('2027-03-03T11:30:00Z', now), undefined);
  assert.equal(readyWords('2027-03-03T09:00:00Z', now), 'Ready 3 hours');
  assert.equal(readyWords('2027-02-28T12:00:00Z', now), 'Ready 3 days');
});

test('a stretch names each step with the round it was in', () => {
  assert.equal(
    stepsWords([
      { path: 'a/b/pr-approved', title: 'PR approved', round: 2 },
      { path: 'a/b/docs', title: 'Update the docs' },
    ]),
    'PR approved (round 2), Update the docs'
  );
});
