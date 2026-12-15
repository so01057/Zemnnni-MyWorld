import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { createScriptLoader, createSingleFlight, shareInviteViaKakao } from './kakaoSdk.js';

/* <script>를 붙이면 기록만 해 두는 가짜 document. 테스트가 onload/onerror를 직접 부른다 */
function fakeDom() {
  const scripts = [];
  const doc = {
    createElement: () => ({ remove() { this.removed = true; } }),
    head: { appendChild: (s) => scripts.push(s) },
  };
  return { doc, scripts, win: {} };
}

test('동시에 여러 번 불러도 스크립트는 한 번만 붙고, 다 불러온 뒤에는 다시 붙이지 않는다', async () => {
  const { doc, scripts, win } = fakeDom();
  const load = createScriptLoader({ src: 'https://sdk.test/kakao.js', globalName: 'Kakao', doc, win });
  const first = load();
  const second = load();
  assert.equal(scripts.length, 1);
  assert.equal(scripts[0].src, 'https://sdk.test/kakao.js');
  win.Kakao = { name: 'sdk' };
  scripts[0].onload();
  assert.equal(await first, win.Kakao);
  assert.equal(await second, win.Kakao);
  assert.equal(await load(), win.Kakao);
  assert.equal(scripts.length, 1);
});

test('불러오기 실패면 null이고, 다음 호출에서 새로 시도한다', async () => {
  const { doc, scripts, win } = fakeDom();
  const load = createScriptLoader({ src: 'x', globalName: 'Kakao', doc, win, timeoutMs: 5 });
  const first = load();
  scripts[0].onerror();
  assert.equal(await first, null);
  assert.equal(scripts[0].removed, true);
  load();
  assert.equal(scripts.length, 2);
});

test('응답이 없으면 시간 초과로 null', async () => {
  const { doc, win } = fakeDom();
  const load = createScriptLoader({ src: 'x', globalName: 'Kakao', doc, win, timeoutMs: 5 });
  assert.equal(await load(), null);
});

test('키가 없으면 SDK를 부르지 않고 false', async () => {
  let called = false;
  const ok = await shareInviteViaKakao('가족', 'ABC', { jsKey: '', loadSdk: async () => { called = true; return null; } });
  assert.equal(ok, false);
  assert.equal(called, false);
});

test('SDK를 못 불러오면 false', async () => {
  assert.equal(await shareInviteViaKakao('가족', 'ABC', { jsKey: 'k', loadSdk: async () => null }), false);
});

test('SDK가 있으면 한 번 초기화하고 초대 링크로 공유한다', async () => {
  const sent = [];
  let inits = 0;
  const Kakao = {
    initialized: false,
    isInitialized() { return this.initialized; },
    init() { inits += 1; this.initialized = true; },
    Share: { sendDefault: (o) => sent.push(o) },
  };
  const opts = { jsKey: 'k', loadSdk: async () => Kakao, origin: 'https://plan.test' };
  assert.equal(await shareInviteViaKakao('가족', 'A B', opts), true);
  assert.equal(await shareInviteViaKakao('가족', 'A B', opts), true);
  assert.equal(inits, 1);
  assert.equal(sent[0].link.webUrl, 'https://plan.test/?joinCode=A%20B');
});

test('공유 호출이 던지면 false', async () => {
  const Kakao = { isInitialized: () => true, Share: { sendDefault: () => { throw new Error('bad key'); } } };
  assert.equal(await shareInviteViaKakao('가족', 'ABC', { jsKey: 'k', loadSdk: async () => Kakao, origin: 'o' }), false);
});

test('index.html은 카카오 SDK를 동기로 불러오지 않는다', () => {
  const html = readFileSync(new URL('../index.html', import.meta.url), 'utf8');
  assert.doesNotMatch(html, /developers\.kakao\.com/);
});

test('불러오는 중 두 번 눌러도 공유 한 번', async () => {
  const { doc, scripts, win } = fakeDom();
  const loadSdk = createScriptLoader({ src: 'x', globalName: 'Kakao', doc, win });
  const sent = [];
  const share = createSingleFlight(() => shareInviteViaKakao('가족', 'ABC', { jsKey: 'k', loadSdk, origin: 'o' }));
  const first = share();
  const second = share();
  await Promise.resolve();
  assert.equal(scripts.length, 1);
  win.Kakao = { isInitialized: () => true, Share: { sendDefault: (o) => sent.push(o) } };
  scripts[0].onload();
  assert.equal(await first, true);
  assert.equal(await second, true);
  assert.equal(sent.length, 1);
  assert.equal(await share(), true);
  assert.equal(sent.length, 2);
});
