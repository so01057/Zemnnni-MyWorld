import { chromium } from 'playwright';
import { writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { newGuardedContext, assertLocalUrl } from '../../scripts/e2e-prod-guard.mjs';

const GW = 'http://localhost:8080';
const APP = process.env.APP_URL || 'http://localhost:5184';
const OUT = new URL('./shots/', import.meta.url);
const sink = [];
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
  const loginId = `r4pf${Date.now().toString(36)}${(seq++).toString(36)}`;
  const password = 'Screen-test-1!';
  await api('POST', '/api/v1/users', { loginId, password, nickname: '재검증4' });
  const { accessToken } = await api('POST', '/api/v1/auth/login', { loginId, password });
  await api('POST', '/api/v1/membership/join', undefined, accessToken);
  await api('PUT', '/api/v1/users/me/preferences', { themeModeCd: theme }, accessToken);
  return accessToken;
}

function rec(variant, item, ok, detail) {
  results.push({ variant, item, ok, detail });
  console.log(`${ok ? 'OK' : 'NG'} [${variant}] ${item}${detail ? ' — ' + detail : ''}`);
}

const active = (page) => page.evaluate(() => {
  const a = document.activeElement;
  return { tag: a?.tagName, text: (a?.getAttribute('aria-label') || a?.textContent || '').trim().slice(0, 20) };
});
const menuState = (page) => page.evaluate(() => {
  const b = document.querySelector('.header-more-btn');
  return { expanded: b?.getAttribute('aria-expanded'), dropdown: !!document.querySelector('.header-more-dropdown') };
});
const docEsc = (page) => page.evaluate(() => window.__docEsc);

/* 대화상자 카드 밖, 바탕 위의 한 점을 고르고 그 점이 정말 바탕인지 확인한다 */
async function backdropPoint(page, backdropSel) {
  return page.evaluate((sel) => {
    const bd = document.querySelector(sel);
    const card = bd.querySelector('[role="dialog"]');
    const r = card.getBoundingClientRect();
    const W = innerWidth, H = innerHeight;
    const cands = [
      [r.left / 2, r.top + r.height / 2],
      [W / 2, (r.bottom + H) / 2],
      [W / 2, r.top / 2],
      [(r.right + W) / 2, r.top + r.height / 2],
    ];
    for (const [x, y] of cands) {
      if (x < 2 || y < 2 || x > W - 2 || y > H - 2) continue;
      if (document.elementFromPoint(x, y) === bd) return { x, y };
    }
    return null;
  }, backdropSel);
}

const browser = await chromium.launch({ args: ['--host-resolver-rules=MAP zemnnni.com 0.0.0.0, MAP *.zemnnni.com 0.0.0.0'] });
const variants = [
  { name: '1280-light', viewport: { width: 1280, height: 860 }, theme: 'LIGHT' },
  { name: '1280-dark', viewport: { width: 1280, height: 860 }, theme: 'DARK' },
  { name: '390-light', viewport: { width: 390, height: 844 }, theme: 'LIGHT', mobile: true },
  { name: '390-dark', viewport: { width: 390, height: 844 }, theme: 'DARK', mobile: true },
];

