import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { LOGIN_RETURN_KEY, LOGIN_STALLED_BODY, LOGIN_STALLED_TITLE, loginPageUrl, markLoginRedirect, takeLoginReturn } from './session.js';

function fakeStorage() {
  const items = new Map();
  return {
    items,
    getItem: (key) => (items.has(key) ? items.get(key) : null),
    setItem: (key, value) => { items.set(key, String(value)); },
    removeItem: (key) => { items.delete(key); },
  };
}

const blockedStorage = {
  getItem() { throw new Error('SecurityError'); },
  setItem() { throw new Error('SecurityError'); },
  removeItem() { throw new Error('SecurityError'); },
};

test('로그인 화면으로 보낸 적이 없으면 돌아온 것이 아니다', () => {
  assert.equal(takeLoginReturn(fakeStorage()), false);
});

test('표시는 한 번 읽으면 지워진다', () => {
  const storage = fakeStorage();
  markLoginRedirect(storage);
  assert.equal(takeLoginReturn(storage), true);
  assert.equal(storage.items.size, 0);
  assert.equal(takeLoginReturn(storage), false);
});

test('표시에는 토큰이나 사용자 정보가 없다', () => {
  const storage = fakeStorage();
  markLoginRedirect(storage);
  assert.deepEqual([...storage.items.entries()], [[LOGIN_RETURN_KEY, '1']]);
});

test('저장소가 막혀 있으면(쿠키를 막은 브라우저) 표시를 남기다 죽지 않고, 돌아온 것으로 본다', () => {
  assert.doesNotThrow(() => markLoginRedirect(blockedStorage));
  assert.doesNotThrow(() => markLoginRedirect(null));
  assert.equal(takeLoginReturn(blockedStorage), true);
  assert.equal(takeLoginReturn(null), true);
});

test('로그인 화면 주소에는 돌아올 주소만 붙는다', () => {
  assert.equal(
    loginPageUrl('https://auth.example.test', 'https://plan.example.test/?eventId=made-up'),
    'https://auth.example.test?redirect_uri=https%3A%2F%2Fplan.example.test%2F%3FeventId%3Dmade-up',
  );
});

test('redirectToLogin은 떠나기 전에 표시를 남긴다', () => {
  const source = readFileSync(new URL('./session.js', import.meta.url), 'utf8');
  const body = /export function redirectToLogin\([^)]*\) \{([\s\S]*?)\n\}/.exec(source)[1];
  assert.ok(body.indexOf('markLoginRedirect()') >= 0);
  assert.ok(body.indexOf('markLoginRedirect()') < body.indexOf('window.location.replace'));
});

test('실패 안내 화면은 로그인 화면으로 스스로 보내지 않고, 색은 --mw-color 토큰만 쓴다', () => {
  const jsx = readFileSync(new URL('../LoginRequired.jsx', import.meta.url), 'utf8');
  assert.match(jsx, /const redirecting = !checking && !stalled && !unverified;/);
  assert.match(jsx, /if \(redirecting\) onLogin\(\);/);
  assert.match(jsx, /<button type="button"/);
  const css = readFileSync(new URL('../loginRequired.css', import.meta.url), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
  assert.doesNotMatch(css, /#[0-9a-fA-F]{3,6}\b/);
  assert.doesNotMatch(css, /var\(--color-/);
});

test('"다시 로그인" 안내가 보이면 떠 있던 toast를 치우고, 안내 글은 session.js 한 곳의 것을 쓴다', () => {
  const jsx = readFileSync(new URL('../LoginRequired.jsx', import.meta.url), 'utf8');
  assert.match(jsx, /const stalledShown = stalled && !checking;\s*useEffect\(\(\) => \{ if \(stalledShown\) dismissToast\(\); \}, \[stalledShown\]\);/);
  assert.match(jsx, /\{LOGIN_STALLED_TITLE\}[\s\S]*\{LOGIN_STALLED_BODY\}/);
  assert.equal(LOGIN_STALLED_TITLE, '로그인 상태를 이어 가지 못했어요');
  assert.equal(LOGIN_STALLED_BODY, '다시 로그인해 주세요. 계속 이 화면이 나오면 브라우저가 쿠키를 막고 있는지 확인해 주세요.');
});
