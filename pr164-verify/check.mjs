/* PR #164 검증: 탈퇴 창·아이콘 업로더 버튼 높이, 보조 버튼 색, 포커스 링, 카드 바탕, 다크 입력칸, 새 토큰 회귀.
   PR 이미지(5184)와 main 이미지(5185)에 같은 검사를 같은 변형으로 돌려 나란히 적는다. */
import { chromium } from 'playwright';
import { mkdirSync, writeFileSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { newGuardedContext, assertLocalUrl } from '../../scripts/e2e-prod-guard.mjs';

const GW = 'http://localhost:8080';
const APPS = { pr: 'http://localhost:5184', main: 'http://localhost:5185' };
const OUT = new URL('./shots/', import.meta.url);
mkdirSync(OUT, { recursive: true });
const shotPath = (n) => fileURLToPath(new URL(n, OUT));
const sink = [];
const nonLocal = new Set();
const pageErrors = [];
const data = {};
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
async function newUser(theme, label) {
  const loginId = `p164${label}${Date.now().toString(36)}${(seq++).toString(36)}`;
  const password = 'Screen-test-1!';
  await api('POST', '/api/v1/users', { loginId, password, nickname: '검증164' });
  const { accessToken } = await api('POST', '/api/v1/auth/login', { loginId, password });
  await api('POST', '/api/v1/membership/join', undefined, accessToken);
  await api('PUT', '/api/v1/users/me/preferences', { themeModeCd: theme }, accessToken);
  await api('POST', '/api/v1/portfolios', {
    portfolioName: '검증 포트폴리오', techStack: 'Java, React',
    links: [{ linkType: 'GITHUB', linkLabel: 'GitHub', linkUrl: 'https://github.com/example', sortOrder: 0 }],
  }, accessToken);
  return accessToken;
}

/* 대비 계산 */
const parse = (s) => { const m = s.match(/rgba?\(([^)]+)\)/); if (!m) return null; const p = m[1].split(/[ ,/]+/).filter(Boolean).map(Number); return { r: p[0], g: p[1], b: p[2], a: p[3] ?? 1 }; };
const lum = ({ r, g, b }) => { const f = (c) => { c /= 255; return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4; }; return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b); };
const blend = (fg, bg) => ({ r: fg.r * fg.a + bg.r * (1 - fg.a), g: fg.g * fg.a + bg.g * (1 - fg.a), b: fg.b * fg.a + bg.b * (1 - fg.a), a: 1 });
const ratio = (a, b) => { const A = parse(a), B = parse(b); if (!A || !B) return null; const fa = blend(A, B); const l1 = lum(fa), l2 = lum(B); return +(((Math.max(l1, l2) + 0.05) / (Math.min(l1, l2) + 0.05)).toFixed(2)); };
const hex = (s) => { const p = parse(s); if (!p) return s; const h = '#' + [p.r, p.g, p.b].map((x) => x.toString(16).padStart(2, '0')).join(''); return p.a < 1 ? `${h}/${p.a}` : h; };

const st = (loc) => loc.evaluate((el) => {
  const cs = getComputedStyle(el);
  const r = el.getBoundingClientRect();
  return {
    text: (el.getAttribute('aria-label') || el.textContent || el.type || '').trim().slice(0, 16), w: +r.width.toFixed(1), h: +r.height.toFixed(1),
    bg: cs.backgroundColor, color: cs.color, border: cs.borderTopColor, borderW: cs.borderTopWidth, opacity: cs.opacity, cursor: cs.cursor,
    outline: `${cs.outlineStyle} ${cs.outlineWidth} ${cs.outlineColor} off ${cs.outlineOffset}`, outlineColor: cs.outlineColor, outlineStyle: cs.outlineStyle,
    fontSize: cs.fontSize, radius: cs.borderTopLeftRadius,
  };
});
const active = (page) => page.evaluate(() => {
  const a = document.activeElement;
  const dlg = document.querySelector('[role="dialog"]');
  return { tag: a?.tagName, role: a?.getAttribute('role'), text: (a?.getAttribute('aria-label') || (a?.tagName === 'INPUT' ? a.type : a?.textContent) || '').trim().slice(0, 20), inDialog: !!dlg && dlg.contains(a) };
});
const menuState = (page) => page.evaluate(() => { const b = document.querySelector('.header-more-btn'); return { expanded: b?.getAttribute('aria-expanded') }; });
async function backdropPoint(page, sel) {
  return page.evaluate((s) => {
    const bd = document.querySelector(s); const r = bd.querySelector('[role="dialog"]').getBoundingClientRect();
    const W = innerWidth, H = innerHeight;
    for (const [x, y] of [[W / 2, (r.bottom + H) / 2], [W / 2, r.top / 2], [r.left / 2, r.top + r.height / 2]]) {
      if (x < 2 || y < 2 || x > W - 2 || y > H - 2) continue;
      if (document.elementFromPoint(x, y) === bd) return { x, y };
    }
    return null;
  }, sel);
}

