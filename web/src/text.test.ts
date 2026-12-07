import { test } from 'node:test';
import assert from 'node:assert/strict';
import { plainText } from './text.ts';

test('plainText keeps the words and drops the marks', () => {
  assert.equal(
    plainText(
      'Two options: **Alfama**, 140 €/night, or *Chiado*.\n\nWhich `one`?'
    ),
    'Two options: Alfama, 140 €/night, or Chiado. Which one?'
  );
  assert.equal(
    plainText('# Plan\n- [x] [the docs](https://x.test)\n> quoted'),
    'Plan the docs quoted'
  );
  // Marks inside words and lone stars are words.
  assert.equal(
    plainText('snake_case_key and 2 * 3 * 4'),
    'snake_case_key and 2 * 3 * 4'
  );
});
