/**
 * @작성자 : zemnnni
 * @파일명 : quotes
 * @작성일 : 2026-12-28
 * @설명 : 실시간 시세(event:quote)의 현재가로 대시보드를 다시 계산한다. 화면 없이 돌 수 있는 순수 함수만 둔다.
 *        식과 반올림은 서버(myworld-invest internal/dashboard의 merge·sumManual)와 같다: 비율은 소수 둘째 자리,
 *        원화 환산은 원 단위 반올림. 매입금액은 시세로 바뀌지 않으므로 합계는 서버 값에 평가금액이 바뀐 만큼만 더한다.
 *        그래서 합계에서 빠진 종목(환율 없음)이나 서버만 아는 차이는 그대로 남는다.
 *        어느 현재가가 새것인지는 quoteBoard.js가 정한다.
 */
import { hasValue } from './positionDisplay.js';

const USD = 'USD';

/* 같은 코드라도 통화가 다르면 다른 종목이다. 통화가 다른 시세는 여기서 걸러진다 */
export const quoteKey = (item) => `${item.currency}|${item.stockCode}`;

/* 부동소수 찌꺼기를 뗀다(0.1주 × 1,000원이 100.00000000000001원이 되지 않게) */
const clean = (n) => Number(n.toFixed(6));
/* 0에서 먼 쪽으로 반올림(서버의 HALF_UP) */
const roundTo = (n, digits) => {
  const scaled = Number((Math.abs(n) * 10 ** digits).toFixed(6));
  return (Math.sign(n) * Math.round(scaled)) / 10 ** digits;
};
const percentOf = (part, whole) => (whole === 0 ? 0 : roundTo((part * 100) / whole, 2));
const num = (value) => (hasValue(value) ? Number(value) : 0);
/* 받지 못한 값(null)에는 더하지 않는다 */
const plus = (value, delta) => (hasValue(value) ? clean(Number(value) + delta) : value);

/* 이 줄의 현재가를 서버가 언제 읽었는가 { price, at }. 현재가가 없거나 0이거나 시각을 모르면 null이다 */
export function readOf(position) {
  if (!(num(position.currentPrice) > 0) || !Number.isFinite(position.priceReadAt)) return null;
  return { price: Number(position.currentPrice), at: position.priceReadAt };
}

/*
 * 합계가 쓰는 매입금액. 증권사가 준 매입금액은 수수료 등으로 수량 × 평균단가와 다를 수 있어 평가금액에서 손익을 뺀다.
 * 시세가 없던 줄은 뺄 것이 없으므로 수량 × 평균단가다.
 */
function purchaseOf(position, quantity) {
  if (hasValue(position.evaluationAmount) && hasValue(position.profitAmount)) {
    return clean(Number(position.evaluationAmount) - Number(position.profitAmount));
  }
  return hasValue(position.avgPrice) ? clean(quantity * Number(position.avgPrice)) : null;
}

/*
 * 한 줄을 새 현재가로 다시 계산한다. { position, evalKrw, purchaseKrw, evalUsd }이고 뒤의 셋은 합계에 더할 몫이다.
 * 원화로 바꾸지 못해 합계에서 빠져 있던 해외 종목은 원화 칸을 그대로 두고, 합계에도 넣지 않는다.
 */
function reprice(position, price, rate) {
  const foreign = position.currency === USD;
  const quantity = num(position.quantity);
  const evaluation = clean(quantity * price);
  const next = { ...position, currentPrice: price, evaluationAmount: evaluation };
  const purchase = purchaseOf(position, quantity);
  if (purchase !== null) {
    next.profitAmount = clean(evaluation - purchase);
    next.profitRate = purchase === 0 ? position.profitRate : percentOf(next.profitAmount, purchase);
  }

  /* 시세가 없던 줄은 어느 합계에도 없었다. 처음 값이 생기면 매입금액도 함께 들어간다 */
  const unpriced = !hasValue(position.currentPrice);
  const evalUsd = foreign ? evaluation - num(position.evaluationAmount) : 0;
  const convertible = !foreign || (rate > 0 && (unpriced || hasValue(position.evaluationAmountKrw)));
  if (!convertible) return { position: next, evalKrw: 0, purchaseKrw: 0, evalUsd };
  const toKrw = (amount) => (foreign ? roundTo(amount * rate, 0) : amount);
  next.evaluationAmountKrw = toKrw(evaluation);
  return {
    position: next,
    evalKrw: next.evaluationAmountKrw - num(position.evaluationAmountKrw),
    purchaseKrw: unpriced && purchase !== null ? toKrw(purchase) : 0,
    evalUsd,
  };
}

