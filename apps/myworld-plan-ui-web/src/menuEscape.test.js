import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { handleMenuEscape } from './menuEscape.js';

const press = (key, isComposing = false) => {
  const e = { key, isComposing, used: false, preventDefault() { this.used = true; } };
  let closed = 0;
  return [handleMenuEscape(e, () => { closed += 1; }), e.used, closed];
};

test('Escape는 패널을 닫고 다른 키와 한글 조합 중의 Escape는 건드리지 않는다', () => {
  assert.deepEqual(press('Escape'), [true, true, 1]);
  assert.deepEqual(press('Enter'), [false, false, 0]);
  assert.deepEqual(press('Escape', true), [false, false, 0]);
});

test('옵션 패널은 Escape와 버튼 다시 누르기 모두 포커스를 연 버튼으로 돌리며 닫는다', () => {
  const app = readFileSync(new URL('./App.jsx', import.meta.url), 'utf8');
  const menu = app.slice(app.indexOf('function PlanOptionsMenu('), app.indexOf('function groupOwnPeriodRanges('));
  assert.match(menu, /closeToTrigger = \(\) => \{ triggerRef\.current\?\.focus\(\); setOpen\(false\); \}/);
  assert.match(menu, /handleMenuEscape\(e, closeToTrigger\)/);
  assert.match(menu, /onClick=\{\(\) => \(open \? closeToTrigger\(\) : setOpen\(true\)\)\}/);
});
