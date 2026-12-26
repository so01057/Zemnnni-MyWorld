import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  BUSY_CODE, BUSY_MESSAGE, BUSY_WAIT_MS, makeRows, patchRow, resultText, sendOrder, sendPhoto, setAllDays, setDay, uploadNotice,
} from './albumUpload.js';

const file = (name, type = 'image/jpeg', size = 10) => ({ name, type, size });
const TODAY = '2026-12-26';
const rowsOf = () => makeRows([file('a'), file('b'), file('c', 'image/gif'), file('d')], ['2026-12-25', null, null, '2026-12-03'], TODAY);

test('찍은 날짜를 기본으로 하고, 모르면 오늘로 잡아 표시한다. 올릴 수 없는 파일은 까닭을 단다', () => {
  const rows = rowsOf();
  assert.deepEqual(rows.map((r) => [r.day, r.undated, r.status]), [
    ['2026-12-25', false, 'ready'], [TODAY, true, 'ready'], [TODAY, true, 'invalid'], ['2026-12-03', false, 'ready'],
  ]);
  assert.match(rows[2].message, /JPEG, PNG, WebP/);
});

test('한 장의 날짜를 바꾸면 그 줄만 바뀌고 "찍은 날짜 없음"이 풀린다. 미래 날짜도 된다', () => {
  const rows = setDay(rowsOf(), 1, '2030-01-01');
  assert.deepEqual(rows.map((r) => r.day), ['2026-12-25', '2030-01-01', TODAY, '2026-12-03']);
  assert.equal(rows[1].undated, false);
});

test('모두 같은 날짜로 바꿔도 이미 올린 사진은 그대로다', () => {
  const rows = setAllDays(patchRow(rowsOf(), 0, { status: 'done' }), '2026-11-11');
  assert.deepEqual(rows.map((r) => r.day), ['2026-12-25', '2026-11-11', TODAY, '2026-11-11']);
});

test('날짜순으로, 같은 날은 고른 순서대로 보낸다. 올린 것과 올릴 수 없는 것은 빠진다', () => {
  assert.deepEqual(sendOrder(rowsOf()).map((r) => r.id), [3, 0, 1]);
  assert.deepEqual(sendOrder(setAllDays(rowsOf(), TODAY)).map((r) => r.id), [0, 1, 3]);
  const after = patchRow(patchRow(rowsOf(), 3, { status: 'done' }), 0, { status: 'failed' });
  assert.deepEqual(sendOrder(after).map((r) => r.id), [0, 1]);
});

/* answers: 요청마다 던질 오류 코드. null이면 성공 */
async function run(answers, isStopped = () => false) {
  const waits = [];
  let sent = 0;
  const result = await sendPhoto(async () => {
    const code = answers[sent++];
    if (code) throw Object.assign(new Error(`${code} 까닭`), { code });
  }, { wait: async (ms) => { waits.push(ms); }, isStopped, messageOf: (e) => e.message });
  return { result, sent, waits };
}

test('자리가 없으면 기다렸다가 같은 장을 두 번까지 다시 보낸다', async () => {
  assert.deepEqual(await run([BUSY_CODE, BUSY_CODE, null]), { result: { status: 'done', message: '' }, sent: 3, waits: [BUSY_WAIT_MS, BUSY_WAIT_MS] });
  assert.deepEqual(await run([BUSY_CODE, BUSY_CODE, BUSY_CODE, null]), { result: { status: 'failed', message: BUSY_MESSAGE }, sent: 3, waits: [BUSY_WAIT_MS, BUSY_WAIT_MS] });
});

test('408을 비롯한 다른 실패는 스스로 다시 보내지 않는다', async () => {
  assert.deepEqual(await run(['COMMON408', null]), { result: { status: 'failed', message: 'COMMON408 까닭' }, sent: 1, waits: [] });
  assert.deepEqual(await run([BUSY_CODE, 'PLAN049', null]), { result: { status: 'failed', message: 'PLAN049 까닭' }, sent: 2, waits: [BUSY_WAIT_MS] });
});

test('기다리는 사이 그만두면 다시 보내지 않고 보내지 않은 것으로 둔다', async () => {
  assert.deepEqual(await run([BUSY_CODE, null], () => true), { result: { status: 'ready', message: '' }, sent: 1, waits: [BUSY_WAIT_MS] });
});

test('끝난 뒤 남은 것이 있을 때의 글: 한 장도 올리지 못했으면 올린 장수를 말하지 않는다', () => {
  const failed = patchRow(rowsOf(), 0, { status: 'failed' });
  assert.equal(resultText(failed.slice(0, 1)), '1장을 올리지 못했어요.');
  assert.equal(resultText(patchRow(failed, 1, { status: 'done' })), '4장 중 1장 올렸어요. 3장은 올리지 못했어요.');
});

test('창을 닫은 뒤의 안내: 올린 장수와 올리지 않은 장수. 한 장도 올리지 않았으면 없다', () => {
  assert.equal(uploadNotice(rowsOf()), null);
  const some = patchRow(patchRow(rowsOf(), 0, { status: 'done' }), 1, { status: 'done' });
  assert.equal(uploadNotice(some).text, '사진 2장을 올렸어요. 2장은 올리지 않았어요.');
  assert.equal(uploadNotice(some.slice(0, 2)).text, '사진 2장을 올렸어요.');
});
