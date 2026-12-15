/* PR #127 재검증(18d3e4f). 로컬 스택(8080) + 컨테이너 admin(5178). 사용: node .dev/pr127r2/shoot.mjs <outDir> */
import { execFileSync } from 'node:child_process';
import { mkdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { chromium } from 'playwright';
import { newGuardedContext, assertLocalUrl } from '../../scripts/e2e-prod-guard.mjs';

const [outDir] = process.argv.slice(2);
mkdirSync(outDir, { recursive: true });
const gateway = 'http://localhost:8080';
const base = 'http://localhost:5178';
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
const pw = 'Verify-pr127-2!';
const adminId = `v127adm${sfx}`;
await api('POST', '/api/v1/users', { loginId: adminId, password: pw, nickname: '검증관리자' });
let { accessToken } = await api('POST', '/api/v1/auth/login', { loginId: adminId, password: pw });
const sub = JSON.parse(Buffer.from(accessToken.split('.')[1], 'base64url').toString()).sub;
sql(`INSERT INTO auth_user_roles (id, user_id, role_id, creator, create_dt) SELECT '${ulid()}', '${sub}', id, 'verify-pr127r2', now() FROM auth_roles WHERE role_name = 'ROLE_ADMIN' ON CONFLICT DO NOTHING`);
({ accessToken } = await api('POST', '/api/v1/auth/login', { loginId: adminId, password: pw }));

const longNick = '아주긴닉네임을가진검증용사용자계정입니다';
const longId = `v127r2verylongloginidaccount${sfx}`;
const withdrawId = `v127wd${sfx}`;
await api('POST', '/api/v1/users', { loginId: `v127nick${sfx}`, password: pw, nickname: longNick });
await api('POST', '/api/v1/users', { loginId: longId, password: pw, nickname: '긴아이디' });
await api('POST', '/api/v1/users', { loginId: withdrawId, password: pw, nickname: '탈퇴예정' });
const list = await api('GET', '/api/v1/users?page=0&size=50', null, accessToken);
const users = list.content ?? list.items ?? list;
const byLogin = (id) => users.find((u) => u.loginId === id);
await api('PATCH', `/api/v1/users/${byLogin(`v127nick${sfx}`).id}/toggle-status`, null, accessToken);
await api('DELETE', `/api/v1/users/${byLogin(withdrawId).id}`, null, accessToken);
console.log('데이터 준비:', { adminId, longId, longNick });

const WIDTHS = [390, 720, 721, 1280];
const lum = (c) => { const [r, g, b] = c.slice(0, 3).map((v) => { const s = v / 255; return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4; }); return 0.2126 * r + 0.7152 * g + 0.0722 * b; };
const ratio = (a, b) => { const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p); return (x + 0.05) / (y + 0.05); };
const hex = (c) => '#' + c.slice(0, 3).map((v) => Math.round(v).toString(16).padStart(2, '0')).join('');
function colorsIn(selectors) {
  const parse = (c) => { const m = c.match(/rgba?\(([^)]+)\)/); if (!m) return null; const p = m[1].split(/[ ,/]+/).filter(Boolean).map(Number); return [p[0], p[1], p[2], p.length > 3 ? p[3] : 1]; };
  const bgOf = (el) => { const layers = []; for (let e = el; e; e = e.parentElement) { const c = parse(getComputedStyle(e).backgroundColor); if (c && c[3] > 0) { layers.push(c); if (c[3] >= 1) break; } } let out = [255, 255, 255]; for (const l of layers.reverse()) out = out.map((v, i) => l[i] * l[3] + v * (1 - l[3])); return out.map(Math.round); };
  return selectors.map((s) => { const el = [...document.querySelectorAll(s)].find((x) => x.getBoundingClientRect().width > 0); if (!el) return { s, missing: true }; const cs = getComputedStyle(el); return { s, role: el.getAttribute('role'), text: el.textContent.trim().slice(0, 24), color: parse(cs.color), bg: bgOf(el), border: cs.borderTopColor }; });
}
const finish = (list) => list.map((c) => (c.color ? { ...c, hex: hex(c.color), bgHex: hex(c.bg), ratio: +ratio(c.color, c.bg).toFixed(2), color: undefined, bg: undefined } : c));

