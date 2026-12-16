/* PR #165 검증: 탈퇴 창 입력칸 테두리·placeholder·글자·라벨 대비, 포커스 윤곽선, 오류 상태, 다른 앱 모양, PR #164·#160 회귀.
   portfolio는 PR 이미지(5184)와 main 이미지(5185)를 같은 변형으로 나란히 잰다. invest(5175)·plan(5176)은 PR 체크아웃 vite dev 서버.
   탈퇴 POST는 route가 가짜 400으로 받는다(실제 탈퇴 0건). */
import { chromium } from 'playwright';
import { mkdirSync, writeFileSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { newGuardedContext, assertLocalUrl } from '../../scripts/e2e-prod-guard.mjs';

const GW = 'http://localhost:8080';
const OUT = new URL('./shots/', import.meta.url);
mkdirSync(OUT, { recursive: true });
const shotPath = (n) => fileURLToPath(new URL(n, OUT));
const sink = [];
const nonLocal = new Set();
const pageErrors = [];
const data = {};
let fakeWithdrawal = 0;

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

const JOIN = { portfolio: '/api/v1/membership/join', invest: '/api/v1/invest/membership/join', plan: '/api/v1/plan/membership/join' };
let seq = 0;
async function newUser(theme, app) {
  const loginId = `p165${app.slice(0, 3)}${Date.now().toString(36)}${(seq++).toString(36)}`;
  const password = 'Screen-test-1!';
  await api('POST', '/api/v1/users', { loginId, password, nickname: '검증165' });
  const { accessToken } = await api('POST', '/api/v1/auth/login', { loginId, password });
  await api('POST', JOIN[app], undefined, accessToken);
  await api('PUT', '/api/v1/users/me/preferences', { themeModeCd: theme }, accessToken);
  if (app === 'portfolio') {
    await api('POST', '/api/v1/portfolios', { portfolioName: '검증 포트폴리오', techStack: 'Java, React', links: [] }, accessToken);
  }
  return accessToken;
}

/* 대비 계산(WCAG 2.x 상대 휘도, 반투명은 바탕에 섞음) */
const parse = (s) => { const m = String(s).match(/rgba?\(([^)]+)\)/); if (!m) return null; const p = m[1].split(/[ ,/]+/).filter(Boolean).map(Number); return { r: p[0], g: p[1], b: p[2], a: p[3] ?? 1 }; };
const lum = ({ r, g, b }) => { const f = (c) => { c /= 255; return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4; }; return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b); };
const blend = (fg, bg) => ({ r: fg.r * fg.a + bg.r * (1 - fg.a), g: fg.g * fg.a + bg.g * (1 - fg.a), b: fg.b * fg.a + bg.b * (1 - fg.a), a: 1 });
const ratio = (a, b) => { const A = parse(a), B = parse(b); if (!A || !B) return null; const l1 = lum(blend(A, B)), l2 = lum(B); return +(((Math.max(l1, l2) + 0.05) / (Math.min(l1, l2) + 0.05)).toFixed(2)); };
const hex = (s) => { const p = parse(s); if (!p) return s; const h = '#' + [p.r, p.g, p.b].map((x) => Math.round(x).toString(16).padStart(2, '0')).join(''); return p.a < 1 ? `${h}/${p.a}` : h; };

