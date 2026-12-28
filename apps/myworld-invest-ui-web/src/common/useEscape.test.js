/* 겹친 두 화면이 Escape를 나눠 받는가. 실제 훅을 작은 실행기로 돌리고 document는 필요한 것만 흉내 낸다 */
import { afterEach, test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import React from 'react';
import { mountHooks } from '../../../myworld-ui-common/src/testing/mountHooks.js';
import { OPEN_MENUS, useEscape } from './useEscape.js';

afterEach(() => { delete globalThis.document; });

/* keydown을 capture, bubble 차례로 부른다. menu.open은 머리말 메뉴나 도움말이 떠 있는가 */
function fakeDocument() {
  const listeners = { true: new Set(), false: new Set() };
  const menu = { open: false };
  globalThis.document = {
    addEventListener: (type, run, capture = false) => listeners[capture].add(run),
    removeEventListener: (type, run, capture = false) => listeners[capture].delete(run),
    querySelector: (css) => (css === OPEN_MENUS && menu.open ? {} : null),
  };
  const dispatch = (event) => [true, false].forEach((capture) => [...listeners[capture]].forEach((run) => run(event)));
  return { listeners, menu, dispatch };
}

test('위에 창이 있으면 Escape는 그 창만 닫고, 창이 닫힌 뒤의 Escape는 뒤 화면을 닫는다', async () => {
  const { dispatch } = fakeDocument();
  const open = { search: true, detail: true };
  const closeSearch = () => { open.search = false; };
  const closeDetail = () => { open.detail = false; };
  const detail = mountHooks(React, () => useEscape(closeDetail, !open.search));
  const search = mountHooks(React, () => useEscape(closeSearch, open.search));
  const press = async (key) => {
    dispatch({ key });
    await detail.settle();
    await search.settle();
  };
  await detail.settle();
  await search.settle();

  await press('a');
  assert.deepEqual(open, { search: true, detail: true });
  await press('Escape');
  assert.deepEqual(open, { search: false, detail: true });
  await press('Escape');
  assert.deepEqual(open, { search: false, detail: false });
});

test('머리말 메뉴나 도움말이 열려 있으면 그 Escape는 받지 않는다. 메뉴가 먼저 닫혀 화면에서 사라져도 그렇다', async () => {
  const { listeners, menu, dispatch } = fakeDocument();
  let closed = 0;
  const close = () => { closed += 1; };
  /* 먼저 듣기 시작한 메뉴가 같은 Escape로 스스로 사라진다 */
  listeners.false.add(() => { menu.open = false; });
  await mountHooks(React, () => useEscape(close)).settle();

  menu.open = true;
  dispatch({ key: 'Escape' });
  assert.deepEqual([closed, menu.open], [0, false]);
  dispatch({ key: 'Escape' });
  assert.equal(closed, 1);
});

test('한글 조합 중의 Escape는 닫지 않는다', async () => {
  const { dispatch } = fakeDocument();
  let closed = 0;
  const close = () => { closed += 1; };
  await mountHooks(React, () => useEscape(close)).settle();
  dispatch({ key: 'Escape', isComposing: true });
  assert.equal(closed, 0);
  dispatch({ key: 'Escape', isComposing: false });
  assert.equal(closed, 1);
});

test('공용 메뉴와 도움말이 지금도 그 이름을 쓴다', () => {
  const source = ['Header.jsx', 'OnboardingGuide.jsx'].map((file) => readFileSync(new URL(`../../../myworld-ui-common/src/${file}`, import.meta.url), 'utf8')).join('\n');
  const names = OPEN_MENUS.match(/\.[a-z-]+/g).map((name) => name.slice(1));
  assert.deepEqual(names, ['header-more-dropdown', 'closing', 'svc-menu-dropdown', 'myworld-onboarding-overlay']);
  names.forEach((name) => assert.ok(source.includes(name), name));
});
