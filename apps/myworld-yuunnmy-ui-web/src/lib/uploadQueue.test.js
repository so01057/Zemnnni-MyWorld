import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  dismiss, dropWaiting, enqueue, markDone, markFailed, markUploading, nextWaiting, placeUploaded, remainingSlots, retry, retryAll, summary,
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

test('리뷰당 200장(서비스 상한, T-40bm): 남은 자리를 넘는 사진은 개수 초과로 실패', () => {
  const q = enqueue([], [file('a'), file('b'), file('c')], { photoCount: 198, keyOf });
  assert.deepEqual(q.map((i) => i.status), ['waiting', 'waiting', 'failed']);
  assert.equal(q[2].code, 'REVIEW015');
  assert.equal(remainingSlots(198, q), 0);
  assert.equal(remainingSlots(10, []), 190);
  /* 40장을 넘어도 더 올릴 수 있다 */
  assert.equal(remainingSlots(40, []), 160);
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

test('맨 뒤에 붙은 사진을 고른 순서로 자기보다 뒤인 사진 가운데 가장 앞선 것 바로 앞으로', () => {
  const order = { a: 1, b: 2, d: 4, e: 5, c: 3 };
  const of = (id) => order[id];
  const photos = (...ids) => ids.map((photoId) => ({ photoId }));
  assert.deepEqual(placeUploaded(photos('a', 'b', 'd', 'e', 'c'), of), ['a', 'b', 'c', 'd', 'e']);
  assert.deepEqual(placeUploaded(photos('e', 'a', 'd', 'c'), of), ['e', 'a', 'c', 'd']);
  assert.equal(placeUploaded(photos('a', 'b', 'c'), of), null);
  assert.equal(placeUploaded(photos('x', 'c'), of), null);
  assert.equal(placeUploaded(photos('a', 'x'), of), null);
  assert.equal(placeUploaded(null, of), null);
});

test('줄: 다시 시도한 사진은 다른 사진이 올라가는 중이어도 고른 순서의 원래 자리로 간다', async () => {
  const store = createUploadStore();
  let server = [];
  let n2 = 0;
  const fails = new Set(['c.jpg', 'd.jpg']);
  let gate = null;
  let busy = false;
  const log = [];
  store.add('R3', ['a.jpg', 'b.jpg', 'c.jpg', 'd.jpg', 'e.jpg'].map((name) => file(name)), 0);
  store.start('R3', {
    upload: async (f) => {
      assert.equal(busy, false);
      busy = true;
      log.push(`up:${f.name}`);
      if (f.name === 'e.jpg' && !gate) await new Promise((r) => { gate = r; });
      await tick();
      busy = false;
      if (fails.delete(f.name)) throw Object.assign(new Error('x'), { code: 'COMMON500' });
      server = [...server, { photoId: `id${++n2}`, fileName: f.name }];
      return server;
    },
    reorder: async (ids) => {
      assert.equal(busy, false);
      log.push('order');
      await tick();
      server = ids.map((id) => server.find((p) => p.photoId === id));
      return server;
    },
  });
  for (let i = 0; i < 20 && !gate; i++) await tick();
  /* e가 올라가는 중에 실패한 c·d를 d, c 차례로 다시 시도한다 */
  const failed = store.get('R3').queue.filter((i) => i.status === 'failed');
  assert.deepEqual(failed.map((i) => i.name), ['c.jpg', 'd.jpg']);
  store.retry('R3', failed[1].key);
  store.retry('R3', failed[0].key);
  gate();
  for (let i = 0; i < 30; i++) await tick();
  assert.equal(store.get('R3').queue.length, 0);
  assert.deepEqual(server.map((p) => p.fileName), ['a.jpg', 'b.jpg', 'c.jpg', 'd.jpg', 'e.jpg']);
  assert.deepEqual(log.slice(-5), ['up:e.jpg', 'up:c.jpg', 'order', 'up:d.jpg', 'order']);
});

test('줄: 자리 옮기기가 실패해도 사진은 올라간 것으로 둔다(맨 뒤)', async () => {
  const store = createUploadStore();
  let server = [];
  let failB = true;
  store.add('R4', [file('a.jpg'), file('b.jpg'), file('c.jpg')], 0);
  store.start('R4', {
    upload: async (f) => {
      await tick();
      if (f.name === 'b.jpg' && failB) { failB = false; throw new Error('x'); }
      server = [...server, { photoId: f.name }];
      return server;
    },
    reorder: async () => { throw Object.assign(new Error('y'), { code: 'COMMON500' }); },
  });
  for (let i = 0; i < 10; i++) await tick();
  store.retry('R4', store.get('R4').queue[0].key);
  for (let i = 0; i < 10; i++) await tick();
  assert.equal(store.get('R4').queue.length, 0);
  assert.deepEqual(server.map((p) => p.photoId), ['a.jpg', 'c.jpg', 'b.jpg']);
});

test('줄: 다시 시도한 사진을 제자리로 옮기는 동안만 placing이 켜진다(성공·실패 모두 끝나면 꺼짐)', async () => {
  for (const ok of [true, false]) {
    const store = createUploadStore();
    let server = [];
    let failB = true;
    const seen = [];
    store.add('R5', [file('a.jpg'), file('b.jpg'), file('c.jpg')], 0);
    store.start('R5', {
      upload: async (f) => {
        await tick();
        if (f.name === 'b.jpg' && failB) { failB = false; throw new Error('x'); }
        server = [...server, { photoId: f.name }];
        return server;
      },
      reorder: async (ids) => {
        seen.push(store.get('R5').placing);
        await tick();
        if (!ok) throw new Error('y');
        server = ids.map((id) => server.find((p) => p.photoId === id));
        return server;
      },
    });
    for (let i = 0; i < 10; i++) await tick();
    assert.equal(store.get('R5').placing, false);
    store.retry('R5', store.get('R5').queue[0].key);
    for (let i = 0; i < 10; i++) await tick();
    assert.deepEqual(seen, [true]);
    assert.equal(store.get('R5').placing, false);
  }
});

test('방금 올라간 사진은 화면의 사진 목록에 나타날 때까지 안다(T-128n)', async () => {
  const store = createUploadStore();
  const left = [];
  const send = (id, upload) => new Promise((resolve) => {
    store.start(id, { upload, onUploaded: () => { left.push(store.justLanded(id)); resolve(); } });
    store.add(id, [file('a.jpg')]);
  });
  assert.equal(store.justLanded('r1'), false);
  await send('r1', async () => [{ photoId: 'p1' }]);
  store.showed('r1', []);
  store.showed('r1', [{ photoId: '옛 사진' }]);
  assert.deepEqual([left, store.justLanded('r1'), store.justLanded('r2')], [[true], true, false]);
  store.showed('r1', [{ photoId: 'p1' }]);
  assert.equal(store.justLanded('r1'), false);
  /* 올린 답에 목록이 없으면 어느 사진이든 보일 때까지 */
  await send('r2', async () => null);
  assert.equal(store.justLanded('r2'), true);
  store.showed('r2', [{ photoId: 'p2' }]);
  assert.equal(store.justLanded('r2'), false);
});

test('올라가는 사이 화면이 바뀌면 끝난 사진을 지금 화면에 알리고, 받을 화면이 없었으면 justLanded로 남는다', async () => {
  const store = createUploadStore();
  const told = [];
  let land;
  const page = (name) => ({ upload: () => new Promise((resolve) => { land = resolve; }), onUploaded: (photos) => told.push([name, photos.length]) });
  store.start('r1', page('초안'));
  store.add('r1', [file('a.jpg'), file('b.jpg')]);
  store.stop('r1');
  store.start('r1', page('리뷰'));
  land([{ photoId: 'p1' }]);
  await tick();
  assert.deepEqual(told, [['리뷰', 1]]);
  store.showed('r1', [{ photoId: 'p1' }]);
  store.stop('r1');
  land([{ photoId: 'p1' }, { photoId: 'p2' }]);
  await tick();
  assert.equal(store.justLanded('r1'), true);
});

test('새 리뷰의 줄은 만든 리뷰로 통째로 옮겨 가, 고른 사진이 한 번씩만 올라간다', async () => {
  const store = createUploadStore();
  store.add('new', [file('a.jpg'), file('b.jpg')]);
  store.move('new', 'r1');
  const sent = [];
  const runner = { upload: async (f) => { sent.push(f.name); return sent.map((photoId) => ({ photoId })); } };
  store.start('new', runner);
  store.start('r1', runner);
  await new Promise((resolve) => { setTimeout(resolve, 20); });
  store.stop('r1');
  store.start('r1', runner);
  await new Promise((resolve) => { setTimeout(resolve, 20); });
  assert.deepEqual([sent, store.get('new').queue.length, store.get('r1').queue.length], [['a.jpg', 'b.jpg'], 0, 0]);
});

test('줄: 확정·의견이 받아들여지면 예약한 초안을 지우고, 실패하면 둔다. 답을 기다리는 동안은 deciding이다', async () => {
  const store = createUploadStore();
  store.setAutoDraft('R3', true);
  const during = [];
  await assert.rejects(store.dropDraftAfter('R3', async () => { during.push(store.get('R3').deciding); throw new Error('지어낸 실패'); }));
  assert.equal(store.get('R3').autoDraft, true);
  assert.ok(!store.get('R3').deciding);
  assert.equal(await store.dropDraftAfter('R3', async () => { during.push(store.get('R3').deciding); return 'ok'; }), 'ok');
  assert.equal(store.get('R3').autoDraft, false);
  assert.deepEqual(during, [true, true]);
});

test('줄: 예약을 지워도 올리던 사진은 그대로 남는다', async () => {
  const store = createUploadStore();
  store.add('R4', [file('a.jpg'), file('b.jpg')], 0);
  store.setAutoDraft('R4', true);
  await store.dropDraftAfter('R4', async () => null);
  assert.equal(store.summary('R4').waiting, 2);
  assert.equal(store.get('R4').autoDraft, false);
});
