import { test } from 'node:test';
import assert from 'node:assert/strict';
import { ANSWER_WAIT_MS, NOT_STARTED_TEXT, SLOW_ASK_MS, draftBlockText, isStartUnsure, refusedStart, saveBlockText, startResult, tellWhenSlow, withDeadline, withDeadlines } from './draftStart.js';
import { errorText } from './messages.js';
import { createPhotoSaves } from './photoSaves.js';
import { createReadGate } from './readGate.js';
import { createReviewLoader } from './review.js';

const settle = () => new Promise((resolve) => { setImmediate(resolve); });
const never = () => new Promise(() => {});
const fails = (status, code) => async () => { throw Object.assign(new Error('지어낸 실패'), { status, code }); };
const DRAFTING = { draftingYn: 'Y', latestDraftVersion: 0, photos: ['새 순서'] };
const IDLE = { draftingYn: 'N', latestDraftVersion: 0, photos: ['새 순서'] };

/* gets는 읽기마다 차례로 할 일(함수면 부르고 아니면 그 값을 답한다). 마지막 것을 되풀이한다 */
const openLoader = ({ gets, startDraft = never }) => {
  const taken = [];
  const calls = { get: 0, start: 0 };
  const signals = [];
  const reviews = withDeadlines({
    get: (id, { signal }) => {
      signals.push(signal);
      const next = gets[Math.min(calls.get, gets.length - 1)];
      calls.get += 1;
      return typeof next === 'function' ? next() : Promise.resolve(next);
    },
    startDraft: (id, { signal }) => { signals.push(signal); calls.start += 1; return startDraft(); },
  });
  const gate = createReadGate(() => {});
  const loader = createReviewLoader({
    reviews, reviewId: 'r1', setReview: () => {}, takeReview: (r) => taken.push(r), setForm: () => {}, setDrafts: () => {},
    read: gate.read, turn: gate.save, takeMissed: gate.takeMissed,
  });
  return { loader, taken, calls, signals };
};
const clock = (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  return async (ms) => { t.mock.timers.tick(ms); await settle(); };
};
const outcomeOf = (promise) => {
  const seen = { done: false };
  promise.then((value) => Object.assign(seen, { done: true, value }), (error) => Object.assign(seen, { done: true, error }));
  return seen;
};

test('상태 읽기가 한 번 500이면 2초 뒤 다시 읽어 만드는 중을 받는다', async (t) => {
  const tick = clock(t);
  const { loader, taken, calls } = openLoader({ gets: [fails(500), DRAFTING] });
  const read = outcomeOf(loader.readState());
  await settle();
  await tick(1999);
  assert.deepEqual([calls.get, read.done], [1, false]);
  await tick(1);
  assert.deepEqual([calls.get, read.value, taken], [2, DRAFTING, [DRAFTING]]);
});

test('상태 읽기는 2초, 4초, 8초 뒤 세 번까지만 다시 읽고, 끝내 못 읽으면 null이다', async (t) => {
  const tick = clock(t);
  const { loader, taken, calls } = openLoader({ gets: [fails(500)] });
  const read = outcomeOf(loader.readState());
  await settle();
  for (const [ms, reads] of [[2000, 2], [3999, 2], [1, 3], [7999, 3]]) {
    await tick(ms);
    assert.deepEqual([calls.get, read.done], [reads, false], `${ms}`);
  }
  await tick(1);
  assert.deepEqual([calls.get, read.done, read.value, taken], [4, true, null, []]);
  await tick(60_000);
  assert.equal(calls.get, 4);
});

test('상태 읽기에 답이 없으면 30초에 끊고 다시 읽는다', async (t) => {
  const tick = clock(t);
  const { loader, calls, signals } = openLoader({ gets: [never, IDLE] });
  const read = outcomeOf(loader.readState());
  await settle();
  await tick(ANSWER_WAIT_MS - 1);
  assert.equal(signals[0].aborted, false);
  await tick(1);
  assert.equal(signals[0].aborted, true);
  await tick(2000);
  assert.deepEqual([calls.get, read.value], [2, IDLE]);
});

test('화면을 떠나면 더 읽지 않고, 읽던 답도 받지 않는다', async (t) => {
  const tick = clock(t);
  let here = true;
  const { loader, calls, taken } = openLoader({ gets: [fails(500), DRAFTING] });
  const read = outcomeOf(loader.readState({ isHere: () => here }));
  await settle();
  here = false;
  await tick(20_000);
  assert.deepEqual([calls.get, read.value, taken], [1, null, []]);
});

