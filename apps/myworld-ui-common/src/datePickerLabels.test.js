import { test } from 'node:test';
import assert from 'node:assert/strict';
import { navLabels } from './datePickerLabels.js';

test('ko 로케일은 이전 달·다음 달', () => {
  assert.deepEqual(navLabels('ko'), { prev: '이전 달', next: '다음 달' });
});

test('en 로케일은 Previous month·Next month', () => {
  assert.deepEqual(navLabels('en'), { prev: 'Previous month', next: 'Next month' });
});

test('없는 로케일은 en으로 돌아간다', () => {
  assert.deepEqual(navLabels('fr'), { prev: 'Previous month', next: 'Next month' });
  assert.deepEqual(navLabels(undefined), { prev: 'Previous month', next: 'Next month' });
});
