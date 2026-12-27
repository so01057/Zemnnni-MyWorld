import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { NAME_KEY, commentNameKey, loadCommentName, saveCommentName } from './commentName.js';

/* Chrome에서 쿠키를 전부 막으면 window.localStorage 게터가 이 예외를 던진다 */
function blockedWindow() {
  const win = {};
  Object.defineProperty(win, 'localStorage', {
    get() {
      const error = new Error("Failed to read the 'localStorage' property from 'Window': Access is denied for this document.");
      error.name = 'SecurityError';
      throw error;
    },
  });
  return win;
}

const throwingWindow = { localStorage: { getItem() { throw new Error('denied'); }, setItem() { throw new Error('quota'); } } };

test('저장소를 막은 브라우저에서는 기억한 이름이 없는 것으로 본다', () => {
  assert.equal(loadCommentName(NAME_KEY, blockedWindow()), '');
  assert.equal(loadCommentName(NAME_KEY, throwingWindow), '');
  assert.equal(loadCommentName(NAME_KEY, undefined), '');
  assert.equal(loadCommentName(NAME_KEY, { localStorage: null }), '');
});

test('저장소를 막은 브라우저에서 이름 저장은 예외 없이 건너뛴다', () => {
  assert.doesNotThrow(() => saveCommentName('지어낸이름', NAME_KEY, blockedWindow()));
  assert.doesNotThrow(() => saveCommentName('지어낸이름', NAME_KEY, throwingWindow));
  assert.doesNotThrow(() => saveCommentName('지어낸이름', NAME_KEY, undefined));
});

test('저장소를 쓸 수 있으면 전과 같이 이름을 기억한다', () => {
  const data = new Map();
  const win = { localStorage: { getItem: (k) => data.get(k) ?? null, setItem: (k, v) => data.set(k, v) } };
  assert.equal(loadCommentName(NAME_KEY, win), '');
  saveCommentName('지어낸이름', NAME_KEY, win);
  assert.equal(data.get(NAME_KEY), '지어낸이름');
  assert.equal(loadCommentName(NAME_KEY, win), '지어낸이름');
});

test('로그인한 사람의 이름은 사용자별 키에 두고, 로그인하지 않은 쪽 키에는 쓰지 않는다', () => {
  const data = new Map([[NAME_KEY, '지나가던이']]);
  const win = { localStorage: { getItem: (k) => data.get(k) ?? null, setItem: (k, v) => data.set(k, v) } };
  const session = { checking: false, loginUnverified: false, isLoggedIn: true };
  const a = commentNameKey(session, `${NAME_KEY}:user-a`);
  const b = commentNameKey(session, `${NAME_KEY}:user-b`);
  const anonymous = commentNameKey({ ...session, isLoggedIn: false }, null);
  assert.equal(anonymous, NAME_KEY);
  assert.equal(loadCommentName(a, win), '', '옛 값은 로그인하지 않은 쪽의 것이다');
  saveCommentName('가', a, win);
  saveCommentName('나', b, win);
  assert.equal(loadCommentName(a, win), '가');
  assert.equal(loadCommentName(b, win), '나');
  assert.equal(loadCommentName(anonymous, win), '지나가던이');
});

test('누구인지 모르면 이름을 읽지도 저장하지도 않는다', () => {
  const touched = [];
  const win = { localStorage: { getItem: (k) => touched.push(k), setItem: (k) => touched.push(k) } };
  const unknown = [
    commentNameKey({ checking: true, loginUnverified: false, isLoggedIn: false }, null),
    commentNameKey({ checking: false, loginUnverified: true, isLoggedIn: false }, null),
    commentNameKey({ checking: false, loginUnverified: false, isLoggedIn: true }, null),
  ];
  for (const key of unknown) {
    assert.equal(key, null);
    saveCommentName('지어낸이름', key, win);
    assert.equal(loadCommentName(key, win), '');
  }
  assert.deepEqual(touched, []);
});

test('댓글 화면은 localStorage를 직접 부르지 않는다', () => {
  const source = readFileSync(new URL('../components/Comments.jsx', import.meta.url), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
  assert.doesNotMatch(source, /\b(localStorage|sessionStorage)\b/);
});
