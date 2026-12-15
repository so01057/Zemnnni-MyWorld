import { chromium } from 'playwright';
import { newGuardedContext, assertLocalUrl } from '../../scripts/e2e-prod-guard.mjs';
const GW = 'http://localhost:8080', APP = 'http://localhost:5184';
const sink = [];
async function api(m, p, b, t) { const r = await fetch(assertLocalUrl(GW + p), { method: m, headers: { 'Content-Type': 'application/json', ...(t ? { Authorization: `Bearer ${t}` } : {}) }, body: b === undefined ? undefined : JSON.stringify(b) }); return (await r.json()).data; }
const id = 'r3probe' + Date.now().toString(36);
await api('POST', '/api/v1/users', { loginId: id, password: 'Screen-test-1!', nickname: 'p' });
const { accessToken } = await api('POST', '/api/v1/auth/login', { loginId: id, password: 'Screen-test-1!' });
await api('POST', '/api/v1/membership/join', undefined, accessToken);
const browser = await chromium.launch();
for (const fix of [false, true]) {
  const ctx = await newGuardedContext(browser, { viewport: { width: 1280, height: 860 } }, sink);
  await ctx.addInitScript((fix) => {
    window.__log = [];
    document.addEventListener('focusin', (e) => window.__log.push('focusin:' + (e.target.getAttribute?.('aria-label') || e.target.textContent || '').trim().slice(0, 12)), true);
    document.addEventListener('focusout', (e) => window.__log.push('focusout:' + (e.target.getAttribute?.('aria-label') || e.target.textContent || '').trim().slice(0, 12)), true);
    if (fix) window.addEventListener('mousedown', (e) => { if (e.target.hasAttribute?.('data-modal-layer')) e.preventDefault(); }, true);
  }, fix);
  const page = await ctx.newPage();
  await page.goto(`${APP}/?accessToken=${accessToken}`);
  const more = page.getByRole('button', { name: '더보기' });
  await more.waitFor(); await page.waitForTimeout(600);
  await more.click(); await page.waitForTimeout(300);
  await page.locator('.pf-more-item', { hasText: '앱 아이콘' }).click();
  await page.getByRole('dialog').waitFor(); await page.waitForTimeout(300);
  await page.evaluate(() => { window.__log = []; });
  await page.mouse.click(200, 430);
  await page.waitForTimeout(500);
  const a = await page.evaluate(() => ({ active: document.activeElement.tagName + ':' + (document.activeElement.textContent || '').trim().slice(0, 10), log: window.__log, dialogs: document.querySelectorAll('[role=dialog]').length }));
  console.log(fix ? 'preventDefault 적용:' : 'PR 그대로:', JSON.stringify(a));
  await ctx.close();
}
await browser.close();
console.log('운영 도메인 요청:', sink.length);
