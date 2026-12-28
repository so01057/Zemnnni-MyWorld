/*
 * 옵션 패널의 스위치와 Pink 기록 창이 설정 저장에 이어져 있는지. 실제 App을 esbuild로 묶어 DOM 없이 돌리고, 로그인 훅과 fetch만 지어낸다.
 */
import { afterEach, beforeEach, test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';
import { elementsIn, mountHooks, textOf } from '../../myworld-ui-common/src/testing/mountHooks.js';
import { FOCUSABLE, initialFocusIndex } from '../../myworld-ui-common/src/modalFocus.js';
import { GIVE_UP_DELAY_MS, REREAD_DELAY_MS } from './settingsStore.js';

const here = dirname(fileURLToPath(import.meta.url));
const reactDir = dirname(createRequire(import.meta.url).resolve('react/package.json'));
const fakeSession = {
  name: 'fake-session',
  setup(b) {
    b.onLoad({ filter: /[\\/]auth[\\/]useAuthSession\.js$/ }, () => ({ contents: 'export const useAuthSession = () => globalThis.__planTestSession;', loader: 'js' }));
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
  const dir = mkdtempSync(join(tmpdir(), 'plan-app-'));
  try {
    const file = join(dir, 'bundle.mjs');
    writeFileSync(file, out.outputFiles[0].text);
    const module = await import(pathToFileURL(file).href);
    /* 시험 실행기(mountHooks)에 없는 훅 */
    module.React.useId = () => 'id';
    return module;
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
})());

const GLOBALS = ['window', 'document', 'localStorage', '__planTestSession'];
beforeEach(() => {
  const page = new EventTarget();
  globalThis.window = Object.assign(page, { location: { search: '', pathname: '/', origin: 'http://localhost:5176' }, history: { state: null, replaceState() {}, pushState() {} }, setTimeout: (...args) => setTimeout(...args), clearTimeout: (id) => clearTimeout(id) });
  globalThis.document = Object.assign(new EventTarget(), { documentElement: { style: {}, setAttribute() {}, removeAttribute() {} }, querySelector: () => null, body: {}, activeElement: null });
  globalThis.localStorage = { getItem: () => null, setItem() {}, removeItem() {} };
});
afterEach(() => { GLOBALS.forEach((name) => { delete globalThis[name]; }); });

const STORED = { showHolidaysYn: 'Y', showAnniversariesYn: 'Y', showPeriodYn: 'Y', defaultCycleLength: 30, historyCycleCount: 4, notificationTime: '21:00:00' };
const reply = (status, body) => ({ ok: status < 400, status, headers: { get: (name) => (name === 'Content-Type' ? 'application/json' : null) }, json: async () => body });
const OK = () => reply(200, { data: STORED });
const DOWN = () => reply(503, {});
const LOST = () => Promise.reject(new TypeError('지어낸 끊김'));
const HANGS = ({ signal }) => new Promise((_, reject) => { signal?.addEventListener('abort', () => reject(signal.reason)); });

/* 로그인한 화면. reads는 설정 읽기의 답(다 쓰면 마지막 것), save, record, days는 설정 저장, 날짜 기록, 예정일의 답이다. page.saves에는 저장 본문이 쌓인다 */
async function openApp(t, { reads = [OK], save, record = () => reply(200, { data: null }), days = () => reply(200, { data: [] }) } = {}) {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const { React, App, createApiClient } = await load();
  const page = { saves: [], records: 0, asked: 0 };
  t.mock.method(globalThis, 'fetch', async (url, options = {}) => {
    const method = options.method ?? 'GET';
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
  page.settle = async () => { await app.settle(); await page.dialog?.settle(); };
  page.pass = async (ms) => {
    for (let left = ms; left > 0; left -= 100) { t.mock.timers.tick(100); await page.settle(); }
  };

  /* Pink 캘린더에서 "+ 기록 추가"로 창을 연다 */
  page.openDialog = async () => {
    const press = async (view, text) => {
      elementsIn(view.result).find((element) => element.type === 'button' && textOf(element) === text).props.onClick();
      await page.settle();
    };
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
const HISTORY = '기본 6주기';
const FIXED = '예: 30';

test('스위치와 알림 시각은 저마다 제 칸만 보낸다', async (t) => {
  const page = await openApp(t);
  const toggled = { target: { checked: false } };
  for (const [name, event, body] of [
    ['onToggleShowHolidays', toggled, { showHolidaysYn: 'N' }],
    ['onToggleShowAnniversaries', toggled, { showAnniversariesYn: 'N' }],
    ['onToggleShowPeriod', toggled, { showPeriodYn: 'N' }],
    ['onChangeNotificationTime', { target: { value: '07:15' } }, { notificationTime: '07:15' }],
  ]) {
    page.saves.length = 0;
    page.options()[name](event);
    await page.settle();
    assert.deepEqual(page.saves, [body], name);
  }
  const { showHolidays, showAnniversaries, showPeriod, notificationTime } = page.options();
  assert.deepEqual([showHolidays, showAnniversaries, showPeriod, notificationTime], [false, false, false, '07:15']);
});

test('설정을 읽지 못한 채 창을 열면 주기 칸과 저장이 꺼지고 까닭이 보이며, 날짜 기록은 된다', async (t) => {
  const page = await openApp(t, { reads: [DOWN] });
  await page.openDialog();
  const inside = () => elementsIn(page.cells());
  assert.deepEqual(page.isOff(), [true, true, true, true]);
  assert.match(page.text(), /설정을 불러오는 중이에요/);
  await page.pass(REREAD_DELAY_MS + 100);
  assert.deepEqual(page.isOff(), [true, true, true, true]);
  assert.match(page.text(), /설정을 불러오지 못해 지금은 바꿀 수 없어요\. 새로고침해 주세요\./);
  assert.doesNotMatch(page.text(), /불러오는 중/);
  assert.deepEqual(['평균으로 계산', '고정값 사용', '저장'].filter((text) => !inside().some((element) => element.type === 'button' && textOf(element) === text)), [], '끄는 묶음 안에 있다');
  assert.ok(inside().some((element) => element.props?.placeholder === HISTORY));
  assert.ok(inside().every((element) => !element.props?.['aria-current']), '모르는 방식을 고른 것으로 보이지 않는다');

  assert.ok(!inside().some((element) => textOf(element) === '기록 추가'));
  await page.press('기록 추가');
  assert.deepEqual([page.records, page.saves.length], [1, 0]);
});

test('읽히면 저장된 값이 채워지고 켜진다', async (t) => {
  const page = await openApp(t, { reads: [DOWN, OK] });
  await page.openDialog();
  await page.pass(REREAD_DELAY_MS + 100);
  assert.deepEqual(page.isOff(), [false, false, false, false, false]);
  assert.deepEqual([page.field(HISTORY).value, page.field(FIXED).value], ['4', '30']);
  assert.doesNotMatch(page.text(), /불러오/);
});

test('저장은 창에 보인 값과 달라진 칸만 보내고, 달라진 것이 없으면 보내지 않는다', async (t) => {
  const page = await openApp(t);
  await page.openDialog();
  await page.press('저장');
  assert.deepEqual([page.saves, page.asked], [[], 1]);
  assert.match(page.text(), /바뀐 것이 없어요/);
  assert.equal(page.busy(), false);
  await page.type(HISTORY, '6');
  await page.press('저장');
  await page.type(FIXED, '28');
  await page.press('저장');
  assert.deepEqual(page.saves, [{ historyCycleCount: 6 }, { defaultCycleLength: 28 }]);
  assert.doesNotMatch(page.text(), /바뀐 것이 없어요/);
  await page.press('평균으로 계산');
  await page.type(HISTORY, '');
  await page.press('저장');
  assert.deepEqual(page.saves.slice(2), [{ defaultCycleLength: null, historyCycleCount: null }]);
});

test('저장 실패는 창 안에 보인다. 서버의 글은 그대로, 연결이 끊긴 것은 공통 글로 보인다', async (t) => {
  let answer = () => reply(400, { detail: '지어낸 까닭' });
  const page = await openApp(t, { save: () => answer(), record: LOST });
  await page.openDialog();
  await page.type(HISTORY, '6');
  await page.press('저장');
  assert.match(page.text(), /지어낸 까닭/);
  assert.equal(page.busy(), false);
  answer = LOST;
  await page.press('저장');
  assert.match(page.text(), /서버에 연결할 수 없습니다\./);
  assert.doesNotMatch(page.text(), /지어낸/);
  assert.equal(page.field(HISTORY).value, '6', '적은 값은 남는다');
});

test('날짜 기록의 실패도 같은 글로 보인다', async (t) => {
  const page = await openApp(t, { record: LOST });
  await page.openDialog();
  await page.press('기록 추가');
  assert.match(page.text(), /서버에 연결할 수 없습니다\./);
  assert.doesNotMatch(page.text(), /지어낸/);
});

test('저장이 실패하고 다시 읽기에 답이 없어도 7초 안에 창을 닫을 수 있다', async (t) => {
  const page = await openApp(t, { reads: [OK, HANGS], save: DOWN });
  await page.openDialog();
  await page.type(HISTORY, '6');
  await page.press('저장');
  assert.equal(page.busy(), true);
  const saving = page.controls().at(-1).props;
  assert.deepEqual([saving.disabled, saving['aria-disabled']], [false, true], '포커스를 잃지 않는다');
  await page.press('저장 중...');
  assert.equal(page.saves.length, 1, '저장하는 동안에는 다시 보내지 않는다');
  await page.pass(5000 - 200);
  assert.equal(page.busy(), true);
  await page.pass(GIVE_UP_DELAY_MS + 1000);
  assert.equal(page.busy(), false);
});

/* Dialog가 첫 포커스를 고르는 규칙 그대로, 속성만으로 고른다. DOM에서는 장면 period-cells-off, period-cells-on이 본다 */
test('주기 칸이 꺼진 채 창을 열면 첫 포커스는 켜져 있는 종류 칸이 받는다', async (t) => {
  assert.match(FOCUSABLE, /input:not\(\[disabled\]\)/);
  const page = await openApp(t, { reads: [HANGS] });
  await page.openDialog();
  const enabled = elementsIn(page.dialog.result).filter((element) => ['button', 'input', 'select'].includes(element.type) && !element.props.disabled);
  assert.equal(enabled[initialFocusIndex(enabled.map((element) => ({ tagName: element.type.toUpperCase(), type: element.props.type })))].type, 'select');
});

test('저장은 됐는데 예정일을 받지 못하면, 저장을 다시 누를 때 설정은 보내지 않고 예정일만 다시 받는다', async (t) => {
  let days = () => reply(200, { data: [] });
  const page = await openApp(t, { days: () => days() });
  await page.openDialog();
  days = DOWN;
  await page.type(HISTORY, '6');
  await page.press('저장');
  assert.deepEqual([page.saves.length, page.asked], [1, 2]);
  assert.match(page.text(), /저장했어요\. 예정일은 아직/);
  await page.press('저장');
  assert.deepEqual([page.saves.length, page.asked], [1, 3]);
  assert.match(page.text(), /저장했어요\. 예정일은 아직/);
  await page.openDialog();
  days = () => reply(200, { data: [] });
  await page.press('저장');
  assert.deepEqual([page.saves.length, page.asked], [1, 4], '창을 다시 열어도 기억한다');
  assert.doesNotMatch(page.text(), /예정일은 아직|바뀐 것이/);
  await page.press('저장');
  assert.deepEqual([page.saves.length, page.asked], [1, 4]);
  assert.match(page.text(), /바뀐 것이 없어요/);
});
