import { test } from 'node:test';
import assert from 'node:assert/strict';
import vm from 'node:vm';
import {
  createPreferencesFetcher,
  createThemeModeController,
  getSafeLocalStorage,
  normalizeThemeMode,
  resolveThemeMode,
  themeBootScript,
} from './themeMode.js';

function fakeRoot() {
  const attrs = {};
  return {
    attrs,
    style: {},
    setAttribute(name, value) { attrs[name] = value; },
  };
}

function fakeStorage(initial = {}) {
  const data = { ...initial };
  return {
    data,
    getItem: (key) => (key in data ? data[key] : null),
    setItem: (key, value) => { data[key] = String(value); },
  };
}

function fakeMatchMedia(dark) {
  const handlers = new Set();
  const mql = {
    matches: dark,
    addEventListener: (type, handler) => handlers.add(handler),
    removeEventListener: (type, handler) => handlers.delete(handler),
  };
  return {
    matchMedia: () => mql,
    setDark(value) {
      mql.matches = value;
      handlers.forEach((handler) => handler({ matches: value }));
    },
    listenerCount: () => handlers.size,
  };
}

const failing = { load: () => Promise.reject(new Error('down')), save: () => Promise.reject(new Error('down')) };

test('SYSTEM/LIGHT/DARK를 실제 값으로 푼다', () => {
  assert.equal(resolveThemeMode('LIGHT', true), 'light');
  assert.equal(resolveThemeMode('DARK', false), 'dark');
  assert.equal(resolveThemeMode('SYSTEM', true), 'dark');
  assert.equal(resolveThemeMode('SYSTEM', false), 'light');
  assert.equal(resolveThemeMode(undefined, true), 'dark');
  assert.equal(normalizeThemeMode('dark'), 'SYSTEM');
  assert.equal(normalizeThemeMode(null), 'SYSTEM');
});

test('처음에는 캐시 값으로 <html>에 data-theme와 color-scheme을 붙인다', () => {
  const root = fakeRoot();
  const media = fakeMatchMedia(false);
  const controller = createThemeModeController({ root, storage: fakeStorage({ mwThemeMode: 'DARK' }), matchMedia: media.matchMedia });
  assert.deepEqual(controller.getState(), { mode: 'DARK', resolved: 'dark' });
  assert.equal(root.attrs['data-theme'], 'dark');
  assert.equal(root.style.colorScheme, 'dark');
});

test('캐시가 없거나 깨졌으면 SYSTEM으로 시스템 설정을 따른다', () => {
  const root = fakeRoot();
  const controller = createThemeModeController({ root, storage: fakeStorage({ mwThemeMode: 'PURPLE' }), matchMedia: fakeMatchMedia(true).matchMedia });
  assert.deepEqual(controller.getState(), { mode: 'SYSTEM', resolved: 'dark' });
  assert.equal(root.attrs['data-theme'], 'dark');
});

test('서버 값을 읽어 적용하고 캐시한다', async () => {
  const root = fakeRoot();
  const storage = fakeStorage();
  const controller = createThemeModeController({ root, storage, matchMedia: fakeMatchMedia(true).matchMedia });
  const mode = await controller.syncFromServer({ load: async () => ({ themeModeCd: 'LIGHT', darkModeYn: 'Y' }) });
  assert.equal(mode, 'LIGHT');
  assert.deepEqual(controller.getState(), { mode: 'LIGHT', resolved: 'light' });
  assert.equal(root.attrs['data-theme'], 'light');
  assert.equal(storage.data.mwThemeMode, 'LIGHT');
});

test('API가 실패하면 SYSTEM으로 동작하고 캐시는 지킨다', async () => {
  const root = fakeRoot();
  const storage = fakeStorage({ mwThemeMode: 'DARK' });
  const controller = createThemeModeController({ root, storage, matchMedia: fakeMatchMedia(false).matchMedia });
  const mode = await controller.syncFromServer(failing);
  assert.equal(mode, 'SYSTEM');
  assert.deepEqual(controller.getState(), { mode: 'SYSTEM', resolved: 'light' });
  assert.equal(root.attrs['data-theme'], 'light');
  assert.equal(storage.data.mwThemeMode, 'DARK');
});

