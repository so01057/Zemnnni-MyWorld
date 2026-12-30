/*
 * 고치기 창에서 저장한 뒤의 일. 실제 App과 창을 esbuild로 묶어 DOM 없이 돌리고, 로그인 훅과 fetch만 지어낸다.
 * 진짜 브라우저에서 두 번 누르기는 scripts/e2e-screens.mjs의 edit-twice, edit-enter-twice 장면이 본다.
 */
import { afterEach, beforeEach, test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';
import { elementsIn, mountHooks } from '../../myworld-ui-common/src/testing/mountHooks.js';

const here = dirname(fileURLToPath(import.meta.url));
const reactDir = dirname(createRequire(import.meta.url).resolve('react/package.json'));
const fakeSession = {
  name: 'fake-session',
  setup(b) {
    b.onLoad({ filter: /[\\/]auth[\\/]useAuthSession\.js$/ }, () => ({ contents: 'export const useAuthSession = () => globalThis.__portfolioTestSession;', loader: 'js' }));
  },
};

let loaded;
const load = () => (loaded ??= (async () => {
  const out = await build({
    stdin: {
      contents: "import React from 'react'; import { createApiClient } from '@myworld/ui-common'; import App from './App.jsx'; export { React, App, createApiClient };",
      resolveDir: here, loader: 'jsx',
    },
    bundle: true, write: false, format: 'esm', platform: 'browser', jsx: 'automatic', logLevel: 'silent',
    plugins: [fakeSession], alias: { react: reactDir },
    loader: { '.js': 'jsx', '.css': 'empty', '.svg': 'empty', '.png': 'empty' },
    define: { 'import.meta.env': '{}', 'process.env.NODE_ENV': '"production"' },
  });
  const dir = mkdtempSync(join(tmpdir(), 'portfolio-app-'));
  try {
    const file = join(dir, 'bundle.mjs');
    writeFileSync(file, out.outputFiles[0].text);
    return await import(pathToFileURL(file).href);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
})());

const GLOBALS = ['window', 'document', 'localStorage', 'alert', '__portfolioTestSession'];
beforeEach(() => {
  const nowhere = { location: { search: '', pathname: '/', origin: 'http://localhost:5174' }, matchMedia: () => ({ matches: false, addEventListener() {}, removeEventListener() {} }) };
  globalThis.window = Object.assign(new EventTarget(), nowhere);
  globalThis.document = Object.assign(new EventTarget(), { documentElement: { style: {}, setAttribute() {}, removeAttribute() {} }, querySelector: () => null });
  globalThis.localStorage = { getItem: () => null, setItem() {}, removeItem() {} };
});
afterEach(() => { GLOBALS.forEach((name) => { delete globalThis[name]; }); });

const SAVED = {
  id: 'FAKE-ID', portfolioName: '지어낸 프로젝트', subtitle: '처음 부제', techStack: 'Java', startDt: '2024-01-02', endDt: '2024-03-04',
  projectRole: '', description: '', useYn: 'Y', links: [],
};
const reply = (status, data = null) => ({ ok: status < 400, status, headers: { get: (name) => (name === 'Content-Type' ? 'application/json' : null) }, json: async () => (status < 400 ? { data } : { detail: '지어낸 거절' }) });
const LOST = () => Promise.reject(new TypeError('지어낸 끊김'));

/* 로그인해 항목 하나를 보는 화면. page.answer는 다음 고치기의 답, page.list는 목록의 답이다. page.puts에 고치기 본문이 쌓인다 */
async function openApp(t) {
  const { React, App, createApiClient } = await load();
  const page = { puts: [], alerts: [], focused: [], answer: () => reply(200), list: () => reply(200, [SAVED]) };
  globalThis.alert = (text) => { page.alerts.push(text); };
  globalThis.document.querySelector = (css) => (css === `[data-portfolio-id="${SAVED.id}"]`
    ? { querySelector: (inner) => ({ focus: () => page.focused.push(inner) }) } : null);
  t.mock.method(globalThis, 'fetch', async (url, { method = 'GET', body } = {}) => {
    if (method === 'PUT') { page.puts.push(JSON.parse(body)); return page.answer(); }
    return url.endsWith('/api/v1/portfolios') ? page.list() : reply(200);
  });
  const token = `h.${Buffer.from(JSON.stringify({ sub: 'me' })).toString('base64url')}.s`;
  globalThis.__portfolioTestSession = {
    accessToken: token, isLoggedIn: true, checking: false, logout() {}, expire() {},
    api: createApiClient({ baseUrl: 'http://localhost:8080', getAccessToken: () => token }),
  };

  const app = mountHooks(React, () => App());
  const part = (name) => elementsIn(app.result).find((el) => el.type?.name === name);
  await app.settle();
  page.isOpen = () => Boolean(part('PortfolioModal'));
  page.readAgain = async () => {
    /* 상태를 바꾸면 목록을 다시 읽는다 */
    await part('PortfolioCard').props.onToggle(SAVED.id);
    await app.settle();
  };
  page.open = async () => {
    part('PortfolioCard').props.onEdit(part('PortfolioCard').props.portfolio);
    await app.settle();
    let last;
    const form = mountHooks(React, () => { last = part('PortfolioModal') ?? last; return last.type(last.props); });
    const find = (test) => elementsIn(form.result).find((el) => el.props && test(el));
    await form.settle();
    const settle = async () => { await app.settle(); await form.settle(); };
    return {
      subtitle: async (value) => { find((el) => el.props.placeholder?.startsWith('예: Spring Boot')).props.onChange({ target: { value } }); await settle(); },
      clearEnd: async () => { find((el) => el.props.className?.includes('btn-clear-date')).props.onClick(); await settle(); },
      date: async (i, value) => { elementsIn(form.result).filter((el) => el.props && el.props.mode === 'date')[i].props.onChange(value); await settle(); },
      save: async () => { find((el) => el.type === 'form').props.onSubmit({ preventDefault() {} }); await settle(); },
      cancel: async () => { last.props.onClose(); await settle(); },
    };
  };
  return page;
}

test('답 없이 끝난 저장 뒤 원래 값으로 돌려 저장하면, 그 칸을 원래 값으로 보낸다', async (t) => {
  for (const answer of [LOST, () => reply(500), () => reply(504)]) {
    const page = await openApp(t);
    const form = await page.open();
    await form.subtitle('바꾼 부제');
    page.answer = answer;
    await form.save();
    assert.equal(page.alerts.length, 1);
    assert.ok(page.isOpen());
    page.answer = () => reply(200);
    await form.subtitle('처음 부제');
    await form.save();
    assert.deepEqual(page.puts, [{ subtitle: '바꾼 부제' }, { subtitle: '처음 부제' }]);
    assert.equal(page.isOpen(), false);
    t.mock.restoreAll();
  }
});

test('창을 닫았다 다시 열어도 모르는 칸을 보내고, 저장되면 더는 보내지 않는다', async (t) => {
  const page = await openApp(t);
  page.answer = LOST;
  let form = await page.open();
  await form.clearEnd();
  await form.save();
  await form.cancel();
  page.answer = () => reply(200);
  form = await page.open();
  await form.subtitle('바꾼 부제');
  await form.save();
  assert.deepEqual(page.puts, [{ endDt: '' }, { subtitle: '바꾼 부제', endDt: '2024-03-04' }]);
  form = await page.open();
  await form.save();
  assert.equal(page.puts.length, 2);
});

test('서버가 거절한(4xx) 저장의 칸은 원래 값으로 돌리면 보내지 않는다', async (t) => {
  const page = await openApp(t);
  page.answer = () => reply(400);
  const form = await page.open();
  await form.subtitle('바꾼 부제');
  await form.save();
  await form.subtitle('처음 부제');
  await form.save();
  assert.deepEqual(page.puts, [{ subtitle: '바꾼 부제' }]);
  assert.equal(page.isOpen(), false);
});

test('목록을 다시 읽으면 모르는 칸이 없어지고, 읽지 못했으면 남는다', async (t) => {
  for (const [list, puts] of [[() => reply(200, [SAVED]), 1], [() => reply(500), 2]]) {
    const page = await openApp(t);
    page.answer = LOST;
    let form = await page.open();
    await form.subtitle('바꾼 부제');
    await form.save();
    await form.cancel();
    page.answer = () => reply(200);
    page.list = list;
    await page.readAgain();
    form = await page.open();
    await form.save();
    assert.equal(page.puts.length, puts);
    t.mock.restoreAll();
  }
});

test('옛 값으로 열려 있는 창의 모르는 칸은 목록을 다시 읽어도 남는다', async (t) => {
  const page = await openApp(t);
  page.answer = LOST;
  const form = await page.open();
  await form.subtitle('바꾼 부제');
  await form.save();
  page.answer = () => reply(200);
  await page.readAgain();
  await form.subtitle('처음 부제');
  await form.save();
  assert.deepEqual(page.puts.at(-1), { subtitle: '처음 부제' });
  assert.equal(page.puts.length, 2);
});

test('바꾼 것 없이 저장해 창이 닫히면 둘째 누름을 막고, 포커스는 그 카드의 수정 단추로 간다', async (t) => {
  const page = await openApp(t);
  const press = (type, props) => {
    const e = Object.assign(new Event(type, { cancelable: true }), props);
    globalThis.window.dispatchEvent(e);
    return e.defaultPrevented;
  };
  const form = await page.open();
  assert.equal(press('click', { detail: 1 }), false);
  await form.save();
  assert.deepEqual(page.puts, []);
  assert.equal(page.isOpen(), false);
  assert.deepEqual(page.focused, ['.btn-edit']);
  assert.equal(press('mousedown', { detail: 2 }), true);
  assert.equal(press('click', { detail: 2 }), true);
  assert.equal(press('keydown', { key: 'Enter' }), true);
  assert.equal(press('keydown', { key: ' ' }), true);
  assert.equal(press('keydown', { key: 'Tab' }), false);
});

test('날짜 칸이 null을 알리면 그 날짜를 지우고, 날짜를 알리면 그 날짜를 보낸다', async (t) => {
  const page = await openApp(t);
  const form = await page.open();
  await form.date(0, null);
  await form.date(1, new Date(2025, 5, 7));
  await form.save();
  assert.deepEqual(page.puts, [{ startDt: '', endDt: '2025-06-07' }]);
});
