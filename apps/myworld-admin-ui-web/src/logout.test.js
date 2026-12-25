import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

/* 헤더는 onClick이 Promise를 돌려줄 때만 끝날 때까지 버튼을 막는다 */
test('admin의 로그아웃 동작은 logout의 Promise를 돌려준다', () => {
  const app = readFileSync(new URL('./App.jsx', import.meta.url), 'utf8');
  assert.match(app, /const handleLogout = \(\) => logout\(\);/);
});
