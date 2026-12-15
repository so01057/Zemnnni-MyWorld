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
  const loginId = `r2pf${Date.now().toString(36)}${(seq++).toString(36)}`;
  const password = 'Screen-test-1!';
  await api('POST', '/api/v1/users', { loginId, password, nickname: '재검증' });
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

const browser = await chromium.launch();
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
  const shot = (n) => page.screenshot({ path: fileURLToPath(new URL(`r2-pf-${v.name}-${n}.png`, OUT)) });

  /* (1) 메뉴에서 키보드로 앱 아이콘 → Escape */
  await more.click();
  await page.waitForTimeout(250);
  const iconBtn = page.locator('.pf-more-item', { hasText: '앱 아이콘' });
  await iconBtn.focus();
  await page.keyboard.press('Enter');
  const dialog = page.getByRole('dialog', { name: /아이콘/ });
  await dialog.waitFor();
  await page.waitForTimeout(400);
  const m0 = await menuState(page);
  rec(v.name, '(1) 모달 열림, 메뉴 열린 채', m0.expanded === 'true' && m0.dropdown, JSON.stringify(m0));
  await shot('01-icon-modal-open');
  const esc0 = await docEsc(page);
  await page.keyboard.press('Escape');
  await page.waitForTimeout(400);
  const dlg1 = await page.getByRole('dialog').count();
  const m1 = await menuState(page);
  const a1 = await active(page);
  const esc1 = await docEsc(page);
  rec(v.name, '(1) Escape 1회: 모달 닫힘', dlg1 === 0, `dialogs=${dlg1}`);
  rec(v.name, '(1) Escape 1회: 더보기 메뉴 열린 채', m1.expanded === 'true' && m1.dropdown, JSON.stringify(m1));
  rec(v.name, '(1) Escape 1회: 포커스 = 앱 아이콘', a1.tag === 'BUTTON' && a1.text === '앱 아이콘', JSON.stringify(a1));
  rec(v.name, '(1) Escape 1회: document로 전파 0', esc1 - esc0 === 0, `delta=${esc1 - esc0}`);
  await shot('02-after-escape1');

  /* (2) Escape 한 번 더 */
  await page.keyboard.press('Escape');
  await page.waitForTimeout(400);
  const m2 = await menuState(page);
  const a2 = await active(page);
  rec(v.name, '(2) Escape 2회: 더보기 메뉴 닫힘', m2.expanded === 'false' && !m2.dropdown, JSON.stringify(m2));
  rec(v.name, '(2) Escape 2회: 포커스 = 더보기 버튼', a2.text === '더보기', JSON.stringify(a2));
  await shot('03-after-escape2');

  var openMenu = async () => {
    if ((await menuState(page)).expanded !== 'true') { await more.click(); await page.waitForTimeout(300); }
  };
  var openIcon = async () => {
    await openMenu();
    await iconBtn.focus();
    await page.keyboard.press('Enter');
    await dialog.waitFor();
    await page.waitForTimeout(300);
  };

  /* (3a) ✕를 키보드로 */
  await openIcon();
  await dialog.getByRole('button', { name: '닫기' }).focus();
  await page.keyboard.press('Enter');
  await page.waitForTimeout(400);
  const m3 = await menuState(page);
  const a3 = await active(page);
  rec(v.name, '(3) ✕ 키보드 Enter: 모달 닫힘, 메뉴 열린 채, 포커스 = 앱 아이콘',
    (await page.getByRole('dialog').count()) === 0 && m3.expanded === 'true' && a3.text === '앱 아이콘', JSON.stringify({ m3, a3 }));

  /* (3b) ✕를 마우스로 */
  await openIcon();
  await dialog.getByRole('button', { name: '닫기' }).click();
  const a3m0 = await active(page);
  await page.waitForTimeout(400);
  const m3m = await menuState(page);
  const a3m = await active(page);
  rec(v.name, '(3) ✕ 마우스 클릭: 모달 닫힘, 메뉴 열린 채, 포커스 = 앱 아이콘',
    (await page.getByRole('dialog').count()) === 0 && m3m.expanded === 'true' && a3m.text === '앱 아이콘', JSON.stringify({ m3m, a3m0, a3m }));
  await shot('03b-after-x-mouse');

  /* (3c) 모달 안 이미지 선택 버튼만 눌러도 뒤 메뉴가 닫히는지 */
  await openIcon();
  const fc = page.waitForEvent('filechooser', { timeout: 3000 }).catch(() => null);
  await dialog.getByRole('button', { name: '이미지 선택' }).click();
  await fc;
  await page.waitForTimeout(400);
  const m3c = await menuState(page);
  rec(v.name, '(3) 모달 안 클릭(이미지 선택) 뒤 뒤 메뉴 상태(참고)', true, JSON.stringify(m3c));
  await page.keyboard.press('Escape');
  await page.waitForTimeout(400);
  const a3c = await active(page);
  rec(v.name, '(3) 그 뒤 Escape로 닫을 때 포커스(참고)', true, JSON.stringify({ menu: await menuState(page), a3c }));

  /* (5) 아이콘 모달 회귀 */
  await openMenu();
  await iconBtn.focus();
  await page.keyboard.press('Enter');
  await dialog.waitFor();
  await page.waitForTimeout(300);
  const props = await page.evaluate(() => {
    const d = document.querySelector('[role="dialog"]');
    const bd = d.parentElement;
    const lab = document.getElementById(d.getAttribute('aria-labelledby'));
    const cs = getComputedStyle(bd);
    return {
      portal: bd.parentElement === document.body, ariaModal: d.getAttribute('aria-modal'),
      label: lab?.tagName + ':' + lab?.textContent, position: cs.position, bg: cs.backgroundColor,
      cardBg: getComputedStyle(d).backgroundColor, inertSiblings: [...document.body.children].filter((c) => c !== bd && c.inert).length,
      inDialog: d.contains(document.activeElement),
    };
  });
  rec(v.name, '(5) 포털·aria-modal·aria-labelledby', props.portal && props.ariaModal === 'true' && /H2:앱 아이콘/.test(props.label), JSON.stringify(props));
  rec(v.name, '(5) inert: 뒤 더보기 getByRole 0', (await page.getByRole('button', { name: '더보기' }).count()) === 0 && props.inertSiblings > 0, `inert=${props.inertSiblings}`);
  let out = 0;
  for (let i = 0; i < 8; i++) { await page.keyboard.press('Tab'); if (!(await page.evaluate(() => document.querySelector('[role="dialog"]').contains(document.activeElement)))) out++; }
  for (let i = 0; i < 8; i++) { await page.keyboard.press('Shift+Tab'); if (!(await page.evaluate(() => document.querySelector('[role="dialog"]').contains(document.activeElement)))) out++; }
  rec(v.name, '(5) Tab×8·Shift+Tab×8 밖으로 0', out === 0, `out=${out}`);
  const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64');
  await page.locator('[role="dialog"] input[type="file"]').setInputFiles({ name: 'a.png', mimeType: 'image/png', buffer: png });
  await dialog.getByRole('button', { name: '적용하기' }).click();
  const err = page.locator('.icon-uploader-error');
  await err.waitFor();
  const errInfo = await err.evaluate((el) => ({ color: getComputedStyle(el).color, role: el.getAttribute('role'), icon: el.querySelector('[aria-hidden="true"]')?.textContent }));
  const amber = v.theme === 'DARK' ? 'rgb(210, 153, 34)' : 'rgb(138, 92, 0)';
  rec(v.name, '(5) 앰버 오류·role=alert·! 아이콘', errInfo.color === amber && errInfo.role === 'alert' && errInfo.icon === '!', JSON.stringify(errInfo));
  const applyBg = await dialog.getByRole('button', { name: '적용하기' }).evaluate((el) => getComputedStyle(el).backgroundColor).catch(() => null);
  rec(v.name, 'NOTE 색: 카드 바탕·적용하기', true, `card=${props.cardBg} apply=${applyBg}`);
  await shot('04-icon-error');
  await page.keyboard.press('Escape');
  await page.waitForTimeout(300);
  await page.keyboard.press('Escape');
  await page.waitForTimeout(400);

  /* (4) 탈퇴 창 */
  await openMenu();
  await page.waitForTimeout(250);
  const wBtn = page.getByRole('button', { name: '회원 탈퇴' });
  await wBtn.focus();
  await page.keyboard.press('Enter');
  const wd = page.getByRole('dialog', { name: '회원 탈퇴' });
  await wd.waitFor();
  await page.waitForTimeout(500);
  const m4 = await menuState(page);
  rec(v.name, '(4) 탈퇴 창 연 뒤 메뉴 상태(앱 동작: moreActions는 누르면 메뉴를 닫음)', true, JSON.stringify(m4));
  await shot('05-withdrawal-open');
  const e4a = await docEsc(page);
  await page.keyboard.press('Escape');
  await page.waitForTimeout(400);
  const a4 = await active(page);
  const m4b = await menuState(page);
  const e4b = await docEsc(page);
  rec(v.name, '(4) Escape 1회: 탈퇴 창 닫힘', (await page.getByRole('dialog').count()) === 0, '');
  rec(v.name, '(4) Escape 1회: document로 전파 0', e4b - e4a === 0, `delta=${e4b - e4a}`);
  rec(v.name, '(4) Escape 1회: 포커스 = 연 자리(더보기 버튼, 메뉴가 닫혀 있으므로)', a4.text === '더보기', JSON.stringify({ a4, m4b }));

  /* (4) 처리 중 Escape */
  withdrawalDelay = 2500;
  await openMenu();
  await page.waitForTimeout(250);
  await wBtn.click();
  await wd.waitFor();
  await page.waitForTimeout(500);
  const pw = wd.locator('input[type="password"]');
  if (await pw.count()) await pw.fill('wrong-pass-1');
  const confirmText = await wd.locator('input[type="text"]').getAttribute('placeholder');
  await wd.locator('input[type="text"]').fill(confirmText);
  await wd.getByRole('button', { name: '탈퇴하기' }).click();
  await page.waitForTimeout(300);
  const busyText = await wd.locator('.myworld-withdrawal-submit').textContent();
  await shot('06-withdrawal-busy');
  const e5a = await docEsc(page);
  await page.keyboard.press('Escape');
  await page.waitForTimeout(300);
  const stillOpen = await wd.count();
  const e5b = await docEsc(page);
  rec(v.name, '(4) 처리 중 Escape: 창 유지', stillOpen === 1 && /처리 중/.test(busyText), `busy="${busyText}" open=${stillOpen}`);
  rec(v.name, '(4) 처리 중 Escape: document로 전파 0', e5b - e5a === 0, `delta=${e5b - e5a}`);
  await wd.locator('.myworld-withdrawal-error').waitFor({ timeout: 5000 });
  const inv = await (pw.count().then((c) => (c ? pw : wd.locator('input[type="text"]')))).then((el) => el.getAttribute('aria-invalid'));
  rec(v.name, '(5) 실패 뒤 aria-invalid=true', inv === 'true', inv);
  await shot('07-withdrawal-error');
  if (await pw.count()) { await pw.press('End'); await pw.type('x'); }
  const inv2 = await pw.getAttribute('aria-invalid');
  const errStill = await wd.locator('.myworld-withdrawal-error').count();
  rec(v.name, '(5) 입력 고치면 aria-invalid 해제, 문구 유지', inv2 === null && errStill === 1, `aria-invalid=${inv2} err=${errStill}`);
  await page.keyboard.press('Escape');
  await page.waitForTimeout(400);
  rec(v.name, '(5) 실패 뒤 Escape로 닫힘', (await page.getByRole('dialog').count()) === 0, '');
  await ctx.close();
}
await browser.close();

const summary = {
  ok: results.filter((r) => r.ok).length, ng: results.filter((r) => !r.ok).length,
  prodRequests: sink.length, pageErrors, fakeWithdrawal, fakeIcon, results,
};
writeFileSync(new URL('./result.json', import.meta.url), JSON.stringify(summary, null, 2));
console.log(`\n결과 OK ${summary.ok} / NG ${summary.ng}, 운영 도메인 요청: ${sink.length}건, 페이지 오류 ${pageErrors.length}, 가짜 탈퇴 ${fakeWithdrawal}, 가짜 아이콘 ${fakeIcon}`);
