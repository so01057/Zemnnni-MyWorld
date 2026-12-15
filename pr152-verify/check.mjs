import { chromium } from 'playwright';
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, writeFileSync } from 'node:fs';
import { newGuardedContext, assertLocalUrl } from '../../scripts/e2e-prod-guard.mjs';

const gateway = 'http://localhost:8080';
const PR = { blog: 'http://localhost:15177', plan: 'http://localhost:15176', portfolio: 'http://localhost:15180' };
const MAIN = { blog: 'http://localhost:15178', plan: 'http://localhost:15179', portfolio: 'http://localhost:15181' };
const out = new URL('./out/', import.meta.url).pathname.replace(/^\/(\w:)/, '$1');
mkdirSync(out, { recursive: true });
const sink = [];
const results = [];
const fails = [];
const check = (name, ok, detail) => { results.push({ name, ok: !!ok, detail }); if (!ok) fails.push(name); console.log(`${ok ? 'OK  ' : 'FAIL'} ${name} ${detail === undefined ? '' : JSON.stringify(detail)}`); };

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
  const loginId = `pr152${Date.now().toString(36)}${(seq++).toString(36)}`;
  const password = 'Verify-pr152-1!';
  await api('POST', '/api/v1/users', { loginId, password, nickname: 'pr152' });
  let { accessToken } = await api('POST', '/api/v1/auth/login', { loginId, password });
  if (admin) {
    const userId = JSON.parse(Buffer.from(accessToken.split('.')[1], 'base64url').toString()).sub;
    sql(`INSERT INTO auth_user_roles (id, user_id, role_id, creator, create_dt) SELECT '${ulid()}', '${userId}', id, 'pr152-verify', now() FROM auth_roles WHERE role_name = 'ROLE_ADMIN' ON CONFLICT DO NOTHING`);
    ({ accessToken } = await api('POST', '/api/v1/auth/login', { loginId, password }));
  }
  if (join) await api('POST', join, undefined, accessToken);
  return accessToken;
}

/* 라이브 영역 글자 변화 기록(읽힘 후보). 페이지가 뜨기 전에 심는다 */
const LIVE_LOG = () => {
  window.__liveLog = [];
  const seen = new WeakMap();
  const scan = () => {
    document.querySelectorAll('[aria-live],[role="status"],[role="alert"]').forEach((el) => {
      const t = el.textContent;
      if (seen.get(el) !== t) {
        seen.set(el, t);
        const cs = getComputedStyle(el);
        window.__liveLog.push({ at: Math.round(performance.now()), cls: String(el.className), role: el.getAttribute('role'), live: el.getAttribute('aria-live'), text: t, display: cs.display });
      }
    });
  };
  new MutationObserver(scan).observe(document, { subtree: true, childList: true, characterData: true });
};

/* DOM과 접근성 트리(CDP)에서 라이브 영역 상태 */
async function liveState(page) {
  const dom = await page.evaluate(() => [...document.querySelectorAll('[aria-live],[role="status"],[role="alert"]')].map((el) => {
    const cs = getComputedStyle(el);
    return { cls: String(el.className), role: el.getAttribute('role'), live: el.getAttribute('aria-live'), text: el.textContent, display: cs.display, visibility: cs.visibility, ariaHidden: !!el.closest('[aria-hidden="true"]'), parent: String(el.parentElement?.className ?? '') };
  }));
  const cdp = await page.context().newCDPSession(page);
  const { nodes } = await cdp.send('Accessibility.getFullAXTree');
  await cdp.detach();
  const byId = new Map(nodes.map((n) => [n.nodeId, n]));
  const textOf = (n) => (n.childIds ?? []).map((c) => byId.get(c)).filter((c) => c && !c.ignored).map((c) => c.role?.value === 'StaticText' ? (c.name?.value ?? '') : textOf(c)).join('');
  const lives = nodes.filter((n) => !n.ignored && (['alert', 'status'].includes(n.role?.value) || n.properties?.some((p) => p.name === 'live' && p.value?.value !== 'off')))
    .map((n) => ({ role: n.role?.value, text: textOf(n) }));
  const texts = nodes.filter((n) => !n.ignored && n.role?.value === 'StaticText').map((n) => n.name?.value ?? '');
  return { dom, lives, selectedDateEnglish: texts.filter((t) => t.includes('Selected date')), texts };
}
const ariaLines = async (loc) => (await loc.ariaSnapshot().catch((e) => `ariaSnapshot 실패 ${e.message}`)).split('\n').filter((l) => /- (status|alert)/.test(l)).map((l) => l.trim());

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
async function pixelDiff(a, b) {
  const p = await browser.newPage();
  const r = await p.evaluate(async ([a64, b64]) => {
    const load = (s) => new Promise((ok) => { const i = new Image(); i.onload = () => ok(i); i.src = 'data:image/png;base64,' + s; });
    const [ia, ib] = await Promise.all([load(a64), load(b64)]);
    const px = (img) => { const c = document.createElement('canvas'); c.width = img.width; c.height = img.height; const x = c.getContext('2d'); x.drawImage(img, 0, 0); return x.getImageData(0, 0, img.width, img.height).data; };
    if (ia.width !== ib.width || ia.height !== ib.height) return { sameSize: false, a: [ia.width, ia.height], b: [ib.width, ib.height], diff: -1 };
    const da = px(ia), db = px(ib); let diff = 0, maxDelta = 0; const where = [];
    for (let i = 0; i < da.length; i += 4) { const d = Math.max(Math.abs(da[i] - db[i]), Math.abs(da[i + 1] - db[i + 1]), Math.abs(da[i + 2] - db[i + 2])); if (d) { diff++; maxDelta = Math.max(maxDelta, d); if (where.length < 5) where.push([(i / 4) % ia.width, Math.floor(i / 4 / ia.width)]); } }
    return { sameSize: true, w: ia.width, h: ia.height, diff, maxDelta, where };
  }, [a.toString('base64'), b.toString('base64')]);
  await p.close();
  return r;
}

