/*
 * 대시보드와 시세가 섞여 올 때 화면에 넘기는 값, 순서, 횟수. 종목과 금액은 지어낸 것이고 시계는 손으로 돌린다.
 * 앞의 시험들은 시각이 없는 옛 서버의 값이고(HOLD 규칙), "시각:"으로 시작하는 시험부터 서버의 시각이 있다.
 */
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
  assert.deepEqual([b.price(), b.shown.at(-1).quoted], [103, false]);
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

/* 아래는 서버의 시각이 있는 값이다. 한 줄은 [keyId, 코드, 현재가, 읽은 시각(초), 수량]이고 합계는 서버처럼 줄에서 셈한다 */
const OPEN = { KR: { state: 'OPEN' }, US: { state: 'CLOSED' } };
function timed(rows, extra = {}) {
  const positions = rows.map(([keyId, stockCode, currentPrice, readAt, quantity = 10]) => ({
    keyId, stockCode, currency: 'KRW', quantity, avgPrice: 50, currentPrice, priceReadAt: readAt === null ? null : readAt * 1000,
    evaluationAmount: currentPrice === null ? null : currentPrice * quantity, evaluationAmountKrw: currentPrice === null ? null : currentPrice * quantity,
    profitAmount: currentPrice === null ? null : (currentPrice - 50) * quantity, profitRate: currentPrice === null ? null : currentPrice * 2 - 100, weight: 0,
  }));
  const sum = (field) => positions.reduce((total, p) => total + (p[field] ?? 0), 0);
  return {
    totalEvaluation: sum('evaluationAmountKrw'), totalPurchase: sum('evaluationAmountKrw') - sum('profitAmount'), totalProfit: sum('profitAmount'), totalProfitRate: 0,
    usdKrwRate: null, realtime: true, marketState: OPEN, positions, brokerAssets: [], ...extra,
  };
}
const quoteAt = (currentPrice, seconds, stockCode = 'A') => ({ ...quote(currentPrice, stockCode), receivedAt: seconds * 1000 });
const last = (b) => b.shown.at(-1);
const pricesOf = (d) => Object.fromEntries(d.positions.map((p) => [`${p.keyId}${p.stockCode}`, p.currentPrice]));
const orderOf = (d) => d.positions.map((p) => p.stockCode).join('');
function assertAddsUp(d) {
  assert.equal(d.totalEvaluation, d.positions.reduce((total, p) => total + (p.evaluationAmountKrw ?? 0), 0));
  assert.equal(d.totalProfit, d.positions.reduce((total, p) => total + (p.profitAmount ?? 0), 0));
  d.positions.filter((p) => p.currentPrice !== null).forEach((p) => assert.equal(p.evaluationAmount, p.currentPrice * p.quantity));
}

test('시각: 계좌 줄은 10초, 직접 입력 줄은 5초, 시세는 7초 것이면 두 줄 모두 10초의 값이고 뒤로 가지 않는다', () => {
  const b = board();
  b.receiveDashboard(timed([['K1', 'A', 100, 4], ['M', 'A', 99, 3, 5]]));
  assert.deepEqual(pricesOf(last(b)), { K1A: 100, MA: 100 });
  b.receiveQuote(quoteAt(107, 7));
  b.pass(QUOTE_FLUSH_MS);
  assert.deepEqual(pricesOf(last(b)), { K1A: 107, MA: 107 });
  assertAddsUp(last(b));
  b.receiveDashboard(timed([['K1', 'A', 110, 10], ['M', 'A', 104, 5, 5]]));
  assert.deepEqual(pricesOf(last(b)), { K1A: 110, MA: 110 });
  assert.equal(last(b).totalEvaluation, 1650);
  assertAddsUp(last(b));
  assert.equal(last(b).quoted, false);
});

test('시각: 시세가 서버 값과 같거나 뒤면 시세를, 앞이면 서버 값을 보인다. 시세가 올 때도 견준다', () => {
  const b = board();
  b.receiveDashboard(timed([['K1', 'A', 100, 10]]));
  b.receiveQuote(quoteAt(95, 9));
  b.pass(QUOTE_FLUSH_MS);
  assert.deepEqual([b.price(), last(b).quoted], [100, false]);
  b.receiveQuote(quoteAt(101, 10));
  b.pass(QUOTE_FLUSH_MS);
  assert.deepEqual([b.price(), last(b).quoted], [101, true]);
  b.receiveDashboard(timed([['K1', 'A', 98, 9]]));
  assert.equal(b.price(), 101);
});

