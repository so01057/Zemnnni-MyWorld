import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createDraftPoller } from './draftPoller.js';

const MIN = 60_000;
const making = { draftingYn: 'Y', latestDraftVersion: 1 };
const made = { draftingYn: 'N', latestDraftVersion: 2 };
const failed = { draftingYn: 'N', latestDraftVersion: 1, draftError: '지어낸 까닭' };

/* 가짜 시계로 1초씩 흘린다. answer(지금까지 흐른 ms)가 읽은 답이고, 오류를 던지면 읽기 실패다 */
function run(t, answer) {
  t.mock.timers.enable({ apis: ['setTimeout', 'Date'], now: 0 });
  const seen = { reads: [], slow: [], end: [], reviews: 0 };
  const poller = createDraftPoller({
    startVersion: 1,
    read: async () => { seen.reads.push(Date.now()); return answer(Date.now()); },
    onReview: () => { seen.reviews += 1; },
    onSlow: () => seen.slow.push(Date.now()),
    onEnd: (outcome) => seen.end.push([outcome, Date.now()]),
  });
  const pass = async (ms) => {
    for (let left = ms; left > 0; left -= 1000) {
      t.mock.timers.tick(1000);
      await new Promise((done) => { setImmediate(done); });
    }
  };
  const gaps = () => seen.reads.map((at, i) => at - (seen.reads[i - 1] ?? 0));
  return { poller, seen, pass, gaps };
}

test('5분까지는 3초마다, 그 뒤로는 20초마다 읽고 스스로 멈추지 않는다', async (t) => {
  const { poller, seen, pass, gaps } = run(t, () => making);
  poller.show(true);
  await pass(60 * MIN);
  const early = seen.reads.filter((at) => at <= 5 * MIN);
  assert.equal(early.length, 100);
  assert.deepEqual([...new Set(gaps().slice(0, 100))], [3000]);
  assert.deepEqual([...new Set(gaps().slice(100))], [20_000]);
  assert.ok(seen.reads.at(-1) > 59 * MIN);
  assert.deepEqual(seen.slow, [5 * MIN], '늦는다는 알림은 한 번');
  assert.deepEqual(seen.end, []);
});

for (const [name, last] of [['done', made], ['failed', failed]]) {
  test(`6분째에 끝나면(${name}) 20초 안에 알아채고 더 읽지 않는다`, async (t) => {
    const { poller, seen, pass } = run(t, (now) => (now >= 6 * MIN ? last : making));
    poller.show(true);
    await pass(10 * MIN);
    assert.equal(seen.end.length, 1);
    assert.equal(seen.end[0][0], name);
    assert.ok(seen.end[0][1] - 6 * MIN < 20_000);
    assert.equal(seen.reads.at(-1), seen.end[0][1]);
    poller.show(false);
    poller.show(true);
    await pass(MIN);
    assert.equal(seen.reads.at(-1), seen.end[0][1], '끝난 뒤에는 다시 보여도 읽지 않는다');
  });
}

test('숨은 탭에서는 읽지 않고, 다시 보이면 바로 읽은 뒤 이어 간다. 숨은 시간은 5분에 넣지 않는다', async (t) => {
  const { poller, seen, pass } = run(t, () => making);
  poller.show(true);
  await pass(MIN);
  const before = seen.reads.length;
  poller.show(false);
  await pass(30 * MIN);
  assert.equal(seen.reads.length, before);
  poller.show(true);
  await pass(1000);
  assert.equal(seen.reads.length, before + 1);
  await pass(3000);
  assert.equal(seen.reads.length, before + 2);
  assert.deepEqual(seen.slow, []);
  await pass(5 * MIN);
  assert.equal(seen.slow.length, 1);
  /* 20초 간격일 때도 돌아오면 바로 읽는다 */
  poller.show(false);
  await pass(MIN);
  const slowReads = seen.reads.length;
  poller.show(true);
  await pass(1000);
  assert.equal(seen.reads.length, slowReads + 1);
  await pass(19_000);
  assert.equal(seen.reads.length, slowReads + 1);
  await pass(2000);
  assert.equal(seen.reads.length, slowReads + 2);
});

test('읽기가 실패해도 같은 간격으로 이어 가고, 실패하는 중에도 5분을 넘기면 알린다', async (t) => {
  const { poller, seen, pass, gaps } = run(t, (now) => {
    if (now < 7 * MIN) throw new Error('끊김');
    return made;
  });
  poller.show(true);
  await pass(8 * MIN);
  assert.deepEqual([...new Set(gaps())], [3000, 20_000]);
  assert.equal(seen.slow.length, 1);
  assert.equal(seen.end[0][0], 'done');
});

test('화면을 떠나면 멈추고, 읽던 답이 늦게 와도 버린다', async (t) => {
  let answer;
  const { poller, seen, pass } = run(t, () => new Promise((resolve) => { answer = resolve; }));
  poller.show(true);
  await pass(3000);
  poller.stop();
  answer(made);
  await pass(MIN);
  assert.equal(seen.reads.length, 1);
  assert.equal(seen.reviews, 0);
  assert.deepEqual(seen.end, []);
  poller.show(true);
  await pass(MIN);
  assert.equal(seen.reads.length, 1);
});
