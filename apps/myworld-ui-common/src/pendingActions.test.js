/*
 * 기다리는 동작(로그아웃). 한 번만 보내는 판단과, 헤더가 그것을 그리는 모양.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { createPendingActions } from './pendingActions.js';
import { LOGOUT_PENDING_LABEL, pendingLabelOf } from './moreMenu.js';
import { createLogout } from './auth/session.js';

function pressable() {
  const seen = [];
  const requests = [];
  const logout = createLogout({
    request: () => new Promise((resolve) => { requests.push(resolve); }),
    onDone: () => {},
    onFailed: () => {},
  });
  const actions = createPendingActions((keys) => seen.push(keys));
  return { seen, requests, actions, press: () => actions.run('logout', logout) };
}

test('두 번 눌러도 요청은 한 번이고, 진행 중 표시도 한 번만 켜진다', async () => {
  const { seen, requests, press, actions } = pressable();
  const first = press();
  assert.equal(press(), null);
  await Promise.resolve();
  assert.equal(requests.length, 1);
  assert.equal(actions.isRunning('logout'), true);
  assert.deepEqual(seen, [['logout']]);
  requests[0](true);
  assert.equal(await first, true);
  assert.deepEqual(seen, [['logout'], []]);
});

test('실패하면(false, 예외) 진행 중이 풀리고 다시 누를 수 있다', async () => {
  const { seen, requests, press } = pressable();
  const first = press();
  await Promise.resolve();
  requests[0](false);
  assert.equal(await first, false);
  assert.deepEqual(seen.at(-1), []);
  assert.ok(press());
  await Promise.resolve();
  assert.equal(requests.length, 2);
  const failing = createPendingActions(() => {});
  assert.equal(await failing.run('x', () => Promise.reject(new Error('끊김'))), false);
  assert.equal(failing.isRunning('x'), false);
});

test('기다릴 것이 없는 동작은 진행 중으로 두지 않는다', () => {
  const seen = [];
  const actions = createPendingActions((keys) => seen.push(keys));
  assert.equal(actions.run('withdraw', () => {}), null);
  assert.equal(actions.run('none', undefined), null);
  assert.deepEqual(seen, []);
});

test('기다리는 동안의 글: 로그아웃은 정해진 문구, pendingLabel을 주면 그 글', () => {
  assert.equal(pendingLabelOf({ key: 'logout', label: '로그아웃' }), LOGOUT_PENDING_LABEL);
  assert.equal(LOGOUT_PENDING_LABEL, '로그아웃하는 중…');
  assert.equal(pendingLabelOf({ key: 'export', label: '내보내기' }), '내보내기 처리 중…');
  assert.equal(pendingLabelOf({ key: 'export', label: '내보내기', pendingLabel: '내보내는 중…' }), '내보내는 중…');
});

test('헤더는 기다리는 항목을 disabled가 아니라 aria-disabled로 막아 포커스를 남기고, 알림 칸은 늘 하나 그린다', () => {
  const jsx = readFileSync(new URL('./Header.jsx', import.meta.url), 'utf8');
  assert.match(jsx, /disabled=\{action\.disabled\}\s*aria-disabled=\{pending \|\| undefined\}\s*aria-busy=\{pending \|\| undefined\}/);
  assert.equal(jsx.match(/<PendingStatus /g).length, 1);
  assert.match(jsx, /<\/div>\s*<PendingStatus label=\{[^}]*\} \/>\s*<\/header>/, '메뉴 밖에 두어 메뉴가 닫혀도 남는다');
  const css = readFileSync(new URL('./header.css', import.meta.url), 'utf8');
  assert.match(css, /button:disabled,\s*\.header-more-dropdown > button\[aria-disabled="true"\] \{ opacity: 0\.5;/);
});

test('더보기 묶음은 data-menu-root라 거기서 연 Dialog가 닫히면 더보기 버튼으로 돌아간다', () => {
  const jsx = readFileSync(new URL('./Header.jsx', import.meta.url), 'utf8');
  const [, wrap] = /<div className="header-more-wrap"([^>]*)>\s*<button\s+ref=\{moreBtnRef\}/.exec(jsx);
  assert.match(wrap, /data-menu-root/);
});
