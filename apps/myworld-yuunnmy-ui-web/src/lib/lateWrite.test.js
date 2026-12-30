import { test } from 'node:test';
import assert from 'node:assert/strict';
import { ANSWER_WAIT_MS, NOT_SAVED_TEXT, WRITE_WAIT_MS, createReviewMaker, findCreated, isSaved, newRequestKey, settleWrite, withDeadlines } from './draftStart.js';
import { takeCreated } from './merge.js';
import { createBody, formFromReview, patchBody } from './review.js';

const settle = () => new Promise((resolve) => { setImmediate(resolve); });
const clock = (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  return async (ms) => { t.mock.timers.tick(ms); await settle(); };
};
const after = (ms) => new Promise((resolve) => { setTimeout(resolve, ms); });
const never = () => new Promise(() => {});
const fault = (status) => Object.assign(new Error('지어낸 실패'), { status });

const FORM = { ...formFromReview(null), storeName: '지어낸 가게', menus: [{ name: '지어낸 국수', price: '' }], points: ['지어낸 포인트'] };

/*
 * 가짜 서버에 새 리뷰를 만든다. landMs 뒤에 저장하고 answer대로 답한다(끊겨도 저장은 마친다). 같은 요청 키로 만든 것이 있으면 그것을 바로 준다.
 * press는 화면처럼 앞 요청의 결과를 알기 전에는 새로 보내지 않는다: 기다리는 중이면 다시 확인만 한다
 */
const openMaker = ({ landMs = 0, answer = never, reads = [] }) => {
  const server = { posts: 0, lists: 0, made: [], signals: [], keys: [] };
  const byKey = new Map();
  const maker = createReviewMaker();
  const reviews = withDeadlines({
    list: async () => {
      const planned = reads[server.lists];
      server.lists += 1;
      if (planned) return planned();
      return [...server.made];
    },
  });
  const seen = { shown: [], done: false };
  let nudge = null;
  let here = true;
  let busy = false;
  const create = async ({ requestKey, ...body }, { signal }) => {
    server.posts += 1;
    server.signals.push(signal);
    server.keys.push(requestKey);
    if (byKey.has(requestKey)) return byKey.get(requestKey);
    const review = { reviewId: `r${server.posts}`, photoCount: 0, draftingYn: 'N', latestDraftVersion: null, ...body };
    after(landMs).then(() => { byKey.set(requestKey, review); server.made.unshift(review); });
    return answer(review.reviewId);
  };
  const settle = (write, look) => settleWrite(write, {
    look, show: (state) => seen.shown.push(state), isHere: () => here, nudged: () => new Promise((resolve) => { nudge = resolve; }),
  });
  const press = (form = FORM) => {
    if (busy) { nudge?.(); return; }
    busy = true;
    Object.assign(seen, { done: false, value: undefined, error: undefined, resent: undefined });
    maker.make(form, { create, list: reviews.list, known: new Set(), settle })
      .then(({ created, resent }) => Object.assign(seen, { done: true, value: created, resent }), (error) => Object.assign(seen, { done: true, error })).then(() => { busy = false; });
  };
  return { server, seen, press, leave: () => { here = false; nudge?.(); } };
};
const lateAnswer = (ms) => (reviewId) => after(ms).then(() => ({ reviewId }));

test('새 리뷰의 답이 30초를 넘으면 목록에서 만들어진 리뷰를 찾아 잇는다. 요청은 한 번이고 끊지 않는다', async (t) => {
  const tick = clock(t);
  const { server, seen, press } = openMaker({ answer: lateAnswer(60_000) });
  press();
  await tick(ANSWER_WAIT_MS - 1);
  assert.deepEqual([seen.done, server.lists], [false, 0]);
  await tick(1);
  assert.deepEqual([seen.value.reviewId, server.posts, server.signals[0].aborted], ['r1', 1, false]);
  await tick(60_000);
  assert.deepEqual([server.posts, server.made.length], [1, 1]);
});

test('서버가 31초 뒤에 저장해도, 그사이 다시 눌러도 리뷰는 하나다', async (t) => {
  const tick = clock(t);
  const { server, seen, press } = openMaker({ landMs: 31_000, answer: lateAnswer(33_000) });
  press();
  await tick(ANSWER_WAIT_MS);
  assert.deepEqual([seen.done, seen.shown], [false, ['check', 'waiting']]);
  press();
  await settle();
  assert.deepEqual([seen.done, seen.shown.at(-1), server.posts], [false, 'waiting', 1]);
  await tick(1000);
  await tick(2000);
  assert.equal(seen.value.reviewId, 'r1');
  await tick(60_000);
  assert.deepEqual([server.posts, server.made.length], [1, 1]);
});

test('목록을 읽지 못하면 2초, 4초, 8초 뒤 다시 읽고 못 읽었다고 알린다. 다시 누르면 한 번 읽어 찾는다', async (t) => {
  const tick = clock(t);
  const error = async () => { throw fault(500); };
  const { server, seen, press } = openMaker({ reads: [error, error, error, error] });
  press();
  for (const ms of [ANSWER_WAIT_MS, 2000, 4000]) await tick(ms);
  assert.deepEqual([server.lists, seen.shown.at(-1)], [3, 'check']);
  await tick(8000);
  assert.deepEqual([server.lists, seen.shown.at(-1), seen.done], [4, 'unread', false]);
  press();
  await settle();
  assert.deepEqual([server.posts, seen.value.reviewId], [1, 'r1']);
});