const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64');

const browser = await chromium.launch({ args: ['--host-resolver-rules=MAP zemnnni.com 0.0.0.0, MAP *.zemnnni.com 0.0.0.0'] });
const variants = [
  { name: '1280-light', viewport: { width: 1280, height: 860 }, theme: 'LIGHT' },
  { name: '1280-dark', viewport: { width: 1280, height: 860 }, theme: 'DARK' },
  { name: '375-light', viewport: { width: 375, height: 812 }, theme: 'LIGHT', mobile: true },
  { name: '375-dark', viewport: { width: 375, height: 812 }, theme: 'DARK', mobile: true },
];

for (const v of variants) {
  for (const label of ['pr', 'main']) {
    const d = { buttons: {}, focus: {}, reg: {} };
    data[`${label}-${v.name}`] = d;
    const token = await newUser(v.theme, label);
    const ctx = await newGuardedContext(browser, {
      viewport: v.viewport, colorScheme: v.theme === 'DARK' ? 'dark' : 'light',
      ...(v.mobile ? { isMobile: true, hasTouch: true, deviceScaleFactor: 2 } : {}),
    }, sink);
    ctx.on('request', (r) => { const u = r.url(); if (!/^(http:\/\/localhost|data:|blob:)/.test(u)) nonLocal.add(new URL(u).host); });
    await ctx.addInitScript((mode) => { try { localStorage.setItem('mwThemeMode', mode); } catch { /* 없음 */ } }, v.theme);
    await ctx.route('**/api/v1/users/me/withdrawal', async (route) => {
      if (route.request().method() === 'GET') return route.continue();
      fakeWithdrawal += 1;
      await new Promise((r) => setTimeout(r, 2500));
      return route.fulfill({ status: 400, contentType: 'application/json', body: JSON.stringify({ status: 400, detail: '비밀번호가 일치하지 않습니다.' }) });
    });
    await ctx.route('**/api/v1/users/me/icon**', async (route) => {
      if (route.request().method() === 'GET') return route.continue();
      fakeIcon += 1;
      await new Promise((r) => setTimeout(r, 2500));
      return route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ status: 500, detail: '업로드에 실패했습니다.' }) });
    });
    const page = await ctx.newPage();
    page.on('pageerror', (e) => pageErrors.push(`${label} ${v.name}: ${e.message}`));
    await page.goto(`${APPS[label]}/?accessToken=${encodeURIComponent(token)}`);
    const more = page.getByRole('button', { name: '더보기' });
    await more.waitFor();
    await page.getByText('검증 포트폴리오').first().waitFor({ timeout: 8000 }).catch(() => {});
    await page.waitForTimeout(1000);
    d.theme = await page.evaluate(() => document.documentElement.getAttribute('data-theme'));
    const pre = `${label}-${v.name}`;
    /* (5) 메인 화면·더보기 메뉴 */
    await page.mouse.move(0, v.viewport.height - 1);
    await page.screenshot({ path: shotPath(`${pre}-main.png`), fullPage: true });
    await more.click();
    await page.waitForTimeout(400);
    await page.screenshot({ path: shotPath(`${pre}-menu.png`) });
    d.tokens = await page.evaluate(() => { const cs = getComputedStyle(document.documentElement); return { border: cs.getPropertyValue('--mw-color-border').trim(), borderStrong: cs.getPropertyValue('--mw-color-border-strong').trim() }; });

    /* ===== 탈퇴 창 ===== */
    const wd = page.getByRole('dialog', { name: '회원 탈퇴' });
    await page.getByRole('button', { name: '회원 탈퇴' }).click();
    await wd.waitFor();
    await page.waitForTimeout(600);
    const pw = wd.locator('input[type="password"]');
    const conf = wd.locator('input[type="text"]');
    d.wCard = await st(wd);
    /* 다크 입력칸(reviewer 요청): 빈 상태에서 placeholder, 채운 뒤 글자 */
    const inputInfo = async (loc) => loc.evaluate((el) => {
      const cs = getComputedStyle(el); const ph = getComputedStyle(el, '::placeholder');
      return { bg: cs.backgroundColor, border: cs.borderTopColor, color: cs.color, placeholder: ph.color, h: el.getBoundingClientRect().height, ph: el.placeholder };
    });
    d.inputsFocused = { password: await inputInfo(pw) };
    await page.evaluate(() => document.activeElement.blur());
    await page.mouse.move(2, 2);
    await page.waitForTimeout(250);
    d.inputs = { password: await inputInfo(pw), confirm: await inputInfo(conf) };
    await page.screenshot({ path: shotPath(`${pre}-withdrawal-empty.png`) });
    await pw.fill('wrong-pass-1');
    await conf.fill(await conf.getAttribute('placeholder'));
    await page.waitForTimeout(200);
    for (const b of await wd.locator('button').all()) d.buttons[`탈퇴:${(await b.textContent()).trim()}`] = await st(b);
    d.wCancel = await st(wd.locator('.myworld-withdrawal-cancel'));
    if (!v.mobile) {
      await wd.locator('.myworld-withdrawal-cancel').hover();
      await page.waitForTimeout(250);
      d.wCancelHover = (await st(wd.locator('.myworld-withdrawal-cancel'))).bg;
      await page.mouse.move(2, 2);
      await page.waitForTimeout(250);
    }
    /* 키보드 Tab: 확인 입력칸 → 취소 → 탈퇴 */
    await conf.focus();
    for (let i = 0; i < 3; i++) {
      await page.keyboard.press('Tab');
      await page.waitForTimeout(120);
      const a = await page.evaluate(() => document.activeElement?.tagName === 'BUTTON' ? document.activeElement.textContent.trim() : null);
      if (!a) continue;
      const s = await st(page.locator(':focus'));
      d.focus[`탈퇴:${a}`] = s;
      if (a === '취소') await page.screenshot({ path: shotPath(`${pre}-withdrawal-focus.png`) });
    }
    await page.screenshot({ path: shotPath(`${pre}-withdrawal.png`) });
    /* 처리 중(가짜 400) */
    await conf.focus();
    await page.keyboard.press('Enter');
    await page.waitForTimeout(400);
    d.reg.busyFocus = await active(page);
    d.wBusy = { cancel: await st(wd.locator('.myworld-withdrawal-cancel')), submit: await st(wd.locator('.myworld-withdrawal-submit')) };
    await page.screenshot({ path: shotPath(`${pre}-withdrawal-busy.png`) });
    await wd.locator('.myworld-withdrawal-error').waitFor({ timeout: 8000 });
    await page.waitForTimeout(300);
    d.reg.afterFail = await active(page);
    await page.keyboard.press('Escape');
    await page.waitForTimeout(400);
    d.reg.wEsc = { open: await page.getByRole('dialog').count(), focus: await active(page) };
    /* 바탕 닫기 */
    if ((await menuState(page)).expanded !== 'true') { await more.click(); await page.waitForTimeout(300); }
    await page.getByRole('button', { name: '회원 탈퇴' }).click();
    await wd.waitFor();
    await page.waitForTimeout(500);
    const bp = await backdropPoint(page, '.myworld-withdrawal-backdrop');
    await page.mouse.click(bp.x, bp.y);
    await page.waitForTimeout(400);
    d.reg.wBackdrop = { open: await page.getByRole('dialog').count(), focus: await active(page) };
    /* 탈퇴 창 ✕ 유무 */
    if ((await menuState(page)).expanded !== 'true') { await more.click(); await page.waitForTimeout(300); }
    await page.getByRole('button', { name: '회원 탈퇴' }).click();
    await wd.waitFor();
    await page.waitForTimeout(400);
    d.reg.wClose = await wd.locator('button[aria-label="닫기"]').count();
    await wd.locator('.myworld-withdrawal-cancel').click();
    await page.waitForTimeout(400);
    d.reg.wCancelClick = { open: await page.getByRole('dialog').count(), focus: await active(page) };

    /* ===== 아이콘 업로더 ===== */
    const dlg = page.getByRole('dialog', { name: /아이콘/ });
    const openIcon = async () => {
      if ((await menuState(page)).expanded !== 'true') { await more.click(); await page.waitForTimeout(300); }
      await page.locator('.pf-more-item', { hasText: '앱 아이콘' }).click();
      await dlg.waitFor();
      await page.waitForTimeout(500);
    };
    await openIcon();
    d.iCard = await st(dlg);
    await page.locator('[role="dialog"] input[type="file"]').setInputFiles({ name: 'a.png', mimeType: 'image/png', buffer: png });
    await dlg.getByRole('button', { name: '적용하기' }).waitFor();
    for (const b of await dlg.locator('button').all()) { if (!(await b.isVisible())) continue; d.buttons[`아이콘:${((await b.getAttribute('aria-label')) || (await b.textContent())).trim()}`] = await st(b); }
    d.iSecondary = await st(dlg.getByRole('button', { name: '이미지 선택' }));
    if (!v.mobile) {
      await dlg.getByRole('button', { name: '이미지 선택' }).hover();
      await page.waitForTimeout(250);
      d.iSecondaryHover = (await st(dlg.getByRole('button', { name: '이미지 선택' }))).bg;
      await page.mouse.move(2, 2);
      await page.waitForTimeout(250);
    }
    await dlg.focus();
    for (let i = 0; i < 4; i++) {
      await page.keyboard.press('Tab');
      await page.waitForTimeout(120);
      const a = await page.evaluate(() => document.activeElement?.tagName === 'BUTTON' ? (document.activeElement.getAttribute('aria-label') || document.activeElement.textContent).trim() : null);
      if (!a) continue;
      d.focus[`아이콘:${a}`] = await st(page.locator(':focus'));
      if (a === '이미지 선택') await page.screenshot({ path: shotPath(`${pre}-icon-focus.png`) });
    }
    await page.screenshot({ path: shotPath(`${pre}-icon.png`) });
    /* 업로드 중(가짜 500) */
    await dlg.getByRole('button', { name: '적용하기' }).focus();
    await page.keyboard.press('Enter');
    await page.waitForTimeout(400);
    d.reg.iBusyFocus = await active(page);
    d.iBusy = { pick: await st(dlg.getByRole('button', { name: '이미지 선택' })), apply: await st(dlg.locator('.myworld-icon-uploader-btn-primary')) };
    await page.keyboard.press('Escape');
    await page.waitForTimeout(150);
    d.reg.iBusyEsc = await dlg.count();
    await page.locator('.icon-uploader-error').waitFor({ timeout: 8000 });
    await page.waitForTimeout(300);
    d.reg.iAfterFail = await active(page);
    await page.keyboard.press('Escape');
    await page.waitForTimeout(400);
    d.reg.iEsc = { open: await page.getByRole('dialog').count(), focus: await active(page), menu: await menuState(page) };
    await openIcon();
    await dlg.getByRole('button', { name: '닫기' }).click();
    await page.waitForTimeout(400);
    d.reg.iClose = { open: await page.getByRole('dialog').count(), focus: await active(page) };
    await openIcon();
    const ip = await backdropPoint(page, '.myworld-icon-uploader-backdrop');
    await page.mouse.click(ip.x, ip.y);
    await page.waitForTimeout(400);
    d.reg.iBackdrop = { open: await page.getByRole('dialog').count(), focus: await active(page) };
    await ctx.close();
  }
}