const inputInfo = (loc) => loc.evaluate((el) => {
  const cs = getComputedStyle(el); const ph = getComputedStyle(el, '::placeholder');
  return {
    bg: cs.backgroundColor, border: cs.borderTopColor, borderW: cs.borderTopWidth, color: cs.color, placeholder: ph.color, phOpacity: ph.opacity,
    outline: `${cs.outlineStyle} ${cs.outlineWidth} off ${cs.outlineOffset}`, outlineColor: cs.outlineColor, outlineStyle: cs.outlineStyle,
    h: +el.getBoundingClientRect().height.toFixed(1), invalid: el.getAttribute('aria-invalid'), describedby: el.getAttribute('aria-describedby'),
  };
});
const st = (loc) => loc.evaluate((el) => {
  const cs = getComputedStyle(el); const r = el.getBoundingClientRect();
  return { text: (el.textContent || '').trim().slice(0, 16), w: +r.width.toFixed(1), h: +r.height.toFixed(1), bg: cs.backgroundColor, color: cs.color, border: cs.borderTopColor, opacity: cs.opacity, outline: `${cs.outlineStyle} ${cs.outlineWidth} off ${cs.outlineOffset}`, outlineColor: cs.outlineColor };
});
const active = (page) => page.evaluate(() => {
  const a = document.activeElement; const dlg = document.querySelector('[role="dialog"]');
  return { tag: a?.tagName, text: (a?.getAttribute('aria-label') || (a?.tagName === 'INPUT' ? a.type : a?.tagName === 'FORM' ? 'dialog' : a?.textContent) || '').trim().slice(0, 20), inDialog: !!dlg && dlg.contains(a) };
});
async function backdropPoint(page) {
  return page.evaluate(() => {
    const bd = document.querySelector('.myworld-withdrawal-backdrop'); const r = bd.querySelector('[role="dialog"]').getBoundingClientRect();
    const W = innerWidth, H = innerHeight;
    for (const [x, y] of [[W / 2, (r.bottom + H) / 2], [W / 2, r.top / 2], [r.left / 2, r.top + r.height / 2]]) {
      if (x < 2 || y < 2 || x > W - 2 || y > H - 2) continue;
      if (document.elementFromPoint(x, y) === bd) return { x, y };
    }
    return null;
  });
}

const browser = await chromium.launch({ args: ['--host-resolver-rules=MAP zemnnni.com 0.0.0.0, MAP *.zemnnni.com 0.0.0.0'] });
const variants = [
  { name: '1280-light', viewport: { width: 1280, height: 860 }, theme: 'LIGHT' },
  { name: '1280-dark', viewport: { width: 1280, height: 860 }, theme: 'DARK' },
  { name: '375-light', viewport: { width: 375, height: 812 }, theme: 'LIGHT', mobile: true },
  { name: '375-dark', viewport: { width: 375, height: 812 }, theme: 'DARK', mobile: true },
];
const targets = [
  ...variants.flatMap((v) => [{ v, label: 'pr', app: 'portfolio', url: 'http://localhost:5184', full: true }, { v, label: 'main', app: 'portfolio', url: 'http://localhost:5185', full: true }]),
  ...[variants[0], variants[1]].flatMap((v) => [{ v, label: 'pr', app: 'invest', url: 'http://localhost:5175' }, { v, label: 'pr', app: 'plan', url: 'http://localhost:5176' }]),
];

