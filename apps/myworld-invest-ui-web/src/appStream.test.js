/*
 * 스트림에서 화면까지 이어지는 자리(App.jsx). 실제 App을 작은 실행기로 돌리고 스트림 응답만 지어낸다.
 * 자식 컴포넌트는 그리지 않으므로 App이 자식에게 넘긴 것을 본다. 종목과 금액은 모두 지어낸 것이다.
 */
import { afterEach, beforeEach, test } from 'node:test';
import assert from 'node:assert/strict';
import { elementsIn, mountHooks, textOf } from '../../myworld-ui-common/src/testing/mountHooks.js';
import { RECONNECT_BASE_MS } from './dashboard/dashboardStream.js';
import { QUOTE_FLUSH_MS } from './dashboard/quoteBoard.js';
import { IDLE_TICK_MS, LATE_MIN_MS, LATE_TEXT } from './dashboard/streamStatus.js';
import { holdingRename } from './dashboard/detailHolding.js';
import { loadApp } from './testing/loadApp.js';

const loading = loadApp();
const real = { fetch: globalThis.fetch, setTimeout: globalThis.setTimeout, clearTimeout: globalThis.clearTimeout };
const realNow = Date.now;
const TOKEN = `header.${Buffer.from(JSON.stringify({ sub: 'user-a' })).toString('base64url')}.signature`;
const LOGGED_OUT = { accessToken: '', checking: false, isLoggedIn: false, loginStalled: false };

const held = (keyId, stockCode, currentPrice) => ({
  keyId, stockCode, stockName: `지어낸 ${stockCode}`, brokerCode: 'TOSS', currency: 'KRW', quantity: 10, avgPrice: 50, currentPrice, priceReadAt: 1000,
  evaluationAmount: currentPrice * 10, evaluationAmountKrw: currentPrice * 10, profitAmount: (currentPrice - 50) * 10, profitRate: 100, weight: 50,
});
const DASHBOARD = {
  totalEvaluation: 1900, totalPurchase: 1000, totalProfit: 900, usdKrwRate: null, realtime: true, hasKeys: true, hasManual: false,
  marketState: { KR: { state: 'OPEN' }, US: { state: 'CLOSED' } },
  positions: [held('K1', 'A', 100), held('K1', 'B', 90)], transactions: [], brokerAssets: [], failedBrokers: [],
};

let streams;
let waiting;
let skipped;
let view;

beforeEach(async () => {
  streams = [];
  /* 미뤄 둔 화면 넘기기, 연결 살피기, 첫 재연결만 손으로 돌린다(fire). 다른 타이머는 그대로다 */
  waiting = new Set();
  skipped = 0;
  Date.now = () => realNow() + skipped;
  globalThis.setTimeout = (run, ms, ...rest) => {
    if (![QUOTE_FLUSH_MS, IDLE_TICK_MS, RECONNECT_BASE_MS].includes(ms)) return real.setTimeout(run, ms, ...rest);
    const timer = { run, ms };
    waiting.add(timer);
    return timer;
  };
  globalThis.clearTimeout = (timer) => { if (!waiting.delete(timer)) real.clearTimeout(timer); };
  globalThis.fetch = async (url, init) => {
    if (!String(url).includes('/dashboard/stream')) return new Response('{}', { status: 200 });
    const body = new ReadableStream({
      start(controller) {
        streams.push({
          send: (event, data) => controller.enqueue(new TextEncoder().encode(`event:${event}\ndata:${JSON.stringify(data)}\n\n`)),
          close: () => controller.close(),
        });
        init.signal.addEventListener('abort', () => controller.error(new Error('aborted')));
      },
    });
    return new Response(body, { status: 200 });
  };
  const storage = { getItem: () => null, setItem() {}, removeItem() {} };
  const listening = { addEventListener() {}, removeEventListener() {} };
  globalThis.localStorage = storage;
  globalThis.window = {
    ...listening, localStorage: storage, location: { search: '', origin: 'http://invest.test', pathname: '/' }, history: { replaceState() {} }, scrollY: 0, scrollTo() {},
  };
  globalThis.document = { ...listening, documentElement: { style: {}, setAttribute() {} }, querySelector: () => null, activeElement: null, body: null };

  const { React, App } = await loading;
  const none = async () => null;
  globalThis.__investTestSession = {
    ...LOGGED_OUT, accessToken: TOKEN, isLoggedIn: true, api: { get: none, post: none, put: none, patch: none, delete: none }, refresh: none, logout() {}, expire() {}, retryLogin() {},
  };
  view = mountHooks(React, App);
  await drawn();
});

