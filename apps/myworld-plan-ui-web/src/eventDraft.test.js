import { test } from 'node:test';
import assert from 'node:assert/strict';
import { isDraftChanged } from './eventDraft.js';

const NEW = {
  calendarId: 'fake-a', title: '', memo: '', startDt: '2026-12-28T09:00', endDt: '2026-12-28T10:00', allDayYn: 'N', color: '', assigneeUserIds: [],
  recurrenceType: '', recurrenceUntil: '', noEndDate: false, weekdays: [], monthlyMode: 'DAY_OF_MONTH',
};
/* 서버가 준 일정: 초까지 있고 빈 칸은 null */
const SAVED = { id: 'fake-1', calendarId: 'fake-a', title: '지어낸 일정', memo: null, startDt: '2026-12-28T09:00:00', endDt: '2026-12-28T10:00:00', allDayYn: 'N', color: null, assigneeUserIds: ['fake-u1', 'fake-u2'] };

test('연 그대로면 적은 것이 없다', () => {
  assert.equal(isDraftChanged(NEW, { ...NEW }), false);
  assert.equal(isDraftChanged(SAVED, { ...SAVED }), false);
});

test('어느 칸이든 바꾸면 적은 것이 있다', () => {
  for (const patch of [
    { title: '지어낸 제목' }, { memo: '지어낸 메모' }, { startDt: '2026-12-28T08:30' }, { endDt: '2026-12-28T11:00' }, { allDayYn: 'Y' },
    { color: '#2F9E44' }, { calendarId: 'fake-b' }, { assigneeUserIds: ['fake-u1'] }, { recurrenceType: 'WEEKLY', weekdays: [1] },
  ]) {
    assert.equal(isDraftChanged(NEW, { ...NEW, ...patch }), true, JSON.stringify(patch));
  }
});

test('고쳤다가 되돌리면 묻지 않는다: 초 없는 시각, 빈 메모와 색, 다시 고른 멤버의 순서', () => {
  assert.equal(isDraftChanged(SAVED, { ...SAVED, startDt: '2026-12-28T09:00', memo: '', color: '', assigneeUserIds: ['fake-u2', 'fake-u1'] }), false);
});

test('하루 종일은 날짜만 견준다', () => {
  const allDay = { ...SAVED, allDayYn: 'Y', startDt: '2026-12-28T00:00:00', endDt: '2026-12-28T23:59:59' };
  assert.equal(isDraftChanged(allDay, { ...allDay, endDt: '2026-12-28T23:59' }), false);
  assert.equal(isDraftChanged(allDay, { ...allDay, endDt: '2026-12-29T23:59' }), true);
  assert.equal(isDraftChanged(allDay, { ...allDay, startDt: '2026-12-28T09:00', endDt: '2026-12-28T10:00' }), false, '보이지 않는 시각만 다르다');
});

test('반복을 골랐다가 "반복 안 함"으로 되돌리면 남은 세부 값은 적은 것이 아니다', () => {
  assert.equal(isDraftChanged(NEW, { ...NEW, weekdays: [1], recurrenceUntil: '2027-01-31', noEndDate: true }), false);
});
