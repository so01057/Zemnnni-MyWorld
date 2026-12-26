/*
 * 공통 헤더가 없는 화면의 로그아웃 버튼(T-92). 두 번 누름·실패 뒤 다시 누름의 판단은 ui-common pendingActions.test.js가 확인하고,
 * 여기서는 이 버튼이 그 훅을 쓰고 포커스를 잃지 않는 방식(aria-disabled)으로 막는지 본다.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const jsx = readFileSync(new URL('./LogoutButton.jsx', import.meta.url), 'utf8');

test('기다리는 동안 disabled가 아니라 aria-disabled로 막고, 누름은 usePendingActions의 run을 거친다', () => {
  assert.match(jsx, /aria-disabled=\{pending \|\| undefined\} aria-busy=\{pending \|\| undefined\}/);
  assert.doesNotMatch(jsx, /\sdisabled=/);
  assert.match(jsx, /onClick=\{\(\) => run\('logout', onLogout\)\}/);
});

test('진행 중임은 늘 그려 둔 알림 칸 하나로 알린다', () => {
  assert.equal(jsx.match(/<PendingStatus /g).length, 1);
  assert.match(jsx, /<PendingStatus label=\{pending \? LOGOUT_PENDING_LABEL : ''\} \/>/);
});

test('막힌 모양은 disabled와 같다', () => {
  const css = readFileSync(new URL('../index.css', import.meta.url), 'utf8');
  assert.match(css, /\.btn:disabled, \.btn\[aria-disabled="true"\] \{/);
});
