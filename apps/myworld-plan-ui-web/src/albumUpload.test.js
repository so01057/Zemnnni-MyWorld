import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  BUSY_CODE, BUSY_MESSAGE, BUSY_WAIT_MS, SEND_LIMIT_MS, TIMEOUT_MESSAGE, makeRows, patchRow, resultText, sendOrder, sendPhoto, setAllDays, setDay,
  uploadBody, uploadNotice, blockRows, hasFailure, skipRows, stoppedWhileBusy, canSend, cancelledText, cancelRows, sendLabel,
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

test('여러 장은 서로 다른 값을 갖고, 같은 파일을 새로 골라도 새 값이다', () => {
  assert.equal(new Set([...rowsOf(), ...rowsOf()].map((r) => r.uploadKey)).size, 8);
});

test('날짜를 바꾸면 새 값, 같은 날짜로 두거나 실패만 했으면 같은 값이다', () => {
  const rows = rowsOf();
  assert.notEqual(setDay(rows, 0, '2030-01-01')[0].uploadKey, rows[0].uploadKey);
  assert.equal(setDay(rows, 0, '2030-01-01')[1].uploadKey, rows[1].uploadKey);
  assert.equal(setDay(rows, 1, TODAY)[1].uploadKey, rows[1].uploadKey);
  assert.equal(patchRow(rows, 0, { status: 'failed' })[0].uploadKey, rows[0].uploadKey);
  const all = setAllDays(patchRow(rows, 3, { status: 'done' }), '2026-12-25');
  assert.deepEqual(all.map((r, i) => r.uploadKey === rows[i].uploadKey), [true, false, true, true]);
});

test('본문에는 값을 파일보다 앞에 넣는다', () => {
  const body = uploadBody({ uploadKey: 'fake-key', file: new File(['x'], 'fake.png', { type: 'image/png' }) });
  assert.deepEqual([...body.keys()], ['uploadKey', 'file']);
  assert.equal(body.get('uploadKey'), 'fake-key');
});

/* answers: 요청마다 던질 오류 코드. null이면 성공 */
async function run(answers, isStopped = () => false) {
  const waits = [];
  let sent = 0;
  const result = await sendPhoto(async () => {
    const code = answers[sent++];
    if (code) throw Object.assign(new Error(`${code} 까닭`), { code, status: 400 });
  }, { wait: async (ms) => { waits.push(ms); }, isStopped, messageOf: (e) => e.message });
  return { result, sent, waits };
}

test('자리가 없으면 기다렸다가 같은 장을 두 번까지 다시 보낸다', async () => {
  assert.deepEqual(await run([BUSY_CODE, BUSY_CODE, null]), { result: { status: 'done', message: '' }, sent: 3, waits: [BUSY_WAIT_MS, BUSY_WAIT_MS] });
  assert.deepEqual(await run([BUSY_CODE, BUSY_CODE, BUSY_CODE, null]), { result: { status: 'failed', message: BUSY_MESSAGE }, sent: 3, waits: [BUSY_WAIT_MS, BUSY_WAIT_MS] });
});

/* 진짜 fetch처럼 끊기 전에는 답하지 않는다 */
const noAnswer = (signal) => new Promise((_, reject) => { signal.addEventListener('abort', () => reject(signal.reason)); });
const options = (isStopped = () => false) => ({ wait: async () => {}, isStopped, messageOf: (e) => e.message });
const settle = () => new Promise((resolve) => { setImmediate(resolve); });

test('답이 없으면 140초에 요청을 끊고 문구를 보인다. 그 전에는 기다린다', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  let signal;
  let result;
  sendPhoto((s) => { signal = s; return noAnswer(s); }, options()).then((r) => { result = r; });
  t.mock.timers.tick(SEND_LIMIT_MS - 1);
  await settle();
  assert.deepEqual([SEND_LIMIT_MS, signal.aborted, result], [140000, false, undefined]);
  t.mock.timers.tick(1);
  await settle();
  assert.equal(signal.aborted, true);
  assert.deepEqual(result, { status: 'failed', message: '연결이 느려 올리지 못했어요. 다시 시도해 주세요.', timedOut: true });
});

test('끊어도 답하지 않는 요청도 140초에 끝난다', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const sending = sendPhoto(() => new Promise(() => {}), options());
  t.mock.timers.tick(SEND_LIMIT_MS);
  assert.equal((await sending).message, TIMEOUT_MESSAGE);
});

test('올라간 뒤에는 140초가 지나도 끊지 않는다', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  let signal;
  assert.deepEqual(await sendPhoto(async (s) => { signal = s; }, options()), { status: 'done', message: '' });
  t.mock.timers.tick(SEND_LIMIT_MS);
  assert.equal(signal.aborted, false);
});