function measureTable(ids) {
  const table = document.querySelector('.accounts-table');
  const wrap = table.closest('.mw-table-wrap-scroll') ?? table.parentElement;
  const wr = wrap.getBoundingClientRect();
  const r = (el) => { const b = el.getBoundingClientRect(); return [Math.round(b.left), Math.round(b.right), Math.round(b.width)]; };
  const ths = [...table.querySelectorAll('thead th')].map((th) => ({ text: th.textContent.trim(), rect: r(th), padL: getComputedStyle(th).paddingLeft, display: getComputedStyle(th).display }));
  const rows = [...table.querySelectorAll('tbody tr')];
  const lines = (td) => { const range = document.createRange(); range.selectNodeContents(td); return new Set([...range.getClientRects()].filter((x) => x.width > 0).map((x) => Math.round(x.top))).size; };
  const statusTds = rows.map((tr) => tr.children[2]);
  const status = statusTds.map((td) => { const b = td.querySelector('button'); return { tdRight: Math.round(td.getBoundingClientRect().right), btnRight: Math.round(b.getBoundingClientRect().right), btnClipped: b.scrollWidth > b.clientWidth + 1, text: b.textContent.trim() }; });
  const visibleChars = (td) => {
    const tn = [...td.childNodes].find((n) => n.nodeType === 3); if (!tn) return null;
    const cs = getComputedStyle(td); const right = td.getBoundingClientRect().right - parseFloat(cs.paddingRight);
    const probe = document.createElement('span'); probe.textContent = '…'; probe.style.font = cs.font; probe.style.position = 'absolute'; document.body.appendChild(probe); const ell = probe.getBoundingClientRect().width; probe.remove();
    const truncated = td.scrollWidth > td.clientWidth + 1; const limit = truncated ? right - ell : right;
    let n = 0; const range = document.createRange();
    for (let i = 0; i < tn.length; i++) { range.setStart(tn, i); range.setEnd(tn, i + 1); if (range.getBoundingClientRect().right <= limit + 0.5) n++; else break; }
    return { total: tn.length, visible: n, truncated, shown: tn.data.slice(0, n) + (truncated ? '…' : '') };
  };
  const rowOf = (pred) => rows.find((tr) => pred(tr));
  const idRow = rowOf((tr) => tr.children[0].textContent.trim() === ids.longId);
  const nickRow = rowOf((tr) => tr.children[1].textContent.trim() === ids.longNick);
  const cell = (td) => td && { rect: r(td), scrollWidth: td.scrollWidth, clientWidth: td.clientWidth, title: td.getAttribute('title'), ariaLabel: td.getAttribute('aria-label'), textOverflow: getComputedStyle(td).textOverflow, chars: visibleChars(td), lines: lines(td) };
  return {
    viewport: innerWidth,
    wrap: { left: Math.round(wr.left), right: Math.round(wr.right), clientWidth: wrap.clientWidth, scrollWidth: wrap.scrollWidth, scrollLeft: wrap.scrollLeft },
    ths,
    statusMaxRight: Math.max(...status.map((s) => s.btnRight)), statusTdMaxRight: Math.max(...statusTds.map((td) => Math.round(td.getBoundingClientRect().right))), statusAnyClipped: status.some((s) => s.btnClipped), statusTexts: [...new Set(status.map((s) => s.text))],
    longId: cell(idRow?.children[0]), longIdNick: cell(idRow?.children[1]),
    longNick: cell(nickRow?.children[1]), longNickId: cell(nickRow?.children[0]),
    withdrawn: rows.map((tr) => tr.children[1]).filter((td) => td.textContent.trim() === '탈퇴한 회원').map((td) => ({ lines: lines(td), scrollWidth: td.scrollWidth, clientWidth: td.clientWidth })),
    rowCount: rows.length,
  };
}

