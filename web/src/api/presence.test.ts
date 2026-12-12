import { test } from 'node:test';
import assert from 'node:assert/strict';
import { presenceOf } from './presence.ts';

const session = (task: string, online: boolean, label = '') => ({
  id: 1,
  task,
  label,
  online,
  last_seen_at: '2027-03-01T09:00:00Z',
});
const ago = () => '3h';

test('online itself is online on every task and on the board', () => {
  const m = { handle: 'pm', online: true, sessions: [] };
  assert.deepEqual(presenceOf(m, 'house/paint', ago), {
    online: true,
    note: 'online',
  });
  assert.equal(presenceOf(m, undefined, ago).online, true);
});

test('a session is online on its own task and the board, not on another task', () => {
  const m = {
    handle: 'dev',
    online: false,
    sessions: [session('house/paint', true, 'wt-a')],
  };
  assert.deepEqual(presenceOf(m, 'house/paint', ago), {
    online: true,
    note: 'online in a session (wt-a)',
  });
  assert.deepEqual(presenceOf(m, undefined, ago), {
    online: true,
    note: 'online in a session on house/paint (wt-a)',
  });
  assert.deepEqual(presenceOf(m, 'house/fence', ago), {
    online: false,
    note: 'in a session on house/paint',
  });
});

test('offline says when it was last seen', () => {
  const quiet = {
    handle: 'dev',
    online: false,
    sessions: [session('house/paint', false)],
  };
  assert.equal(presenceOf(quiet, 'house/paint', ago).note, 'last seen 3h ago');
  assert.equal(
    presenceOf(quiet, 'house/paint', () => 'Mar 1').note,
    'last seen Mar 1'
  );
  const never = { handle: 'eva', online: false, sessions: [] };
  assert.deepEqual(presenceOf(never, undefined, ago), {
    online: false,
    note: 'offline',
  });
});
