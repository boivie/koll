import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  groupMeta,
  groupWords,
  moveSpots,
  openGroups,
  ringArc,
  runs,
  splitFinished,
} from './groups.ts';
import type { StepState } from './logic.ts';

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

test('a group ring shows its share done, never less than a tenth', () => {
  assert.equal(ringArc({ done: 0, total: 3 }), 10);
  assert.equal(ringArc({ done: 1, total: 3 }), 33);
  assert.equal(ringArc({ done: 2, total: 3 }), 67);
  assert.equal(ringArc({ done: 3, total: 3 }), 100);
  assert.equal(ringArc({ done: 0, total: 0 }), 10);
});

test('groups unfold by the rule sections follow, and for your turn', () => {
  const s = (group: string, state: StepState, owner = 'claude') => ({
    group,
    state,
    owner,
    ready: state === 'open',
  });
  const steps = [
    s('validate', 'done'),
    s('validate', 'done'),
    s('errors', 'done'),
    s('errors', 'running'),
    s('tests', 'open'),
    s('docs', 'open', 'victor'),
  ];
  const mine = (st: { owner: string; ready: boolean; state: StepState }) =>
    st.state === 'open' && st.ready && st.owner === 'victor';
  // errors is under way and the first with something left; validate is
  // done and tests not reached, so both fold; docs holds victor's turn.
  assert.deepEqual([...openGroups(steps, mine)].sort(), ['docs', 'errors']);
  // Before anything has started, the first group opens.
  const fresh = [s('a', 'open'), s('a', 'open'), s('b', 'open')];
  assert.deepEqual([...openGroups(fresh, () => false)], ['a']);
});

test('a group row names its current step, or how many steps it holds', () => {
  const steps = [
    {
      path: 't/x/c-impl',
      title: 'Implement it',
      group: 'c',
      state: 'done' as const,
      ready: true,
      finished_by: 'claude',
    },
    {
      path: 't/x/c-pr',
      title: 'Open the PR',
      group: 'c',
      state: 'done' as const,
      ready: true,
      finished_by: 'victor',
    },
    {
      path: 't/x/c-merged',
      title: 'PR merged',
      group: 'c',
      state: 'waiting' as const,
      ready: true,
      owner: 'github',
    },
    {
      path: 't/x/d-impl',
      title: 'Implement it',
      group: 'd',
      state: 'open' as const,
      ready: true,
      owner: 'victor',
    },
  ];
  assert.equal(
    groupMeta(
      {
        slug: 'c',
        state: 'under_way',
        progress: { done: 2, total: 3 },
        current: ['t/x/c-merged'],
      },
      steps,
      'victor'
    ),
    'PR merged: waiting · github · 2 of 3'
  );
  assert.equal(
    groupMeta(
      {
        slug: 'd',
        state: 'under_way',
        progress: { done: 0, total: 1 },
        current: ['t/x/d-impl'],
        rounds: 2,
      },
      steps,
      'victor'
    ),
    'Implement it: your turn · 0 of 1 · round 2'
  );
  assert.equal(
    groupMeta(
      { slug: 'c', state: 'done', progress: { done: 3, total: 3 }, rounds: 2 },
      steps,
      'victor'
    ),
    '3 steps · 2 rounds'
  );
  assert.equal(
    groupMeta(
      { slug: 'd', state: 'not_reached', progress: { done: 0, total: 1 } },
      steps,
      'victor'
    ),
    '1 step'
  );
});

test('the editor moves a step within its group, or over a whole group', () => {
  // a, then group g (b, c, d), then e
  const steps = [{}, { group: 'g' }, { group: 'g' }, { group: 'g' }, {}];
  assert.deepEqual(moveSpots(steps, 0), { up: undefined, down: 4 });
  assert.deepEqual(moveSpots(steps, 1), { up: undefined, down: 3 });
  assert.deepEqual(moveSpots(steps, 2), { up: 2, down: 4 });
  assert.deepEqual(moveSpots(steps, 3), { up: 3, down: undefined });
  assert.deepEqual(moveSpots(steps, 4), { up: 2, down: undefined });
  // two steps in no group swap as before
  assert.deepEqual(moveSpots([{}, {}], 1), { up: 1, down: undefined });
  assert.deepEqual(moveSpots([{}, {}], 0), { up: undefined, down: 2 });
});
