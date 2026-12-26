import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readLatest } from './readLatest.js';

test('읽는 사이 목록이 바뀌지 않았으면 한 번만 읽는다', async () => {
  let reads = 0;
  assert.deepEqual(await readLatest(async () => ++reads, () => 0), { value: 1 });
});

test('겹친 두 읽기: 먼저 끝난 것이 목록을 바꾸면 늦은 쪽은 버리지 않고 다시 읽어 나중 것을 준다', async () => {
  let version = 0;
  const server = { row: 'old' };
  let release;
  const slow = [new Promise((resolve) => { release = resolve; })];
  const reading = readLatest(async () => { const seen = server.row; await slow.pop(); return seen; }, () => version);
  server.row = 'new';
  version += 1; /* 다른 읽기가 먼저 끝나 목록을 바꿨다 */
  release();
  assert.deepEqual(await reading, { value: 'new' });
});

test('읽을 때마다 바뀌면 그만두고, 읽기 실패는 그대로 던진다', async () => {
  let version = 0;
  assert.equal(await readLatest(async () => { version += 1; }, () => version), null);
  assert.equal(version, 3);
  await assert.rejects(readLatest(async () => { throw new Error('fake'); }, () => 0), /fake/);
});
