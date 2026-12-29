/*
 * Pink 기록 창이 저장과 다시 읽기를 가르고, 어느 경우에도 닫을 수 있는지. 화면은 testing/planApp.js가 돌린다.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { DOWN, HANGS, LOST, openApp, reply } from './testing/planApp.js';

const RECORD = { id: 'fake-m1', date: '2026-12-01', type: 'START' };
const LATE = /저장했어요\. 달력에는 잠시 뒤에 보일 수 있어요\./;
const UNSURE = /저장됐는지 알 수 없어요\. 아래 기록에서 확인해 주세요\./;

const list = (records) => () => reply(200, { data: records });

/* change는 추가·고치기·지우기의 답, answers.list와 answers.days는 기록 목록과 예정일의 답이다(시험 가운데 바꾼다) */
async function openRecords(t, change) {
  const answers = { change, list: list([RECORD]), days: list([]) };
  const sent = [];
  const page = await openApp(t, {
    on: ({ method, path, options }) => {
      if (path.startsWith('/period/markers') && method !== 'GET') { sent.push(`${method} ${path}`); return answers.change(options); }
      if (path === '/period/markers') { sent.push('목록'); return answers.list(options); }
      if (path.startsWith('/period/predictions')) { sent.push('예정일'); return answers.days(options); }
      return undefined;
    },
  });
  await page.openDialog();
  sent.length = 0;
  return { page, answers, sent, window: () => page.dialog.result.props };
}
const SAVED = () => reply(200, { data: null });

test('저장과 다시 읽기가 모두 되면 닫을 수 있고, 안내나 오류가 없다', async (t) => {
  const { page, sent } = await openRecords(t, SAVED);
  await page.press('기록 추가');
  assert.deepEqual(sent, ['POST /period/markers', '목록', '예정일']);
  assert.equal(page.busy(), false);
  assert.doesNotMatch(page.text(), /저장했어요|알 수 없어요|오류/);
});

test('답 없는 저장은 20초에 끊고, 알 수 없다고 하며 목록을 다시 읽는다. 저절로 다시 보내지 않는다', async (t) => {
  const { page, sent } = await openRecords(t, HANGS);
  await page.press('기록 추가');
  await page.pass(19000);
  assert.equal(page.busy(), true);
  await page.pass(1500);
  assert.equal(page.busy(), false);
  assert.match(page.text(), UNSURE);
  await page.pass(30000);
  assert.deepEqual(sent, ['POST /period/markers', '목록', '예정일']);
});

for (const slow of ['list', 'days']) {
  test(`저장은 됐는데 ${slow === 'list' ? '목록' : '예정일'}이 답이 없으면 5초 뒤 저장했다고 하고 닫을 수 있다`, async (t) => {
    const { page, answers, sent } = await openRecords(t, SAVED);
    answers[slow] = HANGS;
    await page.press('기록 추가');
    await page.pass(4500);
    assert.equal(page.busy(), true);
    await page.pass(1000);
    assert.equal(page.busy(), false);
    assert.match(page.text(), LATE);
    assert.doesNotMatch(page.text(), /알 수 없어요|느려|오류/);
    assert.equal(sent.filter((line) => line.startsWith('POST')).length, 1);
  });
}

test('목록과 예정일이 모두 답이 없어도 합쳐 5초이고, 실패하면 기다리지 않는다', async (t) => {
  const { page, answers } = await openRecords(t, SAVED);
  answers.list = HANGS;
  answers.days = HANGS;
  await page.press('기록 추가');
  await page.pass(5500);
  assert.equal(page.busy(), false);
  answers.list = DOWN;
  answers.days = DOWN;
  await page.press('기록 추가');
  assert.equal(page.busy(), false);
  assert.match(page.text(), LATE);
});

test('5초를 넘겨 온 목록도 보이고, 더 새로 읽은 목록은 덮지 않는다', async (t) => {
  const { page, answers } = await openRecords(t, SAVED);
  const held = [];
  answers.list = () => new Promise((resolve) => { held.push((records) => resolve(reply(200, { data: records }))); });
  const shown = () => page.shown('PeriodMarkerModal').markers.length;
  await page.press('기록 추가');
  await page.pass(5500);
  await page.press('기록 추가');
  await page.pass(5500);
  held[1]([RECORD, RECORD, RECORD]);
  await page.settle();
  assert.equal(shown(), 3);
  held[0]([RECORD, RECORD]);
  await page.settle();
  assert.equal(shown(), 3);
});

for (const [name, answer] of [['저장된 502', () => reply(502, {})], ['끊김', LOST]]) {
  test(`${name}이면 알 수 없다고 하고, 다시 읽은 목록에 그 기록이 보인다`, async (t) => {
    const { page, answers, sent } = await openRecords(t, () => { answers.list = list([RECORD, { ...RECORD, id: 'fake-m2' }]); return answer(); });
    await page.press('기록 추가');
    assert.match(page.text(), UNSURE);
    assert.equal(page.shown('PeriodMarkerModal').markers.length, 2);
    assert.deepEqual([page.busy(), sent.filter((line) => line.startsWith('POST')).length], [false, 1]);
  });
}

test('거절된 저장(400)은 서버의 글만 보이고 다시 읽지 않는다', async (t) => {
  const { page, sent } = await openRecords(t, () => reply(400, { detail: '지어낸 까닭' }));
  await page.press('기록 추가');
  assert.match(page.text(), /지어낸 까닭/);
  assert.doesNotMatch(page.text(), /알 수 없어요/);
  assert.deepEqual([page.busy(), sent], [false, ['POST /period/markers']]);
});

test('고치기는 저장되면 다시 읽기가 늦어도 추가하는 칸으로 돌아간다', async (t) => {
  const { page, answers, sent, window } = await openRecords(t, SAVED);
  answers.days = DOWN;
  await page.press('수정');
  assert.equal(window().title, 'Pink 기록 수정');
  await page.press('수정 완료');
  assert.equal(sent[0], 'PUT /period/markers/fake-m1');
  assert.equal(window().title, 'Pink 기록');
  assert.match(page.text(), LATE);
});

test('지우기도 같다: 기다리는 동안 다시 보내지 않고, 모르면 "지워졌는지", 거절되면 서버의 글이다', async (t) => {
  const { page, answers, sent } = await openRecords(t, HANGS);
  await page.press('삭제');
  assert.equal(page.busy(), true);
  await page.press('삭제');
  await page.press('기록 추가');
  assert.deepEqual(sent, ['DELETE /period/markers/fake-m1']);
  await page.pass(20500);
  assert.equal(page.busy(), false);
  assert.match(page.text(), /지워졌는지 알 수 없어요\. 아래 기록에서 확인해 주세요\./);
  answers.change = () => reply(400, { detail: '지어낸 까닭' });
  await page.press('삭제');
  assert.match(page.text(), /지어낸 까닭/);
  assert.doesNotMatch(page.text(), /알 수 없어요/);
  answers.change = SAVED;
  answers.days = DOWN;
  await page.press('삭제');
  assert.match(page.text(), /지웠어요\. 달력에는 잠시 뒤에 보일 수 있어요\./);
});
