import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createSerial } from './serial.js';

const wait = (ms) => new Promise((r) => setTimeout(r, ms));

test('같은 키의 일은 앞 일이 끝난 뒤에 시작한다', async () => {
  const run = createSerial();
  const log = [];
  const first = run('a', async () => { log.push('1 시작'); await wait(30); log.push('1 끝'); return 1; });
  const second = run('a', async () => { log.push('2 시작'); await wait(1); log.push('2 끝'); return 2; });
  assert.deepEqual(await Promise.all([first, second]), [1, 2]);
  assert.deepEqual(log, ['1 시작', '1 끝', '2 시작', '2 끝']);
});

test('다른 키는 서로 기다리지 않는다', async () => {
  const run = createSerial();
  const log = [];
  const slow = run('a', async () => { await wait(30); log.push('a'); });
  const fast = run('b', async () => { log.push('b'); });
  await Promise.all([slow, fast]);
  assert.deepEqual(log, ['b', 'a']);
});

test('앞 일이 실패해도 다음 일은 한다', async () => {
  const run = createSerial();
  const failed = run('a', async () => { throw new Error('지어낸 실패'); });
  const next = run('a', async () => 'ok');
  await assert.rejects(failed, /지어낸 실패/);
  assert.equal(await next, 'ok');
});
