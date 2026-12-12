import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  actions,
  canPause,
  canPushBack,
  completeMention,
  fileView,
  laterSteps,
  matchMembers,
  ownerText,
  status,
  mentionQuery,
  mentions,
  progress,
  openSections,
  roundFolds,
  folds,
  roundOf,
  showSectionHeaders,
  taskTurn,
  turnHint,
  whoseTurn,
  type StepState,
} from './logic.ts';
import type { StepKind } from './waits.ts';

test('a single default section hides its header', () => {
  const steps = [{ state: 'open' as const }];
  assert.equal(
    showSectionHeaders([{ slug: 'steps', title: 'Steps', steps }]),
    false
  );
  assert.equal(
    showSectionHeaders([{ slug: 'steps', title: 'Prep work', steps }]),
    true
  );
  assert.equal(
    showSectionHeaders([
      { slug: 'steps', title: 'Steps', steps },
      { slug: 'b', title: 'B', steps },
    ]),
    true
  );
});

test('progress leaves dropped steps out', () => {
  assert.deepEqual(
    progress([{ state: 'done' }, { state: 'dropped' }, { state: 'open' }]),
    { done: 1, total: 2 }
  );
});

test('sections under way and the next one start open', () => {
  const s = (slug: string, states: StepState[]) => ({
    slug,
    title: slug,
    steps: states.map((state) => ({ state })),
  });
  const open = (...sections: ReturnType<typeof s>[]) => [
    ...openSections(sections),
  ];
  // A new task opens its first section.
  assert.deepEqual(open(s('a', ['open']), s('b', ['open'])), ['a']);
  // A finished section folds and the next opens, though nothing in it moved.
  assert.deepEqual(
    open(s('a', ['done', 'dropped']), s('b', ['open']), s('c', ['open'])),
    ['b']
  );
  // Every section under way is open; one not yet reached is not.
  assert.deepEqual(
    open(
      s('a', ['done', 'open']),
      s('b', ['open']),
      s('c', ['running', 'open']),
      s('d', ['done', 'waiting'])
    ),
    ['a', 'c', 'd']
  );
  // Empty sections are passed over; a finished plan opens nothing.
  assert.deepEqual(open(s('a', []), s('b', ['open'])), ['b']);
  assert.deepEqual(open(s('a', ['done']), s('b', [])), []);
});

test('mentions follow the server rule', () => {
  assert.deepEqual(mentions('@victor and @PM, mail victor@example.com'), [
    'victor',
    'pm',
  ]);
  assert.deepEqual(mentions('(@ana-b) @ana-b'), ['ana-b']);
  assert.deepEqual(mentions('foo.@bar'), []);
});

test('the mention being typed is found at the caret', () => {
  assert.deepEqual(mentionQuery('hi @vi', 6), { start: 3, query: 'vi' });
  assert.deepEqual(mentionQuery('@', 1), { start: 0, query: '' });
  assert.equal(mentionQuery('a@vi', 4), undefined);
  assert.equal(mentionQuery('@vi there', 9), undefined);
});

test('completing a mention replaces the typed part', () => {
  assert.deepEqual(completeMention('hi @vi', 3, 6, 'victor'), {
    text: 'hi @victor ',
    caret: 11,
  });
  assert.deepEqual(completeMention('hi @vi there', 3, 5, 'victor'), {
    text: 'hi @victor there',
    caret: 11,
  });
});

test('members match by handle prefix, then by name', () => {
  const ms = [
    { handle: 'pm', display_name: 'Project manager' },
    { handle: 'victor', display_name: 'Victor Boivie' },
    { handle: 'ana', display_name: 'Ana Victoria' },
  ];
  assert.deepEqual(
    matchMembers(ms, 'vic').map((m) => m.handle),
    ['victor', 'ana']
  );
  assert.equal(matchMembers(ms, '').length, 3);
});

test('actions follow the step state', () => {
  assert.deepEqual(
    actions({ state: 'waiting', wait: { flavor: 'ask' } })[0],
    'answer'
  );
  assert.ok(
    !actions({ state: 'waiting', wait: { flavor: 'wait' } }).includes('answer')
  );
  assert.deepEqual(actions({ state: 'done' }), ['reopen']);
  assert.ok(actions({ state: 'running' }).includes('release'));
});

