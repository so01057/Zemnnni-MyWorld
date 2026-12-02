#!/usr/bin/env node
/**
 * 이력서 자동 동기화 CLI
 * 사용법: node sync.js <사이트코드> [--dry-run]
 * 예시:  node sync.js JOBPLANET
 */
require('dotenv').config();

const { chromium } = require('playwright');
const fs   = require('fs');
const path = require('path');
const https = require('https');
const http  = require('http');

/* ── 설정 ── */
const SITE_CODE  = process.argv[2]?.toUpperCase();
const DRY_RUN    = process.argv.includes('--dry-run');
const GATEWAY    = (process.env.GATEWAY_URL || 'https://api.zemnnni.com').replace(/\/$/, '');
const SESSION_DIR = path.join(process.env.HOME || process.env.USERPROFILE, '.myworld', 'sessions');
const MAX_ITER   = 60;

const PORTFOLIO_URL = 'https://portfolio.zemnnni.com';

const SITES = {
  SARAMIN:   { name: '사람인',   loginUrl: 'https://www.saramin.co.kr/zf_user/auth',          resumeUrl: 'https://www.saramin.co.kr/zf_user/mypage/resume' },
  JOBKOREA:  { name: '잡코리아', loginUrl: 'https://www.jobkorea.co.kr/Login',                 resumeUrl: 'https://www.jobkorea.co.kr/User/Cv/List' },
  LINKEDIN:  { name: '링크드인', loginUrl: 'https://www.linkedin.com/login',                  resumeUrl: 'https://www.linkedin.com/in/me/' },
  WANTED:    { name: '원티드',   loginUrl: 'https://www.wanted.co.kr/login',                  resumeUrl: 'https://www.wanted.co.kr/profile' },
  JOBPLANET: { name: '잡플래닛', loginUrl: 'https://www.jobplanet.co.kr/users/sign_in',        resumeUrl: 'https://www.jobplanet.co.kr/users/me/resumes' },
  REMEMBER:  { name: '리멤버',   loginUrl: 'https://app.rememberapp.co.kr/login',             resumeUrl: 'https://app.rememberapp.co.kr/profile' },
};

/* ── 유틸 ── */
function log(msg) { console.log(`[${new Date().toLocaleTimeString()}] ${msg}`); }

function apiGet(urlStr, token) {
  return new Promise((resolve, reject) => {
    const client = urlStr.startsWith('https') ? https : http;
    const req = client.get(urlStr, { headers: { Authorization: `Bearer ${token}` } }, res => {
      let body = '';
      res.on('data', c => body += c);
      res.on('end', () => {
        try { resolve(JSON.parse(body)); }
        catch (e) { reject(new Error('JSON 파싱 실패: ' + body.slice(0, 200))); }
      });
    });
    req.on('error', reject);
  });
}

/* ── 포트폴리오 브라우저에서 accessToken 자동 수집 ── */
async function getAccessToken(context) {
  const page = await context.newPage();
  await page.goto(PORTFOLIO_URL, { waitUntil: 'domcontentloaded', timeout: 15000 });
  await page.waitForTimeout(1500);

  let token = await page.evaluate(() => localStorage.getItem('accessToken'));

  if (!token) {
    log('포트폴리오 로그인 필요. 브라우저에서 로그인 완료 후 자동으로 진행됩니다...');
    /* 로그인 완료되면 localStorage에 accessToken이 생기므로 그때까지 대기 (최대 3분) */
    const handle = await page.waitForFunction(
      () => localStorage.getItem('accessToken'),
      { timeout: 180000 }
    );
    token = await handle.jsonValue();
    log('로그인 완료, 토큰 수집됨');
  }

  await page.close();
  return token;
}

/* ── 이력서 데이터 로드 ── */
async function loadResumeData(token) {
  const [portRes, profRes] = await Promise.all([
    apiGet(`${GATEWAY}/api/v1/portfolios`, token),
    apiGet(`${GATEWAY}/api/v1/job-sync/profile`, token),
  ]);

  if (!portRes.success) throw new Error('포트폴리오 API 오류: ' + portRes.message);

  const projects = (portRes.data || [])
    .filter(p => p.useYn === 'Y')
    .map(p => ({
      name:        p.portfolioName,
      subtitle:    p.subtitle     || '',
      period:      `${p.startDt || ''} ~ ${p.endDt || '진행중'}`,
      techStack:   p.techStack    || '',
      role:        p.projectRole  || '',
      description: p.description  || '',
      links:       (p.links || []).map(l => l.linkUrl),
    }));

  return { summary: profRes.data?.summary || '', projects };
}

