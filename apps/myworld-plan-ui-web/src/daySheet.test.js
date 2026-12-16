import test from 'node:test';
import assert from 'node:assert/strict';
import { dayHeading, isBackdropPress, shouldCloseOnEscape } from './daySheet.js';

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

test('Escape는 맨 위 창이고 조합 중이 아닐 때만 닫는다', () => {
  const esc = { key: 'Escape', isComposing: false, defaultPrevented: false };
  assert.equal(shouldCloseOnEscape(esc, true), true);
  assert.equal(shouldCloseOnEscape(esc, false), false);
  assert.equal(shouldCloseOnEscape({ ...esc, isComposing: true }, true), false);
  assert.equal(shouldCloseOnEscape({ ...esc, defaultPrevented: true }, true), false);
  assert.equal(shouldCloseOnEscape({ ...esc, key: 'Enter' }, true), false);
});