test('응답에 themeModeCd가 없으면 SYSTEM', async () => {
  const controller = createThemeModeController({ root: fakeRoot(), storage: fakeStorage(), matchMedia: fakeMatchMedia(false).matchMedia });
  assert.equal(await controller.syncFromServer({ load: async () => ({ darkModeYn: 'Y' }) }), 'SYSTEM');
  assert.equal(await controller.syncFromServer({ load: async () => null }), 'SYSTEM');
});

test('SYSTEM이면 시스템 설정 변화를 따라가고, 고정 모드면 따라가지 않는다', () => {
  const root = fakeRoot();
  const media = fakeMatchMedia(false);
  const controller = createThemeModeController({ root, storage: fakeStorage(), matchMedia: media.matchMedia });
  const seen = [];
  controller.subscribe((state) => seen.push(state.resolved));
  const stop = controller.watchSystem();

  media.setDark(true);
  assert.equal(controller.getState().resolved, 'dark');
  assert.equal(root.attrs['data-theme'], 'dark');

  controller.setMode('LIGHT');
  media.setDark(false);
  media.setDark(true);
  assert.equal(controller.getState().resolved, 'light');
  assert.equal(root.attrs['data-theme'], 'light');
  assert.deepEqual(seen, ['dark', 'light']);

  stop();
  assert.equal(media.listenerCount(), 0);
});

test('setMode는 바로 적용·캐시하고 PUT으로 themeModeCd만 보낸다', async () => {
  const root = fakeRoot();
  const storage = fakeStorage();
  const sent = [];
  const controller = createThemeModeController({ root, storage, matchMedia: fakeMatchMedia(false).matchMedia });
  const saved = await controller.setMode('DARK', { load: async () => ({}), save: async (mode) => sent.push(mode) });
  assert.equal(saved, true);
  assert.deepEqual(sent, ['DARK']);
  assert.equal(root.attrs['data-theme'], 'dark');
  assert.equal(storage.data.mwThemeMode, 'DARK');
  assert.equal(await controller.setMode('LIGHT', failing), false);
  assert.equal(root.attrs['data-theme'], 'light');
});

test('서버 응답을 기다리는 사이 사용자가 바꾼 값은 덮어쓰지 않는다', async () => {
  const controller = createThemeModeController({ root: fakeRoot(), storage: fakeStorage(), matchMedia: fakeMatchMedia(false).matchMedia });
  let resolveLoad;
  const pending = controller.syncFromServer({ load: () => new Promise((resolve) => { resolveLoad = resolve; }) });
  controller.setMode('DARK');
  resolveLoad({ themeModeCd: 'LIGHT' });
  assert.equal(await pending, 'DARK');
  assert.equal(controller.getState().mode, 'DARK');
});

test('fetch 방식은 Bearer 헤더로 GET/PUT하고 ApiResponse의 data를 꺼낸다', async () => {
  const calls = [];
  const fetchImpl = async (url, init = {}) => {
    calls.push({ url, init });
    return { ok: true, json: async () => ({ data: { themeModeCd: 'DARK' } }) };
  };
  const prefs = createPreferencesFetcher({ gatewayUrl: 'http://gw', accessToken: 't1', fetchImpl });
  assert.deepEqual(await prefs.load(), { themeModeCd: 'DARK' });
  await prefs.save('LIGHT');
  assert.equal(calls[0].url, 'http://gw/api/v1/users/me/preferences');
  assert.equal(calls[0].init.headers.Authorization, 'Bearer t1');
  assert.equal(calls[1].init.method, 'PUT');
  assert.equal(calls[1].init.body, JSON.stringify({ themeModeCd: 'LIGHT' }));
});

test('api 클라이언트를 주면 그것으로 부른다', async () => {
  const calls = [];
  const api = {
    get: async (path) => { calls.push(['get', path]); return { themeModeCd: 'LIGHT' }; },
    put: async (path, body) => { calls.push(['put', path, body]); },
  };
  const prefs = createPreferencesFetcher({ api });
  assert.deepEqual(await prefs.load(), { themeModeCd: 'LIGHT' });
  await prefs.save('DARK');
  assert.deepEqual(calls, [
    ['get', '/api/v1/users/me/preferences'],
    ['put', '/api/v1/users/me/preferences', { themeModeCd: 'DARK' }],
  ]);
});

