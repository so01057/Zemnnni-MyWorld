import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { NAME_KEY, loadCommentName, saveCommentName } from './commentName.js';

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
  assert.equal(loadCommentName(blockedWindow()), '');
  assert.equal(loadCommentName(throwingWindow), '');
  assert.equal(loadCommentName(undefined), '');
  assert.equal(loadCommentName({ localStorage: null }), '');
});

test('저장소를 막은 브라우저에서 이름 저장은 예외 없이 건너뛴다', () => {
  assert.doesNotThrow(() => saveCommentName('지어낸이름', blockedWindow()));
  assert.doesNotThrow(() => saveCommentName('지어낸이름', throwingWindow));
  assert.doesNotThrow(() => saveCommentName('지어낸이름', undefined));
});

test('저장소를 쓸 수 있으면 전과 같이 이름을 기억한다', () => {
  const data = new Map();
  const win = { localStorage: { getItem: (k) => data.get(k) ?? null, setItem: (k, v) => data.set(k, v) } };
  assert.equal(loadCommentName(win), '');
  saveCommentName('지어낸이름', win);
  assert.equal(data.get(NAME_KEY), '지어낸이름');
  assert.equal(loadCommentName(win), '지어낸이름');
});

test('댓글 화면은 localStorage를 직접 부르지 않는다', () => {
  const source = readFileSync(new URL('../components/Comments.jsx', import.meta.url), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
  assert.doesNotMatch(source, /\b(localStorage|sessionStorage)\b/);
});
