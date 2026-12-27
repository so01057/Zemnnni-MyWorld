/*
 * 로그인 확인 중·로그아웃됨·대시보드·몰컴 모드는 App의 서로 다른 return으로 끝난다. 어느 return으로 끝나든
 * 부른 훅의 순서와 개수가 같아야 한다. 다르면 화면이 바뀌는 순간 React가 예외(#310, #300)를 던져 빈 화면이 된다.
 * 실제 App을 esbuild로 묶고 세션 훅만 바꿔 끼운 뒤, React의 훅 자리에 기록기를 넣어 부른 순서를 견준다.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';

const here = dirname(fileURLToPath(import.meta.url));
const reactDir = dirname(createRequire(import.meta.url).resolve('react/package.json'));

/* 세션 상태를 테스트가 정한다. 나머지는 모두 실제 코드다 */
const fakeSession = {
  name: 'fake-session',
  setup(b) {
    b.onLoad({ filter: /[\\/]auth[\\/]useAuthSession\.js$/ }, () => ({
      contents: 'export const useAuthSession = () => globalThis.__investTestSession;',
      loader: 'js',
    }));
  },
};

async function loadApp() {
  const out = await build({
    stdin: {
      contents: `
        import * as React from 'react';
        import App from './App.jsx';
        export { React, App };
      `,
      resolveDir: here,
      loader: 'jsx',
    },
    bundle: true, write: false, format: 'esm', platform: 'browser', jsx: 'automatic', logLevel: 'silent',
    plugins: [fakeSession],
    /* 앱과 공통 UI가 저마다 다른 react를 찾으면 기록기가 한쪽에만 걸린다. 한 벌로 묶는다(vite의 dedupe와 같다) */
    alias: { react: reactDir },
    loader: { '.js': 'jsx', '.css': 'empty', '.svg': 'empty', '.png': 'empty' },
    define: { 'import.meta.env': '{}', 'process.env.NODE_ENV': '"production"' },
  });
  const dir = mkdtempSync(join(tmpdir(), 'invest-app-hooks-'));
  try {
    const file = join(dir, 'bundle.mjs');
    writeFileSync(file, out.outputFiles[0].text);
    return await import(pathToFileURL(file).href);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

/* App을 한 번 부르고, 부른 훅의 이름을 차례로 돌려준다. effect는 돌리지 않는다 */
function hooksCalled({ React, App }, session, stored = {}) {
  const calls = [];
  const initial = (value) => (typeof value === 'function' ? value() : value);
  const hooks = {
    useState: (value) => [initial(value), () => {}],
    useReducer: (_, arg, init) => [init ? init(arg) : arg, () => {}],
    useRef: (value) => ({ current: value }),
    useMemo: (make) => make(),
    useCallback: (fn) => fn,
    useContext: (context) => context._currentValue,
    useSyncExternalStore: (_, getSnapshot) => getSnapshot(),
    useId: () => 'id',
  };
  const recorder = new Proxy(hooks, {
    get: (target, name) => (...args) => {
      calls.push(name);
      return target[name]?.(...args);
    },
  });
  const slot = React.__SECRET_INTERNALS_DO_NOT_USE_OR_YOU_WILL_BE_FIRED.ReactCurrentDispatcher;
  const before = slot.current;
  globalThis.__investTestSession = { accessToken: '', checking: false, isLoggedIn: false, loginStalled: false, api: {}, ...session };
  globalThis.localStorage = { getItem: (key) => stored[key] ?? null, setItem() {}, removeItem() {} };
  globalThis.window = globalThis;
  globalThis.document = { documentElement: { style: {}, setAttribute() {} } };
  slot.current = recorder;
  try {
    const element = App();
    return { calls, element };
  } finally {
    slot.current = before;
    delete globalThis.__investTestSession;
    delete globalThis.localStorage;
    delete globalThis.window;
    delete globalThis.document;
  }
}

test('App은 로그인 확인 중·로그아웃됨·대시보드·몰컴 모드에서 같은 훅을 같은 순서로 부른다', async () => {
  const loaded = await loadApp();
  const token = `header.${Buffer.from(JSON.stringify({ sub: 'user-a' })).toString('base64url')}.signature`;
  const loggedIn = { accessToken: token, isLoggedIn: true };
  const checking = hooksCalled(loaded, { checking: true });
  const loggedOut = hooksCalled(loaded, {});
  const dashboard = hooksCalled(loaded, loggedIn);
  const stealth = hooksCalled(loaded, loggedIn, { 'investStealth:user-a': 'Y' });

  /* 네 상태가 정말 서로 다른 return으로 끝났는지 먼저 본다 */
  assert.equal(checking.element.props.checking, true);
  assert.equal(loggedOut.element.props.checking, false);
  assert.equal(dashboard.element.props.className, 'app-layout');
  assert.equal(typeof stealth.element.props.onExit, 'function');

  assert.ok(checking.calls.includes('useEffect'));
  assert.deepEqual(loggedOut.calls, checking.calls, '로그아웃됨');
  assert.deepEqual(dashboard.calls, checking.calls, '대시보드');
  assert.deepEqual(stealth.calls, checking.calls, '몰컴 모드');
});
