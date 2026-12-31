/*
 * 로그인이 끊기거나 로그아웃할 때 화면을 남길지(T-40ee). 훅과 router를 함께 묶어 상태만 돌린다.
 * 진짜 브라우저의 초점·새 창·요청은 scripts/e2e-screens.mjs의 login-ended 장면이 본다.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';
import { USER_CHANGED_NOTICE_KEY as SHARED_KEY } from '../../../myworld-ui-common/src/auth/session.js';
import { mountHooks } from '../../../myworld-ui-common/src/testing/mountHooks.js';

const here = dirname(fileURLToPath(import.meta.url));

async function bundle() {
  const out = await build({
    stdin: {
      contents: `
        export { default as React } from 'react';
        export * from './useKeptLogin.js';
        export { setLeaveGuard } from '../router.jsx';
      `,
      resolveDir: here,
      loader: 'jsx',
    },
    bundle: true, write: false, format: 'esm', platform: 'browser', jsx: 'automatic', logLevel: 'silent',
    define: { 'process.env.NODE_ENV': '"production"' },
    plugins: [{
      name: 'toast-only',
      setup: ({ onResolve, onLoad }) => {
        onResolve({ filter: /^@myworld\/ui-common$/ }, () => ({ path: 'ui', namespace: 'fake' }));
        onLoad({ filter: /.*/, namespace: 'fake' }, () => ({ contents: 'export const showToast = (text) => globalThis.toasts.push(text);' }));
      },
    }],
  });
  const dir = mkdtempSync(join(tmpdir(), 'yuunnmy-kept-login-'));
  try {
    const file = join(dir, 'bundle.mjs');
    writeFileSync(file, out.outputFiles[0].text);
    return await import(pathToFileURL(file).href);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

/* 토큰은 '사람:번호'. 앱을 연 사람은 a다 */
async function open({ dirty = true, answer = true } = {}) {
  const { React, useKeptLogin, setLeaveGuard, ...texts } = await bundle();
  const seen = { asked: [], left: 0, moved: [], stored: [] };
  const world = { dirty, answer, silent: async () => null, logout: async () => true };
  globalThis.toasts = [];
  globalThis.document = Object.assign(new EventTarget(), { visibilityState: 'visible', body: {}, activeElement: null });
  globalThis.window = Object.assign(new EventTarget(), {
    confirm: (text) => { seen.asked.push(text); return world.answer; },
    location: { replace: (url) => seen.moved.push(url) },
    sessionStorage: { setItem: (...args) => seen.stored.push(args) },
  });
  setLeaveGuard(() => (world.dirty ? { text: '지어낸 물음', why: '까닭', leave: () => { seen.left += 1; } } : null));
  const session = { accessToken: 'a:1', checking: false, loginStalled: false, loginUnverified: false };
  const api = { userId: () => session.accessToken.split(':')[0], request: async () => {} };
  const calls = {
    expire: () => { session.accessToken = ''; },
    refresh: async () => { const token = await world.silent(); session.accessToken = token ?? ''; return token; },
    logout: async () => { const ok = await world.logout(); if (ok) session.accessToken = ''; return ok; },
  };
  const view = mountHooks(React, () => useKeptLogin({ ...session, ...calls, api }));
  await view.settle();
  const end = async () => { session.accessToken = ''; return view.settle(); };
  return { view, world, session, seen, end, texts };
}

test('고친 것이 있으면 화면을 붙잡고 앞 토큰을 그대로 넘긴다', async () => {
  const { end } = await open();
  const now = await end();
  assert.deepEqual([now.holding, now.asking, now.leaving, now.accessToken], [true, true, false, 'a:1']);
});

test('고친 것이 없으면 붙잡지 않는다', async () => {
  const { end, view, world } = await open({ dirty: false });
  assert.equal((await end()).holding, false);
  world.dirty = true;
  assert.equal((await view.settle()).holding, false, '로그인 화면으로 가기로 한 것을 뒤집지 않는다');
});

test('창이 뜬 뒤에 물을 것이 없어져도 화면을 갑자기 내리지 않는다', async () => {
  const { end, view, world } = await open();
  await end();
  world.dirty = false;
  assert.equal((await view.settle()).holding, true);
});

test('다시 확인하는 중(checking)이거나 로그인을 이어 가지 못한 때(loginStalled)는 붙잡지 않는다', async () => {
  for (const flag of ['checking', 'loginStalled', 'loginUnverified']) {
    const { session, end } = await open();
    session[flag] = true;
    assert.equal((await end()).holding, false, flag);
  }
});

test('같은 사람이 돌아오면 창을 닫고 알린다', async () => {
  const { end, view, world, seen, texts } = await open();
  await end();
  world.silent = async () => 'a:2';
  await view.result.check();
  const now = await view.settle();
  assert.deepEqual([now.holding, now.leaving, now.accessToken], [false, false, 'a:2']);
  assert.deepEqual(globalThis.toasts, [texts.BACK_TEXT]);
  assert.deepEqual(seen.moved, []);
});

test('화면으로 돌아오면(visibilitychange와 focus가 함께 와도) 한 번만 다시 받는다', async () => {
  const { end, view, world } = await open();
  await end();
  let asked = 0;
  world.silent = async () => { asked += 1; return 'a:2'; };
  document.dispatchEvent(new Event('visibilitychange'));
  window.dispatchEvent(new Event('focus'));
  await view.settle();
  assert.equal(asked, 1);
  assert.equal(view.result.holding, false);
});

test('아직 로그인하지 않았거나 확인하지 못하면 창을 두고 까닭을 보인다', async () => {
  const { end, view, world, texts } = await open();
  await end();
  await view.result.check();
  assert.deepEqual((await view.settle()).look, { busy: false, why: texts.NOT_YET_TEXT });
  world.silent = async () => { throw Object.assign(new Error('x'), { detail: '지어낸 까닭' }); };
  await view.result.check();
  const now = await view.settle();
  assert.deepEqual(now.look, { busy: false, why: '지어낸 까닭' });
  assert.equal(now.holding, true);
});

test('답이 없는 동안에는 확인하는 중이고 창은 그대로다', async () => {
  const { end, view, world } = await open();
  await end();
  world.silent = () => new Promise(() => {});
  view.result.check();
  const now = await view.settle();
  assert.deepEqual([now.asking, now.look.busy], [true, true]);
});

test('다른 사람이면 화면을 거두고 첫 화면을 새로 연다. 그 사람의 토큰은 화면에 넘기지 않는다', async () => {
  const { end, view, world, seen, texts } = await open();
  await end();
  world.silent = async () => 'b:1';
  await view.result.check();
  const now = await view.settle();
  assert.deepEqual([now.holding, now.leaving, now.other, now.accessToken], [false, true, true, '']);
  assert.deepEqual(seen.moved, ['/']);
  assert.deepEqual(seen.stored, [[SHARED_KEY, '1']]);
  assert.equal(texts.USER_CHANGED_NOTICE_KEY, SHARED_KEY);
  assert.deepEqual(globalThis.toasts, []);
});

test('로그아웃을 "취소"하면 요청도 없고 아무것도 바뀌지 않는다', async () => {
  const { view, world, seen, session } = await open({ answer: false });
  world.logout = async () => { throw new Error('부르면 안 된다'); };
  assert.equal(await view.result.signOut(), false);
  const now = await view.settle();
  assert.deepEqual([now.leaving, now.holding, seen.left, session.accessToken], [false, false, 0, 'a:1']);
  assert.deepEqual(seen.asked, ['지어낸 물음']);
});

test('로그아웃이 받아들여진 뒤에만 leave를 하고 화면을 남기지 않는다', async () => {
  const { view, world, seen } = await open();
  let answer;
  world.logout = () => new Promise((resolve) => { answer = resolve; });
  const out = view.result.signOut();
  await view.settle();
  assert.equal(seen.left, 0);
  answer(true);
  assert.equal(await out, true);
  const now = await view.settle();
  assert.deepEqual([now.leaving, now.holding, seen.left, seen.asked.length], [true, false, 1, 1]);
});

test('로그아웃이 실패하면 그대로다. 그사이 로그인이 끊겼으면 답이 온 뒤에 창을 띄운다', async () => {
  const { view, world, seen, end } = await open();
  let answer;
  world.logout = () => new Promise((resolve) => { answer = resolve; });
  const out = view.result.signOut();
  const waiting = await end();
  assert.deepEqual([waiting.holding, waiting.asking], [true, false]);
  answer(false);
  assert.equal(await out, false);
  const now = await view.settle();
  assert.deepEqual([now.asking, now.leaving, seen.left], [true, false, 0]);
});

test('물을 것이 없으면 묻지 않고 로그아웃한다', async () => {
  const { view, seen } = await open({ dirty: false });
  assert.equal(await view.result.signOut(), true);
  assert.equal((await view.settle()).leaving, true);
  assert.deepEqual(seen.asked, []);
});

test('탈퇴 뒤에는 고친 것이 있어도 묻지 않고 화면을 남기지 않는다', async () => {
  const { view, seen } = await open();
  view.result.withdrawn();
  const now = await view.settle();
  assert.deepEqual([now.leaving, now.holding, seen.asked.length], [true, false, 0]);
});

test('"저장하지 않고 로그인 화면으로"는 묻고, "취소"하면 창이 그대로다', async () => {
  const { end, view, world, seen } = await open({ answer: false });
  await end();
  view.result.abandon();
  assert.equal((await view.settle()).asking, true);
  assert.equal(seen.left, 0);
  world.answer = true;
  view.result.abandon();
  const now = await view.settle();
  assert.deepEqual([now.leaving, now.asking, seen.left], [true, false, 1]);
});
