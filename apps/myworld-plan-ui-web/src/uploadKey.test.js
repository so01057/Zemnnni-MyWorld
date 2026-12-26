import { test } from 'node:test';
import assert from 'node:assert/strict';
import { newUploadKey } from './uploadKey.js';

/* 서버(myworld-plan dayphoto/uploadkey.go)가 받는 꼴 */
const ACCEPTED = /^[A-Za-z0-9-]{1,64}$/;

test('부를 때마다 서버가 받는 꼴의 다른 값을 만든다', () => {
  const keys = Array.from({ length: 50 }, () => newUploadKey());
  assert.equal(new Set(keys).size, 50);
  for (const key of keys) assert.match(key, ACCEPTED);
});

test('randomUUID가 없는 브라우저에서는 getRandomValues로 만든다', () => {
  const old = { getRandomValues: (bytes) => globalThis.crypto.getRandomValues(bytes) };
  const [a, b] = [newUploadKey(old), newUploadKey(old)];
  assert.match(a, ACCEPTED);
  assert.equal(a.length, 32);
  assert.notEqual(a, b);
});
