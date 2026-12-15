#!/usr/bin/env node
/*
 * 로컬 검증이 운영 도메인(zemnnni.com 과 그 서브도메인)으로 요청을 보내지 않게 막고 센다.
 * Playwright로 화면을 여는 검증은 browser.newContext 대신 newGuardedContext 를 쓴다.
 *
 *   import { newGuardedContext, isProdUrl, assertLocalUrl } from './e2e-prod-guard.mjs';
 *   const prod = [];
 *   const context = await newGuardedContext(browser, { viewport }, prod);
 *   ...
 *   if (prod.length) 실패로 보고한다(운영 도메인 요청: N건).
 *
 * 막는 범위
 *   - 서비스 워커를 끈다(serviceWorkers: 'block'). 서비스 워커가 보낸 요청은 context.route 를 거치지 않는다.
 *   - 페이지의 fetch, XHR, EventSource, 이미지·스크립트 같은 리소스 요청은 context.route 에서 끊고 센다.
 *   - WebSocket 은 context.routeWebSocket 에서 끊고 센다.
 *   - 그래도 route 를 비켜 간 요청이 있으면 request 이벤트로 함께 센다.
 * 막지 못하는 범위: page.request, context.request(APIRequestContext), node 의 fetch, curl.
 *   이것들은 브라우저 밖에서 나가므로 보내기 전에 assertLocalUrl(url)로 주소를 확인한다.
 *
 *   node scripts/e2e-prod-guard.mjs --self-test    실제 운영 주소로 요청하지 않고 동작을 확인한다
 */
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';

export const PROD_HOST = /(^|\.)zemnnni\.com\.?$/i;

export function isProdUrl(url, pattern = PROD_HOST) {
  try {
    return pattern.test(new URL(url).hostname);
  } catch {
    return false;
  }
}

export function assertLocalUrl(url, pattern = PROD_HOST) {
  if (isProdUrl(url, pattern)) throw new Error(`운영 도메인으로는 요청하지 않는다: ${url}`);
  return url;
}

export async function newGuardedContext(browser, options = {}, sink = [], pattern = PROD_HOST) {
  const context = await browser.newContext({ ...options, serviceWorkers: 'block' });
  const counted = new WeakSet();
  const note = (request, how) => {
    if (counted.has(request)) return;
    counted.add(request);
    sink.push({ url: request.url(), how });
  };
  await context.route((u) => pattern.test(u.hostname), (route) => {
    note(route.request(), 'blocked');
    return route.abort('blockedbyclient');
  });
  await context.routeWebSocket((u) => pattern.test(u.hostname), (ws) => {
    sink.push({ url: ws.url(), how: 'websocket-blocked' });
    return ws.close();
  });
  context.on('request', (request) => {
    if (!isProdUrl(request.url(), pattern)) return;
    setTimeout(() => note(request, 'bypassed-route'), 0);
  });
  return context;
}

async function selfTest() {
  const require = createRequire(import.meta.url);
  const assert = require('node:assert/strict');
  const http = require('node:http');

  assert.equal(isProdUrl('https://api.zemnnni.com/api/v1/invest/dashboard'), true);
  assert.equal(isProdUrl('https://zemnnni.com/'), true);
  assert.equal(isProdUrl('wss://api.zemnnni.com/ws'), true);
  assert.equal(isProdUrl('https://API.ZEMNNNI.COM./x'), true);
  assert.equal(isProdUrl('http://localhost:8080/api/v1/invest/dashboard'), false);
  assert.equal(isProdUrl('https://notzemnnni.com/'), false);
  assert.equal(isProdUrl('https://zemnnni.com.example.org/'), false);
  assert.equal(isProdUrl('not a url'), false);
  assert.throws(() => assertLocalUrl('https://api.zemnnni.com/x'));
  assert.equal(assertLocalUrl('http://localhost:8080/x'), 'http://localhost:8080/x');
  console.log('  ✓ 주소 판별');

  /* 운영 주소를 실제로 건드리지 않도록 브라우저 검사는 .invalid 도메인을 운영 도메인 자리에 둔다 */
  const fake = /(^|\.)prod-guard\.invalid$/i;
  const target = 'http://api.prod-guard.invalid';
  const page = `<!doctype html><script>
    navigator.serviceWorker && navigator.serviceWorker.register('/sw.js').then(() => document.title = 'sw-registered', () => document.title = 'sw-blocked');
    fetch('${target}/fetch').catch(() => {});
    const x = new XMLHttpRequest(); x.open('GET', '${target}/xhr'); x.onerror = () => {}; x.send();
    const es = new EventSource('${target}/stream'); es.onerror = () => es.close();
    const img = new Image(); img.src = '${target}/img.png';
    try { new WebSocket('ws://api.prod-guard.invalid/ws'); } catch {}
    fetch('/local').catch(() => {});
  </script>`;
  const local = [];
  const server = http.createServer((req, res) => {
    local.push(req.url);
    if (req.url === '/sw.js') { res.writeHead(200, { 'Content-Type': 'text/javascript' }); return res.end(''); }
    res.writeHead(200, { 'Content-Type': 'text/html' });
    res.end(req.url === '/' ? page : 'ok');
  });
  await new Promise((r) => server.listen(0, '127.0.0.1', r));
  const { chromium } = require('playwright');
  const browser = await chromium.launch();
  try {
    const sink = [];
    const context = await newGuardedContext(browser, {}, sink, fake);
    const p = await context.newPage();
    await p.goto(`http://127.0.0.1:${server.address().port}/`);
    await p.waitForTimeout(1500);
    const urls = sink.map((s) => s.url).sort();
    console.log(`  막힌 요청 ${sink.length}건:`);
    for (const s of sink) console.log(`    ${s.how} ${s.url}`);
    for (const path of ['/fetch', '/xhr', '/stream', '/img.png']) assert.ok(urls.includes(`${target}${path}`), `${path} 가 막히지 않았다`);
    assert.ok(urls.some((u) => u.startsWith('ws://api.prod-guard.invalid/ws')), 'WebSocket 이 막히지 않았다');
    assert.ok(local.includes('/local'), '로컬 요청까지 막혔다');
    assert.ok(!local.includes('/sw.js'), '서비스 워커가 등록됐다');
    await context.close();
  } finally {
    await browser.close();
    server.close();
  }
  console.log('✓ e2e-prod-guard 자체 검사 통과');
}

if (process.argv[1] === fileURLToPath(import.meta.url) && process.argv[2] === '--self-test') await selfTest();
