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
        import { ReceivedOfStock } from './StockDividends.jsx';
        import { MarketLine } from './MarketStrip.jsx';
        export { React, TransactionPages, TransactionTable, DividendTab, ExpectedDividend, ReceivedDividends, ReceivedOfStock, MarketLine };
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
  const view = mountHooks(React, () => TransactionPages({ investApi: api, types: '' }));
  await view.settle();
  const all = () => elementsIn(view.result);
  return {
    rows: () => all().find((el) => el.type?.name === 'TransactionTable')?.props.rows.length ?? 0,
    button: () => all().find((el) => el.type === 'button'),
    text: () => textOf(view.result),
    press: async () => { all().find((el) => el.type === 'button').props.onClick(); await view.settle(); },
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
  assert.match(pages.text(), /1건을 더 불러왔어요.*모두 불러왔어요/);
  assert.deepEqual(api.asked, [{ types: undefined }, { cursor: 'c1' }, { cursor: 'c1' }]);
});

test('cursor를 서버가 못 읽으면(INV021) 처음부터 다시 읽는다', async () => {
  const api = pagesApi([page(2, 'c1'), Object.assign(new Error('cursor'), { code: 'INV021' }), page(1, null)]);
  const pages = await mountPages(api);
  await pages.press();
  assert.equal(pages.rows(), 1);
  assert.deepEqual(api.asked.at(-1), { types: undefined });
  assert.match(pages.text(), /처음부터 다시 불러왔어요/);
});

test('거래가 없으면 없다고, 첫 쪽부터 실패하면 오류와 다시 시도가 보인다', async () => {
  assert.match((await mountPages(pagesApi([page(0, null)]))).text(), /거래내역이 없어요/);
  const failed = await mountPages(pagesApi([new Error('끊김'), page(1, null)]));
  assert.doesNotMatch(failed.text(), /거래내역이 없어요/);
  await failed.press();
  assert.equal(failed.rows(), 1);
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
  assert.match(html, /<th scope="row">Fake Corp<\/th><td>2회<\/td><td>3,000원<\/td>/);
});

test('받은 배당이 없으면 안내하고, 토스 키가 없으면 등록하라고 한다', async () => {
  const { draw, ReceivedDividends } = await load();
  const empty = { ...SUMMARY, total: sum(0) };
  assert.match(draw(ReceivedDividends, { summary: empty, hasTossKey: false }), /2026년에 받은 배당이 없어요\. 토스증권 API 키를 등록하면/);
  assert.match(draw(ReceivedDividends, { summary: { ...empty, collecting: true }, hasTossKey: true }), /모으는 중이에요/);
});

test('배당 탭: 읽는 동안에도 알림 칸이 있고, 예상 연간 배당은 예상이라고 밝힌다', async () => {
  const { draw, DividendTab, ExpectedDividend } = await load();
  const html = draw(DividendTab, { investApi: {}, positions: [{ dividendPerShare: 10, annualDividendKrw: 1200 }], hasTossKey: true });
  assert.match(html, /<p class="dividend-status" role="status"><\/p>/);
  assert.match(html, /<label for="([^"]+)">연도<\/label><select id="\1"/);
  assert.match(html, />예상 1,200원</);
  assert.match(draw(ExpectedDividend, { positions: [] }), /주당 배당금을 아는 보유 종목이 없어요/);
});

test('종목 상세의 받은 배당: 최근 다섯 건과 합계, 읽지 못하면 없다고 하지 않는다', async () => {
  const { draw, ReceivedOfStock } = await load();
  const items = Array.from({ length: 7 }, (_, i) => ({ id: `D${i}`, payDate: `2026-0${i + 1}-01`, currency: 'KRW', netAmount: 100, cancelled: i === 0 }));
  const html = draw(ReceivedOfStock, { received: { items, collecting: false, partial: false } });
  assert.match(html, /합계 \(세후\) <strong>600원/);
  assert.equal(html.match(/<li>/g)?.length, 5);
  assert.match(html, /2026-01-01 \(취소\)/);
  assert.match(draw(ReceivedOfStock, { received: { items: [], collecting: false, partial: false } }), /받은 배당이 없어요/);
  assert.match(draw(ReceivedOfStock, { received: 'failed' }), /불러오지 못했어요/);
});

test('지수 줄은 줄 것이 없으면 그리지 않는다', async () => {
  const { draw, MarketLine } = await load();
  assert.equal(draw(MarketLine, { rows: [], closed: '' }), '');
  assert.match(draw(MarketLine, { rows: [], closed: '장 마감' }), /market-strip-closed-only.*장 마감/);
  assert.match(draw(MarketLine, { rows: [{ code: 'A', name: '지어낸 지수', value: '1,234.50', change: '-1.20%', color: 'red' }], closed: '' }), /지어낸 지수<\/span> <strong>1,234\.50<\/strong>/);
});
