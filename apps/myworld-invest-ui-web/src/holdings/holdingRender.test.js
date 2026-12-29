/*
 * 직접 입력 화면이 그리는 모양. 실제 컴포넌트를 esbuild로 묶어 서버 렌더로 그려 본다.
 * 묶음 이름·메모·종목 이름은 사용자가 적은 글자 그대로 저장되어 온다. 스크립트 꼴 글자를 넣어도
 * 태그가 되지 않고 글자로만 보이는지, 그리고 이 앱 어디에도 HTML을 그대로 꽂는 길이 없는지 본다.
 * 값은 모두 지어낸 것이다.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';
import { elementsIn, mountHooks } from '../../../myworld-ui-common/src/testing/mountHooks.js';
import { holdingFormOf } from './manualHolding.js';
import { rankOf, sortPositions } from '../dashboard/positionDisplay.js';

const here = dirname(fileURLToPath(import.meta.url));
/* 앱과 공통 UI가 저마다 다른 react를 찾지 않게 한 벌로 묶는다(vite의 dedupe와 같다) */
const reactDir = dirname(createRequire(import.meta.url).resolve('react/package.json'));
const src = join(here, '..');

let loaded;
const loadComponents = () => (loaded ??= bundle());

async function bundle() {
  const out = await build({
    stdin: {
      contents: `
        import * as React from 'react';
        import { createElement } from 'react';
        import { renderToStaticMarkup } from 'react-dom/server';
        import ManualHoldingsDialog, { HoldingList, StockPicker } from './ManualHoldingsDialog.jsx';
        import BrokerBadge from '../dashboard/BrokerBadge.jsx';
        import DashboardNotices from '../dashboard/DashboardNotices.jsx';
        import StartGuide from '../dashboard/StartGuide.jsx';
        import Holdings, { SortPicker, PositionCards, PositionsTable } from '../dashboard/Holdings.jsx';
        import PortfolioCharts from '../dashboard/PortfolioCharts.jsx';
        import DashboardSummary from '../dashboard/DashboardSummary.jsx';
        import MyHolding from '../dashboard/MyHolding.jsx';
        export { React, ManualHoldingsDialog, createElement, renderToStaticMarkup, HoldingList, BrokerBadge, DashboardNotices, StartGuide, Holdings, SortPicker, PositionCards, PositionsTable, PortfolioCharts, DashboardSummary, StockPicker, MyHolding };
      `,
      resolveDir: here,
      loader: 'jsx',
    },
    bundle: true, write: false, format: 'esm', platform: 'browser', jsx: 'automatic', logLevel: 'silent',
    alias: { react: reactDir },
    loader: { '.js': 'jsx', '.css': 'empty', '.svg': 'empty', '.png': 'empty' },
    define: { 'import.meta.env': '{}', 'process.env.NODE_ENV': '"production"' },
  });
  const dir = mkdtempSync(join(tmpdir(), 'invest-holding-render-'));
  try {
    const file = join(dir, 'bundle.mjs');
    writeFileSync(file, out.outputFiles[0].text);
    return await import(pathToFileURL(file).href);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

const SCRIPT = '<script>alert(1)</script>';
const IMG = '<img src=x onerror=alert(1)>';
const LINK = 'javascript:alert(1)';

test('스크립트 꼴 묶음 이름·종목 이름·메모는 태그가 되지 않고 글자로만 보인다', async () => {
  const { createElement: h, renderToStaticMarkup: render, HoldingList } = await loadComponents();
  const rows = [{
    id: 'ROW1', accountLabel: SCRIPT, stockCode: 'FAKE', stockName: IMG, market: 'NASDAQ', currency: 'USD',
    quantity: 3, avgPrice: 12.5, memo: `${LINK} ${SCRIPT}`,
  }];
  const html = render(h(HoldingList, { rows, onEdit() {}, onDelete() {} }));
  assert.doesNotMatch(html, /<script/i);
  assert.doesNotMatch(html, /<img/i);
  assert.match(html, /&lt;script&gt;alert\(1\)&lt;\/script&gt;/);
  assert.match(html, /&lt;img src=x onerror=alert\(1\)&gt;/);
  /* 사용자 값은 주소나 스타일 속성에 들어가지 않는다 */
  assert.doesNotMatch(html, /href=/);
  assert.doesNotMatch(html, /style=/);
  assert.match(html, /3주/);
  assert.match(html, /평균 \$12\.50/);
});

test('빈 목록에는 다른 증권사 종목을 적어 두라는 안내가 보인다', async () => {
  const { createElement: h, renderToStaticMarkup: render, HoldingList } = await loadComponents();
  const html = render(h(HoldingList, { rows: [], onEdit() {}, onDelete() {} }));
  assert.match(html, /키움 같은 다른 증권사 종목을 직접 적어 두면 함께 보입니다\./);
});

test('목록의 고치기·지우기 버튼은 어느 종목의 것인지 이름이 붙는다', async () => {
  const { createElement: h, renderToStaticMarkup: render, HoldingList } = await loadComponents();
  const rows = [{ id: 'ROW1', accountLabel: '키움 일반', stockCode: '000001', stockName: '지어낸전자', market: 'KOSPI', currency: 'KRW', quantity: 10, avgPrice: 1, avgPriceText: '71500', memo: null }];
  const html = render(h(HoldingList, { rows, onEdit() {}, onDelete() {} }));
  assert.match(html, /aria-label="지어낸전자 고치기"/);
  assert.match(html, /aria-label="지어낸전자 지우기"/);
  assert.match(html, /<h3 class="mh-group-title">키움 일반<\/h3>/);
  assert.match(html, /평균 71,500원/);
});

test('직접 입력 배지는 글자로 구분되고 색 값을 속성에 쓰지 않는다', async () => {
  const { createElement: h, renderToStaticMarkup: render, BrokerBadge } = await loadComponents();
  assert.equal(render(h(BrokerBadge, { brokerCode: 'MANUAL', small: true })), '<span class="broker-badge-sm manual-badge">직접 입력</span>');
  assert.match(render(h(BrokerBadge, { brokerCode: 'TOSS' })), /^<span class="broker-badge" style="background:#3172E0">토스증권<\/span>$/);
});

test('합계 안내: 환율 없음과 조금 전 값은 한 줄씩, 평소에는 아무것도 그리지 않는다', async () => {
  const { createElement: h, renderToStaticMarkup: render, DashboardNotices } = await loadComponents();
  assert.equal(render(h(DashboardNotices, { dashboard: { stale: false, manualFxMissing: false }, keys: [] })), '');
  const html = render(h(DashboardNotices, { dashboard: { stale: true, staleAt: null, manualFxMissing: true }, keys: [] }));
  assert.match(html, /토스에서 일부를 받지 못해 조금 전 값을 보여 드려요\./);
  assert.match(html, /환율을 받지 못해 해외 종목은 합계에서 빠졌어요/);
  assert.doesNotMatch(html, /<button/);
  const fallback = render(h(DashboardNotices, { dashboard: { brokerAssets: [{ accountFallback: true }] }, keys: [] }));
  assert.match(fallback, /저장한 계좌를 찾지 못해 첫 계좌를 보여 드려요\. 계좌를 다시 골라 주세요\./);
  assert.match(fallback, /<button[^>]*>API 키 관리<\/button>/);
});

test('안내 화면에는 토스 키 등록과 직접 입력 두 길, 그리고 토스증권 기반 한 줄이 있다', async () => {
  const { createElement: h, renderToStaticMarkup: render, StartGuide } = await loadComponents();
  const html = render(h(StartGuide, { onAddKey() {}, onAddManual() {} }));
  assert.match(html, /invest는 토스증권 Open API 기반입니다\. 다른 증권사 종목은 직접 입력으로 함께 볼 수 있습니다\./);
  assert.match(html, /<button[^>]*>토스 API 키 등록하기<\/button>/);
  assert.match(html, /<button[^>]*>보유 종목 직접 입력하기<\/button>/);
});

const POSITIONS = [
  { keyId: 'K1', accountNickname: '토스 일반', brokerCode: 'TOSS', stockCode: '000001', stockName: '지어낸전자', currency: 'KRW',
    quantity: 0.25, avgPrice: 71500, currentPrice: 70000, evaluationAmount: 17500, evaluationAmountKrw: 17500, profitAmount: -375, profitRate: -2.1, weight: 100 },
  { keyId: 'MANUAL:키움 일반', accountNickname: '키움 일반', brokerCode: 'MANUAL', stockCode: 'FAKE', stockName: SCRIPT, currency: 'USD',
    quantity: 3, avgPrice: 12.5, currentPrice: null, evaluationAmount: null, evaluationAmountKrw: null, profitAmount: null, profitRate: null, weight: 0 },
];

test('보유 종목: 표와 카드 모두 이름이 버튼이고 계좌는 이름 아래 글자이며, 값이 없으면 "-"다', async () => {
  const { createElement: h, renderToStaticMarkup: render, PositionCards, PositionsTable } = await loadComponents();
  const table = render(h(PositionsTable, { positions: POSITIONS, sort: { key: 'evaluationAmountKrw', dir: -1 }, onSort() {}, onOpen() {} }));
  const heads = [...table.matchAll(/<th scope="col"[^>]*>(.*?)<\/th>/g)].map((m) => m[1].replace(/<[^>]+>|[↑↓]/g, ''));
  assert.deepEqual(heads, ['종목', '수량', '평균단가', '현재가', '평가금액', '평가손익', '비중']);
  assert.match(table, /role="region" aria-label="보유 종목 표" tabindex="0"/);
  assert.equal(table.match(/aria-sort="descending"/g)?.length, 1);
  for (const html of [table, render(h(PositionCards, { positions: POSITIONS, onOpen() {} }))]) {
    assert.match(html, /<button type="button" class="holding-open" data-position-key="K1\|KRW\|000001">지어낸전자<\/button>/);
    assert.match(html, /토스증권 · 토스 일반/);
    assert.match(html, /직접 입력 · 키움 일반/);
    assert.match(html, />0\.25</);
    assert.match(html, /-375원/);
    assert.match(html, /-2\.10%/);
    assert.match(html, /≈ -/);
    assert.doesNotMatch(html, /<script/i);
    assert.doesNotMatch(html, />0원</);
  }
});

test('종목 상세의 "내 보유 현황"은 카드와 같은 글로 적고, 줄이 없어지면 옛 값 대신 없다고 적는다', async () => {
  const { createElement: h, renderToStaticMarkup: render, MyHolding, PositionCards } = await loadComponents();
  const priced = { ...POSITIONS[1], currentPrice: 20, evaluationAmount: 60, evaluationAmountKrw: 82800, profitAmount: 22.5, profitRate: 60, weight: 40 };
  for (const position of [...POSITIONS, priced]) {
    const [detail, card] = [h(MyHolding, { holding: position }), h(PositionCards, { positions: [position], onOpen() {} })].map((el) => render(el));
    const values = [...detail.matchAll(/class="stock-pos-value"[^>]*>(.*?)<\/span>/g)].flatMap((m) => m[1].split(/<[^>]+>/).filter(Boolean));
    assert.ok(values.length >= 7);
    for (const value of values) assert.ok(card.includes(value.replace(/주$/, '')), `${value} ← ${card}`);
  }
  const gone = render(h(MyHolding, { holding: null }));
  assert.match(gone, /내 보유 현황/);
  assert.match(gone, /지금 대시보드에 이 종목이 없어요\./);
  assert.doesNotMatch(gone, /stock-pos-value/);
});

test('직접 입력의 종목 검색 칸은 150자까지만 받는다', async () => {
  const { createElement: h, renderToStaticMarkup: render, StockPicker } = await loadComponents();
  assert.match(render(h(StockPicker, { investApi: {}, stock: null, error: '', onPick() {} })), /<input[^>]* maxlength="150"/i);
});

/* 고치기 창 하나를 열고, 폼이 넘기는 값(onSubmit)으로 저장한다 */
async function openEditor(answer = async () => null, { over, oldDividendKey } = {}) {
  const { React, ManualHoldingsDialog } = await loadComponents();
  const row = { id: 'ROW1', accountLabel: '키움 일반', stockCode: '000001', stockName: '지어낸전자', market: 'KOSPI', currency: 'KRW', quantity: 3, quantityText: '3', avgPrice: 100, avgPriceText: '100', memo: '메모', dividendPerShare: null, dividendPerShareText: null, ...over };
  const calls = [];
  const changed = [];
  const investApi = {
    listManualHoldings: async () => { calls.push('목록'); return [row]; },
    patchManualHolding: async (id, body) => { calls.push([id, body]); return answer(); },
  };
  const view = mountHooks(React, () => ManualHoldingsDialog({ investApi, oldDividendKey, onClose() {}, onChanged: (rename) => changed.push(rename) }));
  await view.settle();
  const shown = (name) => elementsIn(view.result).find((el) => el.type?.name === name);
  shown('HoldingList').props.onEdit(row);
  await view.settle();
  calls.length = 0;
  const add = async () => { shown('HoldingForm').props.onCancel(); await view.settle(); elementsIn(view.result).find((el) => el.props?.['data-holding-add'] === '').props.onClick(); await view.settle(); };
  return { calls, changed, add, element: () => shown('HoldingForm'), form: () => shown('HoldingForm')?.props, save: async (change) => { await shown('HoldingForm').props.onSubmit({ ...holdingFormOf(row), ...change }); await view.settle(); } };
}

/* 이 브라우저에 남은 옛 배당 계획. 쓰거나 지우면 실패한다 */
function leaveOldDividends(t, data) {
  const refuse = () => assert.fail('옛 값은 읽기만 한다');
  globalThis.window = { localStorage: { getItem: (key) => data[key] ?? null, setItem: refuse, removeItem: refuse } };
  t.after(() => { delete globalThis.window; });
}
const OLD_DIVIDENDS = { 'investDividend:user-a': JSON.stringify({ '000001_MANUAL:키움 일반': { dps: '400', frequency: 'QUARTERLY' } }) };
const OLD_NOTE = '예전에 이 브라우저에 적은 배당금은 한 해 1,600원이에요. 필요하면 다시 적어 주세요.';

test('고치기 창: 옛 배당금은 칸과 이어 읽히는 안내로만 보이고, 칸은 비어 있으며, 저장하지 않으면 아무 요청도 없다', async (t) => {
  leaveOldDividends(t, OLD_DIVIDENDS);
  const { createElement: h, renderToStaticMarkup: render } = await loadComponents();
  const mine = await openEditor(undefined, { oldDividendKey: 'investDividend:user-a' });
  const { type, props } = mine.element();
  const html = render(h(type, props));
  const id = html.match(new RegExp(`<p class="dlg-hint" id="([^"]+)">${OLD_NOTE}</p>`))?.[1];
  assert.ok(id, html);
  const input = html.match(/<label class="dlg-label" for="([^"]+)">주당 배당금 \(원, 선택\)<\/label>(<input[^>]*>)/)[2];
  assert.ok(input.match(/aria-describedby="([^"]+)"/)[1].split(' ').includes(id));
  assert.match(input, / value=""/);
  /* 새로 넣는 창에는 없다 */
  await mine.add();
  assert.equal(mine.form().editing, false);
  assert.equal(mine.form().dividendNote, '');
  assert.deepEqual([mine.calls, mine.changed], [[], []]);
  for (const options of [{ oldDividendKey: 'investDividend:user-b' }, { oldDividendKey: 'investDividend:user-a', over: { dividendPerShare: 0, dividendPerShareText: '0' } }]) {
    assert.equal((await openEditor(undefined, options)).form().dividendNote, '');
  }
});

test('고치기 창: 다른 종목을 고르면 옛 배당금 안내를 숨기고, 처음 종목으로 돌아오면 다시 보인다', async (t) => {
  leaveOldDividends(t, OLD_DIVIDENDS);
  const { React } = await loadComponents();
  const { type, props } = (await openEditor(undefined, { oldDividendKey: 'investDividend:user-a' })).element();
  const slot = React.__SECRET_INTERNALS_DO_NOT_USE_OR_YOU_WILL_BE_FIRED.ReactCurrentDispatcher;
  const form = mountHooks(React, () => { slot.current.useId ??= () => ':지어낸:'; return type(props); });
  await form.settle();
  const named = (name) => elementsIn(form.result).filter((el) => el.type?.name === name);
  const note = () => named('Field').find((el) => el.props.label.startsWith('주당 배당금')).props.note;
  const pick = async (stock) => { named('StockPicker')[0].props.onPick(stock); await form.settle(); };
  assert.equal(note(), OLD_NOTE);
  await pick(null);
  await pick({ stockCode: '000002', name: '다른전자', market: 'KOSPI', currency: 'KRW' });
  assert.equal(note(), '');
  await pick(props.initial.stock);
  assert.equal(note(), OLD_NOTE);
});

test('고치기 창: 메모만 고치면 메모만 보내고, 고친 것이 없으면 요청 없이 닫는다', async () => {
  const edited = await openEditor();
  await edited.save({ memo: '새 메모' });
  assert.deepEqual(edited.calls, [['ROW1', { expectedStockCode: '000001', memo: '새 메모' }], '목록']);
  assert.deepEqual([edited.form(), edited.changed], [undefined, [null]]);
  const same = await openEditor();
  await same.save({});
  assert.deepEqual([same.calls, same.form(), same.changed], [[], undefined, []]);
});

test('고치기 창: 그사이 종목이 바뀌었으면(INV028) 서버의 글을 보이고 목록을 다시 읽으며, 적던 폼은 그대로다', async () => {
  const moved = await openEditor(async () => { throw Object.assign(new Error('지어낸 종목 바뀜 안내'), { status: 409, code: 'INV028' }); });
  const { initial } = moved.form();
  await moved.save({ memo: '새 메모' });
  assert.equal(moved.calls.at(-1), '목록');
  assert.equal(moved.form().message, '지어낸 종목 바뀜 안내');
  assert.deepEqual([moved.form().initial, moved.form().saving, moved.changed], [initial, false, []]);
});

test('정렬: 고르기는 넓은 표에도 있고, 고르기와 열 머리가 서로를 따라가며, 폭이 바뀌어도 순서가 그대로다', async () => {
  const { createElement: h, renderToStaticMarkup: render, Holdings, SortPicker, PositionsTable } = await loadComponents();
  const positions = [['나무', 10, 5], ['가지', 30, -5], ['다리', 20, 9]].map(([stockName, evaluationAmountKrw, profitRate]) => (
    { ...POSITIONS[0], stockCode: stockName, stockName, evaluationAmountKrw, profitAmount: profitRate, profitRate }));
  let sort = { key: 'evaluationAmountKrw', dir: -1 };
  const onSort = (next) => { sort = next; };
  const show = (phone) => {
    globalThis.matchMedia = () => ({ matches: phone });
    try {
      const html = render(h(Holdings, { positions, rank: rankOf(sortPositions(positions, sort)), sort, onSort, onOpen() {} }));
      return {
        names: [...html.matchAll(/class="holding-open"[^>]*>([^<]+)</g)].map((m) => m[1]).join(' '),
        chosen: html.match(/<option[^>]* selected=""[^>]*>([^<]+)</)?.[1],
        marked: html.match(/aria-sort="(\w+)".*?<\/span>([^<]+)</)?.slice(1).join(' ') ?? null,
      };
    } finally { delete globalThis.matchMedia; }
  };
  const pick = (value) => SortPicker({ id: 's', sort, onSort }).props.children[1].props.onChange({ target: { value } });
  assert.deepEqual(show(true), { names: '가지 다리 나무', chosen: '평가금액 큰 순', marked: null });
  assert.deepEqual(show(false), { names: '가지 다리 나무', chosen: '평가금액 큰 순', marked: 'descending 평가금액' });
  /* 표에 열이 없는 정렬은 고르기에만 보인다 */
  pick('profitRate:-1');
  for (const phone of [true, false]) assert.deepEqual(show(phone), { names: '다리 나무 가지', chosen: '수익률 높은 순', marked: null });
  pick('profitKrw:-1');
  assert.deepEqual(show(false), { names: '다리 나무 가지', chosen: '평가손익 큰 순', marked: 'descending 평가손익' });
  /* 열 머리를 누르면(같은 열이라 뒤집힌다) 고르기도 바뀐다 */
  const headers = PositionsTable({ positions, sort, onSort, onOpen() {} }).props.children.props.children[0].props.children.props.children[1];
  headers.find((header) => header.key === 'profitKrw').props.onSort('profitKrw');
  assert.deepEqual(show(false), { names: '가지 나무 다리', chosen: '평가손익 작은 순', marked: 'ascending 평가손익' });
  assert.deepEqual(show(true), { names: '가지 나무 다리', chosen: '평가손익 작은 순', marked: null });
});

test('자산 구성: 도넛은 화면 읽기용 표와 함께 하나, 증권사별 자산은 계좌가 둘 이상일 때만', async () => {
  const { createElement: h, renderToStaticMarkup: render, PortfolioCharts } = await loadComponents();
  const assets = [{ keyId: 'K1', brokerCode: 'TOSS', accountNickname: '토스 일반', evaluationAmount: 17500, weight: 100 }];
  const one = render(h(PortfolioCharts, { positions: POSITIONS, brokerAssets: assets, chartKey: 0 }));
  assert.equal(one.match(/<svg/g)?.length, 1);
  assert.match(one, /<caption>종목별 비중<\/caption>.*<th scope="row">지어낸전자<\/th><td>100\.0%<\/td>/);
  assert.doesNotMatch(one, /증권사별 자산/);
  const two = render(h(PortfolioCharts, { positions: POSITIONS, brokerAssets: [...assets, { ...assets[0], keyId: 'K2' }], chartKey: 0 }));
  assert.match(two, /<h2 class="card-title">증권사별 자산<\/h2>/);
  const [position] = POSITIONS;
  const twice = render(h(PortfolioCharts, { positions: [{ ...position, weight: 60 }, { ...position, keyId: 'K2', accountNickname: '토스 연금', weight: 40 }], brokerAssets: assets, chartKey: 0 }));
  assert.match(twice, /<th scope="row">지어낸전자 \(토스증권 · 토스 일반\)<\/th>.*<th scope="row">지어낸전자 \(토스증권 · 토스 연금\)<\/th>/);
  assert.equal(twice.match(/class="legend-account"/g)?.length, 2);
});

test('요약: 손익에는 색과 함께 부호가 있고, 환율이 없으면 해외와 환율이 "-"이며 안내가 곁에 있다', async () => {
  const { createElement: h, renderToStaticMarkup: render, DashboardSummary } = await loadComponents();
  const text = (dashboard) => render(h(DashboardSummary, { dashboard, keys: [] })).replace(/<[^>]+>/g, '');
  const dashboard = { totalEvaluation: 1000, totalProfit: -20, totalProfitRate: -1.96, domesticEvaluationKrw: 1000, foreignEvaluationKrw: 0, foreignEvaluationUsd: 0, usdKrwRate: 0 };
  assert.match(text(dashboard), /총 자산1,000원평가손익-20원 \(-1\.96%\)/);
  assert.match(text({ ...dashboard, manualFxMissing: true }), /해외 -환율 -!환율을 받지 못해 해외 종목은 합계에서 빠졌어요/);
  assert.match(text({}), /총 자산-평가손익- \(-\)/);
});

function sources(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) return sources(path);
    return /\.(jsx|js)$/.test(entry.name) && !/\.test\.js$/.test(entry.name) ? [path] : [];
  });
}

test('이 앱의 화면 코드에는 HTML을 그대로 꽂는 길(dangerouslySetInnerHTML, innerHTML)이 없다', () => {
  const files = sources(src);
  assert.ok(files.length > 5);
  for (const file of files) {
    assert.doesNotMatch(readFileSync(file, 'utf8'), /dangerouslySetInnerHTML|\.innerHTML\s*=|insertAdjacentHTML/, file);
  }
});