test('인라인 첫 칠하기 스크립트가 캐시와 시스템 설정으로 data-theme를 붙인다', () => {
  const run = (cached, systemDark) => {
    const root = fakeRoot();
    const window = { matchMedia: () => ({ matches: systemDark }) };
    const localStorage = fakeStorage(cached ? { mwThemeMode: cached } : {});
    new Function('window', 'localStorage', 'document', themeBootScript())(window, localStorage, { documentElement: root });
    return [root.attrs['data-theme'], root.style.colorScheme];
  };
  assert.deepEqual(run('DARK', false), ['dark', 'dark']);
  assert.deepEqual(run('LIGHT', true), ['light', 'light']);
  assert.deepEqual(run(null, true), ['dark', 'dark']);
  assert.deepEqual(run('SYSTEM', false), ['light', 'light']);
});

/* 브라우저가 사이트 저장소를 막으면(Chrome 쿠키 전체 차단) window.localStorage 게터가 SecurityError를 던진다 */
function blockedWindow(dark) {
  const win = { matchMedia: () => ({ matches: dark }) };
  Object.defineProperty(win, 'localStorage', {
    get() {
      const error = new Error("Failed to read the 'localStorage' property from 'Window': Access is denied for this document.");
      error.name = 'SecurityError';
      throw error;
    },
  });
  return win;
}

test('저장소가 막히면 getSafeLocalStorage는 던지지 않고 null을 준다', () => {
  assert.equal(getSafeLocalStorage(blockedWindow(false)), null);
  assert.equal(getSafeLocalStorage(undefined), null);
  const storage = fakeStorage();
  assert.equal(getSafeLocalStorage({ localStorage: storage }), storage);
});

test('저장소가 막혀도 훅 초기화와 setMode가 SYSTEM으로 동작하고 PUT은 보낸다', async () => {
  const win = blockedWindow(true);
  const root = fakeRoot();
  const sent = [];
  const controller = createThemeModeController({
    root,
    storage: getSafeLocalStorage(win),
    matchMedia: win.matchMedia,
  });
  assert.deepEqual(controller.getState(), { mode: 'SYSTEM', resolved: 'dark' });
  assert.equal(root.attrs['data-theme'], 'dark');

  const saved = await controller.setMode('LIGHT', { load: async () => ({}), save: async (mode) => sent.push(mode) });
  assert.equal(saved, true);
  assert.deepEqual(sent, ['LIGHT']);
  assert.equal(root.attrs['data-theme'], 'light');

  assert.equal(await controller.syncFromServer({ load: async () => ({ themeModeCd: 'DARK' }) }), 'DARK');
  assert.equal(root.attrs['data-theme'], 'dark');
});

test('저장소 메서드가 던져도 읽기는 SYSTEM, 쓰기는 조용히 무시한다', async () => {
  const throwing = { getItem() { throw new Error('denied'); }, setItem() { throw new Error('denied'); } };
  const root = fakeRoot();
  const controller = createThemeModeController({ root, storage: throwing, matchMedia: fakeMatchMedia(false).matchMedia });
  assert.deepEqual(controller.getState(), { mode: 'SYSTEM', resolved: 'light' });
  assert.equal(await controller.setMode('DARK'), false);
  assert.equal(root.attrs['data-theme'], 'dark');
});

test('저장소가 막혀도 첫 칠하기 스크립트가 prefers-color-scheme으로 data-theme를 붙인다', () => {
  const run = (systemDark) => {
    const root = fakeRoot();
    const win = blockedWindow(systemDark);
    const context = vm.createContext({ window: win, document: { documentElement: root } });
    Object.defineProperty(context, 'localStorage', { get: () => win.localStorage });
    vm.runInContext(themeBootScript(), context);
    return [root.attrs['data-theme'], root.style.colorScheme];
  };
  assert.deepEqual(run(true), ['dark', 'dark']);
  assert.deepEqual(run(false), ['light', 'light']);
});