test('초안 요청에 답이 없으면 30초에 끊고, 상태를 읽을 뿐 다시 요청하지 않는다. 돌아온 화면도 그 결과를 안다', async (t) => {
  const tick = clock(t);
  const { loader, calls } = openLoader({ gets: [DRAFTING] });
  const saves = createPhotoSaves();
  const mine = outcomeOf(saves.start('r1', () => loader.startDraft().then(() => null, (error) => ({ error }))));
  const returned = outcomeOf(loader.afterStart(saves.leftover('r1').starting));
  await settle();
  await tick(ANSWER_WAIT_MS - 1);
  assert.deepEqual([mine.done, returned.done], [false, false]);
  await tick(1);
  assert.equal(returned.value, mine.value);
  const { error } = mine.value;
  assert.deepEqual([error.noAnswer, isStartUnsure(error)], [true, true]);
  assert.equal((await loader.readState()).draftingYn, 'Y');
  await tick(60_000);
  assert.equal(calls.start, 1);
});

test('답이 오면 시계를 남기지 않고, 끊기지 않는 요청이어도 기다리기는 끝난다', async (t) => {
  const tick = clock(t);
  let signal;
  assert.equal(await withDeadline(async (s) => { signal = s; return '답'; }), '답');
  await tick(ANSWER_WAIT_MS);
  assert.equal(signal.aborted, false);
  await assert.rejects(withDeadline(fails(500)), { status: 500 });
  const stuck = outcomeOf(withDeadline(never, { ms: 10, text: '지어낸 글' }));
  await tick(10);
  assert.equal(stuck.error.message, '지어낸 글');
});

test('초안 요청의 오류: 409 REVIEW017이 아닌 4xx만 시작하지 않은 것이 확실하다', () => {
  assert.deepEqual([{ status: 409, code: 'REVIEW016' }, { status: 429 }, { status: 401 }].map(isStartUnsure), [false, false, false]);
  assert.deepEqual([{ status: 409, code: 'REVIEW017' }, { status: 500 }, { status: 503, code: 'LLM002' }, new TypeError('끊김')].map(isStartUnsure), [true, true, true, true]);
});

test('사진이 없다는 서버의 거절은 시작하지 않은 것이 확실하고, 초안의 안내로 보인다', async () => {
  const { loader, calls } = openLoader({ gets: [IDLE], startDraft: fails(400, 'REVIEW021') });
  const error = await loader.startDraft().catch((e) => e);
  assert.deepEqual([calls.start, isStartUnsure(error), errorText(error, 'draft')], [1, false, '사진을 한 장 이상 올린 뒤 초안을 만들어 주세요.']);
});

test('다시 읽은 리뷰로 결과를 정한다', () => {
  const was = { ...IDLE, latestDraftVersion: 1, draftError: '지어낸 옛 실패' };
  const error = new TypeError('끊김');
  const result = (now, e = error) => startResult({ was, now: { ...was, ...now }, error: e });
  assert.equal(result({ draftingYn: 'Y' }), 'drafting');
  assert.equal(result({ latestDraftVersion: 2, draftError: null }), 'done');
  assert.equal(result({ draftError: '지어낸 새 실패' }), 'failed');
  assert.deepEqual([result({}), result({}, null)], ['refused', 'idle']);
  assert.equal(startResult({ was: null, now: IDLE }), 'idle');
  assert.equal(refusedStart(error), error);
  for (const e of [{ noAnswer: true }, { status: 409, code: 'REVIEW017' }]) assert.equal(refusedStart(e).message, NOT_STARTED_TEXT);
});

test('막힌 단추에는 늘 까닭이 있고, 누를 수 있으면 없다', () => {
  for (const busy of ['draft', 'check', 'save']) assert.match(draftBlockText({ busy, waitingUploads: false }), /지금은 누를 수 없어요/);
  assert.match(draftBlockText({ busy: null, waitingUploads: true }), /사진을 올리는 중/);
  assert.equal(draftBlockText({ busy: null, waitingUploads: false }), '');
});

test('"저장"이 막힌 동안에는 언제나 까닭이 있다', () => {
  for (const late of [null, 'check', 'waiting', 'unread']) for (const busy of ['draft', 'check', 'save']) assert.match(saveBlockText({ busy, late }), /지금은 누를 수 없어요/);
  assert.match(saveBlockText({ busy: 'save', late: 'unread' }), /다시 확인/);
  assert.equal(saveBlockText({ busy: null, late: null }), '');
});

test('기다리는 글은 1초가 되어야 보이고, 그전에 끝나면 보이지 않는다', async (t) => {
  const tick = clock(t);
  const shown = [];
  const show = (value) => shown.push(value);
  assert.equal(tellWhenSlow(false, show), undefined);
  const early = tellWhenSlow(true, show);
  await tick(SLOW_ASK_MS - 1);
  early();
  await tick(1000);
  assert.deepEqual(shown, [false]);
  const late = tellWhenSlow(true, show);
  await tick(SLOW_ASK_MS - 1);
  assert.deepEqual(shown, [false]);
  await tick(1);
  assert.deepEqual(shown, [false, true]);
  late();
  assert.deepEqual(shown, [false, true, false]);
});
