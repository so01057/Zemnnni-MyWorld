import { chromium } from 'playwright';
import { mkdirSync, writeFileSync } from 'node:fs';
import { newGuardedContext } from '../../scripts/e2e-prod-guard.mjs';

const OUT = new URL('./out/', import.meta.url).pathname.replace(/^\/([A-Z]:)/, '$1');
mkdirSync(OUT, { recursive: true });
const TARGETS = { pr: 'http://localhost:18132', main: 'http://localhost:18133' };
const WIDTHS = [320, 360, 390, 1280];
const THEMES = ['light', 'dark'];
const ME = '01JUSERME0000000000000000';
const b64 = (o) => Buffer.from(JSON.stringify(o)).toString('base64url');
const TOKEN = `${b64({ alg: 'HS256' })}.${b64({ sub: ME, exp: 4102444800 })}.sig`;
const CAL = { id: '01JCAL00000000000000000001', calendarName: '우리 가족', color: '#3172E0', myRole: 'OWNER', inviteCode: 'K7Q2M9XA' };
const DETAIL = { ...CAL, members: [
  { userId: ME, nickname: '나', memberRole: 'OWNER' },
  { userId: '01JUSEROTHER00000000000000', nickname: '동생', memberRole: 'MEMBER' },
] };

const prod = [];
const kakao = [];
const results = [];

function mockFor(theme) {
  return async (route) => {
    const u = new URL(route.request().url());
    const p = u.pathname;
    const ok = (data) => route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data }) });
    if (p === '/api/v1/users/me/preferences') return ok({ themeModeCd: theme === 'dark' ? 'DARK' : 'LIGHT' });
    if (p === '/api/v1/plan/calendars') return ok([CAL]);
    if (p === `/api/v1/plan/calendars/${CAL.id}`) return ok(DETAIL);
    if (p === '/api/v1/plan/settings') return ok({});
    return ok([]);
  };
}

async function measure(page) {
  return page.evaluate(() => {
    const cs = (el) => { const s = getComputedStyle(el); return { fontFamily: s.fontFamily, letterSpacing: s.letterSpacing, fontSize: s.fontSize }; };
    const w = document.querySelector('.invite-share-warning');
    let lines = null;
    if (w) {
      const tn = [...w.childNodes].find((n) => n.nodeType === 3 && n.textContent.trim());
      const byTop = new Map();
      const r = document.createRange();
      for (let i = 0; i < tn.textContent.length; i++) {
        r.setStart(tn, i); r.setEnd(tn, i + 1);
        const rect = r.getClientRects()[0];
        if (!rect) continue;
        const k = Math.round(rect.top);
        byTop.set(k, (byTop.get(k) ?? '') + tn.textContent[i]);
      }
      lines = [...byTop.entries()].sort((a, b) => a[0] - b[0]).map(([, t]) => t);
    }
    const words = '카카오톡 공유를 열지 못했어요. 초대 코드를 복사해 보내 주세요.'.split(' ');
    const midBreak = lines ? lines.slice(0, -1).some((l) => !words.some((wd) => l.trimEnd().endsWith(wd))) : null;
    const modal = document.querySelector('.modal-box');
    const row = document.querySelector('.invite-code-row');
    const invBtns = [...document.querySelectorAll('.invite-code-actions button')].map((b) => ({ text: b.textContent, ...cs(b), lines: Math.round(b.getBoundingClientRect().height) }));
    const otherBtns = [...modal.querySelectorAll('button')].filter((b) => !b.closest('.invite-code-actions')).map((b) => ({ text: b.textContent.trim(), cls: b.className, ...cs(b) }));
    const code = document.querySelector('.invite-code-value');
    return {
      warning: w ? { text: w.textContent, lines, midBreak, scrollWidth: w.scrollWidth, clientWidth: w.clientWidth, ...cs(w), wordBreak: getComputedStyle(w).wordBreak, overflowWrap: getComputedStyle(w).overflowWrap } : null,
      modal: { scrollWidth: modal.scrollWidth, clientWidth: modal.clientWidth },
      docOverflow: document.documentElement.scrollWidth > document.documentElement.clientWidth,
      row: { ...cs(row), height: Math.round(row.getBoundingClientRect().height), width: Math.round(row.getBoundingClientRect().width) },
      code: { text: code.textContent, ...cs(code) },
      invBtns,
      otherBtns,
      theme: document.documentElement.getAttribute('data-theme'),
    };
  });
}

