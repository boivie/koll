import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  ago,
  dueText,
  inputTime,
  moment,
  readableTimes,
  shortDate,
} from './time.ts';

const tz = 'Europe/Stockholm';
// A Wednesday, 10:00 in Stockholm.
const now = new Date('2027-03-03T09:00:00Z');

test('shortDate names nearby days and dates further off', () => {
  assert.equal(shortDate(new Date('2027-03-03T22:30:00Z'), now, tz), 'today');
  // 23:30 UTC is already Thursday in Stockholm.
  assert.equal(
    shortDate(new Date('2027-03-03T23:30:00Z'), now, tz),
    'tomorrow'
  );
  assert.equal(
    shortDate(new Date('2027-03-02T12:00:00Z'), now, tz),
    'yesterday'
  );
  assert.equal(shortDate(new Date('2027-03-05T12:00:00Z'), now, tz), 'Fri');
  assert.equal(shortDate(new Date('2027-03-20T12:00:00Z'), now, tz), '20 Mar');
  assert.equal(
    shortDate(new Date('2028-01-02T12:00:00Z'), now, tz),
    '2 Jan 2028'
  );
});

test('moment is a time today, else a day and a time', () => {
  assert.equal(moment(new Date('2027-03-03T09:42:00Z'), now, tz), '10:42');
  assert.equal(moment(new Date('2027-03-05T08:00:00Z'), now, tz), 'Fri 09:00');
});

test('ago is compact', () => {
  assert.equal(ago(new Date('2027-03-03T08:59:30Z'), now, tz), 'now');
  assert.equal(ago(new Date('2027-03-03T08:15:00Z'), now, tz), '45m');
  assert.equal(ago(new Date('2027-03-03T04:00:00Z'), now, tz), '5h');
  assert.equal(ago(new Date('2027-03-01T09:00:00Z'), now, tz), '2d');
});

test('dueText says overdue since when', () => {
  assert.equal(
    dueText(new Date('2027-03-05T12:00:00Z'), false, now, tz),
    'due Fri'
  );
  assert.equal(
    dueText(new Date('2027-03-01T12:00:00Z'), true, now, tz),
    'overdue since 1 Mar'
  );
  assert.equal(
    dueText(new Date('2027-03-03T07:00:00Z'), true, now, tz),
    'overdue'
  );
});

test('inputTime writes a time in the zone it is read back in', () => {
  // 23:30 UTC is already the next day in Stockholm.
  assert.equal(
    inputTime(new Date('2027-03-03T23:30:00Z'), tz),
    '2027-03-04 00:30'
  );
  assert.equal(inputTime(now, 'UTC'), '2027-03-03 09:00');
});

test('readableTimes reads the server’s times in the member’s zone', () => {
  assert.equal(
    readableTimes('due 2027-03-05T08:00:00Z and not done', now, tz),
    'due Fri 09:00 and not done'
  );
});