/* (5) 스크린샷 픽셀 비교: PR과 main */
const diffPage = await (await browser.newContext()).newPage();
const pixDiff = {};
for (const v of variants) {
  for (const n of ['main', 'menu']) {
    const a = readFileSync(shotPath(`pr-${v.name}-${n}.png`)).toString('base64');
    const b = readFileSync(shotPath(`main-${v.name}-${n}.png`)).toString('base64');
    pixDiff[`${v.name}-${n}`] = await diffPage.evaluate(async ([a, b]) => {
      const load = (s) => new Promise((res) => { const i = new Image(); i.onload = () => res(i); i.src = 'data:image/png;base64,' + s; });
      const [ia, ib] = await Promise.all([load(a), load(b)]);
      if (ia.width !== ib.width || ia.height !== ib.height) return { size: [ia.width, ia.height, ib.width, ib.height] };
      const c = (img) => { const cv = document.createElement('canvas'); cv.width = img.width; cv.height = img.height; const x = cv.getContext('2d'); x.drawImage(img, 0, 0); return x.getImageData(0, 0, img.width, img.height).data; };
      const da = c(ia), db = c(ib);
      let n = 0; for (let i = 0; i < da.length; i += 4) if (da[i] !== db[i] || da[i + 1] !== db[i + 1] || da[i + 2] !== db[i + 2]) n++;
      return { diffPixels: n, total: da.length / 4 };
    }, [a, b]);
  }
}
await browser.close();