const L = {
  ko: { open: '달력 열기', prev: '이전 달', next: '다음 달', prevMonth: '2026년 11월', day15: /2026년 11월 15일/, sel: '선택한 날짜: 2026년 11월 15일', selRe: /^선택한 날짜: 2026년 11월 15일 (오후|PM) 3:00$/ },
  en: { open: 'Open calendar', prev: 'Previous month', next: 'Next month', prevMonth: 'November 2026', day15: /November 15/, sel: 'Selected date: November 15, 2026', selRe: /^Selected date: November 15, 2026(,| at) 3:00\sPM$/ },
};
const dump = {};

/* 칸을 열고 → 처음 상태 → 이전 달 → 11월 15일(→ 15:00) 고르기 */
async function selectFlow(page, group, label, code, datetime, shot) {
  const x = L[code];
  const before = await liveState(page);
  const selBefore = before.dom.filter((d) => d.parent.includes('') && d.cls === 'myworld-datepicker-live' && !d.parent.includes('myworld-datepicker-header'));
  await group.getByRole('button', { name: x.open }).click();
  await page.locator('.myworld-datepicker').waitFor();
  await page.waitForTimeout(400);
  const s0 = await liveState(page);
  if (shot) await page.screenshot({ path: `${out}${shot}-open.png` });
  check(`${label} 처음 열 때 보이는 라이브 영역 모두 빈 값`, s0.dom.filter((d) => d.display !== 'none').every((d) => d.text === '') && s0.lives.every((l) => l.text === ''), { dom: s0.dom.filter((d) => d.display !== 'none'), ax: s0.lives });
  check(`${label} 숨긴 react-datepicker 알림은 display:none, 트리에 없음`, s0.dom.filter((d) => d.cls.includes('react-datepicker__aria-live')).every((d) => d.display === 'none') && s0.selectedDateEnglish.length === (code === 'en' ? 0 : 0), { hidden: s0.dom.filter((d) => d.cls.includes('react-datepicker__aria-live')), axEnglish: s0.selectedDateEnglish });
  await page.getByRole('button', { name: x.prev }).click();
  await page.waitForTimeout(400);
  const s1 = await liveState(page);
  const aria1 = await ariaLines(page.locator('.myworld-datepicker'));
  const monthLives = s1.lives.filter((l) => l.text.includes(x.prevMonth));
  check(`${label} 달 넘김 알림 role=status 하나 "${x.prevMonth}"`, monthLives.length === 1 && monthLives[0].role === 'status' && monthLives[0].text === x.prevMonth && JSON.stringify(aria1) === JSON.stringify([`- status: ${x.prevMonth}`]), { ax: s1.lives, aria: aria1 });
  check(`${label} 옛 어순 달 글자 트리에 없음`, !s1.texts.some((t) => /^\d+월 \d{4}$|^November, 2026$|^2026 November$/.test(t)), s1.texts.filter((t) => t.includes('2026')).slice(0, 10));
  if (shot) await page.screenshot({ path: `${out}${shot}-prev.png` });
  await page.evaluate(() => { window.__liveLog = []; });
  await page.getByRole('option', { name: x.day15 }).click();
  await page.waitForTimeout(500);
  let s2 = await liveState(page);
  const afterDay = s2.lives.filter((l) => /선택한 날짜|Selected date/.test(l.text));
  if (datetime) {
    await page.locator('.react-datepicker__time-list-item', { hasText: /^15:00$|^3:00 PM$/ }).click();
    await page.waitForTimeout(500);
    s2 = await liveState(page);
  }
  const log = await page.evaluate(() => window.__liveLog);
  const sel = s2.lives.filter((l) => /선택한 날짜|Selected date/.test(l.text));
  const selDom = s2.dom.filter((d) => /선택한 날짜|Selected date/.test(d.text));
  const visibleSelDom = selDom.filter((d) => d.display !== 'none');
  const text = sel[0]?.text;
  const ok = datetime ? x.selRe.test(text ?? '') : text === x.sel;
  check(`${label} 선택 알림 문구`, sel.length === 1 && sel[0].role === 'status' && ok, { text, afterDayOnly: afterDay.map((l) => l.text) });
  check(`${label} 선택 알림 트리에 하나, 숨긴 영어 알림은 트리에 없음`, sel.length === 1 && visibleSelDom.length === 1 && s2.selectedDateEnglish.filter(() => code !== 'en').length === 0, { ax: sel, dom: selDom.map((d) => [d.cls, d.role, d.display, d.text]) });
  if (shot) await page.screenshot({ path: `${out}${shot}-picked.png` });
  const vals = await group.locator('input').evaluateAll((is) => is.map((i) => i.value));
  dump[label] = { before: before.dom, s0, s1: { lives: s1.lives, aria: aria1 }, s2: { lives: s2.lives, dom: s2.dom }, liveLog: log, vals };
  return { text, vals, log };
}

