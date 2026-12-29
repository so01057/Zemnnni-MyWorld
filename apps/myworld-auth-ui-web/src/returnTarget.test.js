/*
 * 로그인이 끝나면 처음 온 앱으로 돌아가는지. 실제 App을 esbuild로 묶어 작은 실행기로 돌리고, 답은 시험이 늦게 준다.
 * 새로 고침은 같은 sessionStorage와 주소로 화면을 다시 여는 것으로 흉내 낸다. 주소, 토큰, 계정은 모두 지어낸 것이다.
 */
import { after, test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';
import { elementsIn, mountHooks, textOf } from '../../myworld-ui-common/src/testing/mountHooks.js';
import { OAUTH_REDIRECT_KEY } from './cookieNotice.js';

const AUTH = 'http://localhost:8080';
const ADMIN = 'http://localhost:5178';
const APP = 'http://localhost:5175/from-app';
const OTHER_APP = 'http://localhost:5176/other-app';
const OUTSIDE = 'https://outside.example/';
const PENDING = '/api/v1/auth/oauth/pending/';
const LOGIN = '/api/v1/auth/login';

const here = dirname(fileURLToPath(import.meta.url));
const reactDomRequire = createRequire(createRequire(import.meta.url).resolve('react-dom/package.json'));
const reactDir = dirname(reactDomRequire.resolve('react/package.json'));

let loaded;
const loadApp = () => (loaded ??= bundle());

async function bundle() {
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
    alias: { react: reactDir },
    loader: { '.js': 'jsx', '.css': 'empty', '.svg': 'empty', '.png': 'empty' },
    define: { 'import.meta.env': '{}', 'process.env.NODE_ENV': '"production"' },
  });
  const dir = mkdtempSync(join(tmpdir(), 'auth-ui-return-target-'));
  try {
    const file = join(dir, 'bundle.mjs');
    writeFileSync(file, out.outputFiles[0].text);
    return await import(pathToFileURL(file).href);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

const realFetch = globalThis.fetch;
after(() => {
  delete globalThis.window;
  delete globalThis.document;
  globalThis.fetch = realFetch;
});

/* 화면 하나를 연다. silent: 이미 로그인돼 있는가. 켜진 제공자 목록과 silent의 답은 바로 오고, 나머지는 reply로 준다 */
async function openTab({ search = '', stored = new Map(), silent = false } = {}) {
  const { React, App } = await loadApp();
  const went = [];
  const calls = [];
  const response = ({ status = 200, ...body } = {}) => ({ ok: status < 300, status, headers: new Headers(), json: async () => body });
  const location = { pathname: '/', search, set href(url) { went.push(url); } };
  const win = {
    location,
    history: { replaceState: (state, title, url) => { location.search = url.includes('?') ? url.slice(url.indexOf('?')) : ''; } },
    sessionStorage: { getItem: (k) => stored.get(k) ?? null, setItem: (k, v) => stored.set(k, v), removeItem: (k) => stored.delete(k) },
    localStorage: { getItem: () => null, setItem() {}, removeItem() {} },
  };
  const doc = { documentElement: { style: {}, setAttribute() {} } };
  const fetchImpl = (url) => {
    const path = url.slice(AUTH.length);
    if (path === '/oauth2/providers') return Promise.resolve(response({ data: ['google'] }));
    if (path === '/api/v1/auth/silent') return Promise.resolve(silent ? response({ data: { accessToken: 'made-up' } }) : response({ status: 401 }));
    return new Promise((resolve, reject) => { calls.push({ path, resolve, reject }); });
  };

  const view = mountHooks(React, App);
  const tab = { went, stored, location };
  tab.act = async (run) => {
    Object.assign(globalThis, { window: win, document: doc, fetch: fetchImpl });
    run?.();
    await view.settle();
  };
  const find = (what, matches) => {
    const found = elementsIn(view.result).find(matches);
    assert.ok(found, `${what}을(를) 찾지 못했다. 지금 화면: ${tab.title()}`);
    return found;
  };
  tab.title = () => textOf(elementsIn(view.result).find((el) => el.type === 'h1'));
  tab.click = (label) => tab.act(() => { find(label, (el) => el.type === 'button' && textOf(el) === label).props.onClick(); });
  tab.type = (id, value) => tab.act(() => { find(id, (el) => el.props?.id === id).props.onChange({ target: { value } }); });
  tab.submit = () => tab.act(() => { find('form', (el) => el.type === 'form').props.onSubmit({ preventDefault() {} }); });
  /* 그 주소로 보낸 요청 가운데 아직 답하지 않은 첫 번째에 답한다. 답이 'lost'면 연결이 끊긴 것이다 */
  tab.reply = (path, answer) => tab.act(() => {
    const at = calls.findIndex((c) => c.path.startsWith(path));
    assert.ok(at >= 0, `${path} 요청이 없다`);
    const [call] = calls.splice(at, 1);
    if (answer === 'lost') call.reject(new TypeError('Failed to fetch'));
    else call.resolve(response(answer));
  });
  tab.sendLogin = async () => {
    assert.equal(tab.title(), '로그인');
    await tab.type('auth-login-id', 'made-up-user');
    await tab.type('auth-login-password', 'made-up-pass');
    await tab.submit();
  };
  tab.login = async () => {
    await tab.sendLogin();
    await tab.reply(LOGIN);
  };
  tab.reload = (options) => openTab({ search: location.search, stored, ...options });
  await tab.act();
  return tab;
}

const kept = (uri = APP) => new Map([[OAUTH_REDIRECT_KEY, uri]]);

/* 소셜 로그인에서 돌아온 화면. leave는 그만두는 버튼, path는 진행 요청의 주소다 */
const SCREENS = [
  { status: 'existing', title: '연동된 계정이 있어요', leave: '다른 방법으로 로그인', path: '/api/v1/auth/oauth/confirm/', go: (tab) => tab.click('이 계정으로 로그인') },
  { status: 'link', title: '같은 이메일의 계정이 있어요', leave: '잇지 않고 돌아가기', path: '/api/v1/auth/oauth/confirm/', go: (tab) => tab.click('이 계정에 잇기') },
  { status: 'new', title: 'Google로 가입', leave: '취소', path: '/api/v1/auth/oauth/register', go: (tab) => tab.submit() },
];
const RETRY = { title: '소셜 로그인 확인', leave: '다른 방법으로 로그인' };

async function openScreen(screen, stored = kept()) {
  const tab = await openTab({ search: '?oauth_pending=made-up-pending', stored });
  await tab.reply(PENDING, screen === RETRY
    ? { status: 503 }
    : { data: { status: screen.status, provider: 'GOOGLE', email: 'ma***@example.com', nickname: '지어낸이' } });
  assert.equal(tab.title(), screen.title);
  return tab;
}

test('가입, 확인, 잇기: 그대로 끝내면 원래 앱으로 간다', async () => {
  for (const screen of SCREENS) {
    const tab = await openScreen(screen);
    await screen.go(tab);
    await tab.reply(screen.path);
    assert.deepEqual(tab.went, [APP], screen.title);
    assert.equal(tab.stored.size, 0, screen.title);
  }
});

test('가입, 확인, 잇기: 요청 중에 그만두고 로그인 칸을 적는 사이 뒤늦게 성공해도 원래 앱으로 간다', async () => {
  for (const screen of SCREENS) {
    const tab = await openScreen(screen);
    await screen.go(tab);
    await tab.click(screen.leave);
    assert.equal(tab.title(), '로그인');
    await tab.type('auth-login-id', 'made-up-user');
    await tab.reply(screen.path);
    assert.deepEqual(tab.went, [APP], screen.title);
  }
});

test('소셜 네 화면: 새로 고친 뒤 아이디로 로그인하면 원래 앱으로 가고, 저장해 둔 주소는 남지 않는다', async () => {
  for (const screen of [...SCREENS, RETRY]) {
    const tab = await (await openScreen(screen)).reload();
    assert.equal(tab.stored.size, 0, screen.title);
    await tab.login();
    assert.deepEqual(tab.went, [APP], screen.title);
    /* 로그인하기 전에 한 번 더 새로 고쳐도 같다 */
    const again = await tab.reload();
    await again.login();
    assert.deepEqual(again.went, [APP], screen.title);
  }
});

test('허용하지 않은 주소는 저장해 둔 것이든 주소창의 것이든 가지 않는다', async () => {
  for (const uri of [OUTSIDE, 'javascript:alert(1)', 'http://localhost.outside.example/', 'http://user:pass@localhost:5175/']) {
    for (const screen of SCREENS) {
      const late = await openScreen(screen, kept(uri));
      await screen.go(late);
      await late.click(screen.leave);
      await late.reply(screen.path);
      assert.deepEqual(late.went, [ADMIN], uri);
    }
    const reloaded = await (await openScreen(RETRY, kept(uri))).reload();
    assert.equal(reloaded.location.search, '', uri);
    await reloaded.login();
    assert.deepEqual(reloaded.went, [ADMIN], uri);

    const direct = await openTab({ search: `?redirect_uri=${encodeURIComponent(uri)}` });
    await direct.login();
    assert.deepEqual(direct.went, [ADMIN], uri);
  }
});

test('요청 중에 그만둔 뒤 늦은 실패: 로그인 화면에 남고, 다른 방법으로 로그인하면 원래 앱으로 간다', async () => {
  for (const screen of SCREENS) {
    for (const answer of [{ status: 409, code: 'MADE001' }, { status: 503 }, 'lost']) {
      const tab = await openScreen(screen);
      await screen.go(tab);
      await tab.click(screen.leave);
      await tab.reply(screen.path, answer);
      assert.deepEqual(tab.went, []);
      await tab.login();
      assert.deepEqual(tab.went, [APP], screen.title);
    }
  }
});

test('요청 중 새로 고침이나 뒤로 가기: 서버가 이미 로그인시켰으면 원래 앱으로, 아니면 로그인한 뒤 원래 앱으로 간다', async () => {
  for (const screen of SCREENS) {
    const signedIn = await openScreen(screen);
    await screen.go(signedIn);
    assert.deepEqual((await signedIn.reload({ silent: true })).went, [APP], screen.title);

    const notYet = await openScreen(screen);
    await screen.go(notYet);
    const reloaded = await notYet.reload();
    await reloaded.login();
    assert.deepEqual(reloaded.went, [APP], screen.title);
  }
});

test('"다시 확인" 중에 다른 방법으로 로그인: 늦은 답이 화면을 바꾸지 않고, 로그인하면 원래 앱으로 간다', async () => {
  const tab = await openScreen(RETRY);
  await tab.click('다시 확인');
  await tab.click(RETRY.leave);
  await tab.reply(PENDING, { data: { status: 'link', provider: 'GOOGLE', email: 'ma***@example.com' } });
  assert.equal(tab.title(), '로그인');
  await tab.login();
  assert.deepEqual(tab.went, [APP]);
});

test('그만둔 뒤 로그인 요청 중에 가입 화면으로 옮겨도, 로그인이 되면 원래 앱으로 간다', async () => {
  for (const screen of [...SCREENS, RETRY]) {
    const tab = await openScreen(screen);
    await tab.click(screen.leave);
    await tab.sendLogin();
    await tab.click('회원가입');
    assert.equal(tab.title(), '회원가입');
    await tab.reply(LOGIN);
    assert.deepEqual(tab.went, [APP], screen.title);
  }
});

test('서로 다른 앱에서 온 두 탭은 섞어 진행해도 저마다 원래 앱으로 간다', async () => {
  const [, link, signUp] = SCREENS;
  const first = await openScreen(link, kept(APP));
  const second = await openScreen(signUp, kept(OTHER_APP));
  await link.go(first);
  await signUp.go(second);
  await first.click(link.leave);
  await second.reply(signUp.path);
  await first.login();
  assert.deepEqual(first.went, [APP]);
  assert.deepEqual(second.went, [OTHER_APP]);
});

test('끝내지 않은 소셜 로그인의 주소가 남은 탭에 다른 앱이 로그인을 부르면, 지금 부른 앱으로 간다', async () => {
  const search = `?redirect_uri=${encodeURIComponent(OTHER_APP)}`;
  assert.deepEqual((await openTab({ search, stored: kept(APP), silent: true })).went, [OTHER_APP]);
  const tab = await openTab({ search, stored: kept(APP) });
  await tab.login();
  assert.deepEqual(tab.went, [OTHER_APP]);
});

/* 주소창의 redirect_uri와 저장해 둔 주소의 짝마다 갈 곳. 주소창에 두 번 있으면 첫 번째 값을 본다 */
const IN_URL = [
  ['허용', [OTHER_APP], OTHER_APP],
  ['허용 안 됨', [OUTSIDE], null],
  ['없음', [], null],
  ['두 번: 허용, 허용 안 됨', [OTHER_APP, OUTSIDE], OTHER_APP],
  ['두 번: 허용 안 됨, 허용', [OUTSIDE, OTHER_APP], null],
  ['두 번: 허용 안 됨, 허용 안 됨', [OUTSIDE, OUTSIDE], null],
];
const STORED = [['허용', APP, APP], ['허용 안 됨', OUTSIDE, null], ['없음', null, null]];

const PAIRS = IN_URL.flatMap(([urlName, uris, fromUrl]) => STORED.map(([storedName, stored, fromStored]) => ({
  name: `주소창 ${urlName} / 저장 ${storedName}`, uris, stored, target: fromUrl ?? fromStored ?? ADMIN, replaced: fromUrl ? null : fromStored,
})));

test('저장해 둔 주소를 주소창으로 옮길 때 다른 쿼리는 그대로 두고, "돌아가기"도 그 주소로 간다', async () => {
  const tab = await openTab({ search: `?made=up&redirect_uri=${encodeURIComponent(OUTSIDE)}&other=1`, stored: kept() });
  assert.deepEqual([...new URLSearchParams(tab.location.search)], [['made', 'up'], ['redirect_uri', APP], ['other', '1']]);
  await tab.click('돌아가기');
  assert.deepEqual(tab.went, [APP]);
});

test('소셜 로그인에서 돌아오면 주소창에 redirect_uri만 남기고, 그만두면 저장해 둔 주소를 옮겨 "돌아가기"도 그리로 간다', async () => {
  const both = await openTab({ search: `?oauth_pending=made-up-pending&status=link&made=up&redirect_uri=${encodeURIComponent(OTHER_APP)}` });
  assert.deepEqual([...new URLSearchParams(both.location.search)], [['redirect_uri', OTHER_APP]]);

  for (const screen of [...SCREENS, RETRY]) {
    const tab = await openScreen(screen);
    assert.equal(tab.location.search, '', screen.title);
    await tab.click(screen.leave);
    assert.deepEqual([...new URLSearchParams(tab.location.search)], [['redirect_uri', APP]], screen.title);
    await tab.click('돌아가기');
    assert.deepEqual(tab.went, [APP], screen.title);
  }
});

/* 짝 하나로 화면을 연다. extra: redirect_uri 앞에 붙일 다른 쿼리 */
function openPair({ uris, stored }, { extra = [], silent = false } = {}) {
  const params = new URLSearchParams([...extra, ...uris.map((uri) => ['redirect_uri', uri])]);
  return openTab({ search: params.size ? `?${params}` : '', stored: stored ? kept(stored) : new Map(), silent });
}

const SOCIAL_RETURN = [['oauth_pending', 'made-up-pending']];
const linkPending = { data: { status: 'link', provider: 'GOOGLE', email: 'ma***@example.com' } };

test('짝마다: 이미 로그인돼 있으면 정해진 곳으로 간다', async () => {
  for (const pair of PAIRS) {
    assert.deepEqual((await openPair(pair, { silent: true })).went, [pair.target], pair.name);
  }
});

test('짝마다: 로그인 화면에서 아이디로 로그인해도, 새로 고친 뒤에도 정해진 곳으로 간다', async () => {
  for (const pair of PAIRS) {
    const tab = await openPair(pair);
    assert.equal(tab.stored.size, 0, pair.name);
    const left = new URLSearchParams(tab.location.search).getAll('redirect_uri');
    assert.deepEqual(left, pair.replaced ? [pair.replaced] : pair.uris, pair.name);
    const reloaded = await tab.reload();
    await tab.login();
    assert.deepEqual(tab.went, [pair.target], pair.name);
    await reloaded.login();
    assert.deepEqual(reloaded.went, [pair.target], `${pair.name}: 새로 고침`);
  }
});

test('짝마다: 소셜에서 돌아와 새로 고친 뒤 로그인해도 정해진 곳으로 간다', async () => {
  for (const pair of PAIRS) {
    const tab = await openPair(pair, { extra: SOCIAL_RETURN });
    await tab.reply(PENDING, linkPending);
    const reloaded = await tab.reload();
    await reloaded.login();
    assert.deepEqual(reloaded.went, [pair.target], pair.name);
  }
});

test('짝마다: 소셜 확인을 그대로 끝내거나, 요청 중에 돌아간 뒤 늦게 성공해도 정해진 곳으로 간다', async () => {
  const link = SCREENS[1];
  for (const pair of PAIRS) {
    for (const leave of [false, true]) {
      const tab = await openPair(pair, { extra: SOCIAL_RETURN });
      await tab.reply(PENDING, linkPending);
      await link.go(tab);
      if (leave) await tab.click(link.leave);
      await tab.reply(link.path);
      assert.deepEqual(tab.went, [pair.target], `${pair.name}${leave ? ': 늦은 성공' : ''}`);
    }
  }
});