for (const { v, label, app, url, full } of targets) {
  const key = `${app}-${label}-${v.name}`;
  const d = { reg: {} };
  data[key] = d;
  const token = await newUser(v.theme, app);
  const ctx = await newGuardedContext(browser, {
    viewport: v.viewport, colorScheme: v.theme === 'DARK' ? 'dark' : 'light', locale: 'ko-KR', timezoneId: 'Asia/Seoul',
    ...(v.mobile ? { isMobile: true, hasTouch: true, deviceScaleFactor: 2 } : {}),
  }, sink);
  ctx.on('request', (r) => { const u = r.url(); if (!/^(http:\/\/localhost|ws:\/\/localhost|data:|blob:)/.test(u)) nonLocal.add(new URL(u).host); });
  await ctx.route((u) => u.hostname === 'developers.kakao.com', (route) => route.fulfill({ status: 200, contentType: 'application/javascript', body: '' }));
  await ctx.addInitScript((mode) => { try { localStorage.setItem('mwThemeMode', mode); } catch { /* 없음 */ } }, v.theme);
  await ctx.route('**/api/v1/users/me/withdrawal', async (route) => {
    if (route.request().method() === 'GET') return route.continue();
    fakeWithdrawal += 1;
    await new Promise((r) => setTimeout(r, 1500));
    return route.fulfill({ status: 400, contentType: 'application/json', body: JSON.stringify({ status: 400, detail: '비밀번호가 일치하지 않습니다.' }) });
  });
  const page = await ctx.newPage();
  page.on('pageerror', (e) => pageErrors.push(`${key}: ${e.message}`));
  await page.goto(`${url}/?accessToken=${encodeURIComponent(token)}`);
  const more = page.getByRole('button', { name: '더보기' });
  await more.waitFor({ timeout: 30000 });
  await page.waitForTimeout(1500);
  d.theme = await page.evaluate(() => document.documentElement.getAttribute('data-theme'));
  const openDialog = async () => {
    if ((await more.getAttribute('aria-expanded')) !== 'true') { await more.click(); await page.waitForTimeout(300); }
    await page.getByRole('menuitem', { name: '회원 탈퇴' }).or(page.getByRole('button', { name: '회원 탈퇴' })).first().click();
    const wd = page.getByRole('dialog', { name: '회원 탈퇴' });
    await wd.waitFor();
    await wd.locator('input').first().waitFor();
    await page.waitForTimeout(500);
    return wd;
  };
  const wd = await openDialog();
  const pw = wd.locator('input[type="password"]');
  const conf = wd.locator('input[type="text"]');
  d.hasPassword = await pw.count();
  const card = (await st(wd)).bg;
  d.card = card;
  d.tokens = await page.evaluate(() => { const cs = getComputedStyle(document.documentElement); const g = (n) => cs.getPropertyValue(n).trim(); return { border: g('--mw-color-border'), borderStrong: g('--mw-color-border-strong'), bgBase: g('--mw-color-bg-base'), bgSurface: g('--mw-color-bg-surface'), muted: g('--mw-color-text-muted'), appBorder: g('--color-border'), appBgBase: g('--color-bg-base') }; });
  /* 빈 상태(포커스 없음) */
  await page.evaluate(() => document.activeElement.blur());
  await page.mouse.move(2, 2);
  await page.waitForTimeout(250);
  d.pw = d.hasPassword ? await inputInfo(pw) : null;
  d.conf = await inputInfo(conf);
  d.label = await wd.locator('.myworld-withdrawal-field > span').first().evaluate((el) => getComputedStyle(el).color);
  d.strong = await wd.locator('.myworld-withdrawal-field strong').first().evaluate((el) => getComputedStyle(el).color);
  d.list = await wd.locator('.myworld-withdrawal-list').evaluate((el) => getComputedStyle(el).color);
  const pre = `${app}-${label}-${v.name}`;
  await wd.screenshot({ path: shotPath(`${pre}-empty.png`) });
  if (!full) { await ctx.close(); continue; }

  /* 키보드 Tab: 대화상자 → 첫 입력칸 */
  await wd.focus();
  await page.keyboard.press('Tab');
  await page.waitForTimeout(200);
  d.tabTarget = await active(page);
  d.focusInput = await inputInfo(page.locator(':focus'));
  await wd.screenshot({ path: shotPath(`${pre}-focus.png`) });
  /* 버튼(PR #164) */
  await (d.hasPassword ? pw : conf).fill('wrong-pass-1');
  await conf.fill(await conf.getAttribute('placeholder'));
  await page.waitForTimeout(150);
  d.btnCancel = await st(wd.locator('.myworld-withdrawal-cancel'));
  d.btnSubmit = await st(wd.locator('.myworld-withdrawal-submit'));
  /* 제출 → 처리 중(PR #160) → 가짜 400 */
  await conf.focus();
  await page.keyboard.press('Enter');
  await page.waitForTimeout(400);
  d.reg.busyFocus = await active(page);
  await wd.locator('.myworld-withdrawal-error').waitFor({ timeout: 8000 });
  await page.waitForTimeout(300);
  d.reg.afterFail = await active(page);
  d.errFocused = await inputInfo(page.locator(':focus')).catch(() => null);
  await wd.screenshot({ path: shotPath(`${pre}-error-focused.png`) });
  await page.evaluate(() => document.activeElement.blur());
  await page.mouse.move(2, 2);
  await page.waitForTimeout(250);
  d.errPw = d.hasPassword ? await inputInfo(pw) : null;
  d.errConf = await inputInfo(conf);
  d.errText = await wd.locator('.myworld-withdrawal-error').evaluate((el) => { const cs = getComputedStyle(el); return { color: cs.color, role: el.getAttribute('role'), id: el.id, text: el.textContent.trim() }; });
  await wd.screenshot({ path: shotPath(`${pre}-error.png`) });
  /* 입력을 고치면 aria-invalid 풀림 */
  await (d.hasPassword ? pw : conf).fill('wrong-pass-2');
  d.reg.invalidAfterEdit = await (d.hasPassword ? pw : conf).getAttribute('aria-invalid');
  /* 닫기: Escape */
  await page.keyboard.press('Escape');
  await page.waitForTimeout(400);
  d.reg.esc = { open: await page.getByRole('dialog').count(), focus: await active(page) };
  /* 바탕 */
  await openDialog();
  const bp = await backdropPoint(page);
  if (bp) await page.mouse.click(bp.x, bp.y);
  await page.waitForTimeout(400);
  d.reg.backdrop = { point: !!bp, open: await page.getByRole('dialog').count(), focus: await active(page) };
  /* ✕·취소 */
  const wd2 = await openDialog();
  d.reg.closeX = await wd2.locator('button[aria-label="닫기"]').count();
  await wd2.locator('.myworld-withdrawal-cancel').click();
  await page.waitForTimeout(400);
  d.reg.cancel = { open: await page.getByRole('dialog').count(), focus: await active(page) };
  await ctx.close();
}

