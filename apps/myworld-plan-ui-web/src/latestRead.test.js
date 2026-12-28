import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createLatestRead } from './latestRead.js';

function start() {
  const shown = [];
  const read = createLatestRead();
  const ask = () => {
    let settle;
    const done = read(() => new Promise((resolve, reject) => { settle = { resolve, reject }; }), (value) => shown.push(value)).catch(() => {});
    return { answer: async (value) => { settle.resolve(value); await done; }, fail: async () => { settle.reject(new Error('지어낸 실패')); await done; } };
  };
  return { shown, ask };
}

test('늦게 온 앞 읽기의 답은 나중 읽기의 답을 덮지 않는다', async () => {
  const { shown, ask } = start();
  const [first, second] = [ask(), ask()];
  await second.answer('새것');
  await first.answer('옛것');
  assert.deepEqual(shown, ['새것']);
});

test('차례로 오면 둘 다 쓰고, 나중 읽기가 실패하면 앞 읽기의 답을 쓴다', async () => {
  const { shown, ask } = start();
  const [first, second, third] = [ask(), ask(), ask()];
  await first.answer(1);
  await third.fail();
  await second.answer(2);
  assert.deepEqual(shown, [1, 2]);
});
