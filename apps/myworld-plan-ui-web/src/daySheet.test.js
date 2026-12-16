import test from 'node:test';
import assert from 'node:assert/strict';
import { dayHeading } from './daySheet.js';

test('제목은 월 일 요일', () => {
  assert.equal(dayHeading(new Date(2026, 11, 16)), '12월 16일 (수)');
  assert.equal(dayHeading(new Date(2027, 0, 3)), '1월 3일 (일)');
});