/* 나란히 이미지(PR 왼쪽, main 오른쪽) */
const comp = await (await browser.newContext()).newPage();
for (const v of variants) {
  for (const s of ['empty', 'focus', 'error']) {
    const a = readFileSync(shotPath(`portfolio-pr-${v.name}-${s}.png`)).toString('base64');
    const b = readFileSync(shotPath(`portfolio-main-${v.name}-${s}.png`)).toString('base64');
    const out = await comp.evaluate(async ([a, b, dark]) => {
      const load = (x) => new Promise((res) => { const i = new Image(); i.onload = () => res(i); i.src = 'data:image/png;base64,' + x; });
      const [ia, ib] = await Promise.all([load(a), load(b)]);
      const pad = 24, head = 36;
      const cv = document.createElement('canvas'); cv.width = ia.width + ib.width + pad * 3; cv.height = Math.max(ia.height, ib.height) + head + pad;
      const x = cv.getContext('2d'); x.fillStyle = dark ? '#0d1117' : '#f6f8fa'; x.fillRect(0, 0, cv.width, cv.height);
      x.fillStyle = dark ? '#e6edf3' : '#1f2328'; x.font = 'bold 20px sans-serif';
      x.fillText('PR #165', pad, 26); x.fillText('main', ia.width + pad * 2, 26);
      x.drawImage(ia, pad, head); x.drawImage(ib, ia.width + pad * 2, head);
      return cv.toDataURL('image/png').split(',')[1];
    }, [a, b, v.theme === 'DARK']);
    writeFileSync(shotPath(`side-${v.name}-${s}.png`), Buffer.from(out, 'base64'));
  }
}
await browser.close();