test('시각: 마지막 값이 되풀이돼도, 서버 현재가가 달라도 새 시세는 15초를 넘겨 남는다', () => {
  const b = board();
  b.receiveDashboard(timed([['K1', 'A', 100, 1]]));
  b.receiveQuote(quoteAt(107, 5));
  b.pass(QUOTE_HOLD_MS * 4);
  b.receiveDashboard(timed([['K1', 'A', 100, 1]], { stale: true }));
  assert.equal(b.price(), 107);
  b.receiveDashboard(timed([['K1', 'A', 103, 4]]));
  assert.equal(b.price(), 107);
  b.receiveDashboard(timed([['K1', 'A', 90, 6]]));
  assert.equal(b.price(), 90);
});

test('시각: 쥐고 있던 것보다 옛 시세는 덮지 않는다', () => {
  const b = board();
  b.receiveDashboard(timed([['K1', 'A', 100, 1]]));
  b.receiveQuote(quoteAt(107, 5));
  b.receiveQuote(quoteAt(104, 4));
  b.pass(QUOTE_FLUSH_MS);
  assert.equal(b.price(), 107);
});

test('시각: 다시 읽은 값보다 옛 수집을 스트림이 다시 보내도 물러나지 않는다', () => {
  const b = board();
  b.receiveDashboard(timed([['K1', 'A', 100, 1]]));
  b.receiveDashboard(timed([['K1', 'A', 105, 8]]));
  b.receiveDashboard(timed([['K1', 'A', 100, 1]]));
  assert.equal(b.price(), 105);
  assertAddsUp(last(b));
});

test('시각: 시각이 없는 줄은 견주지 않고 가장 늦은 값을 따르며, 현재가가 없는 줄은 그 값으로 채운다', () => {
  const b = board();
  b.receiveDashboard(timed([['K1', 'A', 100, 10], ['K2', 'A', 90, null], ['M', 'A', null, null, 5]]));
  assert.deepEqual(pricesOf(last(b)), { K1A: 100, K2A: 100, MA: 100 });
  assert.equal(last(b).totalPurchase, 1250);
  assertAddsUp(last(b));
});

test('시각: 시세 없이 서버 값끼리 시각이 같으면 줄마다 제 값이고, 모든 줄에 시각이 없으면 서버 값 그대로다', () => {
  const b = board();
  b.receiveDashboard(timed([['K1', 'A', 100, 10], ['K2', 'A', 101, 10]]));
  assert.deepEqual(pricesOf(last(b)), { K1A: 100, K2A: 101 });
  b.receiveDashboard(timed([['K1', 'A', 90, null], ['K2', 'A', 91, null]]));
  assert.deepEqual(pricesOf(last(b)), { K1A: 90, K2A: 91 });
  b.receiveDashboard(timed([['K1', 'A', null, null]]));
  assert.equal(b.price(), null);
});

test('시각: 통화가 다르면 코드가 같아도 다른 종목이다', () => {
  const b = board();
  const d = timed([['K1', 'A', 100, 10], ['K2', 'A', 7, 5]]);
  d.positions[1].currency = 'USD';
  b.receiveDashboard(d);
  assert.deepEqual(pricesOf(last(b)), { K1A: 100, K2A: 7 });
});

test('순서: 시세와 5초마다 다시 오는 같은 수집으로는 자리가 그대로고, 새 수집에서만 다시 정한다', () => {
  const b = board();
  const first = () => timed([['K1', 'A', 100, 1], ['K1', 'B', 90, 1], ['K1', 'C', 80, 1]]);
  b.receiveDashboard(first());
  const { round } = last(b);
  for (let i = 0; i < 6; i += 1) {
    /* C가 가장 커졌다 작아졌다 한다 */
    b.receiveQuote(quoteAt(i % 2 ? 60 : 200, 2 + i * 5, 'C'));
    b.pass(QUOTE_FLUSH_MS);
    assert.equal(orderOf(last(b)), 'ABC');
    b.pass(5000);
    b.receiveDashboard(first());
    assert.deepEqual([orderOf(last(b)), last(b).round], ['ABC', round]);
    assertAddsUp(last(b));
  }
  b.receiveQuote(quoteAt(200, 40, 'C'));
  b.receiveDashboard(timed([['K1', 'A', 101, 31], ['K1', 'B', 90, 31], ['K1', 'C', 80, 31]]));
  assert.deepEqual([orderOf(last(b)), last(b).round], ['CAB', round + 1]);
});

