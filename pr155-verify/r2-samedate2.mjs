import { chromium } from 'playwright';
import { existsSync, writeFileSync } from 'node:fs';
import { execFileSync } from 'node:child_process';
import { newGuardedContext, assertLocalUrl } from '../../scripts/e2e-prod-guard.mjs';

const gw = 'http://localhost:8080';
const out = new URL('./out/', import.meta.url).pathname.replace(/^\/(\w:)/, '$1');
const sink = [];
const results = [];
const fails = [];
const check = (name, ok, detail) => { results.push({ name, ok: !!ok, detail }); if (!ok) fails.push(name); console.log(`${ok ? 'OK  ' : 'FAIL'} ${name} ${JSON.stringify(detail)}`); };
const info = (name, detail) => { results.push({ name, info: true, detail }); console.log(`INFO ${name} ${JSON.stringify(detail)}`); };

async function api(m, p, b, t) {
  assertLocalUrl(gw + p);
  const r = await fetch(gw + p, { method: m, headers: { 'Content-Type': 'application/json', ...(t ? { Authorization: `Bearer ${t}` } : {}) }, body: b ? JSON.stringify(b) : undefined });
  const j = await r.json().catch(() => null);
  if (!r.ok) throw new Error(`${m} ${p} ${r.status} ${JSON.stringify(j)}`);
  return j?.data;
}
function sql(s) {
  if (existsSync('.dev/pg/PG_VERSION')) execFileSync('psql', ['-h', '127.0.0.1', '-p', '55432', '-U', 'postgres', '-d', 'myworld_auth', '-qAt', '-c', s]);
  else execFileSync('docker', ['exec', '-i', 'myworld-dev-pg', 'psql', '-U', 'postgres', '-d', 'myworld_auth', '-qAt', '-c', s]);
}
let seq = 0;
async function newUser({ admin = false, join } = {}) {
  const id = `pr155r${Date.now().toString(36)}${(seq++).toString(36)}`; const pw = 'Verify-pr155-1!';
  await api('POST', '/api/v1/users', { loginId: id, password: pw, nickname: 'pr155' });
  let { accessToken: t } = await api('POST', '/api/v1/auth/login', { loginId: id, password: pw });
  if (admin) {
    const uid = JSON.parse(Buffer.from(t.split('.')[1], 'base64url').toString()).sub;
    sql(`INSERT INTO auth_user_roles (id, user_id, role_id, creator, create_dt) SELECT '${Date.now().toString(32).padStart(10, '0')}r2hjkmnpqrstvw', '${uid}', id, 'pr155-verify', now() FROM auth_roles WHERE role_name = 'ROLE_ADMIN' ON CONFLICT DO NOTHING`);
    ({ accessToken: t } = await api('POST', '/api/v1/auth/login', { loginId: id, password: pw }));
  }
  if (join) await api('POST', join, undefined, t);
  return t;
}

async function axSel(page) {
  const cdp = await page.context().newCDPSession(page);
  const { nodes } = await cdp.send('Accessibility.getFullAXTree');
  await cdp.detach();
  const byId = new Map(nodes.map((n) => [n.nodeId, n]));
  const textOf = (n) => (n.childIds ?? []).map((c) => byId.get(c)).filter((c) => c && !c.ignored).map((c) => c.role?.value === 'StaticText' ? (c.name?.value ?? '') : textOf(c)).join('');
  return nodes.filter((n) => !n.ignored && n.role?.value === 'status').map((n) => textOf(n)).filter((t) => /선택한 날짜/.test(t));
}
const LOG = () => {
  window.__l = [];
  let last;
  new MutationObserver(() => {
    const t = document.querySelector('span.myworld-datepicker-live')?.textContent;
    if (t !== undefined && t !== last) { last = t; window.__l.push({ at: performance.now(), text: t }); }
  }).observe(document, { subtree: true, childList: true, characterData: true });
};
const calOpen = async (page) => (await page.locator('.myworld-datepicker').count()) > 0;
async function pick15(page, group) {
  await group.getByRole('button', { name: '달력 열기' }).click();
  await page.locator('.myworld-datepicker').waitFor();
  const h = await page.locator('.react-datepicker__current-month').first().textContent();
  if (!h.includes('11월')) { await page.getByRole('button', { name: '이전 달' }).click(); await page.waitForTimeout(200); }
  await page.locator('.react-datepicker__day--015:not(.react-datepicker__day--outside-month)').first().click();
}
const segs = (group) => group.locator('input').evaluateAll((is) => is.map((i) => i.value).join('-'));
const live = (page) => page.locator('span.myworld-datepicker-live').first().textContent();