for (const v of variants) {
  const token = await newUser(v.theme);
  const ctx = await newGuardedContext(browser, {
    viewport: v.viewport, colorScheme: v.theme === 'DARK' ? 'dark' : 'light',
    ...(v.mobile ? { isMobile: true, hasTouch: true, deviceScaleFactor: 2 } : {}),
  }, sink);
  await ctx.addInitScript((mode) => {
    try { localStorage.setItem('mwThemeMode', mode); } catch { /* 없음 */ }
    window.__docEsc = 0;
    document.addEventListener('keydown', (e) => { if (e.key === 'Escape') window.__docEsc += 1; });
  }, v.theme);
  let withdrawalDelay = 400;
  await ctx.route('**/api/v1/users/me/withdrawal', async (route) => {
    if (route.request().method() === 'GET') return route.continue();
    fakeWithdrawal += 1;
    await new Promise((r) => setTimeout(r, withdrawalDelay));
    return route.fulfill({ status: 400, contentType: 'application/json', body: JSON.stringify({ status: 400, detail: '비밀번호가 일치하지 않습니다.' }) });
  });
  await ctx.route('**/api/v1/users/me/icon**', async (route) => {
    if (route.request().method() !== 'POST') return route.continue();
    fakeIcon += 1;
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
  const shot = (n) => page.screenshot({ path: fileURLToPath(new URL(`r4-pf-${v.name}-${n}.png`, OUT)) });
  const iconBtn = page.locator('.pf-more-item', { hasText: '앱 아이콘' });
  const dialog = page.getByRole('dialog', { name: /아이콘/ });
  const openMenu = async () => {
    if ((await menuState(page)).expanded !== 'true') { await more.click(); await page.waitForTimeout(300); }
  };
  const openIconByMouse = async () => {
    await openMenu();
    await iconBtn.click();
    await dialog.waitFor();
    await page.waitForTimeout(300);
  };
  const afterClose = async (label, shotName) => {
    const a0 = await active(page);
    await page.waitForTimeout(500);
    const m = await menuState(page);
    const a = await active(page);
    const dlg = await page.getByRole('dialog').count();
    rec(v.name, `${label}: 모달 닫힘`, dlg === 0, `dialogs=${dlg}`);
    rec(v.name, `${label}: 더보기 메뉴 열린 채`, m.expanded === 'true' && m.dropdown, JSON.stringify(m));
    rec(v.name, `${label}: 500ms 뒤 포커스 = 앱 아이콘`, a.tag === 'BUTTON' && a.text === '앱 아이콘', JSON.stringify({ 직후: a0, 뒤: a }));
    if (shotName) await shot(shotName);
  };

  /* (1) 마우스로 메뉴·앱 아이콘을 눌러 모달을 열고, ✕를 마우스로 */
  await openIconByMouse();
  const m0 = await menuState(page);
  rec(v.name, '(1) 마우스로 모달 열림, 뒤 메뉴 열린 채', m0.expanded === 'true' && m0.dropdown, JSON.stringify(m0));
  await shot('01-icon-modal-open');
  await dialog.getByRole('button', { name: '닫기' }).click();
  await afterClose('(1) ✕ 마우스 클릭', '02-after-x-mouse');

  /* (2) 바탕을 page.mouse로 */
  await openIconByMouse();
  const pt = await backdropPoint(page, '.myworld-icon-uploader-backdrop');
  rec(v.name, '(2) 카드 밖 바탕 점 찾음', !!pt, JSON.stringify(pt));
  if (pt) {
    await page.mouse.click(pt.x, pt.y);
    await afterClose('(2) 바탕 마우스 클릭', '03-after-backdrop-mouse');
  }

  /* (1') 모달 안 다른 곳(이미지 선택)을 먼저 누른 뒤 ✕ 마우스 */
  await openIconByMouse();
  const fc = page.waitForEvent('filechooser', { timeout: 3000 }).catch(() => null);
  await dialog.getByRole('button', { name: '이미지 선택' }).click();
  const chooser = await fc;
  rec(v.name, "(3) 카드 안 '이미지 선택' 마우스: 파일 선택 창 열림, 모달 유지", !!chooser && (await dialog.count()) === 1, `filechooser=${!!chooser}`);
  await page.waitForTimeout(300);
  const mIn = await menuState(page);
  rec(v.name, "(1') 모달 안 '이미지 선택' 클릭 뒤 뒤 메뉴 열린 채", mIn.expanded === 'true' && mIn.dropdown, JSON.stringify(mIn));
  await dialog.getByRole('button', { name: '닫기' }).click();
  await afterClose("(1') 그 뒤 ✕ 마우스 클릭");

  /* (5) Escape 회귀 */
  await openIconByMouse();
  const esc0 = await docEsc(page);
  await page.keyboard.press('Escape');
  await page.waitForTimeout(400);
  const esc1 = await docEsc(page);
  const m1 = await menuState(page);
  const a1 = await active(page);
  rec(v.name, '(5) Escape 1회: 모달만 닫힘, 메뉴 열린 채, 포커스 = 앱 아이콘',
    (await page.getByRole('dialog').count()) === 0 && m1.expanded === 'true' && a1.text === '앱 아이콘', JSON.stringify({ m1, a1 }));
  rec(v.name, '(5) Escape 1회: document로 전파 0', esc1 - esc0 === 0, `delta=${esc1 - esc0}`);
  await page.keyboard.press('Escape');
  await page.waitForTimeout(400);
  const m2 = await menuState(page);
  const a2 = await active(page);
  rec(v.name, '(5) Escape 2회: 메뉴 닫힘, 포커스 = 더보기', m2.expanded === 'false' && !m2.dropdown && a2.text === '더보기', JSON.stringify({ m2, a2 }));

  /* (4) 모달 없을 때 메뉴 바깥 누름 → 메뉴 닫힘 */
  await openMenu();
  const outPt = await page.evaluate(() => {
    const W = innerWidth, H = innerHeight;
    const dd = document.querySelector('.header-more-dropdown').getBoundingClientRect();
    const cands = [[20, H - 20], [W / 2, H - 20], [20, H / 2]];
    for (const [x, y] of cands) {
      const el = document.elementFromPoint(x, y);
      if (el && !document.querySelector('.header-more-wrap').contains(el) && !(x >= dd.left && x <= dd.right && y >= dd.top && y <= dd.bottom)) return { x, y, tag: el.tagName, cls: String(el.className).slice(0, 30) };
    }
    return null;
  });
  await page.mouse.click(outPt.x, outPt.y);
  await page.waitForTimeout(500);
  const m4 = await menuState(page);
  rec(v.name, '(4) 모달 없이 본문 누름: 더보기 메뉴 닫힘', m4.expanded === 'false' && !m4.dropdown, JSON.stringify({ outPt, m4 }));
  await shot('04-menu-closed-by-outside');
  const svc = page.getByRole('button', { name: '서비스 전환' });
  if (await svc.count()) {
    await svc.click();
    await page.waitForTimeout(300);
    const s0 = await svc.getAttribute('aria-expanded');
    await page.mouse.click(outPt.x, outPt.y);
    await page.waitForTimeout(300);
    const s1 = await svc.getAttribute('aria-expanded');
    rec(v.name, '(4) 서비스 전환 메뉴도 바깥 누름에 닫힘', s0 === 'true' && s1 === 'false', `열림=${s0} 뒤=${s1}`);
  }

  /* (5) 아이콘 모달 회귀: 포털·aria·inert·Tab·앰버 */
  await openIconByMouse();
  const props = await page.evaluate(() => {
    const d = document.querySelector('[role="dialog"]');
    const bd = d.parentElement;
    const lab = document.getElementById(d.getAttribute('aria-labelledby'));
    const cs = getComputedStyle(bd);
    return {
      portal: bd.parentElement === document.body, layer: bd.hasAttribute('data-modal-layer'), ariaModal: d.getAttribute('aria-modal'),
      label: lab?.tagName + ':' + lab?.textContent, position: cs.position, bg: cs.backgroundColor,
      cardBg: getComputedStyle(d).backgroundColor, inertSiblings: [...document.body.children].filter((c) => c !== bd && c.inert).length,
    };
  });
  rec(v.name, '(5) 포털·data-modal-layer·aria-modal·aria-labelledby', props.portal && props.layer && props.ariaModal === 'true' && /H2:앱 아이콘/.test(props.label) && props.position === 'fixed', JSON.stringify(props));
  rec(v.name, '(5) inert: 뒤 더보기 getByRole 0', (await page.getByRole('button', { name: '더보기' }).count()) === 0 && props.inertSiblings > 0, `inert=${props.inertSiblings}`);
  let out = 0;
  for (let i = 0; i < 8; i++) { await page.keyboard.press('Tab'); if (!(await page.evaluate(() => document.querySelector('[role="dialog"]').contains(document.activeElement)))) out++; }
  for (let i = 0; i < 8; i++) { await page.keyboard.press('Shift+Tab'); if (!(await page.evaluate(() => document.querySelector('[role="dialog"]').contains(document.activeElement)))) out++; }
  rec(v.name, '(5) Tab×8·Shift+Tab×8 밖으로 0', out === 0, `out=${out}`);
  const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64');
  await page.locator('[role="dialog"] input[type="file"]').setInputFiles({ name: 'a.png', mimeType: 'image/png', buffer: png });
  const icon0 = fakeIcon;
  await dialog.getByRole('button', { name: '적용하기' }).click();
  const err = page.locator('.icon-uploader-error');
  await err.waitFor();
  rec(v.name, "(3) 카드 안 '적용하기' 마우스: 업로드 요청 1건(route 가짜 500), 모달 유지", fakeIcon - icon0 === 1 && (await dialog.count()) === 1, `upload=${fakeIcon - icon0}`);
  const errInfo = await err.evaluate((el) => ({ color: getComputedStyle(el).color, role: el.getAttribute('role'), icon: el.querySelector('[aria-hidden="true"]')?.textContent }));
  const amber = v.theme === 'DARK' ? 'rgb(210, 153, 34)' : 'rgb(138, 92, 0)';
  rec(v.name, '(5) 앰버 오류·role=alert·! 아이콘', errInfo.color === amber && errInfo.role === 'alert' && errInfo.icon === '!', JSON.stringify(errInfo));
  await page.mouse.move(0, 0);
  const applyBg = await dialog.getByRole('button', { name: '적용하기' }).evaluate((el) => getComputedStyle(el).backgroundColor).catch(() => null);
  const newBtnBg = await page.evaluate(() => {
    const b = [...document.querySelectorAll('button')].find((x) => /새 포트폴리오/.test(x.textContent));
    return b ? getComputedStyle(b).backgroundColor : null;
  });
  rec(v.name, 'NOTE 색: 카드 바탕·적용하기·새 포트폴리오', true, `card=${props.cardBg} apply=${applyBg} newBtn=${newBtnBg}`);
  await shot('05-icon-error');
  await dialog.getByRole('button', { name: '닫기' }).click();
  await afterClose('(5) 오류 뒤 ✕ 마우스 클릭');

  /* (3) 탈퇴 창: 취소·바탕 마우스 */
  const wBtn = page.getByRole('button', { name: '회원 탈퇴' });
  const wd = page.getByRole('dialog', { name: '회원 탈퇴' });
  for (const how of ['취소', '바탕']) {
    await openMenu();
    await wBtn.click();
    await wd.waitFor();
    await page.waitForTimeout(500);
    const before = await menuState(page);
    if (how === '취소') await wd.getByRole('button', { name: '취소' }).click();
    else {
      const p = await backdropPoint(page, '.myworld-withdrawal-backdrop');
      rec(v.name, '(2) 탈퇴 바탕 점 찾음', !!p, JSON.stringify(p));
      if (p) await page.mouse.click(p.x, p.y);
    }
    await page.waitForTimeout(500);
    const after = await menuState(page);
    const a = await active(page);
    rec(v.name, `(2) 탈퇴 창 ${how} 마우스: 닫힘, 메뉴 상태 그대로, 포커스 = 더보기(연 자리)`,
      (await page.getByRole('dialog').count()) === 0 && after.expanded === before.expanded && a.text === '더보기',
      JSON.stringify({ 연뒤: before, 닫은뒤: after, a }));
    if (how === '바탕') await shot('06-after-withdrawal-backdrop');
  }

  /* (3) 탈퇴 창 카드 안 누름: 입력칸 클릭·입력·드래그 선택, 카드 안에서 시작해 바탕에서 끝나는 드래그 */
  withdrawalDelay = 2500;
  await openMenu();
  await wBtn.click();
  await wd.waitFor();
  await page.waitForTimeout(700);
  const conf = wd.locator('input[type="text"]');
  const pw = wd.locator('input[type="password"]');
  const hasPw = (await pw.count()) > 0;
  if (hasPw) {
    await pw.click();
    const f1 = await page.evaluate(() => document.activeElement?.type);
    await page.keyboard.type('wrong-pass-1');
    rec(v.name, '(3) 탈퇴 비밀번호칸 마우스 클릭→포커스, 키보드 입력', f1 === 'password' && (await pw.inputValue()) === 'wrong-pass-1', `focus=${f1}`);
  }
  await conf.click();
  const f2 = await page.evaluate(() => document.activeElement?.type);
  await page.keyboard.type('abcdefghij');
  const typed = await conf.inputValue();
  rec(v.name, '(3) 탈퇴 확인 문구칸 마우스 클릭→포커스, 키보드 입력', f2 === 'text' && typed === 'abcdefghij', `focus=${f2} value=${typed}`);
  const cb = await conf.boundingBox();
  await page.mouse.move(cb.x + cb.width - 6, cb.y + cb.height / 2);
  await page.mouse.down();
  await page.mouse.move(cb.x + 4, cb.y + cb.height / 2, { steps: 8 });
  await page.mouse.up();
  const sel = await conf.evaluate((el) => ({ s: el.selectionStart, e: el.selectionEnd }));
  rec(v.name, '(3) 탈퇴 확인 문구칸 드래그로 텍스트 선택', sel.e - sel.s >= 5, JSON.stringify(sel));
  await shot('08-withdrawal-drag-select');
  /* 카드 제목(빈 곳) 마우스 누름: 창 유지 */
  await wd.locator('h2').click();
  rec(v.name, '(3) 탈퇴 카드 제목 마우스 누름: 창 유지', (await wd.count()) === 1, '');
  /* 카드 안에서 눌러 바탕에서 뗀다: 닫히지 않아야 */
  const bp = await backdropPoint(page, '.myworld-withdrawal-backdrop');
  await page.mouse.move(cb.x + cb.width / 2, cb.y + cb.height / 2);
  await page.mouse.down();
  await page.mouse.move(bp.x, bp.y, { steps: 6 });
  await page.mouse.up();
  await page.waitForTimeout(300);
  rec(v.name, '(3) 카드 안에서 눌러 바탕에서 뗌: 창 유지', (await wd.count()) === 1, JSON.stringify(bp));
  /* 입력 정리 후 제출 → 처리 중 바탕 클릭, Escape */
  const confirmText = await conf.getAttribute('placeholder');
  await conf.fill(confirmText);
  const w0 = fakeWithdrawal;
  await wd.getByRole('button', { name: '탈퇴하기' }).click();
  await page.waitForTimeout(300);
  const busyText = await wd.locator('.myworld-withdrawal-submit').textContent();
  const inDlg = () => page.evaluate(() => !!document.querySelector('[role="dialog"]')?.contains(document.activeElement));
  const a0 = await active(page);
  await page.mouse.click(bp.x, bp.y);
  await page.waitForTimeout(300);
  const busyBd = { open: await wd.count(), inDialog: await inDlg(), a: await active(page), before: a0 };
  rec(v.name, '(2) 처리 중 바탕 마우스: 창 유지, 포커스 창 안', /처리 중/.test(busyText) && busyBd.open === 1 && busyBd.inDialog, JSON.stringify({ busyText, ...busyBd }));
  await shot('07-withdrawal-busy-backdrop');
  const e5a = await docEsc(page);
  await page.keyboard.press('Escape');
  await page.waitForTimeout(300);
  const stillOpen = await wd.count();
  const e5b = await docEsc(page);
  rec(v.name, '(4) 처리 중 Escape: 창 유지, document로 전파 0', stillOpen === 1 && e5b - e5a === 0, `open=${stillOpen} delta=${e5b - e5a}`);
  await wd.locator('.myworld-withdrawal-error').waitFor({ timeout: 6000 });
  rec(v.name, '(4) 가짜 탈퇴 응답 1건(실제 탈퇴 없음)', fakeWithdrawal - w0 === 1, `fake=${fakeWithdrawal - w0}`);
  /* 실패 뒤 바탕 마우스: 닫히고 포커스 = 더보기 */
  await page.mouse.click(bp.x, bp.y);
  await page.waitForTimeout(500);
  const af = await active(page);
  rec(v.name, '(2) 실패 뒤 바탕 마우스: 닫힘, 포커스 = 더보기', (await page.getByRole('dialog').count()) === 0 && af.text === '더보기', JSON.stringify(af));
  /* 실패 뒤 Escape 닫힘 */
  await openMenu();
  await wBtn.click();
  await wd.waitFor();
  await page.waitForTimeout(500);
  await page.keyboard.press('Escape');
  await page.waitForTimeout(400);
  rec(v.name, '(4) 탈퇴 창 Escape로 닫힘', (await page.getByRole('dialog').count()) === 0, '');
  await ctx.close();
}
await browser.close();

const summary = {
  ok: results.filter((r) => r.ok).length, ng: results.filter((r) => !r.ok).length,
  prodRequests: sink.length, pageErrors, fakeWithdrawal, fakeIcon, results,
};
writeFileSync(new URL('./r4-result.json', import.meta.url), JSON.stringify(summary, null, 2));
console.log(`\n결과 OK ${summary.ok} / NG ${summary.ng}, 운영 도메인 요청: ${sink.length}건, 페이지 오류 ${pageErrors.length}, 가짜 탈퇴 ${fakeWithdrawal}, 가짜 아이콘 ${fakeIcon}`);
