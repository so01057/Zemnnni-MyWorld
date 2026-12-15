import { test } from 'node:test';
import assert from 'node:assert/strict';
import { calendarReturnFocus, isCalendarEscape } from './calendarEscape.js';

test('달력이 열려 있을 때 Escape만 닫기로 본다', () => {
  assert.equal(isCalendarEscape({ key: 'Escape' }, true), true);
  assert.equal(isCalendarEscape({ key: 'Escape' }, false), false);
  assert.equal(isCalendarEscape({ key: 'Enter' }, true), false);
  assert.equal(isCalendarEscape({ key: 'Escape', isComposing: true }, true), false);
  assert.equal(isCalendarEscape(undefined, true), false);
});

function fakeContainer(children, firstInput) {
  return { contains: (el) => children.includes(el), querySelector: (sel) => (sel === 'input' ? firstInput : null) };
}

test('달력을 연 자리가 칸 안이면 그 자리로 돌아간다', () => {
  const year = { name: 'year' };
  const button = { name: 'button' };
  const container = fakeContainer([year, button], year);
  assert.equal(calendarReturnFocus(button, container), button);
  assert.equal(calendarReturnFocus(year, container), year);
});

test('연 자리가 칸 밖이거나 없으면 연도 조각으로 돌아간다', () => {
  const year = { name: 'year' };
  const container = fakeContainer([year], year);
  assert.equal(calendarReturnFocus({ name: 'body' }, container), year);
  assert.equal(calendarReturnFocus(null, container), year);
  assert.equal(calendarReturnFocus(container, container), year);
});

test('칸이 없으면 돌아갈 곳이 없다', () => {
  assert.equal(calendarReturnFocus({}, null), null);
});
