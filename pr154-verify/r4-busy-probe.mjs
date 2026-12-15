import { chromium } from 'playwright';
import { writeFileSync } from 'node:fs';
import { newGuardedContext, assertLocalUrl } from '../../scripts/e2e-prod-guard.mjs';
const GW = 'http://localhost:8080', APP = 'http://localhost:5184';
const sink = [], out = [];
async function api(m, p, b, t) {
  const r = await fetch(assertLocalUrl(GW + p), { method: m, headers: { 'Content-Type': 'application/json', ...(t ? { Authorization: `Bearer ${t}` } : {}) }, body: b === undefined ? undefined : JSON.stringify(b) });
  const j = await r.json().catch(() => ({})); if (!r.ok) throw new Error(p + r.status); return j.data;
}
const browser = await chromium.launch({ args: ['--host-resolver-rules=MAP zemnnni.com 0.0.0.0, MAP *.zemnnni.com 0.0.0.0'] });
let fake = 0;
for (const [name, vp, theme] of [['1280-light', { width: 1280, height: 860 }, 'LIGHT'], ['390-dark', { width: 390, height: 844 }, 'DARK']]) {
  const loginId = `r4pb${Date.now().toString(36)}`; const password = 'Screen-test-1!';
  await api('POST', '/api/v1/users', { loginId, password, nickname: '재검증4' });
  const { accessToken } = await api('POST', '/api/v1/auth/login', { loginId, password });
  await api('POST', '/api/v1/membership/join', undefined, accessToken);
  await api('PUT', '/api/v1/users/me/preferences', { themeModeCd: theme }, accessToken);
  const ctx = await newGuardedContext(browser, { viewport: vp, colorScheme: theme.toLowerCase() }, sink);
  await ctx.route('**/api/v1/users/me/withdrawal', async (route) => {
    if (route.request().method() === 'GET') return route.continue();
    fake++; await new Promise((r) => setTimeout(r, 4000));
    return route.fulfill({ status: 400, contentType: 'application/json', body: JSON.stringify({ status: 400, detail: '비밀번호가 일치하지 않습니다.' }) });
  });
  const page = await ctx.newPage();
  await page.goto(`${APP}/?accessToken=${encodeURIComponent(accessToken)}`);
  await page.getByRole('button', { name: '더보기' }).click();
  await page.getByRole('button', { name: '회원 탈퇴' }).click();
  const wd = page.getByRole('dialog', { name: '회원 탈퇴' }); await wd.waitFor(); await page.waitForTimeout(600);
  const pw = wd.locator('input[type="password"]'); if (await pw.count()) await pw.fill('wrong-pass-1');
  const c = wd.locator('input[type="text"]'); await c.fill(await c.getAttribute('placeholder'));
  await wd.getByRole('button', { name: '탈퇴하기' }).click(); await page.waitForTimeout(300);
  const focusInfo = () => page.evaluate(() => ({ tag: document.activeElement?.tagName, inDialog: !!document.querySelector('[role="dialog"]')?.contains(document.activeElement), isDialog: document.activeElement?.getAttribute('role') === 'dialog' }));
  const disabledAll = await wd.evaluate((d) => [...d.querySelectorAll('button,input')].every((e) => e.disabled));
  const f0 = await focusInfo();
  /* 처리 중 Tab 한 번: 포커스가 창으로 들어가는지 */
  await page.keyboard.press('Tab'); await page.waitForTimeout(100);
  const fTab = await focusInfo();
  /* 대화상자 자체에 포커스를 두고 바탕 클릭 */
  await wd.evaluate((d) => d.focus());
  const f1 = await focusInfo();
  const bp = await page.evaluate(() => { const bd = document.querySelector('.myworld-withdrawal-backdrop'); const r = bd.querySelector('[role=dialog]').getBoundingClientRect(); const pts = [[r.left / 2, r.top + 20], [innerWidth / 2, (r.bottom + innerHeight) / 2], [innerWidth / 2, r.top / 2]]; for (const [x, y] of pts) if (x > 2 && y > 2 && document.elementFromPoint(x, y) === bd) return { x, y }; return null; });
  await page.mouse.click(bp.x, bp.y); await page.waitForTimeout(300);
  const f2 = await focusInfo();
  const open = await wd.count();
  out.push({ name, disabledAll, 제출직후: f0, Tab뒤: fTab, 대화상자포커스: f1, 바탕클릭뒤: f2, open });
  console.log(name, JSON.stringify(out.at(-1)));
  await wd.locator('.myworld-withdrawal-error').waitFor({ timeout: 8000 });
  await ctx.close();
}
await browser.close();
writeFileSync(new URL('./r4-busy-probe.json', import.meta.url), JSON.stringify({ prodRequests: sink.length, fake, out }, null, 2));
console.log('운영 도메인 요청:', sink.length, '가짜 탈퇴', fake);
