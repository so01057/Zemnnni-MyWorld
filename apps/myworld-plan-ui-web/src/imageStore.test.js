import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createImageStore } from './imageStore.js';

const settle = () => new Promise((resolve) => { setImmediate(resolve); });
function setup(answer = async (url) => url) {
  const fetched = [];
  const revoked = [];
  const store = createImageStore({
    fetchBlob: (url) => { fetched.push(url); return answer(url); },
    createUrl: (blob) => `blob:${blob}`, revokeUrl: (url) => revoked.push(url),
  });
  return { store, fetched, revoked };
}

test('같은 key는 한 번만 받고, 다 받으면 알린다', async () => {
  const { store, fetched } = setup();
  let told = 0;
  store.subscribe(() => { told += 1; });
  store.load('a:1', '/a');
  store.load('a:1', '/a');
  assert.equal(store.get('a:1').status, 'loading');
  await settle();
  store.load('a:1', '/a');
  assert.deepEqual([store.get('a:1'), fetched, told], [{ status: 'ready', src: 'blob:/a' }, ['/a'], 2]);
});

test('받지 못한 것만 다시 받는다', async () => {
  let fail = true;
  const { store, fetched } = setup(async (url) => { if (fail && url === '/b') throw new Error('image 401'); return url; });
  store.load('a', '/a');
  store.load('b', '/b');
  await settle();
  assert.equal(store.get('b').status, 'failed');
  fail = false;
  store.retryFailed();
  await settle();
  assert.deepEqual([store.get('b').src, fetched], ['blob:/b', ['/a', '/b', '/b']]);
});

test('놓으면 주소를 거두고, 받는 사이 놓은 그림은 주소를 만들지 않는다', async () => {
  const { store, revoked } = setup();
  store.load('a', '/a');
  store.load('b', '/b');
  await settle();
  store.release('a');
  store.load('c', '/c');
  store.clear();
  await settle();
  assert.deepEqual(revoked, ['blob:/a', 'blob:/b']);
  assert.equal(store.get('c').src, null);
});
