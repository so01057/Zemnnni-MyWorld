import { test } from 'node:test';
import assert from 'node:assert/strict';
import { BUSY_CODE, BUSY_WAIT_MS, TIMEOUT_MESSAGE, blockRows, patchRow, resultText, uploadNotice } from './albumUpload.js';
import { FULL_CODE, FULL_UPLOAD_MESSAGE } from './gifticon.js';
import { editRow, firstPartial, gifticonBody, gifticonOrder, makeGifticonRows, sendGifticon } from './gifticonUpload.js';

const file = (type = 'image/png') => new File(['x'], 'fake.png', { type });
const rowsOf = () => makeGifticonRows([file(), file('image/gif'), file()]);

test('이름과 만료일은 비어 있고, 올릴 수 없는 파일은 까닭을 달아 보내지 않는다', () => {
  const rows = rowsOf();
  assert.deepEqual(rows.map((r) => [r.title, r.expireDate, r.status]), [['', null, 'ready'], ['', null, 'invalid'], ['', null, 'ready']]);
  assert.deepEqual(gifticonOrder(rows).map((r) => r.id), [0, 2]);
});

test('본문에는 적은 것만 넣는다', () => {
  const [row] = rowsOf();
  assert.deepEqual([...gifticonBody({ ...row, title: '  ' }).keys()], ['uploadKey', 'file']);
  const body = gifticonBody({ ...row, title: ' 지어낸 커피 ', expireDate: '2026-12-31' });
  assert.deepEqual([body.get('title'), body.get('expireDate')], ['지어낸 커피', '2026-12-31']);
});

test('이름이나 만료일을 바꾸면 새 값, 보내는 것이 그대로면 같은 값이다', () => {
  const rows = rowsOf();
  assert.equal(new Set(rows.map((r) => r.uploadKey)).size, 3);
  const keyAfter = (values) => editRow(rows, 0, values)[0].uploadKey;
  assert.notEqual(keyAfter({ title: '지어낸 커피' }), rows[0].uploadKey);
  assert.notEqual(keyAfter({ expireDate: '2026-12-31', dateState: 'full' }), rows[0].uploadKey);
  assert.equal(keyAfter({ title: ' ' }), rows[0].uploadKey);
  assert.equal(keyAfter({ expireDate: null, dateState: 'partial' }), rows[0].uploadKey);
  assert.equal(editRow(rows, 0, { title: '지어낸 커피' })[2], rows[2]);
});

test('만료일을 덜 적은 줄이 있으면 그 줄을 알려 준다. 이미 올린 줄은 보지 않는다', () => {
  const rows = patchRow(rowsOf(), 2, { dateState: 'partial' });
  assert.equal(firstPartial(rows).id, 2);
  assert.equal(firstPartial(patchRow(rows, 2, { status: 'done' })), null);
});

const send = async (codes) => {
  const waits = [];
  let sent = 0;
  const result = await sendGifticon(async () => {
    const code = codes[sent++];
    if (code) throw Object.assign(new Error(`${code} 까닭`), { code, status: 409 });
  }, { wait: async (ms) => { waits.push(ms); }, isStopped: () => false, messageOf: (e) => e.message });
  return { result, waits };
};

test('한도에 닿으면 멈추고, 다른 실패는 멈추지 않는다', async () => {
  assert.deepEqual((await send([FULL_CODE])).result, { status: 'failed', message: '', halt: FULL_UPLOAD_MESSAGE });
  assert.deepEqual((await send(['PLAN049'])).result, { status: 'failed', message: 'PLAN049 까닭' });
  assert.deepEqual(await send([BUSY_CODE, null]), { result: { status: 'done', message: '' }, waits: [BUSY_WAIT_MS] });
});

test('시간 제한에 걸리면 사진과 같은 문구이고 다음 장은 보낸다', async () => {
  const result = await sendGifticon(async () => { throw Object.assign(new Error('fake'), { status: 408 }); }, { wait: async () => {}, isStopped: () => false, messageOf: (e) => e.message });
  assert.deepEqual(result, { status: 'failed', message: TIMEOUT_MESSAGE, timedOut: true });
});

test('한도에 닿은 뒤 남은 장은 올리지 못한 것으로 남는다', () => {
  const rows = blockRows(patchRow(patchRow(rowsOf(), 1, { status: 'done' }), 0, { status: 'failed', message: '' }), [2]);
  assert.deepEqual(rows.map((r) => r.status), ['failed', 'done', 'failed']);
  assert.equal(resultText(rows), '3장 중 1장 올렸어요. 2장은 올리지 못했어요.');
  assert.equal(uploadNotice(rows, '기프티콘').text, '기프티콘 1장을 올렸어요. 2장은 올리지 않았어요.');
});
