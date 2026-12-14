import { test } from 'node:test';
import assert from 'node:assert/strict';
import { REDUCED_MOTION_QUERY, prefersReducedMotion, progressMotion, watchReducedMotion } from './reducedMotion.js';

function fakeMatchMedia(reduced) {
  const handlers = new Set();
  const queries = [];
  const mql = {
    get matches() { return reduced; },
    addEventListener: (type, handler) => handlers.add(handler),
    removeEventListener: (type, handler) => handlers.delete(handler),
  };
  return {
    queries,
    matchMedia: (query) => { queries.push(query); return mql; },
    set(value) { reduced = value; handlers.forEach((handler) => handler({ matches: value })); },
    listenerCount: () => handlers.size,
  };
}

test('움직임 줄이기면 정적 막대, 아니면 움직이는 막대', () => {
  const on = fakeMatchMedia(true);
  assert.equal(prefersReducedMotion(on.matchMedia), true);
  assert.equal(progressMotion(prefersReducedMotion(on.matchMedia)), 'static');
  assert.deepEqual(on.queries[0], REDUCED_MOTION_QUERY);
  assert.equal(progressMotion(prefersReducedMotion(fakeMatchMedia(false).matchMedia)), 'animated');
});

test('matchMedia가 없으면 움직이는 막대', () => {
  assert.equal(prefersReducedMotion(undefined), false);
  assert.equal(prefersReducedMotion(() => null), false);
});

test('설정이 바뀌면 알리고, 해제하면 구독을 뗀다', () => {
  const media = fakeMatchMedia(false);
  const seen = [];
  const stop = watchReducedMotion((value) => seen.push(value), media.matchMedia);
  media.set(true);
  media.set(false);
  assert.deepEqual(seen, [true, false]);
  stop();
  assert.equal(media.listenerCount(), 0);
  assert.doesNotThrow(() => watchReducedMotion(() => {}, undefined)());
});
