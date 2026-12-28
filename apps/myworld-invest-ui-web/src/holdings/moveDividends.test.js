/* 없어진 배당 계획의 값을 서버로 옮기기. 값은 모두 지어낸 것이다 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { DIVIDEND_KEY, DIVIDEND_MOVED_KEY, moveDividends, yearlyPerShare } from './moveDividends.js';

const MINE = `${DIVIDEND_KEY}:user-a`;
const MOVED = `${DIVIDEND_MOVED_KEY}:user-a`;
const KEYS = { valuesKey: MINE, movedKey: MOVED };
const OLD = JSON.stringify({ '000001_MANUAL:남의 묶음': { dps: '9', frequency: 'ANNUAL' } });
const manualRow = (over = {}) => ({
  id: 'ROW1', accountLabel: '지어낸 묶음', stockCode: '000001', stockName: '지어낸전자', currency: 'KRW',
  quantity: 3, quantityText: '3', avgPrice: 100, avgPriceText: '100', memo: '메모', dividendPerShare: null, dividendPerShareText: null, ...over,
});

function fakeStorage(initial) {
  const data = new Map(Object.entries(initial));
  return { data, getItem: (k) => data.get(k) ?? null, setItem: (k, v) => data.set(k, v), removeItem: (k) => data.delete(k) };
}
/* 서버처럼 줄을 들고, 보낸 칸만 바꾸고, 배당금은 비었을 때만 쓴다. fail(id, 차례)이 오류를 주면 던진다 */
function fakeServer(rows, fail = () => null) {
  const calls = [];
  return {
    rows, calls,
    listManualHoldings: async () => rows.map((row) => ({ ...row })),
    patchManualHolding: async (id, body) => {
      calls.push([id, body]);
      const err = fail(id, calls.length);
      if (err) throw err;
      const row = rows.find((r) => r.id === id);
      if (row.dividendPerShare === null) row.dividendPerShare = body.dividendPerShare;
    },
  };
}
const refused = (status) => Object.assign(new Error('지어낸 거절'), { status });
const planned = (labels, entry = { dps: '300', frequency: 'QUARTERLY' }) => JSON.stringify(Object.fromEntries(labels.map((label) => [`000001_MANUAL:${label}`, entry])));
const fill = (dividendPerShare) => ({ expectedStockCode: '000001', dividendPerShare, dividendOnlyIfEmpty: true });

test('한 번 배당금과 주기를 한 해의 주당 배당금으로 바꾼다', () => {
  assert.equal(yearlyPerShare({ dps: '300', frequency: 'QUARTERLY' }), '1200');
  assert.equal(yearlyPerShare({ dps: '0.1', frequency: 'MONTHLY' }), '1.2');
  assert.equal(yearlyPerShare({ dps: '10', frequency: 'ANNUAL' }), '10');
  for (const bad of [null, {}, { dps: '' }, { dps: '0' }, { dps: '글자' }, { dps: '250000000000' }]) assert.equal(yearlyPerShare(bad), null);
});

test('직접 입력 종목의 배당금 칸 하나만 보내고, 옛 값은 토스 종목의 것까지 통째로 남긴 채 표시를 적는다', async () => {
  const value = JSON.stringify({ '000001_MANUAL:지어낸 묶음': { dps: '300', frequency: 'QUARTERLY' }, FAKE_K1: { dps: '1', frequency: 'ANNUAL' } });
  const storage = fakeStorage({ [MINE]: value, [DIVIDEND_KEY]: OLD });
  const server = fakeServer([manualRow(), manualRow({ id: 'ROW2', accountLabel: '다른 묶음' })]);
  assert.equal(await moveDividends(KEYS, server, { storage }), 1);
  assert.deepEqual(server.calls, [['ROW1', fill('1200')]]);
  assert.deepEqual(Object.fromEntries(storage.data), { [MINE]: value, [DIVIDEND_KEY]: OLD, [MOVED]: 'Y' });
});

test('옮긴 뒤 사람이 비운 배당금은 다시 열어도 비어 있다', async () => {
  const storage = fakeStorage({ [MINE]: planned(['지어낸 묶음']) });
  const server = fakeServer([manualRow()]);
  await moveDividends(KEYS, server, { storage });
  server.rows[0].dividendPerShare = null;
  assert.equal(await moveDividends(KEYS, server, { storage }), 0);
  assert.equal(server.rows[0].dividendPerShare, null);
  assert.equal(server.calls.length, 1);
});

