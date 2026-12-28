/* 없어진 배당 계획의 값을 서버로 옮기기. 값은 모두 지어낸 것이다 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { DIVIDEND_KEY, moveDividends, yearlyPerShare } from './moveDividends.js';

const MINE = `${DIVIDEND_KEY}:user-a`;
const OLD = JSON.stringify({ '000001_MANUAL:남의 묶음': { dps: '9', frequency: 'ANNUAL' } });
const manualRow = (over = {}) => ({
  id: 'ROW1', accountLabel: '지어낸 묶음', stockCode: '000001', stockName: '지어낸전자', currency: 'KRW',
  quantity: 3, quantityText: '3', avgPrice: 100, avgPriceText: '100', memo: '메모', dividendPerShare: null, dividendPerShareText: null, ...over,
});

function fakeStorage(initial) {
  const data = new Map(Object.entries(initial));
  return { data, getItem: (k) => data.get(k) ?? null, setItem: (k, v) => data.set(k, v), removeItem: (k) => data.delete(k) };
}
function fakeApi(rows, update = async () => null) {
  const calls = [];
  return { calls, listManualHoldings: async () => rows, updateManualHolding: async (id, body) => { calls.push([id, body]); return update(); } };
}

test('한 번 배당금과 주기를 한 해의 주당 배당금으로 바꾼다', () => {
  assert.equal(yearlyPerShare({ dps: '300', frequency: 'QUARTERLY' }), '1200');
  assert.equal(yearlyPerShare({ dps: '0.1', frequency: 'MONTHLY' }), '1.2');
  assert.equal(yearlyPerShare({ dps: '10', frequency: 'ANNUAL' }), '10');
  for (const bad of [null, {}, { dps: '' }, { dps: '0' }, { dps: '글자' }]) assert.equal(yearlyPerShare(bad), null);
});

test('직접 입력 종목의 값만 줄 전체와 함께 옮기고 내 키를 지운다. 옛 공용 키는 건드리지 않는다', async () => {
  const storage = fakeStorage({
    [MINE]: JSON.stringify({ '000001_MANUAL:지어낸 묶음': { dps: '300', frequency: 'QUARTERLY' }, FAKE_K1: { dps: '1', frequency: 'ANNUAL' } }),
    [DIVIDEND_KEY]: OLD,
  });
  const api = fakeApi([manualRow(), manualRow({ id: 'ROW2', accountLabel: '다른 묶음' })]);
  assert.equal(await moveDividends(MINE, api, storage), 1);
  assert.deepEqual(api.calls, [['ROW1', { accountLabel: '지어낸 묶음', stockCode: '000001', quantity: '3', avgPrice: '100', dividendPerShare: '1200', memo: '메모' }]]);
  assert.deepEqual([...storage.data], [[DIVIDEND_KEY, OLD]]);
});

test('서버에 이미 적힌 배당금(0도)은 덮지 않는다', async () => {
  const storage = fakeStorage({ [MINE]: JSON.stringify({ '000001_MANUAL:지어낸 묶음': { dps: '300' } }) });
  const api = fakeApi([manualRow({ dividendPerShare: 0 })]);
  assert.equal(await moveDividends(MINE, api, storage), 0);
  assert.deepEqual(api.calls, []);
  assert.equal(storage.data.size, 0);
});

test('읽기나 쓰기가 실패하면 값이 남고, 사용자를 모르거나 값이 없으면 아무것도 부르지 않는다', async () => {
  const value = JSON.stringify({ '000001_MANUAL:지어낸 묶음': { dps: '300' } });
  const storage = fakeStorage({ [MINE]: value });
  await assert.rejects(moveDividends(MINE, fakeApi([manualRow()], async () => { throw new Error('끊김'); }), storage));
  await assert.rejects(moveDividends(MINE, fakeApi(null), storage));
  assert.equal(storage.data.get(MINE), value);
  assert.equal(await moveDividends(null, null, storage), 0);
  assert.equal(await moveDividends(MINE, null, fakeStorage({ [DIVIDEND_KEY]: OLD })), 0);
});
