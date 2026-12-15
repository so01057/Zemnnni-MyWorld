import { chromium } from 'playwright';
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, writeFileSync } from 'node:fs';
import { newGuardedContext, assertLocalUrl } from '../../scripts/e2e-prod-guard.mjs';

const gateway = 'http://localhost:8080';
const PR = { blog: 'http://localhost:15177', plan: 'http://localhost:15176' };
const MAIN = { plan: 'http://localhost:15179' };
const out = new URL('./out/', import.meta.url).pathname.replace(/^\/(\w:)/, '$1');
mkdirSync(out, { recursive: true });
const sink = [];
const results = [];
const fails = [];
const dump = {};
const check = (name, ok, detail) => { results.push({ name, ok: !!ok, detail }); if (!ok) fails.push(name); console.log(`${ok ? 'OK  ' : 'FAIL'} ${name} ${detail === undefined ? '' : JSON.stringify(detail)}`); };
const info = (name, detail) => { results.push({ name, info: true, detail }); console.log(`INFO ${name} ${JSON.stringify(detail)}`); };

async function api(method, p, body, token) {
  assertLocalUrl(gateway + p);
  const res = await fetch(gateway + p, { method, headers: { 'Content-Type': 'application/json', ...(token ? { Authorization: `Bearer ${token}` } : {}) }, body: body ? JSON.stringify(body) : undefined });
  const json = await res.json().catch(() => null);
  if (!res.ok || json?.success === false) throw new Error(`${method} ${p} -> ${res.status} ${JSON.stringify(json)}`);
  return json?.data;
}
function sql(s) {
  const args = ['-h', '127.0.0.1', '-p', '55432', '-U', 'postgres', '-d', 'myworld_auth', '-v', 'ON_ERROR_STOP=1', '-qAt', '-c', s];
  if (existsSync('.dev/pg/PG_VERSION')) execFileSync('psql', args, { stdio: 'pipe' });
  else execFileSync('docker', ['exec', '-i', 'myworld-dev-pg', 'psql', '-U', 'postgres', '-d', 'myworld_auth', '-v', 'ON_ERROR_STOP=1', '-qAt', '-c', s], { stdio: 'pipe' });
}
const ulid = () => { const a = '0123456789abcdefghjkmnpqrstvwxyz'; let s = Date.now().toString(32).padStart(10, '0'); for (let i = 0; i < 16; i++) s += a[Math.floor(Math.random() * 32)]; return s.slice(0, 26); };
let seq = 0;
async function newUser({ admin = false, join } = {}) {
  const loginId = `pr155${Date.now().toString(36)}${(seq++).toString(36)}`;
  const password = 'Verify-pr155-1!';
  await api('POST', '/api/v1/users', { loginId, password, nickname: 'pr155' });
  let { accessToken } = await api('POST', '/api/v1/auth/login', { loginId, password });
  if (admin) {
    const userId = JSON.parse(Buffer.from(accessToken.split('.')[1], 'base64url').toString()).sub;
    sql(`INSERT INTO auth_user_roles (id, user_id, role_id, creator, create_dt) SELECT '${ulid()}', '${userId}', id, 'pr155-verify', now() FROM auth_roles WHERE role_name = 'ROLE_ADMIN' ON CONFLICT DO NOTHING`);
    ({ accessToken } = await api('POST', '/api/v1/auth/login', { loginId, password }));
  }
  if (join) await api('POST', join, undefined, accessToken);
  return accessToken;
}

/* 선택 알림 영역(.myworld-datepicker-live, 칸 옆) 글자 변화를 시각과 함께 기록 */
const LIVE_LOG = () => {
  window.__liveLog = [];
  const seen = new WeakMap();
  const scan = () => {
    document.querySelectorAll('[role="status"],[role="alert"],[aria-live]').forEach((el) => {
      const t = el.textContent;
      if (seen.get(el) !== t) {
        seen.set(el, t);
        window.__liveLog.push({ at: Math.round(performance.now()), cls: String(el.className), inHeader: !!el.closest('.myworld-datepicker'), role: el.getAttribute('role'), text: t });
      }
    });
  };
  new MutationObserver(scan).observe(document, { subtree: true, childList: true, characterData: true });
};

