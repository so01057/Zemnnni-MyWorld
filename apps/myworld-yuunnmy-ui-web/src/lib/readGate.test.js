import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createPhotoGate, createReadGate, withoutPhotos } from './readGate.js';
import { createReviewLoader } from './review.js';
import { createDraftPoller } from './draftPoller.js';
import { createPhotoSaves } from './photoSaves.js';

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

/*
 * 초안 요청과 엇갈린 읽기(T-128j). ReviewPage가 묶는 꼴 그대로 문 둘과 loader를 묶고, 답을 붙잡았다가 정한 차례로 푼다.
 * 화면 값은 ReviewPage의 setReview처럼 받은 칸만 바꾸고 사진 목록이 없는 답이면 있던 사진을 남긴다
 */
const openScreen = () => {
  const gets = [];
  const start = later();
  let state = { draftingYn: 'N', latestDraftVersion: 0, photos: ['옛 순서'] };
  let starts = 0;
  const take = (next) => { state = { ...state, ...next, photos: next.photos ?? state.photos }; };
  const reviews = {
    get: () => { gets.push(later()); return gets.at(-1).promise; },
    drafts: async () => [],
    startDraft: () => { starts += 1; return start.promise; },
  };
  let loader = null;
  const gate = createReadGate(() => loader.reloadReview());
  const photoGate = createPhotoGate(() => loader.reloadReview());
  loader = createReviewLoader({
    reviews, reviewId: 'r1', setReview: take, takeReview: take, setForm: () => {}, setDrafts: () => {},
    read: (get) => photoGate.read(() => gate.read(get)), turn: gate.save, takeMissed: gate.takeMissed,
  });
  const reloadPhotos = () => { photoGate.changed(); return loader.reloadReview(); };
  return { loader, photoGate, reloadPhotos, gets, start, starts: () => starts, shown: () => [state.draftingYn, state.photos[0]] };
};
const BEFORE_START = { draftingYn: 'N', latestDraftVersion: 0, photos: ['새 순서'] };
const STARTED = { draftingYn: 'Y', latestDraftVersion: 0, photos: ['새 순서'] };
/* 초안 답의 사진 목록은 쓰지 않는다(withoutPhotos). 일부러 옛것을 담는다 */
const START_ANSWER = { draftingYn: 'Y', latestDraftVersion: 0, photos: ['옛 순서'] };

test('초안 요청보다 먼저 나간 읽기의 답이 늦게 와도 "만드는 중"을 풀지 않고, 다시 읽은 사진 목록이 들어온다', async () => {
  /* 앞 화면이 보낸 저장을 기다렸다가 다시 읽기와 초안 요청이 함께 나가는 두 길: 리뷰 화면에서 순서를 바꾸고 떠났다 옴, 초안 보기에서 넣기·빼기를 바꾸고 옴 */
  for (const way of ['순서', '넣기·빼기']) for (const arrives of ['요청 중', '요청 뒤']) for (const first of ['읽기', '초안']) {
    const name = `${way}, 읽기의 답이 ${arrives}에 옴, ${first}가 먼저 나감`;
    const screen = openScreen();
    const saves = createPhotoSaves();
    const patch = later();
    saves.track('r1', patch.promise);
    const { saving } = saves.leftover('r1');
    const press = () => saves.start('r1', async () => { await saves.settled('r1'); await screen.loader.startDraft(); return null; });
    const reread = () => saving.then(() => screen.reloadPhotos());
    const pressed = first === '읽기' ? [reread(), press()][1] : [press(), reread()][0];
    await settle();
    assert.deepEqual([screen.gets.length, screen.starts()], [0, 0], `${name}: 저장이 끝나기 전에는 읽지도 시작하지도 않는다`);
    patch.answer();
    await settle();
    assert.deepEqual([screen.gets.length, screen.starts()], [1, 1], name);
    if (arrives === '요청 중') {
      screen.gets[0].answer(BEFORE_START);
      await settle();
      assert.deepEqual(screen.shown(), ['N', '옛 순서'], `${name}: 요청 중에 온 옛 답은 받지 않는다`);
      screen.start.answer(START_ANSWER);
    } else {
      screen.start.answer(START_ANSWER);
      await settle();
      screen.gets[0].answer(BEFORE_START);
    }
    await pressed;
    await settle();
    assert.deepEqual([screen.shown(), screen.gets.length], [['Y', '옛 순서'], 2], `${name}: 옛 답을 버리고 한 번 다시 읽는다`);
    screen.gets[1].answer(STARTED);
    await settle();
    assert.deepEqual([screen.shown(), screen.gets.length], [['Y', '새 순서'], 2], name);
    /* 초안이 끝났다는 나중 읽기의 답은 들어온다 */
    const ended = screen.loader.reloadReview();
    screen.gets[2].answer({ draftingYn: 'N', latestDraftVersion: 1, photos: ['새 순서'] });
    await ended;
    assert.deepEqual(screen.shown(), ['N', '새 순서'], `${name}: 만드는 중에 갇히지 않는다`);
  }
});

