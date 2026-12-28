import test from 'node:test';
import assert from 'node:assert/strict';
import { createOutsidePress } from './outsidePress.js';

const inside = { closest: () => null };
const slot = { closest: () => null };
const within = (own) => ({ closest: (selector) => (selector.split(', ').includes(own) ? {} : null) });

function setup() {
  const state = { open: true, closed: 0 };
  const press = createOutsidePress({
    isOpen: () => state.open, root: () => ({ contains: (el) => el === inside }), close: () => { state.open = false; state.closed += 1; },
  });
  const send = (name, target, extra) => {
    const e = { target, button: 0, detail: 1, stopped: false, prevented: false, preventDefault() { this.prevented = true; }, stopPropagation() { this.stopped = true; }, ...extra };
    press[name](e);
    return e.stopped && e.prevented;
  };
  return { state, down: (t, extra) => send('onMouseDown', t, extra), click: (t, extra) => send('onClick', t, extra) };
}

test('바깥을 누른 첫 번은 패널만 닫고, 두 번째부터는 그대로 닿는다', () => {
  const { state, down, click } = setup();
  assert.deepEqual([down(slot), click(slot)], [true, true]);
  assert.equal(state.closed, 1);
  assert.deepEqual([down(slot), click(slot)], [false, false]);
  assert.equal(state.closed, 1);
});

test('패널 안을 누르면 아무것도 막지 않는다', () => {
  const { state, down, click } = setup();
  assert.deepEqual([down(inside), click(inside)], [false, false]);
  assert.equal(state.closed, 0);
});

test('click 없이 끝난 누름 뒤의 키보드 click은 막지 않는다', () => {
  const { down, click } = setup();
  down(slot);
  assert.equal(click(slot, { detail: 0 }), false);
  const right = setup();
  right.down(slot, { button: 2 });
  assert.equal(right.click(slot), false, '오른쪽 단추는 click을 내지 않으므로 다음 click을 막지 않는다');
});

for (const [name, own] of [['온보딩 투어', '.myworld-onboarding-overlay'], ['저장 실패 안내', '.mw-toast']]) {
  test(`${name}의 단추는 패널이 닫혀도 누른 그대로 듣는다`, () => {
    const { state, down, click } = setup();
    assert.deepEqual([down(within(own)), click(within(own))], [false, false]);
    assert.equal(state.closed, 1);
  });
}