/* 같은 날짜 재선택: 직후·300ms 뒤 DOM과 접근성 트리, 변화 기록, 요청, 달력 닫힘 */
async function repick(page, group, reqs, label) {
  await page.evaluate(() => { window.__l = []; window.__t0 = performance.now(); });
  const before = { value: await segs(group), live: await live(page), ax: await axSel(page) };
  reqs.length = 0;
  await pick15(page, group);
  const right = { dom: await live(page), ax: await axSel(page) };
  await page.waitForTimeout(300);
  const later = { dom: await live(page), ax: await axSel(page) };
  const { t0, l } = await page.evaluate(() => ({ t0: window.__t0, l: window.__l }));
  const log = l.map((e) => ({ dt: Math.round(e.at - t0), text: e.text }));
  const after = { value: await segs(group), calendarOpen: await calOpen(page) };
  info(`${label} 재선택`, { before, right, later, log, after, requests: [...reqs] });
  return { before, right, later, log, after, requests: [...reqs] };
}

const browser = await chromium.launch();
const FIX = new Date('2026-12-16T10:00:00+09:00');
async function ctxPage(width, reqs) {
  const ctx = await newGuardedContext(browser, { locale: 'ko-KR', viewport: { width, height: width === 390 ? 844 : 860 }, timezoneId: 'Asia/Seoul', colorScheme: 'light' }, sink);
  await ctx.addInitScript(LOG);
  const page = await ctx.newPage();
  await page.clock.setFixedTime(FIX);
  page.on('pageerror', (e) => check(`pageerror ${width}`, false, e.message));
  page.on('request', (r) => { if (r.url().startsWith(gw)) reqs.push(`${r.method()} ${r.url().slice(gw.length)}`); });
  return { ctx, page };
}
const TEXT = '선택한 날짜: 2026년 11월 15일';
const judge = (label, r) => {
  const clear = r.log.find((e) => e.text === '');
  const fill = r.log.find((e) => clear && e.text === TEXT && e.dt > clear.dt);
  check(`(1) ${label} 직후 비어 있음(DOM·트리)`, r.right.dom === '' && r.right.ax.length === 0, r.right);
  check(`(1) ${label} 300ms 뒤 "${TEXT}"로 다시 채워짐(DOM·트리)`, r.later.dom === TEXT && JSON.stringify(r.later.ax) === JSON.stringify([TEXT]), r.later);
  check(`(1) ${label} 비움→채움 간격 약 100ms`, clear && fill && fill.dt - clear.dt >= 80 && fill.dt - clear.dt <= 250, { log: r.log, gap: fill && clear ? fill.dt - clear.dt : null });
  check(`(2) ${label} 값 그대로`, r.before.value === r.after.value, { before: r.before.value, after: r.after.value });
  check(`(2) ${label} 달력 닫힘(열림=false)`, r.after.calendarOpen === false, r.after.calendarOpen);
  check(`(2) ${label} 재선택 중 게이트웨이 요청 0건`, r.requests.length === 0, r.requests);
};

