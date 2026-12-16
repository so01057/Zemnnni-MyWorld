/* PR #160 검증: 탈퇴 창·아이콘 업로더 처리 중 포커스, 숨은 status, 닫힘 막기, ✕ 44px, 비활성 모양, PR #154 회귀.
   APP_URL(기본 PR 5184)과 LABEL(pr|main)로 PR 이미지와 main 이미지에 같은 검사를 돌린다. */
import { chromium } from 'playwright';
import { mkdirSync, writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { newGuardedContext, assertLocalUrl } from '../../scripts/e2e-prod-guard.mjs';

const GW = 'http://localhost:8080';
const LABEL = process.env.LABEL || 'pr';
const APP = process.env.APP_URL || (LABEL === 'main' ? 'http://localhost:5185' : 'http://localhost:5184');
const OUT = new URL(`./shots/`, import.meta.url);
mkdirSync(OUT, { recursive: true });
const sink = [];
const requestLog = [];
const results = [];
const pageErrors = [];
let fakeWithdrawal = 0;
let fakeIcon = 0;

async function api(method, path, body, token) {
  const res = await fetch(assertLocalUrl(GW + path), {
    method,
    headers: { 'Content-Type': 'application/json', ...(token ? { Authorization: `Bearer ${token}` } : {}) },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const json = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(`${method} ${path} ${res.status} ${JSON.stringify(json)}`);
  return json.data;
}

let seq = 0;
async function newUser(theme) {
  const loginId = `p160${LABEL}${Date.now().toString(36)}${(seq++).toString(36)}`;
  const password = 'Screen-test-1!';
  await api('POST', '/api/v1/users', { loginId, password, nickname: '검증160' });
  const { accessToken } = await api('POST', '/api/v1/auth/login', { loginId, password });
  await api('POST', '/api/v1/membership/join', undefined, accessToken);
  await api('PUT', '/api/v1/users/me/preferences', { themeModeCd: theme }, accessToken);
  return accessToken;
}

function rec(variant, item, ok, detail) {
  results.push({ variant, item, ok, detail });
  console.log(`${ok ? 'OK' : 'NG'} [${LABEL} ${variant}] ${item}${detail ? ' — ' + detail : ''}`);
}

const active = (page) => page.evaluate(() => {
  const a = document.activeElement;
  const dlg = document.querySelector('[role="dialog"]');
  return {
    tag: a?.tagName, role: a?.getAttribute('role'),
    text: (a?.getAttribute('aria-label') || (a?.tagName === 'INPUT' ? a.type : a?.textContent) || '').trim().slice(0, 20),
    inDialog: !!dlg && dlg.contains(a),
  };
});
const menuState = (page) => page.evaluate(() => {
  const b = document.querySelector('.header-more-btn');
  return { expanded: b?.getAttribute('aria-expanded'), dropdown: !!document.querySelector('.header-more-dropdown') };
});
const docEsc = (page) => page.evaluate(() => window.__docEsc);

async function backdropPoint(page, backdropSel) {
  return page.evaluate((sel) => {
    const bd = document.querySelector(sel);
    const card = bd.querySelector('[role="dialog"]');
    const r = card.getBoundingClientRect();
    const W = innerWidth, H = innerHeight;
    const cands = [[r.left / 2, r.top + r.height / 2], [W / 2, (r.bottom + H) / 2], [W / 2, r.top / 2], [(r.right + W) / 2, r.top + r.height / 2]];
    for (const [x, y] of cands) {
      if (x < 2 || y < 2 || x > W - 2 || y > H - 2) continue;
      if (document.elementFromPoint(x, y) === bd) return { x, y };
    }
    return null;
  }, backdropSel);
}

/* 접근성 트리에서 대화상자 안 status 노드와 포커스 노드를 찾는다 */
async function axInfo(page) {
  /* page.accessibility.snapshot()은 Playwright 1.63에 없어 같은 정보를 CDP 접근성 트리에서 읽는다 */
  const cdp = await page.context().newCDPSession(page);
  const { nodes } = await cdp.send('Accessibility.getFullAXTree');
  await cdp.detach();
  const byId = new Map(nodes.map((n) => [n.nodeId, n]));
  const textOf = (n) => (n.childIds || []).map((id) => { const c = byId.get(id); return c ? (c.name?.value || '') + textOf(c) : ''; }).join('');
  const found = { focused: null, status: [] };
  for (const n of nodes) {
    if (n.ignored) continue;
    const props = Object.fromEntries((n.properties || []).map((p) => [p.name, p.value?.value]));
    if (props.focused) found.focused = { role: n.role?.value, name: n.name?.value };
    if (n.role?.value === 'status') found.status.push({ name: n.name?.value || '', text: textOf(n), live: props.live });
  }
  return found;
}

const style = (loc) => loc.evaluate((el) => {
  const cs = getComputedStyle(el);
  return { bg: cs.backgroundColor, color: cs.color, border: cs.borderColor, opacity: cs.opacity, cursor: cs.cursor };
});

const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64');
const pngData = `data:image/png;base64,${png.toString('base64')}`;

const browser = await chromium.launch({ args: ['--host-resolver-rules=MAP zemnnni.com 0.0.0.0, MAP *.zemnnni.com 0.0.0.0'] });
const variants = [
  { name: '1280-light', viewport: { width: 1280, height: 860 }, theme: 'LIGHT' },
  { name: '1280-dark', viewport: { width: 1280, height: 860 }, theme: 'DARK' },
  { name: '390-light', viewport: { width: 390, height: 844 }, theme: 'LIGHT', mobile: true },
  { name: '390-dark', viewport: { width: 390, height: 844 }, theme: 'DARK', mobile: true },
];
const disabledStyles = {};

for (const v of variants) {
  const token = await newUser(v.theme);
  const ctx = await newGuardedContext(browser, {
    viewport: v.viewport, colorScheme: v.theme === 'DARK' ? 'dark' : 'light',
    ...(v.mobile ? { isMobile: true, hasTouch: true, deviceScaleFactor: 2 } : {}),
  }, sink);
  ctx.on('request', (r) => { const u = r.url(); if (!u.startsWith('http://localhost') && !u.startsWith('data:') && !u.startsWith('blob:')) requestLog.push(u); });
  await ctx.addInitScript((mode) => {
    try { localStorage.setItem('mwThemeMode', mode); } catch { /* 없음 */ }
    window.__docEsc = 0;
    document.addEventListener('keydown', (e) => { if (e.key === 'Escape') window.__docEsc += 1; });
  }, v.theme);
  const withdrawalDelay = 2500;
  await ctx.route('**/api/v1/users/me/withdrawal', async (route) => {
    if (route.request().method() === 'GET') return route.continue();
    fakeWithdrawal += 1;
    await new Promise((r) => setTimeout(r, withdrawalDelay));
    return route.fulfill({ status: 400, contentType: 'application/json', body: JSON.stringify({ status: 400, detail: '비밀번호가 일치하지 않습니다.' }) });
  });
  let iconMode = 'fail';
  await ctx.route('**/api/v1/users/me/icon**', async (route) => {
    const m = route.request().method();
    if (m === 'GET') return route.continue();
    fakeIcon += 1;
    await new Promise((r) => setTimeout(r, 2500));
    if (iconMode === 'ok') {
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ status: 200, data: { appKey: 'portfolio', uploaded: true, iconUrl192: pngData } }) });
    }
    return route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ status: 500, detail: '업로드에 실패했습니다.' }) });
  });
  const page = await ctx.newPage();
  page.on('pageerror', (e) => pageErrors.push(`${v.name}: ${e.message}`));
  await page.goto(`${APP}/?accessToken=${encodeURIComponent(token)}`);
  const more = page.getByRole('button', { name: '더보기' });
  await more.waitFor();
  await page.waitForTimeout(800);
  const theme = await page.evaluate(() => document.documentElement.getAttribute('data-theme'));
  rec(v.name, 'data-theme', theme === v.theme.toLowerCase(), theme);
  const shot = (n) => page.screenshot({ path: fileURLToPath(new URL(`${LABEL}-${v.name}-${n}.png`, OUT)) });
  const iconBtn = page.locator('.pf-more-item', { hasText: '앱 아이콘' });
  const dialog = page.getByRole('dialog', { name: /아이콘/ });
  const openMenu = async () => {
    if ((await menuState(page)).expanded !== 'true') { await more.click(); await page.waitForTimeout(300); }
  };
  const openIcon = async () => {
    await openMenu();
    await iconBtn.click();
    await dialog.waitFor();
    await page.waitForTimeout(400);
  };

  /* ===== (1) 탈퇴 창: 틀린 비밀번호로 키보드 제출 ===== */
  const wBtn = page.getByRole('button', { name: '회원 탈퇴' });
  const wd = page.getByRole('dialog', { name: '회원 탈퇴' });
  await openMenu();
  await wBtn.click();
  await wd.waitFor();
  await page.waitForTimeout(700);
  const pw = wd.locator('input[type="password"]');
  const conf = wd.locator('input[type="text"]');
  const hasPw = (await pw.count()) > 0;
  if (hasPw) await pw.fill('wrong-pass-1');
  await conf.fill(await conf.getAttribute('placeholder'));
  await conf.focus();
  const w0 = fakeWithdrawal;
  await page.keyboard.press('Enter');
  await page.waitForTimeout(400);
  const wBusy = await active(page);
  const wStatus = await page.evaluate(() => { const el = document.querySelector('[role="dialog"] [role="status"]'); return el ? { text: el.textContent, w: el.getBoundingClientRect().width, h: el.getBoundingClientRect().height } : null; });
  const wAx = await axInfo(page);
  const submitTxt = await wd.locator('.myworld-withdrawal-submit').textContent();
  rec(v.name, '(1) 탈퇴 처리 중 포커스 대화상자 안(BODY 아님)', wBusy.inDialog && wBusy.tag !== 'BODY', JSON.stringify(wBusy));
  rec(v.name, '(1) 탈퇴 처리 중 숨은 role=status "처리 중…"', !!wStatus && wStatus.text === '처리 중…' && wStatus.w <= 1 && wAx.status.some((s) => /처리 중/.test(s.name + s.text)),
    JSON.stringify({ wStatus, axStatus: wAx.status, axFocused: wAx.focused, submitTxt }));
  /* 처리 중 Tab도 대화상자 밖으로 안 나가는지 */
  await page.keyboard.press('Tab');
  const wTab = await active(page);
  rec(v.name, '(1) 탈퇴 처리 중 Tab 뒤에도 포커스 창 안', wTab.inDialog, JSON.stringify(wTab));
  await shot('01-withdrawal-busy');
  const e0 = await docEsc(page);
  await page.keyboard.press('Escape');
  await page.waitForTimeout(200);
  rec(v.name, '(1) 처리 중 Escape: 창 유지, 전파 0', (await wd.count()) === 1 && (await docEsc(page)) - e0 === 0, `delta=${(await docEsc(page)) - e0}`);
  if ((await wd.count()) === 0) { await openMenu(); await wBtn.click(); await wd.waitFor(); await page.waitForTimeout(600); if (hasPw) await pw.fill('wrong-pass-1'); await conf.fill(await conf.getAttribute('placeholder')); await conf.focus(); await page.keyboard.press('Enter'); await page.waitForTimeout(300); }
  const bp = await backdropPoint(page, '.myworld-withdrawal-backdrop');
  await page.mouse.click(bp.x, bp.y);
  await page.waitForTimeout(200);
  const wBd = await active(page);
  rec(v.name, '(1) 처리 중 바탕 누름: 창 유지, 포커스 창 안', (await wd.count()) === 1 && wBd.inDialog, JSON.stringify(wBd));
  /* 처리 중 비활성 버튼 모양 */
  disabledStyles[`${v.name}-withdrawal`] = {
    cancel: await style(wd.locator('.myworld-withdrawal-cancel')),
    submit: await style(wd.locator('.myworld-withdrawal-submit')),
  };
  if ((await wd.count()) === 0) { await openMenu(); await wBtn.click(); await wd.waitFor(); await page.waitForTimeout(600); if (hasPw) await pw.fill('wrong-pass-1'); await conf.fill(await conf.getAttribute('placeholder')); await conf.focus(); await page.keyboard.press('Enter'); await page.waitForTimeout(300); }
  await wd.locator('.myworld-withdrawal-error').waitFor({ timeout: 8000 });
  await page.waitForTimeout(300);
  const wAfter = await active(page);
  const inv = await page.evaluate(() => {
    const d = document.querySelector('[role="dialog"]');
    return [...d.querySelectorAll('input')].map((i) => ({ type: i.type, invalid: i.getAttribute('aria-invalid'), describedby: i.getAttribute('aria-describedby') }));
  });
  const errTxt = (await wd.locator('.myworld-withdrawal-error').textContent()).trim();
  const errRole = await wd.locator('.myworld-withdrawal-error').getAttribute('role');
  const statusAfter = await page.evaluate(() => document.querySelector('[role="dialog"] [role="status"]')?.textContent ?? null);
  rec(v.name, '(1) 가짜 탈퇴 응답 1건(실제 탈퇴 없음)', fakeWithdrawal - w0 === 1, `fake=${fakeWithdrawal - w0}`);
  rec(v.name, '(1) 실패 뒤 포커스 = 입력칸', wAfter.tag === 'INPUT' && wAfter.text === (hasPw ? 'password' : 'text'), JSON.stringify(wAfter));
  const target = inv.find((i) => i.type === (hasPw ? 'password' : 'text'));
  rec(v.name, '(1) 실패 뒤 오류 문구·role=alert·aria-invalid·describedby', /비밀번호가 일치하지 않습니다/.test(errTxt) && errRole === 'alert' && target?.invalid === 'true' && !!target?.describedby,
    JSON.stringify({ errTxt, errRole, inv, statusAfter }));
  await shot('02-withdrawal-failed');
  await page.keyboard.press('Escape');
  await page.waitForTimeout(400);
  const wClose = await active(page);
  rec(v.name, '(4) 실패 뒤 Escape: 닫힘, 포커스 = 더보기', (await page.getByRole('dialog').count()) === 0 && wClose.text === '더보기', JSON.stringify(wClose));

  /* ===== (2) 아이콘 업로더: 키보드로 적용하기 (실패 → 성공) ===== */
  for (const [mode, key] of [['fail', 'Enter'], ['ok', ' ']]) {
    iconMode = mode;
    await openIcon();
    await page.locator('[role="dialog"] input[type="file"]').setInputFiles({ name: 'a.png', mimeType: 'image/png', buffer: png });
    const apply = dialog.getByRole('button', { name: '적용하기' });
    await apply.waitFor();
    await apply.focus();
    const i0 = fakeIcon;
    await page.keyboard.press(key === ' ' ? 'Space' : 'Enter');
    await page.waitForTimeout(400);
    const busy = await active(page);
    const busyTxt = await dialog.locator('.myworld-icon-uploader-btn-primary').textContent().catch(() => null);
    const ax = await axInfo(page);
    rec(v.name, `(2) 업로드(${mode}, ${key === ' ' ? 'Space' : 'Enter'}) 중 포커스 대화상자 안`, busy.inDialog && busy.tag !== 'BODY', JSON.stringify({ busy, busyTxt, axFocused: ax.focused }));
    if (mode === 'fail') {
      await shot('03-icon-uploading');
      const closeBtn = dialog.locator('.myworld-icon-uploader-close');
      disabledStyles[`${v.name}-icon`] = {
        close: await style(closeBtn), pick: await style(dialog.getByRole('button', { name: '이미지 선택' })),
        apply: await style(dialog.locator('.myworld-icon-uploader-btn-primary')),
        closeDisabled: await closeBtn.isDisabled(),
      };
    }
    const e1 = await docEsc(page);
    await page.keyboard.press('Escape');
    await page.waitForTimeout(150);
    rec(v.name, `(2) 업로드(${mode}) 중 Escape: 닫히지 않음, 전파 0`, (await dialog.count()) === 1 && (await docEsc(page)) - e1 === 0, `delta=${(await docEsc(page)) - e1}`);
    const reopenBusy = async () => {
      if ((await dialog.count()) === 1) return;
      await page.waitForTimeout(2700);
      await openIcon();
      await page.locator('[role="dialog"] input[type="file"]').setInputFiles({ name: 'a.png', mimeType: 'image/png', buffer: png });
      await dialog.getByRole('button', { name: '적용하기' }).focus();
      await page.keyboard.press('Enter');
      await page.waitForTimeout(300);
    };
    await reopenBusy();
    const ip = await backdropPoint(page, '.myworld-icon-uploader-backdrop');
    await page.mouse.click(ip.x, ip.y);
    await page.waitForTimeout(150);
    const afterBd = await active(page);
    rec(v.name, `(2) 업로드(${mode}) 중 바탕 누름: 닫히지 않음, 포커스 창 안`, (await dialog.count()) === 1 && afterBd.inDialog, JSON.stringify(afterBd));
    await reopenBusy();
    await dialog.locator('.myworld-icon-uploader-close').click({ force: true, timeout: 1000 }).catch(() => {});
    await page.waitForTimeout(150);
    rec(v.name, `(2) 업로드(${mode}) 중 ✕ 누름: 닫히지 않음`, (await dialog.count()) === 1, '');
    await reopenBusy();
    if (mode === 'fail') await page.locator('.icon-uploader-error').waitFor({ timeout: 8000 });
    else await dialog.getByRole('button', { name: '기본 아이콘으로 되돌리기' }).waitFor({ timeout: 8000 });
    await page.waitForTimeout(300);
    const done = await active(page);
    rec(v.name, `(2) 업로드 ${mode === 'ok' ? '성공' : '실패'} 뒤 포커스 = 이미지 선택`, done.tag === 'BUTTON' && done.text === '이미지 선택', JSON.stringify(done));
    rec(v.name, `(2) 업로드(${mode}) 요청 1건(route 가짜)`, fakeIcon - i0 === 1, `n=${fakeIcon - i0}`);
    if (mode === 'ok' && (await dialog.getByRole('button', { name: '기본 아이콘으로 되돌리기' }).count()) === 0) await page.waitForTimeout(100);
    if (mode === 'ok') await shot('04-icon-uploaded');
    /* ✕ 크기·Escape 회귀: 모달만 닫히고 메뉴 남음, 포커스 = 앱 아이콘 */
    const box = await dialog.locator('.myworld-icon-uploader-close').boundingBox();
    rec(v.name, `(3) 아이콘 ✕ 누름 영역 44×44 이상`, box.width >= 44 && box.height >= 44, `${box.width}x${box.height}`);
    const e2 = await docEsc(page);
    await page.keyboard.press('Escape');
    await page.waitForTimeout(400);
    const m1 = await menuState(page);
    const a1 = await active(page);
    rec(v.name, `(4) 끝난 뒤 Escape 1회: 모달만 닫힘, 메뉴 남음, 포커스 = 앱 아이콘, 전파 0`,
      (await page.getByRole('dialog').count()) === 0 && m1.expanded === 'true' && a1.text === '앱 아이콘' && (await docEsc(page)) - e2 === 0, JSON.stringify({ m1, a1 }));
  }

  /* ===== (2') 처음 열었을 때(업로드 없음) 포커스 자리 회귀 ===== */
  await openIcon();
  const first = await active(page);
  rec(v.name, '(4) 아이콘 창 처음 열림: 포커스 = 대화상자 자체', first.role === 'dialog', JSON.stringify(first));
  await shot('05-icon-open');

  /* ===== (4) 회귀: ✕ 마우스, 바탕 마우스 → 포커스 앱 아이콘, inert·Tab ===== */
  const props = await page.evaluate(() => {
    const d = document.querySelector('[role="dialog"]');
    const bd = d.parentElement;
    return { inert: [...document.body.children].filter((c) => c !== bd && c.inert).length, portal: bd.parentElement === document.body };
  });
  let out = 0;
  for (let i = 0; i < 8; i++) { await page.keyboard.press('Tab'); if (!(await active(page)).inDialog) out++; }
  for (let i = 0; i < 8; i++) { await page.keyboard.press('Shift+Tab'); if (!(await active(page)).inDialog) out++; }
  rec(v.name, '(4) inert·포털·Tab×8·Shift+Tab×8 밖으로 0', props.inert > 0 && props.portal && out === 0 && (await page.getByRole('button', { name: '더보기' }).count()) === 0, JSON.stringify({ ...props, out }));
  await dialog.getByRole('button', { name: '닫기' }).click();
  await page.waitForTimeout(500);
  let a = await active(page);
  let m = await menuState(page);
  rec(v.name, '(4) ✕ 마우스: 모달만 닫힘, 메뉴 남음, 포커스 = 앱 아이콘', (await page.getByRole('dialog').count()) === 0 && m.expanded === 'true' && a.text === '앱 아이콘', JSON.stringify({ a, m }));
  await openIcon();
  const pt = await backdropPoint(page, '.myworld-icon-uploader-backdrop');
  await page.mouse.click(pt.x, pt.y);
  await page.waitForTimeout(500);
  a = await active(page);
  m = await menuState(page);
  rec(v.name, '(4) 바탕 마우스: 모달만 닫힘, 메뉴 남음, 포커스 = 앱 아이콘', (await page.getByRole('dialog').count()) === 0 && m.expanded === 'true' && a.text === '앱 아이콘', JSON.stringify({ a, m }));
  await page.keyboard.press('Escape');
  await page.waitForTimeout(300);
  a = await active(page);
  m = await menuState(page);
  rec(v.name, '(4) Escape 2회째: 메뉴 닫힘, 포커스 = 더보기', m.expanded === 'false' && a.text === '더보기', JSON.stringify({ a, m }));

  /* 모달 없을 때 바깥 누름 → 메뉴 닫힘 */
  await openMenu();
  const outPt = await page.evaluate(() => {
    const W = innerWidth, H = innerHeight;
    for (const [x, y] of [[20, H - 20], [W / 2, H - 20], [20, H / 2]]) {
      const el = document.elementFromPoint(x, y);
      if (el && !document.querySelector('.header-more-wrap').contains(el) && !el.closest('.header-more-dropdown')) return { x, y };
    }
    return null;
  });
  await page.mouse.click(outPt.x, outPt.y);
  await page.waitForTimeout(400);
  m = await menuState(page);
  rec(v.name, '(4) 모달 없이 바깥 누름: 메뉴 닫힘', m.expanded === 'false' && !m.dropdown, JSON.stringify(m));

  /* 탈퇴 창: 카드 안 입력·드래그 선택, 바탕 클릭 복귀 */
  await openMenu();
  await wBtn.click();
  await wd.waitFor();
  await page.waitForTimeout(600);
  const wcloseBtns = await wd.locator('button[aria-label="닫기"]').count();
  rec(v.name, '(3) 탈퇴 창 ✕ 버튼 유무(참고)', true, `✕=${wcloseBtns}`);
  const c2 = wd.locator('input[type="text"]');
  await c2.click();
  await page.keyboard.type('abcdefghij');
  const cb = await c2.boundingBox();
  await page.mouse.move(cb.x + cb.width - 6, cb.y + cb.height / 2);
  await page.mouse.down();
  await page.mouse.move(cb.x + 4, cb.y + cb.height / 2, { steps: 8 });
  await page.mouse.up();
  const sel = await c2.evaluate((el) => ({ s: el.selectionStart, e: el.selectionEnd, v: el.value }));
  rec(v.name, '(4) 탈퇴 카드 안 입력·드래그 선택, 창 유지', sel.v === 'abcdefghij' && sel.e - sel.s >= 5 && (await wd.count()) === 1, JSON.stringify(sel));
  const bp2 = await backdropPoint(page, '.myworld-withdrawal-backdrop');
  await page.mouse.click(bp2.x, bp2.y);
  await page.waitForTimeout(500);
  a = await active(page);
  rec(v.name, '(4) 탈퇴 바탕 마우스: 닫힘, 포커스 = 더보기', (await page.getByRole('dialog').count()) === 0 && a.text === '더보기', JSON.stringify(a));
  await ctx.close();
}
await browser.close();

