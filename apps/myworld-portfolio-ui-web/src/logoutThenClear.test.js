import { test } from 'node:test';
import assert from 'node:assert/strict';
import { logoutThenClear } from './logoutThenClear.js';

async function run(ok) {
  let list = ['a'];
  const result = await logoutThenClear(async () => ok, () => { list = []; });
  return { result, list };
}

test('로그아웃이 실패하면 목록을 남긴다', async () => {
  assert.deepEqual(await run(false), { result: false, list: ['a'] });
});

test('로그아웃이 되면 목록을 비운다', async () => {
  assert.deepEqual(await run(true), { result: true, list: [] });
});