const browser = await chromium.launch();
const report = { head: '18d3e4f', adminId, longId, longNick, variants: {} };
for (const dark of [false, true]) {
  await api('PUT', '/api/v1/users/me/preferences', { themeModeCd: dark ? 'DARK' : 'LIGHT' }, accessToken);
  for (const w of WIDTHS) {
    const mobile = w <= 720;
    const name = `${w}-${dark ? 'dark' : 'light'}`;
    const r = (report.variants[name] = {});
    const ctx = await newGuardedContext(browser, { viewport: { width: w, height: mobile ? 844 : 900 }, colorScheme: dark ? 'dark' : 'light', isMobile: w === 390, hasTouch: w === 390, deviceScaleFactor: 2, locale: 'ko-KR', timezoneId: 'Asia/Seoul' }, prod);
    await ctx.addInitScript((m) => { try { localStorage.setItem('mwThemeMode', m); localStorage.setItem('myworld-onboarding-admin', 'done'); } catch {} }, dark ? 'DARK' : 'LIGHT');
    const page = await ctx.newPage();
    const errs = []; page.on('pageerror', (e) => errs.push(e.message));
    await page.goto(`${base}/?accessToken=${encodeURIComponent(accessToken)}`, { waitUntil: 'domcontentloaded' });
    await page.waitForSelector('.accounts-table tbody tr', { timeout: 15000 });
    await page.waitForLoadState('networkidle', { timeout: 8000 }).catch(() => {});
    await page.waitForTimeout(600);
    r.table = await page.evaluate(measureTable, { longId, longNick });
    const card = page.locator('.mw-table-wrap').first();
    await card.scrollIntoViewIfNeeded();
    await card.screenshot({ path: join(outDir, `accounts-table-${name}.png`) });
    await page.screenshot({ path: join(outDir, `accounts-${name}.png`), fullPage: true });
    /* title 툴팁: 긴 닉네임 칸에 마우스 올림 (데스크톱 폭만) */
    if (w === 1280) {
      await page.locator('.accounts-table td.cell-nickname', { hasText: longNick }).hover();
      await page.waitForTimeout(400);
    }
    if (w === 390 || w === 1280) {
      /* 오류 배너: 목록 재조회를 500으로 */
      await page.route('**/api/v1/users?**', (route) => route.request().method() === 'GET' ? route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, message: '검증용 서버 오류' }) }) : route.continue());
      await page.locator('.btn-refresh', { hasText: '새로고침' }).first().click();
      await page.waitForSelector('.error-banner', { timeout: 8000 });
      await page.waitForTimeout(400);
      await page.evaluate(() => window.scrollTo(0, 0));
      r.banner = finish(await page.evaluate(colorsIn, ['.error-banner', '.error-banner .notice-icon', '.btn-delete', '.badge-status.locked']));
      r.bannerIconAriaHidden = await page.locator('.error-banner .notice-icon').getAttribute('aria-hidden');
      r.bannerTableStillShown = await page.locator('.accounts-table').count();
      await page.screenshot({ path: join(outDir, `banner-${name}.png`) });
      await page.unroute('**/api/v1/users?**');
      /* 정책 오류 */
      await page.getByText('등급·접근 정책', { exact: true }).first().click();
      await page.waitForLoadState('networkidle', { timeout: 6000 }).catch(() => {});
      await page.getByRole('button', { name: /portfolio/i }).first().click().catch(() => {});
      await page.waitForTimeout(600);
      await page.route('**/admin/access-policies', (route) => route.request().method() === 'POST' ? route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, message: '검증용 서버 오류' }) }) : route.continue());
      await page.getByText('+ 새 정책', { exact: true }).first().click();
      await page.locator('input.policy-mono').first().fill('/api/v1/portfolio/admin/verify/**');
      await page.locator('select.form-select').nth(1).selectOption('AUTHENTICATED');
      await page.getByRole('button', { name: '등록', exact: true }).click();
      await page.waitForSelector('.policy-error', { timeout: 8000 });
      await page.waitForTimeout(400);
      r.policy = finish(await page.evaluate(colorsIn, ['.policy-error', '.policy-error .notice-icon', '.policy-warn', '.btn-delete']));
      await page.locator('.policy-error').scrollIntoViewIfNeeded();
      await page.screenshot({ path: join(outDir, `policy-${name}.png`) });
    }
    r.pageErrors = errs;
    await ctx.close();
  }
}
await browser.close();
report.prodRequests = prod.length;
writeFileSync(join(outDir, 'report.json'), JSON.stringify(report, null, 2));
console.log(`운영 도메인 요청: ${prod.length}건`);
