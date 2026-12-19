import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  dismiss, dropWaiting, enqueue, markDone, markFailed, markUploading, nextWaiting, remainingSlots, retry, retryAll, summary,
} from './uploadQueue.js';
import { createUploadStore } from './uploadStore.js';

const file = (name, size = 10, type = 'image/jpeg') => ({ name, size, type });
let n = 0;
const keyOf = () => `k${++n}`;

test('고른 사진은 기다림으로 더하고, 보내기 전 검사에 걸리면 바로 실패(다시 시도 없음)', () => {
  const q = enqueue([], [file('a.jpg'), file('b.gif', 10, 'image/gif'), file('c.jpg', 21 * 1024 * 1024), file('d.heic', 10, '')], { keyOf });
  assert.deepEqual(q.map((i) => [i.name, i.status, i.code]), [
    ['a.jpg', 'waiting', null], ['b.gif', 'failed', 'REVIEW013'], ['c.jpg', 'failed', 'REVIEW014'], ['d.heic', 'waiting', null],
  ]);
  assert.equal(retry(q, q[1].key)[1].status, 'failed');
});

test('리뷰당 40장: 남은 자리를 넘는 사진은 개수 초과로 실패', () => {
  const q = enqueue([], [file('a'), file('b'), file('c')], { photoCount: 38, keyOf });
  assert.deepEqual(q.map((i) => i.status), ['waiting', 'waiting', 'failed']);
  assert.equal(q[2].code, 'REVIEW015');
  assert.equal(remainingSlots(38, q), 0);
  assert.equal(remainingSlots(10, []), 30);
});

test('한 번에 한 장: 올리는 중이 있으면 다음 장을 내주지 않는다', () => {
  let q = enqueue([], [file('a'), file('b')], { keyOf });
  const first = nextWaiting(q);
  q = markUploading(q, first.key);
  assert.equal(nextWaiting(q), null);
  q = markDone(q, first.key);
  assert.equal(q.length, 1);
  assert.equal(nextWaiting(q).name, 'b');
});

test('실패와 다시 시도, 멈춤 코드면 기다리던 장도 같은 이유로 실패', () => {
  let q = enqueue([], [file('a'), file('b'), file('c')], { keyOf });
  q = markUploading(q, q[0].key);
  q = markFailed(q, q[0].key, { code: 'REVIEW013', message: '형식' });
  assert.deepEqual(q.map((i) => i.status), ['failed', 'waiting', 'waiting']);
  q = retry(q, q[0].key);
  assert.equal(q[0].status, 'waiting');
  q = markUploading(q, q[0].key);
  q = markFailed(q, q[0].key, { code: 'REVIEW017' });
  assert.deepEqual(q.map((i) => [i.status, i.code]), [['failed', 'REVIEW017'], ['failed', 'REVIEW017'], ['failed', 'REVIEW017']]);
  assert.deepEqual(retryAll(q).map((i) => i.status), ['waiting', 'waiting', 'waiting']);
});

test('빼기와 떠나기: 올리는 중인 장은 남긴다', () => {
  let q = enqueue([], [file('a'), file('b'), file('c')], { keyOf });
  q = markUploading(q, q[0].key);
  assert.equal(dismiss(q, q[0].key).length, 3);
  assert.equal(dismiss(q, q[1].key).length, 2);
  assert.deepEqual(dropWaiting(q).map((i) => i.name), ['a']);
  assert.deepEqual(summary(q), { total: 3, waiting: 2, uploading: 1, failed: 0, active: true });
  assert.equal(summary([]).active, false);
});

const tick = () => new Promise((r) => setTimeout(r, 0));

test('줄: 한 장씩 차례로 보내고, 실패한 장은 다시 시도로 다시 보낸다', async () => {
  const released = [];
  const store = createUploadStore({ preview: (f) => `blob:${f.name}`, release: (u) => released.push(u) });
  const sent = [];
  let failOnce = true;
  const seen = [];
  store.add('new', [file('a.jpg'), file('b.jpg'), file('c.jpg')], 0);
  assert.equal(store.summary('new').waiting, 3);
  const key = store.get('new').queue[0].key;
  assert.equal(store.previewOf(key), 'blob:a.jpg');
  /* 새 리뷰 화면의 줄을 만든 리뷰로 옮긴 뒤 보낸다 */
  store.move('new', 'R1');
  assert.equal(store.get('new').queue.length, 0);
  store.start('R1', {
    upload: async (f) => {
      sent.push(f.name);
      assert.equal(store.summary('R1').uploading, 1);
      await tick();
      if (f.name === 'b.jpg' && failOnce) { failOnce = false; throw Object.assign(new Error('x'), { code: 'COMMON500' }); }
      return sent.map((name) => ({ photoId: name }));
    },
    onUploaded: (photos) => seen.push(photos.length),
    describe: () => '서버 오류',
  });
  for (let i = 0; i < 10; i++) await tick();
  assert.deepEqual(sent, ['a.jpg', 'b.jpg', 'c.jpg']);
  const left = store.get('R1');
  assert.equal(left.queue.length, 1);
  assert.equal(left.queue[0].status, 'failed');
  assert.equal(left.queue[0].message, '서버 오류');
  assert.equal(left.uploaded, 2);
  assert.equal(left.total, 3);
  assert.ok(released.includes('blob:a.jpg'));
  store.retry('R1', left.queue[0].key);
  for (let i = 0; i < 10; i++) await tick();
  assert.equal(store.get('R1').queue.length, 0);
  assert.equal(seen.length, 3);
});

test('줄: 보내기 방법이 없으면(리뷰를 만들기 전) 기다리기만 하고, stop 뒤에는 다음 장을 보내지 않는다', async () => {
  const store = createUploadStore();
  store.add('new', [file('a'), file('b')], 0);
  await tick();
  assert.equal(store.summary('new').waiting, 2);
  let calls = 0;
  store.start('new', { upload: async () => { calls += 1; store.stop('new'); await tick(); return []; } });
  for (let i = 0; i < 5; i++) await tick();
  assert.equal(calls, 1);
  assert.equal(store.summary('new').waiting, 1);
  store.dropWaiting('new');
  assert.equal(store.get('new').queue.length, 0);
});

test('줄: 올린 뒤 초안 만들기 표시는 줄이 비어도 남는다', () => {
  const store = createUploadStore();
  store.setAutoDraft('R2', true);
  assert.equal(store.get('R2').autoDraft, true);
  store.setAutoDraft('R2', false);
  assert.equal(store.get('R2').autoDraft, false);
});
