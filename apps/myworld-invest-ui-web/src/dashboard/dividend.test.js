/* 받은 배당과 예상 연간 배당의 계산과 글. 값은 모두 지어낸 것이다 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  STOCK_PAGES_MAX, collectNote, dividendYears, expectedDividends, monthBars, noDividendText, readStockDividends, receivedCount, receivedText, stockDividendInfo, sumText,
} from './dividend.js';

const KRW = { currency: 'KRW', grossAmount: 1000, taxAmount: 150, netAmount: 850, count: 2 };
const USD = { currency: 'USD', grossAmount: 10, taxAmount: 1.5, netAmount: 8.5, count: 1 };

test('연도는 한국 시각의 올해부터 거꾸로 10년이다', () => {
  assert.deepEqual(dividendYears(Date.parse('2026-12-31T14:59:00Z')).slice(0, 2), [2026, 2025]);
  const years = dividendYears(Date.parse('2026-12-31T15:00:00Z'));
  assert.deepEqual([years[0], years.length], [2027, 10]);
});

test('원화 합을 모르면 0이 아니라 통화별로 적는다', () => {
  assert.equal(sumText({ currencies: [KRW, USD], netKrw: 12750 }), '12,750원');
  assert.equal(sumText({ currencies: [KRW, USD], netKrw: null }), '850원 + $8.50');
  assert.equal(sumText({ currencies: [KRW], grossKrw: null }, 'gross'), '1,000원');
  assert.equal(sumText({ currencies: [], netKrw: null }), '-');
  assert.equal(receivedCount({ currencies: [KRW, USD] }), 3);
  assert.equal(receivedCount(undefined), 0);
});

test('월별 막대는 가장 많은 달이 100이고, 받지 않은 달은 글이 없다', () => {
  const bars = monthBars([
    { month: 1, netKrw: 850, currencies: [KRW] }, { month: 2, netKrw: 0, currencies: [] }, { month: 3, netKrw: 425, currencies: [KRW] }, { month: 4, netKrw: null, currencies: [USD] },
  ]);
  assert.deepEqual(bars, [
    { month: 1, pct: 100, text: '850원' }, { month: 2, pct: 0, text: '' }, { month: 3, pct: 50, text: '425원' }, { month: 4, pct: 0, text: '$8.50' },
  ]);
});

test('예상 연간 배당은 주당 배당금이 있는 종목만 더하고, 환율이 없는 줄은 0으로 치지 않는다', () => {
  const row = (stockCode, dividendPerShare, annualDividendKrw) => ({ stockCode, stockName: `지어낸 ${stockCode}`, currency: 'KRW', dividendPerShare, annualDividendKrw });
  const rows = [row('A', 100, 1000), row('B', 0, 0), row('C', null, null), row('D', 2, null)];
  const all = expectedDividends(rows);
  assert.deepEqual([all.annual, all.unknown, all.knownZero, all.fxMissing], [1000, 1, true, true]);
  assert.deepEqual(all.stocks.map((s) => [s.name, s.annual]), [['지어낸 A', 1000], ['지어낸 D', null]]);
  assert.deepEqual(expectedDividends(undefined), { annual: null, stocks: [], unknown: 0, knownZero: false, fxMissing: false });
});

test('종목별 예상 배당: 여러 계좌의 같은 종목은 한 줄로 합치고, 하나라도 셈하지 못했으면 모른다', () => {
  const row = (stockCode, dividendPerShare, annualDividendKrw) => ({ stockCode, stockName: stockCode, currency: 'USD', dividendPerShare, annualDividendKrw });
  const { stocks } = expectedDividends([row('A', 1, 100), row('B', 1, 300), row('A', 1, 250), row('C', 1, 900), row('C', null, null)]);
  assert.deepEqual(stocks.map((s) => [s.name, s.annual]), [['A', 350], ['B', 300], ['C', null]]);
});

test('덜 모은 배당: 모으는 중과 실패를 알리고, 실패했으면 없다고 하지 않으며, 0건은 범위를 밝힌다', () => {
  assert.match(collectNote({ collecting: true, collectFailed: true }, 1), /모으는 중/);
  assert.match(collectNote({ collectFailed: true }, 1), /모으지 못했어요/);
  assert.equal(collectNote({ collecting: false, collectFailed: false }, 1), '');
  assert.equal(collectNote({ collectFailed: true }, 0), '');
  assert.match(noDividendText({ collecting: true }), /모으는 중/);
  assert.doesNotMatch(noDividendText({ collectFailed: true }), /배당이 없어요/);
  assert.equal(noDividendText({}, '2026년에 '), '2026년에 토스증권 계좌에서 받은 배당이 없어요.');
});

test('종목 상세: 직접 입력에 적은 배당금이 공개된 값보다 먼저이고, 다르면 수익률도 그 값으로 낸다', () => {
  const detail = { dividendPerShare: 100, dividendYield: 2 };
  assert.deepEqual(stockDividendInfo(null, detail), { perShare: 100, yieldRate: 2 });
  assert.deepEqual(stockDividendInfo({ dividendPerShare: 100, currentPrice: 1000 }, detail), { perShare: 100, yieldRate: 2 });
  assert.deepEqual(stockDividendInfo({ dividendPerShare: 50, currentPrice: 1000 }, detail), { perShare: 50, yieldRate: 5 });
  assert.deepEqual(stockDividendInfo({ dividendPerShare: 50, currentPrice: null }, null), { perShare: 50, yieldRate: null });
  assert.deepEqual(stockDividendInfo({ dividendPerShare: null }, null), { perShare: null, yieldRate: null });
});

test('한 종목의 배당은 끝까지 이어 읽고, 상한에 닿으면 일부라고 말한다', async () => {
  const asked = [];
  const api = (last) => ({ listDividends: async (query) => {
    asked.push(query);
    const page = asked.length;
    return { dividends: [{ id: `D${page}` }], hasNext: page < last, nextCursor: page < last ? `next-${page}` : null, collecting: page === 1, collectFailed: page === 2 };
  } });
  assert.deepEqual(await readStockDividends(api(2), '000001'), { items: [{ id: 'D1' }, { id: 'D2' }], collecting: true, collectFailed: true, partial: false });
  assert.deepEqual(asked, [{ stockCode: '000001', cursor: undefined }, { stockCode: '000001', cursor: 'next-1' }]);
  asked.length = 0;
  const many = await readStockDividends(api(Infinity), '000001');
  assert.deepEqual([many.items.length, many.partial], [STOCK_PAGES_MAX, true]);
});

test('받은 배당 합계는 취소된 것을 빼고 통화별로 적는다', () => {
  assert.equal(receivedText([
    { currency: 'KRW', netAmount: 850 }, { currency: 'KRW', netAmount: 150 }, { currency: 'KRW', netAmount: 999, cancelled: true }, { currency: 'USD', netAmount: 8.5 },
  ]), '1,000원 + $8.50');
  assert.equal(receivedText([{ currency: 'KRW', netAmount: 999, cancelled: true }]), '-');
});