test('wait steps are said to have happened or not yet; timers only end', () => {
  assert.deepEqual(actions({ kind: 'wait', state: 'open' }), [
    'complete',
    'drop',
  ]);
  assert.deepEqual(
    actions({ kind: 'wait', state: 'open', started_at: '2027-03-01' }),
    ['complete', 'notyet', 'pushback', 'drop']
  );
  assert.deepEqual(
    actions({ kind: 'wait', state: 'waiting', wait: { flavor: 'wait' } }),
    ['complete', 'notyet', 'pushback', 'resume', 'drop']
  );
  assert.deepEqual(actions({ kind: 'timer', state: 'waiting' }), [
    'complete',
    'drop',
  ]);
  assert.deepEqual(actions({ kind: 'timer', state: 'open' }), ['drop']);
  assert.ok(actions({ kind: 'work', state: 'open' }).includes('wait'));
});

test('a step that is not ready is not started, unless only timers hold it', () => {
  type After = { kind: StepKind; state: StepState };
  const timer: After = { kind: 'timer', state: 'waiting' };
  const work: After = { kind: 'work', state: 'open' };
  const done: After = { kind: 'work', state: 'done' };
  const held = (after: After[]) => ({
    kind: 'work' as const,
    state: 'open' as const,
    ready: false,
    task_state: 'active',
    after,
  });
  assert.deepEqual(actions(held([timer, done])), ['startnow', 'wait', 'drop']);
  assert.deepEqual(actions(held([timer, work])), ['wait', 'drop']);
  assert.deepEqual(actions({ ...held([timer]), task_state: 'on_hold' }), [
    'wait',
    'drop',
  ]);
  assert.deepEqual(actions({ ...held([{ kind: 'timer', state: 'open' }]) }), [
    'wait',
    'drop',
  ]);
  assert.ok(actions({ ...held([done]), ready: true }).includes('claim'));
});

test('a turn that has come can end in no, except in a round or on a timer', () => {
  const look = {
    kind: 'wait' as const,
    state: 'open' as const,
    started_at: 'x',
  };
  assert.equal(canPushBack(look), true);
  assert.equal(canPushBack({ ...look, started_at: undefined }), false);
  assert.equal(
    canPushBack({ kind: 'wait', state: 'waiting', wait: { flavor: 'ask' } }),
    false
  );
  assert.equal(canPushBack({ kind: 'work', state: 'open', ready: true }), true);
  assert.equal(
    canPushBack({ kind: 'work', state: 'open', ready: false }),
    false
  );
  assert.equal(canPushBack({ kind: 'work', state: 'running' }), true);
  assert.equal(canPushBack({ kind: 'timer', state: 'waiting' }), false);
  assert.equal(
    canPushBack({ kind: 'work', state: 'running', round: { number: 2 } }),
    false
  );
  assert.deepEqual(
    actions({ kind: 'work', state: 'open', ready: true }).slice(0, 2),
    ['complete', 'pushback']
  );
});

test('a held gate offers work in front of it or another way', () => {
  assert.deepEqual(actions({ kind: 'wait', state: 'open', held: true }), [
    'complete',
    'front',
    'instead',
  ]);
  assert.deepEqual(
    actions({ kind: 'work', state: 'open', ready: false, held: true }),
    ['front', 'instead']
  );
});

test('a row names a rework step’s round, and a gate’s while it goes round', () => {
  const nos = [{ number: 1 }, { number: 2 }];
  assert.equal(roundOf({ state: 'open', round: { number: 2 } }), 2);
  assert.equal(roundOf({ state: 'waiting', pushbacks: nos }), 3);
  assert.equal(
    roundOf({ state: 'open', held: true, pushbacks: nos }),
    undefined
  );
  assert.equal(roundOf({ state: 'done', pushbacks: nos }), undefined);
  assert.equal(roundOf({ state: 'open' }), undefined);
});

test('a wait step at its look is its owner’s turn', () => {
  const now = new Date('2027-03-03T09:00:00Z');
  const step = {
    kind: 'wait' as const,
    state: 'open' as const,
    ready: true,
    owner: 'victor',
    started_at: '2027-03-01T09:00:00Z',
  };
  assert.deepEqual(status(step, 'victor', now, 'UTC'), {
    text: 'Your look: did it happen?',
    tone: 'primary',
  });
  assert.equal(status(step, 'pm', now, 'UTC').text, 'Look · victor');
});