/* 요약 */
const lines = [];
const P = (s) => { lines.push(s); console.log(s); };
const ng = [];
for (const [key, d] of Object.entries(data)) {
  const card = d.card;
  const inp = d.pw || d.conf;
  const r = {
    borderCard: ratio(inp.border, card), borderInput: ratio(inp.border, inp.bg), inputCard: ratio(inp.bg, card),
    text: ratio(inp.color, inp.bg), ph: ratio(d.conf.placeholder, d.conf.bg), label: ratio(d.label, card), strong: ratio(d.strong, card), list: ratio(d.list, card),
  };
  d.ratios = r;
  P(`\n## ${key} (data-theme=${d.theme}, card ${hex(card)}, tokens ${JSON.stringify(d.tokens)})`);
  P(`입력칸: bg ${hex(inp.bg)} border ${hex(inp.border)} ${inp.borderW} color ${hex(inp.color)} placeholder ${hex(d.conf.placeholder)} op ${d.conf.phOpacity} 높이 ${inp.h} | 라벨 ${hex(d.label)} strong ${hex(d.strong)} 목록 ${hex(d.list)}`);
  P(`대비: 테두리/카드 ${r.borderCard}, 테두리/입력바탕 ${r.borderInput}, 입력바탕/카드 ${r.inputCard}, 글자/입력 ${r.text}, placeholder/입력 ${r.ph}, 라벨/카드 ${r.label}, strong/카드 ${r.strong}, 목록/카드 ${r.list}`);
  if (d.pw) P(`확인 문구 칸도 같음: ${d.pw.border === d.conf.border && d.pw.bg === d.conf.bg && d.pw.color === d.conf.color}`);
  if (d.focusInput) {
    const f = d.focusInput;
    d.ratios.focus = ratio(f.outlineColor, card); d.ratios.focusBorder = ratio(f.border, card);
    P(`Tab 포커스: ${JSON.stringify(d.tabTarget)} 윤곽선 ${f.outline} ${hex(f.outlineColor)} 대비/카드 ${d.ratios.focus}, 테두리 ${hex(f.border)} 대비/카드 ${d.ratios.focusBorder}`);
    const e = d.errPw || d.errConf;
    d.ratios.err = ratio(d.errText.color, card); d.ratios.errBorder = ratio(e.border, card);
    P(`오류: 문구 ${hex(d.errText.color)} 대비/카드 ${d.ratios.err} role=${d.errText.role} "${d.errText.text}" | 입력 aria-invalid=${e.invalid} describedby=${e.describedby === d.errText.id} 테두리 ${hex(e.border)}(${d.ratios.errBorder}) | 실패 뒤 포커스 ${JSON.stringify(d.reg.afterFail)} 테두리 ${d.errFocused ? hex(d.errFocused.border) + ' 윤곽선 ' + hex(d.errFocused.outlineColor) : '-'} | 고친 뒤 aria-invalid=${d.reg.invalidAfterEdit}`);
    P(`버튼: 취소 ${d.btnCancel.w}x${d.btnCancel.h} bg ${hex(d.btnCancel.bg)} border ${hex(d.btnCancel.border)}(${ratio(d.btnCancel.border, card)}) color ${hex(d.btnCancel.color)} | 탈퇴하기 ${d.btnSubmit.w}x${d.btnSubmit.h}`);
    P(`회귀: 처리 중 포커스 ${JSON.stringify(d.reg.busyFocus)}, Escape ${JSON.stringify(d.reg.esc)}, 바탕 ${JSON.stringify(d.reg.backdrop)}, ✕ ${d.reg.closeX}개, 취소 ${JSON.stringify(d.reg.cancel)}`);
  }
  if (key.includes('-pr-')) {
    const chk = (ok, msg) => { if (!ok) ng.push(`${key}: ${msg}`); };
    chk(d.theme === key.split('-').pop(), `data-theme ${d.theme}`);
    chk(r.borderCard >= 3, `테두리/카드 ${r.borderCard}`);
    chk(r.ph >= 4.5 && d.conf.phOpacity === '1', `placeholder ${r.ph}`);
    chk(r.text >= 4.5 && r.label >= 4.5, `글자 ${r.text} 라벨 ${r.label}`);
    if (d.focusInput) {
      chk(d.tabTarget.tag === 'INPUT' && d.focusInput.outlineStyle === 'solid' && d.ratios.focus >= 3, `포커스 ${JSON.stringify(d.tabTarget)} ${d.ratios.focus}`);
      chk(d.ratios.err >= 4.5, `오류 문구 ${d.ratios.err}`);
      chk((d.errPw || d.errConf).invalid === 'true' && d.reg.invalidAfterEdit === null, 'aria-invalid');
      chk(d.btnCancel.h >= 44 && d.btnSubmit.h >= 44, '버튼 44px');
      chk(d.reg.busyFocus.inDialog, '처리 중 포커스');
      chk(d.reg.esc.open === 0 && d.reg.backdrop.open === 0 && d.reg.cancel.open === 0, '닫기');
      chk([d.reg.esc, d.reg.backdrop, d.reg.cancel].every((x) => x.focus.text === '더보기'), '닫은 뒤 포커스 더보기');
    }
  }
}
/* 앱끼리 같은 모양 */
for (const t of ['1280-light', '1280-dark']) {
  const sig = (k) => { const d = data[k]; const i = d.pw || d.conf; return [d.card, i.bg, i.border, i.color, d.conf.placeholder, d.label].map(hex).join(' '); };
  const s = ['portfolio', 'invest', 'plan'].map((a) => `${a}: ${sig(`${a}-pr-${t}`)}`);
  const same = new Set(['portfolio', 'invest', 'plan'].map((a) => sig(`${a}-pr-${t}`))).size === 1;
  P(`\n앱 비교 ${t} (card input-bg border color placeholder label): ${s.join(' | ')} → ${same ? '세 앱 같음' : '다름'}`);
  if (!same) ng.push(`앱 모양 다름 ${t}`);
}
P(`\nPR NG: ${ng.length ? ng.join('; ') : '없음'}`);
P(`운영 도메인 요청: ${sink.length}건, 비로컬 호스트: ${[...nonLocal].join(', ') || '없음'}, 페이지 오류 ${pageErrors.length} ${pageErrors.join(' | ')}, 가짜 탈퇴 POST ${fakeWithdrawal}`);
writeFileSync(new URL('./result.json', import.meta.url), JSON.stringify({ data, ng, prodRequests: sink.length, nonLocal: [...nonLocal], pageErrors, fakeWithdrawal }, null, 2));
writeFileSync(new URL('./result.txt', import.meta.url), lines.join('\n'));
