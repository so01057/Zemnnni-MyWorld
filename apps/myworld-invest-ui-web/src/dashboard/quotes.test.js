/* 시세로 다시 계산한 대시보드. 종목·계좌·금액은 모두 지어낸 것이고, 합계는 서버의 식대로 손으로 맞춘 값이다 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { applyQuotes, quoteKey } from './quotes.js';
import { parseQuote } from './streamEvents.js';

const row = (keyId, stockCode, currency, quantity, avgPrice, currentPrice, evaluationAmountKrw) => ({
  keyId, stockCode, stockName: `지어낸 ${stockCode}`, currency, quantity, avgPrice, currentPrice,
  evaluationAmount: currentPrice === null ? null : quantity * currentPrice, evaluationAmountKrw,
  profitAmount: currentPrice === null ? null : quantity * (currentPrice - avgPrice),
  profitRate: currentPrice === null ? null : ((currentPrice - avgPrice) / avgPrice) * 100, weight: 0,
});

/* 국내 A를 두 계좌에(10주, 5주), 해외 F를 하나(2주). 환율 1,000원 */
const BASE = {
  totalEvaluation: 350000, totalPurchase: 300000, totalProfit: 50000, totalProfitRate: 16.67,
  domesticEvaluationKrw: 150000, domesticPurchaseKrw: 140000, domesticProfitKrw: 10000, domesticProfitRate: 7.14,
  foreignEvaluationUsd: 200, foreignEvaluationKrw: 200000, foreignPurchaseKrw: 160000, foreignProfitKrw: 40000, foreignProfitRate: 25,
  usdKrwRate: 1000, manualFxMissing: false, realtime: true,
  positions: [row('K1', 'F', 'USD', 2, 80, 100, 200000), row('K1', 'A', 'KRW', 10, 9000, 10000, 100000), row('M', 'A', 'KRW', 5, 10000, 10000, 50000)],
  brokerAssets: [{ keyId: 'K1', evaluationAmount: 300000, weight: 85.71 }, { keyId: 'M', evaluationAmount: 50000, weight: 14.29 }],
};
const prices = (...quotes) => new Map(quotes.map(([currency, stockCode, price]) => [quoteKey({ currency, stockCode }), price]));
const at = (dashboard, keyId, stockCode) => dashboard.positions.find((p) => p.keyId === keyId && p.stockCode === stockCode);
const pick = (object, ...keys) => keys.map((key) => object[key]);

test('같은 종목은 계좌가 달라도 모두 새 현재가로 바뀌고, 수익은 계좌마다의 평균단가 기준이다', () => {
  const out = applyQuotes(BASE, prices(['KRW', 'A', 12000]));
  assert.deepEqual(pick(at(out, 'K1', 'A'), 'currentPrice', 'evaluationAmount', 'evaluationAmountKrw', 'profitAmount', 'profitRate'), [12000, 120000, 120000, 30000, 33.33]);
  assert.deepEqual(pick(at(out, 'M', 'A'), 'currentPrice', 'evaluationAmount', 'evaluationAmountKrw', 'profitAmount', 'profitRate'), [12000, 60000, 60000, 10000, 20]);
  assert.equal(at(out, 'K1', 'F').currentPrice, 100);
});

test('합계·비중·계좌별 자산도 다시 계산하고, 매입금액은 그대로다', () => {
  const out = applyQuotes(BASE, prices(['KRW', 'A', 12000]));
  assert.deepEqual(pick(out, 'totalEvaluation', 'totalPurchase', 'totalProfit', 'totalProfitRate'), [380000, 300000, 80000, 26.67]);
  assert.deepEqual(pick(out, 'domesticEvaluationKrw', 'domesticPurchaseKrw', 'domesticProfitKrw', 'domesticProfitRate'), [180000, 140000, 40000, 28.57]);
  assert.deepEqual(pick(out, 'foreignEvaluationKrw', 'foreignProfitKrw', 'foreignEvaluationUsd'), [200000, 40000, 200]);
  assert.deepEqual(out.positions.map((p) => p.weight), [52.63, 31.58, 15.79]);
  assert.deepEqual(out.brokerAssets.map((a) => [a.evaluationAmount, a.weight]), [[320000, 84.21], [60000, 15.79]]);
});

test('해외 종목은 달러로 다시 계산하고, 원화와 합계는 대시보드의 환율로 바꾼다', () => {
  const out = applyQuotes({ ...BASE, usdKrwRate: 1000.3 }, prices(['USD', 'F', 110.55]));
  assert.deepEqual(pick(at(out, 'K1', 'F'), 'evaluationAmount', 'evaluationAmountKrw', 'profitAmount', 'profitRate'), [221.1, 221166, 61.1, 38.19]);
  assert.deepEqual(pick(out, 'foreignEvaluationUsd', 'foreignEvaluationKrw', 'foreignPurchaseKrw', 'foreignProfitKrw', 'foreignProfitRate'), [221.1, 221166, 160000, 61166, 38.23]);
  assert.deepEqual(pick(out, 'totalEvaluation', 'totalProfit', 'domesticEvaluationKrw'), [371166, 71166, 150000]);
});

