import { test } from 'node:test';
import assert from 'node:assert/strict';
import { openApp } from './testing/planApp.js';

/* 앱이 스스로 부른 새로 열기만 센다. 첫 새로 열기는 공통 세션 훅이 하고, 여기서는 그 훅이 가짜다 */
async function openCounted(t) {
  const page = await openApp(t);
  const opened = [];
  globalThis.window.location.replace = (to) => { opened.push(to); };
  const session = async (next) => {
    globalThis.__planTestSession = { ...globalThis.__planTestSession, ...next };
    await page.app.settle();
  };
  const pass = async (ms) => { t.mock.timers.tick(ms); await page.app.settle(); };
  return { opened, session, pass };
}

test('계정이 바뀐 뒤 5초 안에 새 화면이 뜨지 않으면 한 번만 더 연다', async (t) => {
  const { opened, session, pass } = await openCounted(t);
  await session({ accessToken: '', checking: true });
  await pass(4900);
  assert.deepEqual(opened, []);
  await pass(200);
  assert.deepEqual(opened, ['/']);
  await pass(60000);
  assert.deepEqual(opened, ['/']);
});

test('로그아웃하거나 세션이 끝난 것이면 새로 열지 않는다', async (t) => {
  const { opened, session, pass } = await openCounted(t);
  await session({ accessToken: '', checking: false });
  await pass(60000);
  assert.deepEqual(opened, []);
});
