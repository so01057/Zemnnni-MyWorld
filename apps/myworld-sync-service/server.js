require('dotenv').config();
const express    = require('express');
const { createServer } = require('http');
const { WebSocketServer } = require('ws');
const { chromium }   = require('playwright');
const https  = require('https');
const http   = require('http');
const crypto = require('crypto');

const PORT              = parseInt(process.env.PORT || '3001');
const PORTFOLIO_SERVICE = (process.env.PORTFOLIO_SERVICE_URL || 'http://myworld-portfolio-service:8082').replace(/\/$/, '');
const MAX_ITER   = 60;
const BW = 1280, BH = 800; /* 브라우저 뷰포트 고정 크기 */

const SITES = {
  SARAMIN:   { name: '사람인',   loginUrl: 'https://www.saramin.co.kr/zf_user/auth',         resumeUrl: 'https://www.saramin.co.kr/zf_user/mypage/resume' },
  JOBKOREA:  { name: '잡코리아', loginUrl: 'https://www.jobkorea.co.kr/Login',                resumeUrl: 'https://www.jobkorea.co.kr/User/Cv/List' },
  LINKEDIN:  { name: '링크드인', loginUrl: 'https://www.linkedin.com/login',                 resumeUrl: 'https://www.linkedin.com/in/me/' },
  WANTED:    { name: '원티드',   loginUrl: 'https://www.wanted.co.kr/login',                 resumeUrl: 'https://www.wanted.co.kr/profile' },
  JOBPLANET: { name: '잡플래닛', loginUrl: 'https://www.jobplanet.co.kr/users/sign_in',      resumeUrl: 'https://www.jobplanet.co.kr/users/me/resumes' },
  REMEMBER:  { name: '리멤버',   loginUrl: 'https://app.rememberapp.co.kr/login',            resumeUrl: 'https://app.rememberapp.co.kr/profile' },
};

/* ── 세션 저장소 ── */
const sessions = new Map();

/* ── 유틸 ── */
function send(ws, obj) {
  if (ws?.readyState === 1) ws.send(JSON.stringify(obj));
}

/* 내부 서비스 호출 — JWT 재검증 없이 X-User-Id 헤더만 사용 */
function apiGet(url, userId) {
  return new Promise((resolve, reject) => {
    const client = url.startsWith('https') ? https : http;
    client.get(url, { headers: { 'X-User-Id': userId } }, res => {
      let body = '';
      res.on('data', c => body += c);
      res.on('end', () => { try { resolve(JSON.parse(body)); } catch(e) { reject(e); } });
    }).on('error', reject);
  });
}

async function loadResumeData(userId) {
  const [portRes, profRes] = await Promise.all([
    apiGet(`${PORTFOLIO_SERVICE}/api/v1/portfolios`, userId),
    apiGet(`${PORTFOLIO_SERVICE}/api/v1/job-sync/profile`, userId),
  ]);
  return {
    summary: profRes.data?.summary || '',
    projects: (portRes.data || [])
      .filter(p => p.useYn === 'Y')
      .map(p => ({
        name:        p.portfolioName,
        subtitle:    p.subtitle || '',
        period:      `${p.startDt || ''} ~ ${p.endDt || '진행중'}`,
        techStack:   p.techStack || '',
        role:        p.projectRole || '',
        description: p.description || '',
      })),
  };
}