/* 비활성 모양 비교 */
for (const v of variants) {
  const w = disabledStyles[`${v.name}-withdrawal`];
  const i = disabledStyles[`${v.name}-icon`];
  if (!w || !i) continue;
  const sameSub = w.cancel.opacity === i.pick.opacity && w.cancel.cursor === i.pick.cursor;
  const samePri = w.submit.bg === i.apply.bg && w.submit.color === i.apply.color && w.submit.opacity === i.apply.opacity && w.submit.cursor === i.apply.cursor && w.submit.border === i.apply.border;
  rec(v.name, '(3) 처리 중 보조 버튼(취소↔이미지 선택) opacity·cursor 같음', sameSub, JSON.stringify({ 취소: w.cancel, 이미지선택: i.pick }));
  rec(v.name, '(3) 처리 중 주 버튼(처리 중…↔업로드 중...) 색·opacity·cursor·테두리 같음', samePri, JSON.stringify({ 탈퇴: w.submit, 업로드: i.apply }));
  rec(v.name, '(3) 처리 중 ✕ disabled·opacity 0.5·cursor default', i.closeDisabled && i.close.opacity === '0.5' && i.close.cursor === 'default', JSON.stringify(i.close));
}

const summary = {
  label: LABEL, app: APP, ok: results.filter((r) => r.ok).length, ng: results.filter((r) => !r.ok).length,
  prodRequests: sink.length, nonLocalRequests: requestLog, pageErrors, fakeWithdrawal, fakeIcon, disabledStyles, results,
};
writeFileSync(new URL(`./result-${LABEL}.json`, import.meta.url), JSON.stringify(summary, null, 2));
console.log(`\n[${LABEL}] 결과 OK ${summary.ok} / NG ${summary.ng}, 운영 도메인 요청: ${sink.length}건, 비로컬 요청 ${requestLog.length}, 페이지 오류 ${pageErrors.length}, 가짜 탈퇴 ${fakeWithdrawal}, 가짜 아이콘 ${fakeIcon}`);