test('실시간: realtime이 true이고 가진 종목의 시장이 열려 있고 이번 연결에서 시세를 받았을 때만이다', () => {
  const b = board();
  const live = () => last(b).quotesLive;
  const rows = [['K1', 'A', 100, 1], ['M', 'A', 99, 0]];
  b.receiveDashboard(timed(rows));
  assert.equal(live(), false);
  b.receiveQuote(quoteAt(107, 5));
  b.pass(QUOTE_FLUSH_MS);
  assert.equal(live(), true);
  for (const marketState of [undefined, null, { KR: { state: 'CLOSED' }, US: { state: 'OPEN' } }, { KR: { state: '지어낸 값' } }]) {
    b.receiveDashboard(timed(rows, { marketState }));
    assert.equal(live(), false, JSON.stringify(marketState));
  }
  b.receiveDashboard(timed(rows));
  assert.equal(live(), true);
  /* 서버의 시세 연결이 끊겼다 돌아오면 새 시세가 와야 다시 보인다. 값은 그대로다 */
  b.receiveDashboard(timed(rows, { realtime: false }));
  b.receiveDashboard(timed(rows));
  assert.deepEqual([live(), b.price()], [false, 107]);
  b.receiveQuote(quoteAt(108, 9));
  b.pass(QUOTE_FLUSH_MS);
  assert.equal(live(), true);
  b.reconnecting();
  assert.deepEqual([live(), b.price()], [false, 108]);
});

/*
 * verifier가 잰 조건을 가짜 시계로 90초 돌린다. 값은 체결마다 오르기만 한다. 서버는 15초마다 answerMs가 걸리는 요청으로 현재가를 읽고
 * (답의 한가운데 때의 값) 같은 시간이 걸리는 거래내역까지 받은 뒤 보내며, 5초마다 그 수집을 다시 보낸다. 체결은 바로 도착한다. 돌려주는 것은 현재가나 총 자산이 뒤로 간 횟수다.
 */
function backwards({ answerMs, gaps, offset, times }) {
  const trades = [];
  for (let at = offset, i = 0; at < 90000; at += gaps[i % gaps.length], i += 1) trades.push(at);
  const priceAt = (ms) => 100 + trades.filter((t) => t <= ms).length;
  const dashboardOf = (readAt) => {
    const d = timed([['K1', 'A', priceAt(readAt + answerMs / 2), readAt / 1000], ['M', 'A', priceAt(Math.max(readAt - 5000, 0)), Math.max(readAt - 5000, 0) / 1000, 5]]);
    if (!times) d.positions.forEach((p) => { p.priceReadAt = null; });
    return d;
  };
  const events = trades.map((at) => ({ at, quote: { ...quote(priceAt(at)), receivedAt: times ? at : null } }));
  for (let readAt = 0; readAt < 90000; readAt += 15000) {
    for (const again of [0, 5000, 10000]) events.push({ at: readAt + answerMs * 2 + again, dashboard: dashboardOf(readAt) });
  }
  events.sort((a, b) => a.at - b.at);

  const b = board();
  let clock = 0;
  for (const event of events) {
    b.pass(event.at - clock);
    clock = event.at;
    if (event.quote) b.receiveQuote(event.quote);
    else b.receiveDashboard(event.dashboard);
  }
  b.pass(QUOTE_FLUSH_MS);
  if (times) b.shown.forEach(assertAddsUp);
  return b.shown.slice(1).filter((d, i) => d.totalEvaluation < b.shown[i].totalEvaluation
    || d.positions[0].currentPrice < b.shown[i].positions[0].currentPrice).length;
}

for (const answerMs of [300, 1500]) {
  test(`시각: 증권사 답이 ${answerMs / 1000}초, 체결 간격이 5~8초일 때 90초 동안 값이 뒤로 가지 않는다`, () => {
    let without = 0;
    for (const gaps of [[7700, 7300], [5000, 8000, 6100], [6500, 5200, 7900, 7100]]) {
      for (let offset = 0; offset < 15000; offset += 100) {
        assert.equal(backwards({ answerMs, gaps, offset, times: true }), 0, `${gaps} ${offset}`);
        if (offset % 1000 === 200) without += backwards({ answerMs, gaps, offset, times: false });
      }
    }
    /* 같은 조건에서 시각을 빼면 뒤로 간다. 이 시험이 그 문제를 볼 수 있다는 뜻이다 */
    assert.ok(without > 0);
  });
}
