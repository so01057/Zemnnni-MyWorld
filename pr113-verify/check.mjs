/* PR #113 검증: 블로그 편집기 발행일 오류·안내 상자 위치. 로컬 게이트웨이(8080)와 컨테이너(5177)만 쓴다 */
import { execFileSync } from 'node:child_process';
import { mkdirSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { join } from 'node:path';
import { assertLocalUrl, newGuardedContext } from '../../scripts/e2e-prod-guard.mjs';

const require = createRequire(import.meta.url);
const { chromium } = require('playwright');
const gateway = 'http://localhost:8080';
const base = 'http://localhost:5177';
assertLocalUrl(gateway); assertLocalUrl(base);
const out = join(process.cwd(), '.dev', 'pr113', 'shots');
mkdirSync(out, { recursive: true });
const log = [];
const L = (...a) => { const s = a.map((x) => (typeof x === 'string' ? x : JSON.stringify(x))).join(' '); log.push(s); console.log(s); };

async function api(method, p, body, token) {
  const res = await fetch(gateway + p, { method, headers: { 'Content-Type': 'application/json', ...(token ? { Authorization: `Bearer ${token}` } : {}) }, body: body ? JSON.stringify(body) : undefined });
  const json = await res.json().catch(() => null);
  if (!res.ok) throw new Error(`${method} ${p} → ${res.status} ${JSON.stringify(json)}`);
  return json?.data ?? json;
}
function ulid() { const a = '0123456789abcdefghjkmnpqrstvwxyz'; let s = Date.now().toString(32).padStart(10, '0'); for (let i = 0; i < 16; i++) s += a[Math.floor(Math.random() * 32)]; return s.slice(0, 26); }

const loginId = `pr113${Date.now().toString(36)}`; const password = 'Screen-test-1!';
await api('POST', '/api/v1/users', { loginId, password, nickname: 'pr113' });
let { accessToken } = await api('POST', '/api/v1/auth/login', { loginId, password });
const userId = JSON.parse(Buffer.from(accessToken.split('.')[1], 'base64url').toString()).sub;
execFileSync('docker', ['exec', '-i', 'myworld-dev-pg', 'psql', '-U', 'postgres', '-d', 'myworld_auth', '-v', 'ON_ERROR_STOP=1', '-qAt', '-c',
  `INSERT INTO auth_user_roles (id, user_id, role_id, creator, create_dt) SELECT '${ulid()}', '${userId}', id, 'pr113-verify', now() FROM auth_roles WHERE role_name = 'ROLE_ADMIN' ON CONFLICT DO NOTHING`]);
({ accessToken } = await api('POST', '/api/v1/auth/login', { loginId, password }));
const token = accessToken;
const cats = await api('GET', '/api/v1/blog/admin/categories', null, token);
const categoryCode = (Array.isArray(cats) ? cats : cats.items ?? cats.content)[0].code;

let seq = 0;
async function newDraft() {
  const slug = `pr113-${Date.now().toString(36)}-${seq++}`;
  const p = await api('POST', '/api/v1/blog/admin/posts', { slug, title: `PR113 확인 ${slug}`, summary: '검증용 초안', body: '짧은 본문', categoryCode, seriesCode: '', seriesOrder: 0, prNumber: 0, tags: ['검증'] }, token);
  return p.postId;
}

const problem = (status, title, detail, code, errors) => ({ status, contentType: 'application/problem+json', body: JSON.stringify({ type: 'about:blank', title, status, detail, code, ...(errors ? { errors } : {}) }) });
const STATUS_URL = /\/api\/v1\/blog\/admin\/posts\/[^/]+\/status$/;

/* how: 'real-date' | 'real-status' | {mock} ; longBody: 본문 채우고 맨 아래로 스크롤 */
const SCENES = [
  { name: '1-date-real', how: 'real-date' },
  { name: '2-status-real', how: 'real-status' },
  { name: '3a-500-mock', how: problem(500, 'Internal Server Error', '일시적인 서버 오류입니다.', 'E500'), scrollFirst: true },
  { name: '3b-403-mock', how: problem(403, 'Forbidden', '권한이 없습니다.', 'AUTH403'), scrollFirst: true },
  { name: '3c-404-mock', how: problem(404, 'Not Found', '글이 없습니다.', 'BLOG001'), scrollFirst: true },
  { name: '4a-mixed-title-status-mock', how: problem(400, 'Bad Request', '입력을 확인해 주세요.', 'COMMON400', { title: '제목을 써 주세요.', status: '없는 상태입니다.' }) },
  { name: '4b-mixed-date-status-mock', how: problem(400, 'Bad Request', '입력을 확인해 주세요.', 'COMMON400', { publishDate: '날짜는 YYYY-MM-DD 로 써 주세요.', status: '없는 상태입니다.' }) },
  { name: '5a-long-date-real', how: 'real-date', longBody: true },
  { name: '5b-long-status-real', how: 'real-status', longBody: true },
];
const VARIANTS = [
  { name: 'desktop-light', viewport: { width: 1280, height: 860 }, dark: false },
  { name: 'desktop-dark', viewport: { width: 1280, height: 860 }, dark: true },
  { name: 'mobile-light', viewport: { width: 390, height: 844 }, dark: false, mobile: true },
  { name: 'mobile-dark', viewport: { width: 390, height: 844 }, dark: true, mobile: true },
];

/* 화면 상태를 잰다: 오류 문구, 속성, 포커스, 보이는지(다른 요소에 가리지 않는지) */
function inspect() {
  const vis = (el) => {
    if (!el) return null;
    const r = el.getBoundingClientRect();
    const inView = r.bottom > 0 && r.top < innerHeight;
    const fully = r.top >= 0 && r.bottom <= innerHeight;
    const pts = [[r.left + r.width / 2, Math.max(r.top + 4, 1)], [r.left + r.width / 2, r.top + r.height / 2], [r.left + r.width / 2, Math.min(r.bottom - 4, innerHeight - 1)]];
    const covered = pts.filter(([x, y]) => y > 0 && y < innerHeight && !el.contains(document.elementFromPoint(x, y))).map(([x, y]) => { const h = document.elementFromPoint(x, y); return `${Math.round(y)}:${h?.tagName.toLowerCase()}.${h?.className}`; });
    return { top: Math.round(r.top), bottom: Math.round(r.bottom), inView, fully, covered };
  };
  const notice = document.getElementById('editor-notice');
  const title = document.getElementById('title');
  const group = document.getElementById('publishDate');
  const a = document.activeElement;
  const fieldErrors = [...document.querySelectorAll('.field-error')].map((e) => `${e.id}: ${e.textContent.trim()}`);
  const firstErr = document.querySelector('[aria-invalid="true"]');
  return {
    scrollY: Math.round(scrollY), docH: document.documentElement.scrollHeight,
    active: a ? `${a.tagName.toLowerCase()}#${a.id || ''}${a.closest('[role=group]') ? ` (in group #${a.closest('[role=group]').id})` : ''}${a.getAttribute('aria-label') ? ` [${a.getAttribute('aria-label')}]` : ''}` : null,
    activeVis: vis(a),
    notice: notice ? { role: notice.getAttribute('role'), tabIndex: notice.getAttribute('tabindex'), text: notice.innerText.replace(/\s+/g, ' '), aboveTitle: title ? !!(notice.compareDocumentPosition(title) & Node.DOCUMENT_POSITION_FOLLOWING) && notice.getBoundingClientRect().bottom <= title.getBoundingClientRect().top : null, vis: vis(notice) } : null,
    group: group ? { role: group.getAttribute('role'), ariaInvalid: group.getAttribute('aria-invalid'), describedby: group.getAttribute('aria-describedby'), describedText: document.getElementById(group.getAttribute('aria-describedby') || '')?.textContent.trim(), labelledby: group.getAttribute('aria-labelledby'), label: document.getElementById(group.getAttribute('aria-labelledby') || '')?.textContent } : null,
    fieldErrors,
    firstErrVis: firstErr ? { id: firstErr.id, ...vis(firstErr) } : null,
  };
}

const prod = [];
const pageErrors = [];
const results = [];
const browser = await chromium.launch();
for (const scene of SCENES) {
  for (const v of VARIANTS) {
    const tag = `${scene.name}-${v.name}`;
    const postId = await newDraft();
    await api('PUT', '/api/v1/users/me/preferences', { themeModeCd: v.dark ? 'DARK' : 'LIGHT' }, token);
    const ctx = await newGuardedContext(browser, { viewport: v.viewport, colorScheme: v.dark ? 'dark' : 'light', isMobile: !!v.mobile, hasTouch: !!v.mobile, deviceScaleFactor: v.mobile ? 2 : 1, locale: 'ko-KR', timezoneId: 'Asia/Seoul' }, prod);
    await ctx.addInitScript((m) => { try { localStorage.setItem('mwThemeMode', m); } catch { /* 없음 */ } }, v.dark ? 'DARK' : 'LIGHT');
    const exchanges = [];
    await ctx.route(STATUS_URL, async (route) => {
      const req = route.request();
      if (req.method() !== 'PUT') return route.continue();
      if (scene.how === 'real-date' || scene.how === 'real-status') {
        const body = JSON.parse(req.postData() || '{}');
        const sent = scene.how === 'real-date' ? { status: body.status, publishDate: '2026-02-30' } : { status: 'BOGUS' };
        const res = await route.fetch({ postData: JSON.stringify(sent) });
        const text = await res.text();
        exchanges.push({ kind: 'real', sent, status: res.status(), body: text });
        return route.fulfill({ response: res, body: text });
      }
      exchanges.push({ kind: 'mock', status: scene.how.status, body: scene.how.body });
      return route.fulfill(scene.how);
    });
    const page = await ctx.newPage();
    page.on('pageerror', (e) => pageErrors.push(`[${tag}] ${e.message}`));
    await page.goto(`${base}/manage/posts/${postId}?accessToken=${encodeURIComponent(token)}`);
    await page.locator('#title').waitFor();
    await page.waitForTimeout(400);
    if (scene.longBody) {
      const long = Array.from({ length: 120 }, (_, i) => `${i + 1}번째 줄. 본문을 길게 채워 스크롤이 생기게 한다.`).join('\n\n');
      await page.locator('#body').fill(long);
    }
    if (scene.longBody || scene.scrollFirst) {
      await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
      await page.waitForTimeout(300);
    }
    const before = await page.evaluate(() => Math.round(scrollY));
    await page.getByRole('button', { name: '발행', exact: true }).click();
    await page.waitForFunction(() => document.querySelector('.field-error') || document.getElementById('editor-notice'), null, { timeout: 15000 });
    await page.waitForTimeout(600);
    const state = await page.evaluate(inspect);
    results.push({ tag, scrollBefore: before, exchanges, ...state });
    L(`\n=== ${tag} (scrollBefore ${before})`);
    for (const ex of exchanges) L('  exchange', ex.kind, ex.status, ex.sent ?? '', ex.body);
    L('  ', state);
    await page.screenshot({ path: join(out, `${tag}-a-focus.png`) });
    if (!v.mobile) await page.screenshot({ path: join(out, `${tag}-full.png`), fullPage: true });
    await ctx.close();
  }
}
await browser.close();
L(`\npage errors: ${pageErrors.length}`, pageErrors);
L(`운영 도메인 요청: ${prod.length}건`, prod);
writeFileSync(join(process.cwd(), '.dev', 'pr113', 'results.json'), JSON.stringify(results, null, 2));
writeFileSync(join(process.cwd(), '.dev', 'pr113', 'check.log'), log.join('\n'));
