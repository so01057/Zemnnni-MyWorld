/*
 * 스트림에서 화면까지 이어지는 자리(App.jsx). 실제 App을 작은 실행기로 돌리고 스트림 응답만 지어낸다.
 * 자식 컴포넌트는 그리지 않으므로 App이 자식에게 넘긴 것을 본다. 종목과 금액은 모두 지어낸 것이다.
 */
import { afterEach, beforeEach, test } from 'node:test';
import assert from 'node:assert/strict';
import { elementsIn, mountHooks, textOf } from '../../myworld-ui-common/src/testing/mountHooks.js';
import { QUOTE_FLUSH_MS } from './dashboard/quoteBoard.js';
import { loadApp } from './testing/loadApp.js';

const loading = loadApp();
const real = { fetch: globalThis.fetch, setTimeout: globalThis.setTimeout, clearTimeout: globalThis.clearTimeout };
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
let flushes;
let view;

beforeEach(async () => {
  streams = [];
  /* 미뤄 둔 화면 넘기기만 손으로 돌린다. 다른 타이머는 그대로다 */
  flushes = new Set();
  globalThis.setTimeout = (run, ms, ...rest) => {
    if (ms !== QUOTE_FLUSH_MS) return real.setTimeout(run, ms, ...rest);
    const timer = { run };
    flushes.add(timer);
    return timer;
  };
  globalThis.clearTimeout = (timer) => { if (!flushes.delete(timer)) real.clearTimeout(timer); };
  globalThis.fetch = async (url, init) => {
    if (!String(url).includes('/dashboard/stream')) return new Response('{}', { status: 200 });
    const body = new ReadableStream({
      start(controller) {
        streams.push((event, data) => controller.enqueue(new TextEncoder().encode(`event:${event}\ndata:${JSON.stringify(data)}\n\n`)));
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
  for (const name of ['localStorage', 'window', 'document', '__investTestSession']) delete globalThis[name];
});

/* 스트림의 조각을 읽고 그 뒤의 그리기까지 끝낸다 */
async function drawn() {
  await view.settle();
  await view.settle();
}
async function send(event, data) {
  streams.at(-1)(event, data);
  await drawn();
}
async function flush() {
  [...flushes].forEach((timer) => { flushes.delete(timer); timer.run(); });
  await drawn();
}
async function logOut() {
  globalThis.__investTestSession = { ...globalThis.__investTestSession, ...LOGGED_OUT };
  await drawn();
}
const shown = (name) => elementsIn(view.result).find((el) => el.type?.name === name);
const quote = (currentPrice, receivedAt) => ({ stockCode: 'A', currentPrice, change: null, changeRate: null, currency: 'KRW', time: '', receivedAt });

test('스트림의 시세가 요약과 보유 종목까지 가고, "시세 실시간"은 시세를 받은 뒤에만 보인다', async () => {
  const live = () => textOf(elementsIn(view.result).find((el) => el.props?.className?.startsWith('sse-live')));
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
  assert.equal(flushes.size, 1);
  await logOut();
  assert.equal(flushes.size, 0);
});