/* 평가·매입·손익·수익률 한 벌(총, 국내, 해외)에 바뀐 만큼을 더한다 */
function moved(dashboard, [evaluation, purchase, profit, rate], evalDelta, purchaseDelta) {
  if (evalDelta === 0 && purchaseDelta === 0) return {};
  const out = {
    [evaluation]: plus(dashboard[evaluation], evalDelta),
    [purchase]: plus(dashboard[purchase], purchaseDelta),
    [profit]: plus(dashboard[profit], evalDelta - purchaseDelta),
  };
  if (hasValue(out[profit]) && hasValue(out[purchase])) out[rate] = percentOf(out[profit], out[purchase]);
  return out;
}

const TOTAL = ['totalEvaluation', 'totalPurchase', 'totalProfit', 'totalProfitRate'];
const DOMESTIC = ['domesticEvaluationKrw', 'domesticPurchaseKrw', 'domesticProfitKrw', 'domesticProfitRate'];
const FOREIGN = ['foreignEvaluationKrw', 'foreignPurchaseKrw', 'foreignProfitKrw', 'foreignProfitRate'];

/*
 * 줄마다 priceOf(position)이 준 현재가를 얹은 새 대시보드. undefined를 준 줄은 서버 값 그대로 둔다. 받은 것은 바꾸지 않고,
 * 얹을 것이 없으면 받은 것을 그대로 돌려준다. 줄의 순서도 그대로다. 전일 대비는 시세에 없어 서버 값 그대로다.
 */
export function applyPrices(dashboard, priceOf) {
  const held = Array.isArray(dashboard?.positions) ? dashboard.positions : [];
  const prices = held.map(priceOf);
  if (prices.every((price) => price === undefined)) return dashboard;

  const rate = num(dashboard.usdKrwRate);
  const domestic = { evalKrw: 0, purchaseKrw: 0 };
  const foreign = { evalKrw: 0, purchaseKrw: 0 };
  let evalUsd = 0;
  const byAccount = new Map();
  const repriced = held.map((p, i) => {
    const price = prices[i];
    if (price === undefined) return p;
    const change = reprice(p, price, rate);
    const market = p.currency === USD ? foreign : domestic;
    market.evalKrw += change.evalKrw;
    market.purchaseKrw += change.purchaseKrw;
    evalUsd += change.evalUsd;
    byAccount.set(p.keyId, (byAccount.get(p.keyId) ?? 0) + change.evalKrw);
    return change.position;
  });

  const total = moved(dashboard, TOTAL, domestic.evalKrw + foreign.evalKrw, domestic.purchaseKrw + foreign.purchaseKrw);
  const whole = num(total.totalEvaluation ?? dashboard.totalEvaluation);
  const weigh = (amount) => percentOf(num(amount), whole);
  return {
    ...dashboard,
    ...total,
    ...moved(dashboard, DOMESTIC, domestic.evalKrw, domestic.purchaseKrw),
    ...moved(dashboard, FOREIGN, foreign.evalKrw, foreign.purchaseKrw),
    foreignEvaluationUsd: plus(dashboard.foreignEvaluationUsd, evalUsd),
    positions: repriced.map((p) => ({ ...p, weight: weigh(p.evaluationAmountKrw) })),
    brokerAssets: (dashboard.brokerAssets ?? []).map((asset) => {
      const evaluationAmount = plus(asset.evaluationAmount, byAccount.get(asset.keyId) ?? 0);
      return { ...asset, evaluationAmount, weight: weigh(evaluationAmount) };
    }),
  };
}
