/*
 * 처음 열 때의 로그인 확인: 토큰, 끝남, 확인 못 함이 저마다 어느 화면이 되는지.
 * 실제 useAuthSession과 LoginRequired를 esbuild로 묶고, React의 훅 자리에 작은 실행기를 넣어 상태와 effect를 돌린다.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';

const here = dirname(fileURLToPath(import.meta.url));

const bundled = build({
  stdin: {
    contents: `
      import * as React from 'react';
      import { renderToStaticMarkup } from 'react-dom/server';
      import LoginRequired from '../LoginRequired.jsx';
      import { useAuthSession } from './useAuthSession.js';
      export { React, renderToStaticMarkup, LoginRequired, useAuthSession };
    `,
    resolveDir: here,
    loader: 'jsx',
  },
  bundle: true, write: false, format: 'esm', platform: 'browser', jsx: 'automatic', logLevel: 'silent',
  loader: { '.js': 'jsx', '.css': 'empty' },
  define: { 'process.env.NODE_ENV': '"production"' },
});

/* returnedFromLoginOnce는 페이지마다 한 번 읽으므로 시험마다 묶음을 새로 읽는다 */
async function loadPage() {
  const dir = mkdtempSync(join(tmpdir(), 'ui-common-login-unverified-'));
  try {
    const file = join(dir, 'bundle.mjs');
    writeFileSync(file, (await bundled).outputFiles[0].text);
    return await import(pathToFileURL(file).href);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

/* 컴포넌트 하나를 그리는 작은 실행기. 상태가 바뀌면 다시 그리고 deps가 바뀐 effect를 돌린다 */
function mount(React, component) {
  const slot = React.__SECRET_INTERNALS_DO_NOT_USE_OR_YOU_WILL_BE_FIRED.ReactCurrentDispatcher;
  const cells = [];
  let index = 0;
  let effects = [];
  let dirty = false;
  const view = { result: undefined };
  const changed = (cell, deps) => !cell.deps || !deps || deps.some((d, i) => !Object.is(d, cell.deps[i]));
  const next = (make) => { const i = index; index += 1; cells[i] ??= make(); return cells[i]; };
  const useMemo = (make, deps) => {
    const cell = next(() => ({}));
    if (changed(cell, deps)) { cell.value = make(); cell.deps = deps; }
    return cell.value;
  };
  const dispatcher = {
    useState(initial) {
      const cell = next(() => ({ value: typeof initial === 'function' ? initial() : initial }));
      cell.set ??= (value) => {
        if (Object.is(cell.value, value)) return;
        cell.value = value;
        dirty = true;
      };
      return [cell.value, cell.set];
    },
    useRef: (value) => next(() => ({ current: value })),
    useMemo,
    useCallback: (fn, deps) => useMemo(() => fn, deps),
    useEffect(run, deps) {
      const cell = next(() => ({}));
      if (changed(cell, deps)) effects.push(() => { cell.cleanup?.(); cell.cleanup = run(); });
      cell.deps = deps;
    },
  };
  view.unmount = () => cells.forEach((cell) => cell.cleanup?.());
  view.settle = async () => {
    do {
      dirty = false;
      index = 0;
      const before = slot.current;
      slot.current = dispatcher;
      try { view.result = component(); } finally { slot.current = before; }
      const queued = effects;
      effects = [];
      queued.forEach((run) => run());
      for (let i = 0; i < 5; i += 1) await new Promise((resolve) => { setImmediate(resolve); });
    } while (dirty);
    return view.result;
  };
  return view;
}

/* 앱 하나를 연다. silent의 답은 server.status로 바꾼다(0은 네트워크 오류) */
async function openApp(t, { status, returned = false }) {
  t.mock.timers.enable({ apis: ['setTimeout', 'Date'], now: 1_000_000 });
  /* "확인 중"을 붙들어 두는 타이머 가운데 아직 남은 것 */
  const holds = new Set();
  const { setTimeout: startTimer, clearTimeout: stopTimer } = globalThis;
  t.mock.method(globalThis, 'setTimeout', (run, ms) => {
    const id = startTimer(() => { holds.delete(id); run(); }, ms);
    if (ms === 500 && String(run).includes('false')) holds.add(id);
    return id;
  });
  t.mock.method(globalThis, 'clearTimeout', (id) => { holds.delete(id); stopTimer(id); });
  const page = new EventTarget();
  const doc = Object.assign(new EventTarget(), { visibilityState: 'visible', getElementById: () => null, querySelector: () => null });
  const stored = new Map(returned ? [['myworld.loginReturn', '1']] : []);
  const values = {
    window: Object.assign(page, {
      location: { search: '', pathname: '/manage', origin: 'http://app.test' },
      sessionStorage: { getItem: (k) => stored.get(k) ?? null, setItem: (k, v) => stored.set(k, v), removeItem: (k) => stored.delete(k) },
    }),
    document: doc,
  };
  for (const [name, value] of Object.entries(values)) {
    const before = Object.getOwnPropertyDescriptor(globalThis, name);
    Object.defineProperty(globalThis, name, { value, configurable: true, writable: true });
    t.after(() => { if (before) Object.defineProperty(globalThis, name, before); else delete globalThis[name]; });
  }
  const server = { status, calls: 0, headers: {}, delay: 0 };
  t.mock.method(globalThis, 'fetch', async () => {
    server.calls += 1;
    if (!server.status) throw new TypeError('fetch failed');
    const answer = new Response(JSON.stringify(server.status === 200 ? { data: { accessToken: 'made-up' } } : {}), { status: server.status, headers: server.headers });
    if (server.delay) await new Promise((resolve) => { setTimeout(resolve, server.delay); });
    return answer;
  });

  const { React, renderToStaticMarkup, LoginRequired, useAuthSession } = await loadPage();
  const session = mount(React, () => useAuthSession('http://gateway.test'));
  let logins = 0;
  const propsOf = (s) => ({
    checking: s.checking, stalled: s.loginStalled, unverified: s.loginUnverified, onRetry: s.retryLogin, onLogin: () => { logins += 1; },
  });
  const required = mount(React, () => LoginRequired(propsOf(session.result)));
  const draw = async () => {
    const s = await session.settle();
    if (s.isLoggedIn && !s.checking) return 'app';
    await required.settle();
    return renderToStaticMarkup(required.result);
  };
  /* 시간을 ms만큼 한 번에 흘리고 다시 그린다 */
  const step = async (ms) => {
    t.mock.timers.tick(ms);
    for (let i = 0; i < 5; i += 1) await new Promise((resolve) => { setImmediate(resolve); });
    return draw();
  };
  return {
    server, page, doc, draw, step, holds,
    leave: () => required.unmount(),
    session: () => session.result,
    button: () => required.result.props.children.props.children.find((child) => child?.type === 'button'),
    logins: () => logins,
    /* 자동 재시도가 모두 끝날 만큼 흘린다 */
    async wait(ms = 30000) {
      for (let left = ms; left > 0; left -= 500) {
        t.mock.timers.tick(500);
        for (let i = 0; i < 5; i += 1) await new Promise((resolve) => { setImmediate(resolve); });
        /* 그 시각의 상태로 그려야 다음 타이머가 걸린다 */
        await draw();
      }
      return draw();
    },
  };
}

test('정상: 토큰을 받으면 바로 앱이 열린다', async (t) => {
  const app = await openApp(t, { status: 200 });
  assert.equal(await app.draw(), 'app');
  assert.equal(app.server.calls, 1);
  assert.equal(app.logins(), 0);
});

test('로그인하지 않음(401): 지금처럼 로그인 화면으로 한 번 보낸다', async (t) => {
  const app = await openApp(t, { status: 401 });
  await app.draw();
  assert.equal(app.session().loginUnverified, false);
  assert.equal(app.logins(), 1);
});

test('로그인에서 막 돌아왔는데 끝남이면 다시 보내지 않고 "다시 로그인" 안내다', async (t) => {
  const app = await openApp(t, { status: 401, returned: true });
  assert.match(await app.draw(), /다시 로그인/);
  assert.equal(app.session().loginStalled, true);
  assert.equal(app.logins(), 0);
});

for (const status of [502, 0]) {
  test(`확인 못 함(${status || '네트워크 오류'}): 로그인 화면으로 보내지 않고 "연결하지 못했어요"와 "다시 시도"를 보인다`, async (t) => {
    const app = await openApp(t, { status });
    assert.match(await app.draw(), /로그인 확인 중/);
    const html = await app.wait();
    assert.match(html, /<div role="alert"><h1[^>]*>연결하지 못했어요<\/h1>/);
    assert.match(html, />다시 시도<\/button>/);
    assert.equal(app.server.calls, 4);
    assert.equal(app.logins(), 0);

    /* 스스로는 더 보내지 않는다 */
    await app.wait(300000);
    assert.equal(app.server.calls, 4);
  });
}

test('"다시 시도"를 누르면 안내를 둔 채 버튼만 바뀌고, 되면 앱이 열린다', async (t) => {
  const app = await openApp(t, { status: 502 });
  await app.draw();
  /* 자동 재시도 셋은 길어도 15.6초에 끝난다. 25초 안이라 다시 누른 확인도 재시도를 기다린다 */
  await app.wait(16000);
  app.button().props.onClick();
  const busy = await app.draw();
  assert.match(busy, /연결하지 못했어요/);
  assert.match(busy, /aria-disabled="true" aria-busy="true">확인 중<\/button>/);
  const calls = app.server.calls;
  app.button().props.onClick();
  assert.equal(app.server.calls, calls);
  assert.match(await app.wait(), />다시 시도<\/button>/);

  app.server.status = 200;
  app.button().props.onClick();
  assert.equal(await app.draw(), 'app');
  assert.equal(app.session().loginUnverified, false);
  assert.equal(app.logins(), 0);
});

test('망이 돌아오거나 화면으로 돌아오면 스스로 다시 확인한다. 숨는 것은 계기가 아니고, 앱이 열리면 더 듣지 않는다', async (t) => {
  for (const comeBack of [
    (app) => app.page.dispatchEvent(new Event('online')),
    (app) => { app.doc.visibilityState = 'visible'; app.doc.dispatchEvent(new Event('visibilitychange')); },
  ]) {
    await t.test('계기', async (tt) => {
      const app = await openApp(tt, { status: 503 });
      await app.draw();
      await app.wait();
      const calls = app.server.calls;
      app.server.status = 200;
      app.doc.visibilityState = 'hidden';
      app.doc.dispatchEvent(new Event('visibilitychange'));
      await app.draw();
      assert.equal(app.server.calls, calls);
      comeBack(app);
      assert.equal(await app.draw(), 'app');
      assert.equal(app.server.calls, calls + 1);
      comeBack(app);
      await app.draw();
      assert.equal(app.server.calls, calls + 1);
    });
  }
});

test('확인하지 못하다가 끝남으로 밝혀지면 그때 로그인 화면으로 보낸다. 막 돌아온 화면이면 보내지 않는다', async (t) => {
  for (const returned of [false, true]) {
    await t.test(String(returned), async (tt) => {
      const app = await openApp(tt, { status: 502, returned });
      await app.draw();
      await app.wait();
      app.server.status = 401;
      app.button().props.onClick();
      await app.draw();
      assert.equal(app.session().loginStalled, returned);
      assert.equal(app.logins(), returned ? 0 : 1);
    });
  }
});

const FAILED = /<p class="mw-login-required-body">아직 연결되지 않아요\. 잠시 뒤 다시 시도해 주세요\.<\/p>/;
const announced = (html) => html.match(/<p class="mw-pending-status" role="status">([^<]*)<\/p>/)[1];

test('다시 시도가 연달아 두 번 실패해도 그때마다 알림 칸의 글이 바뀌고, 같은 단추가 남는다', async (t) => {
  const app = await openApp(t, { status: 502 });
  await app.draw();
  const first = await app.wait(30000);
  /* 실제 화면은 누른 즉시 "확인 중"을 그린 뒤에 답이 온다. 실행기에서도 그렇게 되게 답을 늦춘다 */
  app.server.delay = 500;
  assert.match(first, /로그인을 확인하지 못했어요/);
  assert.equal(announced(first), '');
  for (let i = 0; i < 2; i += 1) {
    app.button().props.onClick();
    const busy = await app.draw();
    assert.equal(announced(busy), '');
    assert.match(busy, />확인 중<\/button>/);
    const after = await app.wait(1000);
    assert.match(after, FAILED);
    assert.match(announced(after), /^아직 연결되지 않아요/);
    assert.match(after, />다시 시도<\/button>/);
    assert.equal(app.button().type, 'button');
  }
  assert.equal(app.server.calls, 6);
});

test('Retry-After 전이라 요청 없이 바로 실패해도 "확인 중"을 0.5초 보이고, 연달아 눌러도 그때마다 그렇다', async (t) => {
  const app = await openApp(t, { status: 429 });
  app.server.headers = { 'Retry-After': '60' };
  await app.draw();
  /* 자동 재시도 셋은 180초에 끝난다. 마지막 답의 Retry-After가 남은 때에 누른다 */
  await app.wait(190000);
  assert.equal(app.server.calls, 4);
  for (let i = 0; i < 3; i += 1) {
    app.button().props.onClick();
    const pressed = await app.draw();
    assert.match(pressed, /aria-disabled="true" aria-busy="true">확인 중<\/button>/);
    assert.equal(announced(pressed), '');
    assert.equal(app.session().checking, false);
    const held = await app.step(499);
    assert.match(held, />확인 중<\/button>/);
    assert.equal(announced(held), '');
    const done = await app.step(1);
    assert.match(done, /aria-disabled="false" aria-busy="false">다시 시도<\/button>/);
    assert.match(done, FAILED);
    assert.match(announced(await app.step(200)), /^아직 연결되지 않아요/);
  }
  assert.equal(app.server.calls, 4);
});

for (const delay of [0, 100]) {
  test(`다시 시도가 ${delay}ms 만에 되면 0.5초를 기다리지 않고 앱이 열리고, 안내를 치우면 타이머가 남지 않는다`, async (t) => {
    const app = await openApp(t, { status: 502 });
    await app.draw();
    await app.wait(30000);
    app.server.status = 200;
    app.server.delay = delay;
    app.button().props.onClick();
    const pressed = await app.draw();
    if (delay) {
      assert.match(pressed, />확인 중<\/button>/);
      assert.equal(app.holds.size, 1);
      assert.equal(await app.step(delay), 'app');
      app.leave();
    } else {
      assert.equal(pressed, 'app');
    }
    assert.equal(app.holds.size, 0);
  });
}

test('"확인 중"인 사이에 화면이 사라져도 타이머가 남지 않는다', async (t) => {
  const app = await openApp(t, { status: 502 });
  await app.draw();
  await app.wait(30000);
  app.server.delay = 5000;
  app.button().props.onClick();
  await app.draw();
  assert.equal(app.holds.size, 1);
  app.leave();
  assert.equal(app.holds.size, 0);
});

test('두 번째 다시 시도에서 되면 앱이 열린다', async (t) => {
  const app = await openApp(t, { status: 502 });
  await app.draw();
  await app.wait(30000);
  app.server.delay = 500;
  app.button().props.onClick();
  await app.draw();
  assert.match(await app.wait(1000), FAILED);
  app.server.status = 200;
  app.server.delay = 0;
  app.button().props.onClick();
  assert.equal(await app.draw(), 'app');
});

for (const [seconds, slow] of [[3, false], [5, true]]) {
  test(`처음 확인이 ${seconds}초에 끝나면 ${slow ? '4초에 "연결이 늦어지고 있어요"가 된 뒤' : '글을 바꾸지 않고'} 앱이 열린다`, async (t) => {
    const app = await openApp(t, { status: 200 });
    app.server.delay = seconds * 1000;
    const seen = [await app.draw()];
    for (let ms = 500; ms < seconds * 1000; ms += 500) seen.push(await app.wait(500));
    assert.equal(seen.some((html) => /연결이 늦어지고 있어요\. 조금만 기다려 주세요\./.test(html)), slow);
    assert.match(seen[0], /로그인 확인 중…/);
    assert.equal(await app.wait(500), 'app');
  });
}

test('429의 Retry-After가 60초면 25초에 안내가 나오고, 60초 전에는 다시 눌러도 요청이 더 나가지 않는다', async (t) => {
  const app = await openApp(t, { status: 429 });
  app.server.headers = { 'Retry-After': '60' };
  await app.draw();
  assert.match(await app.wait(24500), /연결이 늦어지고 있어요/);
  const shown = await app.wait(500);
  assert.match(shown, /연결하지 못했어요/);
  assert.match(shown, />다시 시도<\/button>/);
  app.button().props.onClick();
  await app.draw();
  assert.match(await app.wait(26000), FAILED);
  app.server.status = 200;
  await app.wait(8500);
  assert.equal(app.server.calls, 1);
  assert.equal(await app.wait(500), 'app');
  assert.equal(app.server.calls, 2);
  assert.equal(app.logins(), 0);
});
