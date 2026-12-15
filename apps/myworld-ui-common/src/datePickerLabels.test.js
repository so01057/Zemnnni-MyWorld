import { test } from 'node:test';
import assert from 'node:assert/strict';
import { DATE_PICKER_LABELS_BY_LOCALE, datePickerLabels, formatYearMonth } from './datePickerLabels.js';

test('ko 로케일 이름', () => {
  const labels = datePickerLabels('ko');
  assert.equal(labels.prev, '이전 달');
  assert.equal(labels.next, '다음 달');
  assert.equal(labels.openCalendar, '달력 열기');
  assert.equal(labels.dialogDate, '날짜 선택');
  assert.equal(labels.dialogDateTime, '날짜와 시간 선택');
  assert.equal(labels.chooseDay, '선택');
  assert.equal(labels.disabledDay, '선택 불가');
  assert.equal(labels.month, '달력');
  assert.deepEqual(labels.segments, { y: '연도', mo: '월', d: '일', h: '시', mi: '분' });
});

test('en 로케일 이름', () => {
  const labels = datePickerLabels('en');
  assert.equal(labels.prev, 'Previous month');
  assert.equal(labels.next, 'Next month');
  assert.equal(labels.openCalendar, 'Open calendar');
  assert.equal(labels.dialogDate, 'Choose Date');
  assert.equal(labels.dialogDateTime, 'Choose Date and Time');
  assert.equal(labels.chooseDay, 'Choose');
  assert.equal(labels.disabledDay, 'Not available');
  assert.equal(labels.month, 'Month');
  assert.deepEqual(labels.segments, { y: 'Year', mo: 'Month', d: 'Day', h: 'Hour', mi: 'Minute' });
});

test('ja·zh 로케일의 달력 열기·조각 이름', () => {
  assert.equal(datePickerLabels('ja').openCalendar, 'カレンダーを開く');
  assert.deepEqual(datePickerLabels('ja').segments, { y: '年', mo: '月', d: '日', h: '時', mi: '分' });
  assert.equal(datePickerLabels('zh').openCalendar, '打开日历');
  assert.deepEqual(datePickerLabels('zh').segments, { y: '年', mo: '月', d: '日', h: '时', mi: '分' });
});

test('없는 로케일은 en으로 돌아간다', () => {
  assert.equal(datePickerLabels('fr'), DATE_PICKER_LABELS_BY_LOCALE.en);
  assert.equal(datePickerLabels(undefined), DATE_PICKER_LABELS_BY_LOCALE.en);
  assert.equal(datePickerLabels('fr').openCalendar, 'Open calendar');
});

test('모든 로케일이 같은 이름 항목을 가진다', () => {
  const keysOf = (labels) => [...Object.keys(labels).sort(), ...Object.keys(labels.segments).sort()];
  const expected = keysOf(DATE_PICKER_LABELS_BY_LOCALE.ko);
  for (const labels of Object.values(DATE_PICKER_LABELS_BY_LOCALE)) assert.deepEqual(keysOf(labels), expected);
});

test('연월 글자는 로케일 어순을 따른다', () => {
  const nov = new Date(2026, 10, 15);
  assert.equal(formatYearMonth(nov, 'ko'), '2026년 11월');
  assert.equal(formatYearMonth(nov, 'en'), 'November 2026');
  assert.equal(formatYearMonth(nov, 'ja'), '2026年11月');
  assert.equal(formatYearMonth(nov, 'zh'), '2026年11月');
  assert.equal(formatYearMonth(nov, 'fr'), 'November 2026');
});
