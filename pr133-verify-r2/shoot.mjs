/* PR #133 재검증(5085b24): .btn-retry 기본·hover·focus-visible. 로컬 스택(8080) + 컨테이너 admin PR(5188). 사용: node .dev/pr133r2/shoot.mjs <outDir> */
import { execFileSync } from 'node:child_process';
import { mkdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { chromium } from 'playwright';
import { newGuardedContext, assertLocalUrl } from '../../scripts/e2e-prod-guard.mjs';

const [outDir] = process.argv.slice(2);
mkdirSync(outDir, { recursive: true });
const gateway = 'http://localhost:8080';
const base = 'http://localhost:5188';
assertLocalUrl(base);
const prod = [];
async function api(method, p, body, token) {
  assertLocalUrl(gateway + p);
  const res = await fetch(gateway + p, { method, headers: { 'Content-Type': 'application/json', ...(token ? { Authorization: `Bearer ${token}` } : {}) }, body: body ? JSON.stringify(body) : undefined });
  const json = await res.json().catch(() => null);
  if (!res.ok || json?.success === false) throw new Error(`${method} ${p} ${res.status} ${JSON.stringify(json)}`);
  return json?.data;
}
const sql = (q) => execFileSync('docker', ['exec', '-i', 'myworld-dev-pg', 'psql', '-U', 'postgres', '-d', 'myworld_auth', '-v', 'ON_ERROR_STOP=1', '-qAt', '-c', q], { encoding: 'utf8' });
const ulid = () => { const a = '0123456789abcdefghjkmnpqrstvwxyz'; let s = Date.now().toString(32).padStart(10, '0'); for (let i = 0; i < 16; i++) s += a[Math.floor(Math.random() * 32)]; return s.slice(0, 26); };
const sfx = Date.now().toString(36);
const pw = 'Verify-pr133-2!';
const adminId = `v133r2${sfx}`;
await api('POST', '/api/v1/users', { loginId: adminId, password: pw, nickname: '재검증관리자' });
let { accessToken } = await api('POST', '/api/v1/auth/login', { loginId: adminId, password: pw });
const sub = JSON.parse(Buffer.from(accessToken.split('.')[1], 'base64url').toString()).sub;
sql(`INSERT INTO auth_user_roles (id, user_id, role_id, creator, create_dt) SELECT '${ulid()}', '${sub}', id, 'verify-pr133-r2', now() FROM auth_roles WHERE role_name = 'ROLE_ADMIN' ON CONFLICT DO NOTHING`);
({ accessToken } = await api('POST', '/api/v1/auth/login', { loginId: adminId, password: pw }));

const lum = (c) => { const [r, g, b] = c.slice(0, 3).map((v) => { const s = v / 255; return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4; }); return 0.2126 * r + 0.7152 * g + 0.0722 * b; };
const ratio = (a, b) => { const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p); return +((x + 0.05) / (y + 0.05)).toFixed(2); };
const hex = (c) => '#' + c.slice(0, 3).map((v) => Math.round(v).toString(16).padStart(2, '0')).join('');

function state() {
  const parse = (c) => { const m = c && c.match(/rgba?\(([^)]+)\)/); if (!m) return null; const p = m[1].split(/[ ,/]+/).filter(Boolean).map(Number); return [p[0], p[1], p[2], p.length > 3 ? p[3] : 1]; };
  const over = (top, under) => under.map((v, i) => top[i] * top[3] + v * (1 - top[3]));
  const bgOf = (el) => { const layers = []; for (let e = el; e; e = e.parentElement) { const c = parse(getComputedStyle(e).backgroundColor); if (c && c[3] > 0) { layers.push(c); if (c[3] >= 1) break; } } let out = [255, 255, 255]; for (const l of layers.reverse()) out = over(l, out); return out; };
  const b = document.querySelector('.error-banner .btn-retry'); const cs = getComputedStyle(b);
  let bg = bgOf(b);
  const img = cs.backgroundImage; const g = img.match(/rgba?\([^)]+\)/);
  if (g) bg = over(parse(g[0]), bg);
  const banner = document.querySelector('.error-banner');
  return { text: b.textContent.trim(), colorRaw: cs.color, bgColorRaw: cs.backgroundColor, bgImageRaw: img, borderRaw: `${cs.borderTopWidth} ${cs.borderTopStyle} ${cs.borderTopColor}`, opacity: cs.opacity, outline: `${cs.outlineWidth} ${cs.outlineStyle} ${cs.outlineColor}`, outlineOffset: cs.outlineOffset, boxShadow: cs.boxShadow, focusVisible: b.matches(':focus-visible'), active: document.activeElement === b, hover: b.matches(':hover'), color: parse(cs.color), border: parse(cs.borderTopColor), outlineColor: parse(cs.outlineColor), bg: bg.map(Math.round), behind: bgOf(b.parentElement).map(Math.round), bannerRole: banner.getAttribute('role'), bannerText: banner.textContent.trim().slice(0, 60) };
}
async function samplePixel(page, loc) {
  /* 실제 렌더링 픽셀: 버튼 위쪽 가운데(테두리 1px 안, 글자 위 여백, 2배율 기준 y=6) */
  const buf = await loc.screenshot();
  return page.evaluate(async (b64) => { const img = new Image(); img.src = 'data:image/png;base64,' + b64; await img.decode(); const c = document.createElement('canvas'); c.width = img.width; c.height = img.height; const x = c.getContext('2d'); x.drawImage(img, 0, 0); return [...x.getImageData(Math.floor(img.width / 2), 6, 1, 1).data].slice(0, 3); }, buf.toString('base64'));
}
const summarize = (s, px) => ({ ...s, colorHex: hex(s.color), bgHex: hex(s.bg), behindHex: hex(s.behind), textRatio: ratio(s.color, s.bg), borderVsBehind: ratio(s.border, s.behind), borderVsBtn: ratio(s.border, s.bg), outlineVsBehind: s.outlineColor ? ratio(s.outlineColor, s.behind) : null, pixel: px && hex(px), textVsPixel: px && ratio(s.color, px), color: undefined, border: undefined, outlineColor: undefined, bg: undefined, behind: undefined });

