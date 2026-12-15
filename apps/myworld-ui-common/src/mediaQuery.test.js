import { test } from 'node:test';
import assert from 'node:assert/strict';
import { matchesMediaQuery, subscribeMediaQuery } from './mediaQuery.js';

const NARROW = '(max-width: 480px)';

function fakeMatchMedia(initial) {
  let matches = initial;
  const handlers = new Set();
  const queries = [];
  const removed = [];
  const mql = {
    get matches() { return matches; },
    addEventListener: (type, handler) => { if (type === 'change') handlers.add(handler); },
    removeEventListener: (type, handler) => { removed.push(type); handlers.delete(handler); },
  };
  return {
    queries,
    removed,
    matchMedia: (query) => { queries.push(query); return mql; },
    set(value) { matches = value; handlers.forEach((handler) => handler({ matches: value })); },
    listenerCount: () => handlers.size,
  };
}

test('matchMedia가 없으면 false, 구독도 하지 않는다', () => {
  assert.equal(matchesMediaQuery(NARROW, undefined), false);
  assert.equal(matchesMediaQuery(NARROW, () => null), false);
  assert.doesNotThrow(() => subscribeMediaQuery(NARROW, () => {}, undefined)());
  assert.doesNotThrow(() => subscribeMediaQuery(NARROW, () => {}, () => ({}))());
});

test('처음 값은 지금 일치 여부를 그대로 읽는다', () => {
  const narrow = fakeMatchMedia(true);
  assert.equal(matchesMediaQuery(NARROW, narrow.matchMedia), true);
  assert.deepEqual(narrow.queries, [NARROW]);
  assert.equal(matchesMediaQuery(NARROW, fakeMatchMedia(false).matchMedia), false);
});

test('change 이벤트를 알리고, 해제하면 removeEventListener로 뗀다', () => {
  const media = fakeMatchMedia(false);
  const seen = [];
  const stop = subscribeMediaQuery(NARROW, (value) => seen.push(value), media.matchMedia);
  assert.deepEqual(media.queries, [NARROW]);
  assert.equal(media.listenerCount(), 1);
  media.set(true);
  media.set(false);
  assert.deepEqual(seen, [true, false]);
  stop();
  assert.deepEqual(media.removed, ['change']);
  assert.equal(media.listenerCount(), 0);
  media.set(true);
  assert.deepEqual(seen, [true, false]);
});
