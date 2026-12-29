/*
 * 탈퇴에 성공했을 때만 그 사용자의 값을 지우고, 지운 뒤에 onWithdrawn을 부르는지.
 * 실제 WithdrawalDialog와 createApiClient를 esbuild로 묶고, React의 훅 자리에 작은 실행기를 넣어 돌린다. 값은 모두 지어낸 것이다.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';
import { elementsIn, mountHooks } from './testing/mountHooks.js';

const here = dirname(fileURLToPath(import.meta.url));
const bundled = build({
  stdin: {
    contents: `
      import * as React from 'react';
      import WithdrawalDialog from './WithdrawalDialog.jsx';
      import { createApiClient } from './api/client.js';
      export { React, WithdrawalDialog, createApiClient };
    `,
    resolveDir: here,
    loader: 'jsx',
  },
  bundle: true, write: false, format: 'esm', platform: 'browser', jsx: 'automatic', logLevel: 'silent',
  loader: { '.js': 'jsx', '.css': 'empty' },
  define: { 'process.env.NODE_ENV': '"production"' },
});

/* 지운 사용자는 페이지마다 기억하므로 시험마다 묶음을 새로 읽는다 */
async function loadPage() {
  const dir = mkdtempSync(join(tmpdir(), 'ui-common-withdrawal-'));
  try {
    const file = join(dir, 'bundle.mjs');
    writeFileSync(file, (await bundled).outputFiles[0].text);
    return await import(pathToFileURL(file).href);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

const token = (sub) => `header.${Buffer.from(JSON.stringify({ sub })).toString('base64url')}.signature`;
const json = (status, body) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
const STORED = ['investStealth:user-a', 'investStealth:user-b', 'mwThemeMode'];

/* 창을 열어 확인 문구를 넣고 제출한다. answer는 POST의 답이다 */
async function withdraw(t, { answer, sub = 'user-a', blocked = false }) {
  const page = await loadPage();
  const data = new Map(STORED.map((key) => [key, '1']));
  const storage = {
    get length() { return data.size; },
    key: (i) => [...data.keys()][i] ?? null,
    removeItem: (key) => { data.delete(key); },
  };
  const win = { addEventListener() {}, removeEventListener() {}, sessionStorage: null };
  Object.defineProperty(win, 'localStorage', { get: () => { if (blocked) throw new Error('SecurityError'); return storage; } });
  globalThis.window = win;
  globalThis.document = { body: { nodeType: 1, children: [] }, activeElement: null };
  t.after(() => { delete globalThis.window; delete globalThis.document; });

  let current = sub === null ? 'made-up' : token(sub);
  t.mock.method(globalThis, 'fetch', async (url, { method }) => {
    if (method === 'GET') return json(200, { data: { consequences: [], passwordRequired: false, confirmText: '탈퇴' } });
    /* 답이 오는 동안 토큰이 비어도 보내기 전의 사용자를 지운다 */
    current = '';
    return answer();
  });
  const api = page.createApiClient({ getAccessToken: () => current });
  const calls = [];
  const props = { api, onClose() {}, onWithdrawn: () => calls.push([...data.keys()]) };
  const view = mountHooks(page.React, () => page.WithdrawalDialog(props));
  const find = (type, match = () => true) => elementsIn(view.result.children).find((el) => el.type === type && match(el.props));
  await view.settle();
  find('input', (p) => p.type === 'text').props.onChange({ target: { value: '탈퇴' } });
  await view.settle();
  await find('form').props.onSubmit({ preventDefault() {} });
  await view.settle();
  return { left: [...data.keys()], calls };
}

const OK = () => json(200, { data: null });

test('성공하면 onWithdrawn보다 먼저 내 값만 지운다', async (t) => {
  const { left, calls } = await withdraw(t, { answer: OK });
  assert.deepEqual(left, ['investStealth:user-b', 'mwThemeMode']);
  assert.deepEqual(calls, [['investStealth:user-b', 'mwThemeMode']]);
});

for (const [name, answer] of [
  ['거절', () => json(400, { code: 'MADE001', detail: '지어낸 거절' })],
  ['서버 오류', () => new Response('', { status: 503 })],
  ['연결 끊김', () => { throw new TypeError('network'); }],
  ['성공인데 본문이 깨짐', () => new Response('{', { status: 200, headers: { 'Content-Type': 'application/json' } })],
]) {
  test(`실패했거나 결과를 모르면 지우지 않는다: ${name}`, async (t) => {
    const { left, calls } = await withdraw(t, { answer });
    assert.deepEqual(left, STORED);
    assert.deepEqual(calls, []);
  });
}

test('사용자를 모르면 지우지 않고 탈퇴 뒤의 흐름은 이어진다', async (t) => {
  const { left, calls } = await withdraw(t, { answer: OK, sub: null });
  assert.deepEqual(left, STORED);
  assert.equal(calls.length, 1);
});

test('저장소를 못 쓰는 브라우저에서도 탈퇴 뒤의 흐름은 이어진다', async (t) => {
  const { calls } = await withdraw(t, { answer: OK, blocked: true });
  assert.equal(calls.length, 1);
});