test('끝까지 답이 없으면 끊고, 다시 읽어 없을 때만 저장되지 않았다고 알리고 푼다', async (t) => {
  const tick = clock(t);
  const { server, seen, press } = openMaker({ landMs: 900_000 });
  press();
  await tick(ANSWER_WAIT_MS);
  await tick(WRITE_WAIT_MS - ANSWER_WAIT_MS - 1);
  assert.deepEqual([seen.done, server.signals[0].aborted], [false, false]);
  await tick(1);
  assert.deepEqual([server.signals[0].aborted, seen.error.message, seen.error.local, server.lists], [true, NOT_SAVED_TEXT, true, 2]);
});

/* 120초에 끊긴 뒤에야 서버가 저장을 마친다 */
const cutOff = async (tick, maker) => {
  maker.press();
  await tick(ANSWER_WAIT_MS);
  await tick(WRITE_WAIT_MS - ANSWER_WAIT_MS);
  assert.equal(maker.seen.error.message, NOT_SAVED_TEXT);
  await tick(10_000);
};

test('끊긴 뒤 다시 누르면 같은 요청 키로 보내고, 이미 만든 리뷰를 받아 잇는다. 리뷰는 하나다', async (t) => {
  const tick = clock(t);
  const maker = openMaker({ landMs: WRITE_WAIT_MS + 5000 });
  await cutOff(tick, maker);
  maker.press();
  await settle();
  const { server, seen } = maker;
  assert.match(server.keys[0], /^[A-Za-z0-9_-]{16,64}$/);
  assert.deepEqual([server.posts, server.keys[1], server.made.length, seen.value.reviewId, seen.resent], [2, server.keys[0], 1, 'r1', true]);
  const { left, resave } = takeCreated(seen.value, { sent: FORM, form: FORM, resent: seen.resent });
  assert.deepEqual([left, resave], [false, false]);
});

test('끊긴 뒤 제목을 고쳐 다시 눌러도 키가 같고, 받은 리뷰와 다른 칸만 저장할 것으로 남는다', async (t) => {
  const tick = clock(t);
  const maker = openMaker({ landMs: WRITE_WAIT_MS + 5000 });
  await cutOff(tick, maker);
  const form = { ...FORM, storeName: '고친 가게' };
  maker.press(form);
  await settle();
  const { server, seen } = maker;
  assert.deepEqual([server.keys[1], server.made.length, seen.value.storeName], [server.keys[0], 1, FORM.storeName]);
  const got = takeCreated(seen.value, { sent: form, form, resent: seen.resent });
  assert.deepEqual([got.left, got.resave, patchBody(seen.value, got.form)], [false, true, { storeName: '고친 가게' }]);
  /* 답을 기다리는 동안 또 고친 글은 쓰다 만 것일 수 있어 대신 저장하지 않는다. 고친 것은 모두 화면에 남는다 */
  const typing = takeCreated(seen.value, { sent: form, form: { ...form, extraRequest: '쓰다 만 부탁' }, resent: true });
  assert.deepEqual([typing.left, typing.resave, patchBody(seen.value, typing.form)], [true, false, { storeName: '고친 가게', extraRequest: '쓰다 만 부탁' }]);
});

test('고쳐 다시 보낸 만들기의 답도 늦으면, 앞서 보낸 글로 만들어진 리뷰를 목록에서 찾는다', async (t) => {
  const tick = clock(t);
  const maker = openMaker({ landMs: WRITE_WAIT_MS + 20_000 });
  await cutOff(tick, maker);
  maker.press({ ...FORM, storeName: '고친 가게' });
  await tick(10_000);
  await tick(20_000);
  assert.deepEqual([maker.seen.value.storeName, maker.seen.resent], [FORM.storeName, true]);
});

test('처음 보낸 만들기의 답은 보낸 글로 만들어진 것으로 본다. 거절된 만들기는 다시 보내는 것으로 치지 않는다', async () => {
  const maker = createReviewMaker();
  const options = { list: async () => [], known: null, settle: never };
  await assert.rejects(maker.make(FORM, { ...options, create: async () => { throw fault(400); } }), { status: 400 });
  const { created, resent } = await maker.make(FORM, { ...options, create: async (body) => ({ reviewId: 'r1', ...body, storeName: '서버가 다듬은 이름' }) });
  assert.equal(resent, false);
  const got = takeCreated(created, { sent: FORM, form: FORM, resent });
  assert.deepEqual([got.left, got.resave, got.form.storeName], [false, false, '서버가 다듬은 이름']);
});