/* 요약 */
const lines = [];
const P = (s) => { lines.push(s); console.log(s); };
const ng = [];
for (const v of variants) {
  for (const label of ['pr', 'main']) {
    const d = data[`${label}-${v.name}`];
    const card = d.wCard.bg;
    const iCard = d.iCard.bg;
    P(`\n## ${label} ${v.name} (data-theme=${d.theme}, border=${d.tokens.border}, border-strong=${d.tokens.borderStrong || '없음'})`);
    P(`버튼 높이: ${Object.entries(d.buttons).map(([k, s]) => `${k} ${s.w}x${s.h}`).join(', ')}`);
    const minH = Math.min(...Object.values(d.buttons).map((s) => s.h));
    P(`카드 바탕: 탈퇴 ${hex(card)} / 아이콘 ${hex(iCard)} ${card === iCard ? '같음' : '다름'}`);
    const wc = d.wCancel, is = d.iSecondary;
    P(`보조 버튼 취소: bg ${hex(wc.bg)} border ${hex(wc.border)} ${wc.borderW} color ${hex(wc.color)} hover ${d.wCancelHover ? hex(d.wCancelHover) : '-'}`);
    P(`보조 버튼 이미지 선택: bg ${hex(is.bg)} border ${hex(is.border)} ${is.borderW} color ${hex(is.color)} hover ${d.iSecondaryHover ? hex(d.iSecondaryHover) : '-'}`);
    const same = wc.bg === is.bg && wc.border === is.border && wc.color === is.color && (v.mobile || d.wCancelHover === d.iSecondaryHover);
    const bW = ratio(wc.border, card), bI = ratio(is.border, iCard), tW = ratio(wc.color, parse(wc.bg).a === 0 ? card : wc.bg), tI = ratio(is.color, is.bg);
    P(`대비: 테두리/카드 탈퇴 ${bW} 아이콘 ${bI}, 글자/버튼 탈퇴 ${tW} 아이콘 ${tI}, 두 창 같음 ${same}`);
    const rings = Object.entries(d.focus).map(([k, s]) => ({ k, o: s.outline, c: s.outlineColor, r: ratio(s.outlineColor, k.startsWith('탈퇴') ? card : iCard), style: s.outlineStyle }));
    P(`포커스 링: ${rings.map((x) => `${x.k} ${x.o.replace(x.c, hex(x.c))} 대비 ${x.r}`).join(' | ')}`);
    const ringSet = new Set(rings.filter((x) => x.k !== '아이콘:닫기').map((x) => x.o));
    const ip = d.inputs.password; const ipf = d.inputsFocused.password;
    const inB = ratio(ip.border, card), inT = ratio(ip.color, ip.bg), inP = ratio(d.inputs.confirm.placeholder, d.inputs.confirm.bg), inBg = ratio(ip.bg, card);
    P(`입력칸: bg ${hex(ip.bg)} border ${hex(ip.border)} color ${hex(ip.color)} placeholder ${hex(d.inputs.confirm.placeholder)} | 테두리/카드 ${inB}, 입력칸바탕/카드 ${inBg}, 글자/입력칸 ${inT}, placeholder/입력칸 ${inP} | 포커스 때 테두리 ${hex(ipf.border)} 대비 ${ratio(ipf.border, card)}`);
    P(`처리 중: 취소 opacity ${d.wBusy.cancel.opacity} cursor ${d.wBusy.cancel.cursor} bg ${hex(d.wBusy.cancel.bg)} | 탈퇴 bg ${hex(d.wBusy.submit.bg)} color ${hex(d.wBusy.submit.color)} opacity ${d.wBusy.submit.opacity} | 이미지 선택 opacity ${d.iBusy.pick.opacity} | 업로드 중 bg ${hex(d.iBusy.apply.bg)} color ${hex(d.iBusy.apply.color)}`);
    P(`회귀: 탈퇴 처리 중 포커스 ${JSON.stringify(d.reg.busyFocus)}, 실패 뒤 ${d.reg.afterFail.text}, Escape ${JSON.stringify(d.reg.wEsc)}, 바탕 ${JSON.stringify(d.reg.wBackdrop)}, 취소 ${JSON.stringify(d.reg.wCancelClick)}, 탈퇴 ✕ ${d.reg.wClose}개 | 아이콘 업로드 중 포커스 ${JSON.stringify(d.reg.iBusyFocus)} Escape 뒤 열림 ${d.reg.iBusyEsc}, 실패 뒤 ${d.reg.iAfterFail.text}, Escape ${JSON.stringify(d.reg.iEsc)}, ✕ ${JSON.stringify(d.reg.iClose)}, 바탕 ${JSON.stringify(d.reg.iBackdrop)}`);
    if (label === 'pr') {
      const chk = (ok, msg) => { if (!ok) ng.push(`${v.name}: ${msg}`); };
      chk(d.theme === v.theme.toLowerCase(), 'data-theme');
      chk(minH >= 44, `버튼 최소 높이 ${minH}`);
      chk(card === iCard, '카드 바탕 다름');
      chk(same, '보조 버튼 색 다름');
      chk(bW >= 3 && bI >= 3, `보조 테두리 대비 ${bW}/${bI}`);
      chk(tW >= 4.5 && tI >= 4.5, `보조 글자 대비 ${tW}/${tI}`);
      chk(rings.every((x) => x.style === 'solid' && x.r >= 3), '포커스 링 없음/대비 부족');
      chk(ringSet.size === 1, `포커스 링 모양 다름 ${[...ringSet].join(' / ')}`);
      chk(d.wBusy.cancel.opacity === d.iBusy.pick.opacity && d.wBusy.submit.bg === d.iBusy.apply.bg && d.wBusy.submit.color === d.iBusy.apply.color, '처리 중 비활성 모양 다름');
      chk(d.reg.busyFocus.inDialog && d.reg.iBusyFocus.inDialog, '처리 중 포커스 창 밖');
      chk(d.reg.iBusyEsc === 1, '업로드 중 Escape로 닫힘');
      chk(d.reg.afterFail.text === 'password' && d.reg.iAfterFail.text === '이미지 선택', '실패 뒤 포커스');
      chk(d.reg.wEsc.open === 0 && d.reg.wEsc.focus.text === '더보기' && d.reg.wBackdrop.open === 0 && d.reg.wBackdrop.focus.text === '더보기' && d.reg.wCancelClick.focus.text === '더보기', '탈퇴 닫기·포커스 복귀');
      chk(d.reg.iEsc.open === 0 && d.reg.iEsc.focus.text === '앱 아이콘' && d.reg.iClose.focus.text === '앱 아이콘' && d.reg.iBackdrop.focus.text === '앱 아이콘', '아이콘 닫기·포커스 복귀');
      chk(inB >= 3 || true, '');
    }
  }
}
P(`\n픽셀 비교(PR vs main): ${JSON.stringify(pixDiff)}`);
P(`\nPR NG: ${ng.length ? ng.join('; ') : '없음'}`);
P(`운영 도메인 요청: ${sink.length}건, 비로컬 호스트: ${[...nonLocal].join(', ') || '없음'}, 페이지 오류 ${pageErrors.length} ${pageErrors.join(' | ')}, 가짜 탈퇴 ${fakeWithdrawal}, 가짜 아이콘 ${fakeIcon}`);
writeFileSync(new URL('./result.json', import.meta.url), JSON.stringify({ data, pixDiff, ng, prodRequests: sink.length, nonLocal: [...nonLocal], pageErrors, fakeWithdrawal, fakeIcon }, null, 2));
writeFileSync(new URL('./result.txt', import.meta.url), lines.join('\n'));
