import { test } from 'node:test';
import assert from 'node:assert/strict';
import { KIND_STORAGE_KEY, rememberKind, resolveKind } from './albumKind.js';

const storageOf = (value) => ({ getItem: () => value });

test('주소가 먼저, 없으면 기억한 값, 그것도 없거나 모르는 값이면 사진이다', () => {
  assert.equal(resolveKind('?album=gifticon', storageOf('photo')), 'gifticon');
  assert.equal(resolveKind('?view=week', storageOf('gifticon')), 'gifticon');
  assert.equal(resolveKind('?album=other', storageOf('other')), 'photo');
  assert.equal(resolveKind('', { getItem() { throw new Error('막힘'); } }), 'photo');
});

test('고르면 기록을 쌓지 않고 주소의 다른 값과 기록 상태를 남긴 채 바꾼다', () => {
  const calls = [];
  const saved = {};
  rememberKind({
    history: { state: { a: 1 }, replaceState: (...args) => calls.push(args) }, location: { pathname: '/', search: '?view=week' },
    storage: { setItem: (key, value) => { saved[key] = value; } },
  }, 'gifticon');
  assert.deepEqual(calls, [[{ a: 1 }, '', '/?view=week&album=gifticon']]);
  assert.equal(saved[KIND_STORAGE_KEY], 'gifticon');
});