/* 접근성 트리: Playwright 1.63에는 page.accessibility가 없어 CDP Accessibility.getFullAXTree로 본다 */
async function axLives(page) {
  const cdp = await page.context().newCDPSession(page);
  const { nodes } = await cdp.send('Accessibility.getFullAXTree');
  await cdp.detach();
  const byId = new Map(nodes.map((n) => [n.nodeId, n]));
  const textOf = (n) => (n.childIds ?? []).map((c) => byId.get(c)).filter((c) => c && !c.ignored).map((c) => c.role?.value === 'StaticText' ? (c.name?.value ?? '') : textOf(c)).join('');
  return nodes.filter((n) => !n.ignored && ['alert', 'status'].includes(n.role?.value)).map((n) => ({ role: n.role?.value, text: textOf(n) }));
}
/* 이 칸(group)의 선택 알림 span 글자(DOM) */
const selDom = (group) => group.locator('xpath=ancestor::*[.//span[contains(@class,"myworld-datepicker-live")]][1]').locator('span.myworld-datepicker-live').first().textContent();
const SEL_RE = /선택한 날짜|Selected date|已选日期/;

const FIX_NOW = new Date('2026-12-16T10:00:00+09:00');
const browser = await chromium.launch();
const ctxFor = async (locale, width) => {
  const ctx = await newGuardedContext(browser, { locale, viewport: { width, height: width === 390 ? 844 : 860 }, timezoneId: 'Asia/Seoul', colorScheme: 'light' }, sink);
  await ctx.addInitScript(LIVE_LOG);
  return ctx;
};
async function newPage(ctx, label) {
  const page = await ctx.newPage();
  await page.clock.setFixedTime(FIX_NOW);
  page.on('pageerror', (e) => check(`${label} pageerror`, false, e.message));
  return page;
}
const LBL = {
  'ko-KR': { open: '달력 열기', prev: '이전 달', day15: /2026년 11월 15일/ },
  'en-US': { open: 'Open calendar', prev: 'Previous month', day15: /November 15/ },
  'zh-CN': { open: '打开日历', prev: '上个月', day15: /2026年11月15日|15/ },
};
const calOpen = async (page) => (await page.locator('.myworld-datepicker').count()) > 0;
async function openCal(page, group, locale) {
  await group.getByRole('button', { name: LBL[locale].open }).click();
  await page.locator('.myworld-datepicker').waitFor();
  await page.waitForTimeout(300);
}
async function gotoNov(page, locale) {
  const hdr = await page.locator('.myworld-datepicker .react-datepicker__current-month').first().textContent().catch(() => '');
  if (!/11/.test(hdr) && !/November/.test(hdr)) { await page.getByRole('button', { name: LBL[locale].prev }).click(); await page.waitForTimeout(300); }
}
async function pickDay15(page, locale) {
  await page.locator('.react-datepicker__day--015:not(.react-datepicker__day--outside-month)').first().click();
}
async function timeList(page) {
  return page.locator('.react-datepicker__time-list-item').evaluateAll((els) => els.map((e) => e.textContent));
}
async function closeCal(page) { if (await calOpen(page)) { await page.keyboard.press('Escape'); await page.waitForTimeout(300); } }
async function openPlanNew(page, base, token) {
  await page.goto(`${base}/?accessToken=${encodeURIComponent(token)}`);
  await page.locator('[data-tour="new-event"]').first().click();
  const group = page.getByRole('group', { name: '시작' });
  await group.waitFor({ timeout: 15000 });
  return group;
}

