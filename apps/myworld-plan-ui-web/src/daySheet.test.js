import test from 'node:test';
import assert from 'node:assert/strict';
import { dayHeading, isBackdropPress } from './daySheet.js';

test('제목은 월 일 요일', () => {
  assert.equal(dayHeading(new Date(2026, 11, 16)), '12월 16일 (수)');
  assert.equal(dayHeading(new Date(2027, 0, 3)), '1월 3일 (일)');
});

test('바탕 자체를 누를 때만 닫는다', () => {
  const overlay = {};
  const inside = {};
  assert.equal(isBackdropPress(overlay, overlay), true);
  assert.equal(isBackdropPress(inside, overlay), false);
  assert.equal(isBackdropPress(null, overlay), false);
});