/* 연결을 닫고 남은 타이머까지 거둔 뒤에 전역을 되돌린다 */
afterEach(async () => {
  await logOut();
  Object.assign(globalThis, real);
  Date.now = realNow;
  for (const name of ['localStorage', 'window', 'document', '__investTestSession']) delete globalThis[name];
});

/* 스트림의 조각을 읽고 그 뒤의 그리기까지 끝낸다 */
async function drawn() {
  await view.settle();
  await view.settle();
}
async function send(event, data) {
  streams.at(-1).send(event, data);
  await drawn();
}
const pending = (ms) => [...waiting].filter((timer) => timer.ms === ms);
async function fire(ms) {
  pending(ms).forEach((timer) => { waiting.delete(timer); timer.run(); });
  await drawn();
}
const flush = () => fire(QUOTE_FLUSH_MS);
/* 연결은 살아 있는데 대시보드만 오지 않은 채 늦음 기준까지 간다 */
async function fallBehind() {
  for (let passed = 0; passed < LATE_MIN_MS; passed += IDLE_TICK_MS) {
    skipped += IDLE_TICK_MS;
    await send('지어낸 신호', {});
    await fire(IDLE_TICK_MS);
  }
}
async function logOut() {
  globalThis.__investTestSession = { ...globalThis.__investTestSession, ...LOGGED_OUT };
  await drawn();
}
const shown = (name) => elementsIn(view.result).find((el) => el.type?.name === name);
const classed = (name) => elementsIn(view.result).filter((el) => el.props?.className?.split(' ').includes(name));
const live = () => textOf(classed('sse-live')[0]);
/* 자식 컴포넌트 하나를 App이 넘긴 것 그대로 따로 그린다 */
async function drawChild(name) {
  const { React } = await loading;
  const { type, props } = shown(name);
  return mountHooks(React, () => type(props)).settle();
}
const quote = (currentPrice, receivedAt) => ({ stockCode: 'A', currentPrice, change: null, changeRate: null, currency: 'KRW', time: '', receivedAt });

test('스트림의 시세가 요약과 보유 종목까지 가고, "시세 실시간"은 시세를 받은 뒤에만 보인다', async () => {
  await send('dashboard', DASHBOARD);
  assert.equal(shown('DashboardSummary').props.dashboard.totalEvaluation, 1900);
  assert.equal(live(), 'LIVE');

  await send('quote', quote(120, 2000));
  await flush();
  assert.equal(shown('DashboardSummary').props.dashboard.totalEvaluation, 2100);
  assert.deepEqual(shown('Holdings').props.positions.map((p) => p.currentPrice), [120, 90]);
  assert.equal(live(), 'LIVE · 시세 실시간');

  /* 시세로 크기가 뒤집혀도 자리(rank)는 그대로다 */
  const { rank } = shown('Holdings').props;
  await send('quote', quote(10, 3000));
  await flush();
  assert.equal(shown('Holdings').props.rank, rank);
  assert.deepEqual(shown('PortfolioCharts').props.positions.map((p) => p.stockCode), ['A', 'B']);

  await send('dashboard', { ...DASHBOARD, realtime: false });
  assert.equal(live(), 'LIVE');
});

test('종목 상세는 위에 창이 떠 있는 동안 covered다', async () => {
  await send('dashboard', DASHBOARD);
  shown('Holdings').props.onOpen(DASHBOARD.positions[0]);
  await drawn();
  const covered = () => shown('StockDetailPage').props.covered;
  assert.equal(covered(), false);

  const header = () => elementsIn(view.result).find((el) => el.props?.moreActions);
  const search = () => elementsIn(view.result).find((el) => el.props?.['data-tour'] === 'stock-search');
  const openers = [search().props.onClick, ...['notif', 'settings', 'icon', 'withdraw'].map((key) => header().props.moreActions.find((action) => action.key === key).onClick)];
  for (const open of openers) {
    open();
    await drawn();
    assert.equal(covered(), true);
    elementsIn(view.result).find((el) => el.props?.onClose).props.onClose();
    await drawn();
    assert.equal(covered(), false);
  }
  /* 두 창은 서로 오간다 */
  for (const key of ['broker-keys', 'manual-holdings']) {
    header().props.moreActions.find((action) => action.key === key).onClick();
    await drawn();
    assert.equal(covered(), true, key);
  }
});

test('스트림을 닫으면 미뤄 둔 화면 넘기기도 그만둔다', async () => {
  await send('dashboard', DASHBOARD);
  await send('quote', quote(120, 2000));
  assert.equal(pending(QUOTE_FLUSH_MS).length, 1);
  await logOut();
  assert.equal(pending(QUOTE_FLUSH_MS).length, 0);
});

