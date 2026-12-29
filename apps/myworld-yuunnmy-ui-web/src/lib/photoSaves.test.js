import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createPhotoSaves } from './photoSaves.js';
import { createSerial } from './serial.js';

const wait = (ms) => new Promise((r) => { setTimeout(r, ms); });
const later = (ms, log, name) => wait(ms).then(() => { log?.push(name); });
const fails = (ms) => wait(ms).then(() => { throw new Error('지어낸 실패'); });

test('끝나지 않은 저장이 없으면 타이머 없이 바로 끝난다', async () => {
  const saves = createPhotoSaves();
  let done = null;
  saves.settled('r1').then((v) => { done = v; });
  await Promise.resolve();
  await Promise.resolve();
  assert.equal(done, 'saved');
});

test('여러 저장이 모두 끝난 뒤에 끝난다', async () => {
  const saves = createPhotoSaves();
  const log = [];
  saves.track('r1', later(40, log, '순서'));
  saves.track('r1', later(10, log, '종류'));
  assert.equal(await saves.settled('r1'), 'saved');
  assert.deepEqual(log, ['종류', '순서']);
});

test('줄에서 차례를 기다리는 저장도 기다린다', async () => {
  const saves = createPhotoSaves();
  const run = createSerial();
  const log = [];
  saves.track('r1', run('p1:kind', () => later(20, log, '첫째')));
  saves.track('r1', run('p1:kind', () => later(20, log, '둘째')));
  assert.equal(await saves.settled('r1'), 'saved');
  assert.deepEqual(log, ['첫째', '둘째']);
});

test('기다리는 사이에 더해진 저장도 기다린다', async () => {
  const saves = createPhotoSaves();
  const log = [];
  saves.track('r1', later(20, log, '순서'));
  setTimeout(() => saves.track('r1', later(40, log, '캡션')), 5);
  assert.equal(await saves.settled('r1'), 'saved');
  assert.deepEqual(log, ['순서', '캡션']);
});

test('다른 리뷰의 저장은 기다리지도 막지도 않는다', async () => {
  const saves = createPhotoSaves();
  const log = [];
  saves.track('r2', later(40, log, '다른 리뷰'));
  await saves.track('r3', fails(1)).catch(() => {});
  assert.equal(await saves.settled('r1'), 'saved');
  assert.deepEqual(log, []);
});

test('기다리던 저장이 하나라도 실패하면 남은 저장이 있어도 바로 failed', async () => {
  const saves = createPhotoSaves();
  const log = [];
  saves.press('r1');
  saves.track('r1', later(60, log, '느린 저장'));
  saves.track('r1', fails(5)).catch(() => {});
  assert.equal(await saves.settled('r1'), 'failed');
  assert.deepEqual(log, []);
});

test('누르기 전에 실패한 저장은 막지 않고, 누른 뒤 실패한 저장은 다시 누를 때까지 막는다', async () => {
  const saves = createPhotoSaves();
  await saves.track('r1', fails(1)).catch(() => {});
  saves.press('r1');
  assert.equal(await saves.settled('r1'), 'saved');
  await saves.track('r1', fails(1)).catch(() => {});
  assert.equal(saves.hasFailed('r1'), true);
  assert.equal(await saves.settled('r1'), 'failed');
  saves.press('r1');
  assert.equal(await saves.settled('r1'), 'saved');
});

test('오래 걸리면 slow이고 저장은 끊기지 않는다. 끝난 뒤에는 된다', async () => {
  const saves = createPhotoSaves({ waitMs: 20 });
  const log = [];
  const saving = saves.track('r1', later(60, log, '순서'));
  assert.equal(await saves.settled('r1'), 'slow');
  assert.deepEqual(log, []);
  await saving;
  assert.deepEqual(log, ['순서']);
  assert.equal(await saves.settled('r1'), 'saved');
});

test('기다린 시간은 단추를 누른 때부터 센다', async () => {
  const saves = createPhotoSaves({ waitMs: 1000 });
  saves.track('r1', wait(30));
  assert.equal(await saves.settled('r1', Date.now() - 1000), 'slow');
});

test('떠났다가 돌아온 화면은 앞 화면의 저장과 시작하던 초안을 안다', async () => {
  const saves = createPhotoSaves();
  assert.deepEqual(saves.leftover('r1'), { saving: null, starting: null });
  const log = [];
  saves.track('r1', later(20, log, '순서'));
  saves.start('r1', async () => ((await saves.settled('r1')) === 'saved' ? null : '안내'));
  const { saving, starting } = saves.leftover('r1');
  assert.equal(await starting, null);
  await saving;
  assert.deepEqual(log, ['순서']);
  await wait(1);
  assert.deepEqual(saves.leftover('r1'), { saving: null, starting: null });
});
