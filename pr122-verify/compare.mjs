import { chromium } from 'playwright';
import fs from 'node:fs';
import path from 'node:path';
import { newGuardedContext, assertLocalUrl } from '../../scripts/e2e-prod-guard.mjs';
import { kstDateTime } from '../../scripts/e2e-screens.mjs';

const gateway = 'http://localhost:8080';
assertLocalUrl(gateway);
const IMAGES = { main: 6186, merged: 6187, base: 6188, pr: 6189 };
const PAIRS = [['main', 'merged'], ['base', 'pr']];
const WIDTHS = [390, 719, 721, 1280];
const out = path.resolve('.dev/pr122/shots');
fs.mkdirSync(out, { recursive: true });
const prod = [];
const errors = [];

async function api(method, p, body, token) {
  const res = await fetch(gateway + p, { method, headers: { 'Content-Type': 'application/json', ...(token ? { Authorization: `Bearer ${token}` } : {}) }, body: body ? JSON.stringify(body) : undefined });
  const j = await res.json().catch(() => null);
  if (!res.ok) throw new Error(`${method} ${p} ${res.status} ${JSON.stringify(j)}`);
  return j?.data ?? j;
}
const loginId = `pr122${Date.now().toString(36)}`;
await api('POST', '/api/v1/users', { loginId, password: 'Screen-test-1!', nickname: '화면확인' });
const { accessToken: token } = await api('POST', '/api/v1/auth/login', { loginId, password: 'Screen-test-1!' });
await api('POST', '/api/v1/plan/membership/join', undefined, token);
let calendarId = (await api('GET', '/api/v1/plan/calendars', undefined, token))?.[0]?.id;
if (!calendarId) calendarId = (await api('POST', '/api/v1/plan/calendars', { calendarName: '개인', color: '#4f46e5' }, token)).id;
const day = (o, h, title, allDay = false) => ({ calendarId, title, startDt: kstDateTime(o, h), endDt: kstDateTime(o, h + 1), allDayYn: allDay ? 'Y' : 'N' });
for (const e of [day(0, 9, '주간 회의'), day(0, 11, '점심 약속'), day(0, 13, '코드 리뷰'), day(0, 15, '운동'),
  day(1, 10, '아주 긴 제목의 일정으로 칸 안에서 어떻게 잘리는지 확인하기 위한 일정'), day(3, 0, '휴가', true), day(-2, 13, '병원')]) {
  await api('POST', '/api/v1/plan/events', e, token);
}

const browser = await chromium.launch();
const FIXED_NOW = Date.now();
async function open(img, width, dark) {
  const context = await newGuardedContext(browser, { viewport: { width, height: 860 }, colorScheme: dark ? 'dark' : 'light', locale: 'ko-KR', timezoneId: 'Asia/Seoul', deviceScaleFactor: 1 }, prod);
  await context.route((u) => u.hostname === 'developers.kakao.com', (r) => r.fulfill({ status: 200, contentType: 'application/javascript', body: '' }));
  await context.addInitScript((m) => { try { localStorage.setItem('mwThemeMode', m); } catch { /* none */ } }, dark ? 'DARK' : 'LIGHT');
  const page = await context.newPage();
  await page.clock.install({ time: FIXED_NOW });
  await page.clock.pauseAt(FIXED_NOW);
  page.on('pageerror', (e) => errors.push(`[${img} ${width} ${dark}] ${e.message}`));
  await page.goto(`http://localhost:${IMAGES[img]}/?accessToken=${encodeURIComponent(token)}`);
  await page.locator('.calendar-grid').waitFor();
  await page.getByText('주간 회의').first().waitFor({ state: 'attached' });
  await page.waitForLoadState('networkidle');
  await page.waitForTimeout(500);
  return { context, page };
}
const state = (page) => page.evaluate(() => ({
  gridCompact: !!document.querySelector('.calendar-grid.compact'),
  dots: document.querySelectorAll('.calendar-cell-dot').length,
  timed: document.querySelectorAll('.event-timed').length,
  dayEventsPanel: !!document.querySelector('.day-events'),
  kanbanCompact: !!document.querySelector('.kanban-board.compact'),
  kanbanCols: document.querySelectorAll('.kanban-board > *').length,
}));
async function shot(page, name) {
  await page.mouse.move(0, 0);
  await page.waitForTimeout(300);
  const f = path.join(out, `${name}.png`);
  await page.screenshot({ path: f, fullPage: true, animations: 'disabled', caret: 'hide' });
  return f;
}