test('realtime이 false면 시세가 와서 값이 바뀌어도 "시세 실시간"이 아니다', async () => {
  await send('dashboard', { ...DASHBOARD, realtime: false });
  await send('quote', quote(120, 2000));
  await flush();
  assert.equal(shown('Holdings').props.positions[0].currentPrice, 120);
  assert.equal(live(), 'LIVE');
});

test('스트림이 다시 붙으면 값은 두고 "시세 실시간"만 거둔다', async () => {
  await send('dashboard', DASHBOARD);
  await send('quote', quote(120, 2000));
  await flush();
  assert.equal(live(), 'LIVE · 시세 실시간');

  streams.at(-1).close();
  await drawn();
  assert.equal(classed('sse-error').length, 1);
  await fire(RECONNECT_BASE_MS);
  assert.equal(streams.length, 2);
  assert.equal(live(), 'LIVE');
  await send('dashboard', DASHBOARD);
  assert.equal(live(), 'LIVE');
  assert.equal(shown('Holdings').props.positions[0].currentPrice, 120);

  await send('quote', quote(121, 3000));
  await flush();
  assert.equal(live(), 'LIVE · 시세 실시간');
});

test('시세가 얹힌 동안 늦으면 그 시각이 잔고를 읽은 때라고 밝힌다', async () => {
  await send('dashboard', DASHBOARD);
  await send('quote', quote(120, 2000));
  await flush();
  assert.equal(live(), 'LIVE · 시세 실시간');
  await fallBehind();
  const [, time] = textOf(classed('sse-late')[0]).match(/ 잔고 (\d{2}:\d{2}) 기준$/);
  assert.equal(textOf(await drawChild('PhoneStreamNotice')), `${LATE_TEXT} (잔고 ${time} 기준)`);
});

test('두 장이 모두 닫혔으면 연결된 동안 머리말과 본문에 장 마감이 있고, 하나라도 열리면 없다', async () => {
  await send('dashboard', DASHBOARD);
  assert.equal(classed('market-closed-head').length, 0);
  assert.equal(shown('MarketStrip').props.closed, '');
  const closed = { KR: { state: 'CLOSED', nextOpen: null }, US: { state: 'CLOSED', nextOpen: null } };
  await send('dashboard', { ...DASHBOARD, marketState: closed });
  assert.equal(textOf(classed('market-closed-head')[0]), '장 마감');
  assert.equal(shown('MarketStrip').props.closed, '장 마감');
  streams.at(-1).close();
  await drawn();
  assert.equal(classed('market-closed-head').length, 0);
});

test('상세를 연 채 직접 입력의 묶음 이름을 바꿔도 보유 현황이 그 줄을 따라간다', async () => {
  const manual = (label) => ({ ...held(`MANUAL:${label}`, 'A', 100), brokerCode: 'MANUAL', accountNickname: label });
  await send('dashboard', { ...DASHBOARD, positions: [manual('가 묶음')] });
  shown('Holdings').props.onOpen(shown('Holdings').props.positions[0]);
  await drawn();
  elementsIn(view.result).find((el) => el.props?.moreActions).props.moreActions.find((action) => action.key === 'manual-holdings').onClick();
  await drawn();
  shown('ManualHoldingsDialog').props.onChanged(holdingRename({ stockCode: 'A', currency: 'KRW', accountLabel: '가 묶음' }, { stockCode: 'A', accountLabel: '나 묶음' }));
  await drawn();
  assert.equal(shown('StockDetailPage').props.position.accountNickname, '나 묶음');
  await send('dashboard', { ...DASHBOARD, positions: [manual('나 묶음')] });
  assert.equal(shown('StockDetailPage').props.holding?.accountNickname, '나 묶음');
});

test('상세의 "내 보유 현황"에는 연 때의 줄이 아니라 지금 줄을 넘긴다', async (t) => {
  /* 상세의 시세 폴링이 시험을 붙들지 않게 한다 */
  const { setInterval: realInterval } = globalThis;
  globalThis.setInterval = () => 0;
  t.after(() => { globalThis.setInterval = realInterval; });
  await send('dashboard', DASHBOARD);
  shown('Holdings').props.onOpen(DASHBOARD.positions[0]);
  await drawn();
  await send('quote', quote(120, 2000));
  await flush();
  const mine = async () => elementsIn(await drawChild('StockDetailPage')).find((el) => el.type?.name === 'MyHolding').props.holding;
  assert.equal((await mine()).currentPrice, 120);
  await send('dashboard', { ...DASHBOARD, positions: [DASHBOARD.positions[1]] });
  assert.equal(await mine(), null);
});