try {
  /* plan 하루 종일(date) 1280·390 */
  const planToken = await newUser({ join: '/api/v1/plan/membership/join' });
  if (!(await api('GET', '/api/v1/plan/calendars', undefined, planToken))?.length) await api('POST', '/api/v1/plan/calendars', { calendarName: '개인', color: '#4f46e5' }, planToken);
  for (const width of [1280, 390]) {
    const reqs = [];
    const { ctx, page } = await ctxPage(width, reqs);
    await page.goto(`http://localhost:15176/?accessToken=${encodeURIComponent(planToken)}`);
    await page.locator('[data-tour="new-event"]').first().click();
    await page.getByRole('group', { name: '시작' }).waitFor();
    await page.getByText('하루 종일').click();
    const title = `PR155 r2 하루종일 ${width}`;
    await page.locator('.modal input.form-input, input.form-input').first().fill(title);
    const group = page.getByRole('group', { name: '시작' });
    await pick15(page, group);
    await page.waitForTimeout(300);
    check(`plan 하루 종일 ${width} 첫 선택 알림`, (await live(page)) === TEXT, await live(page));
    const firstClosed = !(await calOpen(page));
    if (!firstClosed) await page.keyboard.press('Escape');
    const saveBtn = page.getByRole('button', { name: '저장', exact: true }).last();
    const saveBefore = await saveBtn.isDisabled();
    const r = await repick(page, group, reqs, `plan 하루 종일 ${width}`);
    judge(`plan 하루 종일 ko ${width}`, r);
    check(`(2) plan 하루 종일 ${width} 달력 닫힘이 첫 선택과 같음`, firstClosed === !r.after.calendarOpen, { firstClosed, repickClosed: !r.after.calendarOpen });
    check(`(2) plan 하루 종일 ${width} 저장 버튼 상태 그대로`, saveBefore === (await saveBtn.isDisabled()), { before: saveBefore, after: await saveBtn.isDisabled() });
    await page.screenshot({ path: `${out}r2-plan-allday-${width}-repick.png` });
    if (width === 1280) {
      await saveBtn.click();
      await page.waitForTimeout(1500);
      const ev = await api('GET', '/api/v1/plan/events?from=2026-11-01T00:00:00&to=2026-12-01T00:00:00', undefined, planToken);
      const list = Array.isArray(ev) ? ev : ev?.content ?? [];
      const mine = list.find((e) => e.title === title);
      check('(2) plan 하루 종일 재선택 뒤 저장 → API 값 11-15 하루 종일', mine && String(mine.startDt).startsWith('2026-11-15'), mine ? { startDt: mine.startDt, endDt: mine.endDt, allDayYn: mine.allDayYn ?? mine.allDay } : ev);
    }
    await ctx.close();
  }

  /* blog 발행일(date) 1280: 저장 버튼·변경 문구 전후 */
  const admin = await newUser({ admin: true });
  const cats = await api('GET', '/api/v1/blog/admin/categories', undefined, admin);
  for (const width of [1280, 390]) {
    const post = await api('POST', '/api/v1/blog/admin/posts', { slug: `pr155r2-${Date.now().toString(36)}`, title: 'PR155 r2 같은 날짜', summary: 's', body: 'b', categoryCode: cats[0].code, tags: [] }, admin);
    const reqs = [];
    const { ctx, page } = await ctxPage(width, reqs);
    await page.goto(`http://localhost:15177/manage/posts/${post.postId}?accessToken=${encodeURIComponent(admin)}`);
    const group = page.getByRole('group', { name: /발행일/ });
    await group.waitFor({ timeout: 15000 });
    await page.waitForTimeout(500);
    const state = async () => ({
      buttons: await page.locator('form button, .editor-actions button, button.pill-button, button.button-primary').evaluateAll((bs) => [...new Set(bs)].filter((b) => b.offsetParent).map((b) => `${b.textContent.trim()}${b.disabled ? '(disabled)' : ''}`)),
      message: (await page.getByText('저장하지 않은 변경이 있어요.').count()) > 0 ? '저장하지 않은 변경이 있어요.' : '(없음)',
      value: await segs(group),
    });
    const s0 = await state();
    await pick15(page, group);
    await page.waitForTimeout(300);
    const firstClosed = !(await calOpen(page));
    if (!firstClosed) await page.keyboard.press('Escape');
    const s1 = await state();
    check(`blog 발행일 ${width} 첫 선택 알림`, (await live(page)) === TEXT, await live(page));
    await page.screenshot({ path: `${out}r2-blog-${width}-before-repick.png` });
    const r = await repick(page, group, reqs, `blog 발행일 ${width}`);
    const s2 = await state();
    judge(`blog 발행일 ko ${width}`, r);
    check(`(2) blog 발행일 ${width} 달력 닫힘이 첫 선택과 같음`, firstClosed === !r.after.calendarOpen, { firstClosed, repickClosed: !r.after.calendarOpen });
    check(`(2) blog 발행일 ${width} 재선택 전후 버튼·변경 문구·값 같음`, JSON.stringify(s1) === JSON.stringify(s2), { 처음: s0, 첫선택뒤: s1, 재선택뒤: s2 });
    await page.screenshot({ path: `${out}r2-blog-${width}-after-repick.png` });
    if (width === 1280) {
      reqs.length = 0;
      await page.getByRole('button', { name: '발행', exact: true }).click();
      await page.waitForTimeout(1500);
      const back = await api('GET', `/api/v1/blog/admin/posts/${post.postId}`, undefined, admin);
      check('(3) blog 재선택 뒤 발행 → API', back.status === 'PUBLISHED' && String(back.publishDate).startsWith('2026-11-15'), { status: back.status, publishDate: back.publishDate, requests: reqs.filter((x) => !x.startsWith('GET')) });
    }
    await ctx.close();
  }
} catch (e) {
  check('스크립트 예외', false, e.stack);
} finally {
  await browser.close();
}
check('운영 도메인 요청 0건', sink.length === 0, sink);
writeFileSync(`${out}samedate2-result.json`, JSON.stringify({ results, prodRequests: sink }, null, 2));
console.log(`\n통과 ${results.filter((r) => !r.info).length - fails.length}/${results.filter((r) => !r.info).length}, 실패 ${fails.length}: ${fails.join(' | ')}`);
console.log(`운영 도메인 요청: ${sink.length}건`);
process.exit(fails.length ? 1 : 0);