test('a comment may pause an open or running step on a member it mentions', () => {
  assert.equal(canPause('open', 'hey @victor', ['victor']), true);
  assert.equal(canPause('open', 'hey @nobody', ['victor']), false);
  assert.equal(canPause('waiting', 'hey @victor', ['victor']), false);
  assert.equal(canPause(undefined, 'hey @victor', ['victor']), false);
});

test('owners read as a person says them', () => {
  assert.equal(ownerText('victor', 'victor'), 'you');
  assert.equal(ownerText('human', 'victor'), 'any human');
  assert.equal(ownerText(undefined, 'victor'), 'unassigned');
  assert.equal(ownerText('pm', 'victor'), 'pm');
});

test('status names whose turn a step is, loud only when it is yours', () => {
  const now = new Date('2027-03-01T10:00:00Z');
  const tz = 'UTC';
  const base = { ready: false, owner: 'pm' };
  assert.deepEqual(
    status(
      { ...base, state: 'open', ready: true, owner: 'victor' },
      'victor',
      now,
      tz
    ),
    {
      text: 'Ready · you',
      tone: 'primary',
    }
  );
  assert.equal(
    status({ ...base, state: 'open' }, 'victor', now, tz).text,
    'Not ready · pm'
  );
  assert.deepEqual(
    status(
      { ...base, state: 'waiting', wait: { flavor: 'ask', to: ['human'] } },
      'victor',
      now,
      tz
    ),
    { text: 'Asked any human', tone: 'primary' }
  );
  assert.equal(
    status(
      {
        ...base,
        state: 'waiting',
        wait: {
          flavor: 'wait',
          waiting_on: 'painters',
          until: '2027-03-01T15:00:00Z',
        },
      },
      'victor',
      now,
      tz
    ).text,
    'Waiting on painters · until 15:00'
  );
  assert.equal(
    status(
      {
        ...base,
        state: 'running',
        claimed_by: 'pm',
        claimed_at: '2027-03-01T09:00:00Z',
      },
      'victor',
      now,
      tz
    ).text,
    'pm is on it · since 09:00'
  );
});

test('laterSteps follows after links forward, through other steps', () => {
  const steps = [
    { path: 'b/t/a', after: [] },
    { path: 'b/t/b', after: ['b/t/a'] },
    { path: 'b/t/c', after: ['b/t/b'] },
    { path: 'b/t/d', after: [] },
    { path: 'b/t/e', after: ['b/t/d', 'b/t/c'] },
  ];
  assert.deepEqual([...laterSteps(steps, 'b/t/a')].sort(), [
    'b/t/b',
    'b/t/c',
    'b/t/e',
  ]);
  assert.deepEqual([...laterSteps(steps, 'b/t/d')], ['b/t/e']);
  assert.deepEqual([...laterSteps(steps, 'b/t/e')], []);
});

test('fileView shows raster images and PDFs, and downloads SVG', () => {
  assert.equal(fileView('image/jpeg'), 'image');
  assert.equal(fileView('IMAGE/HEIC'), 'image');
  assert.equal(fileView('application/pdf; charset=binary'), 'pdf');
  assert.equal(fileView('image/svg+xml'), 'download');
  assert.equal(fileView('text/html'), 'download');
  assert.equal(fileView(undefined), 'download');
});