test('값이 늦으면 머리말과 폰 안내에 마지막으로 받은 시각이 한 번씩 있고, 알림 칸에는 시각이 없다', async () => {
  await send('dashboard', DASHBOARD);
  assert.equal(await drawChild('PhoneStreamNotice'), null);
  const updated = textOf(classed('last-updated')[0]);
  assert.match(updated, /\d{2}:\d{2}:\d{2}$/);

  await fallBehind();
  assert.equal(textOf(classed('sse-late')[0]), `${LATE_TEXT} ${updated} 기준`);
  assert.equal(classed('last-updated').length, 0);
  const notice = await drawChild('PhoneStreamNotice');
  assert.equal(textOf(notice), `${LATE_TEXT} (${updated} 기준)`);
  assert.equal(notice.props['aria-hidden'], 'true');
  assert.equal(textOf(classed('stream-status-live')[0]), LATE_TEXT);

  await send('dashboard', DASHBOARD);
  assert.equal(classed('sse-late').length, 0);
  assert.equal(classed('last-updated').length, 1);
  assert.equal(await drawChild('PhoneStreamNotice'), null);
});

test('종목 상세의 보유 현황은 열려 있는 동안 대시보드의 그 줄을 따라간다', async () => {
  const usd = { ...held('K1', 'U', 10), currency: 'USD', evaluationAmountKrw: 100000 };
  const positions = [held('K1', 'A', 100), held('K2', 'A', 100), held('MANUAL:지어낸 연금', 'A', 100), usd];
  const dashboard = { ...DASHBOARD, usdKrwRate: 1000, positions };
  await send('dashboard', dashboard);
  const detail = () => shown('StockDetailPage').props;

  for (const [i, opened] of positions.entries()) {
    const price = 200 + i;
    shown('Holdings').props.onOpen(shown('Holdings').props.positions.find((p) => p.keyId === opened.keyId && p.stockCode === opened.stockCode));
    await drawn();
    const { position } = detail();
    await send('quote', { ...quote(price, 2000 + i), stockCode: opened.stockCode, currency: opened.currency });
    await flush();
    const { holding } = detail();
    assert.deepEqual([holding.keyId, holding.currentPrice, holding.evaluationAmount], [opened.keyId, price, price * 10]);
    assert.equal(holding.evaluationAmountKrw, opened.currency === 'USD' ? price * 10 * 1000 : price * 10);
    /* 어느 종목인지는 연 때의 줄 그대로라 상세가 다시 시작하지 않는다 */
    assert.equal(detail().position, position);
    detail().onBack();
    await drawn();
    assert.equal(shown('Holdings').props.positions.find((p) => p.keyId === opened.keyId && p.stockCode === opened.stockCode), holding);
  }

  /* 상세를 연 채 수량이 바뀌고, 없어졌다가, 돌아온다 */
  shown('Holdings').props.onOpen(positions[1]);
  await drawn();
  const next = (changed) => send('dashboard', { ...dashboard, positions: [positions[0], ...changed] });
  await next([{ ...positions[1], quantity: 4, currentPrice: 300, priceReadAt: 9000, evaluationAmount: 1200, evaluationAmountKrw: 1200, profitAmount: 1000 }]);
  assert.deepEqual([detail().holding.quantity, detail().holding.currentPrice, detail().holding.evaluationAmount], [4, 300, 1200]);
  await next([]);
  assert.equal(detail().holding, null);
  assert.equal(detail().position, positions[1]);
  await next([positions[1]]);
  assert.equal(detail().holding.quantity, 10);
});

test('종목검색 창의 검색 칸은 150자까지만 받는다', async () => {
  elementsIn(view.result).find((el) => el.props?.['data-tour'] === 'stock-search').props.onClick();
  await drawn();
  const input = elementsIn(await drawChild('StockSearchModal')).find((el) => el.type === 'input');
  assert.equal(input.props.maxLength, 150);
});