const results = [];
for (const dark of [false, true]) {
  await api('PUT', '/api/v1/users/me/preferences', { themeModeCd: dark ? 'DARK' : 'LIGHT' }, token);
  const theme = dark ? 'dark' : 'light';
  for (const width of WIDTHS) {
    for (const img of Object.keys(IMAGES)) {
      const { context, page } = await open(img, width, dark);
      const rec = { img, width, theme, scenes: {} };
      rec.scenes.calendar = { state: await state(page), file: await shot(page, `${img}-${width}-${theme}-calendar`) };
      await page.locator('.plan-view-tab', { hasText: '칸반 보드' }).click();
      await page.waitForTimeout(500);
      rec.scenes.kanban = { state: await state(page), file: await shot(page, `${img}-${width}-${theme}-kanban`) };
      await page.locator('.plan-view-tab', { hasText: '일정 캘린더' }).click();
      await page.locator('.calendar-grid').waitFor();
      await page.waitForTimeout(400);
      const ev = page.getByText('주간 회의').locator('visible=true').first();
      await ev.click();
      await page.waitForTimeout(500);
      rec.scenes.detail = { state: await state(page), file: await shot(page, `${img}-${width}-${theme}-detail`) };
      results.push(rec);
      await context.close();
    }
  }
}

/* 리사이즈: 새로고침 없이 폭을 바꿀 때 배치가 바로 따라오는지 */
const resize = [];
for (const img of Object.keys(IMAGES)) {
  const { context, page } = await open(img, 719, false);
  const seq = [];
  for (const w of [719, 721, 719, 1280, 390, 721]) {
    await page.setViewportSize({ width: w, height: 860 });
    const t0 = Date.now();
    let s;
    for (let i = 0; i < 30; i++) { s = await state(page); if (s.gridCompact === (w <= 720)) break; await page.waitForTimeout(10); }
    seq.push({ w, ...s, ms: Date.now() - t0 });
  }
  await shot(page, `${img}-resize-end-721-light`);
  resize.push({ img, seq });
  await context.close();
}
await browser.close();

const cmp = [];
for (const [a, b] of PAIRS) for (const ra of results.filter((r) => r.img === a)) {
  const rb = results.find((r) => r.img === b && r.width === ra.width && r.theme === ra.theme);
  for (const sc of Object.keys(ra.scenes)) {
    const same = Buffer.compare(fs.readFileSync(ra.scenes[sc].file), fs.readFileSync(rb.scenes[sc].file)) === 0;
    cmp.push({ pair: `${a}-${b}`, width: ra.width, theme: ra.theme, scene: sc, bytesSame: same, stateSame: JSON.stringify(ra.scenes[sc].state) === JSON.stringify(rb.scenes[sc].state), state: ra.scenes[sc].state });
  }
}
const resizeSame = Buffer.compare(fs.readFileSync(path.join(out, 'main-resize-end-721-light.png')), fs.readFileSync(path.join(out, 'merged-resize-end-721-light.png'))) === 0;
fs.writeFileSync('.dev/pr122/results.json', JSON.stringify({ loginId, fixedNow: new Date(FIXED_NOW).toISOString(), cmp, resize, resizeSame, prodRequests: prod, errors }, null, 2));
console.log('비교', cmp.length, '쌍, 바이트 다름', cmp.filter((c) => !c.bytesSame).length, ', 상태 다름', cmp.filter((c) => !c.stateSame).length);
for (const c of cmp.filter((c) => !c.bytesSame)) console.log('  다름', c.pair, c.width, c.theme, c.scene);
console.log('리사이즈', JSON.stringify(resize.map((r) => [r.img, r.seq.map((s) => `${s.w}:${s.gridCompact ? 'C' : 'W'}:${s.ms}ms`).join(' ')])));
console.log('리사이즈 끝 화면 main=merged', resizeSame);
console.log('페이지 오류', errors.length, errors.slice(0, 5));
console.log(`운영 도메인 요청: ${prod.length}건`);
