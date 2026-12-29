import { test } from 'node:test';
import assert from 'node:assert/strict';
import { CLOSE_GUARD_MS, createCloseGuard } from './closeGuard.js';

/* 시각을 시험이 정하는 화면. press는 막혔으면 true */
function page() {
  let time = 1000;
  const target = new EventTarget();
  const guard = createCloseGuard(() => time);
  const stop = guard.listen(target);
  return {
    guard, stop,
    pass: (ms) => { time += ms; },
    press: (type, props) => {
      const e = Object.assign(new Event(type, { cancelable: true }), props);
      target.dispatchEvent(e);
      return e.defaultPrevented;
    },
  };
}
const ENTER = { key: 'Enter', repeat: false };

test('창이 닫힌 뒤 300ms 동안만 누름을 막는다', () => {
  const { guard, press, pass, stop } = page();
  assert.ok(CLOSE_GUARD_MS <= 300);
  assert.equal(press('click', { detail: 1 }), false);
  guard.closed();
  pass(CLOSE_GUARD_MS - 1);
  for (const [type, props] of [['mousedown', { detail: 2 }], ['click', { detail: 2 }], ['keydown', ENTER], ['keydown', { key: ' ' }]]) assert.equal(press(type, props), true, type);
  pass(1);
  for (const [type, props] of [['mousedown', { detail: 1 }], ['click', { detail: 1 }], ['keydown', ENTER], ['keydown', { key: ' ' }]]) assert.equal(press(type, props), false, type);
  guard.closed();
  stop();
  assert.equal(press('click', { detail: 1 }), false);
});

test('막은 누름을 늦게 떼도 click을 막고, 다음 누름은 받는다', () => {
  const { guard, press, pass } = page();
  guard.closed();
  press('mousedown', { detail: 2 });
  pass(CLOSE_GUARD_MS);
  assert.equal(press('click', { detail: 2 }), true);
  assert.equal(press('mousedown', { detail: 1 }), false);
  assert.equal(press('click', { detail: 1 }), false);
});

test('창을 닫은 Enter를 떼지 않고 있으면 계속 막고, 다시 누르면 받는다', () => {
  const { guard, press, pass } = page();
  guard.closed();
  pass(CLOSE_GUARD_MS + 200);
  assert.equal(press('keydown', { key: 'Enter', repeat: true }), true);
  assert.equal(press('keydown', ENTER), false);
  assert.equal(press('keydown', { key: 'Enter', repeat: true }), false);
});
