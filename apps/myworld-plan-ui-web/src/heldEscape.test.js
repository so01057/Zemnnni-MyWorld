import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createHeldEscape } from './heldEscape.js';

function fake() {
  let onKey;
  const held = createHeldEscape({ addEventListener: (_, run) => { onKey = run; } });
  /* 창까지 닿았으면 true */
  const press = (repeat = false, key = 'Escape') => {
    let reached = true;
    onKey({ key, repeat, preventDefault() {}, stopImmediatePropagation() { reached = false; } });
    return reached;
  };
  return { held, press };
}

test('창이 떠 있으면 꾹 누른 Escape는 막고, 뗐다가 다시 누르면 받는다', () => {
  const { held, press } = fake();
  held.open();
  assert.deepEqual([press(), press(true), press(true), press()], [true, false, false, true]);
  assert.equal(press(true, 'Enter'), true, '다른 키는 그대로 둔다');
});

test('첫 누름에 창이 닫혀도 떼기 전까지는 아래 창에 닿지 않는다', () => {
  const { held, press } = fake();
  const close = held.open();
  press();
  close();
  assert.equal(press(true), false);
  assert.deepEqual([press(), press(true)], [true, true], '올리기 창이 없을 때 누른 것은 건드리지 않는다');
});
