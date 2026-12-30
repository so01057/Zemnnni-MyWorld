/*
 * 날짜 조각을 손으로 고칠 때의 규칙과, 달력을 열고 닫을 때의 포커스. 실제 컴포넌트를 DOM 없이 돌린다.
 */
import { afterEach, beforeEach, test } from 'node:test';
import assert from 'node:assert/strict';
import { bundle } from './testing/bundle.js';
import { elementsIn, mountHooks } from './testing/mountHooks.js';
import { showsValue, segmentsFromDate, valueOfSegments } from './segmentValue.js';

let loaded;
const load = () => (loaded ??= bundle(`
  import React from 'react';
  import DatePicker from './DatePicker.jsx';
  import SegmentedDateInput from './SegmentedDateInput.jsx';
  export { React, DatePicker, SegmentedDateInput };
`));

beforeEach(() => { globalThis.document = Object.assign(new EventTarget(), { body: {}, activeElement: null }); });
afterEach(() => { delete globalThis.document; });

const NOV_10 = () => new Date(2026, 10, 10, 9, 30);

/* 부모가 값을 받아 다시 넘기는 칸. keepsNull이 아니면 null을 무시한다(값이 꼭 있어야 하는 칸) */
async function openField({ mode = 'date', selected = NOV_10(), keepsNull = true, ...rest } = {}) {
  const { React, SegmentedDateInput } = await load();
  const told = [];
  const props = { mode, selected, onCommit: (value) => { told.push(value); if (value || keepsNull) props.selected = value; }, ...rest };
  const view = mountHooks(React, () => SegmentedDateInput.render(props, null));
  await view.settle();
  const inputs = () => elementsIn(view.result).filter((el) => el.type === 'input');
  const field = {
    told, props, settle: view.settle,
    shown: () => inputs().map((el) => el.props.value).join('-'),
    input: (i) => inputs()[i].props,
    button: () => elementsIn(view.result).find((el) => el.type === 'button').props,
    type: async (i, value) => { inputs()[i].props.onChange({ target: { value } }); await view.settle(); },
    leave: async (to = null, active = null) => {
      globalThis.document.activeElement = active;
      const box = { contains: (el) => el === 'inside' };
      view.result.props.onBlur({ currentTarget: box, relatedTarget: to });
      await view.settle();
    },
  };
  return field;
}

test('조각 글자를 값으로: 다 찼으면 Date, 모두 비었으면 null, 덜 적었거나 없는 날짜면 undefined', () => {
  const seg = (y, mo, d, h = '', mi = '') => ({ y, mo, d, h, mi });
  assert.equal(valueOfSegments(seg('2026', '12', '31'), false).getTime(), new Date(2026, 11, 31).getTime());
  assert.equal(valueOfSegments(seg('2026', '12', '31', '23', '59'), true).getTime(), new Date(2026, 11, 31, 23, 59).getTime());
  assert.equal(valueOfSegments(seg('', '', ''), false), null);
  assert.equal(valueOfSegments(seg('', '', '', '09', '30'), false), null, '날짜만 칸은 시각을 보지 않는다');
  assert.equal(valueOfSegments(seg('', '', '', '09', '30'), true), undefined);
  for (const bad of [seg('2026', '1', ''), seg('2026', '02', '30'), seg('2026', '13', '01'), seg('2026', '00', '01'), seg('2026', '12', '00')]) {
    assert.equal(valueOfSegments(bad, false), undefined, JSON.stringify(bad));
  }
  for (const [h, mi] of [['24', '00'], ['23', '60'], ['2', '00'], ['', '']]) assert.equal(valueOfSegments(seg('2026', '12', '31', h, mi), true), undefined);
  assert.equal(showsValue(segmentsFromDate(NOV_10()), NOV_10(), true), true);
  assert.equal(showsValue(seg('2026', '11', '10'), NOV_10(), true), false);
  assert.equal(showsValue(seg('', '', ''), null, false), true);
});

test('조각을 모두 지우면 null을 알린다. 스페이스나 글자로 지워도 같다', async () => {
  for (const blank of ['', ' ', 'x']) {
    const field = await openField({ mode: 'datetime' });
    for (const i of [0, 1, 2, 3]) await field.type(i, blank);
    assert.deepEqual(field.told, [], '일부만 지운 동안에는 알리지 않는다');
    await field.type(4, blank);
    assert.deepEqual(field.told, [null], JSON.stringify(blank));
    await field.leave();
    assert.equal(field.shown(), '----');
  }
});

