/* PR #147 검증용 측정 스크립트 (로컬 전용). 사용: node measure.mjs <label> <baseUrl> <outDir> */
import { chromium } from 'playwright';
import fs from 'node:fs';
import path from 'node:path';
import { newGuardedContext, assertLocalUrl } from '../../scripts/e2e-prod-guard.mjs';

const [label, base, outDir] = process.argv.slice(2);
const gateway = 'http://localhost:8080';
assertLocalUrl(base); assertLocalUrl(gateway);
fs.mkdirSync(outDir, { recursive: true });

async function api(method, p, body, token) {
  const res = await fetch(gateway + p, {
    method, headers: { 'Content-Type': 'application/json', ...(token ? { Authorization: `Bearer ${token}` } : {}) },
    body: body ? JSON.stringify(body) : undefined,
  });
  const text = await res.text();
  let json = null; try { json = JSON.parse(text); } catch { /* not json */ }
  return { status: res.status, json };
}

const loginId = `p147${label}${Date.now().toString(36)}`;
const password = 'Pr147-test-1!';
let r = await api('POST', '/api/v1/users', { loginId, password, nickname: 'p147' });
if (r.status >= 300) throw new Error(`signup ${r.status} ${JSON.stringify(r.json)}`);
r = await api('POST', '/api/v1/auth/login', { loginId, password });
const token = r.json?.data?.accessToken;
if (!token) throw new Error(`login ${r.status}`);
r = await api('POST', '/api/v1/invest/membership/join', {}, token);
console.log(`[${label}] user ${loginId} join ${r.status}`);

const pos = (o) => ({ accountNickname: '모의계좌', brokerCode: 'TOSS', keyId: 'KEY1', quantity: 10, weight: 50, ...o });
const DASH = {
  hasKeys: true, usdKrwRate: 1380,
  totalEvaluation: 2000000, totalPurchase: 1900000, totalProfit: 100000, totalProfitRate: 5.26,
  domesticEvaluationKrw: 700000, domesticProfitKrw: -20000, domesticProfitRate: -2.78,
  foreignEvaluationKrw: 1300000, foreignEvaluationUsd: 942, foreignProfitKrw: 120000, foreignProfitRate: 10.17,
  positions: [
    pos({ stockCode: 'IBM', stockName: 'IBM', currency: 'USD', country: 'US', market: 'NYSE', avgPrice: 180, currentPrice: 200, evaluationAmount: 2000, evaluationAmountKrw: 2760000, profitAmount: 200, profitRate: 11.1 }),
    pos({ stockCode: '005930', stockName: '삼성전자', currency: 'KRW', country: 'KR', market: 'KOSPI', avgPrice: 72000, currentPrice: 70000, evaluationAmount: 700000, evaluationAmountKrw: 700000, profitAmount: -20000, profitRate: -2.78 }),
  ],
  brokerAssets: [], transactions: [], failedBrokers: [],
};
const ok = (data) => ({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data }) });
const SEARCH = [
  ['AAPL', 'Apple', 'NASDAQ', 'US'], ['IBM', 'IBM', 'NYSE', 'US'], ['SPY', 'SPDR', 'AMEX', 'US'],
  ['VOO', 'Vanguard', 'NYSE ARCA', 'US'], ['005930', '삼성전자', 'KOSPI', 'KR'], ['035720', '카카오', 'KOSDAQ', 'KR'],
].map(([stockCode, name, market, country]) => ({ stockCode, nameEn: name, nameKr: country === 'KR' ? name : null, market, country }));
const candles = Array.from({ length: 20 }, (_, i) => ({ time: `2026-12-16T${String(9 + Math.floor(i / 4)).padStart(2, '0')}:${String((i % 4) * 15).padStart(2, '0')}:00`, open: 190 + i, high: 191 + i, low: 189 + i, close: 190 + i, volume: 1000 }));
const ORDER = {
  success: { status: 'ACCEPTED', orderId: 'ORD-20261216-0001', message: '주문이 접수되었습니다.' },
  failed: { status: 'FAILED', orderId: null, message: '주문 가능 금액이 부족합니다.' },
  mock: { status: 'MOCK', orderId: 'MOCK-TOSS-1765850000000', message: '모의 주문으로 처리되었습니다.' },
};

const pageScript = `(() => {
  const DASH = ${JSON.stringify(DASH)};
  class FakeES { constructor(url){ this.url=url; this.l={}; this.readyState=1; setTimeout(()=>{ this.onopen&&this.onopen({}); (this.l.dashboard||[]).forEach(f=>f({data:JSON.stringify(DASH)})); },150); }
    addEventListener(t,f){ (this.l[t]=this.l[t]||[]).push(f); } removeEventListener(){} close(){ this.readyState=2; } }
  window.EventSource = FakeES;
})();`;

