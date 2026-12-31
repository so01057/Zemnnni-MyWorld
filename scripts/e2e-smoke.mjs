#!/usr/bin/env node
/*
 * 게이트웨이를 거쳐 실제 사용자 흐름을 한 바퀴 돌리는 스모크 테스트.
 * scripts/dev-stack.sh up 으로 띄운 로컬 스택을 대상으로 한다. 운영 주소로는 돌리지 않는다.
 *
 *   node scripts/e2e-smoke.mjs [게이트웨이 URL]     기본 http://localhost:8080
 *
 * 매 실행마다 새 사용자를 만든다. 단계마다 결과를 출력하고, 요청과 응답 원문은
 * .dev/evidence/smoke-<시각>.json 에 남긴다. 로그인 값(토큰, 비밀번호)은 저장 직전에 가린다(evidence-scrub.mjs). 하나라도 실패하면 종료 코드 1.
 */
import { mkdirSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { scrubTokens } from './e2e-screens.mjs';
import { scrubEvidence } from './evidence-scrub.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const gateway = (process.argv[2] ?? 'http://localhost:8080').replace(/\/$/, '');
if (!/^http:\/\/(localhost|127\.0\.0\.1)(:\d+)?$/.test(gateway)) {
  console.error(`로컬 스택 전용이다. 운영 주소(${gateway})로는 돌리지 않는다.`);
  process.exit(2);
}

const stamp = new Date().toISOString().replace(/[:.]/g, '-');
const evidence = [];
let token = null;
let failures = 0;

async function call(method, path, body, { auth = true, apiKey } = {}) {
  const headers = { Accept: 'application/json' };
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  if (apiKey) headers['X-Api-Key'] = apiKey;
  else if (auth && token) headers.Authorization = `Bearer ${token}`;
  const res = await fetch(gateway + path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
  const text = await res.text();
  let json = null;
  try { json = JSON.parse(text); } catch { /* 본문이 JSON이 아니면 원문만 남긴다 */ }
  evidence.push({ method, path, request: body ?? null, status: res.status, response: json ?? text });
  return { status: res.status, json };
}

async function step(name, fn) {
  try {
    const detail = await fn();
    console.log(`  ✓ ${name}${detail ? `  ${detail}` : ''}`);
  } catch (e) {
    failures++;
    console.log(`  ✗ ${name}  ${scrubTokens(e.message)}`);
  }
}

function expect(cond, message) {
  if (!cond) throw new Error(message);
}
const ok = (r) => r.status === 200 && r.json?.success !== false;

const loginId = `smoke${Date.now().toString(36)}`;
const password = 'Smoke-test-1!';
let userId = null;

console.log(`▶ 스모크 테스트 (${gateway}, 사용자 ${loginId})`);

await step('헬스 체크: gateway, auth, portfolio, invest, plan, blog, yuunnmy, notify', async () => {
  for (const p of ['/health', '/auth/health', '/portfolio/health', '/invest/health', '/plan/health', '/blog/health', '/yuunnmy/health', '/notify/health']) {
    const r = await call('GET', p, undefined, { auth: false });
    expect(r.status === 200, `${p} → ${r.status}`);
  }
});

await step('회원 가입', async () => {
  const r = await call('POST', '/api/v1/users', { loginId, password, nickname: '스모크' }, { auth: false });
  expect(ok(r), `status ${r.status}`);
  userId = r.json.data.id;
  return `id=${userId}`;
});

await step('로그인 → 액세스 토큰', async () => {
  const r = await call('POST', '/api/v1/auth/login', { loginId, password }, { auth: false });
  expect(ok(r) && r.json.data.accessToken, `status ${r.status}`);
  token = r.json.data.accessToken;
  expect(r.json.data.user.id === userId, '토큰의 사용자가 가입한 사용자와 다름');
});

await step('토큰 없이 보호된 API 호출 → 401', async () => {
  const r = await call('GET', `/api/v1/users/${userId}`, undefined, { auth: false });
  expect(r.status === 401, `status ${r.status}`);
});

await step('내 정보 조회 (게이트웨이가 넣은 X-User-Id로 본인 확인)', async () => {
  const r = await call('GET', `/api/v1/users/${userId}`);
  expect(ok(r) && r.json.data.loginId === loginId, `status ${r.status}`);
});

await step('계정 설정 테마: 기본 SYSTEM → themeModeCd 변경 → darkModeYn 호환 → 없는 값 AUTH043', async () => {
  const path = '/api/v1/users/me/preferences';
  const theme = (r) => `${r.json?.data?.themeModeCd}/${r.json?.data?.darkModeYn}`;
  const initial = await call('GET', path);
  expect(ok(initial) && theme(initial) === 'SYSTEM/N', `가입 직후 → ${initial.status} ${theme(initial)}`);
  const dark = await call('PUT', path, { themeModeCd: 'DARK' });
  expect(ok(dark) && theme(dark) === 'DARK/Y', `DARK → ${dark.status} ${theme(dark)}`);
  const legacyOff = await call('PUT', path, { darkModeYn: 'N' });
  expect(ok(legacyOff) && theme(legacyOff) === 'LIGHT/N', `darkModeYn N → ${legacyOff.status} ${theme(legacyOff)}`);
  const both = await call('PUT', path, { themeModeCd: 'SYSTEM', darkModeYn: 'Y' });
  expect(ok(both) && theme(both) === 'SYSTEM/N', `둘 다 → ${both.status} ${theme(both)}`);
  const bad = await call('PUT', path, { themeModeCd: 'AUTO' });
  expect(bad.status === 400 && bad.json?.code === 'AUTH043', `AUTO → ${bad.status} ${bad.json?.code ?? ''}`);
  const after = await call('GET', path);
  expect(ok(after) && theme(after) === 'SYSTEM/N', `다시 조회 → ${theme(after)}`);
});

/* 키를 만들면 auth가 스트림에 보내고 notify가 읽어 알림으로 만든다. 확인한 알림은 지운다(뒤 단계가 빈 방 목록을 본다) */
async function removeKeyNotice(keyName, keyPrefix) {
  let notices = [];
  for (let i = 0; i < 20 && notices.length === 0; i++) {
    if (i > 0) await new Promise((resolve) => setTimeout(resolve, 500));
    notices = (await call('GET', '/api/v1/notify/rooms/system/notifications')).json?.data?.items ?? [];
  }
  expect(notices.length === 1 && notices[0].title === '새 API 키가 만들어졌어요' && notices[0].body.startsWith(`이름: ${keyName}\n`)
    && !JSON.stringify(notices).includes(keyPrefix), `만든 뒤 알림 ${notices.length}개`);
  expect(ok(await call('DELETE', `/api/v1/notify/notifications/${notices[0].id}`)), '알림 지우기 실패');
}

await step('개인 API 키: 로그인 없이 401 → 고를 수 있는 scope → 틀린 비밀번호 400 → 만들기(원문은 이때만) → 알림 하나 → 목록 → 모르는 scope 400 → 끊기 → 다시 끊으면 404', async () => {
  const path = '/api/v1/users/me/api-keys';
  const anonymous = await call('GET', path, undefined, { auth: false });
  expect(anonymous.status === 401, `로그인 없이 status ${anonymous.status}`);
  const scopes = await call('GET', `${path}/scopes`);
  expect(ok(scopes) && scopes.json.data.some((s) => s.scope === 'notify:send' && s.description), `scope 목록 status ${scopes.status}`);
  for (const wrong of [{}, { password: `${password}x` }]) {
    const refused = await call('POST', path, { name: '스모크 키', scopes: ['notify:send'], ...wrong });
    expect(refused.status === 400 && refused.json?.code === 'AUTH058', `틀린 비밀번호 → ${refused.status} ${refused.json?.code ?? ''}`);
  }
  const created = await call('POST', path, { name: '스모크 키', scopes: ['notify:send'], password });
  const { id, key, keyPrefix } = created.json?.data ?? {};
  /* 키 원문은 증거 파일에 남기지 않는다 */
  if (key) created.json.data.key = '<가림>';
  expect(created.status === 201 && /^mwk_[0-9A-Za-z]{43}$/.test(key ?? '') && key.startsWith(keyPrefix), `만들기 status ${created.status}`);
  await removeKeyNotice('스모크 키', keyPrefix);
  const list = await call('GET', path);
  expect(ok(list) && list.json.data.length === 1 && list.json.data[0].id === id && list.json.data[0].createDt
    && !JSON.stringify(list.json).includes(key), `목록 status ${list.status}`);
  const unknown = await call('POST', path, { name: '스모크 키', scopes: ['no:such'], password });
  expect(unknown.status === 400 && unknown.json?.code === 'AUTH055', `모르는 scope → ${unknown.status} ${unknown.json?.code ?? ''}`);
  expect(ok(await call('DELETE', `${path}/${id}`)), '끊기 실패');
  const again = await call('DELETE', `${path}/${id}`);
  expect(again.status === 404 && again.json?.code === 'AUTH054', `다시 끊기 → ${again.status} ${again.json?.code ?? ''}`);
  const after = await call('GET', path);
  expect(ok(after) && after.json.data.length === 0, '끊은 키가 목록에 남음');
});

await step('포털 서비스 목록은 공개, 일반 사용자의 등록은 403', async () => {
  const list = await call('GET', '/api/v1/portal/services', undefined, { auth: false });
  expect(ok(list) && Array.isArray(list.json.data), `목록 status ${list.status}`);
  const create = await call('POST', '/api/v1/portal/services', { serviceKey: 'smoke', name: 'smoke', url: 'http://localhost' });
  expect(create.status === 403, `등록 status ${create.status}`);
  return `서비스 ${list.json.data.length}개`;
});

await step('일반 사용자는 회원 목록·계정 집계에서 403', async () => {
  for (const p of ['/api/v1/users?page=0&size=20', '/api/v1/users/summary']) {
    const r = await call('GET', p);
    expect(r.status === 403, `${p} → ${r.status}`);
  }
});

await step('일반 사용자는 서비스 관리자 API에서 403 (정책 행이 없어도)', async () => {
  for (const p of ['/api/v1/invest/admin/grades', '/api/v1/plan/admin/grades', '/api/v1/portfolio/admin/grades',
                  '/api/v1/portfolio/admin/access-policies']) {
    const r = await call('GET', p);
    expect(r.status === 403 && r.json?.code === 'COMMON106', `${p} → ${r.status} ${r.json?.code ?? ''}`);
  }
  return 'invest, plan, portfolio';
});

await step('OAuth: 내 연동 현황은 비어 있고, 없는 pending token은 410', async () => {
  const conn = await call('GET', '/api/v1/auth/oauth/connections');
  expect(ok(conn) && Array.isArray(conn.json.data) && conn.json.data.length === 0, `연동 현황 status ${conn.status}`);
  const pending = await call('GET', '/api/v1/auth/oauth/pending/no-such-token');
  expect(pending.status === 410, `pending status ${pending.status}`);
});

/* 로그인 전 화면이 부르는 경로라 게이트웨이가 토큰 없이 auth로 넘겨야 한다. 지어낸 토큰이라 auth가 410 AUTH018로 답한다 */
await step('OAuth: 소셜 로그인 확인 경로 셋은 로그인 없이 auth까지 간다 (없는 토큰은 410 AUTH018)', async () => {
  const missing = `none${Date.now().toString(36)}`;
  for (const [method, path, body] of [
    ['GET', `/api/v1/auth/oauth/pending/${missing}`],
    ['POST', `/api/v1/auth/oauth/confirm/${missing}`],
    ['POST', '/api/v1/auth/oauth/register', { token: missing, nickname: '스모크' }],
  ]) {
    const r = await call(method, path, body, { auth: false });
    expect(r.status === 410 && r.json?.code === 'AUTH018', `${method} ${path} → ${r.status} ${r.json?.code ?? ''}`);
  }
});

await step('portfolio: 정회원 가입 전에는 403', async () => {
  const r = await call('GET', '/api/v1/portfolios');
  expect(r.status === 403, `status ${r.status}`);
});

let portfolioId = null;
await step('portfolio: 정회원 가입 → 생성 → 목록 → 삭제', async () => {
  expect(ok(await call('POST', '/api/v1/membership/join')), '가입 실패');
  const created = await call('POST', '/api/v1/portfolios', {
    portfolioName: '스모크 포트폴리오',
    techStack: 'Java, React',
    links: [{ linkType: 'GITHUB', linkLabel: 'GitHub', linkUrl: 'https://github.com/example', sortOrder: 0 }],
  });
  expect(ok(created), `생성 status ${created.status}`);
  portfolioId = created.json.data.id;
  expect(created.json.data.links.length === 1, '링크가 저장되지 않음');
  const list = await call('GET', '/api/v1/portfolios');
  expect(ok(list) && list.json.data.some((p) => p.id === portfolioId), '목록에 없음');
  expect(ok(await call('DELETE', `/api/v1/portfolios/${portfolioId}`)), '삭제 실패');
  return `id=${portfolioId}`;
});

await step('portfolio: 기술 스택 검색 (상한 있는 목록)', async () => {
  const stacks = await call('GET', '/api/v1/tech-stacks?keyword=a');
  expect(ok(stacks) && stacks.json.data.length <= 50, `기술 스택 검색 status ${stacks.status}`);
  return `검색 ${stacks.json.data.length}건`;
});

await step('invest: 정회원 가입 → 대시보드 (API 키 없음)', async () => {
  expect(ok(await call('POST', '/api/v1/invest/membership/join')), '가입 실패');
  const r = await call('GET', '/api/v1/invest/dashboard');
  expect(ok(r), `status ${r.status}`);
  return `hasKeys=${r.json.data?.hasKeys}`;
});

/* 키의 계좌 목록(T-74b, 화면은 T-74c의 키 관리 창). 토스 키를 등록하면 invest가 실제 토스를 부르므로
   스모크는 키를 만들지 않는다. 게이트웨이가 토큰을 요구하는 것과, 없는 키에 invest가 답하는 것까지만 본다 */
await step('invest: 키의 계좌 목록(/broker-keys/{id}/accounts)은 로그인 없이 401, 없는 키는 404 INV001', async () => {
  const path = '/api/v1/invest/broker-keys/01smokenokey00000000000000/accounts';
  const anonymous = await call('GET', path, undefined, { auth: false });
  expect(anonymous.status === 401, `로그인 없음 status ${anonymous.status}`);
  const missing = await call('GET', path);
  expect(missing.status === 404 && missing.json?.code === 'INV001', `없는 키 → ${missing.status} ${missing.json?.code ?? ''}`);
  const keys = await call('GET', '/api/v1/invest/broker-keys');
  expect(ok(keys) && Array.isArray(keys.json.data) && keys.json.data.length === 0, `키 목록 status ${keys.status}`);
  return `${anonymous.status} / ${missing.status} ${missing.json.code}`;
});

await step('invest: 거래내역 더 불러오기는 키가 없으면 빈 목록, 틀린 조건은 INV022', async () => {
  const r = await call('GET', '/api/v1/invest/transactions?types=DIVIDEND&from=2026-01-01');
  expect(ok(r), `status ${r.status}`);
  const d = r.json.data;
  expect(Array.isArray(d?.transactions) && d.transactions.length === 0 && d.hasNext === false && d.nextCursor === null,
    `키가 없는데 ${JSON.stringify(d)}`);
  const bad = await call('GET', '/api/v1/invest/transactions?types=OTHER');
  expect(bad.status === 400 && bad.json?.code === 'INV022', `틀린 유형 status ${bad.status} code ${bad.json?.code}`);
  return '빈 목록, hasNext=false';
});

await step('invest: 받은 배당은 키가 없으면 0원 요약과 빈 목록, 로그인 없이 401, 틀린 연도는 INV026', async () => {
  const path = '/api/v1/invest/dividends';
  for (const p of [path, `${path}/summary`]) {
    const anonymous = await call('GET', p, undefined, { auth: false });
    expect(anonymous.status === 401, `로그인 없음 ${p} status ${anonymous.status}`);
  }
  const summary = await call('GET', `${path}/summary?year=2026`);
  expect(ok(summary), `요약 status ${summary.status}`);
  const s = summary.json.data;
  expect(s?.year === 2026 && s.months?.length === 12 && s.stocks?.length === 0 && s.total?.netKrw === 0 && s.fxBasis === 'CURRENT',
    `키가 없는데 ${JSON.stringify(s)}`);
  const list = await call('GET', path);
  expect(ok(list) && list.json.data?.dividends?.length === 0 && list.json.data.hasNext === false, `목록 status ${list.status}`);
  const bad = await call('GET', `${path}/summary?year=abc`);
  expect(bad.status === 400 && bad.json?.code === 'INV026', `틀린 연도 status ${bad.status} code ${bad.json?.code}`);
  return '0원, 빈 목록';
});

/* 토스 키를 등록하면 invest가 실제 토스를 부르므로, 키가 없을 때의 모양까지만 본다(T-76d) */
await step('invest: 시장 지표는 키가 없으면 빈 목록, 로그인 없이 401, 대시보드에 장 상태가 있음', async () => {
  const path = '/api/v1/invest/market/indicators';
  const anonymous = await call('GET', path, undefined, { auth: false });
  expect(anonymous.status === 401, `로그인 없음 status ${anonymous.status}`);
  const list = await call('GET', path);
  expect(ok(list) && Array.isArray(list.json.data) && list.json.data.length === 0, `키가 없는데 ${JSON.stringify(list.json)}`);
  const dash = await call('GET', '/api/v1/invest/dashboard');
  const state = dash.json?.data?.marketState;
  expect(ok(dash) && ['KR', 'US'].every((m) => ['OPEN', 'CLOSED'].includes(state?.[m]?.state)), `장 상태 ${JSON.stringify(state)}`);
  return `빈 목록, KR ${state.KR.state}, US ${state.US.state}`;
});

/* 종목 마스터는 invest가 뜰 때 거래소 목록에서 채운다. 목록을 받지 못한 환경이면 줄을 만들 수 없어 없는 줄의 404까지만 보고 그렇게 적는다 */
await step('invest: 직접 입력 종목은 보낸 칸만 고침(PATCH), 다른 종목을 보고 있었으면 409 INV028', async () => {
  const path = '/api/v1/invest/manual-holdings';
  const anonymous = await call('PATCH', `${path}/01smokenorow00000000000000`, { memo: 'x' }, { auth: false });
  expect(anonymous.status === 401, `로그인 없음 status ${anonymous.status}`);
  const missing = await call('PATCH', `${path}/01smokenorow00000000000000`, { expectedStockCode: '000001', memo: 'x' });
  expect(missing.status === 404 && missing.json?.code === 'INV011', `없는 줄 → ${missing.status} ${missing.json?.code ?? ''}`);
  let stockCode;
  for (let i = 0; i < 20 && !stockCode; i++) {
    if (i > 0) await new Promise((r) => setTimeout(r, 1000));
    stockCode = (await call('GET', '/api/v1/invest/stocks/search?q=a')).json?.data?.[0]?.stockCode;
  }
  if (!stockCode) return '종목 목록이 비어 401과 404만 봄(줄을 고치는 것은 보지 못함)';
  const created = await call('POST', path, { accountLabel: '스모크', stockCode, quantity: '1.5', avgPrice: '100.25', memo: '처음', dividendPerShare: '2' });
  expect(ok(created), `추가 status ${created.status}`);
  const { id } = created.json.data;
  try {
    const patched = await call('PATCH', `${path}/${id}`, { expectedStockCode: stockCode, memo: '고침' });
    expect(ok(patched), `메모만 고치기 status ${patched.status}`);
    const listed = (await call('GET', path)).json?.data?.find((x) => x.id === id);
    const want = JSON.stringify({ ...created.json.data, memo: '고침' });
    expect(JSON.stringify(patched.json.data) === want && JSON.stringify(listed) === want, '메모 말고 다른 칸이 바뀜');
    const moved = await call('PATCH', `${path}/${id}`, { expectedStockCode: `${stockCode}X`, avgPrice: 1 });
    expect(moved.status === 409 && moved.json?.code === 'INV028', `다른 종목 → ${moved.status} ${moved.json?.code ?? ''}`);
  } finally {
    expect(ok(await call('DELETE', `${path}/${id}`)), '직접 입력 종목 삭제 실패');
  }
  return '메모만 바뀜';
});

await step('invest: 알림 시각은 HH:mm으로 맞추고 범위 밖은 INV010', async () => {
  const body = (notifyTime) => ({ label: '스모크', notifyTime, active: false, emailEnabled: false, kakaoEnabled: false });
  const created = await call('POST', '/api/v1/invest/notification/settings', body('9:00'));
  expect(ok(created) && created.json.data.notifyTime === '09:00', `9:00 저장 → ${created.status} ${created.json?.data?.notifyTime}`);
  const bad = await call('POST', '/api/v1/invest/notification/settings', body('25:00'));
  expect(bad.status === 400 && bad.json?.code === 'INV010', `25:00 → ${bad.status} ${bad.json?.code ?? ''}`);
  expect(ok(await call('DELETE', `/api/v1/invest/notification/settings/${created.json.data.id}`)), '알림 설정 삭제 실패');
  return '9:00 → 09:00';
});

await step('plan: 정회원 가입 → 캘린더 → 일정 생성 → 기간 조회·상한 → 댓글', async () => {
  expect(ok(await call('POST', '/api/v1/plan/membership/join')), '가입 실패');
  let calendars = await call('GET', '/api/v1/plan/calendars');
  expect(ok(calendars), `캘린더 조회 status ${calendars.status}`);
  let calendarId = calendars.json.data?.[0]?.id;
  if (!calendarId) {
    const c = await call('POST', '/api/v1/plan/calendars', { calendarName: '스모크', color: '#4f46e5' });
    expect(ok(c), `캘린더 생성 status ${c.status}`);
    calendarId = c.json.data.id;
  }
  const start = new Date(Date.now() + 86400000);
  start.setUTCHours(1, 0, 0, 0);
  const iso = (d) => d.toISOString().slice(0, 19);
  const end = new Date(start.getTime() + 3600000);
  const e = await call('POST', '/api/v1/plan/events', {
    calendarId, title: '스모크 일정', startDt: iso(start), endDt: iso(end), allDayYn: 'N',
  });
  expect(ok(e), `일정 생성 status ${e.status}`);
  const from = iso(new Date(start.getTime() - 86400000));
  const to = iso(new Date(end.getTime() + 86400000));
  const list = await call('GET', `/api/v1/plan/events?calendarId=${calendarId}&from=${from}&to=${to}`);
  expect(ok(list) && list.json.data.some((x) => x.id === e.json.data.id), '기간 조회에 일정이 없음');
  const tooLong = await call('GET', `/api/v1/plan/events?from=${from}&to=${iso(new Date(start.getTime() + 401 * 86400000))}`);
  expect(tooLong.status === 400 && tooLong.json?.code === 'PLAN044', `401일 조회 → ${tooLong.status} ${tooLong.json?.code ?? ''}`);
  const comments = await call('GET', `/api/v1/plan/events/${e.json.data.id}/comments`);
  expect(ok(comments), `댓글 조회 status ${comments.status}`);
  const access = await call('GET', '/api/v1/plan/extractions/access');
  expect(ok(access) && typeof access.json.data?.enabled === 'boolean', `일정 후보 뽑기 가능 여부 status ${access.status}`);
  return '400일 초과 조회는 PLAN044';
});

await step('plan: 설정은 보낸 칸만 저장 (PATCH) → 다시 조회 → 원래 값으로 되돌림', async () => {
  const path = '/api/v1/plan/settings';
  const before = await call('GET', path);
  expect(ok(before), `설정 조회 status ${before.status}`);
  const original = before.json.data.showPeriodYn;
  const changed = original === 'N' ? 'Y' : 'N';
  const same = (r, want) => ok(r) && Object.keys(want).every((k) => r.json.data[k] === want[k]);
  try {
    const patched = await call('PATCH', path, { showPeriodYn: changed });
    expect(same(patched, { ...before.json.data, showPeriodYn: changed }), `한 칸 저장 → ${patched.status} ${JSON.stringify(patched.json?.data)}`);
    const after = await call('GET', path);
    expect(same(after, { ...before.json.data, showPeriodYn: changed }), `다시 조회 → ${after.status} ${JSON.stringify(after.json?.data)}`);
  } finally {
    await call('PATCH', path, { showPeriodYn: original });
  }
  expect(same(await call('GET', path), before.json.data), '원래 값으로 돌아오지 않음');
  return `showPeriodYn ${original} → ${changed} → ${original}`;
});

await step('plan: 캘린더에서 나간 멤버는 일정 담당자에서도 빠짐 (알림이 더 가지 않음)', async () => {
  const ownerToken = token;
  const c = await call('POST', '/api/v1/plan/calendars', { calendarName: '스모크 공유', color: '#0ea5e9' });
  expect(ok(c), `캘린더 생성 status ${c.status}`);
  const calendarId = c.json.data.id;
  const otherId = `${loginId}b`;
  const signup = await call('POST', '/api/v1/users', { loginId: otherId, password, nickname: '스모크2' }, { auth: false });
  expect(ok(signup), `두 번째 사용자 가입 status ${signup.status}`);
  const memberId = signup.json.data.id;
  const login = await call('POST', '/api/v1/auth/login', { loginId: otherId, password }, { auth: false });
  expect(ok(login), `두 번째 사용자 로그인 status ${login.status}`);
  const memberToken = login.json.data.accessToken;
  try {
    token = memberToken;
    expect(ok(await call('POST', '/api/v1/plan/membership/join')), '두 번째 사용자 정회원 가입 실패');
    expect(ok(await call('POST', '/api/v1/plan/calendars/join', { inviteCode: c.json.data.inviteCode })), '초대 코드 참여 실패');
    token = ownerToken;
    const start = new Date(Date.now() + 2 * 86400000);
    start.setUTCHours(2, 0, 0, 0);
    const iso = (d) => d.toISOString().slice(0, 19);
    const e = await call('POST', '/api/v1/plan/events', {
      calendarId, title: '담당자 일정', startDt: iso(start), endDt: iso(new Date(start.getTime() + 3600000)), allDayYn: 'N',
      assigneeUserIds: [memberId],
    });
    expect(ok(e) && e.json.data.assignees?.some((a) => a.userId === memberId), `담당자 지정 일정 생성 status ${e.status}`);
    token = memberToken;
    expect(ok(await call('DELETE', `/api/v1/plan/calendars/${calendarId}/members/${memberId}`)), '캘린더 나가기 실패');
    token = ownerToken;
    const after = await call('GET', `/api/v1/plan/events/${e.json.data.id}`);
    expect(ok(after), `일정 조회 status ${after.status}`);
    expect(!after.json.data.assignees?.some((a) => a.userId === memberId), '나간 멤버가 아직 담당자로 남아 있음');
    return `담당자 ${after.json.data.assignees?.length ?? 0}명 남음`;
  } finally {
    token = ownerToken;
  }
});

await step('plan 날짜별 사진: 등록(첫 장 대표) → 목록 → 썸네일 → 월 대표 조회 → 대표 변경 → 삭제(다음 장이 대표) → 이력 → 앨범 쪽 넘김 → 여러 장 지우기 → 기프티콘 등록·사용 완료·되돌리기·삭제', async () => {
  const c = await call('POST', '/api/v1/plan/calendars', { calendarName: '스모크 사진', color: '#f59e0b' });
  expect(ok(c), `캘린더 생성 status ${c.status}`);
  const base = `/api/v1/plan/calendars/${c.json.data.id}`;
  const day = `${base}/days/2026-12-14`;
  /* 1x1 PNG. 게이트웨이를 거쳐 multipart 로 올린다 */
  const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64');
  const upload = async () => {
    const form = new FormData();
    form.append('file', new Blob([png], { type: 'image/png' }), 'smoke.png');
    const res = await fetch(gateway + day + '/photos', { method: 'POST', headers: { Authorization: `Bearer ${token}` }, body: form });
    const json = await res.json().catch(() => null);
    evidence.push({ method: 'POST', path: day + '/photos', request: 'multipart file (1x1 PNG)', status: res.status, response: json });
    return { status: res.status, json };
  };
  const first = await upload();
  const second = await upload();
  expect(ok(first) && ok(second), `사진 등록 status ${first.status}/${second.status}`);
  const a = first.json.data, b = second.json.data;
  expect(a.coverYn === 'Y' && b.coverYn === 'N', `첫 장만 대표여야 함: ${a.coverYn}/${b.coverYn}`);
  const photos = await call('GET', `${day}/photos`);
  expect(ok(photos) && photos.json.data.length === 2, '날짜 사진 목록이 2장이 아님');
  const thumb = await fetch(gateway + a.thumbnailUrl, { headers: { Authorization: `Bearer ${token}` } });
  evidence.push({ method: 'GET', path: a.thumbnailUrl, status: thumb.status, response: `${thumb.headers.get('content-type')} ${thumb.headers.get('cache-control')}` });
  expect(thumb.status === 200 && thumb.headers.get('content-type') === 'image/jpeg', `썸네일 status ${thumb.status}`);
  const covers = await call('GET', `${base}/photo-covers?from=2026-12-01&to=2026-12-31`);
  expect(ok(covers) && covers.json.data.length === 1 && covers.json.data[0].photoCount === 2 && covers.json.data[0].coverPhotoId === a.id, '월 대표 조회가 맞지 않음');
  const moved = await call('PUT', `${day}/cover`, { photoId: b.id });
  expect(ok(moved) && moved.json.data.find((p) => p.id === b.id)?.coverYn === 'Y', '대표 변경 실패');
  expect(ok(await call('DELETE', `${base}/photos/${b.id}`)), '사진 삭제 실패');
  const left = await call('GET', `${day}/photos`);
  expect(ok(left) && left.json.data.length === 1 && left.json.data[0].coverYn === 'Y', '대표를 지우면 남은 사진이 대표가 되어야 함');
  const logs = await call('GET', `${day}/photo-logs`);
  const actions = logs.json?.data?.map((l) => l.action).join(',');
  expect(ok(logs) && actions === 'COVER,DELETE,COVER,UPLOAD,UPLOAD', `이력 ${actions}`);
  /* 앨범: 이 단계가 올린 사진만 훑고 지운다 */
  const third = await upload();
  const fourth = await upload();
  expect(ok(third) && ok(fourth), `사진 등록 status ${third.status}/${fourth.status}`);
  const t3 = third.json.data.id, t4 = fourth.json.data.id;
  const page1 = await call('GET', `${base}/photos?limit=2`);
  expect(ok(page1) && page1.json.data.photos.map((p) => p.id).join() === [t4, t3].join() && page1.json.data.nextCursor, '앨범 첫 쪽이 맞지 않음');
  const page2 = await call('GET', `${base}/photos?limit=2&cursor=${encodeURIComponent(page1.json.data.nextCursor)}`);
  expect(ok(page2) && page2.json.data.photos.map((p) => p.id).join() === a.id && page2.json.data.nextCursor === null, '앨범 다음 쪽이 맞지 않음');
  const months = await call('GET', `${base}/photo-months`);
  expect(ok(months) && JSON.stringify(months.json.data) === '[{"month":"2026-12","count":3}]', '사진이 있는 달 목록이 맞지 않음');
  expect(ok(await call('DELETE', `${base}/photos`, { photoIds: [a.id, t3] })), '여러 장 지우기 실패');
  const rest = await call('GET', `${base}/photos`);
  expect(ok(rest) && rest.json.data.photos.length === 1 && rest.json.data.photos[0].id === t4 && rest.json.data.photos[0].coverYn === 'Y', '여러 장을 지우면 남은 사진이 대표가 되어야 함');
  /* 기프티콘 보관함(T-77h): 지어낸 1x1 그림을 올리고 사용 완료로 표시했다가 되돌리고 지운다 */
  const box = `${base}/gifticons`;
  const form = new FormData();
  form.append('file', new Blob([png], { type: 'image/png' }), 'smoke.png');
  form.append('title', '스모크 기프티콘');
  form.append('expireDate', '2026-12-31');
  const added = await fetch(gateway + box, { method: 'POST', headers: { Authorization: `Bearer ${token}` }, body: form });
  const gifticon = (await added.json().catch(() => null))?.data;
  evidence.push({ method: 'POST', path: box, request: 'multipart file (1x1 PNG), title, expireDate', status: added.status, response: gifticon ?? null });
  expect(added.status === 200 && gifticon?.usedYn === 'N' && gifticon.expireDate === '2026-12-31', `기프티콘 등록 status ${added.status}`);
  const original = `${box}/${gifticon.id}/original`;
  const picture = await fetch(gateway + original, { headers: { Authorization: `Bearer ${token}` } });
  evidence.push({ method: 'GET', path: original, status: picture.status, response: `${picture.headers.get('content-type')} ${picture.headers.get('cache-control')}` });
  expect(picture.status === 200 && /no-store/.test(picture.headers.get('cache-control') ?? ''), `기프티콘 그림 status ${picture.status} ${picture.headers.get('cache-control')}`);
  const noLogin = await call('GET', original, undefined, { auth: false });
  expect(noLogin.status === 401, `로그인 없이 기프티콘 그림 status ${noLogin.status}`);
  const used = await call('PUT', `${box}/${gifticon.id}/used`);
  expect(ok(used) && used.json.data.usedYn === 'Y' && used.json.data.usedByName, '사용 완료 표시 실패');
  const usedList = await call('GET', `${box}?used=Y`);
  expect(ok(usedList) && usedList.json.data.gifticons.map((g) => g.id).join() === gifticon.id, '쓴 기프티콘 목록이 맞지 않음');
  const back = await call('DELETE', `${box}/${gifticon.id}/used`);
  expect(ok(back) && back.json.data.usedYn === 'N', '사용 완료 되돌리기 실패');
  expect(ok(await call('DELETE', `${box}/${gifticon.id}`)), '기프티콘 삭제 실패');
  expect(ok(await call('DELETE', base)), '캘린더 삭제 실패');
  return `이력 ${actions}`;
});

/* Claude·네이버를 부르지 않는 읽기 하나로, 승인받지 않은(정회원이 아닌) 새 사용자가 막히는지만 본다.
 * 로컬 프로필은 게이트웨이 허용 사용자 검사를 끄므로 yuunnmy 정회원 검사가 403 COMMON109로 막는다.
 * 운영은 그 검사를 켜서 목록 밖 사용자를 게이트웨이가 먼저 막는다(지금 403 COMMON403, 목록 밖 404는 게이트웨이 변경 배포 뒤).
 * 이 스모크는 로컬 스택만 부르므로 로컬 기준 기대값을 둔다 */
await step('yuunnmy: 정회원이 아닌 사용자의 리뷰 목록과 발행 잡기·표시·되돌리기는 403', async () => {
  const r = await call('GET', '/api/v1/yuunnmy/review/reviews');
  expect(r.status === 403 && r.json?.code === 'COMMON109', `status ${r.status} ${r.json?.code ?? ''}`);
  for (const [method, path] of [['POST', 'publish-claims'], ['POST', 'published'], ['DELETE', 'published']]) {
    const p = await call(method, `/api/v1/yuunnmy/review/reviews/none/${path}`);
    expect(p.status === 403 && p.json?.code === 'COMMON109', `${method} ${path} status ${p.status} ${p.json?.code ?? ''}`);
  }
  return r.json?.code ?? '';
});

/* 주소 검색(T-140a)도 가게 검색의 정책 행(review/places/**)을 따른다. 여기서 막히므로 네이버를 부르지 않는다 */
await step('yuunnmy: 정회원이 아닌 사용자의 주소 검색은 403', async () => {
  const r = await call('GET', '/api/v1/yuunnmy/review/places/address?query=x');
  expect(r.status === 403 && r.json?.code === 'COMMON109', `status ${r.status} ${r.json?.code ?? ''}`);
  return r.json?.code ?? '';
});

/* 협찬 코드 템플릿 목록(T-40dd)도 정회원 정책 행(00019)을 따른다: 정회원이 아니면 403, 관리자 경로는 ADMIN만 */
await step('yuunnmy: 정회원이 아닌 사용자의 협찬 템플릿 목록은 403, 관리자 경로도 403', async () => {
  const list = await call('GET', '/api/v1/yuunnmy/review/sponsor-templates');
  expect(list.status === 403 && list.json?.code === 'COMMON109', `목록 status ${list.status} ${list.json?.code ?? ''}`);
  const admin = await call('POST', '/api/v1/yuunnmy/review/admin/sponsor-templates', { name: '지어낸 사이트', html: '<a href="https://sponsor.example.test/{{code}}">x</a>' });
  expect(admin.status === 403, `관리자 등록 status ${admin.status}`);
  return `${list.json?.code ?? ''} / ${admin.status}`;
});

/* 알림(notify)은 로그인한 사용자 누구나 쓴다. 토큰은 Authorization 헤더로만 받고 ?access_token= 쿼리는 통하지 않는다.
 * 여기서는 새 사용자의 빈 방 목록까지 보고, 알림이 생기는 것은 다음 단계가 본다 */
await step('notify: 토큰 없이 401, 쿼리 토큰만으로도 401, 로그인하면 빈 방 목록', async () => {
  const path = '/api/v1/notify/rooms';
  const anonymous = await call('GET', path, undefined, { auth: false });
  expect(anonymous.status === 401, `토큰 없이 status ${anonymous.status}`);
  /* 토큰이 증거 파일에 남지 않게 주소를 가려서 적는다 */
  const res = await fetch(`${gateway}${path}?access_token=${encodeURIComponent(token)}`, { headers: { Accept: 'application/json' } });
  await res.text();
  evidence.push({ method: 'GET', path: `${path}?access_token=<가림>`, request: null, status: res.status, response: null });
  expect(res.status === 401, `쿼리 토큰만으로 status ${res.status}`);
  const mine = await call('GET', path);
  expect(ok(mine) && mine.json.data.unreadCount === 0 && Array.isArray(mine.json.data.rooms) && mine.json.data.rooms.length === 0,
    `내 방 목록 status ${mine.status} ${JSON.stringify(mine.json?.data ?? null)}`);
  return `${anonymous.status} / ${res.status} / 방 ${mine.json.data.rooms.length}개`;
});

await step('notify: 나에게 알림 보내기 → 시스템 방에 하나 → 같은 키는 앞의 알림 → 모르는 칸 400 → 지움 → 개인 API 키로도 201, 키 관리 API는 403, 끊으면 401', async () => {
  const path = '/api/v1/notify/send';
  const message = { title: '스모크 알림', body: '지어낸 본문', dedupeKey: 'smoke:1' };
  const anonymous = await call('POST', path, message, { auth: false });
  expect(anonymous.status === 401, `토큰 없이 status ${anonymous.status}`);
  const sent = await call('POST', path, message);
  const id = sent.json?.data?.id;
  expect(sent.status === 201 && id, `보내기 status ${sent.status}`);
  const again = await call('POST', path, message);
  expect(again.status === 200 && again.json?.data?.id === id, `같은 키 status ${again.status}`);
  const unknown = await call('POST', path, { ...message, userId: '01smokeother00000000000000' });
  expect(unknown.status === 400 && unknown.json?.errors?.userId, `모르는 칸 status ${unknown.status}`);
  const room = await call('GET', '/api/v1/notify/rooms/system/notifications');
  const items = room.json?.data?.items ?? [];
  expect(ok(room) && items.length === 1 && items[0].id === id && items[0].title === message.title, `시스템 방 status ${room.status}, ${items.length}개`);
  const removed = await call('DELETE', `/api/v1/notify/notifications/${id}`);
  expect(ok(removed), `지우기 status ${removed.status}`);
  const keys = '/api/v1/users/me/api-keys';
  const created = await call('POST', keys, { name: '스모크 알림 키', scopes: ['notify:send'], password });
  const { id: keyId, key: apiKey, keyPrefix } = created.json?.data ?? {};
  /* 키 원문은 증거 파일에 남기지 않는다 */
  if (apiKey) created.json.data.key = '<가림>';
  expect(created.status === 201 && apiKey, `키 만들기 status ${created.status}`);
  await removeKeyNotice('스모크 알림 키', keyPrefix);
  const viaKey = await call('POST', path, { ...message, dedupeKey: 'smoke:2' }, { apiKey });
  const viaKeyId = viaKey.json?.data?.id;
  expect(viaKey.status === 201 && viaKeyId, `키로 보내기 status ${viaKey.status}`);
  /* 키 주인의 토큰으로 지워지므로 주인에게 간 것이다 */
  const removedViaKey = await call('DELETE', `/api/v1/notify/notifications/${viaKeyId}`);
  expect(ok(removedViaKey), `키로 보낸 알림 지우기 status ${removedViaKey.status}`);
  const forbidden = await call('GET', keys, undefined, { apiKey });
  expect(forbidden.status === 403 && forbidden.json?.code === 'COMMON403', `키로 키 목록 status ${forbidden.status}`);
  expect(ok(await call('DELETE', `${keys}/${keyId}`)), '키 끊기 실패');
  const revoked = await call('POST', path, message, { apiKey });
  expect(revoked.status === 401, `끊은 키로 보내기 status ${revoked.status}`);
  return `${anonymous.status} / ${sent.status} / ${again.status} / ${unknown.status} / 키 ${viaKey.status} ${forbidden.status} ${revoked.status}`;
});

/* 관리자 API는 관리자 계정이 있어야 하는데 스모크에는 없다. 로컬 스택에서만 서비스 내부 포트를 게이트웨이처럼 헤더를 넣어 부른다 */
const internal = {
  auth: process.env.AUTH_SERVICE_URL ?? 'http://localhost:8081',
  portfolio: process.env.PORTFOLIO_SERVICE_URL ?? 'http://localhost:8082',
  invest: process.env.INVEST_SERVICE_URL ?? 'http://localhost:8083',
  plan: process.env.PLAN_SERVICE_URL ?? 'http://localhost:8084',
  blog: process.env.BLOG_SERVICE_URL ?? 'http://localhost:8085',
  notify: process.env.NOTIFY_SERVICE_URL ?? 'http://localhost:8087',
};
async function callAs(base, asUserId, role, method, path, body) {
  const headers = { Accept: 'application/json', 'X-User-Id': asUserId, 'X-User-Role': role };
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  const res = await fetch(base + path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
  const text = await res.text();
  let json = null;
  try { json = JSON.parse(text); } catch { /* 본문이 JSON이 아니면 원문만 남긴다 */ }
  evidence.push({ method, path: `${base}${path}`, asUserId, role, status: res.status, response: json ?? text });
  return { status: res.status, json };
}

/* 관리자 화면이 읽는 전체 목록(T-70): 공개 경로와 달리 게이트웨이가 토큰을 요구하고 auth가 관리자만 받는다.
   관리자 200은 게이트웨이를 거치지 못하고 auth의 내부 포트로 확인한다: 스모크에는 관리자 로그인이 없다
   (가입은 일반 사용자만 만들고, 관리자 권한을 주는 API도 관리자만 부를 수 있다). 게이트웨이가 이 경로를 auth로 보내는 것은
   바로 위의 일반 사용자 403(auth가 답한 AUTH007)으로 본다 */
await step('포털 서비스 전체 목록(/all): 로그인 없음 401 → 일반 사용자 403 → 관리자 200', async () => {
  const path = '/api/v1/portal/services/all';
  const anonymous = await call('GET', path, undefined, { auth: false });
  expect(anonymous.status === 401, `로그인 없음 status ${anonymous.status}`);
  const asUser = await call('GET', path);
  expect(asUser.status === 403 && asUser.json?.code === 'AUTH007', `일반 사용자 → ${asUser.status} ${asUser.json?.code ?? ''}`);
  const asAdmin = await callAs(internal.auth, '01smokeadmin00000000000000', 'ROLE_ADMIN', 'GET', path);
  expect(ok(asAdmin) && Array.isArray(asAdmin.json.data), `관리자 status ${asAdmin.status}`);
  const visible = await call('GET', '/api/v1/portal/services', undefined, { auth: false });
  expect(ok(visible) && Array.isArray(visible.json.data), `공개 목록 status ${visible.status}`);
  const allIds = new Set(asAdmin.json.data.map((s) => s.id));
  expect(visible.json.data.every((s) => allIds.has(s.id)), '공개 목록의 서비스가 전체 목록에 없음');
  return `${anonymous.status} / ${asUser.status} / 전체 ${asAdmin.json.data.length}개 (공개 ${visible.json.data.length}개)`;
});

await step('회원 탈퇴 → 로그인·토큰 즉시 차단 → 서비스 데이터 삭제 → 공유 캘린더 주인 이전', async () => {
  const mainToken = token;
  const leaverLogin = `${loginId}w`;
  const signup = await call('POST', '/api/v1/users', { loginId: leaverLogin, password, nickname: '탈퇴예정' }, { auth: false });
  expect(ok(signup), `가입 status ${signup.status}`);
  const leaverId = signup.json.data.id;
  const login = await call('POST', '/api/v1/auth/login', { loginId: leaverLogin, password }, { auth: false });
  expect(ok(login), `로그인 status ${login.status}`);
  const leaverToken = login.json.data.accessToken;
  let sharedId = null;
  try {
    token = leaverToken;
    expect(ok(await call('POST', '/api/v1/membership/join')), 'portfolio 가입 실패');
    expect(ok(await call('POST', '/api/v1/portfolios', { portfolioName: '탈퇴 전', techStack: 'Java',
      links: [{ linkType: 'GITHUB', linkLabel: 'GitHub', linkUrl: 'https://github.com/example', sortOrder: 0 }] })), '포트폴리오 생성 실패');
    expect(ok(await call('POST', '/api/v1/invest/membership/join')), 'invest 가입 실패');
    expect(ok(await call('POST', '/api/v1/invest/notification/settings',
      { label: '탈퇴 전', notifyTime: '09:00', active: false, emailEnabled: false, kakaoEnabled: false })), '알림 설정 실패');
    expect(ok(await call('POST', '/api/v1/plan/membership/join')), 'plan 가입 실패');
    const shared = await call('POST', '/api/v1/plan/calendars', { calendarName: '탈퇴자 공유', color: '#16a34a' });
    expect(ok(shared), `공유 캘린더 생성 status ${shared.status}`);
    sharedId = shared.json.data.id;
    token = mainToken;
    expect(ok(await call('POST', '/api/v1/plan/calendars/join', { inviteCode: shared.json.data.inviteCode })), '공유 캘린더 참여 실패');
  } finally {
    token = mainToken;
  }

  const withdraw = await callAs(internal.auth, '01smokeadmin00000000000000', 'ROLE_ADMIN', 'DELETE', `/api/v1/users/${leaverId}`);
  expect(withdraw.status === 200, `탈퇴 status ${withdraw.status}`);
  const relogin = await call('POST', '/api/v1/auth/login', { loginId: leaverLogin, password }, { auth: false });
  expect(relogin.status === 401, `탈퇴 뒤 로그인 status ${relogin.status}`);
  token = leaverToken;
  const old = await call('GET', '/api/v1/plan/calendars');
  token = mainToken;
  expect(old.status === 401, `탈퇴 전에 받은 토큰 status ${old.status}`);
  const again = await call('POST', '/api/v1/users', { loginId: leaverLogin, password, nickname: '재가입' }, { auth: false });
  expect(ok(again), `같은 로그인 ID로 재가입 status ${again.status}`);

  const checks = [
    [internal.portfolio, '/api/v1/membership/status'],
    [internal.invest, '/api/v1/invest/membership/status'],
    [internal.plan, '/api/v1/plan/membership/status'],
  ];
  const deadline = Date.now() + 60000;
  let left = checks;
  while (left.length && Date.now() < deadline) {
    const results = await Promise.all(left.map(([base, path]) => callAs(base, leaverId, 'ROLE_USER', 'GET', path)));
    left = left.filter((_, i) => !(ok(results[i]) && results[i].json.data === false));
    if (left.length) await new Promise((r) => setTimeout(r, 1000));
  }
  expect(!left.length, `60초 안에 정회원 데이터가 지워지지 않음: ${left.map(([, p]) => p).join(', ')}`);

  const calendars = await call('GET', '/api/v1/plan/calendars');
  const moved = calendars.json?.data?.find((c) => c.id === sharedId);
  expect(moved?.myRole === 'OWNER', `공유 캘린더 주인 이전 안 됨: ${moved?.myRole ?? '캘린더 없음'}`);
  return `portfolio·invest·plan 정회원 삭제, 캘린더 주인 → 남은 멤버, 같은 ID 재가입 가능`;
});

await step('본인 탈퇴: 안내 조회 → 확인 문구·비밀번호 검증 → 탈퇴 → 토큰·로그인 차단', async () => {
  const mainToken = token;
  const selfLogin = `${loginId}s`;
  const signup = await call('POST', '/api/v1/users', { loginId: selfLogin, password, nickname: '본인탈퇴' }, { auth: false });
  expect(ok(signup), `가입 status ${signup.status}`);
  const login = await call('POST', '/api/v1/auth/login', { loginId: selfLogin, password }, { auth: false });
  expect(ok(login), `로그인 status ${login.status}`);
  try {
    token = login.json.data.accessToken;
    const info = await call('GET', '/api/v1/users/me/withdrawal');
    expect(ok(info) && info.json.data.passwordRequired === true && info.json.data.confirmText === '탈퇴'
      && info.json.data.consequences.length > 0, `안내 조회 ${info.status} ${JSON.stringify(info.json?.data ?? {})}`);
    const noConfirm = await call('POST', '/api/v1/users/me/withdrawal', { password, confirmText: '네' });
    expect(noConfirm.status === 400 && noConfirm.json?.code === 'AUTH042', `확인 문구 틀림 → ${noConfirm.status} ${noConfirm.json?.code ?? ''}`);
    const badPassword = await call('POST', '/api/v1/users/me/withdrawal', { password: `${password}x`, confirmText: '탈퇴' });
    expect(badPassword.status === 400 && badPassword.json?.code === 'AUTH041', `비밀번호 틀림 → ${badPassword.status} ${badPassword.json?.code ?? ''}`);
    expect(ok(await call('POST', '/api/v1/users/me/withdrawal', { password, confirmText: '탈퇴' })), '탈퇴 실패');
    const after = await call('GET', '/api/v1/users/me/withdrawal');
    expect(after.status === 401, `탈퇴 뒤 같은 토큰 status ${after.status}`);
  } finally {
    token = mainToken;
  }
  const relogin = await call('POST', '/api/v1/auth/login', { loginId: selfLogin, password }, { auth: false });
  expect(relogin.status === 401, `탈퇴 뒤 로그인 status ${relogin.status}`);
  return '확인 문구 틀림 AUTH042, 비밀번호 틀림 AUTH041, 탈퇴 뒤 토큰·로그인 401';
});

await step('blog: 로그인 없이 목록 → 글(목차) → 순수 md → llms.txt, 없는 글은 COMMON404', async () => {
  const list = await call('GET', '/api/v1/blog/posts?size=5', undefined, { auth: false });
  expect(ok(list) && list.json.data.items.length > 0, `목록 status ${list.status}`);
  const slug = list.json.data.items[0].slug;
  const post = await call('GET', `/api/v1/blog/posts/${slug}`, undefined, { auth: false });
  expect(ok(post) && post.json.data.body && Array.isArray(post.json.data.toc), `글 status ${post.status}`);
  const md = await fetch(`${gateway}/api/v1/blog/posts/${slug}.md`);
  const mdText = await md.text();
  expect(md.status === 200 && (md.headers.get('content-type') || '').startsWith('text/markdown'), `md status ${md.status}`);
  expect(!/^:::/m.test(mdText.replace(/```[\s\S]*?```/g, '')), '순수 md에 지시문이 남아 있음');
  const llms = await fetch(`${gateway}/api/v1/blog/llms.txt`);
  expect(llms.status === 200 && (await llms.text()).includes(`/posts/${slug}.md`), `llms.txt status ${llms.status}`);
  const missing = await call('GET', '/api/v1/blog/posts/no-such-post', undefined, { auth: false });
  expect(missing.status === 404 && missing.json?.code === 'COMMON404', `없는 글 ${missing.status} ${missing.json?.code}`);
  return `글 ${list.json.data.totalElements}개, 첫 글 ${slug}`;
});

await step('blog: 로그인 토큰을 보내도 같은 글을 읽는다 (공개 경로에서 토큰은 개인화용)', async () => {
  const r = await call('GET', '/api/v1/blog/categories');
  expect(ok(r) && r.json.data.length > 0, `카테고리 status ${r.status}`);
});

await step('blog 댓글: 로그인 없이 쓰기 → 답글 → 틀린 비밀번호 BLOG001 → 삭제, 로그인하면 내 댓글', async () => {
  const list = await call('GET', '/api/v1/blog/posts?size=1', undefined, { auth: false });
  const path = `/api/v1/blog/posts/${list.json.data.items[0].slug}/comments`;
  const pw = `c-${Date.now().toString(36)}`;
  const top = await call('POST', path, { authorName: '스모크', password: pw, body: '스모크 댓글' }, { auth: false });
  expect(top.status === 201 && top.json.data.status === 'SHOWN', `익명 댓글 ${top.status}`);
  const reply = await call('POST', path, { parentId: top.json.data.id, authorName: '답글', password: pw, body: '스모크 답글' }, { auth: false });
  expect(reply.status === 201, `답글 ${reply.status}`);
  const mine = await call('POST', path, { authorName: '회원', body: '로그인 댓글' });
  expect(mine.status === 201, `회원 댓글 ${mine.status}`);
  const seen = await call('GET', path);
  const found = seen.json?.data?.comments?.find((c) => c.id === top.json.data.id);
  expect(found?.replies?.length === 1, '답글이 부모 아래에 없음');
  expect(seen.json.data.comments.some((c) => c.id === mine.json.data.id && c.mine && c.member), '로그인 댓글이 내 댓글로 보이지 않음');
  const wrong = await call('DELETE', `/api/v1/blog/comments/${reply.json.data.id}`, { password: `${pw}x` }, { auth: false });
  expect(wrong.status === 403 && wrong.json?.code === 'BLOG001', `틀린 비밀번호 ${wrong.status} ${wrong.json?.code}`);
  for (const id of [reply.json.data.id, top.json.data.id]) {
    const del = await call('DELETE', `/api/v1/blog/comments/${id}`, { password: pw }, { auth: false });
    expect(ok(del), `삭제 ${del.status}`);
  }
  const delMine = await call('DELETE', `/api/v1/blog/comments/${mine.json.data.id}`);
  expect(ok(delMine), `내 댓글 삭제 ${delMine.status}`);
  return `댓글 ${seen.json.data.count}개였다가 정리`;
});

await step('blog 설정: 일반 사용자 403 → 관리자가 댓글 끄면 바로 BLOG005 → 범위 밖 값 400 → 되돌림', async () => {
  const settings = '/api/v1/blog/admin/settings';
  const asUser = await call('GET', settings);
  expect(asUser.status === 403, `일반 사용자 설정 조회 ${asUser.status}`);
  const admin = (method, path, body) => callAs(internal.blog, '01smokeadmin00000000000000', 'ADMIN', method, path, body);
  const list = await admin('GET', settings);
  const perMinute = list.json?.data?.find((s) => s.key === 'comment.rate.per_minute');
  expect(perMinute?.valueType === 'INT' && perMinute.maxValue === 60, `설정 목록 ${list.status}`);
  const bad = await admin('PUT', `${settings}/comment.rate.per_minute`, { value: '0' });
  expect(bad.status === 400 && bad.json?.errors?.value, `범위 밖 값 ${bad.status}`);
  const posts = await call('GET', '/api/v1/blog/posts?size=1', undefined, { auth: false });
  const path = `/api/v1/blog/posts/${posts.json.data.items[0].slug}/comments`;
  try {
    expect(ok(await admin('PUT', `${settings}/comment.enabled`, { value: 'N' })), '댓글 끄기 실패');
    const closed = await call('GET', path, undefined, { auth: false });
    expect(closed.json?.data?.open === false, '목록이 닫힘을 알리지 않음');
    const write = await call('POST', path, { authorName: '닫힘', password: `c-${Date.now().toString(36)}`, body: 'x' }, { auth: false });
    expect(write.status === 403 && write.json?.code === 'BLOG005', `닫힌 뒤 쓰기 ${write.status} ${write.json?.code}`);
  } finally {
    await admin('PUT', `${settings}/comment.enabled`, { value: 'Y' });
  }
  const reopened = await call('GET', path, undefined, { auth: false });
  expect(reopened.json?.data?.open === true, '댓글이 다시 열리지 않음');
  return `설정 ${list.json.data.length}개`;
});

await step('blog 글 관리: 일반 사용자 403 → 카테고리·시리즈 추가 → 초안은 비공개 → 발행하면 공개 → 수정(새 태그) → 발행 취소 → 숨김', async () => {
  const asUser = await call('GET', '/api/v1/blog/admin/posts');
  expect(asUser.status === 403, `일반 사용자 글 목록 ${asUser.status}`);
  const admin = (method, path, body) => callAs(internal.blog, '01smokeadmin00000000000000', 'ADMIN', method, `/api/v1/blog/admin${path}`, body);
  const run = Date.now().toString(36);
  const category = `smoke-${run}`;
  const series = `smoke-${run}`;
  expect((await admin('POST', '/categories', { code: category, name: '스모크', sortOrder: 99 })).status === 201, '카테고리 추가 실패');
  expect(ok(await admin('PUT', `/categories/${category}`, { name: '스모크 카테고리', sortOrder: 99 })), '카테고리 수정 실패');
  expect((await admin('POST', '/series', { code: series, title: '스모크 시리즈', description: '스모크' })).status === 201, '시리즈 추가 실패');
  expect(ok(await admin('PUT', `/series/${series}`, { title: '스모크 시리즈', description: '고침' })), '시리즈 수정 실패');
  const cats = await admin('GET', '/categories');
  const sers = await admin('GET', '/series');
  expect(cats.json?.data?.some((c) => c.code === category) && sers.json?.data?.some((s) => s.code === series), '카테고리·시리즈 목록에 없음');
  const statuses = await admin('GET', '/post-statuses');
  expect(statuses.json?.data?.map((s) => s.code).join(',') === 'DRAFT,PUBLISHED,HIDDEN', `상태 코드 ${statuses.status}`);

  const slug = `smoke-${run}`;
  const input = { slug, title: '스모크 글', summary: '스모크', body: '## 처음\n\n본문', categoryCode: category,
    seriesCode: series, seriesOrder: 1, tags: ['smoke', `smoke-${run}`] };
  const created = await admin('POST', '/posts', input);
  expect(created.status === 201 && created.json.data.status === 'DRAFT' && created.json.data.publishDateText === '날짜 없음', `글 쓰기 ${created.status}`);
  const id = created.json.data.postId;
  expect((await call('GET', `/api/v1/blog/posts/${slug}`, undefined, { auth: false })).status === 404, '초안이 공개됨');
  const drafts = await admin('GET', '/posts?status=DRAFT');
  expect(drafts.json?.data?.items?.some((p) => p.postId === id), '관리 목록에 초안이 없음');
  expect(ok(await admin('GET', `/posts/${id}`)), '글 하나 조회 실패');

  const published = await admin('PUT', `/posts/${id}/status`, { status: 'PUBLISHED' });
  expect(ok(published) && published.json.data.public && published.json.data.publishDateText.endsWith('일'), `발행 ${published.status}`);
  const pub = await call('GET', `/api/v1/blog/posts/${slug}`, undefined, { auth: false });
  expect(ok(pub) && pub.json.data.toc.length === 1, `발행한 글 ${pub.status}`);
  const edited = await admin('PUT', `/posts/${id}`, { ...input, tags: [...input.tags, `fresh-${run}`] });
  expect(ok(edited) && edited.json.data.tags.includes(`fresh-${run}`), '수정 실패');
  const tags = await call('GET', '/api/v1/blog/tags', undefined, { auth: false });
  expect(tags.json?.data?.some((t) => t.code === `fresh-${run}`), '새 태그가 만들어지지 않음');
  const dup = await admin('POST', '/posts', input);
  expect(dup.status === 409 && dup.json?.code === 'BLOG006', `같은 주소 ${dup.status} ${dup.json?.code}`);

  expect(ok(await admin('PUT', `/posts/${id}/status`, { status: 'DRAFT' })), '발행 취소 실패');
  expect((await call('GET', `/api/v1/blog/posts/${slug}`, undefined, { auth: false })).status === 404, '발행 취소한 글이 보임');
  const hidden = await admin('PUT', `/posts/${id}/status`, { status: 'HIDDEN' });
  expect(ok(hidden) && hidden.json.data.status === 'HIDDEN', `숨김 ${hidden.status}`);
  await admin('PUT', `/categories/${category}`, { name: '스모크 카테고리', sortOrder: 99, useYn: 'N' });
  await admin('PUT', `/series/${series}`, { title: '스모크 시리즈', useYn: 'N' });
  return `글 ${slug}: 초안 → 발행(${published.json.data.publishDateText}) → 취소 → 숨김`;
});

/* 작업 보고는 정한 계정만 저장하고 본인만 본다. 정한 계정(scripts/dev-stack.sh 의 REPORT_USER_IDS), 다른 사용자, 관리자는
 * 스모크에 로그인이 없어 blog·notify 내부 포트를 게이트웨이처럼 헤더를 넣어 부른다 */
await step('blog 보고: 로그인 없이 401 → 새로 가입한 사용자의 저장 403 → 정한 계정의 저장 201 → 블로그 방에 알림 하나 → 고치면 200(알림 그대로) → 목록 → 다른 사용자·관리자 404 → 모르는 칸 400 → 지우면 404', async () => {
  const reports = '/api/v1/blog/reports';
  const reporter = '01smokereporter00000000000';
  const asReporter = (method, to, body) => callAs(internal.blog, reporter, 'USER', method, to, body);
  const key = `smoke-${Date.now().toString(36)}`;
  const path = `${reports}/release/${key}`;
  const today = new Date(Date.now() + 9 * 3600 * 1000).toISOString().slice(0, 10);
  const note = { kind: 'release', key, service: 'blog', reportDate: today, title: '스모크 노트', summary: '지어낸 요약', body: '## 지어낸 본문' };
  for (const [method, to] of [['GET', reports], ['GET', path], ['POST', reports], ['DELETE', path]]) {
    const anonymous = await call(method, to, method === 'POST' ? note : undefined, { auth: false });
    expect(anonymous.status === 401, `로그인 없이 ${method} status ${anonymous.status}`);
  }
  const refused = await call('POST', reports, note);
  expect(refused.status === 403 && refused.json?.code === 'COMMON403', `새로 가입한 사용자의 저장 status ${refused.status}`);
  const none = await call('GET', reports);
  expect(ok(none) && none.json.data.items.length === 0, `새로 가입한 사용자의 목록 status ${none.status}`);
  const saved = await asReporter('POST', reports, note);
  expect(saved.status === 201 && saved.json?.data?.path === `/reports/release/${key}`, `저장 status ${saved.status}`);
  const notices = async () => ((await callAs(internal.notify, reporter, 'USER', 'GET', '/api/v1/notify/rooms/blog/notifications')).json?.data?.items ?? []).filter((n) => n.path === saved.json.data.path);
  let mine = [];
  for (let i = 0; i < 40 && mine.length === 0; i++) {
    if (i > 0) await new Promise((resolve) => setTimeout(resolve, 500));
    mine = await notices();
  }
  expect(mine.length === 1 && mine[0].title === note.title && mine[0].body === note.summary, `블로그 방 알림 ${mine.length}개`);
  const edited = await asReporter('POST', reports, { ...note, title: '고친 노트' });
  expect(edited.status === 200, `고치기 status ${edited.status}`);
  const one = await asReporter('GET', path);
  expect(ok(one) && one.json.data.title === '고친 노트' && one.json.data.body === note.body, `하나 읽기 status ${one.status}`);
  const list = await asReporter('GET', `${reports}?kind=release&service=blog`);
  const listed = (list.json?.data?.items ?? []).filter((x) => x.key === key);
  expect(ok(list) && listed.length === 1 && !('body' in listed[0]), `목록 status ${list.status}`);
  const viaGateway = await call('GET', path);
  expect(viaGateway.status === 404, `새로 가입한 사용자의 읽기 status ${viaGateway.status}`);
  for (const [other, role] of [['01smokeother00000000000000', 'USER'], ['01smokeadmin00000000000000', 'ADMIN']]) {
    for (const method of ['GET', 'DELETE']) {
      const r = await callAs(internal.blog, other, role, method, path);
      expect(r.status === 404 && r.json?.code === 'COMMON404', `${role} ${method} status ${r.status}`);
    }
  }
  const unknown = await asReporter('POST', reports, { ...note, userId: '01smokeother00000000000000' });
  expect(unknown.status === 400 && unknown.json?.errors?.userId, `모르는 칸 status ${unknown.status}`);
  /* 고친 것이 알림을 냈다면 벌써 왔을 만큼(발행 주기 2초) 기다린 뒤 센다 */
  await new Promise((resolve) => setTimeout(resolve, 3000));
  expect((await notices()).length === 1, '고친 뒤 알림이 더 생김');
  expect(ok(await callAs(internal.notify, reporter, 'USER', 'DELETE', `/api/v1/notify/notifications/${mine[0].id}`)), '알림 지우기 실패');
  expect(ok(await asReporter('DELETE', path)), '보고 지우기 실패');
  const gone = await asReporter('GET', path);
  expect(gone.status === 404, `지운 뒤 status ${gone.status}`);
  return `${refused.status} / ${saved.status} / ${edited.status} / 알림 ${mine.length}개 / ${gone.status}`;
});

await step('로그아웃 → 같은 토큰이 모든 서비스에서 거부됨', async () => {
  expect(ok(await call('POST', '/api/v1/auth/logout')), '로그아웃 실패');
  const r = await call('GET', `/api/v1/users/${userId}`);
  expect(r.status === 401, `로그아웃 뒤 status ${r.status}`);
});

const dir = join(root, '.dev', 'evidence');
mkdirSync(dir, { recursive: true });
const file = join(dir, `smoke-${stamp}.json`);
writeFileSync(file, JSON.stringify(scrubEvidence({ gateway, loginId, failures, calls: evidence }), null, 2));
console.log(`${failures ? '✗' : '✓'} 스모크 ${failures ? `실패 ${failures}건` : '통과'}. 증거: ${file}`);
process.exitCode = failures ? 1 : 0;