/* ── 메인 ── */
async function main() {
  if (!SITE_CODE || !SITES[SITE_CODE]) {
    console.error(`사용법: node sync.js <사이트코드> [--dry-run]`);
    console.error(`사이트코드: ${Object.keys(SITES).join(' | ')}`);
    process.exit(1);
  }
  const site             = SITES[SITE_CODE];
  const portfolioSession = path.join(SESSION_DIR, 'portfolio.json');
  const siteSession      = path.join(SESSION_DIR, `${SITE_CODE.toLowerCase()}.json`);
  fs.mkdirSync(SESSION_DIR, { recursive: true });

  log(`${site.name} 이력서 동기화 시작${DRY_RUN ? ' (dry-run)' : ''}`);

  /* 브라우저 실행 */
  log('Chrome 브라우저 실행 중...');
  let browser;
  try {
    browser = await chromium.launch({
      headless: false,
      channel: 'chrome',
      args: ['--disable-blink-features=AutomationControlled', '--no-sandbox'],
    });
  } catch {
    browser = await chromium.launch({
      headless: false,
      args: ['--disable-blink-features=AutomationControlled', '--no-sandbox'],
    });
  }

  /* 포트폴리오 세션 로드 (있으면 자동로그인) */
  const portfolioCtxOpts = {
    viewport: { width: 1280, height: 800 },
    locale: 'ko-KR',
    userAgent: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/121.0.0.0 Safari/537.36',
  };
  if (fs.existsSync(portfolioSession)) portfolioCtxOpts.storageState = portfolioSession;

  const context = await browser.newContext(portfolioCtxOpts);
  await context.addInitScript(() => {
    Object.defineProperty(navigator, 'webdriver', { get: () => undefined });
    Object.defineProperty(navigator, 'plugins',   { get: () => [1, 2, 3, 4, 5] });
    Object.defineProperty(navigator, 'languages', { get: () => ['ko-KR', 'ko', 'en-US', 'en'] });
    window.chrome = { runtime: {} };
  });

  /* 포트폴리오에서 accessToken 자동 수집 */
  const token = await getAccessToken(context);

  /* 포트폴리오 세션 저장 */
  await context.storageState({ path: portfolioSession });

  /* 이력서 데이터 로드 */
  log('포트폴리오 데이터 로드 중...');
  const resumeData = await loadResumeData(token);
  log(`프로젝트 ${resumeData.projects.length}개 로드 완료`);

  if (DRY_RUN) {
    log('[dry-run] 이력서 데이터:');
    console.log(JSON.stringify(resumeData, null, 2));
    await browser.close();
    return;
  }

  /* 구인구직 사이트용 컨텍스트 */
  const siteCtxOpts = { ...portfolioCtxOpts };
  if (fs.existsSync(siteSession)) {
    siteCtxOpts.storageState = siteSession;
    log(`저장된 ${site.name} 세션 로드`);
  } else {
    delete siteCtxOpts.storageState;
  }

  const siteContext = await browser.newContext(siteCtxOpts);
  await siteContext.addInitScript(() => {
    Object.defineProperty(navigator, 'webdriver', { get: () => undefined });
    Object.defineProperty(navigator, 'plugins',   { get: () => [1, 2, 3, 4, 5] });
    Object.defineProperty(navigator, 'languages', { get: () => ['ko-KR', 'ko', 'en-US', 'en'] });
    window.chrome = { runtime: {} };
  });

  const page = await siteContext.newPage();

  /* 로그인 체크 */
  log(`${site.name} 이력서 페이지로 이동...`);
  try {
    await page.goto(site.resumeUrl, { waitUntil: 'domcontentloaded', timeout: 20000 });
  } catch {
    await page.goto(site.loginUrl, { waitUntil: 'domcontentloaded', timeout: 20000 });
  }
  await page.waitForTimeout(2500);

  const landedUrl = page.url();
  const needLogin = landedUrl.includes('login') || landedUrl.includes('sign_in') || landedUrl.includes('signin');

  if (needLogin) {
    log(`${site.name} 로그인 필요. 브라우저에서 로그인 완료 후 자동으로 진행됩니다...`);
    await page.waitForURL(url => !url.includes('login') && !url.includes('sign_in'), { timeout: 180000 });
    await siteContext.storageState({ path: siteSession });
    log(`${site.name} 세션 저장됨`);
    await page.goto(site.resumeUrl, { waitUntil: 'domcontentloaded', timeout: 20000 });
    await page.waitForTimeout(2000);
  }

  /* 세션 업데이트 */
  await siteContext.storageState({ path: siteSession });
  log(`${site.name} 세션 업데이트됨`);

  await browser.close();
  log('완료. 브라우저 종료됨.');
}

main().catch(e => {
  console.error('치명적 오류:', e.message);
  process.exit(1);
});
