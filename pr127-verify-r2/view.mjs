import { writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { chromium } from 'playwright';
import { newGuardedContext, assertLocalUrl } from '../../scripts/e2e-prod-guard.mjs';
const outDir = process.argv[2]; const gateway = 'http://localhost:8080'; const base = 'http://localhost:5178'; const prod = [];
async function api(method, p, body, token) { assertLocalUrl(gateway + p); const res = await fetch(gateway + p, { method, headers: { 'Content-Type': 'application/json', ...(token ? { Authorization: `Bearer ${token}` } : {}) }, body: body ? JSON.stringify(body) : undefined }); return (await res.json()).data; }
const { accessToken } = await api('POST', '/api/v1/auth/login', { loginId: 'v127admmxoq506z', password: 'Verify-pr127-2!' });
const browser = await chromium.launch(); const out = {};
for (const dark of [false, true]) {
  await api('PUT', '/api/v1/users/me/preferences', { themeModeCd: dark ? 'DARK' : 'LIGHT' }, accessToken);
  for (const w of [390, 720, 721, 1280]) {
    const name = `${w}-${dark ? 'dark' : 'light'}`;
    const ctx = await newGuardedContext(browser, { viewport: { width: w, height: 844 }, colorScheme: dark ? 'dark' : 'light', isMobile: w === 390, hasTouch: w === 390, deviceScaleFactor: 2, locale: 'ko-KR', timezoneId: 'Asia/Seoul' }, prod);
    await ctx.addInitScript((m) => { try { localStorage.setItem('mwThemeMode', m); } catch {} }, dark ? 'DARK' : 'LIGHT');
    const page = await ctx.newPage();
    await page.goto(`${base}/?accessToken=${encodeURIComponent(accessToken)}`, { waitUntil: 'domcontentloaded' });
    await page.waitForSelector('.accounts-table tbody tr', { timeout: 15000 });
    await page.waitForLoadState('networkidle', { timeout: 8000 }).catch(() => {});
    await page.waitForTimeout(500);
    await page.evaluate(() => { const h = document.querySelector('header')?.getBoundingClientRect().height ?? 0; const t = document.querySelector('.panel[data-tour="account-table"] .panel-header-row'); window.scrollTo(0, t.getBoundingClientRect().top + scrollY - h - 8); });
    await page.waitForTimeout(400);
    await page.screenshot({ path: join(outDir, `table-view-${name}.png`) });
    if (w === 1280) {
      out[name] = await page.evaluate(() => { const wrap = document.querySelector('.accounts-table').closest('.mw-table-wrap-scroll'); const st = () => Math.max(...[...document.querySelectorAll('.accounts-table tbody tr')].filter(tr=>tr.style.display!=='none').map((tr) => tr.children[2].querySelector('button').getBoundingClientRect().right)); const withLong = st(); const row = [...document.querySelectorAll('.accounts-table tbody tr')].find((tr) => tr.children[0].textContent.startsWith('v127r2very')); row.style.display = 'none'; const th = document.querySelectorAll('.accounts-table thead th')[2].getBoundingClientRect(); return { wrapRight: Math.round(wrap.getBoundingClientRect().right), statusBtnRightWithLongId: Math.round(withLong), statusBtnRightWithoutLongId: Math.round(st()), statusThWithoutLongId: [Math.round(th.left), Math.round(th.right)], scrollWidthWithoutLongId: wrap.scrollWidth }; });
    }
    await ctx.close();
  }
}
await browser.close(); out.prodRequests = prod.length;
writeFileSync(join(outDir, 'view-report.json'), JSON.stringify(out, null, 2)); console.log(JSON.stringify(out)); console.log(`운영 도메인 요청: ${prod.length}건`);
