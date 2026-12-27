import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { browserStorage } from './browserStorage.js';
import { loadSeen, saveSeen } from './draftStatus.js';
import { loadFeedbackDraft, saveFeedbackDraft } from './revise.js';

const NAMES = ['localStorage', 'sessionStorage'];

/* Chrome에서 쿠키를 전부 막으면 두 저장소의 게터가 SecurityError를 던진다 */
function blockGlobals(t) {
  const before = NAMES.map((name) => [name, Object.getOwnPropertyDescriptor(globalThis, name)]);
  for (const name of NAMES) {
    Object.defineProperty(globalThis, name, {
      configurable: true,
      get() {
        const error = new Error(`Failed to read the '${name}' property from 'Window': Access is denied for this document.`);
        error.name = 'SecurityError';
        throw error;
      },
    });
  }
  t.after(() => {
    for (const [name, descriptor] of before) {
      if (descriptor) Object.defineProperty(globalThis, name, descriptor);
      else delete globalThis[name];
    }
  });
}

test('저장소 게터가 예외를 던지거나 없으면 null이다', (t) => {
  assert.equal(browserStorage('localStorage', {}), null);
  assert.equal(browserStorage('localStorage', undefined), null);
  const storage = { getItem: () => null };
  assert.equal(browserStorage('sessionStorage', { sessionStorage: storage }), storage);
  blockGlobals(t);
  assert.equal(browserStorage('localStorage'), null);
  assert.equal(browserStorage('sessionStorage'), null);
});

test('저장소를 막은 브라우저에서 본 초안 기록은 예외 없이 이번 화면에서만 기억한다', (t) => {
  blockGlobals(t);
  assert.doesNotThrow(() => saveSeen({ init: true, seen: { r1: 2 } }, 'yuunnmy.seenDrafts:user-a'));
  assert.deepEqual(loadSeen('yuunnmy.seenDrafts:user-a'), { init: true, seen: { r1: 2 } });
  assert.deepEqual(loadSeen('yuunnmy.seenDrafts:user-b'), { init: false, seen: {} });
});

test('저장소를 막은 브라우저에서 쓰던 의견 글은 예외 없이 빈 글이다', (t) => {
  blockGlobals(t);
  const key = 'yuunnmy:feedback:r1:user-a';
  assert.equal(loadFeedbackDraft('r1', key), '');
  assert.doesNotThrow(() => saveFeedbackDraft(key, '둘째 문단을 줄여 줘'));
  assert.doesNotThrow(() => saveFeedbackDraft(key, ''));
});

test('화면 코드는 저장소를 globalThis·window에서 직접 꺼내지 않는다', () => {
  for (const file of ['draftStatus.js', 'revise.js']) {
    const source = readFileSync(new URL(`./${file}`, import.meta.url), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
    assert.doesNotMatch(source, /(globalThis|window)\.(localStorage|sessionStorage)/, file);
  }
});
