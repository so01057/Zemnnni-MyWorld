/*
 * 거래내역·배당·지수 줄이 그리는 모양과 "더 보기"의 움직임. 실제 컴포넌트를 esbuild로 묶어 돌린다. 값은 모두 지어낸 것이다.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';
import { elementsIn, mountHooks, textOf } from '../../../myworld-ui-common/src/testing/mountHooks.js';

const here = dirname(fileURLToPath(import.meta.url));
/* 앱과 공통 UI가 저마다 다른 react를 찾지 않게 한 벌로 묶는다(vite의 dedupe와 같다) */
const reactDir = dirname(createRequire(import.meta.url).resolve('react/package.json'));

let loaded;
const load = () => (loaded ??= bundle());

async function bundle() {
  const out = await build({
    stdin: {
      contents: `
        import * as React from 'react';
        import { renderToStaticMarkup } from 'react-dom/server';
        import { TransactionPages, TransactionTable } from './Transactions.jsx';
        import DividendTab, { ExpectedDividend, ReceivedDividends } from './DividendTab.jsx';
        import StockDividends, { ReceivedOfStock } from './StockDividends.jsx';
        import MarketStrip, { INDICATORS_EVERY_MS, MarketLine } from './MarketStrip.jsx';
        import { COLLECTING_RETRIES, COLLECTING_RETRY_MS, useDividendSummary } from './useDividendSummary.js';
        import { NO_ANSWER_TEXT, READ_LIMIT_MS } from '../common/timeLimit.js';
        export { React, TransactionPages, TransactionTable, DividendTab, ExpectedDividend, ReceivedDividends, ReceivedOfStock, MarketLine, StockDividends, MarketStrip, INDICATORS_EVERY_MS,
          COLLECTING_RETRIES, COLLECTING_RETRY_MS, useDividendSummary, NO_ANSWER_TEXT, READ_LIMIT_MS };
        export const draw = (type, props) => renderToStaticMarkup(React.createElement(type, props));
      `,
      resolveDir: here,
      loader: 'jsx',
    },
    bundle: true, write: false, format: 'esm', platform: 'browser', jsx: 'automatic', logLevel: 'silent',
    alias: { react: reactDir },
    loader: { '.js': 'jsx', '.css': 'empty', '.svg': 'empty', '.png': 'empty' },
    define: { 'import.meta.env': '{}', 'process.env.NODE_ENV': '"production"' },
  });
  const dir = mkdtempSync(join(tmpdir(), 'invest-tabs-'));
  try {
    const file = join(dir, 'bundle.mjs');
    writeFileSync(file, out.outputFiles[0].text);
    return await import(pathToFileURL(file).href);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

const BUY = { type: 'BUY', tradeType: 'BUY', tradeDate: '2026-01-05', stockName: '지어낸전자', stockCode: '000001', currency: 'KRW', quantityExact: '0.5', price: 100, amount: 50, brokerCode: 'TOSS', accountNickname: '지어낸 계좌' };

test('거래내역 표: 내용이 같은 두 줄을 다 그리고 배당을 매도로 적지 않는다', async () => {
  const { draw, TransactionTable } = await load();
  const html = draw(TransactionTable, { rows: [BUY, BUY, { ...BUY, type: 'DIVIDEND', tradeType: null, flow: 'IN', cancelled: true, transactionTime: '2026-01-05T00:05:00Z' }] });
  assert.equal(html.match(/class="trade-badge buy">매수</g)?.length, 2);
  assert.match(html, /class="trade-badge other">배당<\/span><span class="trade-pending">취소</);
  assert.match(html, /09:05/);
  assert.doesNotMatch(html, /매도|NaN|undefined|null/);
});

/* 서버의 답을 차례로 준다. Error면 실패다 */
function pagesApi(answers) {
  const asked = [];
  return { asked, listTransactions: async (query) => {
    asked.push(query);
    const answer = answers[asked.length - 1];
    if (answer instanceof Error) throw answer;
    return answer;
  } };
}
async function mountPages(api) {
  const { React, TransactionPages } = await load();
  let said = '';
  const view = mountHooks(React, () => TransactionPages({ investApi: api, types: '', onSay: (text) => { said = text; } }));
  await view.settle();
  const all = () => elementsIn(view.result);
  return {
    rows: () => all().find((el) => el.type?.name === 'TransactionTable')?.props.rows.length ?? 0,
    button: () => all().filter((el) => el.type === 'button').at(-1),
    buttons: () => all().filter((el) => el.type === 'button').map(textOf),
    failed: () => all().find((el) => el.type?.name === 'FailedBrokersNotice').props.failedBrokers.map((f) => f.accountNickname),
    said: () => said,
    text: () => textOf(view.result),
    press: async (at = -1) => { all().filter((el) => el.type === 'button').at(at).props.onClick(); await view.settle(); },
  };
}
const page = (count, nextCursor) => ({ transactions: Array.from({ length: count }, () => BUY), nextCursor, hasNext: nextCursor !== null });

test('더 보기: 이어 붙이고, 끝나면 버튼이 사라지며, 실패하면 있던 줄을 두고 같은 자리부터 다시 한다', async () => {
  const api = pagesApi([page(2, 'c1'), new Error('끊김'), page(1, null)]);
  const pages = await mountPages(api);
  assert.deepEqual([pages.rows(), textOf(pages.button())], [2, '더 보기']);
  await pages.press();
  assert.deepEqual([pages.rows(), textOf(pages.button())], [2, '다시 시도']);
  await pages.press();
  assert.equal(pages.rows(), 3);
  assert.equal(pages.button(), undefined);
  assert.equal(pages.said(), '1건을 더 불러왔어요');
  assert.match(pages.text(), /모두 불러왔어요/);
  assert.deepEqual(api.asked, [{ types: undefined }, { cursor: 'c1' }, { cursor: 'c1' }]);
});

test('cursor를 서버가 못 읽으면(INV021) 처음부터 다시 읽는다', async () => {
  const api = pagesApi([page(2, 'c1'), Object.assign(new Error('cursor'), { code: 'INV021' }), page(1, null)]);
  const pages = await mountPages(api);
  await pages.press();
  assert.equal(pages.rows(), 1);
  assert.deepEqual(api.asked.at(-1), { types: undefined });
  assert.equal(pages.said(), '처음부터 다시 읽어 거래 1건을 불러왔어요');
});

test('거래가 없으면 없다고, 첫 쪽부터 실패하면 오류와 다시 시도가 보인다', async () => {
  assert.match((await mountPages(pagesApi([page(0, null)]))).text(), /거래내역이 없어요/);
  const failed = await mountPages(pagesApi([new Error('끊김'), page(1, null)]));
  assert.doesNotMatch(failed.text(), /거래내역이 없어요/);
  await failed.press();
  assert.equal(failed.rows(), 1);
});

test('서버가 줄 없는 쪽을 이어서 주면 몇 쪽만 읽고 멈춰 "더 보기"로 이어 가고, 자리는 늘 앞으로 간다', async () => {
  const api = pagesApi([page(0, 'c1'), page(0, 'c2'), page(0, 'c3'), page(0, 'c4'), page(2, 'c5'), page(0, 'c6'), page(0, 'c7'), page(0, 'c8'), page(0, null)]);
  const pages = await mountPages(api);
  assert.deepEqual([api.asked.length, pages.rows(), pages.buttons()], [3, 0, ['더 보기']]);
  assert.match(pages.text(), /아직 찾은 거래가 없어요/);
  assert.doesNotMatch(pages.text(), /거래내역이 없어요|모두 불러왔어요/);
  await pages.press();
  assert.deepEqual([api.asked.length, pages.rows(), pages.buttons()], [5, 2, ['더 보기']]);
  /* 줄이 있는 뒤의 빈 쪽: 있던 줄을 두고 버튼이 남는다 */
  await pages.press();
  assert.deepEqual([api.asked.length, pages.rows(), pages.buttons()], [8, 2, ['더 보기']]);
  await pages.press();
  assert.deepEqual([pages.rows(), pages.buttons()], [2, []]);
  assert.match(pages.text(), /모두 불러왔어요/);
  assert.deepEqual(api.asked, [{ types: undefined }, ...['c1', 'c2', 'c3', 'c4', 'c5', 'c6', 'c7', 'c8'].map((cursor) => ({ cursor }))]);
});

test('빈 쪽을 이어 읽다가 실패하면(INV023) 멈추고 오류를 보이며, 다시 시도하면 이어 간다', async () => {
  const down = Object.assign(new Error('지어낸 증권사 실패'), { status: 503, code: 'INV023' });
  const api = pagesApi([page(2, 'c1'), page(0, 'c2'), down, page(0, 'c2'), page(1, null)]);
  const pages = await mountPages(api);
  await pages.press();
  assert.deepEqual([api.asked.length, pages.rows(), pages.buttons()], [3, 2, ['다시 시도']]);
  assert.match(pages.text(), /지어낸 증권사 실패/);
  await pages.press();
  assert.deepEqual([api.asked.length, pages.rows(), pages.buttons()], [5, 3, []]);
});

const DOWN = [{ keyId: 'K2', accountNickname: '지어낸 둘째 계좌', brokerCode: 'TOSS', reason: 'API_FAILED', message: '지어낸 실패 안내' }];
const partly = (count, nextCursor) => ({ ...page(count, nextCursor), failedBrokers: DOWN });

test('계좌 하나만 읽지 못하면 나머지 줄과 알림이 함께 보이고, 이어 읽어도 알림이 남으며, 다시 시도로 돌아온다', async () => {
  const api = pagesApi([partly(2, 'c1'), { ...page(1, null), failedBrokers: [] }, new Error('끊김'), { ...page(5, null), failedBrokers: [] }]);
  const pages = await mountPages(api);
  assert.deepEqual([pages.rows(), pages.failed(), pages.buttons()], [2, ['지어낸 둘째 계좌'], ['다시 시도', '더 보기']]);
  assert.match(pages.said(), /거래 2건.*읽지 못한 계좌 1개의 거래는 빠졌어요/);
  await pages.press();
  assert.deepEqual([pages.rows(), pages.failed(), pages.buttons()], [3, ['지어낸 둘째 계좌'], ['다시 시도']]);
  assert.match(pages.text(), /읽지 못한 계좌 1개의 거래는 빠졌어요/);
  assert.doesNotMatch(pages.text(), /모두 불러왔어요/);
  /* 다시 읽기가 실패하면 있던 줄과 알림이 남는다. 다음에도 처음부터 읽고, 있던 줄 뒤에 붙이지 않는다 */
  await pages.press(0);
  assert.deepEqual([pages.rows(), pages.failed(), pages.buttons()], [3, ['지어낸 둘째 계좌'], ['다시 시도']]);
  assert.match(pages.text(), /끊김/);
  await pages.press(0);
  assert.deepEqual([pages.rows(), pages.failed(), pages.buttons()], [5, [], []]);
  assert.match(pages.text(), /모두 불러왔어요/);
  assert.deepEqual(api.asked, [{ types: undefined }, { cursor: 'c1' }, { types: undefined }, { types: undefined }]);
});

test('읽지 못한 계좌가 있으면 0건이어도 없다고 하지 않고, 다시 읽는 동안 있던 것이 그대로 있다', async () => {
  let answer;
  const api = { listTransactions: async () => (answer ? new Promise((resolve) => { answer = resolve; }) : partly(0, null)) };
  const pages = await mountPages(api);
  assert.match(pages.text(), /읽은 계좌에서는 찾은 거래가 없어요/);
  assert.doesNotMatch(pages.text(), /거래내역이 없어요/);
  answer = () => {};
  await pages.press(0);
  assert.deepEqual([pages.failed(), pages.buttons()], [['지어낸 둘째 계좌'], ['불러오는 중…']]);
});

test('처음부터 다시 읽다가 실패한 뒤의 다시 시도는 있던 줄 뒤에 붙이지 않는다', async () => {
  const pages = await mountPages(pagesApi([page(2, 'c1'), Object.assign(new Error('cursor'), { code: 'INV021' }), new Error('끊김'), page(4, null)]));
  await pages.press();
  assert.deepEqual([pages.rows(), pages.buttons()], [2, ['다시 시도']]);
  await pages.press();
  assert.equal(pages.rows(), 4);
});

const sum = (netAmount, count = 1) => ({ currencies: netAmount ? [{ currency: 'USD', grossAmount: netAmount, taxAmount: 0, netAmount, count }] : [], grossKrw: netAmount * 1000, taxKrw: 0, netKrw: netAmount * 1000 });
const SUMMARY = {
  year: 2026, total: sum(3, 2), months: Array.from({ length: 12 }, (_, i) => ({ month: i + 1, ...sum(i === 0 ? 3 : 0, 2) })),
  stocks: [{ stockCode: 'FAKE', stockName: 'Fake Corp', ...sum(3, 2) }], fxNote: '지금 환율로 바꾼 값이에요.', fxMissing: false, collecting: false,
};

test('받은 배당: 월별은 행 머리가 있는 표이고, 해외가 있으면 지금 환율로 바꿨음을 알린다', async () => {
  const { draw, ReceivedDividends } = await load();
  const html = draw(ReceivedDividends, { summary: SUMMARY, hasTossKey: true });
  assert.match(html, /2026년 받은 배당 \(세후\)<\/h3><p class="dividend-value">3,000원/);
  assert.match(html, /지금 환율로 바꾼 값이에요\./);
  assert.equal(html.match(/<th scope="row">\d+월<\/th>/g)?.length, 12);
  assert.equal(html.match(/>없음</g)?.length, 11);
  assert.match(html, /<th scope="row">Fake Corp<\/th><td>3,000원<div class="cell-sub">2회<\/div><\/td>/);
});

test('받은 배당이 없으면 안내하고, 토스 키가 없으면 등록하라고 한다', async () => {
  const { draw, ReceivedDividends } = await load();
  const empty = { ...SUMMARY, total: sum(0) };
  assert.match(draw(ReceivedDividends, { summary: empty, hasTossKey: false }), /2026년에 토스증권 계좌에서 받은 배당이 없어요\. 토스증권 API 키를 등록하면/);
  assert.match(draw(ReceivedDividends, { summary: { ...empty, collecting: true }, hasTossKey: true }), /모으는 중이에요/);
  assert.doesNotMatch(draw(ReceivedDividends, { summary: { ...empty, collectFailed: true }, hasTossKey: true }), /배당이 없어요/);
});

test('배당 탭: 읽는 동안에도 알림 칸이 있고, 예상 연간 배당은 예상이라고 밝힌다', async () => {
  const { draw, DividendTab, ExpectedDividend } = await load();
  const html = draw(DividendTab, { investApi: {}, positions: [{ stockCode: 'A', stockName: '지어낸전자', dividendPerShare: 10, annualDividendKrw: 1200 }, { stockCode: 'B', stockName: 'Fake Corp', dividendPerShare: 1, annualDividendKrw: null }], hasTossKey: true });
  assert.match(html, /<p class="dividend-status" role="status"><\/p>/);
  assert.match(html, /<label for="([^"]+)">연도<\/label><select id="\1"/);
  assert.match(html, />예상 1,200원</);
  assert.match(html, /<th scope="row">지어낸전자<\/th><td>1,200원<\/td><\/tr><tr><th scope="row">Fake Corp<\/th><td>-<\/td>/);
  assert.match(draw(ExpectedDividend, { positions: [{ stockCode: 'A', dividendPerShare: 0, annualDividendKrw: 0 }] }), />배당을 주는 보유 종목이 없어요\.</);
  assert.match(draw(ExpectedDividend, { positions: [] }), /주당 배당금을 아는 보유 종목이 없어요/);
});

test('종목 상세의 받은 배당: 최근 다섯 건과 합계, 읽지 못하면 없다고 하지 않는다', async () => {
  const { draw, ReceivedOfStock } = await load();
  const items = Array.from({ length: 7 }, (_, i) => ({ id: `D${i}`, payDate: `2026-0${i + 1}-01`, currency: 'KRW', netAmount: 100, cancelled: i === 0 }));
  const html = draw(ReceivedOfStock, { received: { items, collecting: false, partial: false } });
  assert.match(html, /합계 \(세후\) <strong>600원/);
  assert.equal(html.match(/<li>/g)?.length, 5);
  assert.match(html, /2026-01-01 \(취소\)/);
  assert.match(draw(ReceivedOfStock, { received: { items: [], collecting: false, partial: false } }), /토스증권 계좌에서 받은 배당이 없어요/);
  assert.match(draw(ReceivedOfStock, { received: { items, collecting: true, partial: false } }), /합계.*새 배당을 모으는 중이에요/);
  assert.match(draw(ReceivedOfStock, { received: { items, collectFailed: true, partial: false } }), /합계.*모으지 못했어요/);
  assert.doesNotMatch(draw(ReceivedOfStock, { received: { items: [], collectFailed: true, partial: false } }), /배당이 없어요/);
  assert.match(draw(ReceivedOfStock, { received: 'failed' }), /불러오지 못했어요/);
});

test('지수 줄은 줄 것이 없으면 그리지 않는다', async () => {
  const { draw, MarketLine } = await load();
  assert.equal(draw(MarketLine, { rows: [], closed: '' }), '');
  assert.match(draw(MarketLine, { rows: [], closed: '장 마감' }), /market-strip-closed-only.*장 마감/);
  assert.match(draw(MarketLine, { rows: [{ code: 'A', name: '지어낸 지수', value: '1,234.50', change: '-1.20%', color: 'red' }], closed: '' }), /지어낸 지수<\/span> <strong>1,234\.50<\/strong>/);
});

test('지수 줄의 자리: 토스 계좌가 있으면 값이 오기 전에도 보이지 않는 줄이 같은 자리를 잡고, 못 받으면 그렇게 적는다', async () => {
  const { draw, MarketLine } = await load();
  const place = /<ul class="market-strip market-strip-place" aria-hidden="true">.*코스피.*<\/ul>/;
  const waiting = draw(MarketLine, { rows: [], closed: '', reserved: true });
  assert.match(waiting, place);
  assert.doesNotMatch(waiting, /aria-label="시장"/);
  const rows = [{ code: 'A', name: '지어낸 지수', value: '1,234.50', change: '', color: 'red' }];
  assert.match(draw(MarketLine, { rows, closed: '', reserved: true }), place);
  assert.match(draw(MarketLine, { rows: [], closed: '', reserved: true, failed: true }), /aria-label="시장"><li class="market-name">지수를 불러오지 못했어요/);
});

/* 앱이 건 타이머를 손으로 돌린다. 시험이 끝나면 되돌린다 */
function holdTimers(t) {
  const real = { setTimeout: globalThis.setTimeout, clearTimeout: globalThis.clearTimeout, setInterval: globalThis.setInterval, clearInterval: globalThis.clearInterval, now: Date.now };
  const held = new Set();
  let now = 0;
  const hold = (run, ms) => { const timer = { run, ms }; held.add(timer); return timer; };
  Object.assign(globalThis, { setTimeout: hold, clearTimeout: (timer) => held.delete(timer), setInterval: hold, clearInterval: (timer) => held.delete(timer) });
  Date.now = () => now;
  globalThis.document = { hidden: false };
  t.after(() => {
    const { now: realNow, ...timers } = real;
    Object.assign(globalThis, timers);
    Date.now = realNow;
    delete globalThis.document;
  });
  return { count: (ms) => [...held].filter((timer) => timer.ms === ms).length, fire: (ms) => { now += ms; [...held].filter((timer) => timer.ms === ms).forEach((timer) => { if (ms !== 60000) held.delete(timer); timer.run(); }); } };
}

test('지수를 잇달아 두 번 못 읽어도 앞의 값을 두고, 세 번째에 내리며, 다시 읽으면 돌아온다', async (t) => {
  const { React, MarketStrip, INDICATORS_EVERY_MS } = await load();
  const timers = holdTimers(t);
  let answer = async () => [{ code: 'A', name: '지어낸 지수', value: 1, changeRate: null }];
  const investApi = { listMarketIndicators: () => answer() };
  const view = mountHooks(React, () => MarketStrip({ investApi, closed: '', hidden: false, reserved: true }));
  const seen = async () => { await view.settle(); const { rows, failed } = view.result.props; return [rows.length, failed]; };
  const tick = () => { timers.fire(INDICATORS_EVERY_MS); return seen(); };
  assert.deepEqual(await seen(), [1, false]);
  answer = async () => { throw new Error('끊김'); };
  assert.deepEqual(await tick(), [1, false]);
  answer = async () => [];
  assert.deepEqual(await tick(), [1, false]);
  assert.deepEqual(await tick(), [0, true]);
  answer = async () => [{ code: 'A', name: '지어낸 지수', value: 2, changeRate: null }];
  assert.deepEqual(await tick(), [1, false]);
});

test('배당 요약: 떠난 연도의 늦은 답은 버린다', async (t) => {
  holdTimers(t);
  const { React, useDividendSummary } = await load();
  const answers = {};
  const investApi = { getDividendSummary: (year) => new Promise((resolve) => { answers[year] = () => resolve({ year }); }) };
  let year = 2026;
  const view = mountHooks(React, () => useDividendSummary(investApi, year));
  await view.settle();
  year = 2025;
  await view.settle();
  answers[2025]();
  await view.settle();
  answers[2026]();
  await view.settle();
  assert.equal(view.result.summary.year, 2025);
});

test('배당 요약: 모으는 중이면 다시 묻고, 다 모이면 멈추며, 끝없이 묻지 않는다', async (t) => {
  const { React, useDividendSummary, COLLECTING_RETRIES, COLLECTING_RETRY_MS } = await load();
  const timers = holdTimers(t);
  let asked = 0;
  let doneAt = 3;
  const investApi = { getDividendSummary: async () => { asked += 1; return { collecting: asked < doneAt }; } };
  const view = mountHooks(React, () => useDividendSummary(investApi, 2026));
  await view.settle();
  while (timers.count(COLLECTING_RETRY_MS) > 0) { timers.fire(COLLECTING_RETRY_MS); await view.settle(); }
  assert.deepEqual([asked, view.result.summary.collecting], [3, false]);
  asked = 0;
  doneAt = Infinity;
  view.result.retry();
  await view.settle();
  while (timers.count(COLLECTING_RETRY_MS) > 0) { timers.fire(COLLECTING_RETRY_MS); await view.settle(); }
  assert.equal(asked, 1 + COLLECTING_RETRIES);
});

test('배당 요약: 답이 없으면 시간 제한 뒤 끊고 오류를 보이며, 다시 시도하면 새로 읽는다', async (t) => {
  const { React, useDividendSummary, NO_ANSWER_TEXT, READ_LIMIT_MS } = await load();
  const timers = holdTimers(t);
  let silent = true;
  const investApi = { getDividendSummary: (year, { signal }) => (silent
    ? new Promise((_, reject) => { signal.addEventListener('abort', () => reject(signal.reason)); })
    : Promise.resolve({ year })) };
  const view = mountHooks(React, () => useDividendSummary(investApi, 2026));
  await view.settle();
  assert.equal(view.result.error, '');
  timers.fire(READ_LIMIT_MS);
  await view.settle();
  assert.equal(view.result.error, NO_ANSWER_TEXT);
  silent = false;
  view.result.retry();
  await view.settle();
  assert.deepEqual([view.result.error, view.result.summary, timers.count(READ_LIMIT_MS)], ['', { year: 2026 }, 0]);
});

test('종목 상세의 받은 배당: 모으는 중이면 한 번만 더 읽는다', async (t) => {
  const { React, StockDividends, COLLECTING_RETRY_MS } = await load();
  const timers = holdTimers(t);
  let asked = 0;
  const investApi = { listDividends: async () => { asked += 1; return { dividends: asked > 1 ? [{ id: 'D' }] : [], collecting: true }; } };
  const view = mountHooks(React, () => StockDividends({ investApi, stockCode: 'A', currency: 'KRW', perShare: null, yieldRate: null }));
  await view.settle();
  timers.fire(COLLECTING_RETRY_MS);
  await view.settle();
  assert.equal(elementsIn(view.result).find((el) => el.type?.name === 'ReceivedOfStock').props.received.items.length, 1);
  assert.deepEqual([asked, timers.count(COLLECTING_RETRY_MS)], [2, 0]);
});
