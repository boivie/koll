import { test } from 'node:test';
import assert from 'node:assert/strict';
import { paramEdits } from './params.ts';

const pr212 = { key: 'pr_url', value: 'https://github.com/acme/app/pull/212' };
const want = { key: 'want', value: 'merged' };

test('paramEdits sends nothing when nothing changed', () => {
  assert.deepEqual(paramEdits([pr212, want], [pr212, { ...want }]), []);
  assert.deepEqual(paramEdits([], [{ key: ' ', value: 'x' }]), []);
});

test('paramEdits sends a changed value and a new key, in order', () => {
  const pr219 = {
    key: 'pr_url',
    value: 'https://github.com/acme/app/pull/219',
  };
  assert.deepEqual(
    paramEdits(
      [pr212, want],
      [pr219, want, { key: 'repo', value: ' acme/app ' }]
    ),
    [pr219, { key: 'repo', value: 'acme/app' }]
  );
});

test('paramEdits removes a key gone, emptied or renamed', () => {
  assert.deepEqual(paramEdits([pr212, want], [pr212]), [
    { key: 'want', value: '' },
  ]);
  assert.deepEqual(
    paramEdits([pr212, want], [pr212, { key: 'want', value: '' }]),
    [{ key: 'want', value: '' }]
  );
  assert.deepEqual(paramEdits([want], [{ key: 'wants', value: 'merged' }]), [
    { key: 'want', value: '' },
    { key: 'wants', value: 'merged' },
  ]);
});