async function measureOthers(page) {
  return page.evaluate(() => [...document.querySelectorAll('.btn-ghost')].filter((b) => b.offsetParent).map((b) => {
    const s = getComputedStyle(b);
    return { text: b.textContent.trim(), fontFamily: s.fontFamily, letterSpacing: s.letterSpacing, w: Math.round(b.getBoundingClientRect().width) };
  }));
}

const browser = await chromium.launch();
try {
  for (const [target, base] of Object.entries(TARGETS)) {
    for (const width of WIDTHS) {
      for (const theme of THEMES) {
        const tag = `${target}-${width}-${theme}`;
        const mobile = width < 600;
        const ctx = await newGuardedContext(browser, {
          viewport: { width, height: mobile ? 844 : 900 }, colorScheme: theme, isMobile: mobile, hasTouch: mobile,
          deviceScaleFactor: 2, locale: 'ko-KR', timezoneId: 'Asia/Seoul',
        }, prod);
        await ctx.route((u) => /(^|\.)(kakao\.com|kakaocdn\.net)$/i.test(u.hostname), (route) => { kakao.push(route.request().url()); return route.abort(); });
        await ctx.route((u) => u.hostname === 'localhost' && u.port === '8080', mockFor(theme));
        await ctx.addInitScript((m) => { try { localStorage.setItem('mwThemeMode', m); } catch { /* none */ } }, theme === 'dark' ? 'DARK' : 'LIGHT');
        const page = await ctx.newPage();
        const errs = [];
        page.on('pageerror', (e) => errs.push(e.message));
        await page.goto(`${base}/?accessToken=${TOKEN}`, { waitUntil: 'domcontentloaded' });
        await page.waitForLoadState('networkidle', { timeout: 5000 }).catch(() => {});
        await page.waitForTimeout(500);
        for (let i = 0; i < 3; i++) {
          const skip = page.getByRole('button', { name: /건너뛰기|닫기|다음에/ }).first();
          if (await skip.isVisible().catch(() => false)) await skip.click().catch(() => {}); else break;
        }
        const others = await measureOthers(page);
        await page.screenshot({ path: `${OUT}${tag}-main.png` });
        await page.getByRole('button', { name: '캘린더 옵션' }).first().click();
        await page.waitForTimeout(300);
        const dropdownOthers = await measureOthers(page);
        await page.locator('button[title="캘린더 설정"]').first().click();
        await page.locator('.modal-box .invite-code-row').waitFor();
        await page.waitForTimeout(300);
        const before = await measure(page);
        await page.locator('.invite-code-row').screenshot({ path: `${OUT}${tag}-invite-row.png` });
        await page.getByRole('button', { name: '카카오톡 공유' }).click();
        await page.locator('.invite-share-warning').waitFor({ timeout: 5000 });
        await page.waitForTimeout(200);
        const after = await measure(page);
        const formRow = page.locator('.form-row', { has: page.locator('.invite-code-row') });
        await formRow.screenshot({ path: `${OUT}${tag}-warning.png` });
        await page.locator('.modal-box').screenshot({ path: `${OUT}${tag}-modal.png` });
        results.push({ tag, target, width, theme, errs, others, dropdownOthers, before, after });
        console.log(tag, JSON.stringify(after.warning?.lines), 'mid', after.warning?.midBreak, 'sw/cw', after.warning?.scrollWidth, after.warning?.clientWidth,
          '| btn', after.invBtns[0]?.fontFamily, after.invBtns[0]?.letterSpacing, '| code', after.code.fontFamily, after.code.letterSpacing, '| errs', errs.length);
        await ctx.close();
      }
    }
  }
} finally {
  await browser.close();
}
writeFileSync(`${OUT}results.json`, JSON.stringify({ prodRequests: prod, kakaoIntercepted: kakao, results }, null, 2));
console.log(`운영 도메인 요청: ${prod.length}건, 카카오 route 가로챔: ${kakao.length}건`);
