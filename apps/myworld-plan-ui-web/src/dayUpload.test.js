import { test } from 'node:test';
import assert from 'node:assert/strict';
import { patchRow } from './albumUpload.js';
import { dayUploadText, failedRows, forCalendar, makeDayRows } from './dayUpload.js';

const file = (name, type = 'image/png') => ({ name, type, size: 10 });
const rowsOf = () => makeDayRows([file('a'), file('b'), file('c', 'image/gif')], 'CAL1');

test('여러 장은 서로 다른 값을 갖고, 같은 파일을 새로 골라도 새 값이다', () => {
  const [first, second] = [rowsOf(), rowsOf()];
  assert.equal(new Set([...first, ...second].map((r) => r.uploadKey)).size, 6);
  assert.deepEqual(first.map((r) => r.status), ['ready', 'ready', 'invalid']);
});

test('다시 시도: 같은 캘린더면 같은 값, 캘린더를 바꿨으면 다른 값이다', () => {
  const [row] = patchRow(rowsOf(), 0, { status: 'failed', message: '까닭' });
  assert.equal(forCalendar(row, 'CAL1').uploadKey, row.uploadKey);
  const moved = forCalendar(row, 'CAL2');
  assert.equal(moved.calendarId, 'CAL2');
  assert.notEqual(moved.uploadKey, row.uploadKey);
});

test('진행과 결과의 글: 다시 시도로 올라간 장은 실패에서 빠진다', () => {
  let rows = patchRow(patchRow(rowsOf(), 0, { status: 'done' }), 1, { status: 'failed', message: '까닭' });
  assert.equal(dayUploadText({ rows, progress: { at: 2, total: 3 } }), '올리는 중 2/3');
  assert.equal(dayUploadText({ rows, progress: null }), '1장을 올렸어요. 2장을 올리지 못했어요.');
  rows = patchRow(rows, 1, { status: 'done', message: '' });
  assert.equal(dayUploadText({ rows, progress: null }), '2장을 올렸어요. 1장을 올리지 못했어요.');
  assert.equal(dayUploadText({ rows: rows.slice(0, 2), progress: null }), '2/2장 올렸어요');
  assert.deepEqual(failedRows(rows).map((r) => r.id), [2]);
});

test('알 수 없는 장과 그만두어 보내지 않은 장을 따로 말한다. 다시 시도로 올라가도 보내지 않은 장은 남는다', () => {
  let rows = patchRow(patchRow(makeDayRows([file('a'), file('b')], 'CAL1'), 0, { status: 'failed', unknown: true }), 1, { status: 'skipped' });
  assert.equal(dayUploadText({ rows, progress: null }), '1장은 올라갔는지 알 수 없어요. 목록을 확인해 주세요. 1장은 올리지 않았어요.');
  assert.deepEqual(failedRows(rows).map((r) => r.id), [0]);
  rows = patchRow(rows, 0, { status: 'done', unknown: false });
  assert.equal(dayUploadText({ rows, progress: null }), '1장을 올렸어요. 1장은 올리지 않았어요.');
});

test('준비하는 중, 올리는 중, 보내기 전에 그만둔 글', () => {
  const rows = rowsOf();
  assert.equal(dayUploadText({ rows, progress: { at: 1, total: 3, preparing: true } }), '올릴 준비를 하고 있어요…');
  assert.equal(dayUploadText({ rows, progress: { at: 1, total: 3 } }), '올리는 중 1/3');
  assert.equal(dayUploadText({ rows, progress: null, cancelled: true }), '올린 사진이 없어요. 2장은 올리지 않았어요.', '올릴 수 없는 장은 세지 않는다');
  assert.equal(dayUploadText({ rows: rows.slice(0, 1), progress: null, cancelled: true }), '올린 사진이 없어요.');
});