test('일부만 지우고 떠나면 마지막 값으로 되돌아온다', async () => {
  const field = await openField();
  await field.type(2, '');
  assert.equal(field.shown(), '2026-11-');
  await field.leave();
  assert.equal(field.shown(), '2026-11-10');
  await field.type(1, '02');
  await field.type(2, '30');
  assert.equal(field.props.selected.getMonth(), 1, '월만 고친 2월 10일은 있는 날짜다');
  await field.leave();
  assert.equal(field.shown(), '2026-02-10', '없는 날짜도 남지 않는다');

  const empty = await openField({ selected: null });
  await empty.type(0, '2026');
  await empty.leave();
  assert.equal(empty.shown(), '--');
  assert.deepEqual(empty.told, []);
});

test('부모가 null을 받지 않는 칸은 떠날 때 마지막 값으로 되돌아온다', async () => {
  const field = await openField({ keepsNull: false });
  for (const i of [0, 1, 2]) await field.type(i, '');
  assert.deepEqual(field.told, [null]);
  assert.equal(field.shown(), '--', '새로 적을 수 있게 떠나기 전에는 비어 있다');
  await field.leave();
  assert.equal(field.shown(), '2026-11-10');
});

test('조각 사이를 옮기거나 다른 창에 다녀오면 적던 글자를 둔다', async () => {
  const field = await openField();
  await field.type(2, '1');
  await field.leave('inside');
  await field.leave(null, 'inside');
  assert.equal(field.shown(), '2026-11-1');
});

test('부모가 같은 날짜를 새 Date로 다시 넘겨도 적던 글자를 둔다. 달력에서 같은 날짜를 고르면 맞춘다', async () => {
  const field = await openField({ onIncomplete: () => {} });
  await field.type(2, '1');
  field.props.selected = NOV_10();
  await field.settle();
  assert.equal(field.shown(), '2026-11-1');
  field.props.picks = 1;
  await field.settle();
  assert.equal(field.shown(), '2026-11-10');
});

test('onIncomplete를 넘긴 칸은 덜 적은 것을 알리고, 떠나도 되돌리지 않는다', async () => {
  let incomplete = 0;
  const field = await openField({ onIncomplete: () => { incomplete += 1; } });
  await field.type(2, '');
  assert.equal(incomplete, 1);
  assert.deepEqual(field.told, []);
  await field.leave();
  assert.equal(field.shown(), '2026-11-');
  let stopped = false;
  field.input(2).onKeyDown({ key: 'Enter', currentTarget: {}, preventDefault: () => { stopped = true; } });
  assert.equal(stopped, false, '막는 것은 부모가 한다');
  await field.type(2, '10');
  assert.equal(incomplete, 1);
  assert.equal(field.told.length, 1);
});

test('덜 적은 채 Enter를 누르면 폼을 보내지 않고 되돌린다. 다 적은 칸의 Enter는 막지 않는다', async () => {
  const field = await openField();
  const enter = async () => {
    let stopped = false;
    field.input(2).onKeyDown({ key: 'Enter', currentTarget: { value: '1', select() {} }, preventDefault: () => { stopped = true; } });
    await field.settle();
    return stopped;
  };
  assert.equal(await enter(), false);
  await field.type(2, '1');
  assert.equal(await enter(), true);
  assert.equal(field.shown(), '2026-11-10');
});

test('찬 조각은 마우스를 떼도 고른 채로 남아 바로 적으면 바뀐다', async () => {
  const field = await openField();
  const release = (value, selectionStart, selectionEnd) => {
    const did = [];
    field.input(1).onMouseUp({ currentTarget: { value, maxLength: 2, selectionStart, selectionEnd, select: () => did.push('select') }, preventDefault: () => did.push('prevent') });
    return did;
  };
  assert.deepEqual(release('11', 0, 2), ['prevent', 'select'], '포커스 때 고른 것을 풀지 않는다');
  assert.deepEqual(release('11', 1, 1), ['prevent', 'select'], '이미 포커스가 있던 조각');
  assert.deepEqual(release('11', 0, 1), [], '끌어서 일부만 고름');
  assert.deepEqual(release('1', 1, 1), [], '덜 찬 조각은 이어서 적는다');
});