/* 실제 렌더된 바탕: 투명이면 부모로 올라가 처음 불투명 바탕을 쓴다(알파는 합성) */
const measureFn = (sel) => {
  const parse = (s) => { const m = s.match(/rgba?\(([^)]+)\)/); if (!m) return null; const p = m[1].split(/[ ,/]+/).filter(Boolean).map(Number); return { r: p[0], g: p[1], b: p[2], a: p[3] ?? 1 }; };
  const hex = (c) => '#' + [c.r, c.g, c.b].map((v) => Math.round(v).toString(16).padStart(2, '0')).join('');
  const lum = (c) => { const f = (v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; }; return 0.2126 * f(c.r) + 0.7152 * f(c.g) + 0.0722 * f(c.b); };
  const over = (fg, bg) => ({ r: fg.r * fg.a + bg.r * (1 - fg.a), g: fg.g * fg.a + bg.g * (1 - fg.a), b: fg.b * fg.a + bg.b * (1 - fg.a), a: 1 });
  const els = [...document.querySelectorAll(sel)];
  return els.map((el) => {
    const cs = getComputedStyle(el);
    const layers = []; let n = el;
    while (n && n.nodeType === 1) { const b = parse(getComputedStyle(n).backgroundColor); if (b && b.a > 0) { layers.push(b); if (b.a >= 1) break; } n = n.parentElement; }
    let bg = { r: 255, g: 255, b: 255, a: 1 };
    for (const l of layers.reverse()) bg = over(l, bg);
    let fg = parse(cs.color); fg = over(fg, bg);
    const L1 = lum(fg), L2 = lum(bg);
    const rect = el.getBoundingClientRect();
    return { sel, text: el.textContent.trim().slice(0, 40), color: hex(fg), bg: hex(bg), ratio: +(((Math.max(L1, L2) + 0.05) / (Math.min(L1, L2) + 0.05)).toFixed(2)),
      fontSize: cs.fontSize, fontWeight: cs.fontWeight, display: cs.display, visible: rect.width > 0 && rect.height > 0 && cs.visibility !== 'hidden',
      role: el.getAttribute('role'), ariaHidden: el.getAttribute('aria-hidden'), border: cs.borderTopColor };
  });
};