test('차례를 기다린 시간은 세지 않는다. 다시 보낼 때마다 140초를 새로 센다', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const signals = [];
  let result;
  sendPhoto((s) => {
    signals.push(s);
    return signals.length === 1 ? Promise.reject(Object.assign(new Error('fake'), { code: BUSY_CODE })) : noAnswer(s);
  }, { ...options(), wait: async () => { t.mock.timers.tick(SEND_LIMIT_MS * 2); } }).then((r) => { result = r; });
  await settle();
  t.mock.timers.tick(SEND_LIMIT_MS - 1);
  await settle();
  assert.deepEqual([signals.length, signals[1].aborted, result], [2, false, undefined]);
  t.mock.timers.tick(1);
  await settle();
  assert.equal(result.timedOut, true);
});

test('여러 장 가운데 한 장만 걸리면 그 장만 실패하고, 다시 시도의 값이 같다', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  let rows = rowsOf().filter((r) => r.status === 'ready');
  const sentKeys = [];
  const sendRow = async (row, send) => {
    const sending = sendPhoto((s) => { sentKeys.push(uploadBody({ ...row, file: new File(['x'], 'fake.png') }).get('uploadKey')); return send(s); }, options());
    await settle();
    t.mock.timers.tick(SEND_LIMIT_MS);
    const { timedOut, ...result } = await sending;
    rows = patchRow(rows, row.id, result);
  };
  for (const [i, row] of rows.entries()) await sendRow(row, i === 1 ? noAnswer : async () => {});
  assert.deepEqual(rows.map((r) => r.status), ['done', 'failed', 'done']);
  await sendRow(rows[1], async () => {});
  assert.deepEqual(rows.map((r) => r.status), ['done', 'done', 'done']);
  assert.equal(sentKeys[3], sentKeys[1]);
  assert.equal(new Set(sentKeys).size, 3);
});

test('사람이 그만둔 뒤 끊긴 장도 시간 초과로 끝난다. 저장됐을 수 있다는 것은 알린다', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const sending = sendPhoto(noAnswer, options(() => true));
  t.mock.timers.tick(SEND_LIMIT_MS);
  assert.deepEqual(await sending, { status: 'failed', message: TIMEOUT_MESSAGE, timedOut: true });
});

test('서버가 408로 답해도 같은 문구다', async () => {
  const send = async () => { throw Object.assign(new Error('서버가 준 글'), { status: 408, code: 'COMMON408' }); };
  assert.deepEqual(await sendPhoto(send, options()), { status: 'failed', message: TIMEOUT_MESSAGE, timedOut: true });
});

test('다른 실패는 스스로 다시 보내지 않는다', async () => {
  assert.deepEqual(await run([BUSY_CODE, 'PLAN049', null]), { result: { status: 'failed', message: 'PLAN049 까닭' }, sent: 2, waits: [BUSY_WAIT_MS] });
});

test('기다리는 사이 그만두면 다시 보내지 않고 보내지 않은 것으로 둔다', async () => {
  assert.deepEqual(await run([BUSY_CODE, null], () => true), { result: { status: 'ready', message: '', busy: true }, sent: 1, waits: [BUSY_WAIT_MS] });
});

test('끝난 뒤 남은 것이 있을 때의 글: 한 장도 올리지 못했으면 올린 장수를 말하지 않는다', () => {
  const failed = patchRow(rowsOf(), 0, { status: 'failed' });
  assert.equal(resultText(failed.slice(0, 1)), '1장을 올리지 못했어요.');
  assert.equal(resultText(patchRow(failed, 1, { status: 'done' })), '1장을 올렸어요. 2장을 올리지 못했어요.');
});

test('결과 줄은 올린 것, 올리지 못한 것, 알 수 없는 것, 보내지 않은 것을 있는 것만 차례로 센다', () => {
  const rows = makeRows([file('a'), file('b'), file('c'), file('d'), file('e')], [], TODAY);
  const mixed = [
    { status: 'done' }, { status: 'done' }, { status: 'failed' }, { status: 'failed', unknown: true }, { status: 'skipped' },
  ].reduce((all, patch, id) => patchRow(all, id, patch), rows);
  assert.equal(resultText(mixed), '2장을 올렸어요. 1장을 올리지 못했어요. 1장은 올라갔는지 알 수 없어요. 목록을 확인해 주세요. 1장은 올리지 않았어요.');
  assert.equal(resultText([mixed[3]]), '1장은 올라갔는지 알 수 없어요. 목록을 확인해 주세요.');
  assert.equal(uploadNotice(mixed).text, '사진 2장을 올렸어요. 1장은 올라갔는지 알 수 없어요. 목록을 확인해 주세요. 2장은 올리지 않았어요.');
});

test('그만둔 뒤: 보내지 않은 장은 다시 시도에 섞이지 않고, 실패나 알 수 없는 장이 있을 때만 창이 남는다', () => {
  const rows = makeRows([file('a'), file('b'), file('c')], [], TODAY);
  const after = (patch) => skipRows(patchRow(rows, 0, patch));
  assert.equal(hasFailure(after({ status: 'done' })), false, '마지막 장이 올라갔다');
  assert.equal(hasFailure(after({ status: 'failed' })), true, '마지막 장이 실패했다');
  assert.equal(hasFailure(after({ status: 'failed', unknown: true })), true, '마지막 장을 알 수 없다');
  assert.equal(hasFailure(skipRows(rows)), false, '남은 장이 모두 보내지 않은 것이다');
  assert.deepEqual(after({ status: 'failed' }).map((r) => r.status), ['failed', 'skipped', 'skipped']);
  assert.deepEqual(sendOrder(after({ status: 'failed', unknown: true })).map((r) => r.id), [0]);
  assert.deepEqual(after({ status: 'failed' }).filter(canSend).map((r) => r.id), [0]);
});