test('달력 단추는 Tab으로 닿고, 누르면 포커스를 받은 뒤 달력을 연다. 누르고 있는 Enter로는 다시 열지 않는다', async () => {
  const did = [];
  const field = await openField({ onClick: () => did.push('open') });
  assert.equal(field.button().tabIndex, undefined);
  field.button().onClick({ currentTarget: { focus: () => did.push('focus') } });
  assert.deepEqual(did, ['focus', 'open']);
  const held = (key, repeat) => { let stopped = false; field.button().onKeyDown({ key, repeat, preventDefault: () => { stopped = true; } }); return stopped; };
  assert.deepEqual([held('Enter', true), held(' ', true), held('Enter', false), held('Tab', true)], [true, true, false, false]);
});

/* DatePicker가 그린 react-datepicker 요소의 속성으로 달력을 여닫는다 */
async function openPicker(props = {}) {
  const { React, DatePicker } = await load();
  const changes = [];
  const view = mountHooks(React, () => DatePicker({ locale: 'ko', selected: NOV_10(), onChange: (d) => changes.push(d), ...props }));
  await view.settle();
  const picker = () => elementsIn(view.result).find((el) => el.props?.customInput).props;
  const focused = [];
  const button = { focus: () => focused.push('button') };
  picker().customInput.props.containerRef.current = { contains: (el) => el === button, querySelector: () => null };
  return { view, picker, button, focused, changes };
}

test('달력을 고르거나 Escape로 닫으면 포커스가 달력을 연 단추로 돌아온다. 다른 칸으로 간 포커스는 빼앗지 않는다', async () => {
  const { view, picker, button, focused } = await openPicker();
  const openThenClose = async (activeAtClose) => {
    document.activeElement = button;
    picker().onCalendarOpen();
    await view.settle();
    document.activeElement = activeAtClose;
    picker().onCalendarClose();
    await view.settle();
  };
  await openThenClose(document.body);
  assert.deepEqual(focused, ['button']);
  await openThenClose({ name: 'other' });
  assert.deepEqual(focused, ['button']);
});

test('달력이 열린 동안 누르고 있는 Enter는 날짜를 고르지 않는다', async () => {
  const { view, picker, button } = await openPicker();
  const press = (init) => { const e = Object.assign(new Event('keydown', { cancelable: true }), init); document.dispatchEvent(e); return e.defaultPrevented; };
  assert.equal(press({ key: 'Enter', repeat: true }), false);
  document.activeElement = button;
  picker().onCalendarOpen();
  await view.settle();
  assert.equal(press({ key: 'Enter', repeat: true }), true);
  assert.equal(press({ key: ' ', repeat: true }), true);
  assert.equal(press({ key: 'Enter' }), false);
  assert.equal(press({ key: 'ArrowRight', repeat: true }), false);
});

test('달력에서 고르면 값을 알리고 조각을 다시 맞추게 한다', async () => {
  const { view, picker, changes } = await openPicker();
  const before = picker().customInput.props.picks;
  picker().onChange(NOV_10());
  await view.settle();
  assert.equal(changes.length, 1);
  assert.equal(picker().customInput.props.picks, before + 1);
});

test('달력 안의 Tab은 감싼 모달까지 올라가지 않는다', async () => {
  const { picker } = await openPicker();
  const { React } = await load();
  /* 여기서는 그리기만 본다. 포커스를 옮기는 effect는 calendarEscape.test.js가 본다 */
  const Calendar = picker().calendarContainer;
  let box;
  const slot = React.__SECRET_INTERNALS_DO_NOT_USE_OR_YOU_WILL_BE_FIRED.ReactCurrentDispatcher;
  const before = slot.current;
  slot.current = { useRef: (value) => ({ current: value }), useEffect() {} };
  try { box = Calendar({ children: null }); } finally { slot.current = before; }
  const stops = (key) => { let stopped = false; box.props.onKeyDown({ key, stopPropagation: () => { stopped = true; } }); return stopped; };
  assert.equal(stops('Tab'), true);
  assert.equal(stops('ArrowRight'), false);
});
