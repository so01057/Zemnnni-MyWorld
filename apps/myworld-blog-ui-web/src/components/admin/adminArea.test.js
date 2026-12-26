/*
 * 운영 관리(/manage) 문지기: 확인 못 함, 로그인하지 않음, 권한 없음이 서로 다른 화면이 되는지.
 * 실제 AdminArea를 esbuild로 묶어 서버 렌더로 그린다. 로그인 화면으로 보냈는지는 location.replace로 본다.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';

const here = dirname(fileURLToPath(import.meta.url));
const ADDRESS = 'http://blog.test/manage?status=DRAFT';

let loaded;
const load = () => (loaded ??= bundle());

async function bundle() {
  const out = await build({
    stdin: {
      contents: `
        import * as React from 'react';
        import { createElement } from 'react';
        import { renderToStaticMarkup } from 'react-dom/server';
        import { AdminArea } from './AdminArea.jsx';
        export { React, createElement, renderToStaticMarkup, AdminArea };
      `,
      resolveDir: here,
      loader: 'jsx',
    },
    bundle: true, write: false, format: 'esm', platform: 'browser', jsx: 'automatic', logLevel: 'silent',
    loader: { '.js': 'jsx', '.css': 'empty', '.svg': 'empty', '.png': 'empty' },
    define: { 'import.meta.env': '{}', 'process.env.NODE_ENV': '"production"' },
  });
  const dir = mkdtempSync(join(tmpdir(), 'blog-admin-area-'));
  try {
    const file = join(dir, 'bundle.mjs');
    writeFileSync(file, out.outputFiles[0].text);
    return await import(pathToFileURL(file).href);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

/* 서명 없는 지어낸 토큰 */
const tokenOf = (role) => `head.${btoa(JSON.stringify({ sub: 'made-up', role }))}.sign`;

async function draw(session) {
  const { createElement, renderToStaticMarkup, AdminArea } = await load();
  const moves = [];
  const url = new URL(ADDRESS);
  globalThis.window = {
    location: { href: ADDRESS, origin: url.origin, pathname: url.pathname, search: url.search, replace: (to) => moves.push(to) },
    addEventListener() {}, removeEventListener() {},
  };
  try {
    const html = renderToStaticMarkup(createElement(AdminArea, {
      session: { accessToken: '', checking: false, isLoggedIn: false, loginStalled: false, loginUnverified: false, retryLogin() {}, api: {}, ...session },
      route: { page: 'posts' }, query: url.searchParams, dark: false,
    }));
    return { html, moves };
  } finally {
    delete globalThis.window;
  }
}

test('확인 못 함: 로그인 화면으로 보내지 않고 안내와 "다시 시도"를 보인다. 다시 확인하는 동안에도 안내가 남는다', async () => {
  const waiting = await draw({ loginUnverified: true });
  assert.match(waiting.html, /연결하지 못했어요/);
  assert.match(waiting.html, />다시 시도<\/button>/);
  assert.deepEqual(waiting.moves, []);

  const busy = await draw({ loginUnverified: true, checking: true });
  assert.match(busy.html, /연결하지 못했어요/);
  assert.match(busy.html, /aria-disabled="true" aria-busy="true">확인 중<\/button>/);
  assert.deepEqual(busy.moves, []);
});

test('다시 시도해서 되면 보던 주소에 그대로 남아 운영 관리가 열린다', async () => {
  const { html, moves } = await draw({ accessToken: tokenOf('ADMIN'), isLoggedIn: true });
  assert.match(html, /aria-label="운영 관리"/);
  assert.doesNotMatch(html, /연결하지 못했어요/);
  assert.deepEqual(moves, []);
});

test('로그인하지 않음: 지금처럼 보던 주소를 돌아올 곳으로 넣어 로그인 화면으로 보낸다', async () => {
  const { html, moves } = await draw({});
  assert.equal(html, '');
  assert.equal(moves.length, 1);
  assert.equal(new URL(moves[0]).searchParams.get('redirect_uri'), ADDRESS);
});

test('권한 없음: 지금처럼 안내만 보이고 로그인 화면으로 보내지 않는다', async () => {
  const { html, moves } = await draw({ accessToken: tokenOf('USER'), isLoggedIn: true });
  assert.match(html, /관리자만 볼 수 있어요/);
  assert.deepEqual(moves, []);
});

test('다시 시도가 요청 없이 바로 실패해도 "확인 중"을 0.5초 보이고 알림 칸은 비며, 그 뒤에 실패를 알린다', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const { React, renderToStaticMarkup, AdminArea } = await load();
  const slot = React.__SECRET_INTERNALS_DO_NOT_USE_OR_YOU_WILL_BE_FIRED.ReactCurrentDispatcher;
  /* 훅 자리에 작은 실행기를 넣어 AdminArea의 상태와 effect를 돌린다 */
  const cells = [];
  let index = 0;
  let effects = [];
  let dirty = false;
  const next = (make) => { const i = index; index += 1; cells[i] ??= make(); return cells[i]; };
  const changed = (cell, deps) => !cell.deps || deps.some((d, i) => !Object.is(d, cell.deps[i]));
  const dispatcher = {
    useState(initial) {
      const cell = next(() => ({ value: initial }));
      cell.set ??= (value) => { if (!Object.is(cell.value, value)) { cell.value = value; dirty = true; } };
      return [cell.value, cell.set];
    },
    useMemo(make, deps) {
      const cell = next(() => ({}));
      if (changed(cell, deps)) { cell.value = make(); cell.deps = deps; }
      return cell.value;
    },
    useEffect(run, deps) {
      const cell = next(() => ({}));
      if (changed(cell, deps)) effects.push(() => { cell.cleanup?.(); cell.cleanup = run(); });
      cell.deps = deps;
    },
  };
  let retries = 0;
  const session = {
    accessToken: '', checking: false, isLoggedIn: false, loginStalled: false, loginUnverified: true, retryLogin: () => { retries += 1; }, api: {},
  };
  let tree;
  const draw = () => {
    do {
      dirty = false;
      index = 0;
      const before = slot.current;
      slot.current = dispatcher;
      try { tree = AdminArea({ session, route: { page: 'posts' }, query: new URLSearchParams(), dark: false }); } finally { slot.current = before; }
      const queued = effects;
      effects = [];
      queued.forEach((run) => run());
    } while (dirty);
    return renderToStaticMarkup(tree);
  };
  const press = () => {
    const [section] = tree.props.children.filter((child) => child?.type === 'section');
    const actions = section.props.children.find((child) => child?.props?.className === 'state-notice-actions');
    actions.props.children.props.onClick();
    return draw();
  };
  const step = (ms) => { t.mock.timers.tick(ms); return draw(); };
  const announced = (html) => html.match(/<p class="mw-pending-status" role="status">([^<]*)<\/p>/)[1];

  draw();
  for (let i = 1; i <= 2; i += 1) {
    const pressed = press();
    assert.match(pressed, /aria-disabled="true" aria-busy="true">확인 중<\/button>/);
    assert.equal(announced(pressed), '');
    assert.match(press(), />확인 중<\/button>/);
    assert.equal(retries, i);
    assert.match(step(499), />확인 중<\/button>/);
    const done = step(1);
    assert.match(done, />다시 시도<\/button>/);
    assert.match(done, /<p class="state-notice-body">아직 연결되지 않아요/);
    assert.match(announced(step(200)), /^아직 연결되지 않아요/);
  }
});
