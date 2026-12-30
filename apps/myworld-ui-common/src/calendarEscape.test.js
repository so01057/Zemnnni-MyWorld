import { test } from 'node:test';
import assert from 'node:assert/strict';
import { calendarReturnFocus, followCalendarDay, isCalendarEscape, isHeldPick } from './calendarEscape.js';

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

test('누르고 있는 Enter와 Space만 이어진 고르기로 본다', () => {
  assert.equal(isHeldPick({ key: 'Enter', repeat: true }), true);
  assert.equal(isHeldPick({ key: ' ', repeat: true }), true);
  assert.equal(isHeldPick({ key: 'Enter', repeat: false }), false);
  assert.equal(isHeldPick({ key: 'ArrowRight', repeat: true }), false);
  assert.equal(isHeldPick(undefined), false);
});

/* 옮겨 간 자리의 이름. 그대로 두면 null. day는 Tab으로 닿는 날짜가 있는지 */
function followed({ justOpened = false, day = true, active }) {
  let went = null;
  const target = (name) => ({ focus: () => { went = name; } });
  const calendar = {
    contains: (el) => Boolean(el?.inside),
    querySelector: (sel) => (sel.startsWith('.react-datepicker__day') ? day && target('day') : target('button')) || null,
  };
  followCalendarDay(calendar, justOpened, active);
  return went;
}

test('달력을 열면 포커스가 날짜로 가고, 화살표로 옮기면 따라간다', () => {
  globalThis.document = { body: { name: 'body' } };
  try {
    const dayEl = (current) => ({ inside: true, matches: () => !current });
    const other = { inside: true, matches: () => false };
    const opener = { inside: false, matches: () => false };
    assert.equal(followed({ justOpened: true, active: opener }), 'day');
    assert.equal(followed({ justOpened: true, day: false, active: opener }), 'button', '오늘을 고를 수 없으면 첫 버튼');
    assert.equal(followed({ active: dayEl(false) }), 'day', '앞 날짜에 남은 포커스');
    assert.equal(followed({ active: dayEl(false), day: false }), null, '달을 넘기는 중간 그림');
    assert.equal(followed({ active: document.body }), 'day', '달이 바뀌어 앞 날짜가 사라짐');
    assert.equal(followed({ active: dayEl(true) }), null);
    assert.equal(followed({ active: other }), null, '달 넘김 버튼, 시간 목록');
  } finally {
    delete globalThis.document;
  }
});