test('옛 배당 계획의 값이 남아 있어도 화면을 열고 탭과 직접 입력 창을 보는 것만으로는 아무것도 쓰지 않는다', async () => {
  const entry = JSON.stringify({ 'A_MANUAL:지어낸 묶음': { dps: '10', frequency: 'ANNUAL' }, A_K1: { dps: '1', frequency: 'ANNUAL' } });
  const stored = { 'investDividend:user-b': entry, investDividend: entry };
  const touched = [];
  globalThis.window.localStorage = {
    getItem: (key) => stored[key] ?? null,
    setItem: (key) => { touched.push(key); }, removeItem: (key) => { touched.push(key); },
  };
  const asked = [];
  const wrote = [];
  const { fetch } = globalThis;
  globalThis.fetch = (url, init) => { if ((init?.method ?? 'GET') !== 'GET') wrote.push(`${init.method} ${url}`); return fetch(url, init); };
  const write = (method) => async (path) => { wrote.push(`${method} ${path}`); return null; };
  const accessToken = `header.${Buffer.from(JSON.stringify({ sub: 'user-b' })).toString('base64url')}.signature`;
  globalThis.__investTestSession = { ...globalThis.__investTestSession, accessToken, api: {
    get: async (path) => { asked.push(path); return path.endsWith('/manual-holdings') ? [{ id: 'ROW1', stockCode: 'A', accountLabel: '지어낸 묶음', dividendPerShare: null }] : null; },
    post: write('POST'), put: write('PUT'), patch: write('PATCH'), delete: write('DELETE'),
  } };
  await drawn();
  await send('dashboard', { ...DASHBOARD, hasManual: true });
  for (const name of ['배당', '거래내역', '보유 종목']) { classed('tab').find((el) => textOf(el).startsWith(name)).props.onClick(); await drawn(); }
  const menu = elementsIn(view.result).flatMap((el) => Object.values(el.props ?? {})).filter(Array.isArray).flat();
  menu.find((item) => item?.key === 'manual-holdings').onClick();
  await drawn();
  assert.equal(shown('ManualHoldingsDialog').props.oldDividendKey, 'investDividend:user-b');
  assert.ok(asked.length > 0);
  assert.deepEqual(wrote, []);
  assert.deepEqual(touched.filter((key) => key.startsWith('investDividend')), []);
});

test('시장이나 계좌를 골라 둔 동안만 거래내역과 배당 탭에 전체가 보인다고 적고, 보유 종목 탭에는 없다', async () => {
  await send('dashboard', DASHBOARD);
  const note = () => classed('tab-filter-note').length;
  const open = async (name) => { classed('tab').find((el) => textOf(el).startsWith(name)).props.onClick(); await drawn(); };
  await open('배당');
  assert.equal(note(), 0);
  shown('FilterBar').props.onMarketChange('US');
  await drawn();
  assert.equal(note(), 1);
  await open('거래내역');
  assert.equal(note(), 1);
  await open('보유 종목');
  assert.equal(note(), 0);
  shown('FilterBar').props.onMarketChange('ALL');
  shown('FilterBar').props.onAccountChange('K1');
  await open('배당');
  assert.equal(note(), 1);
});

test('종목 상세: 앞 종목의 늦은 답은 버린다', async (t) => {
  const { setInterval: realInterval } = globalThis;
  globalThis.setInterval = () => 0;
  t.after(() => { globalThis.setInterval = realInterval; });
  await send('dashboard', DASHBOARD);
  shown('Holdings').props.onOpen(DASHBOARD.positions[0]);
  await drawn();
  const { React } = await loading;
  const { type, props } = shown('StockDetailPage');
  const answers = {};
  const later = (kind) => (code) => new Promise((resolve) => { answers[`${kind} ${code}`] = resolve; });
  const investApi = { getStockChart: later('chart'), getStockPrice: later('price'), getStockDetail: later('detail') };
  let stockCode = 'A';
  const page = mountHooks(React, () => type({ ...props, investApi, stockCode, position: undefined, holding: null, stockItem: { nameKr: `지어낸 ${stockCode}`, country: 'KR' } }));
  await page.settle();
  stockCode = 'B';
  await page.settle();
  answers['detail B']({ stockCode: 'B', stockName: '뒤 종목', currentPrice: 20 });
  answers['chart B']({ candles: [{ close: 1 }, { close: 2 }] });
  await page.settle();
  answers['detail A']({ stockCode: 'A', stockName: '앞 종목', currentPrice: 10 });
  answers['price A']({ currentPrice: 11 });
  answers['chart A']({ candles: [{ close: 5 }, { close: 6 }, { close: 7 }] });
  await page.settle();
  const named = (name) => elementsIn(page.result).find((el) => el.props?.className === name || el.type?.name === name);
  assert.equal(textOf(named('stock-page-stock-name')), '뒤 종목');
  assert.match(textOf(named('stock-page-price')), /^20원/);
  assert.equal(named('LineChart').props.candles.length, 2);
});