test('남은 장을 막아도 전에 알 수 없게 끝난 장은 그 글을 둔다', () => {
  const rows = patchRow(makeRows([file('a'), file('b')], [], TODAY), 0, { status: 'failed', unknown: true, message: '까닭' });
  assert.deepEqual(blockRows(rows, [0, 1]).map((r) => [r.status, r.message]), [['failed', '까닭'], ['failed', '']]);
});

test('자리를 기다리다 그만둔 장은 실패로, 시간을 넘긴 장은 그만두었어도 시간 초과로 끝난다', async () => {
  const busy = await sendPhoto(async () => { throw Object.assign(new Error('fake'), { status: 503, code: BUSY_CODE }); }, { wait: async () => {}, isStopped: () => true, messageOf: (e) => e.message });
  assert.deepEqual(stoppedWhileBusy(busy), { status: 'failed', message: BUSY_MESSAGE });
  const slow = await sendPhoto(async () => { throw Object.assign(new Error('fake'), { status: 408 }); }, { wait: async () => {}, isStopped: () => true, messageOf: (e) => e.message });
  assert.deepEqual([slow.status, slow.message], ['failed', TIMEOUT_MESSAGE]);
});

test('창을 닫은 뒤의 안내: 올린 장수와 올리지 않은 장수. 한 장도 올리지 않았으면 없다', () => {
  assert.equal(uploadNotice(rowsOf()), null);
  const some = patchRow(patchRow(rowsOf(), 0, { status: 'done' }), 1, { status: 'done' });
  assert.equal(uploadNotice(some).text, '사진 2장을 올렸어요. 2장은 올리지 않았어요.');
  assert.equal(uploadNotice(some.slice(0, 2)).text, '사진 2장을 올렸어요.');
});

test('한 장도 보내기 전에 그만둔 글: 한 장이면 올린 것이 없다는 말만 한다', () => {
  assert.equal(cancelledText(rowsOf()), '올린 사진이 없어요. 3장은 올리지 않았어요.');
  assert.equal(cancelledText(rowsOf().slice(0, 1)), '올린 사진이 없어요.');
});

test('다음 날짜의 목록을 읽는 동안 그만둔 글: 올린 수와 올리지 않은 수를 함께 적고, 남은 장은 다시 올릴 수 있다', () => {
  const rows = patchRow(rowsOf().filter((r) => r.status === 'ready'), 0, { status: 'done' });
  assert.equal(cancelledText(rows), '1장을 올렸어요. 2장은 올리지 않았어요.');
  assert.deepEqual([sendLabel(cancelRows(rows), true), sendOrder(cancelRows(rows)).length], ['고른 2장 올리기', 2]);
});

test('단추의 장 수는 누르면 나갈 장 수다. 실패와 그만둠이 섞이면 실패한 장만 센다', () => {
  const rows = rowsOf();
  assert.equal(sendLabel(rows, false), '올리기');
  assert.equal(sendLabel(rows, true), '고른 3장 올리기', '올릴 수 없는 장은 세지 않는다');
  const mixed = cancelRows(patchRow(rows.filter((r) => r.status === 'ready'), 0, { status: 'failed' }));
  assert.equal(cancelledText(mixed), '1장을 올리지 못했어요. 2장은 올리지 않았어요.');
  assert.deepEqual([sendLabel(mixed, true), sendOrder(mixed).length], ['실패한 1장 다시 시도', 1]);
});

test('올라갔는지 알 수 없는 장이 섞이면 단추에서 실패했다고 하지 않는다. 나갈 장 수는 같다', () => {
  const failed = rowsOf().filter((r) => r.status === 'ready').map((r) => ({ ...r, status: 'failed' }));
  assert.equal(sendLabel(failed, false), '실패한 3장 다시 시도');
  const mixed = patchRow(failed, 0, { unknown: true });
  assert.deepEqual([sendLabel(mixed, false), sendOrder(mixed).length], ['3장 다시 시도', 3]);
  assert.equal(sendLabel(mixed.map((r) => ({ ...r, unknown: true })), false), '3장 다시 시도');
  assert.equal(sendLabel(patchRow(mixed, 0, { status: 'done' }), false), '실패한 2장 다시 시도');
});

test('날짜를 바꾼 장은 앞서 읽지 못한 목록으로 가리지 않는다', () => {
  const rows = patchRow(rowsOf(), 0, { status: 'failed', unknown: true, unread: 'fake-list' });
  assert.equal(setDay(rows, 0, '2030-01-01')[0].unread, null);
  assert.equal(setDay(rows, 0, rows[0].day)[0].unread, 'fake-list');
});
