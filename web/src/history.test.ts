import { test } from 'node:test';
import assert from 'node:assert/strict';
import { chronological, entryMark, sinceCount } from './history.ts';

test('entryMark flags refused completions and agent edits to human steps', () => {
  assert.equal(entryMark({ kind: 'step.completion_failed' }), 'failed');
  assert.equal(
    entryMark({ kind: 'step.edited', human_owned_by_agent: true }),
    'agent-edit'
  );
  assert.equal(entryMark({ kind: 'step.completed' }), undefined);
});

test('chronological puts older pages first, keeping each page in order', () => {
  const pages = [
    { entries: [5, 6, 7] },
    { entries: [2, 3, 4] },
    { entries: [1] },
  ];
  assert.deepEqual(chronological(pages), [1, 2, 3, 4, 5, 6, 7]);
  assert.deepEqual(chronological([{ entries: null }]), []);
});

test('sinceCount counts the entries over every task', () => {
  assert.equal(sinceCount([{ entries: [1, 2] }, { entries: [3] }]), 3);
  assert.equal(sinceCount(undefined), 0);
});
