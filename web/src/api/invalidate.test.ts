import { test } from 'node:test';
import assert from 'node:assert/strict';
import { touches, type LiveEntry } from './invalidate.ts';

const entries: LiveEntry[] = [
  {
    id: 7,
    board: 'house',
    task: 'house/paint',
    step: 'house/paint/call',
    kind: 'step.completed',
  },
];

const key = (path: string, p?: Record<string, string>) =>
  ['get', path, p ? { params: { path: p } } : {}] as const;

test('the member views are touched by any change', () => {
  assert.ok(touches(key('/api/v1/me/needs'), entries));
  assert.ok(touches(key('/api/v1/me/waiting'), entries));
  assert.ok(!touches(key('/api/v1/me'), entries));
});

test('a board or task query only by an entry on it', () => {
  assert.ok(
    touches(key('/api/v1/boards/{board}/tasks', { board: 'house' }), entries)
  );
  assert.ok(
    !touches(key('/api/v1/boards/{board}/tasks', { board: 'car' }), entries)
  );
  assert.ok(
    touches(
      key('/api/v1/boards/{board}/tasks/{task}', {
        board: 'house',
        task: 'paint',
      }),
      entries
    )
  );
  assert.ok(
    !touches(
      key('/api/v1/boards/{board}/tasks/{task}', {
        board: 'house',
        task: 'fence',
      }),
      entries
    )
  );
  assert.ok(!touches(key('/api/v1/version'), entries));
});

test('an artifact read by id only by an artifact change', () => {
  const k = ['get', '/api/v1/artifacts/{id}', { params: { path: { id: 3 } } }];
  assert.ok(!touches(k, entries));
  assert.ok(touches(k, [{ ...entries[0], kind: 'artifact.edited' }]));
});
