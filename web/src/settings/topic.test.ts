import { test } from 'node:test';
import assert from 'node:assert/strict';
import { randomTopic, splitTopicURL, topicURL } from './topic.ts';

test('randomTopic is a long topic name ntfy accepts', () => {
  const t = randomTopic();
  assert.match(t, /^koll-[a-z0-9]{24}$/);
  assert.notEqual(randomTopic(), t);
});

test('randomTopic skips bytes that would bias the alphabet', () => {
  // Every byte is 255 except one 0: only the 0s become letters.
  let calls = 0;
  const t = randomTopic((b) => {
    calls++;
    b.fill(255);
    b[0] = 0;
    return b;
  });
  assert.equal(t, `koll-${'a'.repeat(24)}`);
  assert.equal(calls, 24);
});

test('topicURL and splitTopicURL go both ways', () => {
  assert.equal(
    topicURL('https://ntfy.sh/', 'koll-x'),
    'https://ntfy.sh/koll-x'
  );
  assert.deepEqual(splitTopicURL('https://push.example.com/ntfy/koll-x'), {
    server: 'https://push.example.com/ntfy',
    topic: 'koll-x',
  });
});