test('새 리뷰 화면을 다시 열면 요청 키가 다르고, randomUUID가 없는 곳에서도 서버가 받는 모양이다', async (t) => {
  const keys = [];
  const create = async ({ requestKey }) => { keys.push(requestKey); return { reviewId: 'r1' }; };
  for (let i = 0; i < 2; i += 1) await createReviewMaker().make(FORM, { create, list: never, known: null, settle: never });
  assert.notEqual(keys[0], keys[1]);
  t.mock.method(globalThis.crypto, 'randomUUID', () => undefined);
  assert.match(newRequestKey(), /^[0-9a-f]{32}$/);
});

test('늦게 온 거절은 그 까닭을 그대로 던지고, 늦은 5xx는 다시 읽은 뒤에 던진다', async (t) => {
  const tick = clock(t);
  for (const [status, lists] of [[400, 1], [500, 2]]) {
    const { server, seen, press } = openMaker({ landMs: 900_000, answer: () => after(40_000).then(() => { throw fault(status); }) });
    press();
    await tick(ANSWER_WAIT_MS);
    await tick(10_000);
    assert.deepEqual([seen.error.status, Boolean(seen.error.unsaved), server.lists], [status, status === 500, lists]);
  }
});

test('떠난 화면은 누를 사람이 없으니 요청이 끝나기만 기다리고, 끝나면 반드시 끝난다', async (t) => {
  const tick = clock(t);
  const late = openMaker({ landMs: 31_000, answer: lateAnswer(33_000) });
  late.press();
  await tick(ANSWER_WAIT_MS);
  late.leave();
  await tick(1000);
  await tick(2000);
  assert.deepEqual([late.seen.value.reviewId, late.server.posts], ['r1', 1]);
  const error = async () => { throw fault(500); };
  const lost = openMaker({ reads: Array(20).fill(error) });
  lost.press();
  await tick(ANSWER_WAIT_MS);
  lost.leave();
  for (const ms of [2000, 4000, 8000, WRITE_WAIT_MS, 2000, 4000, 8000]) await tick(ms);
  assert.equal(lost.seen.error.noAnswer, true);
});

test('30초 안에 온 답과 실패는 서버를 따로 읽지 않는다', async (t) => {
  const tick = clock(t);
  const quick = openMaker({ answer: lateAnswer(25_000) });
  quick.press();
  await tick(25_000);
  assert.deepEqual([quick.seen.value.reviewId, quick.server.lists], ['r1', 0]);
  const failed = openMaker({ answer: async () => { throw fault(500); } });
  failed.press();
  await settle();
  assert.deepEqual([failed.seen.error.status, failed.server.lists], [500, 0]);
});

test('withDeadlines는 사진 올리기, 저장, 만들기에 30초 제한을 걸지 않는다', async (t) => {
  const tick = clock(t);
  const given = Object.fromEntries(['get', 'drafts', 'list', 'startDraft', 'uploadPhoto', 'create', 'update'].map((name) => [name, never]));
  const reviews = withDeadlines(given);
  for (const name of ['uploadPhoto', 'create', 'update']) assert.equal(reviews[name], given[name], name);
  const read = reviews.list().catch((error) => error);
  await tick(ANSWER_WAIT_MS);
  assert.equal((await read).noAnswer, true);
});

test('만든 리뷰를 찾을 때 전부터 있던 것, 사진이나 초안이 있는 것, 내용이 다른 것은 고르지 않는다', () => {
  const made = { reviewId: 'new', photoCount: 0, draftingYn: 'N', ...createBody(FORM) };
  assert.equal(findCreated([made], null, FORM), made);
  assert.equal(findCreated([{ ...made, conceptId: '지어낸 새 버전', place: { name: '다듬은 장소' } }], new Set(['old']), FORM).reviewId, 'new');
  assert.equal(findCreated([made], new Set(['new']), FORM), null);
  for (const other of [{ photoCount: 1 }, { latestDraftVersion: 1 }, { draftingYn: 'Y' }, { storeName: '다른 가게' }, { points: [] }, { menus: [] }, { postType: 'VLOG' }]) {
    assert.equal(findCreated([{ ...made, ...other }], null, FORM), null, JSON.stringify(other));
  }
});

test('저장됐는지는 보낸 칸만 보고, 협찬 코드는 서버가 다듬어도 바뀌었으면 저장된 것이다', () => {
  const before = { reviewId: 'r1', ...createBody(FORM), sponsorCode: null };
  const form = { ...FORM, points: ['지어낸 새 포인트'], sponsorMode: 'paste', sponsorCode: '<a onclick="x">가</a>' };
  const body = patchBody(before, form);
  assert.deepEqual(Object.keys(body).sort(), ['points', 'sponsorCode']);
  const landed = { ...before, points: form.points, sponsorCode: '<a>가</a>' };
  assert.equal(isSaved({ before, now: landed, form, body }), true);
  assert.equal(isSaved({ before, now: { ...landed, extraRequest: '다른 탭의 부탁' }, form, body }), true);
  assert.equal(isSaved({ before, now: before, form, body }), false);
  assert.equal(isSaved({ before, now: { ...landed, sponsorCode: null }, form, body }), false);
  assert.equal(isSaved({ before, now: { ...landed, points: ['다른 탭의 포인트'] }, form, body }), false);
});
