/* 떠나기 확인과 칸 주소(#)로 옮기기(T-40dr). 뒤로 가기는 브라우저 장면(scripts/e2e-screens.mjs)이 본다 */
import { test, beforeEach } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';

async function loadRouter() {
  const out = await build({
    entryPoints: [join(dirname(fileURLToPath(import.meta.url)), 'router.jsx')],
    bundle: true, write: false, format: 'esm', platform: 'browser', jsx: 'automatic', logLevel: 'silent',
    define: { 'process.env.NODE_ENV': '"production"' },
  });
  const dir = mkdtempSync(join(tmpdir(), 'yuunnmy-router-'));
  try {
    const file = join(dir, 'router.mjs');
    writeFileSync(file, out.outputFiles[0].text);
    return await import(pathToFileURL(file).href);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}
const { navigate, setLeaveGuard } = await loadRouter();

let seen;
beforeEach(() => {
  seen = { pushed: 0, told: 0, toTop: 0 };
  const location = {};
  const go = (url) => {
    const { pathname, search, hash } = new URL(url, 'http://localhost');
    Object.assign(location, { pathname, search, hash });
  };
  go('/reviews/r1');
  globalThis.window = {
    location,
    history: { pushState: (state, title, url) => { seen.pushed += 1; go(url); }, replaceState: (state, title, url) => go(url) },
    dispatchEvent: () => { seen.told += 1; },
    scrollTo: () => { seen.toTop += 1; },
  };
});

test('같은 화면의 칸으로 옮길 때는 묻지 않고 맨 위로 올리지 않는다. 기록에는 남는다', () => {
  const release = setLeaveGuard(() => false);
  assert.equal(navigate('/reviews/r1#menus'), true);
  assert.equal(window.location.hash, '#menus');
  assert.deepEqual(seen, { pushed: 1, told: 1, toTop: 0 });
  release();
});

test('이미 그 칸의 주소여도 화면에 다시 알린다. 기록은 늘지 않는다', () => {
  navigate('/reviews/r1#menus');
  assert.equal(navigate('/reviews/r1#menus'), true);
  assert.deepEqual(seen, { pushed: 1, told: 2, toTop: 0 });
});

test('다른 화면으로 갈 때는 나중에 건 확인부터 갈 경로를 주고 묻고, 하나라도 멈추면 옮기지 않는다', () => {
  const asked = [];
  const guard = (name, answer) => setLeaveGuard((to) => { asked.push([name, to]); return answer; });
  const outer = guard('화면', true);
  const inner = guard('안쪽 칸', false);
  assert.equal(navigate('/reviews/r1/drafts/2#x'), false);
  assert.deepEqual(asked, [['안쪽 칸', '/reviews/r1/drafts/2']]);
  assert.equal(window.location.pathname, '/reviews/r1');
  inner();
  assert.equal(navigate('/reviews/r1/drafts/2'), true);
  assert.deepEqual(asked.at(-1), ['화면', '/reviews/r1/drafts/2']);
  assert.equal(seen.toTop, 1);
  outer();
});

test('force면 묻지 않는다', () => {
  const release = setLeaveGuard(() => false);
  assert.equal(navigate('/', { force: true }), true);
  assert.equal(window.location.pathname, '/');
  release();
});
