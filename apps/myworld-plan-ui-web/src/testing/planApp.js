/**
 * @작성자 : zemnnni
 * @파일명 : planApp
 * @작성일 : 2026-12-29
 * @설명 : 시험에서만 쓴다(앱이 가져오지 않는다). 실제 App을 esbuild로 묶어 DOM 없이 돌리고, 로그인 훅, toast, fetch만 지어낸다.
 */
import { afterEach, beforeEach } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';
import { elementsIn, mountHooks, textOf } from '../../../myworld-ui-common/src/testing/mountHooks.js';

const here = join(dirname(fileURLToPath(import.meta.url)), '..');
const reactDir = dirname(createRequire(import.meta.url).resolve('react/package.json'));
const fakeParts = {
  name: 'fake-parts',
  setup(b) {
    b.onLoad({ filter: /[\\/]auth[\\/]useAuthSession\.js$/ }, () => ({ contents: 'export const useAuthSession = () => globalThis.__planTestSession;', loader: 'js' }));
    /* 공통 toast는 진짜 DOM에 그린다. 시험에서는 띄운 글만 모은다 */
    b.onLoad({ filter: /[\\/]myworld-ui-common[\\/]src[\\/]toast\.js$/ }, () => ({ contents: 'export const TOAST_DURATION_MS = 8000; export const dismissToast = () => {}; export const showToast = (text) => { globalThis.__planTestToasts.push(text); };', loader: 'js' }));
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
    plugins: [fakeParts], alias: { react: reactDir },
    loader: { '.js': 'jsx', '.css': 'empty', '.svg': 'empty', '.png': 'empty' },
    define: { 'import.meta.env': '{}', 'process.env.NODE_ENV': '"production"' },
  });
  const dir = mkdtempSync(join(tmpdir(), 'plan-app-'));
  try {
    const file = join(dir, 'bundle.mjs');
    writeFileSync(file, out.outputFiles[0].text);
    const module = await import(pathToFileURL(file).href);
    /* 시험 실행기(mountHooks)에 없는 훅 */
    module.React.useId = () => 'id';
    /* 앱이 뜰 때 한 번 건 듣기(꾹 누른 Escape)는 이때의 window에 있다 */
    return { ...module, firstWindow: globalThis.window };
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
})());

const GLOBALS = ['window', 'document', 'localStorage', '__planTestSession', '__planTestToasts'];
beforeEach(() => {
  const page = new EventTarget();
  globalThis.window = Object.assign(page, { location: { search: '', pathname: '/', origin: 'http://localhost:5176' }, history: { state: null, replaceState() {}, pushState() {} }, setTimeout: (...args) => setTimeout(...args), clearTimeout: (id) => clearTimeout(id), confirm: () => true });
  globalThis.document = Object.assign(new EventTarget(), { documentElement: { style: {}, setAttribute() {}, removeAttribute() {} }, querySelector: () => null, body: {}, activeElement: null });
  globalThis.__planTestToasts = [];
  globalThis.localStorage = { getItem: () => null, setItem() {}, removeItem() {} };
});
afterEach(() => { GLOBALS.forEach((name) => { delete globalThis[name]; }); });

export const STORED = { showHolidaysYn: 'Y', showAnniversariesYn: 'Y', showPeriodYn: 'Y', defaultCycleLength: 30, historyCycleCount: 4, notificationTime: '21:00:00' };
export const reply = (status, body) => ({ ok: status < 400, status, headers: { get: (name) => (name === 'Content-Type' ? 'application/json' : null) }, json: async () => body });
export const OK = () => reply(200, { data: STORED });
export const DOWN = () => reply(503, {});
export const LOST = () => Promise.reject(new TypeError('지어낸 끊김'));
export const HANGS = ({ signal }) => new Promise((_, reject) => { signal?.addEventListener('abort', () => reject(signal.reason)); });

