#!/usr/bin/env node
/*
 * 프론트엔드 앱을 로컬 스택에 붙여 띄우고, 로그인된 화면을 라이트, 다크, 휴대폰 폭으로 찍는다.
 * scripts/dev-stack.sh up 이 먼저 떠 있어야 한다.
 *
 *   node scripts/e2e-screens.mjs <앱> [경로]
 *   예) node scripts/e2e-screens.mjs plan
 *       node scripts/e2e-screens.mjs portfolio /
 *
 * <앱>은 apps/myworld-<앱>-ui-web 또는 apps/myworld-<앱>-web 이다.
 * 새 사용자를 만들어 API로 로그인하고, 그 서비스에 정회원으로 가입시킨 뒤
 * ?accessToken= 으로 앱을 연다. 스크린샷은 .dev/evidence/screens/ 에 남는다.
 * 페이지 오류(콘솔 error, 처리 안 된 예외)가 있으면 종료 코드 1.
 */
import { spawn } from 'node:child_process';
import { existsSync, mkdirSync, readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const require = createRequire(import.meta.url);
const gateway = 'http://localhost:8080';
const [app, path = '/'] = process.argv.slice(2);
if (!app) {
  console.error('사용법: node scripts/e2e-screens.mjs <앱> [경로]');
  process.exit(2);
}

const appDir = [`apps/myworld-${app}-ui-web`, `apps/myworld-${app}-web`].find((d) => existsSync(join(root, d)));
if (!appDir) {
  console.error(`앱을 찾을 수 없다: ${app}`);
  process.exit(2);
}
const pkg = JSON.parse(readFileSync(join(root, appDir, 'package.json'), 'utf8'));
const port = Number(pkg.scripts.dev.match(/--port\s+(\d+)/)?.[1] ?? 5173);
const membershipJoin = { portfolio: '/api/v1/membership/join', invest: '/api/v1/invest/membership/join', plan: '/api/v1/plan/membership/join' }[app];

async function api(method, p, body, token) {
  const res = await fetch(gateway + p, {
    method,
    headers: { 'Content-Type': 'application/json', ...(token ? { Authorization: `Bearer ${token}` } : {}) },
    body: body ? JSON.stringify(body) : undefined,
  });
  const json = await res.json().catch(() => null);
  if (!res.ok || json?.success === false) throw new Error(`${method} ${p} → ${res.status}`);
  return json?.data;
}

async function waitFor(url, seconds) {
  for (let i = 0; i < seconds; i++) {
    try {
      if ((await fetch(url)).ok) return;
    } catch { /* 아직 안 떴다 */ }
    await new Promise((r) => setTimeout(r, 1000));
  }
  throw new Error(`${url} 가 ${seconds}초 안에 응답하지 않았다`);
}

const loginId = `screen${Date.now().toString(36)}`;
const password = 'Screen-test-1!';
await api('POST', '/api/v1/users', { loginId, password, nickname: '화면확인' });
const { accessToken } = await api('POST', '/api/v1/auth/login', { loginId, password });
if (membershipJoin) await api('POST', membershipJoin, undefined, accessToken);

const vite = spawn(process.execPath, [join(root, 'node_modules', 'vite', 'bin', 'vite.js'), '--port', String(port), '--strictPort'], {
  cwd: join(root, appDir),
  stdio: ['ignore', 'pipe', 'pipe'],
});
let viteLog = '';
vite.stdout.on('data', (d) => { viteLog += d; });
vite.stderr.on('data', (d) => { viteLog += d; });

const outDir = join(root, '.dev', 'evidence', 'screens');
mkdirSync(outDir, { recursive: true });
const stamp = new Date().toISOString().replace(/[:.]/g, '-');
const errors = [];
const external = [];
const shots = [];

try {
  const base = `http://localhost:${port}`;
  await waitFor(base, 60);
  const { chromium } = require('playwright');
  const browser = await chromium.launch();
  const url = `${base}${path}${path.includes('?') ? '&' : '?'}accessToken=${encodeURIComponent(accessToken)}`;
  const variants = [
    { name: 'light', viewport: { width: 1280, height: 860 }, colorScheme: 'light' },
    { name: 'dark', viewport: { width: 1280, height: 860 }, colorScheme: 'dark' },
    { name: 'phone', viewport: { width: 390, height: 844 }, colorScheme: 'light', isMobile: true },
  ];
  for (const v of variants) {
    const context = await browser.newContext({ viewport: v.viewport, colorScheme: v.colorScheme, isMobile: v.isMobile ?? false });
    const page = await context.newPage();
    page.on('pageerror', (e) => errors.push(`[${v.name}] ${e.message}`));
    /* 리소스 실패는 콘솔 문구에 URL이 없으므로 requestfailed로 URL을 잡아 로컬과 외부를 나눈다 */
    page.on('console', (m) => {
      if (m.type() === 'error' && !m.text().startsWith('Failed to load resource')) errors.push(`[${v.name}] console: ${m.text()}`);
    });
    page.on('requestfailed', (r) => {
      const where = new URL(r.url()).hostname;
      const line = `[${v.name}] ${r.failure()?.errorText} ${r.url()}`;
      (where === 'localhost' || where === '127.0.0.1' ? errors : external).push(line);
    });
    page.on('response', (r) => {
      const u = new URL(r.url());
      if (r.status() >= 500 && (u.hostname === 'localhost' || u.hostname === '127.0.0.1')) errors.push(`[${v.name}] ${r.status()} ${r.url()}`);
    });
    /* load는 응답 없는 외부 리소스(폰트, CDN)에 묶여 CI에서 가끔 30초를 넘긴다. 첫 화면은 DOMContentLoaded까지만 필수로 기다리고, 한 번 다시 시도한다 */
    let loaded = false;
    for (let attempt = 1; attempt <= 2 && !loaded; attempt++) {
      try {
        await page.goto(url, { waitUntil: 'domcontentloaded', timeout: 45000 });
        loaded = true;
      } catch (e) {
        if (attempt === 2) errors.push(`[${v.name}] 페이지가 두 번 모두 45초 안에 열리지 않았다 (${e.name})`);
      }
    }
    await page.waitForLoadState('load', { timeout: 15000 }).catch(() => {});
    await page.waitForLoadState('networkidle', { timeout: 5000 }).catch(() => {});
    await page.waitForTimeout(800);
    const file = join(outDir, `${app}-${v.name}-${stamp}.png`);
    await page.screenshot({ path: file, fullPage: false });
    shots.push(file);
    await context.close();
  }
  await browser.close();
} finally {
  vite.kill();
}

for (const f of shots) console.log(`  📸 ${f}`);
if (external.length) {
  console.log(`  ⚠ 외부 리소스 ${new Set(external.map((l) => l.split(' ').pop())).size}개를 받지 못했다 (네트워크 제한 환경이면 정상):`);
  for (const u of [...new Set(external.map((l) => l.split(' ').pop()))].slice(0, 5)) console.log(`    ${u}`);
}
if (errors.length) {
  console.log(`✗ 페이지 오류 ${errors.length}건`);
  for (const e of [...new Set(errors)].slice(0, 10)) console.log(`  ${e}`);
  process.exitCode = 1;
} else {
  console.log(`✓ ${app} 화면 ${shots.length}장, 페이지 오류 없음`);
}