try {
  const planToken = await newUser({ join: '/api/v1/plan/membership/join' });
  let calendarId = (await api('GET', '/api/v1/plan/calendars', undefined, planToken))?.[0]?.id;
  if (!calendarId) await api('POST', '/api/v1/plan/calendars', { calendarName: '개인', color: '#4f46e5' }, planToken);

  /* ---- (1)(2)(3) plan 새 일정 시작(datetime) ko-KR, 1280·390 ---- */
  for (const width of [1280, 390]) {
    const tag = `plan 시작 datetime ko-KR ${width}`;
    const ctx = await ctxFor('ko-KR', width);
    const page = await newPage(ctx, tag);
    const group = await openPlanNew(page, PR.plan, planToken);
    await openCal(page, group, 'ko-KR');
    await gotoNov(page, 'ko-KR');
    await pickDay15(page, 'ko-KR');
    await page.waitForTimeout(300);
    const afterDay = (await axLives(page)).filter((l) => SEL_RE.test(l.text));
    if (!(await calOpen(page))) await openCal(page, group, 'ko-KR');
    const tl = await timeList(page);
    await page.locator('.react-datepicker__time-list-item', { hasText: /^15:00$/ }).scrollIntoViewIfNeeded();
    await page.screenshot({ path: `${out}plan-ko-${width}-timelist.png` });
    await page.locator('.react-datepicker__time-list-item', { hasText: /^15:00$/ }).click();
    await page.waitForTimeout(400);
    const ax = (await axLives(page)).filter((l) => SEL_RE.test(l.text));
    const dom = await selDom(group);
    check(`(1) ${tag} 15:00 고른 뒤 role=status 알림 "선택한 날짜: 2026년 11월 15일 15:00"`, ax.length === 1 && ax[0].role === 'status' && ax[0].text === '선택한 날짜: 2026년 11월 15일 15:00' && dom === ax[0].text, { ax, dom, afterDayOnly: afterDay });
    check(`(1) ${tag} 알림에 오전/오후 없음`, !/오전|오후|AM|PM/.test(ax[0]?.text ?? ''), ax[0]?.text);
    check(`(4) ${tag} 시간 목록 HH:mm`, tl.length > 0 && tl.every((t) => /^\d{2}:\d{2}$/.test(t)) && tl.includes('15:00'), { n: tl.length, first: tl.slice(0, 3), around15: tl.filter((t) => /^1[45]:/.test(t)) });
    const segVals = await group.locator('input').evaluateAll((is) => is.map((i) => i.value));
    check(`${tag} 조각 값 2026/11/15/15/00`, segVals.join(',') === '2026,11,15,15,00', segVals);
    await closeCal(page);
    await page.screenshot({ path: `${out}plan-ko-${width}-picked.png` });

    if (width === 1280) {
      /* (3) 같은 날짜 다시 고르기: 달력 다시 열고 15일 다시 클릭 */
      await openCal(page, group, 'ko-KR');
      await gotoNov(page, 'ko-KR');
      await page.evaluate(() => { window.__liveLog = []; window.__t0 = performance.now(); });
      await pickDay15(page, 'ko-KR');
      const t0 = Date.now();
      const r1 = await selDom(group); const r1at = Date.now() - t0;
      const ax1 = (await axLives(page)).filter((l) => l.role === 'status' && !l.text.includes('년 11월') || SEL_RE.test(l.text));
      await page.waitForTimeout(300);
      const r2 = await selDom(group); const r2at = Date.now() - t0;
      const ax2 = (await axLives(page)).filter((l) => SEL_RE.test(l.text));
      const log = (await page.evaluate(() => ({ t0: window.__t0, log: window.__liveLog }))) ;
      const selLog = log.log.filter((e) => e.cls === 'myworld-datepicker-live' && !e.inHeader);
      const clearE = selLog.find((e) => e.text === '');
      const fillE = selLog.find((e) => e.text && clearE && e.at > clearE.at);
      check(`(3) ${tag} 같은 날짜(15일) 다시 고르면 바로 비고`, r1 === '', { r1, r1atMs: r1at, ax1 });
      check(`(3) ${tag} 약 100ms 뒤 같은 문구로 다시 채워짐`, r2 === '선택한 날짜: 2026년 11월 15일 15:00' && ax2.length === 1 && ax2[0].text === r2 && clearE && fillE && fillE.at - clearE.at >= 80 && fillE.at - clearE.at <= 250, { r2, r2atMs: r2at, ax2, gapMs: fillE && clearE ? fillE.at - clearE.at : null, selLog: selLog.map((e) => ({ dt: Math.round(e.at - log.t0), text: e.text })) });
      /* 같은 시각(15:00) 다시 고르기 */
      if (!(await calOpen(page))) await openCal(page, group, 'ko-KR');
      await page.evaluate(() => { window.__liveLog = []; window.__t0 = performance.now(); });
      await page.locator('.react-datepicker__time-list-item', { hasText: /^15:00$/ }).click();
      const q1 = await selDom(group);
      await page.waitForTimeout(300);
      const q2 = await selDom(group);
      const log2 = await page.evaluate(() => ({ t0: window.__t0, log: window.__liveLog }));
      info(`(3) ${tag} 같은 시각 15:00 다시 고르기`, { right: q1, after300: q2, selLog: log2.log.filter((e) => e.cls === 'myworld-datepicker-live' && !e.inHeader).map((e) => ({ dt: Math.round(e.at - log2.t0), text: e.text })) });
      await closeCal(page);

      /* (2) 조각 키보드 수정: 시 조각에 16 입력 → 첫 글자 직후 비는지 */
      const hour = group.getByRole('textbox', { name: '시' }).or(group.locator('input').nth(3)).first();
      check('(2) 수정 전 알림 채워져 있음', (await selDom(group)) === '선택한 날짜: 2026년 11월 15일 15:00', await selDom(group));
      await hour.focus();
      await page.evaluate(() => { window.__liveLog = []; window.__t0 = performance.now(); });
      await page.keyboard.type('1');
      const e1 = await selDom(group);
      const axE1 = (await axLives(page)).filter((l) => SEL_RE.test(l.text));
      await page.keyboard.type('6');
      await page.waitForTimeout(200);
      const e2 = await selDom(group);
      const vals2 = await group.locator('input').evaluateAll((is) => is.map((i) => i.value));
      check(`(2) ${tag} 시 조각에 "1" 입력 직후 알림 빔(DOM·트리)`, e1 === '' && axE1.length === 0, { dom: e1, ax: axE1 });
      check(`(2) ${tag} "16"까지 입력해 값이 바뀐 뒤에도 빈 채 유지`, e2 === '' && vals2.join(',') === '2026,11,15,16,00', { dom: e2, vals: vals2 });
      await page.screenshot({ path: `${out}plan-ko-1280-seg-edited.png` });

      /* 달력으로 다시 채운 뒤 일 조각을 Backspace로 지우기 */
      await openCal(page, group, 'ko-KR');
      await gotoNov(page, 'ko-KR');
      await pickDay15(page, 'ko-KR');
      await page.waitForTimeout(300);
      await closeCal(page);
      const refill = await selDom(group);
      const day = group.locator('input').nth(2);
      await day.focus();
      await page.keyboard.press('Backspace');
      const d1 = await selDom(group);
      const axD1 = (await axLives(page)).filter((l) => SEL_RE.test(l.text));
      const vals3 = await group.locator('input').evaluateAll((is) => is.map((i) => i.value));
      check(`(2) ${tag} 일 조각 Backspace로 지운 직후 알림 빔`, refill.startsWith('선택한 날짜: 2026년 11월 15일') && d1 === '' && axD1.length === 0, { before: refill, after: d1, ax: axD1, vals: vals3 });
      /* 같은 숫자를 다시 쳐서 값이 그대로면 비우지 않는지(참고) */
      await page.keyboard.type('15');
      await page.waitForTimeout(200);
      info(`(2) ${tag} 일 조각 다시 15 입력 뒤 알림`, { dom: await selDom(group), vals: await group.locator('input').evaluateAll((is) => is.map((i) => i.value)) });
      /* 연도 조각 숫자 1개 바꾸기 */
      await openCal(page, group, 'ko-KR'); await gotoNov(page, 'ko-KR'); await pickDay15(page, 'ko-KR'); await page.waitForTimeout(300); await closeCal(page);
      const yb = await selDom(group);
      const yr = group.locator('input').nth(0);
      await yr.focus();
      await page.keyboard.type('2');
      const y1 = await selDom(group);
      check(`(2) ${tag} 연도 조각 입력 직후 알림 빔`, yb.startsWith('선택한 날짜') && y1 === '', { before: yb, after: y1, vals: await group.locator('input').evaluateAll((is) => is.map((i) => i.value)) });
      dump[tag] = { liveLog: await page.evaluate(() => window.__liveLog) };
    }
    await ctx.close();
  }

  /* ---- (4) 시간 목록 표시: PR vs main, ko-KR·en-US·zh-CN, 1280 ---- */
  const lists = {};
  for (const [tagApp, base] of [['PR', PR.plan], ['main', MAIN.plan]]) {
    for (const locale of ['ko-KR', 'en-US', 'zh-CN']) {
      for (const width of tagApp === 'PR' && locale === 'en-US' ? [1280, 390] : [1280]) {
        const label = `${tagApp} plan ${locale} ${width}`;
        const ctx = await ctxFor(locale, width);
        const page = await newPage(ctx, label);
        const group = await openPlanNew(page, base, planToken);
        await openCal(page, group, locale);
        await gotoNov(page, locale);
        await pickDay15(page, locale);
        await page.waitForTimeout(300);
        if (!(await calOpen(page))) await openCal(page, group, locale);
        const tl = await timeList(page);
        const caption = await page.locator('.react-datepicker-time__header').first().textContent().catch(() => null);
        const item15 = page.locator('.react-datepicker__time-list-item').nth(30);
        await item15.scrollIntoViewIfNeeded();
        if (tagApp === 'PR' && locale !== 'zh-CN') await page.screenshot({ path: `${out}plan-${locale.slice(0, 2)}-${width}-timelist.png` });
        if (tagApp === 'main' && locale === 'en-US') await page.screenshot({ path: `${out}main-plan-en-1280-timelist.png` });
        const text15 = await item15.textContent();
        await item15.click();
        await page.waitForTimeout(400);
        const ax = (await axLives(page)).filter((l) => SEL_RE.test(l.text));
        lists[label] = { caption, n: tl.length, first3: tl.slice(0, 3), item15: text15, last: tl[tl.length - 1], announce: ax.map((l) => `${l.role}: ${l.text}`) };
        info(`(4) ${label}`, lists[label]);
        if (tagApp === 'PR') {
          check(`(4) ${label} 목록이 모두 HH:mm, 15시 칸 "15:00"`, tl.every((t) => /^\d{2}:\d{2}$/.test(t)) && text15 === '15:00', lists[label]);
          check(`(1) ${label} 알림 시각 24시간제(15:00, 오전/오후·AM/PM·上午/下午 없음)`, ax.length === 1 && ax[0].role === 'status' && /15:00/.test(ax[0].text) && !/AM|PM|上午|下午|오전|오후/.test(ax[0].text), ax);
        }
        await ctx.close();
      }
    }
  }
  dump.lists = lists;

  /* ---- (5) 회귀: 하루 종일(date) ko 알림, 달 넘김, plan 저장 ---- */
  {
    const tag = 'plan 시작 하루 종일(date) ko-KR 390';
    const ctx = await ctxFor('ko-KR', 390);
    const page = await newPage(ctx, tag);
    await openPlanNew(page, PR.plan, planToken);
    await page.getByText('하루 종일').click();
    const group = page.getByRole('group', { name: '시작' });
    await openCal(page, group, 'ko-KR');
    await page.getByRole('button', { name: '이전 달' }).click();
    await page.waitForTimeout(400);
    const monthAx = (await axLives(page)).filter((l) => /2026년 11월$/.test(l.text) || /^\d+월 \d{4}$/.test(l.text));
    const aria = (await page.locator('.myworld-datepicker').ariaSnapshot()).split('\n').filter((l) => /- (status|alert)/.test(l)).map((l) => l.trim());
    check(`(5) ${tag} 달 넘김 알림 status "2026년 11월" 하나`, monthAx.length === 1 && monthAx[0].role === 'status' && monthAx[0].text === '2026년 11월' && JSON.stringify(aria) === '["- status: 2026년 11월"]', { monthAx, aria });
    await pickDay15(page, 'ko-KR');
    await page.waitForTimeout(400);
    const ax = (await axLives(page)).filter((l) => SEL_RE.test(l.text));
    check(`(5) ${tag} 날짜만 칸 알림 "선택한 날짜: 2026년 11월 15일"`, ax.length === 1 && ax[0].role === 'status' && ax[0].text === '선택한 날짜: 2026년 11월 15일', ax);
    /* 같은 날짜 다시 고르기(date 모드) */
    await closeCal(page);
    await openCal(page, group, 'ko-KR');
    await gotoNov(page, 'ko-KR');
    await pickDay15(page, 'ko-KR');
    const z1 = await selDom(group);
    await page.waitForTimeout(300);
    const z2 = await selDom(group);
    check(`(3) ${tag} 같은 날짜 다시 고르면 비었다가 다시 채움`, z1 === '' && z2 === '선택한 날짜: 2026년 11월 15일', { right: z1, after300: z2 });
    await ctx.close();
  }
  {
    const tag = 'plan 저장 ko-KR 1280';
    const ctx = await ctxFor('ko-KR', 1280);
    const page = await newPage(ctx, tag);
    const start = await openPlanNew(page, PR.plan, planToken);
    await page.locator('.modal input.form-input, input.form-input').first().fill('PR155 검증 일정');
    for (const [name, hh] of [['시작', '15:00'], ['종료', '16:00']]) {
      const g = page.getByRole('group', { name });
      await openCal(page, g, 'ko-KR');
      await gotoNov(page, 'ko-KR');
      await pickDay15(page, 'ko-KR');
      await page.waitForTimeout(200);
      if (!(await calOpen(page))) await openCal(page, g, 'ko-KR');
      await page.locator('.react-datepicker__time-list-item', { hasText: new RegExp(`^${hh}$`) }).click();
      await page.waitForTimeout(300);
      await closeCal(page);
    }
    const ax = (await axLives(page)).filter((l) => SEL_RE.test(l.text));
    check(`(5) ${tag} 시작·종료 칸 각자 알림`, ax.length === 2 && ax[0].text === '선택한 날짜: 2026년 11월 15일 15:00' && ax[1].text === '선택한 날짜: 2026년 11월 15일 16:00', ax);
    await page.screenshot({ path: `${out}plan-ko-1280-before-save.png` });
    await page.getByRole('button', { name: '저장', exact: true }).last().click();
    await page.waitForTimeout(1500);
    const events = await api('GET', `/api/v1/plan/events?from=2026-11-01T00:00:00&to=2026-12-01T00:00:00`, undefined, planToken).catch((e) => ({ error: e.message }));
    const list = Array.isArray(events) ? events : events?.content ?? events;
    const mine = Array.isArray(list) ? list.find((e) => e.title === 'PR155 검증 일정') : null;
    check(`(5) ${tag} 저장 후 API startDt·endDt`, mine && String(mine.startDt).startsWith('2026-11-15T15:00') && String(mine.endDt).startsWith('2026-11-15T16:00'), mine ? { title: mine.title, startDt: mine.startDt, endDt: mine.endDt } : events);
    await ctx.close();
  }

  /* ---- (5) blog 발행일(date) ko-KR 1280: 알림, 발행 ---- */
  {
    const adminToken = await newUser({ admin: true });
    const cats = await api('GET', '/api/v1/blog/admin/categories', undefined, adminToken);
    const post = await api('POST', '/api/v1/blog/admin/posts', { slug: `pr155-${Date.now().toString(36)}`, title: 'PR155 검증 글', summary: '선택 알림 확인', body: '본문', categoryCode: cats[0].code, tags: [] }, adminToken);
    const tag = 'blog 발행일 date ko-KR 1280';
    const ctx = await ctxFor('ko-KR', 1280);
    const page = await newPage(ctx, tag);
    await page.goto(`${PR.blog}/manage/posts/${post.postId}?accessToken=${encodeURIComponent(adminToken)}`);
    const group = page.getByRole('group', { name: /발행일/ });
    await group.waitFor({ timeout: 15000 });
    const nInputs = await group.locator('input').count();
    info(`${tag} 칸 모드`, nInputs > 3 ? 'datetime' : 'date');
    await openCal(page, group, 'ko-KR');
    await page.getByRole('button', { name: '이전 달' }).click();
    await page.waitForTimeout(300);
    const monthAx = (await axLives(page)).filter((l) => /2026년 11월$/.test(l.text));
    check(`(5) ${tag} 달 넘김 알림 "2026년 11월"`, monthAx.length === 1 && monthAx[0].role === 'status', monthAx);
    await pickDay15(page, 'ko-KR');
    await page.waitForTimeout(400);
    const ax = (await axLives(page)).filter((l) => SEL_RE.test(l.text));
    check(`(5) ${tag} 알림 "선택한 날짜: 2026년 11월 15일"`, ax.length === 1 && ax[0].role === 'status' && ax[0].text === '선택한 날짜: 2026년 11월 15일', ax);
    await closeCal(page);
    await page.screenshot({ path: `${out}blog-ko-1280-picked.png` });
    await page.getByRole('button', { name: '발행', exact: true }).click();
    await page.waitForTimeout(1500);
    const back = await api('GET', `/api/v1/blog/admin/posts/${post.postId}`, undefined, adminToken);
    check(`(5) ${tag} 발행 후 API publishDate`, back.status === 'PUBLISHED' && String(back.publishDate).startsWith('2026-11-15'), { status: back.status, publishDate: back.publishDate });
    await ctx.close();
  }

  /* ---- main 기준: 같은 조작에서 main 알림 문구 ---- */
  {
    const ctx = await ctxFor('ko-KR', 1280);
    const page = await newPage(ctx, 'main plan ko');
    const group = await openPlanNew(page, MAIN.plan, planToken);
    await openCal(page, group, 'ko-KR'); await gotoNov(page, 'ko-KR'); await pickDay15(page, 'ko-KR'); await page.waitForTimeout(200);
    if (!(await calOpen(page))) await openCal(page, group, 'ko-KR');
    await page.locator('.react-datepicker__time-list-item', { hasText: /^15:00$/ }).click();
    await page.waitForTimeout(400);
    info('main 기준 plan 시작 ko-KR 15:00 알림', (await axLives(page)).filter((l) => SEL_RE.test(l.text)));
    await closeCal(page);
    await openCal(page, group, 'ko-KR'); await gotoNov(page, 'ko-KR');
    await pickDay15(page, 'ko-KR');
    const m1 = await selDom(group); await page.waitForTimeout(300); const m2 = await selDom(group);
    info('main 기준 같은 날짜 다시 고르기', { right: m1, after300: m2 });
    await closeCal(page);
    await group.locator('input').nth(3).focus(); await page.keyboard.type('1');
    info('main 기준 시 조각 입력 직후 알림', await selDom(group));
    await ctx.close();
  }
} catch (e) {
  check('스크립트 예외', false, e.stack);
} finally {
  await browser.close();
}
check('운영 도메인 요청 0건', sink.length === 0, sink);
writeFileSync(`${out}result.json`, JSON.stringify({ results, dump, prodRequests: sink }, null, 2));
console.log(`\n통과 ${results.filter((r) => !r.info).length - fails.length}/${results.filter((r) => !r.info).length}, 실패 ${fails.length}: ${fails.join(' | ')}`);
console.log(`운영 도메인 요청: ${sink.length}건`);
process.exit(fails.length ? 1 : 0);