const browser = await chromium.launch();
const prodRequests = [];
const externalBlocked = new Set();
const results = { label, base, loginId, variants: {} };
const VARIANTS = [
  { name: 'light-1280', vw: 1280, vh: 900, dark: false }, { name: 'dark-1280', vw: 1280, vh: 900, dark: true },
  { name: 'light-390', vw: 390, vh: 844, dark: false, mobile: true }, { name: 'dark-390', vw: 390, vh: 844, dark: true, mobile: true },
];
const errors = [];
for (const v of VARIANTS.filter((x) => !process.env.ONLY || x.name === process.env.ONLY)) {
  const out = {}; results.variants[v.name] = out;
  const theme = v.dark ? 'DARK' : 'LIGHT';
  await api('PUT', '/api/v1/users/me/preferences', { themeModeCd: theme }, token);
  const ctx = await newGuardedContext(browser, { viewport: { width: v.vw, height: v.vh }, colorScheme: v.dark ? 'dark' : 'light', isMobile: !!v.mobile, hasTouch: !!v.mobile, deviceScaleFactor: v.mobile ? 2 : 1, locale: 'ko-KR', timezoneId: 'Asia/Seoul' }, prodRequests);
  await ctx.addInitScript((m) => { try { localStorage.setItem('mwThemeMode', m); } catch { /* none */ } }, theme);
  await ctx.addInitScript(pageScript);
  /* 외부 호스트는 모두 막는다(시세·증권 API, CDN) */
  await ctx.route((u) => !['localhost', '127.0.0.1'].includes(u.hostname), (route) => { externalBlocked.add(new URL(route.request().url()).hostname); return route.abort(); });
  let orderMode = 'success';
  const orderCalls = [];
  await ctx.route(/localhost:8080\/api\/v1\/invest\/orders/, (route) => { orderCalls.push({ mode: orderMode, body: route.request().postDataJSON() }); return route.fulfill(ok(ORDER[orderMode])); });
  await ctx.route(/localhost:8080\/api\/v1\/invest\/dashboard(\?|$)/, (route) => route.fulfill(ok(DASH)));
  await ctx.route(/localhost:8080\/api\/v1\/invest\/broker-keys/, (route) => route.fulfill(ok([{ keyId: 'KEY1', brokerCode: 'TOSS', accountNickname: '모의계좌', mockYn: 'Y' }])));
  await ctx.route(/localhost:8080\/api\/v1\/invest\/notification/, (route) => route.fulfill(ok({ enabled: false, items: [] })));
  await ctx.route(/localhost:8080\/api\/v1\/invest\/stocks\/search/, (route) => route.fulfill(ok(SEARCH)));
  await ctx.route(/localhost:8080\/api\/v1\/invest\/stocks\/[^/]+\/chart/, (route) => route.fulfill(ok({ candles, prevClose: 188 })));
  await ctx.route(/localhost:8080\/api\/v1\/invest\/stocks\/[^/]+\/price/, (route) => route.fulfill(ok({ currentPrice: 209, priceChange: 21, priceChangeRate: 11.17, marketState: 'REGULAR' })));
  await ctx.route(/localhost:8080\/api\/v1\/invest\/stocks\/[^/]+\/detail/, (route) => route.fulfill(ok({ stockCode: 'IBM', nameEn: 'IBM', market: 'NYSE', country: 'US', currentPrice: 200 })));
  const page = await ctx.newPage();
  page.on('pageerror', (e) => errors.push(`[${v.name}] pageerror ${e.message}`));
  const shot = (n) => page.screenshot({ path: path.join(outDir, `${label}-${v.name}-${n}.png`) });
  try {
    await page.goto(`${base}/?accessToken=${encodeURIComponent(token)}`, { waitUntil: 'domcontentloaded' });
    await page.waitForSelector('.kpi-row', { timeout: 20000 });
    await page.waitForTimeout(1200);
    out.dataTheme = await page.evaluate(() => document.documentElement.getAttribute('data-theme'));
    out.sseLive = await page.evaluate(measureFn, '.sse-live');
    out.kpiSub = await page.evaluate(measureFn, '.kpi-sub');
    out.kpiValue = await page.evaluate(measureFn, '.kpi-value');
    await shot('dashboard');

    /* 시장 배지 6종: 검색 드롭다운 */
    await page.click('[data-tour="stock-search"]');
    await page.fill('.stock-search-input', 'a');
    await page.waitForSelector('.stock-dropdown .stock-mkt-badge', { timeout: 10000 });
    await page.waitForTimeout(300);
    out.badges = await page.evaluate(measureFn, '.stock-dropdown .stock-mkt-badge');
    out.badgeClasses = await page.evaluate(() => [...document.querySelectorAll('.stock-dropdown .stock-mkt-badge')].map((e) => e.className));
    await shot('badges');
    await page.keyboard.press('Escape');
    await page.waitForTimeout(300);

    /* 보유 IBM → 상세 → 매수 → 주문 결과 세 가지 */
    const row = page.locator('tr.clickable-row:visible, .position-card:visible').filter({ hasText: 'IBM' }).first();
    await row.click();
    await page.waitForSelector('.order-bar-btn.buy', { timeout: 15000 });
    await page.waitForTimeout(1500);
    out.liveBadge = await page.evaluate(measureFn, '.live-badge');
    out.detailBadge = await page.evaluate(measureFn, '.stock-mkt-badge');
    await shot('stock');
    for (const mode of ['success', 'failed', 'mock']) {
      orderMode = mode;
      await page.click('.order-bar-btn.buy');
      await page.waitForSelector('.order-modal', { timeout: 5000 });
      const inputs = page.locator('.order-modal input.form-input');
      await inputs.last().fill('1');
      await page.click('.order-submit-btn');
      await page.waitForSelector('.order-result', { timeout: 5000 });
      await page.waitForTimeout(300);
      out[`order_${mode}`] = {
        box: await page.evaluate(measureFn, '.order-result'),
        msg: await page.evaluate(measureFn, '.order-result-msg > span:not(.order-mock-badge):not(.error-notice-icon), .order-result > span:not(.order-mock-badge)'),
        id: await page.evaluate(measureFn, '.order-result-id, .order-result > div'),
        icon: await page.evaluate(measureFn, '.order-result .error-notice-icon'),
        mockBadge: await page.evaluate(measureFn, '.order-result .order-mock-badge'),
        boxBg: await page.evaluate(() => getComputedStyle(document.querySelector('.order-result')).backgroundColor),
      };
      await page.locator('.order-result').scrollIntoViewIfNeeded();
      await page.locator('.order-modal').screenshot({ path: path.join(outDir, `${label}-${v.name}-order-${mode}.png`) });
      await page.locator('.modal-backdrop').click({ position: { x: 3, y: 3 } });
      await page.waitForTimeout(300);
    }
    out.orderCalls = orderCalls.length;
  } catch (e) {
    errors.push(`[${v.name}] ${e.message.split('\n').slice(0,12).join(' | ')}`);
    await shot('error').catch(() => {});
  }
  await ctx.close();
}
await browser.close();
results.errors = errors;
results.prodRequests = prodRequests.length;
results.externalBlocked = [...externalBlocked];
fs.writeFileSync(path.join(outDir, `${label}-results.json`), JSON.stringify(results, null, 2));
console.log(`[${label}] 운영 도메인 요청: ${prodRequests.length}건, 막은 외부 호스트: ${[...externalBlocked].join(',') || '없음'}, 오류 ${errors.length}`);
errors.forEach((e) => console.log(e));
