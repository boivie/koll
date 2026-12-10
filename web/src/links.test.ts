import { test } from 'node:test';
import assert from 'node:assert/strict';
import { isLinkKey, linkParts, shortUrl } from './links.ts';

test('linkParts finds http(s) URLs in text', () => {
  assert.deepEqual(linkParts('https://github.com/acme/app/pull/42'), [
    { url: 'https://github.com/acme/app/pull/42' },
  ]);
  assert.deepEqual(
    linkParts('3 quotes, see https://x.test/q?a=1. Lowest 38k'),
    [
      { text: '3 quotes, see ' },
      { url: 'https://x.test/q?a=1' },
      { text: '. Lowest 38k' },
    ]
  );
  // A closing parenthesis belongs to the URL only when it opened inside it.
  assert.deepEqual(linkParts('(see https://x.test/a)'), [
    { text: '(see ' },
    { url: 'https://x.test/a' },
    { text: ')' },
  ]);
  assert.deepEqual(linkParts('https://en.wikipedia.org/wiki/Falu_(red)'), [
    { url: 'https://en.wikipedia.org/wiki/Falu_(red)' },
  ]);
  // Other schemes and bare hosts stay text.
  assert.deepEqual(linkParts('javascript:alert(1) or x.test or 42'), [
    { text: 'javascript:alert(1) or x.test or 42' },
  ]);
  assert.deepEqual(linkParts('https:// nothing'), [
    { text: 'https:// nothing' },
  ]);
  assert.deepEqual(linkParts(''), []);
});

test('shortUrl drops the scheme, www. and a trailing slash', () => {
  assert.equal(
    shortUrl('https://github.com/acme/app/pull/42'),
    'github.com/acme/app/pull/42'
  );
  assert.equal(shortUrl('http://www.shop.test/'), 'shop.test');
  assert.equal(shortUrl('https://x.test/a?b=1'), 'x.test/a?b=1');
});

test('isLinkKey is a key ending in _url', () => {
  assert.equal(isLinkKey('pr_url'), true);
  assert.equal(isLinkKey('url_notes'), false);
});