test('환율이 없으면 해외 줄의 달러 값만 바뀌고 원화와 합계는 그대로다', () => {
  for (const usdKrwRate of [null, 0]) {
    const base = {
      ...BASE, usdKrwRate, manualFxMissing: true, foreignEvaluationKrw: null, foreignProfitKrw: null, totalEvaluation: 150000,
      positions: [{ ...BASE.positions[0], evaluationAmountKrw: null }, ...BASE.positions.slice(1)],
    };
    const out = applyQuotes(base, prices(['USD', 'F', 110]));
    assert.deepEqual(pick(at(out, 'K1', 'F'), 'evaluationAmount', 'evaluationAmountKrw', 'profitAmount'), [220, null, 60]);
    assert.deepEqual(pick(out, 'totalEvaluation', 'foreignEvaluationKrw', 'foreignProfitKrw', 'foreignEvaluationUsd'), [150000, null, null, 220]);
  }
});

test('환율이 있어도 서버가 원화로 바꾸지 못해 합계에서 뺀 해외 줄은 합계에 넣지 않는다', () => {
  const base = { ...BASE, manualFxMissing: true, positions: [{ ...BASE.positions[0], evaluationAmountKrw: null }, ...BASE.positions.slice(1)] };
  const out = applyQuotes(base, prices(['USD', 'F', 110]));
  assert.equal(at(out, 'K1', 'F').evaluationAmountKrw, null);
  assert.equal(out.totalEvaluation, BASE.totalEvaluation);
});

test('시세가 없던 종목에 처음 값이 오면 매입금액까지 합계에 들어간다', () => {
  const base = { ...BASE, positions: [...BASE.positions, row('M', 'B', 'KRW', 4, 1000, null, null)] };
  const out = applyQuotes(base, prices(['KRW', 'B', 1500]));
  assert.deepEqual(pick(at(out, 'M', 'B'), 'evaluationAmount', 'evaluationAmountKrw', 'profitAmount', 'profitRate'), [6000, 6000, 2000, 50]);
  assert.deepEqual(pick(out, 'totalEvaluation', 'totalPurchase', 'totalProfit'), [356000, 304000, 52000]);
  assert.equal(out.brokerAssets[1].evaluationAmount, 56000);
});

test('평가금액이 뒤집히면 서버처럼 큰 순서로 다시 늘어놓는다(도넛이 앞에서부터 고른다)', () => {
  const out = applyQuotes(BASE, prices(['KRW', 'A', 50000]));
  assert.deepEqual(out.positions.map((p) => `${p.keyId}${p.stockCode}`), ['K1A', 'M' + 'A', 'K1F']);
});

test('통화가 다르거나 가지지 않은 종목의 시세는 버리고, 받은 대시보드를 바꾸지 않는다', () => {
  assert.equal(applyQuotes(BASE, prices(['USD', 'A', 1], ['KRW', 'F', 1], ['KRW', 'X', 1])), BASE);
  assert.equal(applyQuotes(null, prices(['KRW', 'A', 1])), null);
  const before = structuredClone(BASE);
  assert.notEqual(applyQuotes(BASE, prices(['KRW', 'A', 12000])), BASE);
  assert.deepEqual(BASE, before);
});

test('소수 주식의 계산에 부동소수 찌꺼기가 남지 않는다', () => {
  const base = { ...BASE, positions: [row('K1', 'A', 'KRW', 0.1, 3000, 3000, 300)] };
  const same = at(applyQuotes(base, prices(['KRW', 'A', 3000])), 'K1', 'A');
  assert.deepEqual(pick(same, 'evaluationAmount', 'profitAmount', 'profitRate'), [300, 0, 0]);
});

test('parseQuote: 현재가·코드·통화만 읽고, 쓸 수 없는 것은 null이다', () => {
  const raw = (extra) => JSON.stringify({ stockCode: 'A', currentPrice: 10, change: null, changeRate: null, currency: 'KRW', time: '', ...extra });
  assert.deepEqual(parseQuote(raw()), { stockCode: 'A', currentPrice: 10, currency: 'KRW' });
  for (const bad of ['', '{', 'null', '3', raw({ stockCode: '' }), raw({ currency: undefined }), raw({ currentPrice: 0 }), raw({ currentPrice: -1 }), raw({ currentPrice: null }), raw({ currentPrice: '10' })]) {
    assert.equal(parseQuote(bad), null, bad);
  }
});
