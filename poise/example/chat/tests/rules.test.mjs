import { test } from 'node:test';
import assert from 'node:assert/strict';
import { needsDivider, recordRead, shortcutCount } from '../src/chat.mjs';

test('a waiting message enables the shortcut', () => {
  assert.equal(shortcutCount(0), 0);
  assert.equal(shortcutCount(1), 1);
});

test('the divider follows unread state', () => {
  assert.equal(needsDivider(1), true);
  assert.equal(needsDivider(0), false);
});

test('a second read of the same message is ignored', () => {
  const sent = new Set();
  assert.equal(recordRead(sent, 'dinner'), true);
  assert.equal(recordRead(sent, 'dinner'), false);
});