test("a task line says first whether it is the member's turn", () => {
  const turn = (t: Partial<Parameters<typeof taskTurn>[0]>) => ({
    needs: [],
    running: [],
    waiting: [],
    unattended: false,
    ...t,
  });
  // On it, needed, needed as any human, or back with them as its driver.
  assert.equal(
    taskTurn(turn({ running: [{ member: 'me' }] }), 'ada', 'me').mine,
    'running'
  );
  assert.equal(
    taskTurn(turn({ needs: [{ who: 'me', count: 1 }] }), 'ada', 'me').mine,
    'turn'
  );
  assert.equal(
    taskTurn(turn({ needs: [{ who: 'human', count: 1 }] }), 'ada', 'me').mine,
    'turn'
  );
  assert.equal(taskTurn(turn({ unattended: true }), 'me', 'me').mine, 'turn');
  // Else who it is with, those working first, once each.
  assert.deepEqual(
    taskTurn(
      turn({
        running: [{ member: 'dev' }],
        needs: [
          { who: 'ada', count: 2 },
          { who: 'dev', count: 1 },
          { who: 'unassigned', count: 1 },
        ],
      }),
      'ada',
      'me'
    ),
    { with: ['dev', 'ada'], waiting: 0, unattended: undefined }
  );
  // Nothing moves: back with its driver.
  assert.deepEqual(taskTurn(turn({ unattended: true }), 'ada', 'me'), {
    with: [],
    waiting: 0,
    unattended: 'ada',
  });
  assert.equal(
    turnHint(
      turn({
        running: [{ member: 'dev' }],
        waiting: [{ waiting_on: 'GitHub' }],
      }),
      'ada',
      'me'
    ),
    'dev is working · Waiting on GitHub'
  );
});

test('whose turn: holders, askees and ready owners, the member first', () => {
  const turn = whoseTurn(
    [
      { state: 'running', ready: true, owner: 'dev', claimed_by: 'dev' },
      { state: 'open', ready: true, owner: 'ada' },
      {
        state: 'waiting',
        ready: true,
        owner: 'dev',
        wait: { flavor: 'ask', to: ['ada'] },
      },
      { state: 'open', ready: false, owner: 'dev' },
      { state: 'open', ready: true },
      { kind: 'wait', state: 'open', ready: true, owner: 'ada' },
      { state: 'done', ready: true, owner: 'ada' },
    ],
    'ada'
  );
  assert.deepEqual(turn, [
    { who: 'ada', steps: 2 },
    { who: 'dev', steps: 1 },
    { who: '', steps: 1 },
  ]);
});

test('progress leaves out the done rework of rounds that are over', () => {
  const over = { gate: 'b/t/pr', number: 2, over: true };
  const current = { gate: 'b/t/pr', number: 3, over: false };
  assert.deepEqual(
    progress([
      { state: 'done' },
      { state: 'done', round: over },
      { state: 'open', round: over },
      { state: 'done', round: current },
      { state: 'open' },
    ]),
    { done: 2, total: 4 }
  );
});

test('rounds that are over fold, with the turns that ended them', () => {
  const gate = 'b/t/pr';
  const nos = [
    { number: 1, pushed_back_at: '2027-03-02T09:00:00Z' },
    { number: 2, pushed_back_at: '2027-03-04T09:00:00Z' },
  ];
  const turns = [
    { gate, number: 1 },
    { gate, number: 2 },
  ];
  const r = (number: number, over: boolean) => ({ gate, number, over });
  // Round 3 is under way: only round 2 folds, with turn 2.
  let f = roundFolds(
    [
      { path: 'b/t/fix', state: 'done', round: r(2, true) },
      { path: 'b/t/fix-2', state: 'open', round: r(3, false) },
      { path: gate, state: 'open', pushbacks: nos },
    ],
    turns
  );
  assert.deepEqual(f.get(gate), {
    gate,
    rounds: [2],
    steps: 1,
    turns: 1,
    from: '2027-03-02T09:00:00Z',
    to: '2027-03-04T09:00:00Z',
  });
  assert.equal(folds(f, gate, 1), false);
  assert.equal(folds(f, gate, 2), true);
  assert.equal(folds(f, gate, 3), false);

  // The gate is done: both rounds fold, until it finished.
  f = roundFolds(
    [
      { path: 'b/t/fix', state: 'done', round: r(2, true) },
      { path: 'b/t/fix-2', state: 'done', round: r(3, true) },
      {
        path: gate,
        state: 'done',
        pushbacks: nos,
        finished_at: '2027-03-07T09:00:00Z',
      },
    ],
    turns
  );
  assert.deepEqual(f.get(gate)?.rounds, [2, 3]);
  assert.equal(f.get(gate)?.to, '2027-03-07T09:00:00Z');

  // A round that is over with a step still to do stays.
  f = roundFolds(
    [
      { path: 'b/t/fix', state: 'done', round: r(2, true) },
      { path: 'b/t/ask', state: 'open', round: r(2, true) },
    ],
    turns
  );
  assert.equal(f.size, 0);
});
