/* 없어진 배당 계획의 값을 직접 입력 창에 안내로만 보이기. 값은 모두 지어낸 것이다 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { DIVIDEND_KEY, oldDividendNote, yearlyPerShare } from './oldDividend.js';

const MINE = `${DIVIDEND_KEY}:user-a`;
const ROW = { id: 'ROW1', accountLabel: '지어낸 묶음', stockCode: '000001', currency: 'KRW', dividendPerShare: null };
const planned = (entry) => JSON.stringify({ '000001_MANUAL:지어낸 묶음': entry });

/* 읽기만 되는 저장소. 쓰거나 지우면 실패한다 */
const readOnly = (data) => ({
  getItem: (key) => data[key] ?? null,
  setItem: () => assert.fail('옛 값을 고치지 않는다'),
  removeItem: () => assert.fail('옛 값을 지우지 않는다'),
});
const noteOf = (value, row = ROW) => oldDividendNote(MINE, row, readOnly({ [MINE]: value }));

test('한 번 배당금과 지급 주기를 한 해의 합으로 셈한다. 주기가 없으면 옛 화면처럼 분기다', () => {
  for (const [frequency, yearly] of [['ANNUAL', '400'], ['SEMI', '800'], ['QUARTERLY', '1600'], ['MONTHLY', '4800'], [undefined, '1600']]) {
    assert.equal(yearlyPerShare({ dps: '400', frequency }), yearly, frequency);
  }
  assert.equal(yearlyPerShare({ dps: '0.1', frequency: 'MONTHLY' }), '1.2');
});

test('비었거나 0이거나 읽지 못하거나 새 칸이 받지 않는 값이면 null이다', () => {
  for (const bad of [undefined, null, '글자', {}, { dps: '' }, { dps: '0' }, { dps: '-1' }, { dps: '글자' }, { dps: '0.000000001', frequency: 'ANNUAL' }, { dps: '250000000000' }]) {
    assert.equal(yearlyPerShare(bad), null, JSON.stringify(bad));
  }
});

test('안내는 한 해로 셈한 값을 칸의 통화로 적는다', () => {
  const quarterly = planned({ dps: '400', frequency: 'QUARTERLY' });
  assert.equal(noteOf(quarterly), '예전에 이 브라우저에 적은 배당금은 한 해 1,600원이에요. 필요하면 다시 적어 주세요.');
  assert.equal(noteOf(planned({ dps: '0.35' }), { ...ROW, currency: 'USD' }), '예전에 이 브라우저에 적은 배당금은 한 해 1.4 USD예요. 필요하면 다시 적어 주세요.');
});

test('서버에 배당금이 있으면(0도 적은 값이다) 안내가 없다', () => {
  const value = planned({ dps: '400', frequency: 'ANNUAL' });
  for (const dividendPerShare of [0, 7]) assert.equal(noteOf(value, { ...ROW, dividendPerShare }), '');
});

test('다른 종목, 다른 묶음, 토스 계좌의 값과 깨진 값은 안내하지 않는다', () => {
  const value = planned({ dps: '400', frequency: 'ANNUAL' });
  assert.equal(noteOf(value, { ...ROW, stockCode: '000002' }), '');
  assert.equal(noteOf(value, { ...ROW, accountLabel: '다른 묶음' }), '');
  assert.equal(noteOf(JSON.stringify({ '000001_K1': { dps: '400' } })), '');
  for (const broken of ['{깨짐', 'null', '"글자"', '[]', planned(null), planned('글자'), planned({ dps: '0' })]) assert.equal(noteOf(broken), '', broken);
});

test('다른 사용자의 값과 사용자를 나누기 전의 옛 키는 읽지 않는다', () => {
  const value = planned({ dps: '400', frequency: 'ANNUAL' });
  const storage = readOnly({ [`${DIVIDEND_KEY}:user-b`]: value, [DIVIDEND_KEY]: value });
  assert.equal(oldDividendNote(MINE, ROW, storage), '');
  assert.equal(oldDividendNote(null, ROW, storage), '');
  assert.equal(oldDividendNote(MINE, null, readOnly({ [MINE]: value })), '');
});