try {
  /* ---- blog 발행일(date) ko 1280, en 1280 ---- */
  const adminToken = await newUser({ admin: true });
  const cats = await api('GET', '/api/v1/blog/admin/categories', undefined, adminToken);
  const mkPost = async (slug) => api('POST', '/api/v1/blog/admin/posts', { slug, title: 'PR152 검증 글', summary: '선택 알림 확인', body: '본문', categoryCode: cats[0].code, tags: [] }, adminToken);
  const post = await mkPost(`pr152-${Date.now().toString(36)}`);
  const blogUrl = (base, id) => `${base}/manage/posts/${id}?accessToken=${encodeURIComponent(adminToken)}`;
  const modeOf = async (group) => (await group.locator('input').count()) > 3 ? 'datetime' : 'date';

  for (const [code, locale] of [['ko', 'ko-KR'], ['en', 'en-US']]) {
    const ctx = await ctxFor(locale, 1280);
    const page = await newPage(ctx, `blog ${locale}`);
    const p = code === 'ko' ? post : await mkPost(`pr152e-${Date.now().toString(36)}`);
    await page.goto(blogUrl(PR.blog, p.postId));
    const group = page.getByRole('group', { name: /발행일/ });
    await group.waitFor({ timeout: 15000 });
    const mode = await modeOf(group);
    check(`blog 발행일 칸 모드`, true, mode);
    const r = await selectFlow(page, group, `blog 발행일 ${locale} 1280`, code, mode === 'datetime', `blog-${code}-1280`);
    if (code === 'ko') {
      check('blog 고른 칸 값 2026-11-15', r.vals.join('-') === '2026-11-15', r.vals);
      await page.getByRole('button', { name: '발행', exact: true }).click();
      await page.waitForTimeout(1500);
      await page.screenshot({ path: `${out}blog-ko-1280-published.png` });
      const back = await api('GET', `/api/v1/blog/admin/posts/${post.postId}`, undefined, adminToken);
      check('blog 발행 후 API publishDate', back.status === 'PUBLISHED' && String(back.publishDate).startsWith('2026-11-15'), { status: back.status, publishDate: back.publishDate });
    }
    await ctx.close();
  }

  /* ---- plan 새 일정 시작(datetime) ko·en 390, 하루 종일(date) ko 390, 저장 ---- */
  const planToken = await newUser({ join: '/api/v1/plan/membership/join' });
  let calendarId = (await api('GET', '/api/v1/plan/calendars', undefined, planToken))?.[0]?.id;
  if (!calendarId) calendarId = (await api('POST', '/api/v1/plan/calendars', { calendarName: '개인', color: '#4f46e5' }, planToken)).id;
  for (const [code, locale, allDay] of [['ko', 'ko-KR', false], ['en', 'en-US', false], ['ko', 'ko-KR', true]]) {
    const ctx = await ctxFor(locale, 390);
    const page = await newPage(ctx, `plan ${locale}`);
    await page.goto(`${PR.plan}/?accessToken=${encodeURIComponent(planToken)}`);
    await page.locator('[data-tour="new-event"]').first().click();
    await page.waitForTimeout(500);
    if (allDay) await page.getByText('하루 종일').click();
    const group = page.getByRole('group', { name: '시작' });
    await group.waitFor({ timeout: 10000 });
    const mode = allDay ? 'date' : 'datetime';
    const r = await selectFlow(page, group, `plan 시작 ${mode} ${locale} 390`, code, !allDay, `plan-${code}-390-${mode}`);
    if (code === 'ko' && !allDay) {
      check('plan 시작 고른 값 2026-11-15 15:00', r.vals.join(',') === '2026,11,15,15,00', r.vals);
      if (await page.locator('.myworld-datepicker').count()) { await page.keyboard.press('Escape'); await page.waitForTimeout(300); }
      check('plan Escape 뒤 모달 남음', await group.isVisible(), null);
      await page.getByPlaceholder(/제목/).first().fill('PR152 검증 일정').catch(() => page.locator('input.form-input').first().fill('PR152 검증 일정'));
      const endGroup = page.getByRole('group', { name: '종료' });
      await endGroup.getByRole('button', { name: '달력 열기' }).click();
      await page.locator('.myworld-datepicker').waitFor();
      const hdr = await page.locator('.react-datepicker__current-month').textContent();
      if (hdr !== '2026년 11월') await page.getByRole('button', { name: '이전 달' }).click();
      await page.getByRole('option', { name: /2026년 11월 15일/ }).click();
      await page.locator('.react-datepicker__time-list-item', { hasText: /^16:00$/ }).click();
      await page.waitForTimeout(300);
      const endLive = (await liveState(page)).lives.filter((l) => l.text.includes('선택한 날짜'));
      check('plan 종료 선택 알림(각 칸 자기 알림 하나씩)', endLive.length === 2 && endLive.some((l) => /^선택한 날짜: 2026년 11월 15일 (오후|PM) 4:00$/.test(l.text)), endLive);
      if (await page.locator('.myworld-datepicker').count()) { await page.keyboard.press('Escape'); await page.waitForTimeout(300); }
      await page.screenshot({ path: `${out}plan-ko-390-before-save.png` });
      await page.getByRole('button', { name: '저장', exact: true }).last().click();
      await page.waitForTimeout(1500);
      const events = await api('GET', `/api/v1/plan/events?from=2026-11-01T00:00:00&to=2026-12-01T00:00:00`, undefined, planToken).catch((e) => ({ error: e.message }));
      const list = Array.isArray(events) ? events : events?.content ?? events;
      const mine = Array.isArray(list) ? list.find((e) => e.title === 'PR152 검증 일정') : null;
      check('plan 저장 후 API startDt·endDt', mine && String(mine.startDt).startsWith('2026-11-15T15:00') && String(mine.endDt).startsWith('2026-11-15T16:00'), mine ?? events);
    }
    await ctx.close();
  }

  /* ---- main 기준: 고른 뒤 react-datepicker 원래 알림이 무엇을 읽었나 ---- */
  for (const [app, label] of [['blog', 'main blog 발행일 date ko'], ['plan', 'main plan 시작 datetime ko']]) {
    const ctx = await ctxFor('ko-KR', 1280);
    const page = await newPage(ctx, label);
    let group;
    if (app === 'blog') { const p = await mkPost(`pr152m-${Date.now().toString(36)}`); await page.goto(blogUrl(MAIN.blog, p.postId)); group = page.getByRole('group', { name: /발행일/ }); }
    else { await page.goto(`${MAIN.plan}/?accessToken=${encodeURIComponent(planToken)}`); await page.locator('[data-tour="new-event"]').first().click(); group = page.getByRole('group', { name: '시작' }); }
    await group.waitFor({ timeout: 15000 });
    await group.getByRole('button', { name: '달력 열기' }).click();
    await page.getByRole('button', { name: '이전 달' }).click();
    await page.getByRole('option', { name: /2026년 11월 15일/ }).click();
    if (app === 'plan') await page.locator('.react-datepicker__time-list-item', { hasText: /^15:00$/ }).click();
    await page.waitForTimeout(500);
    const st = await liveState(page);
    const sel = st.lives.filter((l) => /Selected date|선택한 날짜/.test(l.text));
    check(`${label} (기준) 고른 뒤 알림`, true, { ax: sel, dom: st.dom.filter((d) => d.cls.includes('aria-live') || d.cls.includes('datepicker-live')).map((d) => [d.cls, d.role, d.display, d.parent, d.text]) });
    if (app === 'plan') await page.screenshot({ path: `${out}main-plan-ko-1280-datetime-picked.png` });
    await ctx.close();
  }

  /* ---- 배치 비교: PR 이미지와 main 이미지, 390·1280 라이트, 칸 닫힌 상태 ---- */
  const pfToken = await newUser({ join: '/api/v1/membership/join' });
  const post2 = await mkPost(`pr152b-${Date.now().toString(36)}`);
  const layoutScenes = {
    blog: { token: adminToken, path: `/manage/posts/${post2.postId}`, open: async () => {}, groups: [/발행일/] },
    plan: { token: planToken, path: '/', open: async (page) => { await page.locator('[data-tour="new-event"]').first().click(); }, groups: ['시작', '종료'] },
    portfolio: { token: pfToken, path: '/', open: async (page) => { await page.locator('[data-tour="new-portfolio"]').first().click(); }, groups: ['시작일', /종료일/] },
  };
  for (const [app, sc] of Object.entries(layoutScenes)) {
    for (const vp of [390, 1280]) {
      const shots = {};
      for (const [tag, base] of [['pr', PR[app]], ['main', MAIN[app]]]) {
        const ctx = await ctxFor('ko-KR', vp);
        const page = await newPage(ctx, `layout ${app} ${tag} ${vp}`);
        await page.goto(`${base}${sc.path}?accessToken=${encodeURIComponent(sc.token)}`);
        await page.waitForLoadState('networkidle').catch(() => {});
        await sc.open(page);
        const g0 = page.getByRole('group', { name: sc.groups[0] }).first();
        await g0.waitFor({ timeout: 15000 });
        await g0.scrollIntoViewIfNeeded();
        await page.waitForTimeout(800);
        await page.mouse.move(0, 0);
        shots[tag] = await page.screenshot({ path: `${out}cmp-${app}-${tag}-${vp}.png`, animations: 'disabled', caret: 'hide' });
        shots[`${tag}Boxes`] = [];
        for (const g of sc.groups) {
          const loc = page.getByRole('group', { name: g }).first();
          const field = loc.locator('xpath=ancestor::*[contains(@class,"form-field") or contains(@class,"form-row")][1]');
          shots[`${tag}Boxes`].push({ group: await loc.boundingBox(), field: await field.boundingBox().catch(() => null), fieldChildren: await field.evaluate((f) => [...f.children].map((c) => { const r = c.getBoundingClientRect(); return [c.tagName, String(c.className).slice(0, 40), Math.round(r.x), Math.round(r.y), Math.round(r.width), Math.round(r.height)]; })).catch(() => null) });
        }
        shots[`${tag}LiveCount`] = await page.locator('.myworld-datepicker-live').count();
        await ctx.close();
      }
      const diff = await pixelDiff(shots.pr, shots.main);
      const boxesSame = JSON.stringify(shots.prBoxes.map((b) => [b.group, b.field])) === JSON.stringify(shots.mainBoxes.map((b) => [b.group, b.field]));
      check(`배치 ${app} ${vp} 화면 다른 픽셀 0개, 칸 위치·크기 같음`, diff.sameSize && diff.diff === 0 && boxesSame, { diff, boxesSame, pr: shots.prBoxes, main: shots.mainBoxes, liveSpans: { pr: shots.prLiveCount, main: shots.mainLiveCount } });
      dump[`layout-${app}-${vp}`] = { diff, pr: shots.prBoxes, main: shots.mainBoxes };
    }
  }
} catch (e) {
  check('스크립트 예외', false, e.stack);
} finally {
  await browser.close();
}
check('운영 도메인 요청 0건', sink.length === 0, sink);
writeFileSync(`${out}result.json`, JSON.stringify({ results, dump, prodRequests: sink }, null, 2));
console.log(`\n통과 ${results.length - fails.length}/${results.length}, 실패 ${fails.length}: ${fails.join(' | ')}`);
console.log(`운영 도메인 요청: ${sink.length}건`);
process.exit(fails.length ? 1 : 0);