/* 로그인한 화면. on(요청)이 답을 주면 그것을 쓴다(요청: { method, path, body, options }). reads는 설정 읽기의 답(다 쓰면 마지막 것), save, record, days는 설정 저장, 날짜 기록, 예정일의 답이다. page.saves에는 저장 본문이, page.toasts에는 띄운 안내의 글이 쌓인다 */
export async function openApp(t, { reads = [OK], save, record = () => reply(200, { data: null }), days = () => reply(200, { data: [] }), on = () => undefined } = {}) {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const { React, App, createApiClient, firstWindow } = await load();
  const page = { saves: [], records: 0, asked: 0, toasts: globalThis.__planTestToasts, firstWindow };
  t.mock.method(globalThis, 'fetch', async (url, options = {}) => {
    const method = options.method ?? 'GET';
    const answer = on({ method, path: url.split('/plan').at(-1), body: typeof options.body === 'string' ? JSON.parse(options.body) : options.body, options });
    if (answer) return answer;
    if (url.endsWith('/plan/settings') && method === 'GET') return (reads.length > 1 ? reads.shift() : reads[0])(options);
    if (url.endsWith('/plan/settings')) {
      assert.equal(method, 'PATCH');
      const body = JSON.parse(options.body);
      page.saves.push(body);
      return save ? save(options) : reply(200, { data: { ...STORED, ...body } });
    }
    if (url.endsWith('/plan/period/markers') && method === 'POST') { page.records += 1; return record(options); }
    if (url.includes('/plan/period/predictions')) { page.asked += 1; return days(options); }
    return reply(200, { data: [] });
  });
  const token = `h.${Buffer.from(JSON.stringify({ sub: 'me' })).toString('base64url')}.s`;
  const api = createApiClient({ baseUrl: 'http://localhost:8080', getAccessToken: () => token });
  globalThis.__planTestSession = { accessToken: token, checking: false, api, logout() {}, expire() {} };

  const app = mountHooks(React, () => App());
  const part = (view, name) => elementsIn(view.result).find((element) => element.type?.name === name);
  await app.settle();
  page.options = () => part(app, 'PlanOptionsMenu').props;
  /* 창이 겹쳐 있으면(후보 카드 위의 고치기 창) 모두 돌린다 */
  const windows = [];
  page.settle = async () => {
    await app.settle();
    for (const view of new Set([...windows, page.dialog])) await view?.settle();
    if (windows.length > 1) await app.settle();
  };
  page.pass = async (ms) => {
    for (let left = ms; left > 0; left -= 100) { t.mock.timers.tick(100); await page.settle(); }
  };

  const press = async (view, text) => {
    elementsIn(view.result).find((element) => element.type === 'button' && textOf(element) === text).props.onClick();
    await page.settle();
  };
  /* 앱이 지금 띄운 창의 속성. 없으면 undefined */
  page.shown = (name) => part(app, name)?.props;
  /* 앱이 띄운 창 하나를 따로 돌린다. 창이 닫힌 뒤에는 마지막 속성으로 돈다(진짜 화면처럼 답을 기다리던 일은 이어진다) */
  page.mount = async (name) => {
    const { type: Window, props } = part(app, name);
    let last = props;
    const view = mountHooks(React, () => { last = part(app, name)?.props ?? last; return Window(last); });
    page.dialog = view;
    windows.push(view);
    await page.settle();
    return {
      press: (text) => press(view, text),
      view,
      find: (test) => elementsIn(view.result).find((element) => element.props && test(element)),
      text: () => elementsIn(view.result).filter((element) => element.type === 'p' || element.type?.name === 'AlbumWarning').map(textOf).join('\n'),
    };
  };
  page.app = app;

  /* Pink 캘린더에서 "+ 기록 추가"로 창을 연다 */
  page.openDialog = async () => {
    await press(app, 'Pink 캘린더');
    await press(app, '+ 기록 추가');
    const Dialog = part(app, 'PeriodMarkerModal').type;
    page.dialog = mountHooks(React, () => Dialog(part(app, 'PeriodMarkerModal').props));
    await page.settle();
    page.press = (text) => press(page.dialog, text);
    page.field = (placeholder) => elementsIn(page.dialog.result).find((element) => element.props?.placeholder === placeholder)?.props;
    page.type = async (placeholder, value) => { page.field(placeholder).onChange({ target: { value } }); await page.settle(); };
    page.cells = () => elementsIn(page.dialog.result).find((element) => element.props?.role === 'group');
    /* 주기 칸과 단추. 저마다 스스로 꺼져야 한다 */
    page.controls = () => elementsIn(page.cells()).filter((element) => ['button', 'input'].includes(element.type));
    page.isOff = () => page.controls().map((element) => Boolean(element.props.disabled));
    page.text = () => elementsIn(page.dialog.result).filter((element) => element.type === 'p' || element.type?.name === 'AlbumWarning').map(textOf).join('\n');
    page.busy = () => page.dialog.result.props.busy;
  };
  return page;
}
