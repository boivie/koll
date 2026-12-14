import { test } from 'node:test';
import assert from 'node:assert/strict';
import { groupWords, runs, splitFinished } from './groups.ts';

test('group words follow koll show', () => {
  const steps = [
    { group: 'validate', state: 'done' as const, round: null },
    { group: 'validate', state: 'done' as const, round: { over: true } },
    { group: 'validate', state: 'done' as const },
    { group: 'validate', state: 'done' as const },
    { group: 'errors', state: 'running' as const },
    { state: 'open' as const },
  ];
  assert.equal(
    groupWords(
      {
        slug: 'validate',
        state: 'done',
        progress: { done: 3, total: 3 },
        rounds: 2,
      },
      steps
    ),
    'Done · 3 steps · 2 rounds'
  );
  assert.equal(
    groupWords(
      { slug: 'errors', state: 'under_way', progress: { done: 0, total: 3 } },
      steps
    ),
    'Under way, 0 of 3'
  );
  assert.equal(
    groupWords(
      {
        slug: 'errors',
        state: 'under_way',
        progress: { done: 2, total: 4 },
        rounds: 2,
      },
      steps
    ),
    'Under way, 2 of 4 · round 2'
  );
  assert.equal(
    groupWords(
      { slug: 'errors', state: 'not_reached', progress: { done: 0, total: 1 } },
      steps
    ),
    'Not reached · 1 step'
  );
});

test('runs keep a group together and steps in none apart', () => {
  const r = runs([
    { slug: 'a' },
    { slug: 'g-1', group: 'g' },
    { slug: 'g-2', group: 'g' },
    { slug: 'b' },
    { slug: 'c' },
    { slug: 'h-1', group: 'h' },
  ]);
  assert.deepEqual(
    r.map((x) => [x.group ?? '', x.steps.map((s) => s.slug)]),
    [
      ['', ['a']],
      ['g', ['g-1', 'g-2']],
      ['', ['b']],
      ['', ['c']],
      ['h', ['h-1']],
    ]
  );
});

test('a plain list keeps a group whole on one side', () => {
  const steps = [
    { slug: 'a', state: 'done' as const },
    { slug: 'g-1', group: 'g', state: 'done' as const },
    { slug: 'g-2', group: 'g', state: 'open' as const },
    { slug: 'h-1', group: 'h', state: 'done' as const },
    { slug: 'h-2', group: 'h', state: 'dropped' as const },
    { slug: 'b', state: 'open' as const },
  ];
  const { live, done } = splitFinished(steps);
  assert.deepEqual(
    live.map((s) => s.slug),
    ['g-1', 'g-2', 'b']
  );
  assert.deepEqual(
    done.map((s) => s.slug),
    ['a', 'h-1', 'h-2']
  );
});
