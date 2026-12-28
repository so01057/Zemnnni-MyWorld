import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createPhotoGate, createReadGate, withoutPhotos } from './readGate.js';
import { createReviewLoader } from './review.js';
import { createDraftPoller } from './draftPoller.js';

const later = () => {
  let answer;
  let fail;
  const promise = new Promise((resolve, reject) => { answer = resolve; fail = reject; });
  return { promise, answer, fail };
};
const settle = () => new Promise((resolve) => { setImmediate(resolve); });

test('저장과 엇갈리지 않은 읽기의 답은 그대로 준다', async () => {
  let rereads = 0;
  const gate = createReadGate(() => { rereads += 1; });
  assert.equal(await gate.read(async () => '답'), '답');
  assert.equal(await gate.save(async () => '저장'), '저장');
  assert.equal(await gate.read(async () => '새 답'), '새 답');
  assert.deepEqual([rereads, gate.takeMissed()], [0, false]);
  await assert.rejects(gate.read(async () => { throw new TypeError('끊김'); }), TypeError);
});

test('저장보다 먼저 나갔거나 저장 중에 나간 읽기의 답은 언제 와도 버리고, 저장이 끝난 뒤 한 번만 다시 읽는다', async () => {
  for (const begins of ['before', 'during']) for (const arrives of ['during', 'after']) for (const failed of [false, true]) {
    const name = `${begins}, ${arrives}, ${failed ? '저장 실패' : '저장됨'}`;
    let rereads = 0;
    const gate = createReadGate(() => { rereads += 1; });
    const [first, second, saving] = [later(), later(), later()];
    const reads = [];
    const start = () => { reads.push(gate.read(() => first.promise), gate.read(() => second.promise)); };
    if (begins === 'before') start();
    const save = gate.save(() => saving.promise).catch(() => '실패');
    if (begins === 'during') start();
    const answer = async () => { first.answer('옛 답'); second.answer('옛 답'); assert.deepEqual(await Promise.all(reads), [null, null], name); };
    if (arrives === 'during') await answer();
    if (failed) saving.fail(new Error('실패')); else saving.answer('저장');
    await save;
    if (gate.takeMissed()) rereads += 1;
    if (arrives === 'after') await answer();
    assert.deepEqual([rereads, gate.takeMissed()], [1, false], name);
  }
});

test('저장 중에 버려 다시 읽었으면, 저장 뒤에 온 다른 옛 답으로 또 읽지 않는다', async () => {
  let rereads = 0;
  const gate = createReadGate(() => { rereads += 1; });
  const [first, second, saving] = [later(), later(), later()];
  const reads = [gate.read(() => first.promise), gate.read(() => second.promise)];
  const save = gate.save(() => saving.promise);
  first.answer('옛 답');
  await reads[0];
  saving.answer('저장');
  await save;
  assert.equal(gate.takeMissed(), true);
  second.answer('옛 답');
  assert.deepEqual([await reads[1], rereads], [null, 0]);
});

test('버린 사진 목록은 저장이 끝난 뒤 다시 읽어 받는다', async () => {
  const taken = [];
  const answers = [later(), later()];
  let calls = 0;
  const loader = createReviewLoader({
    reviews: { get: () => answers[calls++].promise, drafts: async () => [] }, reviewId: 'r1',
    setReview: () => {}, setForm: () => {}, setDrafts: () => {}, takeReview: (r) => taken.push(r), read: (get) => gate.read(get),
  });
  const gate = createReadGate(() => loader.reloadReview());
  const reading = loader.reloadReview();
  await gate.save(async () => {});
  answers[0].answer({ photos: ['옛'] });
  await reading;
  answers[1].answer({ photos: ['새'] });
  await settle();
  assert.deepEqual([calls, taken], [2, [{ photos: ['새'] }]]);
});

test('초안을 기다리는 읽기를 버리면 다시 읽기를 더하지 않고 다음 차례에 이어진다', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout', 'Date'] });
  let rereads = 0;
  const gate = createReadGate(() => { rereads += 1; });
  const answers = [later(), later()];
  let calls = 0;
  const got = [];
  const ended = [];
  const poller = createDraftPoller({
    read: () => gate.read(() => answers[calls++].promise, { needed: false }), startVersion: 0,
    onReview: (r) => got.push(r), onSlow: () => {}, onEnd: (outcome) => ended.push(outcome),
  });
  poller.show(true);
  t.mock.timers.tick(3000);
  await gate.save(async () => {});
  answers[0].answer({ draftingYn: 'N', latestDraftVersion: 1, storeName: '옛 이름' });
  await settle();
  assert.deepEqual([got, ended, rereads], [[], [], 0]);
  t.mock.timers.tick(3000);
  answers[1].answer({ draftingYn: 'N', latestDraftVersion: 1, storeName: '새 이름' });
  await settle();
  assert.deepEqual([calls, got.map((r) => r.storeName), ended], [2, ['새 이름'], ['done']]);
});

test('읽는 동안 사진이 바뀌었으면 사진 목록만 버리고 다시 읽는다', async () => {
  let rereads = 0;
  const gate = createPhotoGate(() => { rereads += 1; });
  const same = { storeName: '새 이름', photos: ['가'] };
  gate.changed();
  assert.deepEqual([await gate.read(async () => same), rereads], [same, 0]);
  const slow = later();
  const reading = gate.read(() => slow.promise);
  gate.changed();
  slow.answer({ storeName: '새 이름', photos: ['옛'] });
  assert.deepEqual([await reading, rereads], [{ storeName: '새 이름', photos: undefined }, 1]);
  /* 저장과 엇갈려 이미 버린 답은 readGate가 다시 읽는다 */
  const dropped = later();
  const again = gate.read(() => dropped.promise);
  gate.changed();
  dropped.answer(null);
  assert.deepEqual([await again, rereads, withoutPhotos(null)], [null, 1, null]);
});
