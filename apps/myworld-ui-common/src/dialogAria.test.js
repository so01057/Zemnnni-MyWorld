import { test } from 'node:test';
import assert from 'node:assert/strict';
import { dialogAriaProps } from './dialogAria.js';

test('describedBy가 있으면 aria-describedby를 함께 준다', () => {
  assert.deepEqual(dialogAriaProps('t', 'body'), { 'aria-labelledby': 't', 'aria-describedby': 'body' });
});

test('describedBy가 없으면 aria-describedby 키 자체가 없다', () => {
  assert.deepEqual(dialogAriaProps('t'), { 'aria-labelledby': 't' });
  assert.equal('aria-describedby' in dialogAriaProps('t', ''), false);
});