/* ── 세션 실행 ── */
async function runSession(session) {
  const site   = SITES[session.siteCode];

  send(session.ws, { type: 'log', message: 'Chrome 브라우저 시작 중...' });

  let browser;
  try {
    browser = await chromium.launch({
      headless: true,
      args: [
        '--disable-blink-features=AutomationControlled',
        '--no-sandbox',
        '--disable-dev-shm-usage',
        '--disable-setuid-sandbox',
      ],
    });
  } catch(e) {
    send(session.ws, { type: 'done', success: false, message: `브라우저 실행 실패: ${e.message}` });
    return;
  }
  session.browser = browser;

  const context = await browser.newContext({
    viewport: { width: BW, height: BH },
    locale: 'ko-KR',
    userAgent: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/121.0.0.0 Safari/537.36',
  });
  await context.addInitScript(() => {
    Object.defineProperty(navigator, 'webdriver', { get: () => undefined });
    Object.defineProperty(navigator, 'plugins',   { get: () => [1, 2, 3, 4, 5] });
    Object.defineProperty(navigator, 'languages', { get: () => ['ko-KR', 'ko', 'en-US', 'en'] });
    window.chrome = { runtime: {} };
  });

  const page = await context.newPage();
  session.page = page;

  send(session.ws, { type: 'log', message: `${site.name} 접속 중...` });
  try {
    await page.goto(site.resumeUrl, { waitUntil: 'domcontentloaded', timeout: 20000 });
  } catch {
    try { await page.goto(site.loginUrl, { waitUntil: 'domcontentloaded', timeout: 20000 }); } catch(_) {}
  }
  await page.waitForTimeout(2000);

  /* 스크린샷 루프 (로그인 단계) */
  const shotInterval = setInterval(async () => {
    if (session.phase !== 'login' || !session.active) return;
    try {
      const buf = await page.screenshot({ type: 'jpeg', quality: 60 });
      send(session.ws, { type: 'screenshot', data: buf.toString('base64'), w: BW, h: BH });
    } catch(_) {}
  }, 500);

  /* 로그인 여부 확인 */
  const cur = page.url();
  const needLogin = cur.includes('login') || cur.includes('sign_in') || cur.includes('signin');

  if (needLogin) {
    session.phase = 'login';
    send(session.ws, { type: 'phase', phase: 'login', message: '로그인이 필요합니다. 브라우저 화면에서 직접 로그인하세요.' });

    try {
      await page.waitForURL(u => !u.includes('login') && !u.includes('sign_in'), { timeout: 300000 });
      await page.waitForTimeout(2000);
    } catch {
      clearInterval(shotInterval);
      send(session.ws, { type: 'done', success: false, message: '로그인 대기 시간 초과 (5분)' });
      session.active = false;
      await browser.close();
      return;
    }
  }

  clearInterval(shotInterval);
  session.phase = 'ai';
  send(session.ws, { type: 'phase', phase: 'ai', message: '포트폴리오 데이터 로드 중...' });

  let resumeData;
  try {
    resumeData = await loadResumeData(session.userId);
    send(session.ws, { type: 'log', message: `프로젝트 ${resumeData.projects.length}개 로드 완료` });
  } catch(e) {
    send(session.ws, { type: 'done', success: false, message: `데이터 로드 실패: ${e.message}` });
    await browser.close();
    return;
  }

  send(session.ws, { type: 'done', success: true, message: '데이터 로드 완료' });

  session.active = false;
  try { await browser.close(); } catch(_) {}
}

/* ── Express 앱 ── */
const app = express();
app.use(express.json());

/* CORS는 게이트웨이(api.zemnnni.com)가 전담 — 내부 서비스이므로 자체 CORS 처리 불필요 */

app.get(['/health', '/sync/health'], (_req, res) => res.json({ ok: true }));

app.post('/sync/start', (req, res) => {
  const { siteCode } = req.body || {};
  const userId = req.headers['x-user-id'];

  if (!SITES[siteCode]) return res.status(400).json({ error: '알 수 없는 사이트 코드' });
  if (!userId)          return res.status(401).json({ error: '인증 정보 없음 (X-User-Id 헤더 누락)' });

  const sessionId = crypto.randomUUID();
  const session = {
    id: sessionId, siteCode, userId,
    active: true, phase: 'starting',
    ws: null, page: null, browser: null,
  };
  sessions.set(sessionId, session);
  setTimeout(() => sessions.delete(sessionId), 30 * 60 * 1000);

  runSession(session).catch(e => {
    send(session.ws, { type: 'done', success: false, message: e.message });
    session.active = false;
  });

  res.json({ sessionId });
});

/* ── HTTP + WebSocket 서버 ── */
const httpServer = createServer(app);
const wss = new WebSocketServer({ server: httpServer, path: '/sync/ws' });

wss.on('connection', (ws, req) => {
  const sid     = new URL(req.url, 'http://x').searchParams.get('s');
  const session = sessions.get(sid);
  if (!session) { ws.close(4004, 'session not found'); return; }

  session.ws = ws;

  ws.on('message', async raw => {
    if (session.phase !== 'login') return;
    const msg  = JSON.parse(raw.toString());
    const page = session.page;
    if (!page) return;
    try {
      if      (msg.type === 'click')  await page.mouse.click(msg.x, msg.y);
      else if (msg.type === 'type')   await page.keyboard.type(msg.text, { delay: 30 });
      else if (msg.type === 'key')    await page.keyboard.press(msg.key);
      else if (msg.type === 'scroll') await page.mouse.wheel(0, msg.deltaY ?? 300);
    } catch(_) {}
  });
});

httpServer.listen(PORT, () => console.log(`Sync service running on :${PORT}`));
