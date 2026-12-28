/* 대시보드와 시세가 섞여 올 때 화면에 넘기는 값과 횟수. 종목과 금액은 지어낸 것이고 시계는 손으로 돌린다 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { QUOTE_FLUSH_MS, QUOTE_HOLD_MS, createQuoteBoard } from './quoteBoard.js';

const dashboard = (currentPrice, extra = {}) => ({
  totalEvaluation: currentPrice * 10, totalPurchase: 1000, totalProfit: currentPrice * 10 - 1000, usdKrwRate: null,
  positions: [{ keyId: 'K1', stockCode: 'A', currency: 'KRW', quantity: 10, avgPrice: 100, currentPrice, evaluationAmount: currentPrice * 10, evaluationAmountKrw: currentPrice * 10 }],
  brokerAssets: [], ...extra,
});
const quote = (currentPrice, stockCode = 'A') => ({ stockCode, currentPrice, currency: 'KRW' });

function board() {
  let time = 0;
  let timer = null;
  const shown = [];
  const it = createQuoteBoard((d) => shown.push(d), {
    now: () => time,
    setTimer: (run, ms) => { timer = { run, at: time + ms }; return timer; },
    clearTimer: (id) => { if (timer === id) timer = null; },
  });
  return {
    ...it, shown,
    price: () => shown.at(-1).positions[0].currentPrice,
    total: () => shown.at(-1).totalEvaluation,
    pass(ms) {
      time += ms;
      if (timer && timer.at <= time) { const { run } = timer; timer = null; run(); }
    },
  };
}

test('시세가 몰려와도 250ms에 한 번만, 마지막 값으로 그린다', () => {
  const b = board();
  b.receiveDashboard(dashboard(100));
  for (let i = 1; i <= 10; i += 1) { b.receiveQuote(quote(100 + i)); b.pass(20); }
  assert.equal(b.shown.length, 1);
  b.pass(QUOTE_FLUSH_MS);
  assert.equal(QUOTE_FLUSH_MS, 250);
  assert.equal(b.shown.length, 2);
  assert.deepEqual([b.price(), b.total()], [110, 1100]);
  b.pass(60000);
  assert.equal(b.shown.length, 2);
});

test('같은 수집을 다시 보낸 대시보드는 새 시세를 덮지 않는다(값이 뒤로 가지 않는다)', () => {
  const b = board();
  b.receiveDashboard(dashboard(100));
  b.pass(4000);
  b.receiveQuote(quote(107));
  b.pass(1000);
  b.receiveDashboard(dashboard(100));
  assert.deepEqual([b.price(), b.total()], [107, 1070]);
});

test('서버의 현재가가 바뀐 대시보드가 오면 서버 값이 기준이고, 그 뒤에 온 시세는 다시 얹는다', () => {
  const b = board();
  b.receiveDashboard(dashboard(100));
  b.receiveQuote(quote(107));
  b.pass(1000);
  b.receiveDashboard(dashboard(103));
  assert.deepEqual([b.price(), b.shown.at(-1).quoted], [103, undefined]);
  b.receiveQuote(quote(104));
  b.pass(QUOTE_FLUSH_MS);
  b.receiveDashboard(dashboard(103));
  assert.equal(b.price(), 104);
});

test('서버의 수집 주기보다 오래된 시세는 서버 현재가가 그대로여도 물러난다', () => {
  const b = board();
  b.receiveDashboard(dashboard(100));
  b.receiveQuote(quote(107));
  b.pass(QUOTE_HOLD_MS - 1);
  b.receiveDashboard(dashboard(100));
  assert.equal(b.price(), 107);
  b.pass(1);
  b.receiveDashboard(dashboard(100));
  assert.equal(b.price(), 100);
});

test('시세를 얹어도 잔고·체결내역·전일 대비는 새 대시보드의 것이다', () => {
  const b = board();
  b.receiveDashboard(dashboard(100));
  b.receiveQuote(quote(107));
  const next = dashboard(100, { transactions: [{ id: 'T' }] });
  next.positions[0] = { ...next.positions[0], quantity: 20, priceChange: 3 };
  b.receiveDashboard(next);
  const [position] = b.shown.at(-1).positions;
  assert.deepEqual([position.quantity, position.evaluationAmount, position.priceChange], [20, 2140, 3]);
  assert.equal(b.shown.at(-1).transactions.length, 1);
});

test('가지지 않은 종목의 시세와 첫 대시보드보다 먼저 온 시세는 그리지 않는다', () => {
  const b = board();
  b.receiveQuote(quote(107));
  b.pass(QUOTE_FLUSH_MS);
  assert.equal(b.shown.length, 0);
  b.receiveDashboard(dashboard(100));
  b.receiveQuote(quote(5, 'X'));
  b.pass(QUOTE_FLUSH_MS);
  assert.equal(b.shown.length, 1);
  assert.equal(b.price(), 100);
});

test('스트림을 닫으면 미뤄 둔 그리기를 하지 않는다', () => {
  const b = board();
  b.receiveDashboard(dashboard(100));
  b.receiveQuote(quote(107));
  b.pause();
  b.pass(QUOTE_FLUSH_MS);
  assert.equal(b.shown.length, 1);
});