const browser = await chromium.launch();
const report = { head: '5085b24', adminId, variants: {} };
for (const dark of [false, true]) {
  await api('PUT', '/api/v1/users/me/preferences', { themeModeCd: dark ? 'DARK' : 'LIGHT' }, accessToken);
  for (const w of [1280, 390]) {
    const name = `${w}-${dark ? 'dark' : 'light'}`;
    const r = (report.variants[name] = {});
    const ctx = await newGuardedContext(browser, { viewport: { width: w, height: w === 390 ? 844 : 900 }, colorScheme: dark ? 'dark' : 'light', isMobile: w === 390, hasTouch: w === 390, deviceScaleFactor: 2, locale: 'ko-KR', timezoneId: 'Asia/Seoul' }, prod);
    await ctx.addInitScript((m) => { try { localStorage.setItem('mwThemeMode', m); localStorage.setItem('myworld-onboarding-admin', 'done'); } catch {} }, dark ? 'DARK' : 'LIGHT');
    const page = await ctx.newPage();
    const errs = []; page.on('pageerror', (e) => errs.push(e.message));
    await page.goto(`${base}/?accessToken=${encodeURIComponent(accessToken)}`, { waitUntil: 'domcontentloaded' });
    await page.waitForSelector('.accounts-table tbody tr', { timeout: 15000 });
    await page.waitForLoadState('networkidle', { timeout: 8000 }).catch(() => {});
    await page.route('**/api/v1/users?**', (route) => route.request().method() === 'GET' ? route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, message: '검증용 서버 오류' }) }) : route.continue());
    await page.locator('.btn-refresh', { hasText: '새로고침' }).first().click();
    await page.waitForSelector('.error-banner .btn-retry', { timeout: 8000 });
    await page.waitForTimeout(500);
    await page.evaluate(() => window.scrollTo(0, 0));
    const btn = page.locator('.error-banner .btn-retry');
    const banner = page.locator('.error-banner');
    await page.mouse.move(1, 1); await page.waitForTimeout(300);
    r.default = summarize(await page.evaluate(state), await samplePixel(page, btn));
    await banner.screenshot({ path: join(outDir, `retry-default-${name}.png`) });
    await btn.hover(); await page.waitForTimeout(400);
    r.hover = summarize(await page.evaluate(state), await samplePixel(page, btn));
    await banner.screenshot({ path: join(outDir, `retry-hover-${name}.png`) });
    await page.mouse.move(1, 1); await page.waitForTimeout(300);
    await banner.evaluate((el) => { el.tabIndex = -1; el.focus(); });
    await page.keyboard.press('Tab'); await page.waitForTimeout(300);
    r.focus = summarize(await page.evaluate(state), null);
    await banner.screenshot({ path: join(outDir, `retry-focus-${name}.png`) });
    await banner.evaluate((el) => el.removeAttribute('tabindex'));
    await page.screenshot({ path: join(outDir, `banner-${name}.png`) });
    r.pageErrors = errs;
    await ctx.close();
  }
}
await browser.close();
report.prodRequests = prod.length;
writeFileSync(join(outDir, 'report.json'), JSON.stringify(report, null, 2));
console.log(`운영 도메인 요청: ${prod.length}건`);
