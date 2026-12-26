import test from 'node:test';
import assert from 'node:assert/strict';
import { dayAnchor, eventReturnTarget, focusLost } from './eventFocus.js';

const FOCUSABLE = 'button';

/* 선택자 문자열 → 요소로 흉내 낸 querySelector */
function node(name, matches = {}, extra = {}) {
  return { name, isConnected: true, tabIndex: -1, querySelector: (sel) => matches[sel] ?? null, ...extra };
}

const cellSel = '.calendar-cell[data-day="2026-12-16"]';
const barSel = '[data-event-id="ev1"]';

test('같은 일정 id의 새 막대 중 그 날짜 칸 안의 것을 먼저 고른다', () => {
  const barInCell = node('bar-in-cell');
  const barElsewhere = node('bar-elsewhere');
  const cell = node('cell', { [barSel]: barInCell });
  const root = node('root', { [cellSel]: cell, [barSel]: barElsewhere });
  assert.equal(eventReturnTarget(root, 'ev1', '2026-12-16', FOCUSABLE), barInCell);
});

test('그 날짜 칸에 막대가 없으면(다른 날로 옮김) 다른 날의 같은 일정 막대로 간다', () => {
  const barElsewhere = node('bar-elsewhere');
  const cell = node('cell');
  const root = node('root', { [cellSel]: cell, [barSel]: barElsewhere });
  assert.equal(eventReturnTarget(root, 'ev1', '2026-12-16', FOCUSABLE), barElsewhere);
});

test('막대가 모두 사라졌으면(삭제) 날짜 칸, 칸이 포커스를 못 받으면 칸 안의 첫 포커스 대상으로 간다', () => {
  const photoButton = node('photo-button');
  const desktopCell = node('cell', { [FOCUSABLE]: photoButton });
  assert.equal(eventReturnTarget(node('root', { [cellSel]: desktopCell }), 'ev1', '2026-12-16', FOCUSABLE), photoButton);
  const compactCell = node('cell', {}, { tabIndex: 0 });
  assert.equal(eventReturnTarget(node('root', { [cellSel]: compactCell }), 'ev1', '2026-12-16', FOCUSABLE), compactCell);
});

test('갈 곳이 없으면 null', () => {
  assert.equal(eventReturnTarget(node('root'), 'ev1', '2026-12-16', FOCUSABLE), null);
  assert.equal(eventReturnTarget(node('root', { [cellSel]: node('cell') }), 'ev1', '2026-12-16', FOCUSABLE), null);
  assert.equal(eventReturnTarget(null, 'ev1', '2026-12-16', FOCUSABLE), null);
});

test('일정 id 안의 따옴표는 선택자를 깨지 않게 막는다', () => {
  const bar = node('bar');
  const root = node('root', { '[data-event-id="a\\"b"]': bar });
  assert.equal(eventReturnTarget(root, 'a"b', null, FOCUSABLE), bar);
});

test('포커스가 body에 있거나 가진 요소가 사라졌으면 잃은 것이다', () => {
  const body = { isConnected: true };
  assert.equal(focusLost(body, body), true);
  assert.equal(focusLost(null, body), true);
  assert.equal(focusLost({ isConnected: false }, body), true);
  assert.equal(focusLost({ isConnected: true }, body), false);
});

test('일정 막대·시간 줄은 칸 안쪽에 두 겹 포커스 링을 그린다', async () => {
  const { readFileSync } = await import('node:fs');
  const css = readFileSync(new URL('./index.css', import.meta.url), 'utf8');
  const rule = /\.event-pill:focus-visible,\s*\.event-timed:focus-visible\s*\{([^}]*)\}/.exec(css);
  assert.ok(rule, '.event-pill·.event-timed의 :focus-visible 규칙이 있어야 한다');
  assert.match(rule[1], /outline:\s*2px solid var\(--color-text-1\)/);
  assert.match(rule[1], /outline-offset:\s*-2px/);
  assert.match(rule[1], /box-shadow:\s*inset[^;]*var\(--color-bg-surface\)/);
});

test('주간에서 연 일정이 지워지면 그 날짜 머리(휴대폰은 날짜 제목)로 간다', () => {
  for (const name of ['week-head-day', 'week-list-day']) {
    const day = node(name, {}, { tabIndex: 0 });
    const root = node('root', { [`.${name}[data-day="2026-12-16"]`]: day });
    assert.equal(dayAnchor(root, '2026-12-16'), day);
    assert.equal(eventReturnTarget(root, 'ev1', '2026-12-16', FOCUSABLE), day);
  }
});