test('초안 요청이 실패해도 엇갈린 읽기의 답은 버리고 다시 읽어, 단추는 풀리고 사진 목록은 새것이다', async () => {
  for (const arrives of ['요청 중', '요청 뒤']) {
    const screen = openScreen();
    screen.reloadPhotos();
    const starting = screen.loader.startDraft();
    if (arrives === '요청 중') screen.gets[0].answer(BEFORE_START);
    await settle();
    screen.start.fail(new Error('지어낸 실패'));
    await assert.rejects(starting, /지어낸 실패/);
    if (arrives === '요청 뒤') screen.gets[0].answer(BEFORE_START);
    await settle();
    assert.deepEqual([screen.shown(), screen.gets.length], [['N', '옛 순서'], 2], arrives);
    screen.gets[1].answer(BEFORE_START);
    await settle();
    assert.deepEqual([screen.shown(), screen.gets.length], [['N', '새 순서'], 2], arrives);
  }
});

test('사진 저장이 실패해 다시 읽는 중이거나, 사진 문이 다시 읽는 중에 초안을 시작해도 옛 답이 "만드는 중"을 풀지 않는다', async () => {
  /* 순서·메뉴 저장이 실패한 뒤 곧바로 다시 누름: PhotoManager의 reload()가 아직 읽고 있다 */
  const failed = openScreen();
  failed.reloadPhotos();
  const starting = failed.loader.startDraft();
  failed.start.answer(START_ANSWER);
  await starting;
  failed.gets[0].answer({ ...BEFORE_START, photos: ['옛 순서'] });
  await settle();
  assert.deepEqual([failed.shown(), failed.gets.length], [['Y', '옛 순서'], 2]);
  /* 시킨 메뉴와 순서를 함께 바꿈: 사진 문(createPhotoGate)이 기다리지 않고 다시 읽는다 */
  const both = openScreen();
  const reading = both.loader.reloadReview();
  both.photoGate.changed();
  both.gets[0].answer(BEFORE_START);
  await reading;
  assert.deepEqual([both.shown(), both.gets.length], [['N', '옛 순서'], 2]);
  const again = both.loader.startDraft();
  both.start.answer(START_ANSWER);
  await again;
  both.gets[1].answer(BEFORE_START);
  await settle();
  assert.deepEqual([both.shown(), both.gets.length], [['Y', '옛 순서'], 3]);
  both.gets[2].answer(STARTED);
  await settle();
  assert.deepEqual(both.shown(), ['Y', '새 순서']);
});

test('앞 화면이 하던 초안 요청이 끝나기 전에 읽은 답은 그 뒤에 읽은 답을 덮지 않는다', async () => {
  for (const arrives of ['요청 중', '다시 읽은 뒤']) {
    const screen = openScreen();
    const starting = later();
    /* 돌아온 화면: 앞 화면의 저장이 끝나 다시 읽고, 앞 화면의 초안 요청이 끝나면 또 읽는다 */
    screen.reloadPhotos();
    const told = screen.loader.afterStart(starting.promise).then((held) => { screen.reloadPhotos(); return held; });
    if (arrives === '요청 중') screen.gets[0].answer(BEFORE_START);
    await settle();
    starting.answer(null);
    assert.equal(await told, null);
    await settle();
    assert.deepEqual([screen.shown(), screen.gets.length], [['N', '옛 순서'], 2], arrives);
    screen.gets[1].answer(STARTED);
    await settle();
    assert.deepEqual(screen.shown(), ['Y', '새 순서'], arrives);
    if (arrives === '다시 읽은 뒤') {
      screen.gets[0].answer(BEFORE_START);
      await settle();
      assert.equal(screen.gets.length, 3, '버린 답 대신 한 번 더 읽는다');
      screen.gets[2].answer(STARTED);
      await settle();
    }
    assert.deepEqual(screen.shown(), ['Y', '새 순서'], arrives);
  }
  /* 시작하지 않았다는 안내는 그대로 돌려준다 */
  assert.equal(await openScreen().loader.afterStart(Promise.resolve('지어낸 안내')), '지어낸 안내');
});