test('30줄을 옮기는 동안 사람이 고친 수량, 메모, 배당금이 남는다', async () => {
  const labels = Array.from({ length: 30 }, (_, i) => `묶음 ${i}`);
  const storage = fakeStorage({ [MINE]: planned(labels) });
  const rows = labels.map((label) => manualRow({ id: label, accountLabel: label }));
  const server = fakeServer(rows, (_, turn) => {
    if (turn === 5) Object.assign(rows[20], { quantity: 555, memo: '사람이 고침' });
    if (turn === 6) rows[21].dividendPerShare = '7';
    return null;
  });
  await moveDividends(KEYS, server, { storage });
  assert.deepEqual([rows[20].quantity, rows[20].memo, rows[20].dividendPerShare, rows[21].dividendPerShare], [555, '사람이 고침', '1200', '7']);
  assert.ok(server.calls.every(([, body]) => Object.keys(body).sort().join() === 'dividendOnlyIfEmpty,dividendPerShare,expectedStockCode'));
});

test('서버에 이미 적힌 배당금(0도)은 보내지 않는다', async () => {
  const storage = fakeStorage({ [MINE]: planned(['지어낸 묶음']) });
  const server = fakeServer([manualRow({ dividendPerShare: 0 })]);
  assert.equal(await moveDividends(KEYS, server, { storage }), 0);
  assert.deepEqual(server.calls, []);
  assert.equal(storage.data.get(MOVED), 'Y');
});

test('400, 404, 409는 그 줄만 건너뛰고 끝까지 간다', async () => {
  const labels = ['가', '나', '다', '라'];
  const storage = fakeStorage({ [MINE]: planned(labels) });
  const statuses = { 가: 400, 나: 404, 다: 409 };
  const server = fakeServer(labels.map((label) => manualRow({ id: label, accountLabel: label })), (id) => statuses[id] && refused(statuses[id]));
  assert.equal(await moveDividends(KEYS, server, { storage }), 1);
  assert.equal(server.rows[3].dividendPerShare, '1200');
  assert.equal(storage.data.get(MOVED), 'Y');
});

test('끊김, 401, 429, 5xx면 멈추고 표시 없이 남아 다음에 남은 줄을 이어서 옮긴다', async () => {
  for (const err of [new TypeError('끊김'), refused(401), refused(429), refused(500), refused(503)]) {
    const storage = fakeStorage({ [MINE]: planned(['가', '나']) });
    const server = fakeServer([manualRow({ id: '가', accountLabel: '가' }), manualRow({ id: '나', accountLabel: '나' })], (_, turn) => (turn === 2 ? err : null));
    await assert.rejects(moveDividends(KEYS, server, { storage }));
    assert.equal(storage.data.has(MOVED), false);
    assert.equal(await moveDividends(KEYS, server, { storage }), 1);
    assert.deepEqual(server.rows.map((row) => row.dividendPerShare), ['1200', '1200']);
    assert.equal(storage.data.get(MOVED), 'Y');
  }
});

test('목록을 읽지 못했거나 도중에 끊으면(사용자가 바뀜) 표시를 적지 않는다', async () => {
  const storage = fakeStorage({ [MINE]: planned(['지어낸 묶음']) });
  await assert.rejects(moveDividends(KEYS, { listManualHoldings: async () => null }, { storage }));
  const controller = new AbortController();
  const server = fakeServer([manualRow()], () => { controller.abort(); return refused(404); });
  await assert.rejects(moveDividends(KEYS, server, { storage, signal: controller.signal }));
  assert.deepEqual([...storage.data.keys()], [MINE]);
});

test('사용자를 모르거나 옛 값이 없으면 아무것도 부르거나 적지 않는다', async () => {
  assert.equal(await moveDividends({ valuesKey: null, movedKey: null }, null, { storage: fakeStorage({}) }), 0);
  const storage = fakeStorage({ [DIVIDEND_KEY]: OLD });
  assert.equal(await moveDividends(KEYS, null, { storage }), 0);
  assert.deepEqual([...storage.data], [[DIVIDEND_KEY, OLD]]);
});
