import { test } from 'node:test';
import assert from 'node:assert/strict';
import ReactDatePicker from 'react-datepicker';
import { SAME_DAY_PICK_PROPS, createSelectedAnnouncer } from './selectedAnnouncer.js';
import { formatSelectedAnnouncement } from './datePickerLabels.js';

const Picker = ReactDatePicker.default ?? ReactDatePicker;

/* 마운트하지 않은 react-datepicker에 달력 날짜 클릭(handleSelect)을 흉내 낸다. setState는 화면이 없어 버린다 */
function pickDay(props, day) {
  const picker = new Picker({ ...Picker.defaultProps, shouldCloseOnSelect: true, ...props });
  picker.setState = () => {};
  picker.handleSelect(day, undefined);
}

const NOV_15 = () => new Date(2026, 10, 15);

test('react-datepicker는 기본으로 같은 날짜를 다시 고르면 onChange를 부르지 않는다', () => {
  const calls = [];
  pickDay({ selected: NOV_15(), onChange: (d) => calls.push(d) }, NOV_15());
  assert.equal(calls.length, 0);
});

test('SAME_DAY_PICK_PROPS를 넘기면 날짜만 칸에서 같은 날짜를 다시 골라도 onChange가 불린다', () => {
  const calls = [];
  pickDay({ ...SAME_DAY_PICK_PROPS, selected: NOV_15(), onChange: (d) => calls.push(d) }, NOV_15());
  assert.equal(calls.length, 1);
  assert.equal(calls[0].getTime(), NOV_15().getTime());
});

test('날짜만 칸에서 같은 날짜를 다시 고르면 알림을 비웠다가 다시 채운다', () => {
  const rendered = [];
  const timers = [];
  const announcer = createSelectedAnnouncer((text) => rendered.push(text), {
    schedule: (fn) => timers.push(fn),
    cancel: () => {},
  });
  const onChange = (d) => announcer.announce(formatSelectedAnnouncement(d, 'ko', false));
  const props = { ...SAME_DAY_PICK_PROPS, selected: NOV_15(), onChange };
  pickDay(props, NOV_15());
  pickDay(props, NOV_15());
  const text = '선택한 날짜: 2026년 11월 15일';
  assert.deepEqual(rendered, [text, '']);
  timers.forEach((fn) => fn());
  assert.deepEqual(rendered, [text, '', text]);
});
