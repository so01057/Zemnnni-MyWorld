/* 요약 한 덩어리의 값. 모두 지어낸 것이다 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { dashboardSummary, rateText, stealthTotals } from './summary.js';

const FULL = {
  totalEvaluation: 3380000, totalProfit: -20000, totalProfitRate: -0.59,
  domesticEvaluationKrw: 2000000, foreignEvaluationKrw: 1380000, foreignEvaluationUsd: 1000, usdKrwRate: 1380,
};
const texts = (dashboard) => dashboardSummary(dashboard).parts.map((p) => `${p.label} ${p.text}`).join(' · ');

test('값이 다 있으면 합계와 "국내 · 해외(달러) · 환율" 한 줄', () => {
  const { total, profit, profitRate } = dashboardSummary(FULL);
  assert.deepEqual({ total, profit, profitRate }, { total: 3380000, profit: -20000, profitRate: -0.59 });
  assert.equal(texts(FULL), '국내 2,000,000원 · 해외 1,380,000원($1,000.00) · 환율 1,380원');
});

test('합계가 null이면 0이 아니라 값 없음이다. 0은 있는 값이다', () => {
  const { total, profit, profitRate } = dashboardSummary({ totalEvaluation: null, totalProfit: null });
  assert.deepEqual([total, profit, profitRate], [null, null, null]);
  assert.equal(dashboardSummary({ totalEvaluation: 0 }).total, 0);
  assert.equal(texts({}), '국내 - · 해외 - · 환율 -');
  assert.equal(texts(null), '국내 - · 해외 - · 환율 -');
});

test('환율이 없어 해외 종목이 빠졌으면 서버가 0이나 달러 금액을 줘도 해외는 "-"', () => {
  const missing = { ...FULL, manualFxMissing: true, usdKrwRate: null };
  assert.equal(texts({ ...missing, foreignEvaluationKrw: 0, foreignEvaluationUsd: 0 }), '국내 2,000,000원 · 해외 - · 환율 -');
  assert.equal(texts({ ...missing, foreignEvaluationKrw: null }), '국내 2,000,000원 · 해외 - · 환율 -');
  /* 표시 칸이 아직 없는 응답이어도 원화 값이 null이면 같다 */
  assert.equal(texts({ ...FULL, foreignEvaluationKrw: null }), '국내 2,000,000원 · 해외 - · 환율 1,380원');
});

test('달러 금액만 없으면 원화만 보인다', () => {
  assert.match(texts({ ...FULL, foreignEvaluationUsd: null }), /해외 1,380,000원 · /);
});

test('환율은 소수 둘째 자리까지, 0 이하와 null은 "-". 출처를 적지 않는다', () => {
  assert.equal(rateText(1380.456), '1,380.46원');
  assert.equal(rateText(0), '-');
  assert.equal(rateText(null), '-');
  assert.doesNotMatch(texts(FULL), /토스|결제/);
});

test('몰컴 모드: 값이 없으면 0이 아니라 "-", 해외분이 빠졌으면 짧은 말을 붙인다', () => {
  assert.deepEqual(stealthTotals(FULL), { total: '3,380,000원', profit: '-20,000원', rate: '-0.59%', note: '' });
  assert.deepEqual(stealthTotals({ totalEvaluation: null, manualFxMissing: true }), { total: '-', profit: '-', rate: '-', note: '※ 해외분 제외' });
  assert.deepEqual(stealthTotals(null), { total: '-', profit: '-', rate: '-', note: '' });
});
