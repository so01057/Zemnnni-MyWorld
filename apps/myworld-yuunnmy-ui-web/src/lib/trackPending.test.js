import { test } from 'node:test';
import assert from 'node:assert/strict';
import { trackPending } from './trackPending.js';

test('요청이 끝날 때까지 pending이고, 실패하면 다시 누를 수 있게 끈다', async () => {
  const seen = [];
  let finish;
  const running = trackPending(() => new Promise((resolve) => { finish = resolve; }), (v) => seen.push(v));
  assert.deepEqual(seen, [true]);
  finish(false);
  assert.equal(await running, false);
  assert.deepEqual(seen, [true, false]);
});
