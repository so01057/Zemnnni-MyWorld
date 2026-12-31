#!/usr/bin/env node
/*
 * 웹앱을 로컬 스택에 붙여 띄우고, 화면마다 데스크톱·모바일 폭과 라이트·다크 테마로 찍는다.
 * scripts/dev-stack.sh up 이 먼저 떠 있어야 한다.
 *
 *   node scripts/e2e-screens.mjs --changed      main에 머지하면 바뀌는 앱의 화면만 (verify:e2e). 아래 '바뀐 앱 고르기'
 *   node scripts/e2e-screens.mjs --all          모든 앱의 모든 화면 (강제 전체. verify:e2e 는 E2E_SCREENS_ALL=1)
 *   ... --changed --dry-run, --all --dry-run     스택·브라우저 없이 고른 앱과 큐(묶음, 포트)만 찍는다
 *   ... --changed --shard 2/4, --all --shard 2/4   고른 장면을 넷으로 나눈 것 가운데 둘째만. 아래 '여러 컴퓨터로 나누기'
 *   ... --changed --plan, --all --plan           찍지 않고, 고른 장 수와 나눌 개수만 정한다(CI의 verify-plan job)
 *   node scripts/e2e-screens.mjs <앱>           그 앱의 모든 화면
 *   node scripts/e2e-screens.mjs <앱> <경로>    그 앱의 한 경로만
 *   node scripts/e2e-screens.mjs --self-test    스택 없이 KST 시드 날짜 계산을 확인한다
 *   예) node scripts/e2e-screens.mjs plan
 *       node scripts/e2e-screens.mjs blog /posts/go-first-service
 *
 * <앱>은 apps/myworld-<앱>-ui-web 또는 apps/myworld-<앱>-web 이다. 화면 목록은 아래 APPS 에 있다.
 * 앱마다 새 사용자를 만들어 API로 로그인하고, 그 서비스에 정회원으로 가입시킨 뒤 ?accessToken= 으로 연다.
 * 관리자 화면은 로컬 DB에서 그 사용자에게 ROLE_ADMIN 을 준다. 원격 DB에는 닿지 않는다.
 * 오류·로딩 화면은 앱의 데이터 API 응답을 Playwright로 바꿔 만든다(500 응답, 응답 보류).
 *
 * 스크린샷은 .dev/evidence/screens/<시각>/<앱>-<화면>-<desktop|mobile>-<light|dark>.png 에 남고,
 * 같은 폴더의 summary.json 에 화면마다 가로 넘침과 24px 미만 터치 영역(WCAG 2.5.8)을 적는다.
 * 페이지 오류(콘솔 error, 처리 안 된 예외, 로컬 요청 실패, 5xx)나 찾지 못한 조작이 있으면 종료 코드 1.
 * 일부러 오류를 만든 화면은 그 화면의 오류를 세지 않는다.
 * 실패 기록: 장면이 실패하면 같은 폴더의 failures.json 에 일어난 순서로 남긴다(장면, 그때의 주소, 오류 처음 몇 줄, 콘솔 오류와
 * 실패한 요청 처음 몇 줄과 건수, 스크린샷). 화면에는 묶음마다 첫 실패 하나만 풀어 찍고 뒤따른 실패는 수만 찍는다.
 * 기록의 주소는 출처와 경로만 남기고 쿼리와 토큰 모양 글자는 지운다(scrubUrl, scrubText).
 * 장면은 저마다 새 컨텍스트에서 시작하고 실패하거나 예외가 나도 닫은 뒤 다음 장면으로 간다.
 * 앱의 dev 서버는 scripts/e2e-vite-server.mjs 로 띄운다. 의존성 캐시는 서버마다 <앱>/node_modules/.vite-e2e/<포트> 로 따로 쓴다.
 * 로그인 길: 다른 장면은 주소에 토큰을 붙여 첫 그리기부터 로그인 상태다. login 장면은 토큰 없이 열어 운영과 같은 순서를 지난다(expectSilentLogin).
 * 처리 안 된 예외는 일부러 오류를 만든 화면에서도, 화면이 연 새 창에서도 센다(watchExceptions).
 * 화면에 only: 'mobile' 이면 휴대폰 폭에서만 찍고, 조작에 mobile: true 면 휴대폰 폭에서만 그 조작을 한다.
 * 운영 도메인(*.zemnnni.com) 요청은 e2e-prod-guard.mjs 로 막고 세며, 1건이라도 있으면 종료 코드 1.
 *
 * 바뀐 앱 고르기(--changed): main 끝(origin/main, 없으면 main)과 "main 에 HEAD 를 머지한 결과"의 차이에, 커밋 안 한 변경과
 * 추적 안 된 새 파일을 더해 본다. E2E_SCREENS_BASE 를 주면 머지하지 않고 그 커밋부터 작업 트리까지를 본다.
 *   apps/myworld-<앱>-ui-web/, apps/myworld-<앱>-web/   → 그 앱만
 *   공통 UI·디자인 토큰, 루트 npm 파일, 이 스크립트의 실행기, 스택 기동(verify-scope.mjs 의 screensAll)과 APPS에 없는 apps/ 아래 경로 → 전체
 *   apps/myworld-yuunnmy-autopost/, 서비스, 문서         → 화면 없음. 이유를 찍고 종료 코드 0
 * E2E_SCREENS_ALL=1·VERIFY_ALL=1 이거나 CI의 main push·예약 실행(GITHUB_EVENT_NAME)이면, git으로 기준을 못 찾거나 main 과 충돌하면 전체.
 * 바뀐 파일을 읽는 법과 경로 규칙은 verify.sh 와 같이 scripts/verify-scope.mjs 의 것을 쓴다.
 *
 * 장면 나누기: 예상 장 수가 SPLIT_OVER 를 넘는 앱은 장면을 순서대로 2~3묶음으로 나눠 큐에 넣는다.
 * 큐는 예상 장 수가 큰 순서, worker 3개가 하나씩 꺼낸다. 묶음 1은 앱 포트, 나머지는 SPLIT_PORT_BASE 부터 차례로 쓴다.
 * 전체 예산은 E2E_SCREENS_BUDGET_MIN(기본 15분), 프로세스 시작부터 잰 벽시계다.
 *
 * 여러 컴퓨터로 나누기(--shard i/n): CI는 고른 장 수가 SHARD_SHOTS 를 넘을 때마다 job 을 하나씩 더해 SHARD_MAX 개까지 나누고,
 * job 마다 자기 스택을 띄운다. 작은 앱은 통째로, SHARD_WHOLE 을 넘는 앱은 장면 하나씩, 그때 예상 장 수가 가장 적은 shard 에 넣는다.
 * 장면을 번갈아 넣으므로 기다림이 긴 장면이 한 shard 에 몰리지 않는다. 모든 shard 를 합치면 나누지 않은 것과 같다(--self-test 가 본다).
 * E2E_SCREENS_EXPECT(--plan 이 센 전체 장 수)를 주면, 여기서 고른 전체 장 수와 다를 때 찍지 않고 실패한다. job 마다 다른 앱을 골라
 * 빠지는 장면이 생기는 것을 막는다. 끝나면 찍은 장 수를 GITHUB_OUTPUT 에 shots_<i> 로 남긴다.
 */
import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { createHash, randomBytes } from 'node:crypto';
import { appendFileSync, existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { deflateSync } from 'node:zlib';
import { createRequire } from 'node:module';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { isProdUrl, newGuardedContext } from './e2e-prod-guard.mjs';
import { replaceTokens } from './token-shapes.mjs';
import { changedSince, classify, forcedAllReason, git, repoLayout } from './verify-scope.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const require = createRequire(import.meta.url);
const gateway = 'http://localhost:8080';
/* 앱이 로그인하지 않은 사용자를 보내는 곳(VITE_AUTH_UI_URL 의 로컬 기본값) */
const AUTH_UI = 'http://localhost:5173';
const LOGIN_STUB_TEXT = '지어낸 로그인 화면';
const prodRequests = [];

/* 앱의 데이터 API. 오류·로딩 화면은 이 요청만 바꾼다(로그인, 정회원 확인은 그대로 둔다) */
const DATA = {
  portfolio: /\/api\/v1\/portfolios/,
  invest: /\/api\/v1\/invest\/dashboard/,
  plan: /\/api\/v1\/plan\/(calendars|events)/,
  blog: /\/api\/v1\/blog\/posts/,
  home: /\/api\/v1\/portal\/services/,
  admin: /\/api\/v1\/users(\?|$)/,
  yuunnmy: /\/api\/v1\/yuunnmy\/review\/reviews/,
  notify: /\/api\/v1\/notify\//,
};

/* yuunnmy 관리자 화면의 지어낸 목록. 사용자 ID는 ULID 모양의 가짜 값, note에는 화면이 텍스트로만 넣는지 볼 태그를 하나 넣는다 */
const ADMIN_ACCESS_FULFILL = [
  {
    match: /\/api\/v1\/yuunnmy\/access\/admin\/requests$/, method: 'GET',
    data: [
      { requestId: '01JFAKEREQ0000000000000001', userId: '01JFAKEUSER000000000000001', note: '같이 맛집 다니는 지어낸 친구예요', status: 'PENDING', decidedBy: null, decidedAt: null, createdAt: '2026-12-16T09:10:00+09:00', modifiedAt: '2026-12-16T09:10:00+09:00' },
      { requestId: '01JFAKEREQ0000000000000002', userId: '01JFAKEUSER000000000000002', note: '<b>태그</b>가 든 지어낸 한 줄', status: 'PENDING', decidedBy: null, decidedAt: null, createdAt: '2026-12-17T14:32:00+09:00', modifiedAt: '2026-12-17T14:32:00+09:00' },
    ],
  },
  {
    match: /\/api\/v1\/yuunnmy\/access\/admin\/members$/, method: 'GET',
    data: [{ userId: '01JFAKEUSER000000000000003', note: '먼저 승인된 지어낸 정회원', approvedAt: '2026-12-15T20:00:00+09:00' }],
  },
];

/* yuunnmy draft 화면의 지어낸 초안. 사진 이름은 SEED.yuunnmy 가 올리는 두 장(01_·02_)과 없는 한 장 */
const FAKE_DRAFT = {
  version: 1, status: 'DRAFT', title: '지어낸 초안 제목', rounds: 1, styleGuideVersion: 1,
  blocks: [
    { type: 'text', html: '<p style="text-align:center"><b>업체로부터 무료 식사를 제공받아 작성한 후기입니다.</b></p>' },
    { type: 'image', file: '01_sample-a.png' },
    { type: 'text', html: '<p>지어낸 문단입니다.<script>window.__xss = 1</script><br><span style="color:#e8590c" onclick="window.__xss = 2">색 글자</span></p>' },
    { type: 'heading', text: '지어낸 소제목' },
    { type: 'image', file: '02_sample-b.png' },
    { type: 'quote', text: '지어낸 인용' },
    { type: 'divider' },
    { type: 'image', file: '03_missing.png' },
  ],
  editorReport: {
    rounds: 1, passed: false, editedByOwner: false,
    checks: [{ code: 'IMAGE_FILES', name: '사진 파일', pass: false, issues: ['03_missing.png 는 이 리뷰의 사진이 아니다'] }],
    checklist: [], remaining: ['지어낸 남은 지적'], history: [],
  },
};

/* 웹에서 찾은 정보가 있는 지어낸 초안. 출처는 example.com(예시 도메인), 한 줄은 javascript: 주소라 링크가 되면 안 된다 */
const FAKE_WEB = {
  searched: true, searches: 2, queries: ['지어낸 국수집 영업시간'],
  facts: [
    { fact: '지어낸 영업시간: 매일 11:00~21:00', url: 'https://example.com/fake-noodle' },
    { fact: '<b>태그</b>가 든 지어낸 사실(글로만 보여야 한다)', url: 'javascript:alert(1)' },
  ],
  dropped: [],
  sources: [{ url: 'https://example.com/fake-noodle', title: '지어낸 가게 안내' }, { url: 'https://www.example.org/fake-map' }],
};
const FAKE_DRAFT_WEB = {
  ...FAKE_DRAFT,
  editorReport: { ...FAKE_DRAFT.editorReport, concept: '털털한', images: { sent: 2, total: 2 }, backends: ['API'], web: FAKE_WEB },
};
/* 출처를 확인하지 못한 웹 사실이 남은 지어낸 초안(#184 리뷰 후속) */
const FAKE_DRAFT_DROPPED = {
  ...FAKE_DRAFT_WEB,
  editorReport: { ...FAKE_DRAFT_WEB.editorReport, web: { ...FAKE_WEB, dropped: [{ fact: '지어낸 주차 정보: 건물 뒤 무료 주차', url: 'https://example.net/not-in-results' }] } },
};
/*
 * 초안 끝의 지도(place) 블록이 있는 지어낸 초안(T-40z). 가게·주소는 지어낸 값, 링크는 example.com.
 * 남은 지적에는 서버 검사 지적을 같은 글로 한 번 더 넣어 화면이 한 번만 보이는지 본다(#194 검증 후속).
 */
const FAKE_DRAFT_PLACE = {
  ...FAKE_DRAFT,
  blocks: [...FAKE_DRAFT.blocks, { type: 'place', name: '가상 국수집 본점', address: '지어낸시 지어낸구 지어낸로 1', link: 'https://example.com/fake-place', mapx: '1270000000', mapy: '375000000' }],
  editorReport: { ...FAKE_DRAFT.editorReport, remaining: ['[서버 검사: 사진 파일] 03_missing.png 는 이 리뷰의 사진이 아니다', '지어낸 남은 지적'] },
};
/* 메뉴가 빠진 채 저장된 지어낸 초안(T-40aj). 메뉴 이름은 지어낸 것, 서버 검사 MENUS_MENTIONED도 걸린 채 */
const FAKE_DRAFT_MISSING_MENUS = {
  ...FAKE_DRAFT,
  editorReport: {
    ...FAKE_DRAFT.editorReport,
    checks: [{ code: 'MENUS_MENTIONED', name: '시킨 메뉴', pass: false, issues: ['빠진 메뉴: 지어낸 해물짬뽕, 지어낸 찹쌀탕수육'] }],
    missingMenus: ['지어낸 해물짬뽕', '지어낸 찹쌀탕수육'],
  },
};
/* T-40ai의 새 서버 검사(NO_ADDRESS·PHOTO_TAIL)가 걸린 지어낸 초안. 화면에는 코드 대신 한글 이름이 보여야 한다 */
const FAKE_DRAFT_NEW_CHECKS = {
  ...FAKE_DRAFT,
  editorReport: {
    ...FAKE_DRAFT.editorReport,
    checks: [
      { code: 'NO_ADDRESS', name: 'NO_ADDRESS', pass: false, issues: ['3번째 블록에 상세 주소가 있다'] },
      { code: 'PHOTO_TAIL', name: 'PHOTO_TAIL', pass: false, issues: ['마지막 글 뒤에 사진 2장이 몰려 있다'] },
    ],
    missingMenus: [],
  },
};
/* 가게 검색(GET /places)의 지어낸 결과. 이름의 태그는 글로 보여야 한다. 한 곳은 링크가 javascript: 라 지도 링크가 없어야 한다 */
const FAKE_PLACES = [
  { name: '가상 국수집 본점', category: '음식점>국수', address: '지어낸시 지어낸동 1-1', roadAddress: '지어낸시 지어낸구 지어낸로 1', mapx: '1270000000', mapy: '375000000', link: 'https://example.com/fake-place' },
  { name: '가상 국수집 <b>2호점</b>', category: '음식점>국수', address: '지어낸시 지어낸동 2-2', roadAddress: '', mapx: '', mapy: '', link: 'javascript:alert(1)' },
  { name: '가상 국수 포장마차', category: '음식점>분식', address: '', roadAddress: '지어낸시 지어낸구 지어낸길 3', mapx: '', mapy: '', link: '' },
];
/*
 * 오토 포스팅 내려받기(/autopost)의 지어낸 배포본. 바이트는 빈 zip(끝 레코드 22바이트)뿐이고 실제 앱이 아니다.
 * sha256은 그 바이트의 값이다. 해시 불일치 화면은 sha256만 다른 값으로 바꾼다
 */
const FAKE_ZIP = Buffer.from([0x50, 0x4b, 0x05, 0x06, ...new Array(18).fill(0)]);
const FAKE_RELEASE = {
  version: '0.0.1-e2e', fileName: 'autopost-0.0.1-e2e-win64.zip', byteSize: FAKE_ZIP.length,
  sha256: createHash('sha256').update(FAKE_ZIP).digest('hex'), note: '지어낸 바뀐 점 한 줄\n<b>태그</b>는 글로 보인다',
  createdAt: '2026-12-19T10:00:00+09:00', url: '/api/v1/yuunnmy/review/desktop-releases/latest/file',
};
const AUTOPOST_LATEST = /\/api\/v1\/yuunnmy\/review\/desktop-releases\/latest$/;
const AUTOPOST_FILE = /\/api\/v1\/yuunnmy\/review\/desktop-releases\/latest\/file$/;
const autopostFulfill = (release, file) => [
  { match: AUTOPOST_LATEST, method: 'GET', data: release },
  { match: AUTOPOST_FILE, method: 'GET', respond: file },
];

/*
 * 같은 가게 리뷰 구분과 지우기 확인 창(T-40cz)의 지어낸 목록. 서버 순서(최신 먼저) 그대로다.
 * 맨 위는 확정한 리뷰(확인 창에 "네이버에 이미 저장한 글은 그대로 남아요"), 가운데는 만드는 중(지우기 막힘).
 * 확인 창은 지우는 요청을 보내지 않고 찍는다
 */
const SAME_STORE_LIST = [
  { reviewId: '01JFAKEREVIEW0000000000003', storeName: '지어낸 국수', status: 'CONFIRMED', draftingYn: 'N', photoCount: 4, latestDraftVersion: 2, latestDraftAt: '2026-12-21T15:10:00+09:00', conceptName: '털털한', createdAt: '2026-12-21T15:00:00+09:00' },
  { reviewId: '01JFAKEREVIEW0000000000002', storeName: '지어낸 만두', status: 'UPLOADED', draftingYn: 'Y', photoCount: 2, latestDraftVersion: null, latestDraftAt: null, conceptName: '단정한', createdAt: '2026-12-21T11:30:00+09:00' },
  { reviewId: '01JFAKEREVIEW0000000000001', storeName: '지어낸 국수', status: 'DRAFTED', draftingYn: 'N', photoCount: 3, latestDraftVersion: 1, latestDraftAt: '2026-12-20T10:20:00+09:00', conceptName: '털털한', createdAt: '2026-12-20T10:00:00+09:00' },
];
const SAME_STORE_FULFILL = [
  { match: /\/api\/v1\/yuunnmy\/review\/reviews$/, method: 'GET', data: SAME_STORE_LIST },
  { match: /\/reviews\/[^/]+\/drafts$/, method: 'GET', data: [{ version: 2, status: 'CONFIRMED', title: '지어낸 초안 제목 2', rounds: 1 }, { version: 1, status: 'DRAFT', title: '지어낸 초안 제목', rounds: 1 }] },
];
/* 주소 검색(GET /places/address)의 지어낸 결과. 건물 이름의 태그도 글로 보여야 한다 */
const FAKE_ADDRESSES = [
  { address: '지어낸시 지어낸동 1-1', roadAddress: '지어낸시 지어낸구 지어낸로 1', building: '가상 빌딩 <b>A동</b>', mapx: '127.0000001', mapy: '37.5000001' },
  { address: '지어낸시 지어낸동 2-2', roadAddress: '지어낸시 지어낸구 지어낸로 1-2', building: '', mapx: '127.0000002', mapy: '37.5000002' },
];
const PLACE_BY_NAME = /\/api\/v1\/yuunnmy\/review\/places$/;
const PLACE_BY_ADDRESS = /\/api\/v1\/yuunnmy\/review\/places\/address$/;
const placeSearch = (names, addresses) => [{ match: PLACE_BY_NAME, method: 'GET', data: names }, { match: PLACE_BY_ADDRESS, method: 'GET', data: addresses }];
const PLACES_FULFILL = placeSearch(FAKE_PLACES, FAKE_ADDRESSES);
const NO_PLACES_FULFILL = placeSearch([], []);
const PLACE_SEARCH_OFF = (match, code) => ({ match, method: 'GET', status: 503, problem: { code, detail: '검색을 쓸 수 없습니다.' } });
const PLACE_QUERY = 'input[id$="place-query-input"]';
const FIND_IN_STORE = (text) => [{ click: '가상 국수집' }, { wait: 600 }, { fill: [PLACE_QUERY, text] }, { press: 'Enter' }, { wait: 500 }];
const ADDRESS_MAP_LINK = (address) => `.place-card a[target="_blank"][href="https://map.naver.com/p/search/${encodeURIComponent(address)}"]`;
/*
 * invest 대시보드(T-76f)의 지어낸 응답. 종목·계좌·금액은 실제가 아니다. 스트림은 이벤트 하나를 주고 닫힌다(화면은 다시 붙어 같은 것을 받는다).
 * 계좌 둘에 해외 종목이 있는 것과, 계좌 하나에 환율이 없어 해외 종목이 합계에서 빠진 것 둘이다
 */
const FAKE_POSITION = { keyId: 'K1', accountNickname: '지어낸 일반', brokerCode: 'TOSS', currency: 'KRW', market: 'KOSPI' };
const INVEST_TWO_ACCOUNTS = {
  totalEvaluation: 12345600, totalPurchase: 11800000, totalProfit: 545600, totalProfitRate: 4.62,
  domesticEvaluationKrw: 8205600, foreignEvaluationKrw: 4140000, foreignEvaluationUsd: 3000, usdKrwRate: 1380, manualFxMissing: false,
  positions: [
    { ...FAKE_POSITION, stockCode: '000001', stockName: '지어낸전자', quantity: 100, avgPrice: 71000, currentPrice: 82056, evaluationAmount: 8205600, evaluationAmountKrw: 8205600, profitAmount: 1105600, profitRate: 15.57, weight: 66.47 },
    { ...FAKE_POSITION, keyId: 'MANUAL:지어낸 연금', accountNickname: '지어낸 연금', brokerCode: 'MANUAL', stockCode: 'FAKE', stockName: 'Made Up Holdings International Incorporated', currency: 'USD', market: 'NASDAQ', quantity: 12.5, avgPrice: 272.5, currentPrice: 240, evaluationAmount: 3000, evaluationAmountKrw: 4140000, profitAmount: -406.25, profitRate: -11.93, weight: 33.53 },
  ],
  transactions: [],
  brokerAssets: [
    { keyId: 'K1', accountNickname: '지어낸 일반', brokerCode: 'TOSS', evaluationAmount: 8205600, weight: 66.47, accountFallback: false },
    { keyId: 'MANUAL:지어낸 연금', accountNickname: '지어낸 연금', brokerCode: 'MANUAL', evaluationAmount: 4140000, weight: 33.53, accountFallback: false },
  ],
  hasKeys: true, hasManual: true, failedBrokers: [], stale: false, staleAt: null, realtime: false,
};
const INVEST_NO_RATE = {
  ...INVEST_TWO_ACCOUNTS, totalEvaluation: 8205600, totalProfit: 1105600, totalProfitRate: 15.57, foreignEvaluationKrw: 0, usdKrwRate: null, manualFxMissing: true, hasManual: false,
  positions: [{ ...INVEST_TWO_ACCOUNTS.positions[0], weight: 100 }, { ...INVEST_TWO_ACCOUNTS.positions[1], ...FAKE_POSITION, currency: 'USD', evaluationAmountKrw: null, weight: 0 }],
  brokerAssets: [{ ...INVEST_TWO_ACCOUNTS.brokerAssets[0], weight: 100 }],
};
const investDashboard = (data) => [
  { match: /\/api\/v1\/invest\/dashboard$/, method: 'GET', data },
  { match: /\/api\/v1\/invest\/dashboard\/stream$/, method: 'GET', respond: (route) => route.fulfill({ status: 200, contentType: 'text/event-stream', body: `event: dashboard\ndata: ${JSON.stringify(data)}\n\n` }) },
];
/* 화면보다 긴 목록에서 상세를 열고 닫는 장면. 아래쪽 종목을 눌러야 스크롤 자리를 볼 수 있다 */
const INVEST_MANY = {
  ...INVEST_TWO_ACCOUNTS,
  positions: Array.from({ length: 20 }, (_, i) => ({ ...INVEST_TWO_ACCOUNTS.positions[0], stockCode: String(100001 + i), stockName: `지어낸종목 ${i + 1}`, evaluationAmount: 400000 - i, evaluationAmountKrw: 400000 - i, weight: 5 })),
};
const INVEST_DETAIL_FULFILL = [
  ...investDashboard(INVEST_MANY),
  { match: /\/stocks\/search$/, method: 'GET', data: [{ stockCode: '200001', nameKr: '지어낸검색', nameEn: null, country: 'KR', market: 'KOSPI' }] },
  { match: /\/stocks\/[^/]+\/(chart|price|detail)$/, method: 'GET', data: null },
];
/* 스트림은 붙지 못하고 한 번 조회만 답한다. 화면은 "다시 연결" 안내를 띄운 채 마지막 값을 보인다 */
const INVEST_STREAM_LOST = [
  { match: /\/api\/v1\/invest\/dashboard$/, method: 'GET', data: INVEST_TWO_ACCOUNTS },
  { match: /\/api\/v1\/invest\/dashboard\/stream$/, method: 'GET', status: 503, problem: { code: 'COMMON503', detail: '지어낸 연결 오류입니다.' } },
];
/*
 * 시세가 흐르는 화면. route.fulfill 은 응답을 열어 둘 수 없으므로, 문서에 fetch 를 바꾸는 글을 넣어 스트림만 열린 채로 지어낸다.
 * css 는 글자를 키우는 데 쓴다. late 는 연결은 살아 있는데 대시보드가 더 오지 않는 화면이다: 60초를 기다리지 않게
 * 화면이 연결을 5초마다 살피는 것(streamStatus.js 의 IDLE_TICK_MS)을 빨리 돌리고 그만큼 시계(Date.now)를 앞으로 옮긴다
 */
const INVEST_LIVE = {
  ...INVEST_TWO_ACCOUNTS, realtime: true, marketState: { KR: { state: 'OPEN', nextOpen: null }, US: { state: 'CLOSED', nextOpen: null } },
  positions: INVEST_TWO_ACCOUNTS.positions.map((p) => ({ ...p, priceReadAt: 1000 })),
};
const INVEST_LIVE_QUOTE = { stockCode: '000001', currentPrice: 82100, change: null, changeRate: null, currency: 'KRW', time: '', receivedAt: 2000 };
const openInvestStream = (dashboard, quote, late) => {
  const plainFetch = window.fetch.bind(window);
  if (late) {
    const [now, setTimer] = [Date.now, window.setTimeout.bind(window)];
    let skipped = 0;
    Date.now = () => now() + skipped;
    window.setTimeout = (run, ms, ...rest) => (ms === 5000 && skipped < 65000 ? setTimer(() => { skipped += 5000; run(); }, 50) : setTimer(run, ms, ...rest));
  }
  window.fetch = (input, init) => {
    if (!String(input?.url ?? input).includes('/api/v1/invest/dashboard/stream')) return plainFetch(input, init);
    const body = new ReadableStream({
      start(controller) {
        const send = (event, data) => controller.enqueue(new TextEncoder().encode(`event: ${event}\ndata: ${JSON.stringify(data)}\n\n`));
        send('dashboard', dashboard);
        if (quote) send('quote', quote);
        if (late) setInterval(() => { if (!init?.signal?.aborted) send('beat', {}); }, 20);
        init?.signal?.addEventListener('abort', () => controller.error(new DOMException('aborted', 'AbortError')));
      },
    });
    return Promise.resolve(new Response(body, { status: 200, headers: { 'Content-Type': 'text/event-stream' } }));
  };
};
/* quoted 면 시세가 하나 온다. 늦은 화면에서는 보통 오지 않는다 */
const investLive = (css = '', late = false, dashboard = INVEST_LIVE, quoted = !late) => [
  {
    match: /^\/$/, method: 'GET',
    respond: async (route) => {
      const html = await (await route.fetch()).text();
      const head = `<head><style>${css}</style><script>(${openInvestStream})(${JSON.stringify(dashboard)}, ${JSON.stringify(quoted ? INVEST_LIVE_QUOTE : null)}, ${late});</script>`;
      return route.fulfill({ status: 200, contentType: 'text/html; charset=utf-8', body: html.replace('<head>', () => head) });
    },
  },
  { match: /\/api\/v1\/invest\/dashboard$/, method: 'GET', data: dashboard },
];
/* 배당, 거래내역, 지수, 장 마감(T-76g)의 지어낸 응답. 종목·금액·날짜는 실제가 아니다 */
const INVEST_INDICATORS = {
  match: /\/api\/v1\/invest\/market\/indicators$/, method: 'GET',
  data: [
    { code: 'FAKE1', name: '지어낸 지수', value: 2712.34, change: 12.3, changeRate: 0.46, asOf: '2026-01-05T06:30:00Z' },
    { code: 'FAKE2', name: '지어낸 해외 지수', value: 18345.67, change: -120.5, changeRate: -0.65, asOf: '2026-01-05T06:30:00Z' },
    { code: 'FAKE3', name: '원/달러', value: 1380, change: null, changeRate: null, asOf: '2026-01-05T06:30:00Z' },
  ],
};
const hoursLater = (hours) => new Date(Date.now() + hours * 3600000).toISOString();
const INVEST_CLOSED = { ...INVEST_LIVE, realtime: false, marketState: { KR: { state: 'CLOSED', nextOpen: hoursLater(30) }, US: { state: 'CLOSED', nextOpen: hoursLater(44) } } };
const INVEST_WITH_DIVIDEND = {
  ...INVEST_TWO_ACCOUNTS,
  positions: [
    { ...INVEST_TWO_ACCOUNTS.positions[0], dividendPerShare: 1440, annualDividend: 144000, annualDividendKrw: 144000 },
    { ...INVEST_TWO_ACCOUNTS.positions[1], dividendPerShare: null, annualDividend: null, annualDividendKrw: null },
  ],
};
const investJson = (route, data) => route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data }) });
const dividendSum = (krw, usd) => {
  const currencies = [['KRW', krw, 1], ['USD', usd, 1380]].filter(([, gross]) => gross > 0)
    .map(([currency, gross]) => ({ currency, grossAmount: gross, taxAmount: gross * 0.15, netAmount: gross * 0.85, count: 1 }));
  const won = krw + usd * 1380;
  return { currencies, grossKrw: won, taxKrw: won * 0.15, netKrw: won * 0.85 };
};
const investDividends = (paid) => [
  ...investDashboard(INVEST_WITH_DIVIDEND), INVEST_INDICATORS,
  {
    match: /\/api\/v1\/invest\/dividends\/summary$/, method: 'GET',
    respond: (route) => investJson(route, {
      year: Number(new URL(route.request().url()).searchParams.get('year')), total: paid ? dividendSum(3600000, 24) : dividendSum(0, 0),
      months: Array.from({ length: 12 }, (_, i) => ({ month: i + 1, ...dividendSum(paid && i % 3 === 1 ? 1200000 * (i < 9 ? 1 : 0) : 0, paid && i === 5 ? 24 : 0) })),
      stocks: paid ? [{ stockCode: '000001', stockName: '지어낸전자', ...dividendSum(3600000, 0) }, { stockCode: 'FAKE', stockName: 'Made Up Holdings International Incorporated', ...dividendSum(0, 24) }] : [],
      usdKrwRate: 1380, fxBasis: 'CURRENT', fxNote: '해외 배당은 받은 날이 아니라 지금 환율로 바꾼 금액이에요.', fxMissing: false, collectedAt: null, collecting: false, collectFailed: false,
    }),
  },
];
const FAKE_TRADE = { tradeDate: '2026-01-05', currency: 'KRW', stockCode: '000001', stockName: '지어낸전자', brokerCode: 'TOSS', accountNickname: '지어낸 일반', settled: true, cancelled: false };
const FAKE_CASH = { ...FAKE_TRADE, stockCode: null, stockName: null, tradeType: null };
const FAKE_TRANSACTIONS = [
  { ...FAKE_TRADE, type: 'BUY', tradeType: 'BUY', quantity: 0, quantityExact: '0.00000001', price: 82000, amount: 1, transactionTime: '2026-01-05T01:12:00Z' },
  { ...FAKE_TRADE, type: 'SELL', tradeType: 'SELL', quantity: 3, quantityExact: '3', price: null, amount: null, settled: false },
  { ...FAKE_TRADE, type: 'DIVIDEND', tradeType: null, flow: 'IN', amount: 36000, netAmount: 30600 },
  { ...FAKE_TRADE, type: 'DIVIDEND', tradeType: null, flow: 'IN', amount: 36000, netAmount: 30600 },
  { ...FAKE_CASH, type: 'EXCHANGE', flow: 'IN', currency: 'USD', amount: 100, exchangeRate: 1380.5, transactionTime: '2026-01-04T23:05:00Z' },
  { ...FAKE_CASH, type: 'EXCHANGE', flow: 'OUT', amount: 138050, exchangeRate: 1380.5, transactionTime: '2026-01-04T23:05:00Z' },
  { ...FAKE_CASH, type: 'DEPOSIT', flow: 'IN', amount: 500000 },
  { ...FAKE_CASH, type: 'WITHDRAWAL', flow: 'IN', amount: 20000, cancelled: true },
];
const FAKE_MORE_TRANSACTIONS = [
  { ...FAKE_TRADE, type: 'TRANSFER_IN', tradeType: null, flow: 'IN', tradeDate: '2025-12-30', quantityExact: '2.5', price: null, amount: null },
  { ...FAKE_CASH, type: 'INTEREST', flow: 'IN', tradeDate: '2025-12-29', amount: 12 },
];
const INVEST_TRANSACTIONS = [
  ...investDashboard(INVEST_TWO_ACCOUNTS),
  {
    match: /\/api\/v1\/invest\/transactions$/, method: 'GET',
    respond: (route) => {
      const asked = new URL(route.request().url()).searchParams;
      if (asked.has('cursor')) return investJson(route, { transactions: FAKE_MORE_TRANSACTIONS, nextCursor: null, hasNext: false });
      const types = asked.get('types')?.split(',');
      if (types) return investJson(route, { transactions: FAKE_TRANSACTIONS.filter((t) => types.includes(t.type)), nextCursor: null, hasNext: false });
      return investJson(route, { transactions: FAKE_TRANSACTIONS, nextCursor: 'next', hasNext: true });
    },
  },
];
/*
 * 계좌 둘 중 하나를 읽지 못한 목록. heals 면 처음 물은 뒤 1초가 지난 요청부터 둘 다 읽힌다. 개발 모드의 화면은 처음에
 * 두 번 묻고 앞의 것을 버리므로(StrictMode) 몇 번째 요청인지로는 가르지 못한다
 */
const firstAskedAt = new WeakMap(); /* page → 시각 */
const investTransactionsPartly = (heals) => [
  ...investDashboard(INVEST_TWO_ACCOUNTS),
  {
    match: /\/api\/v1\/invest\/transactions$/, method: 'GET',
    respond: (route) => {
      const page = pageOf(route);
      if (!firstAskedAt.has(page)) firstAskedAt.set(page, Date.now());
      const healed = heals && Date.now() - firstAskedAt.get(page) > 1000;
      const failedBrokers = [{ keyId: 'K2', accountNickname: '지어낸 둘째 계좌', brokerCode: 'TOSS', reason: 'API_FAILED', message: '지어낸 까닭으로 이 계좌를 불러오지 못했습니다.' }];
      return investJson(route, { transactions: healed ? FAKE_TRANSACTIONS : FAKE_TRANSACTIONS.slice(0, 3), nextCursor: null, hasNext: false, failedBrokers: healed ? [] : failedBrokers });
    },
  },
];
/* 문서에 글자를 키우는 css 를 넣는다 */
const LARGE_TEXT_PAGE = {
  match: /^\/$/, method: 'GET',
  respond: async (route) => route.fulfill({ status: 200, contentType: 'text/html; charset=utf-8', body: (await (await route.fetch()).text()).replace('<head>', `<head><style>${LARGE_TEXT}</style>`) }),
};
const investDividendDetail = (collectFailed) => [
  ...investDashboard(INVEST_WITH_DIVIDEND),
  { match: /\/stocks\/[^/]+\/(chart|price)$/, method: 'GET', data: null },
  {
    match: /\/stocks\/[^/]+\/detail$/, method: 'GET',
    data: { stockCode: '000001', stockName: '지어낸전자', country: 'KR', market: 'KOSPI', currency: 'KRW', currentPrice: 82056, openPrice: 81000, highPrice: 1282500, lowPrice: 1080900, prevClosePrice: 81500, volume: 12345678, tradingAmount: 1234567890123, per: 12.3, pbr: 1.2, eps: 106671, bps: 68380, marketCap: 489000000000000, dividendPerShare: 1440, dividendYield: 1.75, warnings: [{ code: 'FAKE', name: '지어낸 투자주의' }] },
  },
  {
    match: /\/api\/v1\/invest\/dividends$/, method: 'GET',
    data: {
      dividends: Array.from({ length: 6 }, (_, i) => ({ id: `FAKE-DIVIDEND-${i}`, payDate: `2025-0${9 - i}-15`, stockCode: '000001', stockName: '지어낸전자', currency: 'KRW', grossAmount: 36000, taxAmount: 5400, netAmount: 30600, cancelled: i === 1, keyId: 'K1' })),
      nextCursor: null, hasNext: false, collecting: false, collectFailed,
    },
  },
];
/* 상세를 연 뒤에 오는 대시보드에는 그 종목이 없다. 스트림은 닫힐 때마다 다시 붙으므로 다음 회차에 바뀐다 */
const openedDetail = new WeakSet(); /* page */
const INVEST_DETAIL_GONE = [
  ...investDashboard(INVEST_TWO_ACCOUNTS),
  {
    match: /\/api\/v1\/invest\/dashboard\/stream$/, method: 'GET',
    respond: (route) => {
      const data = openedDetail.has(pageOf(route)) ? { ...INVEST_TWO_ACCOUNTS, positions: INVEST_TWO_ACCOUNTS.positions.slice(1) } : INVEST_TWO_ACCOUNTS;
      return route.fulfill({ status: 200, contentType: 'text/event-stream', body: `event: dashboard\ndata: ${JSON.stringify(data)}\n\n` });
    },
  },
  { match: /\/stocks\/[^/]+\/(chart|price|detail)$/, method: 'GET', respond: (route) => { openedDetail.add(pageOf(route)); return investJson(route, null); } },
];
const INVEST_MANUAL_DIVIDEND = [
  ...investDashboard(INVEST_TWO_ACCOUNTS),
  {
    match: /\/api\/v1\/invest\/manual-holdings$/, method: 'GET',
    data: [{ id: 'FAKE-ROW', accountLabel: '지어낸 연금', stockCode: 'FAKE', stockName: 'Made Up Holdings', market: 'NASDAQ', currency: 'USD', quantity: 12.5, quantityText: '12.5', avgPrice: 272.5, avgPriceText: '272.5', dividendPerShare: 1.25, dividendPerShareText: '1.25', memo: null }],
  },
];
/* 없어진 "배당 계획"의 값이 이 브라우저에 남아 있고 서버에는 배당금이 없다. 사용자 id를 모르므로 그 키를 읽을 때 지어낸 값을 준다 */
const OLD_DIVIDEND_LEFT = `<script>{
  const { getItem } = Storage.prototype;
  Storage.prototype.getItem = function (key) {
    return String(key).startsWith('investDividend:') ? '{"FAKE_MANUAL:지어낸 연금":{"dps":"0.35","frequency":"QUARTERLY"}}' : getItem.call(this, key);
  };
}</script>`;
const investOldDividend = (css = '') => [
  { ...LARGE_TEXT_PAGE, respond: async (route) => route.fulfill({ status: 200, contentType: 'text/html; charset=utf-8', body: (await (await route.fetch()).text()).replace('<head>', `<head><style>${css}</style>${OLD_DIVIDEND_LEFT}`) }) },
  ...INVEST_MANUAL_DIVIDEND.slice(0, -1),
  { ...INVEST_MANUAL_DIVIDEND.at(-1), data: INVEST_MANUAL_DIVIDEND.at(-1).data.map((row) => ({ ...row, dividendPerShare: null, dividendPerShareText: null })) },
];
const OPEN_MANUAL_ROW = [{ css: '.header-more-btn' }, { click: '보유 종목 직접 입력' }, { css: '[aria-label="Made Up Holdings 고치기"]' }, { focus: '.dlg-input' }];
/* 폭 320, 글자 200%에서는 공통 머리말이 넘쳐 "더보기"가 누를 수 없는 자리에 있다. 키보드로 열고, 안내 바로 아래 칸까지 내린다 */
const OPEN_MANUAL_ROW_BY_KEY = [
  { focus: '.header-more-btn' }, { press: 'Enter' }, { focus: '[data-tour="manual-holdings"]' }, { press: 'Enter' },
  { css: '[aria-label="Made Up Holdings 고치기"]' }, { focus: '.dlg-textarea' },
];
const OLD_DIVIDEND_TEXT = '예전에 이 브라우저에 적은 배당금은 한 해 1.4 USD예요';
const investTab = (name) => ({ css: `.tab:has-text("${name}")` });
const FOREIGN_ONLY = { css: '.filter-bar .filter-chip:has-text("해외")' };
const FILTER_SCOPE_TEXT = '위의 시장·계좌 고르기는 보유 종목에만 적용돼요';
const OPEN_FIRST_HOLDING = { css: '.holding-open[data-position-key="K1|KRW|000001"]' };
const LARGE_TEXT = 'html { font-size: 200% !important; }';
/* 머리말의 늦음 글에 마지막으로 받은 시각이 함께 보인다 */
const LATE_TIME_SHOWN = [{ focus: '.sse-late .sse-late-time:visible' }];
const LOW_HOLDING = '.holding-open[data-position-key="K1|KRW|100018"]';
const HOLDINGS_SORT = '.holdings-sort select';
const STOCK_SEARCH = '[data-tour="stock-search"]';
const DETAIL_NAME = '.stock-page-stock-name';
const PICK_FIRST_PLACE = [{ click: '네이버에서 찾기' }, { wait: 500 }, { css: '.place-result' }, { wait: 300 }];
const PLACE_NAME = 'input[id$="placeName"]';
/* 예전에 직접 넣어 저장한 장소(T-40do 전). 좌표가 없다 */
const OLD_PLACE = { name: '가상 옛 국수집', category: '', address: '', roadAddress: '지어낸시 지어낸구 지어낸로 12, 2층', mapx: '', mapy: '', link: '' };
const withOldPlace = (review) => ({ ...review, place: OLD_PLACE });
const OLD_PLACE_CARD = { css: `.place-card:has-text("${OLD_PLACE.name}"):has-text("${OLD_PLACE.roadAddress}"):has-text("직접 넣음")`, shown: true };

/*
 * vlog(T-128b). 주제·장소·주소는 지어낸 값이다. 만들기는 실제 서비스로 보내 받아 주는지 본다. 간 곳의 칸은 목록 안의 자리로 찾는다
 */
const VLOG_TOPIC = '지어낸 비 오는 날 산책';
const OPEN_VLOG = `.review-link:has-text("${VLOG_TOPIC}")`;
const NEW_VLOG = [{ click: '새 리뷰' }, { wait: 400 }, { css: '.post-type [role="radio"]:has-text("vlog")' }, { wait: 300 }];
const inPlace = (n, css) => `.place-list > li:nth-child(${n}) ${css}`;
/* 간 곳을 하나 더해 주소로 찾고, 첫 결과를 고른 뒤 이름을 적는다. 이어서 Enter를 누르면 카드가 된다. 장면에 PLACES_FULFILL이 있어야 한다 */
const FIND_VLOG_PLACE = (n) => [
  { click: '+ 장소 더하기' }, { wait: 200 }, { fill: [inPlace(n, PLACE_QUERY), '지어낸로 1'] }, { press: 'Enter' }, { wait: 500 }, { press: 'Enter' }, { wait: 300 },
];
const ADD_PLACE = (n, name) => [...FIND_VLOG_PLACE(n), { fill: [inPlace(n, PLACE_NAME), name] }];
const VLOG_FIND_ADDRESS = [...NEW_VLOG, ...FIND_VLOG_PLACE(1)];
const VLOG_BASICS = [
  { fill: ['input[required]', '지어낸 새 vlog 주제'] }, { fill: ['input[aria-label="그날 있었던 일 1번째 줄"]', '지어낸 우산 하나로 둘이 걸었다'] }, { css: '.concept-card' },
];
const TYPE_RADIO = (label) => `.post-type [role="radio"]:has-text("${label}")`;
const FAKE_VLOG_DRAFT = {
  ...FAKE_DRAFT,
  title: '지어낸 vlog 제목',
  blocks: [
    FAKE_DRAFT.blocks[0],
    { type: 'text', html: '<p>지어낸 첫 곳 이야기예요.</p>' },
    { type: 'place', name: '가상 책방', address: '지어낸시 지어낸로 1', link: 'https://example.com/fake-book', mapx: '1270000000', mapy: '375000000' },
    { type: 'image', file: '01_vlog-a.png' },
    { type: 'text', html: '<p>지어낸 둘째 곳 이야기예요.</p>' },
    { type: 'place', name: '가상 카페', address: '지어낸시 지어낸로 2', link: '', mapx: '', mapy: '' },
    { type: 'image', file: '02_vlog-b.png' },
    { type: 'place', name: '가상 공원', address: '지어낸시 지어낸로 3', link: '', mapx: '', mapy: '' },
  ],
  editorReport: {
    ...FAKE_DRAFT.editorReport, checks: [], remaining: [], missingMenus: [],
    plan: { slots: [{ kind: '메뉴판', shape: 'image', files: ['01_vlog-a.png'] }, { kind: '음식', shape: 'image', files: ['02_vlog-b.png'] }], unused: [], menuBoard: [], menuBoardNote: '', fixes: [] },
  },
};
const OPEN_VLOG_DRAFT = [{ css: OPEN_VLOG }, { click: '1번째 초안' }, { wait: 800 }];

/* 직접 넣은 장소가 있는 확정 리뷰(읽기 전용): 카드와 "직접 넣음"만 보이고 고치기·지우기는 없다 */
const OLD_PLACE_LOCKED_FULFILL = [{
  match: /\/api\/v1\/yuunnmy\/review\/reviews\/[^/]+$/, method: 'GET',
  respond: async (route) => {
    const res = await route.fetch();
    const json = await res.json();
    return route.fulfill({ response: res, json: { ...json, data: { ...withOldPlace(json.data), status: 'CONFIRMED' } } });
  },
}];
const MENU_NAME = (n) => `input[aria-label="메뉴 ${n}번째 줄 이름"]`;
/* 장소 둘로 저장한 vlog에서 하나를 지우고 저장하지 않은 채 맛집 리뷰로 바꿔 저장한다 */
const VLOG_REFUSED = [
  ...NEW_VLOG, ...VLOG_BASICS, ...ADD_PLACE(1, '가상 책방'), ...ADD_PLACE(2, '가상 카페'), { click: '저장' }, { wait: 1200 },
  { css: 'button[aria-label="1번째 장소 가상 책방 지우기"]' }, { wait: 200 }, { css: TYPE_RADIO('맛집 리뷰') }, { wait: 200 }, { fill: [MENU_NAME(1), '가상 국수'] }, { click: '저장' }, { wait: 800 },
];
/* 맛집 리뷰에서 주소로 찾아 첫 결과를 고른다 */
const STORE_PLACE = [{ fill: [PLACE_QUERY, '지어낸로 1'] }, { press: 'Enter' }, { wait: 500 }, { press: 'Enter' }, { wait: 300 }];
const DROPPED_LINE = '맛집 리뷰로 저장하면 사라져요.';
/* 장소 한 곳인 새 맛집 리뷰를 만든 뒤 vlog에서 두 곳을 더하고 돌아온다. 바뀐 것 없음 → 저장 실패 → 저장 성공 차례로 저장한다 */
const REVIEW_DROP_SAVE = [
  { click: '새 리뷰' }, { wait: 400 }, { fill: ['input[required]', '지어낸 새 국수집'] }, { fill: [MENU_NAME(1), '가상 국수'] }, { fill: ['input[aria-label="포인트 1번째 줄"]', '지어낸 국물이 따뜻했다'] }, { css: '.concept-card' },
  ...STORE_PLACE, { click: '저장' }, { wait: 1200 },
  { css: TYPE_RADIO('vlog') }, { wait: 200 }, ...ADD_PLACE(2, '가상 카페'), { press: 'Enter' }, { wait: 200 }, ...ADD_PLACE(3, '가상 공원'), { press: 'Enter' }, { wait: 200 },
  { css: TYPE_RADIO('맛집 리뷰') }, { wait: 200 }, { css: '.place-notice:has-text("다른 장소 2곳은 맛집 리뷰로 저장하면 사라져요.")' },
  { click: '저장' }, { wait: 500 }, { css: '.saved:has-text("바뀐 것이 없어요.")' }, { css: TYPE_RADIO('vlog') }, { wait: 200 }, { css: 'text=3/10곳' }, { css: TYPE_RADIO('맛집 리뷰') }, { wait: 200 },
  { fill: ['.store-more input >> nth=0', '지어낸 분류'] }, { click: '저장' }, { wait: 800 }, { css: TYPE_RADIO('vlog') }, { wait: 200 }, { css: 'text=3/10곳' }, { css: TYPE_RADIO('맛집 리뷰') }, { wait: 200 },
  { click: '저장' }, { wait: 800 }, { css: '.saved:has-text("저장했어요.")' }, { css: TYPE_RADIO('vlog') }, { wait: 200 },
];
/* 첫 PATCH만 실패시킨다 */
const FIRST_SAVE_FAILS = [{ match: /\/reviews\/[^/]+$/, method: 'PATCH', respond: (route, calls) => (calls === 1
  ? route.fulfill({ status: 500, contentType: 'application/problem+json', body: JSON.stringify({ status: 500, code: 'COMMON500' }) })
  : route.fallback()) }];
/* 간 곳 셋을 넣은 vlog에서 맛집 리뷰로 바꿔 첫 곳을 지우면 다음 곳이 올라오고 알린다(T-128c) */
const VLOG_THREE_TO_REVIEW = [
  ...NEW_VLOG, ...ADD_PLACE(1, '가상 책방'), { press: 'Enter' }, { wait: 200 }, ...ADD_PLACE(2, '가상 카페'), { press: 'Enter' }, { wait: 200 },
  ...ADD_PLACE(3, '가상 공원'), { press: 'Enter' }, { wait: 200 }, { css: TYPE_RADIO('맛집 리뷰') }, { wait: 200 },
];
/* 화면에 보이는 장소 안내 줄. 같은 글을 읽는 숨은 알림 칸(role="status")은 세지 않는다 */
const PLACE_NOTICE = (text) => ({ css: `.place-notice:has-text("${text}")` });
const BAR_WARNING = (text) => ({ css: `.action-bar .notice-warning:has-text("${text}")` });
const UNPICKED_LINE = '고르지 않은 검색어는 저장되지 않아요.';
const LOADED_LINE = '다른 곳에서 바뀐 장소를 불러왔어요.';
const CLASH_LINE = '다른 곳에서도 이 글이 바뀌었어요';
/* 맨 위 카드의 겹친 안내(T-128g) */
const CLASH_NOTICE = (fields) => ({ css: `.clash-notice .notice-text:has-text("${CLASH_LINE}(${fields}). 저장하면 이 화면의 내용으로 바뀌어요.")` });
const REFUSED_LINE = 'vlog인 채로 장소를 한 곳으로 줄여 저장한 뒤 바꿔 주세요.';
const VLOG_TO_REVIEW = [{ css: TYPE_RADIO('맛집 리뷰') }, { wait: 200 }, { fill: [MENU_NAME(1), '가상 국수'] }];
/*
 * 다른 탭에서 저장된 vlog가 바뀐 것처럼 답한다(T-128d). 화면이 아직 vlog면 before, 맛집 리뷰로 바꾼 뒤에 읽으면 그때부터 after 로 리뷰를 고쳐 준다.
 * 읽은 횟수는 StrictMode에서 달라지므로 세지 않고 화면에서 고른 종류를 본다. 시드 리뷰는 다른 장면도 쓰니 savePatch 면 저장도 지어내 답한다.
 * savePatch 가 'vlog' 면 종류를 바꾸는 저장은 실제 서비스로 보내고(409), vlog 인 채 하는 저장만 지어낸다. 창마다 따로 기억한다
 */
const vlogChangedElsewhere = ({ before = (r) => r, after = (r) => r, savePatch = false }) => {
  const tabs = new WeakMap();
  const tabOf = (route) => {
    const page = route.request().frame().page();
    if (!tabs.has(page)) tabs.set(page, { last: null, turned: false, saved: false });
    return tabs.get(page);
  };
  return [
    {
      match: /\/api\/v1\/yuunnmy\/review\/reviews\/[^/]+$/, method: 'GET',
      respond: async (route) => {
        const tab = tabOf(route);
        tab.turned ||= await route.request().frame().locator(`${TYPE_RADIO('맛집 리뷰')}[aria-checked="true"]`).count() > 0;
        const res = await route.fetch();
        const json = await res.json();
        if (!tab.saved) tab.last = (tab.turned ? after : before)(json.data);
        return route.fulfill({ response: res, json: { ...json, data: tab.last } });
      },
    },
    ...(savePatch ? [{
      match: /\/api\/v1\/yuunnmy\/review\/reviews\/[^/]+$/, method: 'PATCH',
      respond: (route) => {
        const body = route.request().postDataJSON();
        if (savePatch === 'vlog' && body.postType) return route.fallback();
        const tab = tabOf(route);
        const next = { ...tab.last, ...body };
        tab.last = { ...next, ...(next.postType === 'VLOG' ? { place: null } : { places: null }) };
        tab.saved = true;
        return route.fulfill({ json: { success: true, data: tab.last } });
      },
    }] : []),
  ];
};
const firstPlaceOnly = (review) => ({ ...review, places: review.places.slice(0, 1) });
/* 세 곳이 저장된 vlog를 맛집 리뷰로 바꿔 저장한다. 다시 읽으니 한 곳이라, 보내지 않고 화면의 장소를 그 한 곳으로 맞춘 뒤 알린다 */
const SAVE_AFTER_SHRUNK = [
  { css: OPEN_VLOG }, { wait: 800 }, { css: inPlace(3, '.place-card') }, ...VLOG_TO_REVIEW, PLACE_NOTICE(REFUSED_LINE), { click: '저장' }, { wait: 800 },
  BAR_WARNING('아직 저장하지 않았어요. 장소 칸의 안내를 보고 다시 눌러 주세요.'), PLACE_NOTICE(LOADED_LINE),
];
/* 한 곳이던 vlog를 맛집 리뷰로 바꿔 저장했더니 다른 탭이 세 곳으로 늘려 둔 뒤라 거절된다(409 REVIEW047, 실제 서비스). 안내대로 vlog로 돌아간다 */
const GROWN_THEN_BACK = (notice) => [
  ...VLOG_TO_REVIEW, { click: '저장' }, { wait: 800 }, BAR_WARNING('저장하지 않았어요. 장소 칸의 안내를 확인해 주세요.'), PLACE_NOTICE(REFUSED_LINE), notice,
  { css: TYPE_RADIO('vlog') }, { wait: 200 }, notice,
];
/* 그 사이 이 화면에서도 장소를 하나 더했다 */
const GROWN_CLASH = [
  { css: OPEN_VLOG }, { wait: 800 }, { css: 'text=1/10곳' }, ...ADD_PLACE(2, '가상 빵집'), { press: 'Enter' }, { wait: 200 },
  ...GROWN_THEN_BACK(CLASH_NOTICE('장소')), { css: `${inPlace(2, '.place-card')}:has-text("가상 빵집")` }, { css: 'text=2/10곳' },
];
/*
 * 사진을 지운 뒤 다시 읽으니 다른 탭이 장소를 한 곳으로 줄여 두었다(T-128g). 이 화면에서도 장소를 하나 지운 뒤라 겹친다.
 * 시드 글은 다른 장면도 쓰니 사진 지우기와 저장도 지어내 답한다. 창마다 따로 기억한다
 */
const photoDeletedElsewhereChanged = () => {
  const changed = new WeakSet();
  const [read, patch] = vlogChangedElsewhere({ savePatch: true });
  return [
    { match: /\/reviews\/[^/]+\/photos\/[^/]+$/, method: 'DELETE', respond: (route) => { changed.add(route.request().frame().page()); return route.fulfill({ json: { success: true, data: null } }); } },
    {
      ...read,
      respond: async (route) => {
        if (!changed.has(route.request().frame().page())) return read.respond(route);
        const res = await route.fetch();
        const json = await res.json();
        return route.fulfill({ response: res, json: { ...json, data: { ...firstPlaceOnly(json.data), photos: json.data.photos.slice(1) } } });
      },
    },
    patch,
  ];
};
const PHOTO_CLASH_HELD = [
  { css: OPEN_VLOG }, { wait: 800 }, { css: 'button[aria-label="3번째 장소 가상 공원 지우기"]' }, { wait: 200 }, { css: 'button[aria-label="1번째 사진 지우기"]' }, { wait: 200 }, { css: '.btn-danger:text-is("지우기")' }, { wait: 800 },
  { css: 'text=2/10곳' }, { click: '저장' }, { wait: 500 }, BAR_WARNING('아직 저장하지 않았어요. 위쪽 안내를 보고 다시 눌러 주세요.'), CLASH_NOTICE('장소'),
];
/* 저장 답이 1.5초 늦게 온다. 그 사이에 고친 추가 요청은 남고, 초안은 시작하지 않는다(T-128g). 초안 요청이 나가면 막아서 실패 안내가 뜬다 */
const slowSave = () => {
  const [read, patch] = vlogChangedElsewhere({ savePatch: true });
  return [read, { ...patch, respond: async (route) => { await new Promise((r) => { setTimeout(r, 1500); }); return patch.respond(route); } },
    { match: /\/reviews\/[^/]+\/drafts$/, method: 'POST', status: 500, problem: { code: 'COMMON500', detail: '지어낸 실패' } }];
};
const EXTRA_REQUEST = 'textarea[id$="extraRequest"]';
const SAVE_LATE = (button, says) => [
  { css: OPEN_VLOG }, { wait: 800 }, { fill: ['input[aria-label="그날 있었던 일 1번째 줄"]', '지어낸 보낸 일'] }, { click: button }, { wait: 300 }, { fill: [EXTRA_REQUEST, '지어낸 늦은 부탁'] }, { wait: 2000 },
  { css: `.saved:has-text("${says}")` }, { valueIs: [EXTRA_REQUEST, '지어낸 늦은 부탁'] }, { valueIs: ['input[aria-label="그날 있었던 일 1번째 줄"]', '지어낸 보낸 일'] },
];
/*
 * 저장, 사진, 초안이 엇갈리는 장면(T-128i). 시드 글을 처음 한 번 읽고 그 뒤의 저장, 사진, 초안은 창마다 지어내 기억한다. 답은 요청이 닿은 때의 값이다.
 *   saveMs, uploadMs  저장 답과 사진 올리기 답이 늦는 시간. 저장 답에는 실제 서비스처럼 그때의 사진 목록이 들어 있다
 *   lostSaves         처음 몇 번의 저장은 저장하고 답을 끊는다. theirs 는 그 직후 다른 탭이 저장한 값
 *   refusedSaves      저장하지 않고 400 으로 거절할 저장의 차례(1부터). 그 직후에도 theirs 가 저장된다
 *   start             처음 읽은 리뷰를 고치는 함수(협찬, 사진 분석처럼 시드에 없는 값)
 *   draftMs           초안 시작 답이 늦는 시간. 답에는 요청이 닿은 때의 사진 목록이 들어 있다
 *   slowRead          사진을 지운 뒤 처음 읽는 답이 늦는 시간. 지우기 전의 목록을 준다
 *   draftNeeds        초안을 시작하거나 의견을 보낼 때 저장돼 있어야 하는 값(함수면 그 값을 받아 맞는지 답한다). 다르거나 두 번째 시작이면 실패로 답해 실패 안내가 뜬다
 *   photoMs           사진에서 바꾼 것이 저장되기까지 걸리는 시간(T-128j). 칸 이름(caption, kind, menu, use)과 order, delete 마다. 저장한 바로 뒤에 답한다
 *   refusedPhotos     photoMs 뒤에 저장하지 않고 한 번 거절할 것의 이름
 *   saveHangs         저장은 하고 그 답은 주지 않는다(T-128k). 그 뒤에 온 읽기는 readsAfter 를 따른다
 *   refusal           초안을 거절하는 답(T-128k). 없으면 500. started 면 거절하면서도 서버는 만드는 중이다(이미 만들고 있다는 409)
 *   startMs           초안 요청이 닿은 뒤 서버가 시작하거나 거절하기까지의 시간
 *   draftHangs        초안 요청에 답하지 않는다. draftNeeds 가 맞으면 서버는 만드는 중이다
 *   readsAfter        초안 요청의 답이 나간 뒤(draftHangs 면 요청이 닿은 뒤) 온 읽기에 차례로 줄 것. 'error' 는 500, 'hang' 은 답 없음. 다 쓰면 그때의 값을 준다
 *   oldReadMs         사진 저장이 끝난 뒤 초안을 시작하기 전에 온 읽기의 답이 늦는 시간. 그 뒤에 온 읽기보다 늦게 닿게 한다
 *   draftDoneMs       초안을 시작한 뒤 끝날 때까지의 시간. 끝나면 1번째 초안이 생긴다
 */
const fakeSavedReview = ({ saveMs = 0, uploadMs = 0, draftMs = 0, lostSaves = 0, refusedSaves = [], theirs = {}, slowRead = 0, draftNeeds = null, start = () => {}, photoMs = {}, refusedPhotos = [], heldRead = false, refusal = null, draftHangs = false, readsAfter = [], oldReadMs = 0, startMs = 0, draftDoneMs = 0, saveHangs = false } = {}) => {
  const tabs = new WeakMap();
  const tabOf = (route) => {
    const page = route.request().frame().page();
    if (!tabs.has(page)) tabs.set(page, { saved: null, saves: 0, drafts: 0, before: null, refused: new Set(), photoDone: false, drafted: false, held: [], asked: false, reads: 0 });
    return tabs.get(page);
  };
  const delay = (ms) => new Promise((r) => { setTimeout(r, ms); });
  const copy = (value) => JSON.parse(JSON.stringify(value));
  const answer = async (route, value, ms = 0) => {
    const data = copy(value);
    await delay(ms);
    return route.fulfill({ json: { success: true, data } });
  };
  const refuse = (route, { status, code }) => route.fulfill({ status, contentType: 'application/problem+json', body: JSON.stringify({ status, code, detail: '지어낸 실패' }) });
  const photoIdOf = (route) => new URL(route.request().url()).pathname.split('/').pop();
  /* 사진 요청 하나를 기다린 뒤 저장한다. 거절했으면 참 */
  const refusedPhoto = async (route, name) => {
    const { refused } = tabOf(route);
    await delay(photoMs[name] ?? 0);
    tabOf(route).photoDone = true;
    if (!refusedPhotos.includes(name) || refused.has(name)) return false;
    refused.add(name);
    await route.fulfill({ status: 500, contentType: 'application/problem+json', body: JSON.stringify({ status: 500, code: 'COMMON500', detail: '지어낸 거절' }) });
    return true;
  };
  return [
    {
      match: /\/api\/v1\/yuunnmy\/review\/reviews\/[^/]+$/, method: 'GET',
      respond: async (route) => {
        const tab = tabOf(route);
        if (!tab.saved) {
          const { review } = await reviewJson(route);
          if (!tab.saved) {
            start(review);
            tab.saved = review;
          }
        }
        const { before } = tab;
        tab.before = null;
        if (before) return answer(route, before, slowRead);
        const planned = tab.asked ? readsAfter[tab.reads++] : null;
        if (planned === 'hang') return undefined;
        if (planned === 'error') return refuse(route, { status: 500, code: 'COMMON500' });
        if (oldReadMs && tab.photoDone && tab.saved.draftingYn !== 'Y') return answer(route, tab.saved, oldReadMs);
        /* heldRead: 사진 저장이 끝난 뒤 초안 요청의 답이 나가기 전에 온 읽기는 그때의 값을 쥐고 있다가 초안 답 뒤에 준다 */
        if (!heldRead || !tab.photoDone || tab.drafted) return answer(route, tab.saved);
        const old = copy(tab.saved);
        await new Promise((release) => { tab.held.push(release); });
        return answer(route, old);
      },
    },
    {
      match: /\/api\/v1\/yuunnmy\/review\/reviews\/[^/]+$/, method: 'PATCH',
      respond: async (route) => {
        const tab = tabOf(route);
        const body = route.request().postDataJSON();
        tab.saves += 1;
        if (refusedSaves.includes(tab.saves)) {
          Object.assign(tab.saved, theirs);
          return route.fulfill({ status: 400, contentType: 'application/problem+json', body: JSON.stringify({ status: 400, code: 'COMMON400', detail: '지어낸 거절' }) });
        }
        /* 서버처럼 협찬은 한 방식을 저장하면 다른 방식의 칸을 비우고, 글 종류를 바꾸면 사진 분석을 지운다 */
        if ('sponsorCode' in body) tab.saved.sponsorTemplateId = null;
        if (body.sponsorTemplateId) tab.saved.sponsorCode = FAKE_SPONSOR_CODE;
        if (body.postType) {
          Object.assign(tab.saved, { place: null, places: null });
          tab.saved.photos.forEach((p) => Object.assign(p, { analysis: null, analysisAt: null }));
        }
        Object.assign(tab.saved, body);
        if (body.menus) tab.saved.photos.forEach((p) => { if (p.menu && p.menu !== '__none__' && !body.menus.some((m) => m.name === p.menu)) p.menu = null; });
        if (saveHangs) {
          tab.asked = true;
          return undefined;
        }
        if (tab.saves > lostSaves) return answer(route, tab.saved, saveMs);
        Object.assign(tab.saved, theirs);
        return route.abort('connectionreset');
      },
    },
    {
      match: /\/reviews\/[^/]+\/photos$/, method: 'POST',
      respond: async (route) => {
        await delay(uploadMs);
        const { photos } = tabOf(route).saved;
        photos.push({ ...photos[0], photoId: `01JFAKEPHOTO${String(photos.length).padStart(14, '0')}`, caption: null, menu: null, fileName: '03_late.png' });
        return answer(route, photos);
      },
    },
    {
      match: /\/reviews\/[^/]+\/photos\/[^/]+$/, method: 'PATCH',
      respond: async (route) => {
        const body = route.request().postDataJSON();
        const isOrder = photoIdOf(route) === 'order';
        if (await refusedPhoto(route, isOrder ? 'order' : Object.keys(body)[0])) return undefined;
        const { saved } = tabOf(route);
        if (!isOrder) return answer(route, Object.assign(saved.photos.find((p) => p.photoId === photoIdOf(route)), body));
        /* 옮기는 사이 올라온 사진은 맨 뒤에 둔다 */
        const at = (p) => (body.photoIds.includes(p.photoId) ? body.photoIds.indexOf(p.photoId) : saved.photos.length);
        saved.photos = [...saved.photos].sort((a, b) => at(a) - at(b));
        return answer(route, saved.photos);
      },
    },
    {
      match: /\/reviews\/[^/]+\/photos\/[^/]+$/, method: 'DELETE',
      respond: async (route) => {
        if (await refusedPhoto(route, 'delete')) return undefined;
        const tab = tabOf(route);
        if (slowRead) tab.before = copy(tab.saved);
        tab.saved.photos = tab.saved.photos.filter((p) => p.photoId !== photoIdOf(route));
        return answer(route, null);
      },
    },
    {
      match: /\/reviews\/[^/]+\/drafts(\/1\/revise)?$/, method: 'POST',
      respond: async (route) => {
        const tab = tabOf(route);
        tab.drafts += 1;
        const first = tab.drafts === 1;
        await delay(startMs);
        const ready = draftNeeds && first
          && Object.entries(draftNeeds).every(([key, value]) => (typeof value === 'function' ? value(tab.saved[key]) : JSON.stringify(tab.saved[key]) === JSON.stringify(value)));
        /* 쥐고 있던 읽기의 답은 초안 답이 화면에 닿은 뒤에 푼다 */
        const release = () => delay(300).then(() => {
          tab.drafted = true;
          tab.held.splice(0).forEach((go) => go());
        });
        if (ready || refusal?.started) tab.saved.draftingYn = 'Y';
        tab.asked = draftHangs;
        if (draftHangs) return undefined;
        if (!ready) {
          tab.asked = true;
          await refuse(route, refusal ?? { status: 500, code: 'COMMON500' });
          return release();
        }
        if (draftDoneMs) delay(draftDoneMs).then(() => Object.assign(tab.saved, { draftingYn: 'N', latestDraftVersion: 1, status: 'DRAFTED' }));
        const started = copy(tab.saved);
        await delay(draftMs);
        tab.asked = true;
        await answer(route, started);
        return release();
      },
    },
    ...(draftDoneMs ? [{
      match: /\/reviews\/[^/]+\/drafts$/, method: 'GET',
      respond: (route) => route.fulfill({ json: { success: true, data: tabOf(route).saved?.latestDraftVersion ? [{ version: 1, title: '지어낸 새 초안', status: 'DRAFT' }] : [] } }),
    }] : []),
  ];
};
/*
 * 새 리뷰 만들기의 답이 늦는 장면(T-128k). 만든 리뷰와 사진은 창마다 지어내 기억한다.
 *   landMs      만들기 요청이 닿은 뒤 저장되기까지의 시간. answers 가 거짓이면 저장은 하고 답은 주지 않는다
 *   uploadMs    사진 한 장이 올라가는 시간. uploadFails 면 올리지 못한다(T-128l)
 *   needPhotos  초안을 시작할 때 있어야 하는 사진 수. 모자라면 서비스처럼 400 REVIEW021 로 거절한다
 *   lost        처음 온 만들기는 저장하고 답을 끊는다. 같은 requestKey 로 다시 오면 서비스처럼 새로 만들지 않고 그 리뷰를 200 으로 준다(T-128n)
 *   saveFails   PATCH 를 500 으로 거절한다. draft 는 초안 요청에 할 일(없으면 사진 수를 보고 답한다)
 *   서버에 남은 값이 needSaved 와 다르거나 사진이 needPhotos 장이 아니면 초안을 시작하지 않는다
 */
const fakeLateCreate = ({ landMs = 0, answers = true, uploadMs = 0, uploadFails = false, needPhotos = 1, lost = false, saveFails = false, needSaved = {}, draft = null } = {}) => {
  const tabs = new WeakMap();
  const keys = new WeakMap(); /* 만든 리뷰 → 요청 키 */
  const madeIn = (route) => {
    const page = pageOf(route);
    if (!tabs.has(page)) tabs.set(page, []);
    return tabs.get(page);
  };
  const answer = (route, data) => route.fulfill({ json: { success: true, data } });
  const refuse = (route, status, code) => route.fulfill({ status, contentType: 'application/problem+json', body: JSON.stringify({ status, code, detail: '지어낸 거절' }) });
  const one = (route) => madeIn(route).find((r) => route.request().url().includes(r.reviewId));
  return [
    {
      match: /\/api\/v1\/yuunnmy\/review\/reviews$/, method: 'POST',
      respond: async (route) => {
        const made = madeIn(route);
        const { requestKey, ...body } = route.request().postDataJSON();
        await new Promise((r) => { setTimeout(r, landMs); });
        const same = made.find((r) => keys.get(r) === requestKey);
        if (same) return answer(route, same);
        made.unshift(FAKE_LIST_REVIEW(made.length + 1, '', { place: null, places: [], menus: [], conceptName: '지어낸 컨셉', photoCount: 0, ...body, photos: [] }));
        keys.set(made[0], requestKey);
        if (lost && made.length === 1) return route.abort('connectionreset');
        return answers ? answer(route, made[0]) : undefined;
      },
    },
    { match: /\/api\/v1\/yuunnmy\/review\/reviews$/, method: 'GET', respond: (route) => answer(route, madeIn(route)) },
    { match: /\/reviews\/01JFAKELISTREVIEW[^/]+$/, method: 'GET', respond: (route) => answer(route, one(route)) },
    {
      match: /\/reviews\/01JFAKELISTREVIEW[^/]+$/, method: 'PATCH',
      respond: (route) => (saveFails ? refuse(route, 500, 'COMMON500') : answer(route, Object.assign(one(route), route.request().postDataJSON()))),
    },
    { match: /\/reviews\/01JFAKELISTREVIEW[^/]+\/drafts$/, method: 'GET', data: [] },
    {
      match: /\/reviews\/01JFAKELISTREVIEW[^/]+\/drafts$/, method: 'POST',
      respond: (route) => {
        if (draft) return draft(route, refuse);
        const saved = one(route);
        if (saved.photos.length < needPhotos) return refuse(route, 400, 'REVIEW021');
        if ((lost && saved.photos.length !== needPhotos) || Object.entries(needSaved).some(([key, value]) => saved[key] !== value)) return refuse(route, 500, 'COMMON500');
        return answer(route, Object.assign(saved, { draftingYn: 'Y' }));
      },
    },
    {
      match: /\/reviews\/01JFAKELISTREVIEW[^/]+\/photos$/, method: 'POST',
      respond: async (route) => {
        await new Promise((r) => { setTimeout(r, uploadMs); });
        if (uploadFails) return refuse(route, 500, 'COMMON500');
        const { photos } = one(route);
        photos.push({ photoId: `01JFAKEPHOTO${String(photos.length + 1).padStart(14, '0')}`, url: '/api/v1/yuunnmy/fake-photo', fileName: `0${photos.length + 1}_late.png`, caption: null, menu: null, kind: null, use: null, analysis: null, analysisAt: null, takenAt: null });
        return answer(route, photos);
      },
    },
    { match: /\/api\/v1\/yuunnmy\/fake-photo$/, method: 'GET', respond: (route) => route.fulfill({ contentType: 'image/png', body: solidPng([94, 53, 177]) }) },
  ];
};
const FIRST_POINT = 'input[aria-label="그날 있었던 일 1번째 줄"]';
const LATE_PHOTO = { files: ['input[type="file"]', [{ name: 'late.png', mimeType: 'image/png', buffer: solidPng([94, 53, 177]) }]] };
const BAR_SAYS = (text) => ({ css: `.action-bar .saved:has-text("${text}")` });
/* 따옴표가 든 글이라 앞부분만 찾는다. 나머지는 expectText 로 본다 */
const HELD_SAVING = '저장하는 동안 고친 내용이 있어 초안은 아직 만들지 않았어요.';
const HELD_UPLOADING = '사진을 올리는 동안 고친 내용이 있어 초안은 아직 만들지 않았어요.';
const HELD_ACTION = '"초안 만들기"를 한 번 더 눌러 주세요.';
const LEFT_SAVING = '저장했어요. 저장하는 동안 고친 내용은 한 번 더 저장해 주세요.';
const WAITS_FOR_SAVE = '고친 내용을 저장하면 사진을 다 올린 뒤 초안을 만들어요.';
const DRAFT_STARTED = [{ css: '#drafting-reason' }, BAR_SAYS('만드는 중이에요.')];
const LATE_NEEDS = { points: ['지어낸 보낸 일'], extraRequest: '지어낸 늦은 부탁' };
/* 사진을 올리는 중에 "초안 만들기"를 누르고 저장하는 동안 고친다. 사진이 끝난 뒤에도 안내가 남아 있다 */
const DRAFT_WHILE_UPLOADING = [{ css: OPEN_VLOG }, { wait: 800 }, { fill: [FIRST_POINT, '지어낸 보낸 일'] }, LATE_PHOTO, { click: '초안 만들기' }];
const DRAFT_UPLOAD_LATE = [...DRAFT_WHILE_UPLOADING, { fill: [EXTRA_REQUEST, '지어낸 늦은 부탁'] }, { wait: 1500 }, BAR_SAYS(HELD_SAVING), { wait: 3500 }, { css: 'text=3/200장' }, BAR_SAYS(HELD_SAVING)];
/*
 * 사진에서 바꾼 것이 저장되기 전에 "초안 만들기"를 누르는 장면(T-128j). 저장되기 전에 초안 요청이 나가면 draftNeeds 가 맞지 않아 실패 안내가 뜬다.
 * 0.4초짜리 저장과도 겹치도록 단추는 기다림이 없는 focus 와 Enter 로 누른다
 */
const DRAFT_BUTTON = '.action-bar .action-main';
const PRESS = (css) => [{ focus: css }, { press: 'Enter' }];
const SWAP_PHOTOS = PRESS('button[aria-label="1번째 사진 뒤로"]');
const PHOTO_NAMES = (...names) => (photos) => names.length === photos.length && names.every((name, i) => photos[i].fileName.endsWith(name));
const SWAPPED = { photos: PHOTO_NAMES('vlog-b.png', 'vlog-a.png') };
const TILE_IS = (n, name) => ({ css: `.photo-tile:nth-child(${n}) .photo-name:has-text("${name}")` });
const STARTING_LOCK = { css: '#photo-lock:has-text("초안을 시작하는 중이라 사진을 바꾸거나 지울 수 없어요.")' };
const DRAFT_ASKING = { css: `${DRAFT_BUTTON}[aria-disabled="true"]:text-is("요청 중…")`, shown: true };
/*
 * 쥐고 있던 옛 읽기의 답(fakeSavedReview heldRead)이 풀린 뒤에도 만드는 중으로 남아 있다. 풀렸다가 다음 읽기로 되돌아오는 것도 잡으려고
 * 단추 글이 바뀐 차례를 적어 두었다가(WATCH_DRAFT_BUTTON) 견준다
 */
const WATCH_DRAFT_BUTTON = { watch: DRAFT_BUTTON };
const DRAFT_STAYS = [{ css: '#drafting-reason' }, { wait: 1500 }, { heard: ['요청 중…', '초안 만드는 중…'] }, ...DRAFT_STARTED];
/* "초안 만들기"를 누르고 떠났다가 요청이 끝나기 전에 돌아온다(T-128k) */
const PRESS_AND_RETURN = [{ css: OPEN_VLOG }, { wait: 800 }, ...SWAP_PHOTOS, ...PRESS(DRAFT_BUTTON), DRAFT_ASKING, { click: '← 내 리뷰' }, { css: OPEN_VLOG }, DRAFT_ASKING, WATCH_DRAFT_BUTTON];
const ONE_DRAFT_REQUEST = { method: 'POST', match: /\/reviews\/[^/]+\/drafts$/, count: 1 };
const PHOTOS_FREE = { css: 'button[aria-label="1번째 사진 지우기"]:not(:disabled)', shown: true };
const BUTTON_SAYS = (text) => ({ css: `${DRAFT_BUTTON}:not([aria-disabled]):text-is("${text}")`, shown: true });
/* 누르지 않고 보기만 한다. 누르면 단추의 포커스가 옮겨 간다 */
const SEEN = (step) => ({ ...step, shown: true });
const UNREAD = [SEEN(BAR_WARNING('지금 상태를 읽지 못했어요.')), BUTTON_SAYS('다시 확인')];
/* 막힌 단추의 aria-describedby 가 가리키는 까닭 */
const DRAFT_BLOCKED_WHY = (text) => ({ css: `xpath=//button[contains(@class, "action-main")][@aria-disabled="true"][@aria-describedby = //*[contains(., "${text}")]/@id]`, shown: true });
const BAR_STATUS = '.action-bar [role="status"]';
const PHOTOS_NAMED = (...names) => ({ files: [LATE_PHOTO.files[0], names.map((name) => ({ ...LATE_PHOTO.files[1][0], name }))] });
const TWO_PHOTOS = PHOTOS_NAMED('late-a.png', 'late-b.png');
const NO_DRAFT_REQUEST = { ...ONE_DRAFT_REQUEST, count: 0 };
const NO_PHOTO_LINE = '사진을 한 장 이상 올린 뒤 초안을 만들어 주세요.';
const NO_PHOTO_DRAFT = [
  ...NEW_VLOG, ...VLOG_BASICS, { click: '초안 만들기' }, SEEN(BAR_WARNING('사진을 한 장 이상 골라 주세요.')), { click: '저장' }, SEEN({ css: 'text=0/200장' }),
  { click: '초안 만들기' }, SEEN(BAR_WARNING(NO_PHOTO_LINE)), BUTTON_SAYS('초안 만들기'),
];
/* 새 리뷰 만들기의 답이 끊긴 화면(fakeLateCreate lost) */
const CREATE_LOST = [...NEW_VLOG, ...VLOG_BASICS, TWO_PHOTOS, { click: '초안 만들기' }, SEEN({ css: '.action-bar .notice-warning' }), BUTTON_SAYS('초안 만들기')];
const EDIT_TOPIC = { fill: ['input[required]', '지어낸 고친 주제'] };
/* 내 리뷰 목록에 그 제목의 리뷰 하나만 있다 */
const ONE_IN_LIST = (name) => [{ click: '← 내 리뷰' }, SEEN({ css: `text=${name}` }), SEEN({ css: 'xpath=//body[count(//a[contains(@href, "/reviews/01JFAKELISTREVIEW")]) = 1]' })];
const ONE_REVIEW_MADE = { method: 'POST', match: /\/review\/reviews$/, count: 1 };
const ONE_SAVE = { method: 'PATCH', match: /\/reviews\/[^/]+$/, count: 1 };
const SAVE_BUTTON = '.action-bar .btn-secondary';
/* 막힌 "저장"도 disabled 가 아니라 aria-disabled 이고, aria-describedby 가 까닭을 가리킨다(T-154) */
const SAVE_BLOCKED = { css: 'xpath=//div[@class="action-bar"]//button[contains(@class, "btn-secondary")][not(@disabled)][@aria-disabled="true"][@aria-describedby = //*[contains(., "지금은 누를 수 없어요")]/@id]', shown: true };
/*
 * 글자 200%(T-154). BIG_TEXT 처럼 뿌리 글자 크기를 키우고, 계산된 글자 크기와 화면 바닥에서의 자리를 속성(data-font, data-bottom)으로 적어 선택자로 볼 수 있게 한다.
 * 알림, 단추, 입력 칸이 16px 의 두 배인 32px 이어야 한다. body 가 px 이면 16px 로 남는다
 */
const YUUNNMY_BIG_TEXT = {
  match: /^\/src\/main\.jsx$/, method: 'GET',
  respond: async (route) => {
    const res = await route.fetch();
    const mark = "for (const el of document.querySelectorAll('.action-bar, .notice-text, .btn, .input')) { const s = getComputedStyle(el); el.dataset.font = s.fontSize; el.dataset.bottom = s.bottom; }";
    return route.fulfill({ response: res, body: `${await res.text()}\n;document.documentElement.style.fontSize = '200%';\nsetInterval(() => { ${mark} }, 100);\n` });
  },
};
const FIELDS_DOUBLED = { css: 'form:has(.input[data-font="32px"]):not(:has(.input:not([data-font="32px"])))', shown: true };
/* 바가 화면 바닥에 붙지 않고 내용 끝에 놓인다(bottom 이 음수) */
const BAR_FLOWS = { css: '.action-bar[data-bottom^="-"]:has(.btn[data-font="32px"]):not(:has(.btn:not([data-font="32px"])))', shown: true };
const BAR_NOTICE_DOUBLED = { css: '.action-bar .notice-text[data-font="32px"]', shown: true };
const SAVE_THEN_30S = [{ css: OPEN_VLOG }, { wait: 800 }, { clock: 0 }, { fill: [FIRST_POINT, '지어낸 보낸 일'] }, { click: '저장' }, { wait: 300 }, { clock: 30000 }];
const PHOTO_LOCKED = { css: 'button[aria-label="1번째 사진 지우기"]:disabled', shown: true };
const PHOTOS_NOT_SAVED = BAR_WARNING('사진에서 바꾼 것을 저장하지 못해 초안을 만들지 않았어요.');
const PHOTOS_STILL_SAVING = BAR_WARNING('사진에서 바꾼 것을 아직 저장하고 있어요.');
/* 초안 보기에서 안 넣은 사진을 넣기로 바꾼 뒤 의견을 보낸다 */
const USE_SELECT = 'select[aria-label="01_menu-a.png 넣기·빼기"]';
const USE_THEN_REVISE = [
  { click: '가상 짬뽕집' }, { click: '1번째 초안' }, { wait: 800 }, { fill: ['textarea.feedback-input', '지어낸 의견'] }, { css: '.photo-plan > summary' }, { css: '.plan-unused > summary' }, { select: [USE_SELECT, '넣기'] }, ...PRESS('.feedback-card button[type="submit"]'),
];
const REVISE_ASKING = [{ css: '.feedback-card button[type="submit"]:text-is("보내는 중…")', shown: true }, { css: '#plan-lock', shown: true }, { css: `${USE_SELECT}:disabled`, shown: true }];
const REVISE_WARNING = (text) => ({ css: `.feedback-card .notice-warning:has-text("${text}")` });
const USED = { photos: (photos) => photos[0].use === 'IN' };
const DELETE_FIRST_PHOTO = [{ css: 'button[aria-label="1번째 사진 지우기"]' }, { css: '.btn-danger:text-is("지우기")' }];
/* 저장은 됐는데 답만 잃은 뒤 같은 칸을 더 고치고, 사진을 지워 다시 읽는다 */
const LOST_THEN_REREAD = [
  { css: OPEN_VLOG }, { wait: 800 }, { fill: [EXTRA_REQUEST, '지어낸 첫 부탁'] }, { click: '저장' }, { css: '.action-bar .notice-warning' }, { fill: [EXTRA_REQUEST, '지어낸 둘째 부탁'] },
  ...DELETE_FIRST_PHOTO, { css: 'text=1/200장' },
];
/* 처음에 지어낸 체험단을 고른 리뷰(T-128i). 답을 잃은 저장 뒤 되돌린 협찬이 초안을 시작할 때 저장돼 있어야 한다 */
const FAKE_SITE_ID = '01JFAKETEMPLATE00000000001';
const lostSponsor = () => fakeSavedReview({
  lostSaves: 1, draftNeeds: { sponsorTemplateId: FAKE_SITE_ID },
  start: (r) => Object.assign(r, { sponsoredYn: 'Y', sponsorTemplateId: FAKE_SITE_ID, sponsorTemplateName: '지어낸 체험단', sponsorCode: FAKE_SPONSOR_CODE }),
});
const SAVE_LOST = [{ click: '저장' }, { css: '.action-bar .notice-warning' }];
const REMOVE_HEAD = [{ css: '.place-picker button:text-is("지우기")' }, { wait: 300 }];
const MENU_PRICE = (n) => `input[aria-label="메뉴 ${n}번째 줄 가격 (선택)"]`;

const draftFulfill = (draft) => [
  { match: /\/reviews\/[^/]+\/drafts$/, method: 'GET', data: [{ version: 1, status: 'DRAFT', title: '지어낸 초안 제목', rounds: 1 }] },
  { match: /\/reviews\/[^/]+\/drafts\/1$/, method: 'GET', data: () => draft },
];

/*
 * 메뉴 채우기 결과(menuFill)와 지도 블록이 있는 지어낸 초안(T-40an "글 복사"). 사진은 SEED.yuunnmy 의 두 장을 거꾸로 써서
 * [사진 n] 번호가 zip 순서(초안에 처음 나온 순서)를 따르는지 본다
 */
const FAKE_DRAFT_COPY = {
  ...FAKE_DRAFT_PLACE,
  blocks: [
    FAKE_DRAFT.blocks[0],
    { type: 'text', html: '<p>지어낸 첫 문단이에요. <b>굵은 글</b>과 <span style="color:#1971c2">파란 글</span>.</p>' },
    { type: 'image', file: '02_sample-b.png' },
    { type: 'heading', text: '지어낸 소제목' },
    { type: 'image', file: '01_sample-a.png' },
    { type: 'quote', text: '지어낸 인용' },
    { type: 'divider' },
    { type: 'place', name: '가상 국수집 본점', address: '지어낸시 지어낸구 지어낸로 1', link: 'https://example.com/fake-place', mapx: '1270000000', mapy: '375000000' },
  ],
  editorReport: {
    ...FAKE_DRAFT.editorReport,
    checks: [{ code: 'MENUS_MENTIONED', name: '시킨 메뉴', pass: false, issues: ['빠진 메뉴: 지어낸 찹쌀탕수육'] }],
    missingMenus: ['지어낸 찹쌀탕수육'],
    menuFill: { missing: ['지어낸 해물짬뽕', '지어낸 찹쌀탕수육'], applied: true, reason: '' },
  },
};

/*
 * 콜라주(imageGroup) 3장·슬라이드(imageStrip) 5장이 든 지어낸 초안(T-40bz). 사진 이름은 지어낸 것이라 서버에 없는 사진이 섞여도 낱장 자리로 그려야 한다
 */
const FAKE_SET_GROUP = { type: 'imageGroup', files: ['01_sample-a.png', '02_sample-b.png', '03_missing.png'] };
const FAKE_SET_STRIP = { type: 'imageStrip', files: ['01_sample-a.png', '02_sample-b.png', '03_missing.png', '04_missing.png', '05_missing.png'] };
const FAKE_DRAFT_IMAGE_SETS = {
  ...FAKE_DRAFT,
  blocks: [
    FAKE_DRAFT.blocks[0],
    { type: 'text', html: '<p>지어낸 첫 문단이에요.</p>' },
    FAKE_SET_GROUP,
    { type: 'text', html: '<p>지어낸 둘째 문단이에요.</p>' },
    FAKE_SET_STRIP,
    { type: 'quote', text: '지어낸 인용' },
  ],
};
/* 고쳐 저장하면 콜라주·슬라이드 블록이 같은 files 로 돌아와야 한다. 다르면 400 으로 답해 저장 안내가 안 뜨게 한다 */
const IMAGE_SETS_SAVE_FULFILL = [{
  match: /\/reviews\/[^/]+\/drafts\/1$/, method: 'PUT',
  respond: (route) => {
    const body = route.request().postDataJSON();
    const sets = (body?.blocks ?? []).filter((b) => b.type === 'imageGroup' || b.type === 'imageStrip');
    const same = JSON.stringify(sets) === JSON.stringify([FAKE_SET_GROUP, FAKE_SET_STRIP]);
    if (!same) return route.fulfill({ status: 400, contentType: 'application/json', body: JSON.stringify({ success: false, code: 'E2E400', message: '콜라주·슬라이드 블록이 달라졌다' }) });
    return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { ...FAKE_DRAFT_IMAGE_SETS, title: body.title, blocks: body.blocks } }) });
  },
}];

/*
 * 사진마다 메뉴를 고른 리뷰(T-40be)의 지어낸 초안. 사진은 SEED['yuunnmy-photo-menu'] 의 두 장(01_ 은 지어낸 해물짬뽕탕으로 지정, 02_ 는 지정 없음).
 * 새 서버 검사 PHOTO_MENU_TAG 는 보고서에 한글 이름으로 보여야 한다
 */
const FAKE_DRAFT_PHOTO_MENU = {
  ...FAKE_DRAFT,
  blocks: [
    { type: 'text', html: '<p>지어낸 첫 문단이에요.</p>' },
    { type: 'image', file: '01_menu-a.png' },
    { type: 'text', html: '<p>지어낸 해물짬뽕탕 이야기예요.</p>' },
    { type: 'image', file: '02_menu-b.png' },
    { type: 'text', html: '<p>지어낸 마무리 문단이에요.</p>' },
  ],
  editorReport: {
    ...FAKE_DRAFT.editorReport,
    checks: [{ code: 'PHOTO_MENU_TAG', name: 'PHOTO_MENU_TAG', pass: false, issues: ['1번째 사진(01_menu-a.png) 곁 글에 지어낸 해물짬뽕탕이 없다'] }],
    remaining: [], missingMenus: [],
  },
};

/*
 * 의견대로 다시 쓰기(T-40br). 의견 원문은 지어낸 것. 보낸 페이지마다 상태를 따로 둔다(화면 변형마다 새 페이지):
 * 보내면 리뷰가 draftingYn Y로 한 번 읽히고, 다음 읽기에서 N과 latestDraftVersion 2가 되어 화면이 2번째 초안을 연다.
 * 1번째 초안은 그대로(FAKE_DRAFT) 남는다. 보낸 본문이 앞뒤 공백을 뺀 의견이 아니면 500으로 답해 화면 오류로 센다
 */
const FEEDBACK_TEXT = '지어낸 의견: 둘째 문단을 줄이고 국물 이야기를 더 해 줘';
const FAKE_DRAFT_REVISED = {
  ...FAKE_DRAFT,
  version: 2,
  title: '지어낸 초안 제목(의견 반영)',
  blocks: [FAKE_DRAFT.blocks[0], { type: 'text', html: '<p>지어낸 국물 이야기 문단이에요.</p>' }, ...FAKE_DRAFT.blocks.slice(1)],
  editorReport: {
    ...FAKE_DRAFT.editorReport,
    ownerFeedback: { fromVersion: 1, feedback: FEEDBACK_TEXT, appliedNote: '지어낸 설명: 둘째 문단을 줄이고 국물 문단을 더했어요.' },
  },
};
const feedbackState = new WeakMap(); /* page → { polls } */
const pageOf = (route) => route.request().frame().page();
const unwrap = (json) => (json && typeof json === 'object' && 'data' in json ? json.data : json);
const reviewJson = async (route) => {
  const res = await route.fetch();
  const json = await res.json();
  return { res, json, review: unwrap(json) };
};
const FEEDBACK_FULFILL = [
  {
    match: /\/reviews\/[^/]+\/drafts\/1\/revise$/, method: 'POST',
    respond: async (route) => {
      const body = route.request().postDataJSON();
      if (body?.feedback !== FEEDBACK_TEXT) return route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, code: 'E2E500', message: '의견 본문이 다르다' }) });
      feedbackState.set(pageOf(route), { polls: 0 });
      /* 201 본문은 리뷰다. 실제 리뷰를 GET으로 읽어 생성 중으로 바꿔 준다 */
      const req = route.request();
      const res = await pageOf(route).context().request.get(req.url().replace(/\/drafts\/1\/revise$/, ''), { headers: { authorization: req.headers().authorization ?? '' } });
      const json = await res.json();
      Object.assign(unwrap(json), { draftingYn: 'Y', latestDraftVersion: 1, draftError: null });
      return route.fulfill({ status: 201, contentType: 'application/json', body: JSON.stringify(json) });
    },
  },
  {
    match: /\/api\/v1\/yuunnmy\/review\/reviews\/[^/]+$/, method: 'GET',
    respond: async (route) => {
      const state = feedbackState.get(pageOf(route));
      if (!state) return route.fallback();
      const { res, json, review } = await reviewJson(route);
      state.polls += 1;
      Object.assign(review, state.polls === 1 ? { draftingYn: 'Y', latestDraftVersion: 1 } : { draftingYn: 'N', latestDraftVersion: 2, status: 'DRAFTED' }, { draftError: null });
      return route.fulfill({ response: res, json });
    },
  },
  {
    match: /\/reviews\/[^/]+\/drafts$/, method: 'GET',
    respond: (route) => {
      const done = (feedbackState.get(pageOf(route))?.polls ?? 0) >= 2;
      const list = [{ version: 1, status: 'DRAFT', title: FAKE_DRAFT.title, rounds: 1 }];
      if (done) list.unshift({ version: 2, status: 'DRAFT', title: FAKE_DRAFT_REVISED.title, rounds: 1 });
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: list }) });
    },
  },
  { match: /\/reviews\/[^/]+\/drafts\/1$/, method: 'GET', data: () => FAKE_DRAFT },
  { match: /\/reviews\/[^/]+\/drafts\/2$/, method: 'GET', data: () => FAKE_DRAFT_REVISED },
];
/* 확정 뒤 상태(SAVED·PUBLISHED) 리뷰: 실제 리뷰 응답의 status만 바꿔 읽기 전용 화면을 본다(T-40bt) */
const statusFulfill = (status) => [{
  match: /\/api\/v1\/yuunnmy\/review\/reviews\/[^/]+$/, method: 'GET',
  respond: async (route) => {
    const { res, json, review } = await reviewJson(route);
    if (review && typeof review === 'object') review.status = status;
    return route.fulfill({ response: res, json });
  },
}];
const LOCKED_NOTICE = '이미 블로그에 넣은 리뷰예요. 고칠 수 없어요.';

/*
 * 남은 문제가 있는 지어낸 초안(T-40bt): 남은 지적 1, 실패한 서버 검사(본문 분량) 1, 잘린 고치기 라운드 1, 사람이 고치기 전 생성 때 지적 1 = 4건.
 * 사람이 고친 뒤 편집장이 다시 보지 않았다(editorReviewedAfterEdit false)
 */
const FAKE_DRAFT_REMAINING = {
  ...FAKE_DRAFT,
  editorReport: {
    rounds: 2, passed: false, editedByOwner: true, editorReviewedAfterEdit: false,
    editorRemainingAtGeneration: ['[3. 문체] 지어낸 생성 때 지적'],
    checks: [{ code: 'MIN_LENGTH', name: '본문 길이', pass: false, issues: ['본문이 308자입니다.'] }],
    checklist: [], history: [],
    remaining: ['[2. 근거 없는 사실] 지어낸 남은 지적', '[서버 검사: 본문 길이] 본문이 308자입니다.', '[작가 고침 잘림] 지어낸 안내'],
    truncated: { round: 2, reason: 'max_tokens', maxTokens: 16000 },
  },
};
/* 지적이 하나도 없는 지어낸 초안: 확정 창은 지금 그대로여야 한다 */
const FAKE_DRAFT_CLEAN = {
  ...FAKE_DRAFT,
  editorReport: { rounds: 1, passed: true, editedByOwner: false, checks: [{ code: 'IMAGE_FILES', name: '사진 파일', pass: true, issues: [] }], checklist: [], remaining: [], history: [] },
};
const RESPOND_409 = (route) => route.fulfill({
  status: 409, contentType: 'application/problem+json',
  body: JSON.stringify({ status: 409, code: 'REVIEW017', detail: '이 리뷰의 초안을 이미 만들고 있습니다.' }),
});
/* 다른 탭이 이미 의견을 보내 생성이 돌고 있다: revise는 409, 리뷰 읽기는 처음엔 생성 중이다가 끝난다(FEEDBACK_FULFILL의 GET·목록 그대로) */
const FEEDBACK_409_FULFILL = [
  {
    match: /\/reviews\/[^/]+\/drafts\/1\/revise$/, method: 'POST',
    respond: (route) => { feedbackState.set(pageOf(route), { polls: 0 }); return RESPOND_409(route); },
  },
  ...FEEDBACK_FULFILL.slice(1),
];
/* 다른 기기가 시작한 생성: 이 화면에서 보낸 일이 없는데 리뷰가 생성 중이다 */
const DRAFTING_ELSEWHERE_FULFILL = [
  ...statusFulfill('DRAFTED').map((f) => ({
    ...f,
    respond: async (route) => {
      const { res, json, review } = await reviewJson(route);
      Object.assign(review, { draftingYn: 'Y', latestDraftVersion: 1, draftError: null });
      return route.fulfill({ response: res, json });
    },
  })),
  ...draftFulfill(FAKE_DRAFT),
];

/*
 * 사진 PATCH 순서·늦은 응답(T-40bt). 캡션 PATCH는 서버에서 바로 받아 두고 응답만 늦게 돌려준다(응답에는 그 시점의 옛 메뉴가 들어 있다).
 * 그 사이 사람이 메뉴를 바꿔도 화면의 메뉴 select가 옛 값으로 돌아가면 안 된다
 */
const CAPTION_PATCH = /\/api\/v1\/yuunnmy\/review\/reviews\/[^/]+\/photos\/[^/]+$/;
const isCaptionPatch = (route) => route.request().postDataJSON()?.caption !== undefined;
const LATE_CAPTION_FULFILL = [{
  match: CAPTION_PATCH, method: 'PATCH',
  respond: async (route) => {
    if (!isCaptionPatch(route)) return route.fallback();
    const { res, json } = await reviewJson(route);
    await new Promise((r) => setTimeout(r, 1500));
    return route.fulfill({ response: res, json });
  },
}];
/*
 * 한 사진의 캡션 PATCH를 두 번 잇달아 보낸다. 첫 값(첫째 캡션)의 요청은 서버로 가기 전에 1.2초 붙잡는다.
 * 같은 리뷰를 여러 번(밝기마다) 쓰므로 먼저 다른 값(초기 캡션)으로 맞춰 두어 앞 실행에서 남은 값과 겹치지 않게 한다.
 * 차례로 보내지 않으면 두 번째가 먼저 서버에 닿고 첫 값이 나중에 덮어써서, 새로 열었을 때 첫 값이 남는다
 */
const SLOW_FIRST_CAPTION_FULFILL = [{
  match: CAPTION_PATCH, method: 'PATCH',
  respond: async (route) => {
    if (!isCaptionPatch(route)) return route.fallback();
    if (route.request().postDataJSON().caption === '지어낸 첫째 캡션') await new Promise((r) => setTimeout(r, 1200));
    return route.fallback();
  },
}];
const FEEDBACK_INPUT = 'textarea.feedback-input';

/*
 * 사진 분석·종류별 묶음(T-40bm). 실제 Claude를 부르지 않도록 분석 결과는 지어낸 값을 리뷰 GET 응답의 사진에 붙인다.
 * SEED['yuunnmy-photo-menu'] 의 두 장: 1번째는 사람이 지어낸 해물짬뽕탕으로 지정, 2번째는 메뉴판(못 읽은 메뉴 2개)
 */
const FAKE_ANALYSIS = [
  { kind: 'food', menu: '지어낸 짬뽕', confidence: 0.9, score: 4, note: '지어낸 설명: 붉은 국물 한 그릇', model: 'fake-model' },
  { kind: 'menuboard', menu: null, confidence: 0.8, score: 3, note: '지어낸 설명: 벽에 붙은 메뉴판', menuRead: true, menuItems: [{ name: '지어낸 짬뽕', price: 9000 }], menuUnreadable: 2, model: 'fake-model' },
];
const withAnalysis = (review) => {
  (review?.photos ?? []).forEach((p, i) => { if (FAKE_ANALYSIS[i]) Object.assign(p, { analysis: FAKE_ANALYSIS[i], analysisAt: '2026-12-21T10:00:00+09:00' }); });
};
const REVIEW_GET = /\/api\/v1\/yuunnmy\/review\/reviews\/[^/]+$/;
const PHOTO_GROUPS_FULFILL = [{
  match: REVIEW_GET, method: 'GET',
  respond: async (route) => {
    const { res, json, review } = await reviewJson(route);
    withAnalysis(review);
    return route.fulfill({ response: res, json });
  },
}];
/* 밑반찬(T-40dq): 2번째 사진을 분석이 메뉴 모르는 음식으로 읽은 것으로 둔다. 화면에서 고른 종류는 실제 PATCH로 저장한다 */
const PHOTO_SIDE_FULFILL = [{
  match: REVIEW_GET, method: 'GET',
  respond: async (route) => {
    const { res, json, review } = await reviewJson(route);
    withAnalysis(review);
    const second = review?.photos?.[1];
    if (second) second.analysis = { kind: 'food', menu: null, confidence: 0.9, score: 3, note: '지어낸 설명: 작은 접시의 나물', model: 'fake-model' };
    return route.fulfill({ response: res, json });
  },
}];
/* "사진 분석"을 누르면: POST analyze 는 지어낸 응답(분석 없는 사진 목록), 그 뒤 리뷰 GET 은 지어낸 분석이 붙는다. 서버 분석은 돌지 않는다 */
const analyzeState = new WeakMap();
const PHOTO_ANALYZE_FULFILL = [
  {
    match: /\/photos\/analyze$/, method: 'POST',
    respond: async (route) => {
      analyzeState.set(pageOf(route), true);
      const req = route.request();
      const res = await pageOf(route).context().request.get(req.url().replace(/\/photos\/analyze$/, ''), { headers: { authorization: req.headers().authorization ?? '' } });
      const json = await res.json();
      const photos = (unwrap(json)?.photos ?? []).map((ph) => ({ ...ph, analysis: null, analysisAt: null }));
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: photos }) });
    },
  },
  {
    match: REVIEW_GET, method: 'GET',
    respond: async (route) => {
      const { res, json, review } = await reviewJson(route);
      if (analyzeState.get(pageOf(route))) withAnalysis(review);
      return route.fulfill({ response: res, json });
    },
  },
];
/* 사진 배치 계획이 있는 지어낸 초안(T-40bm, 서버 T-40bl): 메뉴판 칸 하나와 안 넣은 사진 한 장 */
const FAKE_DRAFT_PHOTO_PLAN = {
  ...FAKE_DRAFT,
  blocks: [
    { type: 'text', html: '<p>지어낸 첫 문단이에요.</p>' },
    { type: 'image', file: '02_menu-b.png' },
    { type: 'text', html: '<p>지어낸 짬뽕 9,000원</p>' },
    { type: 'text', html: '<p>지어낸 마무리 문단이에요.</p>' },
  ],
  editorReport: {
    ...FAKE_DRAFT.editorReport,
    checks: [{ code: 'MENUBOARD_TEXT', name: 'MENUBOARD_TEXT', pass: false, issues: ['지어낸 메뉴판 목록 지적'] }],
    remaining: [], missingMenus: [],
    plan: {
      slots: [{ kind: '메뉴판', shape: 'image', files: ['02_menu-b.png'] }],
      unused: [{ file: '01_menu-a.png', kind: '음식', menu: '지어낸 해물짬뽕탕', score: 2, reason: '점수 낮음(2점, 기준 3점)' }],
      menuBoard: [{ name: '지어낸 짬뽕', price: 9000 }],
      fixes: [],
    },
  },
};
/* 배치 계획에 밑반찬 칸이 시킨 메뉴 칸 앞에 있는 지어낸 초안(T-40dq) */
const FAKE_DRAFT_PHOTO_SIDE = {
  ...FAKE_DRAFT_PHOTO_PLAN,
  editorReport: {
    ...FAKE_DRAFT_PHOTO_PLAN.editorReport,
    checks: [],
    plan: {
      slots: [{ kind: '밑반찬', shape: 'image', files: ['02_menu-b.png'] }, { kind: '음식', menu: '지어낸 해물짬뽕탕', shape: 'image', files: ['01_menu-a.png'] }],
      unused: [], menuBoard: [], fixes: [],
    },
  },
};
const FAKE_DRAFT_PHOTO_STRIP = {
  ...FAKE_DRAFT_PHOTO_PLAN,
  blocks: [
    { type: 'text', html: '<p>지어낸 첫 문단이에요.</p>' },
    { type: 'imageStrip', files: ['01_menu-a.png', '02_menu-b.png'] },
    { type: 'text', html: '<p>지어낸 마무리 문단이에요.</p>' },
  ],
};
/* 사람이 고친 뒤 편집장이 다시 보지 않았지만 passed는 참인 지어낸 초안(#250 검증 NOTES) */
const FAKE_DRAFT_UNREVIEWED_PASSED = {
  ...FAKE_DRAFT,
  editorReport: {
    rounds: 1, passed: true, editedByOwner: true, editorReviewedAfterEdit: false,
    editorRemainingAtGeneration: ['[3. 문체] 지어낸 생성 때 지적'],
    checks: [{ code: 'IMAGE_FILES', name: '사진 파일', pass: true, issues: [] }], checklist: [], remaining: [], history: [],
  },
};
const OPEN_DRAFT_1 = [{ click: '가상 국수집' }, { click: '1번째 초안' }, { wait: 800 }];
/* 리뷰 메뉴(T-40dr): 초안이 count개인 리뷰. review는 리뷰 응답에 덮어쓸 값이나 route로 그것을 만드는 함수, last는 마지막 초안의 값 */
const NAV_FULFILL = (count, { review = {}, last = {} } = {}) => {
  const list = Array.from({ length: count }, (_, i) => ({
    version: count - i, status: 'DRAFT', title: `지어낸 ${count - i}번째 제목`, rounds: 1,
    ownerFeedback: i < count - 1 ? { fromVersion: count - i - 1, feedback: '지어낸 의견: 국물 이야기를 더 해 줘' } : null, ...(i === 0 ? last : {}),
  }));
  return [
    { match: /\/reviews\/[^/]+\/drafts$/, method: 'GET', data: list },
    ...list.map((d) => ({ match: new RegExp(`/reviews/[^/]+/drafts/${d.version}$`), method: 'GET', data: { ...FAKE_DRAFT, version: d.version, status: d.status, title: d.title } })),
    {
      match: /\/api\/v1\/yuunnmy\/review\/reviews\/[^/]+$/, method: 'GET',
      respond: async (route) => {
        const read = await reviewJson(route);
        Object.assign(read.review, { latestDraftVersion: count || null, status: count ? 'DRAFTED' : 'UPLOADED', draftingYn: 'N', draftError: null }, typeof review === 'function' ? review(route) : review);
        return route.fulfill({ response: read.res, json: read.json });
      },
    },
  ];
};
const NAV_LINK = (text) => `.review-nav a:has(.nav-label:text-is("${text}"))`;
const NAV_HERE = (text) => ({ css: `.review-nav a[aria-current]:has(.nav-label:text-is("${text}"))`, shown: true });
const DRAFT_TITLE = (n) => `h1.page-title:has-text("${n}번째 초안")`;
const OPEN_NAV = [{ click: '가상 국수집' }, { wait: 800 }];
const MENUS_TITLE = '[id$="menus-label"]';
const POINT_1 = 'input[aria-label="포인트 1번째 줄"]';
const NAV_PHOTOS = (count) => ({ files: ['input[type="file"]', Array.from({ length: count }, (_, i) => ({ name: `nav-${i + 1}.png`, mimeType: 'image/png', buffer: solidPng([94, 53, 177]) }))] });
/* 주소로 바로 여는 지어낸 리뷰 */
const NAV_REVIEW = {
  reviewId: '01JFAKENAVREVIEW0000000001', storeName: '가상 국수집', category: '맛집', status: 'DRAFTED', draftingYn: 'N', draftError: null, latestDraftVersion: 7,
  menus: [{ name: '가상 국수', price: null }], points: ['지어낸 포인트'], conceptId: null, extraRequest: null, photos: [], createdAt: '2026-12-19T10:00:00+09:00',
};
/*
 * 사진 한 장이 2.5초 걸려 올라간다. 처음에는 사진이 없다. 시드 리뷰는 다른 장면과 다른 테마가 함께 쓰므로 올린 사진을 서버에 남기지 않고 page마다 따로 센다
 */
const navPhotos = new WeakMap(); /* page → 올라간 사진 */
const navPhotosOf = (route) => {
  const page = pageOf(route);
  if (!navPhotos.has(page)) navPhotos.set(page, []);
  return navPhotos.get(page);
};
const NAV_UPLOADS = (count) => [
  ...NAV_FULFILL(count, { review: (route) => ({ photos: navPhotosOf(route) }) }),
  { match: /\/api\/v1\/yuunnmy\/fake-photo$/, method: 'GET', respond: (route) => route.fulfill({ contentType: 'image/png', body: solidPng([94, 53, 177]) }) },
  {
    match: /\/reviews\/[^/]+\/photos$/, method: 'POST',
    respond: async (route) => {
      await new Promise((done) => { setTimeout(done, 2500); });
      const photos = navPhotosOf(route);
      const n = photos.length + 1;
      photos.push({ photoId: `01JFAKENAVPHOTO${String(n).padStart(11, '0')}`, url: '/api/v1/yuunnmy/fake-photo', fileName: `0${n}_nav.png`, caption: null, menu: null, kind: null, use: null, analysis: null, analysisAt: null, takenAt: null });
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: photos }) });
    },
  },
];

/* 예전에 직접 적은 위치가 있는 리뷰(T-40an 전). 실제 리뷰 응답에 위치만 지어낸 값으로 넣는다 */
const OLD_LOCATION = '지어낸시 지어낸구 지어낸로 1';
const OLD_LOCATION_FULFILL = [{
  match: /\/api\/v1\/yuunnmy\/review\/reviews\/[^/]+$/, method: 'GET',
  respond: async (route) => {
    const res = await route.fetch();
    const json = await res.json();
    const review = json && typeof json === 'object' && 'data' in json ? json.data : json;
    if (review && typeof review === 'object') review.location = OLD_LOCATION;
    return route.fulfill({ response: res, json });
  },
}];

/* 관리자 컨셉 화면의 지어낸 목록. 프롬프트에 태그·script를 넣어 글로만 보이는지 본다 */
const FAKE_CONCEPT = (n, name, status, version, sortOrder, extra = {}) => ({
  conceptId: `01JFAKECONCEPT00000000000${n}`, originId: `01JFAKECONCEPT0000000000${status === 'ACTIVE' ? '0' : '9'}${n}`, version, name,
  description: `지어낸 ${name} 컨셉 설명`, writerPrompt: `지어낸 작가 지시: ${name} 분위기로 쓴다.`, editorPrompt: '',
  status, sortOrder, createdAt: '2026-12-18T10:00:00+09:00', modifiedAt: '2026-12-19T09:30:00+09:00', ...extra,
});
const ADMIN_CONCEPTS_FULFILL = [{
  match: /\/api\/v1\/yuunnmy\/review\/admin\/concepts$/, method: 'GET',
  data: [
    FAKE_CONCEPT(1, '털털한', 'ACTIVE', 2, 1, { writerPrompt: '지어낸 작가 지시 <script>window.__xss = 3</script>\n<b>태그</b>는 글로 보여야 한다.', editorPrompt: '지어낸 편집장 지시' }),
    FAKE_CONCEPT(2, '단정한', 'ACTIVE', 1, 2),
    FAKE_CONCEPT(3, '유쾌한', 'ACTIVE', 1, 3),
    FAKE_CONCEPT(4, '털털한', 'ARCHIVED', 1, 1),
  ],
}];

/*
 * 협찬 템플릿(T-139b)의 지어낸 값. 관리자 목록에는 {{code}}가 있어 꺼진 옛 템플릿 하나가 섞여 있다.
 * HTML은 글자로만 보여야 하므로 주소에 /fake-sponsor-code/ 를 넣어 noRequest 로 잡는다
 */
const FAKE_TEMPLATE_HTML = '<a href="https://sponsor.example.test/fake-sponsor-code/campaign"><img src="https://sponsor.example.test/fake-sponsor-code/traffic.png"></a>';
const FAKE_OLD_TEMPLATE_HTML = '<a href="https://sponsor.example.test/fake-sponsor-code/c/{{code}}"><img src="https://sponsor.example.test/fake-sponsor-code/t.png?code={{code}}"></a>';
const FAKE_TEMPLATE = (n, name, useYn, html) => ({
  templateId: `01JFAKETEMPLATE0000000000${n}`, name, html, codeHint: null, useYn, sortOrder: 0, createdAt: '2026-12-22T10:00:00+09:00', modifiedAt: null,
});
const ADMIN_TEMPLATE_LIST = /\/api\/v1\/yuunnmy\/review\/admin\/sponsor-templates$/;
const ADMIN_TEMPLATES_FULFILL = [{
  match: ADMIN_TEMPLATE_LIST, method: 'GET',
  data: [FAKE_TEMPLATE(1, '지어낸 체험단', 'Y', FAKE_TEMPLATE_HTML), FAKE_TEMPLATE(2, '지어낸 리뷰단', 'Y', FAKE_TEMPLATE_HTML), FAKE_TEMPLATE(3, '지어낸 옛 체험단', 'N', FAKE_OLD_TEMPLATE_HTML)],
}];
/* 서버가 {{code}}가 든 HTML을 받지 않을 때(400 errors.html)의 지어낸 응답 */
const TEMPLATE_400_FULFILL = [...ADMIN_TEMPLATES_FULFILL, {
  match: ADMIN_TEMPLATE_LIST, method: 'POST',
  respond: (route) => route.fulfill({ status: 400, contentType: 'application/problem+json', body: JSON.stringify({ status: 400, code: 'COMMON400', detail: '요청 값이 올바르지 않습니다.', errors: { html: '{{code}} 없이 사이트에서 받은 HTML을 그대로 넣어 주세요.' } }) }),
}];
const templateChoices = (list) => [{ match: /\/api\/v1\/yuunnmy\/review\/sponsor-templates$/, method: 'GET', data: list }];
const TEMPLATE_CHOICES_FULFILL = templateChoices([
  { templateId: '01JFAKETEMPLATE00000000001', name: '지어낸 체험단', codeHint: null, sortOrder: 0 },
  { templateId: '01JFAKETEMPLATE00000000002', name: '지어낸 리뷰단', codeHint: null, sortOrder: 0 },
]);
/* 코드 값이 있는 옛 리뷰(템플릿은 꺼져 목록에 없다). 실제 리뷰 응답에 협찬 칸만 덮는다 */
const OLD_TEMPLATE_REVIEW_FULFILL = [{
  match: /\/api\/v1\/yuunnmy\/review\/reviews\/[^/]+$/, method: 'GET',
  respond: async (route) => {
    const res = await route.fetch();
    const json = await res.json();
    const review = json && typeof json === 'object' && 'data' in json ? json.data : json;
    if (review && typeof review === 'object') {
      Object.assign(review, { sponsoredYn: 'Y', sponsorCode: FAKE_SPONSOR_CODE, sponsorCodeValue: 'FAKE1', sponsorTemplateId: '01JFAKETEMPLATE00000000003', sponsorTemplateName: '지어낸 옛 체험단' });
    }
    return route.fulfill({ response: res, json });
  },
}];
const SPONSOR_SELECT = 'select[id$="-sponsorTemplateId"]';
const NEW_TEMPLATE = [{ click: '+ 새 템플릿' }, { wait: 300 }, { fill: ['input[id$="-name"]', '지어낸 새 체험단'] }];
const PICK_SITE = [{ click: '가상 국수집' }, { wait: 800 }, { select: [SPONSOR_SELECT, '지어낸 체험단'] }, { wait: 300 }, { focus: SPONSOR_SELECT }];
const PICKED_TEXT = '이 사이트의 협찬 코드가 글 맨 위에 들어가요.';

/*
 * 협찬은 리뷰의 협찬 코드 하나다(T-40bo). 화면은 협찬처 API(/review/sponsors, /review/admin/sponsors, 배너)를 부르지 않는다.
 * 예전 서버가 남긴 초안의 협찬처 배너 블록(코드 없는 sponsorBanner)은 화면이 그리지 않으므로 배너 요청도 없다
 */
const SPONSOR_API = /\/api\/v1\/yuunnmy\/review\/(admin\/)?sponsors(\/|$)/;
/* 예전 서버(협찬처가 있던 때)가 만든 지어낸 초안: 맨 위 협찬처 배너 블록, 그다음 협찬 문구 */
const FAKE_DRAFT_LEGACY_BANNER = {
  ...FAKE_DRAFT_COPY,
  blocks: [
    { type: 'sponsorBanner', sponsorId: '01JFAKESPONSOR000000000001', name: '지어낸 체험단', linkUrl: 'https://example.test/fake-campaign', bannerFile: '00_협찬배너.png' },
    { type: 'text', html: '<p style="text-align:center"><a href="https://example.test/fake-campaign"><b>지어낸 체험단에서 식사를 제공받아 작성한 후기입니다.</b></a></p>' },
    ...FAKE_DRAFT_COPY.blocks.slice(1),
  ],
};

/*
 * 협찬 코드(T-40bb)의 지어낸 값. 주소는 sponsor.example.test(예약된 시험용 도메인)뿐이고 실제 캠페인 코드가 아니다.
 * 경로에 /fake-sponsor-code/ 를 넣어, 화면이 코드 속 링크·이미지를 하나라도 부르면 noRequest 로 잡는다
 */
const FAKE_SPONSOR_CODE = '<a href="https://sponsor.example.test/fake-sponsor-code/campaign" target="_blank" rel="noopener noreferrer"><img src="https://sponsor.example.test/fake-sponsor-code/traffic.png?code=FAKE1" alt="지어낸 협찬" width="300" height="60"></a>';
const SPONSOR_CODE_REQUEST = /\/fake-sponsor-code\/|\/api\/v1\/yuunnmy\/review\/(admin\/)?sponsors(\/|$)/;
/* 시드 리뷰에 지어낸 협찬 코드를 넣은 응답(실제 리뷰 응답에 그 칸만 덮는다). sponsoredYn은 서버처럼 코드 유무로 */
const SPONSOR_CODE_REVIEW_FULFILL = [{
  match: /\/api\/v1\/yuunnmy\/review\/reviews\/[^/]+$/, method: 'GET',
  respond: async (route) => {
    const res = await route.fetch();
    const json = await res.json();
    const review = json && typeof json === 'object' && 'data' in json ? json.data : json;
    if (review && typeof review === 'object') Object.assign(review, { sponsoredYn: 'Y', sponsorCode: FAKE_SPONSOR_CODE });
    return route.fulfill({ response: res, json });
  },
}];
/* 협찬 코드가 있는 리뷰의 지어낸 초안: 맨 위 sponsorBanner 에 code 하나(협찬 문구 블록은 없다, T-40bg) */
const FAKE_DRAFT_SPONSOR_CODE = {
  ...FAKE_DRAFT_COPY,
  blocks: [
    { type: 'sponsorBanner', code: FAKE_SPONSOR_CODE, codeSummary: { linkHost: 'sponsor.example.test', links: 1, images: 1 } },
    ...FAKE_DRAFT_COPY.blocks,
  ],
};
/* 서버가 협찬 코드를 받지 않을 때(400 errors.sponsorCode)의 지어낸 응답 */
/* 화면은 sponsoredYn을 보내지 않는다(T-40bh, 서버가 코드 유무로 정한다). 보내면 다른 오류로 답해 expectText가 실패하게 한다 */
const SPONSOR_CODE_400_FULFILL = [{
  match: /\/api\/v1\/yuunnmy\/review\/reviews\/[^/]+$/, method: 'PATCH',
  respond: (route) => {
    const body = route.request().postDataJSON() ?? {};
    const errors = 'sponsoredYn' in body ? { sponsorCode: 'sponsoredYn을 보냈다(e2e)' } : { sponsorCode: '협찬 코드에 링크나 이미지가 없습니다.' };
    return route.fulfill({ status: 400, contentType: 'application/problem+json', body: JSON.stringify({ status: 400, code: 'COMMON400', detail: '요청 값이 올바르지 않습니다.', errors }) });
  },
}];

/*
 * 초안 비용(T-40bh)의 지어낸 usage. 숫자·모델 이름은 지어낸 값이다. API 호출(작가·편집장), CLI 호출(고치기, 실제 청구 없음),
 * 표에 없는 모델(가격 모름)과 실패한 호출을 하나씩 두고, 작가에게 추가 요청 판단(extraRequest, T-40bi) 한 줄도 넣는다
 */
const FAKE_USAGE_TOTAL = {
  inputTokens: 21000, outputTokens: 5200, cacheWriteTokens: 3000, cacheReadTokens: 9000, webSearches: 1,
  apiUsd: 0.0612, apiEquivUsd: 0.0934, apiCalls: 3, cliCalls: 1, failedCalls: 1, unpricedCalls: 1,
};
const FAKE_DRAFT_USAGE = {
  ...FAKE_DRAFT_COPY,
  usageTotal: FAKE_USAGE_TOTAL,
  editorReport: {
    ...FAKE_DRAFT_COPY.editorReport,
    extraRequest: { applied: false, note: '지어낸 판단: 위치가 없어 웹 검색 없이 썼습니다.' },
    usage: {
      priceTableVersion: 'fake-1', priceSource: 'fake',
      calls: [
        { step: 'review.photo.analysis', backend: 'api', model: 'fake-haiku', status: 'DONE', inputTokens: 4000, outputTokens: 600, cacheWriteTokens: 0, cacheReadTokens: 0, costUsd: 0, apiEquivUsd: 0 },
        { step: 'review.draft.write', backend: 'api', model: 'fake-writer', status: 'DONE', inputTokens: 9000, outputTokens: 2600, cacheWriteTokens: 3000, cacheReadTokens: 0, webSearches: 1, costUsd: 0.0612, apiEquivUsd: 0.0612 },
        { step: 'review.draft.edit', backend: 'api', model: 'fake-unknown-model', status: 'FAILED', inputTokens: 2000, outputTokens: 0, cacheWriteTokens: 0, cacheReadTokens: 0, costUsd: null, apiEquivUsd: null, warning: '가격표에 없는 지어낸 모델' },
        { step: 'review.draft.revise', backend: 'cli', model: 'fake-writer', status: 'DONE', inputTokens: 6000, outputTokens: 2000, cacheWriteTokens: 0, cacheReadTokens: 9000, costUsd: null, apiEquivUsd: 0.0322 },
      ],
      total: FAKE_USAGE_TOTAL,
    },
  },
};
const DRAFT_USAGE_FULFILL = [
  { match: /\/reviews\/[^/]+\/drafts$/, method: 'GET', data: [{ version: 1, status: 'DRAFT', title: '지어낸 초안 제목', rounds: 1, usageTotal: FAKE_USAGE_TOTAL }] },
  { match: /\/reviews\/[^/]+\/drafts\/1$/, method: 'GET', data: () => FAKE_DRAFT_USAGE },
];

/*
 * 리뷰 목록의 초안 상태(T-40bh)를 보이는 지어낸 목록. 처음에는 "지어낸 완료 가게"가 만드는 중이고, 새 리뷰 화면에 갔다 돌아오면
 * 초안이 끝나 "초안 완료 · 시각"과 "새" 표시가 붙는다. 나머지 둘은 계속 만드는 중·실패다. 링크는 누르지 않는다.
 * 답은 요청 횟수가 아니라 그 페이지가 새 리뷰 화면(컨셉 목록 요청)에 다녀왔는지로 정한다(T-65). dev(StrictMode)는 첫 화면에서
 * 목록을 두 번 읽는데, 횟수로 정하면 두 번째 답(완료)이 먼저 그려질 때 화면이 그 초안을 이미 본 것으로 적어 "새"가 끝내 안 생긴다
 */
const listLeftOnce = new WeakSet(); /* 새 리뷰 화면에 다녀온 page */
const FAKE_LIST_REVIEW = (id, storeName, extra) => ({
  reviewId: `01JFAKELISTREVIEW00000000${id}`, ownerUserId: '01JFAKEOWNER00000000000001', status: 'UPLOADED', storeName,
  photoCount: 3, latestDraftVersion: null, draftingYn: 'N', draftError: null, sponsoredYn: 'N',
  createdAt: '2026-12-21T09:00:00+09:00', modifiedAt: '2026-12-21T09:00:00+09:00', ...extra,
});
const REVIEW_LIST_STATUS_FULFILL = [{
  match: /\/api\/v1\/yuunnmy\/review\/reviews$/, method: 'GET',
  respond: (route) => route.fulfill({
    status: 200, contentType: 'application/json',
    body: JSON.stringify({
      success: true,
      data: [
        FAKE_LIST_REVIEW(1, '지어낸 완료 가게', !listLeftOnce.has(pageOf(route))
          ? { draftingYn: 'Y', draftStartedAt: '2026-12-21T14:00:00+09:00' }
          : { status: 'DRAFTED', latestDraftVersion: 1, latestDraftAt: '2026-12-21T14:05:00+09:00', modifiedAt: '2026-12-21T14:35:00+09:00' }),
        FAKE_LIST_REVIEW(2, '지어낸 만드는 중 가게', { draftingYn: 'Y', draftStartedAt: '2026-12-21T14:10:00+09:00' }),
        FAKE_LIST_REVIEW(3, '지어낸 실패 가게', { draftError: '지어낸 실패 이유' }),
      ],
    }),
  }),
}, {
  match: /\/api\/v1\/yuunnmy\/review\/concepts$/, method: 'GET',
  respond: (route) => { listLeftOnce.add(pageOf(route)); return route.fallback(); },
}];

/* 관리자 말투 가이드 화면의 지어낸 응답. 가이드 내용은 지어낸 마크다운 */
const FAKE_GUIDE = (version, status, extra = {}) => ({
  version, status, basedOnPostCount: 40, postFilter: { sources: ['ORIGINAL'], batchSize: 10, maxPosts: 100 },
  approvedAt: status === 'DRAFT' ? null : '2026-12-18T12:00:00+09:00', createdAt: `2026-12-1${version}T11:00:00+09:00`, modifiedAt: '2026-12-18T12:00:00+09:00', ...extra,
});
const ADMIN_STYLE_GUIDE_FULFILL = [
  { match: /\/review\/admin\/style-guides$/, method: 'GET', data: [FAKE_GUIDE(3, 'DRAFT'), FAKE_GUIDE(2, 'APPROVED'), FAKE_GUIDE(1, 'SUPERSEDED')] },
  {
    match: /\/review\/admin\/style-guides\/\d+$/, method: 'GET',
    data: FAKE_GUIDE(3, 'DRAFT', { content: '## 글 구성 순서\n- 지어낸 가이드 내용입니다.\n- <script>window.__xss = 4</script> 는 글로 보여야 한다.\n\n## 자주 쓰는 표현과 종결어미\n- 지어낸 표현' }),
  },
  { match: /\/review\/admin\/style-guide-runs$/, method: 'GET', data: [{ runId: '01JFAKERUN0000000000000001', status: 'RUNNING', startedAt: '2026-12-19T10:00:00+09:00', finishedAt: null, postCount: 40, batchCount: 4, doneBatches: 2, guideVersion: null, error: null }] },
  { match: /\/review\/admin\/collect-runs$/, method: 'GET', data: [{ runId: '01JFAKERUN0000000000000002', status: 'DONE', startedAt: '2026-12-19T08:00:00+09:00', finishedAt: '2026-12-19T08:20:00+09:00', limit: null, newCount: 3, skippedCount: 120, failedCount: 0, error: null }] },
];

/* 폰에서 한 번에 고르는 지어낸 사진 다섯 장(단색 PNG·지어낸 HEIC). 실제 사진이 아니다 */
const PICKED_PHOTOS = () => [
  { name: 'fake-1.png', mimeType: 'image/png', buffer: solidPng([232, 89, 12]) },
  { name: 'fake-2.jpg', mimeType: 'image/jpeg', buffer: solidPng([25, 113, 194]) },
  { name: 'fake-3.heic', mimeType: 'image/heic', buffer: fakeHeic() },
  { name: 'fake-4.png', mimeType: 'image/png', buffer: solidPng([47, 158, 68]) },
  { name: 'fake-5.png', mimeType: 'image/png', buffer: solidPng([134, 46, 156]) },
];

/* 앨범에서 한 번에 고르는 지어낸 사진: 찍은 날짜(2024-02-03)가 든 회색 JPEG, 날짜 없는 PNG, 올릴 수 없는 형식. 실제 사진이 아니다 */
const ALBUM_PHOTOS = () => [
  { name: 'fake-taken.jpg', mimeType: 'image/jpeg', buffer: takenJpeg('2024:02:03 10:20:30') },
  { name: 'fake-undated.png', mimeType: 'image/png', buffer: solidPng([25, 113, 194]) },
  { name: 'fake-other.gif', mimeType: 'image/gif', buffer: Buffer.from('GIF89a') },
];

/* 기프티콘 장면에서 고르는 지어낸 그림(단색, 세로로 긴 PNG)과 올릴 수 없는 형식. 실제 기프티콘·바코드가 아니다 */
const GIFTICON_IMAGES = () => [
  { name: 'fake-tall.png', mimeType: 'image/png', buffer: solidPng([12, 166, 120], 60, 120) },
  { name: 'fake-short.png', mimeType: 'image/png', buffer: solidPng([240, 140, 0], 90, 90) },
  { name: 'fake-other.gif', mimeType: 'image/gif', buffer: Buffer.from('GIF89a') },
];
const OPEN_GIFTICONS = [{ click: '앨범' }, { click: '기프티콘' }];
const OPEN_GIFTICON_EDIT = [...OPEN_GIFTICONS, { css: '.gifticon-card' }, { css: '[aria-label="기프티콘 메뉴"]' }, { click: '이름·만료일 고치기' }];
/*
 * 고치기 창을 연 사이 다른 멤버가 만료일을 2099-12-31로 바꿨다. 한 줄을 다시 읽는 요청(limit=120)의 첫 번째는 크게 보기를 열 때이고, 두 번째가 저장 직전이다.
 * reread가 'failed'면 저장 직전의 읽기에 500을 준다. 저장은 보낸 만료일(sent)이 맞을 때만 성공으로 답한다
 */
const GIFTICON_EDITED_BY_OTHER = ({ reread, sent }) => {
  const reads = new WeakMap(); /* page → 한 줄을 다시 읽은 횟수 */
  let row; /* 크게 보는 줄(첫 줄) */
  return [
    {
      match: /\/gifticons$/, method: 'GET',
      respond: async (route) => {
        if (new URL(route.request().url()).searchParams.get('limit') !== '120') return route.fallback();
        const page = pageOf(route);
        reads.set(page, (reads.get(page) ?? 0) + 1);
        const again = reads.get(page) > 1;
        if (again && reread === 'failed') return route.fulfill({ status: 500, contentType: 'application/problem+json', body: JSON.stringify({ status: 500, code: 'COMMON500' }) });
        const res = await route.fetch();
        const json = await res.json();
        [row] = json.data.gifticons;
        if (again) row.expireDate = '2099-12-31';
        return route.fulfill({ response: res, json });
      },
    },
    {
      match: /\/gifticons\/[^/]+$/, method: 'PUT',
      respond: (route) => {
        const body = route.request().postDataJSON();
        const ok = body.expireDate === sent;
        return route.fulfill(ok
          ? { status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { ...row, ...body } }) }
          : { status: 400, contentType: 'application/problem+json', body: JSON.stringify({ status: 400, code: 'FAKE400', detail: '다른 멤버가 고친 만료일을 지웠습니다(e2e).' }) });
      },
    },
  ];
};
const PICK_GIFTICONS = (count) => ({ files: ['.gifticons input[type="file"]', GIFTICON_IMAGES().slice(0, count)] });

/*
 * 앨범 창이 떠 있는 동안 캘린더 목록이 다시 읽히는 순서. 첫 요청(match, method)에 401을 주면 앱이 토큰을 새로 받고, 토큰이 바뀌어 목록을 다시 읽는다.
 * then은 다시 읽은 목록이다
 *   same       그대로
 *   gone       그 캘린더에서 빠졌다: 목록에는 지어낸 다른 캘린더만 있고, 보던 캘린더로 간 요청은 403이다
 *   added      지어낸 다른 캘린더가 맨 앞에 더해졌다
 *   reordered  처음부터 뒤에 있던 지어낸 다른 캘린더가 앞으로 왔다
 *   failed     목록을 받지 못했다
 * 다른 캘린더로 간 요청에는 성공으로 답해, 잘못 보내면 화면에 "올렸어요"나 "지웠어요"가 보이게 한다
 */
const OTHER_CALENDAR = { id: '01JFAKECALENDAR00000000001', calendarName: '지어낸 다른 캘린더', color: '#e8590c' };
const calendarsReread = (match, method, then) => {
  const gone = then === 'gone';
  const oldTokens = new WeakMap(); /* page → 처음 토큰 */
  const json = (route, status, body) => route.fulfill({ status, contentType: status < 400 ? 'application/json' : 'application/problem+json', body: JSON.stringify(body) });
  return [
    {
      match, method,
      respond: async (route) => {
        const page = pageOf(route);
        if (route.request().url().includes(OTHER_CALENDAR.id)) return json(route, 200, { success: true, data: {} });
        if (!oldTokens.has(page)) {
          oldTokens.set(page, route.request().headers().authorization.replace('Bearer ', ''));
          return json(route, 401, { status: 401, code: 'COMMON401' });
        }
        if (gone) await new Promise((r) => { setTimeout(r, 500); }); /* 목록이 먼저 닿아 다음 장을 보내기 전에 없어진 것을 안다 */
        return gone ? json(route, 403, { status: 403, code: 'PLAN002', detail: '지어낸 까닭으로 볼 수 없는 캘린더입니다.' }) : route.fallback();
      },
    },
    {
      match: /\/auth\/silent$/, method: 'POST',
      respond: async (route) => json(route, 200, { success: true, data: await api('POST', '/api/v1/auth/login', loginOf.get(oldTokens.get(pageOf(route)))) }),
    },
    {
      match: /\/plan\/calendars$/, method: 'GET',
      respond: async (route) => {
        const again = oldTokens.has(pageOf(route));
        if (then === 'same' || (!again && then !== 'reordered')) return route.fallback();
        if (gone) return json(route, 200, { success: true, data: [OTHER_CALENDAR] });
        if (then === 'failed') return json(route, 500, { status: 500, code: 'COMMON500' });
        const { data } = await (await route.fetch()).json();
        return json(route, 200, { success: true, data: again ? [OTHER_CALENDAR, ...data] : [...data, OTHER_CALENDAR] });
      },
    },
  ];
};

/*
 * 지어낸 다른 캘린더(빈 보관함)가 목록 뒤에 있다. 보던 캘린더의 "전체"는 늦게 답해, 다른 캘린더로 바꾼 뒤에 닿는다.
 * 보던 캘린더의 그림을 다른 캘린더 주소로 요청하는지는 장면의 noRequest가 본다
 */
const GIFTICON_OTHER_CALENDAR = [
  {
    match: /\/plan\/calendars$/, method: 'GET',
    respond: async (route) => {
      const res = await route.fetch();
      const json = await res.json();
      return route.fulfill({ response: res, json: { ...json, data: [...json.data, OTHER_CALENDAR] } });
    },
  },
  {
    match: /\/gifticons$/, method: 'GET',
    respond: async (route) => {
      if (new URL(route.request().url()).searchParams.get('used') === 'all') await new Promise((r) => { setTimeout(r, 1000); });
      return route.fallback();
    },
  },
  { match: new RegExp(`/${OTHER_CALENDAR.id}$`), method: 'GET', data: { ...OTHER_CALENDAR, members: [] } },
  { match: new RegExp(`/${OTHER_CALENDAR.id}/gifticons$`), method: 'GET', data: { gifticons: [], nextCursor: null } },
];

/* 빈 다른 캘린더의 앨범. 앞 캘린더의 사진을 다른 캘린더 주소로 요청하는지는 장면의 noRequest가 본다 */
const ALBUM_OTHER_CALENDAR = [
  GIFTICON_OTHER_CALENDAR[0],
  { match: new RegExp(`/${OTHER_CALENDAR.id}$`), method: 'GET', data: { ...OTHER_CALENDAR, members: [] } },
  { match: new RegExp(`/${OTHER_CALENDAR.id}/photos$`), method: 'GET', data: { photos: [], nextCursor: null } },
  { match: new RegExp(`/${OTHER_CALENDAR.id}/photo-(months|covers)$`), method: 'GET', data: [] },
];

/* 첫 올리기는 서버가 저장한 뒤 답만 끊는다(status를 주면 그 오류로 답한다). 다시 보낸 답이 먼저 저장한 것이 아니면(두 장이 됐으면) SAVED_TWICE가 화면에 남는다 */
const SAVED_TWICE = '같은 올리기를 두 번 저장했습니다(e2e).';
const posted = new WeakSet(); /* ANSWER_LOST가 올리기를 보낸 page. 그 뒤의 읽기가 "다시 읽기"다 */
const ANSWER_LOST = (match, status) => {
  const saved = new WeakMap(); /* page → 처음 저장한 id */
  return [{
    match, method: 'POST',
    respond: async (route) => {
      const page = pageOf(route);
      posted.add(page);
      const res = await route.fetch();
      if (!res.ok()) return route.fulfill({ response: res });
      const { data: { id } } = await res.json();
      if (!saved.has(page)) {
        saved.set(page, id);
        return status ? route.fulfill({ status, contentType: 'application/problem+json', body: JSON.stringify({ status, code: 'COMMON500', detail: '지어낸 서버 오류입니다.' }) }) : route.abort();
      }
      return id === saved.get(page)
        ? route.fulfill({ response: res })
        : route.fulfill({ status: 409, contentType: 'application/problem+json', body: JSON.stringify({ status: 409, code: 'FAKE409', detail: SAVED_TWICE }) });
    },
  }];
};

/* 그날 사진 창에서 이력을 펼 때 목록이 다시 읽힌다. 고르지 않은 캘린더로 올리면 WRONG_CALENDAR가 화면에 남는다 */
const WRONG_CALENDAR = '고르지 않은 캘린더로 보냈습니다.';
const DAY_PHOTOS_REREAD = (then) => [
  ...calendarsReread(/\/photo-logs$/, 'GET', then),
  { match: new RegExp(`/${OTHER_CALENDAR.id}/days/[^/]+/photos$`), method: 'POST', status: 409, problem: { code: 'FAKE409', detail: WRONG_CALENDAR } },
];
/* 올리기를 보낸 뒤의 첫 읽기(답을 못 받아 다시 읽기)만 끊는다. ANSWER_LOST와 함께 쓴다 */
const REREAD_LOST = (match) => {
  const done = new WeakSet();
  return {
    match, method: 'GET',
    respond: (route) => {
      const page = pageOf(route);
      if (!posted.has(page) || done.has(page)) return route.fallback();
      done.add(page);
      return route.abort();
    },
  };
};
/* 올리기를 보낸 뒤의 읽기를 ms만큼 늦게 답한다. ANSWER_LOST와 함께 쓴다 */
const REREAD_SLOW = (match, ms) => ({
  match, method: 'GET',
  respond: async (route) => {
    if (posted.has(pageOf(route))) await new Promise((r) => { setTimeout(r, ms); });
    return route.fallback();
  },
});
const DAY_PHOTOS_PATH = /\/days\/[^/]+\/photos$/;
const UNSURE = '올라갔을 수도 있어요. 목록을 먼저 확인해 주세요.';
const SLOW_TWICE = '연결이 느려 올리지 못했어요. Wi-Fi처럼 더 빠른 연결에서 다시 시도해 주세요.';
const OPEN_DAY_PHOTOS = [{ css: '.calendar-cell.selected' }, { css: '.day-sheet-btn:has-text("사진")' }];
/*
 * 그만둔 뒤의 장면: 첫 장은 2초 뒤에 ending대로 끝낸다('saved' 저장, 'failed' 거절, 'unknown' 답을 잃고 다시 읽기도 실패).
 * 둘째 요청은 "다시 시도"라 서버로 보낸다. 그만두어 보내지 않은 장이 섞이면 셋째 요청이 되어 SENT_SKIPPED가 남는다.
 * ending이 'saved'면 다시 시도가 없으므로 둘째 요청부터 SENT_SKIPPED다
 */
/* 앞서 한 주간 → 월간 바꾸기가 앞 페이지 구실을 한다. 창을 닫은 뒤의 뒤로 가기 한 번에 주간으로 돌아가면 기록에 헛도는 칸이 없다 */
const WEEK_THEN_MONTH = [{ css: '.calendar-view-switch [role="radio"]:has-text("주간")' }, { css: '.calendar-view-switch [role="radio"]:has-text("월간")' }];
const LEFT_TO_WEEK = [{ back: true }, { focus: '.calendar-view-switch [role="radio"][aria-checked="true"]:has-text("주간")' }];
/* 일정 저장이 401을 받고 다시 받은 토큰은 다른 사용자의 것이다. 새로 연 화면은 처음 토큰으로 로그인돼 진짜 API를 쓴다 */
const USER_CHANGES = () => {
  let first;
  const other = `h.${Buffer.from(JSON.stringify({ sub: 'e2e-fake-other' })).toString('base64url')}.s`;
  return [
    {
      match: /\/plan\/events$/, method: 'POST',
      respond: (route) => {
        first = (route.request().headers().authorization ?? '').replace(/^Bearer /, '');
        return route.fulfill({ status: 401, contentType: 'application/problem+json', body: JSON.stringify({ status: 401, code: 'E2E401' }) });
      },
    },
    {
      match: /\/api\/v1\/auth\/silent$/, method: 'POST',
      respond: (route, calls) => route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { accessToken: calls === 1 ? other : first } }) }),
    },
  ];
};
const NO_DIALOG = 'body:not(:has([role="dialog"])) [aria-label="캘린더 옵션"]';
const OPEN_WEEK = { css: '.calendar-view-switch [role="radio"]:has-text("주간")' };
/* 지어낸 Pink 기간. 내 기록(어제~오늘)에 예정(내일~모레)이 이어지고, 상대 기간은 앞 주에서 넘어와 오늘 겹친다 */
const FAKE_PERIODS = [
  {
    match: /\/plan\/period\/predictions$/, method: 'GET',
    data: () => [-1, 0, 1, 2].map((offset) => ({ date: kstDateTime(offset, 0).slice(0, 10), type: 'PERIOD', predicted: offset > 0, markerId: null, markerType: null })),
  },
  {
    match: /\/plan\/period\/shared$/, method: 'GET',
    data: () => [{ userId: 'e2e-fake-partner', nickname: '지어낸 상대', startDate: kstDateTime(-7, 0).slice(0, 10), endDate: kstDateTime(0, 0).slice(0, 10), predicted: false }],
  },
];
/* 이름이 긴 상대의 하루짜리 예정이 내 기록과 겹친다. 이름만 줄고 "Pink"와 "예정"은 남아야 한다 */
const FAKE_LONG_NAME = [FAKE_PERIODS[0], {
  match: /\/plan\/period\/shared$/, method: 'GET',
  data: () => [{ userId: 'e2e-fake-long', nickname: '이름이 아주 길게 지어낸 상대', startDate: kstDateTime(0, 0).slice(0, 10), endDate: kstDateTime(0, 0).slice(0, 10), predicted: true }],
}];
/* Pink가 어디에도 없다: 월간 칸과 막대, 주간 막대와 목록, 날짜 단추의 이름 */
const NO_PINK = 'body:not(:has(.shared-period-bar)):not(:has(.period-day)):not(:has(.week-list-period)):not(:has([data-day][aria-label*="Pink"])) [aria-label="캘린더 옵션"]';
const PINK_SHOWN = '.week-head-day[aria-label*="지어낸 상대 Pink 기간"], .week-list-day:has-text("지어낸 상대 Pink 기간")';
/* 설정 답을 앨범을 열 때까지 붙잡아, Pink 기록이 먼저 온 화면을 만든다. 붙잡은 답은 화면(page)마다 따로 둔다 */
const LATE_SETTINGS = (showPeriodYn) => {
  const heldBy = new WeakMap();
  const answer = (route) => route.fulfill({
    status: 200, contentType: 'application/json',
    body: JSON.stringify({ success: true, data: { showHolidaysYn: 'Y', showAnniversariesYn: 'Y', showPeriodYn, defaultCycleLength: null, historyCycleCount: null, notificationTime: '09:00:00' } }),
  });
  return [
    {
      match: /\/plan\/settings$/, method: 'GET',
      respond: (route) => {
        const page = route.request().frame().page();
        const held = heldBy.get(page) ?? [];
        heldBy.set(page, held);
        if (held.open) return answer(route);
        held.push(route);
        return undefined;
      },
    },
    {
      match: /\/plan\/calendars\/[^/]+\/photos$/, method: 'GET',
      respond: async (route) => {
        const held = heldBy.get(route.request().frame().page()) ?? [];
        held.open = true;
        await Promise.all(held.splice(0).map(answer));
        return route.fallback();
      },
    },
  ];
};
/* 설정 답이 앨범을 열 때까지 모두 실패하고 그 뒤로는 온다. 저장은 창마다 기억한다 */
const SETTINGS_RECOVER = () => {
  const opened = new WeakSet();
  const [read, save] = SETTINGS_KEPT({});
  return [
    save,
    {
      ...read,
      respond: (route) => (opened.has(pageOf(route))
        ? read.respond(route)
        : route.fulfill({ status: 500, contentType: 'application/problem+json', body: JSON.stringify({ status: 500, code: 'COMMON500' }) })),
    },
    { match: /\/plan\/calendars\/[^/]+\/photos$/, method: 'GET', respond: (route) => { opened.add(pageOf(route)); return route.fallback(); } },
  ];
};
/*
 * 저장된 설정을 창마다 지어내 기억한다. 화면은 이 값을 읽고, 저장하면 서버처럼 보낸 칸만 바뀐다.
 *   lost   첫 저장은 저장하고 답만 끊는다
 *   leaves 첫 저장은 저장하지도 답하지도 않고, 앨범을 열면 화면에 pagehide 를 보낸다. 떠날 때의 저장이 닿으면 같은 사용자로 화면을 새로 연다.
 *          정말 떠나는 문서가 보낸 요청은 여기서 지어낸 답으로 받지 못해(CI 에서 확인), 화면을 둔 채 이벤트만 보낸다
 */
const SETTINGS_KEPT = ({ lost = false, leaves = false }) => {
  const tabs = new WeakMap();
  const tabOf = (route) => {
    const page = pageOf(route);
    if (!tabs.has(page)) {
      tabs.set(page, { saves: 0, left: false, data: { showHolidaysYn: 'Y', showAnniversariesYn: 'Y', showPeriodYn: 'Y', defaultCycleLength: null, historyCycleCount: null, notificationTime: '09:00' } });
    }
    return tabs.get(page);
  };
  const answer = (route, data) => route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data }) });
  return [
    { match: /\/plan\/settings$/, method: 'GET', respond: (route) => answer(route, tabOf(route).data) },
    {
      match: /\/plan\/settings$/, method: 'PATCH',
      respond: (route) => {
        const tab = tabOf(route);
        tab.saves += 1;
        if (leaves && tab.saves === 1) return undefined;
        tab.data = { ...tab.data, ...route.request().postDataJSON() };
        if (lost && tab.saves === 1) return route.abort('connectionreset');
        if (!tab.left) return answer(route, tab.data);
        const page = pageOf(route);
        const token = (route.request().headers().authorization ?? '').replace(/^Bearer /, '');
        return answer(route, tab.data)
          .then(() => page.goto(`${new URL(page.url()).origin}/?accessToken=${encodeURIComponent(token)}`))
          .catch(() => {});
      },
    },
    {
      match: /\/plan\/calendars\/[^/]+\/photos$/, method: 'GET',
      respond: (route) => {
        const tab = tabOf(route);
        if (!leaves || tab.left) return route.fallback();
        tab.left = true;
        return pageOf(route).evaluate(() => { window.dispatchEvent(new Event('pagehide')); }).catch(() => {});
      },
    },
  ];
};
const PLAN_OPTIONS = '[aria-label="캘린더 옵션"]';
const SETTINGS_UNREAD = '설정을 불러오지 못했어요. 새로고침해 주세요.';
/* 못 읽은 까닭 글이 "Pink 주기 표시" 스위치의 설명으로 이어져 있다 */
const PINK_DESCRIBED = `xpath=//label[contains(., "Pink 주기 표시")][.//input/@aria-describedby = //p[contains(., "${SETTINGS_UNREAD}")]/@id]`;
const SWITCHED_OFF = (label) => ({ focus: `.toggle-row:has-text("${label}"):has(input:enabled:not(:checked))` });
const SAVE_FAILED_TOAST = '.mw-toast[role="alert"]:has-text("설정을 저장하지 못했어요. 잠시 뒤 다시 시도해 주세요.")';
/* 월간과 주간에서 아직 없는 것을 본 뒤, 앨범을 열어 설정 답을 놓아 주고 주간으로 돌아온다 */
const PINK_WAITS = [{ focus: NO_PINK }, OPEN_WEEK, { focus: NO_PINK }, { css: '.plan-view-tab:has-text("앨범")' }, { css: '.plan-view-tab:has-text("일정 캘린더")' }];
const PERIODS_ASKED = [/\/plan\/period\/predictions\?/, /\/plan\/period\/shared\?/];
/*
 * 기기 글자를 크게 본 화면. 뿌리 글자 크기만 키운다(앱의 글자 크기는 모두 rem이다).
 * 첫 문서를 지어내 답하면 브라우저가 로컬 API 요청을 막으므로, 앱의 첫 스크립트 끝에 한 줄을 더한다
 */
const BIG_TEXT = (percent) => ({
  match: /^\/src\/main\.jsx$/, method: 'GET',
  respond: async (route) => {
    const res = await route.fetch();
    return route.fulfill({ response: res, body: `${await res.text()}\n;document.documentElement.style.fontSize = '${percent}%';\n` });
  },
});
const EVENT_TITLE = '[role="dialog"] input.form-input';
/* 캘린더 설정의 별명 칸은 마지막 글 칸이다 */
const NICKNAME = '[role="dialog"] .form-row:has-text("내 별명") input';
const OPEN_NEW_EVENT = { css: '[data-tour="new-event"]' };
/*
 * 사진·음성·글로 일정 추가. 로컬 스택에는 Claude 키가 없어 이 기능이 꺼져 있으므로 답을 모두 지어낸다. 실제 일정·사진·음성이 아니고 Claude를 부르지 않는다.
 * rows는 서버에 남은 뽑기, results는 올린 뒤 물을 때마다 차례로 덮는 값이다(다 쓰면 계속 뽑는 중). 뽑기는 화면(page)마다 따로 둔다
 */
const EXTRACT_CALENDARS = [{ id: 'e2e-fake-home', calendarName: '지어낸 가족', color: '#3172E0' }, { id: 'e2e-fake-work', calendarName: '지어낸 회사', color: '#2F9E44' }];
const EXTRACT_CARD = (id, extra) => ({
  id, status: 'OPEN', memo: null, startDt: '2027-01-15T14:00:00', endDt: '2027-01-15T15:00:00', allDayYn: 'N',
  calendarId: 'e2e-fake-home', color: null, unsureFields: [], sourceLine: '1월 15일 오후 2시 지어낸 모임', eventId: null, ...extra,
});
const EXTRACT_ROW = (id, extra = {}) => ({ id, kind: 'text', status: 'PENDING', failCode: null, transcript: null, retryYn: 'N', createDt: '2027-01-04T03:00:00', items: [], ...extra });
const EXTRACT_FOUND = {
  status: 'READY', transcript: '1월 15일 오후 2시 지어낸 모임\n16일은 지어낸 여행이고, 병원은 다음 주쯤',
  items: [
    EXTRACT_CARD('a', { title: '지어낸 모임', memo: '지어낸 카페 2층' }),
    EXTRACT_CARD('b', { title: '지어낸 여행', startDt: '2027-01-16T00:00:00', endDt: '2027-01-17T00:00:00', allDayYn: 'Y', sourceLine: '16일은 지어낸 여행이고' }),
    EXTRACT_CARD('c', { title: '지어낸 병원 예약', startDt: '2027-01-20T10:00:00', endDt: '2027-01-20T11:00:00', calendarId: null, unsureFields: ['startDt', 'endDt'], sourceLine: '병원은 다음 주쯤' }),
  ],
};
const FAKE_EXTRACT = ({ rows = [], results = [], access = { enabled: true, image: true, audio: true, text: true }, refuse, refuseAfter = 0 } = {}) => {
  const kept = new WeakMap();
  const give = (route, data, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify({ success: true, data }) });
  return [
    { match: /\/plan\/calendars$/, method: 'GET', data: EXTRACT_CALENDARS },
    { match: /\/plan\/events$/, method: 'GET', data: [] },
    {
      match: /\/plan\/extractions(\/|$)/,
      respond: async (route) => {
        const page = pageOf(route);
        if (!kept.has(page)) kept.set(page, { rows: structuredClone(rows), results: structuredClone(results) });
        const mine = kept.get(page);
        const method = route.request().method();
        const [id, , itemId, action] = new URL(route.request().url()).pathname.split('/extractions')[1].split('/').filter(Boolean);
        if (id === 'access') return give(route, access);
        if (!id && method === 'GET') return give(route, mine.rows);
        if (!id) {
          if (refuse) {
            await new Promise((done) => { setTimeout(done, refuseAfter); });
            return route.fulfill({ status: refuse.status, contentType: 'application/problem+json', body: JSON.stringify(refuse) });
          }
          mine.rows.unshift(EXTRACT_ROW('e2e-fake-new'));
          return give(route, mine.rows[0], 202);
        }
        const row = mine.rows.find((x) => x.id === id);
        if (!itemId) {
          if (row.status === 'PENDING') Object.assign(row, mine.results.shift());
          return give(route, row);
        }
        const item = row.items.find((x) => x.id === itemId);
        const body = route.request().postDataJSON() ?? {};
        Object.assign(item, body, { unsureFields: item.unsureFields.filter((name) => !(name in body)) });
        if (action !== 'save') return give(route, item);
        Object.assign(item, { status: 'SAVED', eventId: `e2e-fake-event-${itemId}` });
        return give(route, { id: item.eventId, title: item.title, calendarId: item.calendarId, startDt: item.startDt, endDt: item.endDt, allDayYn: item.allDayYn, assignees: [] });
      },
    },
  ];
};
const OPEN_EXTRACT = { css: '.extract-open' };
const EXTRACT_CARDS = EXTRACT_ROW('e2e-fake-left', EXTRACT_FOUND);
const EXTRACT_STOPPED = EXTRACT_ROW('e2e-fake-stopped', { kind: 'audio', status: 'FAILED', failCode: 'STT_FAILED', retryYn: 'Y' });
const EXTRACT_TEXT = '1월 15일 오후 2시 지어낸 모임';
const SEND_TEXT = [OPEN_EXTRACT, { click: '글 붙여 넣기' }, { focusedOn: '#extract-text' }, { fill: ['#extract-text', EXTRACT_TEXT] }, { css: '.extract-actions .btn-primary' }];
const EXTRACT_TALL = { mobile: true, tall: { css: '.extract-body button, .extract-file, .extract-body select, .extract-transcript summary', min: 44, widths: [320, 360, 390] } };
/* 창은 넘친 것을 제 안에서 스크롤하므로 페이지의 가로 넘침으로는 드러나지 않는다 */
const EXTRACT_SHAPE = [EXTRACT_TALL, { mobile: true, fits: { css: '.extract-body', widths: [320, 390] } }];
/* 브라우저 실행 인자는 모든 앱이 함께 쓰므로, 마이크만 앱의 첫 스크립트 끝에서 소리 없는 가짜로 바꾼다 */
const MIC = (script) => ({
  match: /^\/src\/main\.jsx$/, method: 'GET',
  respond: async (route) => {
    const res = await route.fetch();
    return route.fulfill({ response: res, body: `${await res.text()}\n;${script}\n` });
  },
});
const FAKE_MIC = MIC("Object.defineProperty(navigator, 'mediaDevices', { configurable: true, value: { getUserMedia: async () => new AudioContext().createMediaStreamDestination().stream } });");
const NO_MIC = MIC(`Object.defineProperty(navigator, 'mediaDevices', { configurable: true, value: { getUserMedia: async () => { throw new DOMException('made up', 'NotAllowedError'); } } });
Object.defineProperty(navigator, 'permissions', { configurable: true, value: undefined });`);
const SENT_SKIPPED = '그만두어 보내지 않을 장을 보냈습니다(e2e).';
const sentSkipped = (route) => route.fulfill({ status: 409, contentType: 'application/problem+json', body: JSON.stringify({ status: 409, code: 'FAKE409', detail: SENT_SKIPPED }) });
const STOP_ENDING = (ending) => [
  {
    match: DAY_PHOTOS_PATH, method: 'POST',
    respond: async (route, n) => {
      if (n > (ending === 'saved' ? 1 : 2)) return sentSkipped(route);
      if (n > 1) return route.fallback();
      await new Promise((r) => { setTimeout(r, 2000); });
      if (ending === 'saved') return route.fallback();
      if (ending === 'failed') return route.fulfill({ status: 413, contentType: 'application/problem+json', body: JSON.stringify({ status: 413, code: 'PLAN047', detail: '지어낸 까닭으로 큽니다.' }) });
      posted.add(pageOf(route));
      return route.abort();
    },
  },
  REREAD_LOST(DAY_PHOTOS_PATH),
];
/*
 * 올리기 전 목록을 읽는 사이에 그만둔다. 목록 읽기를 모두 4초 늦춘다. 사진 창은 열 때 읽은 것이 끝난 뒤에 고른다.
 * 보낼 수 있는 것은 sends번까지이고, 그보다 많이 보내면 SENT_SKIPPED가 남는다
 */
const SLOW_LIST = (sends) => [
  { match: DAY_PHOTOS_PATH, method: 'GET', respond: async (route) => { await new Promise((r) => { setTimeout(r, 4000); }); return route.fallback(); } },
  { match: DAY_PHOTOS_PATH, method: 'POST', respond: (route, n) => (n > sends ? sentSkipped(route) : route.fallback()) },
];
const NONE_SENT = '올린 사진이 없어요. 2장은 올리지 않았어요.';
const PREPARING = '올릴 준비를 하고 있어요…';
const STOP_UPLOAD = [{ click: '그만두기' }, { click: '그만 올리기' }, { wait: 3000 }];
const START_ALBUM = [{ click: '앨범' }, { files: ['.album input[type="file"]', ALBUM_PHOTOS().slice(0, 2)] }, { click: '올리기' }];
const DAY_RESULT = (text) => ({ focus: `.day-photo-upload-line:has-text("${text}") ~ .day-photo-upload-failures button:has-text("다시 시도")` });
const ALBUM_RESULT = (text, button) => ({ focus: `.myworld-dialog:has(.album-upload-progress:text-is("${text}")) .btn-primary:text-is("${button}")` });
const ONE_FAILED_ONE_SKIPPED = '1장을 올리지 못했어요. 1장은 올리지 않았어요.';
const ONE_UNKNOWN_ONE_SKIPPED = '1장은 올라갔는지 알 수 없어요. 목록을 확인해 주세요. 1장은 올리지 않았어요.';
const PICK_DAY_PHOTOS = (count) => ({ files: ['.day-photo-sheet input[type="file"]', ALBUM_PHOTOS().slice(0, count)] });
const DAY_PHOTO_TARGET = '.day-photo-upload-target';

/*
 * notify 화면의 지어낸 알림. 알림은 다른 서비스가 스트림에 보내야 생기므로 화면은 지어낸 응답으로 찍는다(스트림에 넣어 보는 것은 verifier).
 * id는 ULID 모양의 가짜 값이고 순서가 곧 보여 주는 순서다. 본문의 태그는 화면이 글자로만 넣는지 보려는 것이다.
 */
const NOTIFY_ID = (n) => `01JFAKENOTIFY${String(n).padStart(13, '0')}`;
const FAKE_NOTIFICATION = (n, occurredAt, title, extra = {}) => ({
  id: NOTIFY_ID(n), service: 'plan', type: 'calendar.fake', title, body: '', path: '', level: 'info', occurredAt, readYn: 'Y', readAt: '2026-12-23T03:00:00Z', ...extra,
});
const NOTIFY_ROOMS = (planUnread, more = []) => ({
  unreadCount: planUnread + 12,
  rooms: [
    { service: 'plan', unreadCount: planUnread, last: { id: NOTIFY_ID(6), title: '지어낸 송년 모임이 내일 19:00에 있어요', occurredAt: '2026-12-23T01:30:00Z' } },
    { service: 'invest', unreadCount: 12, last: { id: NOTIFY_ID(40), title: '지어낸 종목이 목표가에 닿았다는 아주 긴 제목으로 한 줄 말줄임을 확인한다 지어낸 종목이 목표가에 닿았다', occurredAt: '2026-12-22T06:10:00Z' } },
    { service: 'blog', unreadCount: 0, last: { id: NOTIFY_ID(30), title: '지어낸 글에 댓글이 달렸어요', occurredAt: '2026-12-03T02:00:00Z' } },
    { service: 'system', unreadCount: 0, last: { id: NOTIFY_ID(20), title: '지어낸 점검 안내', occurredAt: '2025-12-30T02:00:00Z' } },
    ...more,
  ],
});
const NOTIFY_ROOM_ITEMS = [
  FAKE_NOTIFICATION(6, '2026-12-23T01:30:00Z', '지어낸 송년 모임이 내일 19:00에 있어요', { path: '/?eventId=FAKE-EVENT', level: 'important', readYn: 'N', readAt: null, body: '장소: 지어낸 식당 2층\n준비물: 없음' }),
  FAKE_NOTIFICATION(5, '2026-12-23T00:10:00Z', '누를 수 없는 지어낸 알림', { path: '//evil.example.test/x', readYn: 'N', readAt: null, body: '<b>굵게</b> <img src=x onerror="window.__xss=5"> 는 글자로 보여야 한다' }),
  FAKE_NOTIFICATION(4, '2026-12-22T09:00:00Z', '지어낸 달력에 초대받았어요', { path: '/calendars/FAKE-CALENDAR' }),
  FAKE_NOTIFICATION(3, '2026-12-22T03:00:00Z', '아주 긴 지어낸 본문', { body: `${'줄바꿈 없이 길게 이어지는 지어낸 본문입니다. '.repeat(12)}\n\n둘째 문단: ${'verylongwordwithoutanyspaces'.repeat(6)}` }),
  FAKE_NOTIFICATION(2, '2026-12-21T12:00:00Z', '지어낸 일정이 바뀌었어요', { path: '/?eventId=FAKE-EVENT-2', body: '14:00 → 15:30' }),
  FAKE_NOTIFICATION(1, '2026-12-21T01:00:00Z', '본문 없는 지어낸 알림'),
];
const NOTIFY_ROOMS_MATCH = /\/api\/v1\/notify\/rooms$/;
const NOTIFY_LIST_MATCH = /\/api\/v1\/notify\/rooms\/[^/]+\/notifications$/;
const NOTIFY_READ = { match: /\/api\/v1\/notify\/rooms\/[^/]+\/read$/, method: 'POST', data: { service: 'plan', unreadCount: 0 } };
const notifyJson = (route, data) => route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data }) });
/*
 * notify 실시간 연결(GET /stream). 지어낸 방 목록을 실제 서버의 unread 이벤트가 덮어쓰지 않게 모든 notify 화면에서 지어낸다.
 * 보통은 응답을 보류한다(붙는 중: 화면에 아무 표시도 없고 30초 주기 읽기가 돈다).
 * route.fulfill 은 본문을 한 번에 주고 닫으므로, 이벤트를 넣는 화면은 "이벤트를 주고 닫는 연결"을 이어서 쓴다(화면은 조용히 다시 붙는다).
 */
const NOTIFY_STREAM_MATCH = /\/api\/v1\/notify\/stream$/;
const NOTIFY_STREAM_IDLE = { match: NOTIFY_STREAM_MATCH, method: 'GET', respond: () => new Promise(() => {}) };
const notifySse = (route, events) => route.fulfill({
  status: 200, contentType: 'text/event-stream',
  body: events.map(([event, data, id]) => `${id ? `id: ${id}\n` : ''}event: ${event}\ndata: ${JSON.stringify(data)}\n\n`).join(''),
});
/* 위를 읽는 중에 새 알림이 오는 화면: 맨 위 알림의 "지우기"를 누르면(목록이 맨 위로 올라간다) 그 요청을 신호로 둘째 연결이 새 알림을 보낸다 */
const NOTIFY_TALL_ROOM = Array.from({ length: 12 }, (_, i) => FAKE_NOTIFICATION(12 - i, `2026-12-${i < 6 ? 23 : 22}T0${(11 - i) % 9}:00:00Z`, `지어낸 알림 ${12 - i}`, { body: '지어낸 본문\n둘째 줄' }));
const NOTIFY_LIVE = { id: NOTIFY_ID(13), service: 'plan', title: '위를 읽는 중에 온 지어낸 알림', body: '', path: '', level: 'info', occurredAt: '2026-12-23T09:30:00Z' };
const notifyGates = new WeakMap();
const notifyGate = (page) => {
  if (!notifyGates.has(page)) {
    let open;
    const opened = new Promise((resolve) => { open = resolve; });
    notifyGates.set(page, { opened, open });
  }
  return notifyGates.get(page);
};
const NOTIFY_NEW_BELOW_FULFILL = [
  { match: NOTIFY_ROOMS_MATCH, method: 'GET', data: NOTIFY_ROOMS(0) },
  { match: NOTIFY_LIST_MATCH, method: 'GET', data: { items: NOTIFY_TALL_ROOM, hasNext: false, nextBefore: NOTIFY_ID(1) } },
  NOTIFY_READ,
  {
    match: /\/api\/v1\/notify\/notifications\/[^/]+$/, method: 'DELETE',
    respond: (route) => { notifyGate(pageOf(route)).open(); return notifyJson(route, null); },
  },
  {
    match: NOTIFY_STREAM_MATCH, method: 'GET',
    respond: async (route, n) => {
      const unread = ['unread', { unreadCount: 13, rooms: [{ service: 'blog', unreadCount: 0 }, { service: 'invest', unreadCount: 12 }, { service: 'plan', unreadCount: 1 }, { service: 'system', unreadCount: 0 }] }];
      if (n === 1) return notifySse(route, [['unread', { ...unread[1], unreadCount: 12, rooms: unread[1].rooms.map((r) => (r.service === 'plan' ? { ...r, unreadCount: 0 } : r)) }]]);
      if (n > 2) return undefined;
      await notifyGate(pageOf(route)).opened;
      /* 같은 알림을 두 번 보낸다: 화면에는 한 번만 보이고 "새 알림 1개"여야 한다 */
      return notifySse(route, [['notification', NOTIFY_LIVE, NOTIFY_LIVE.id], unread, ['notification', NOTIFY_LIVE, NOTIFY_LIVE.id], unread]);
    },
  },
];

/* 블로그 글 화면의 지어낸 글(T-133b). 목차 강조와 다크의 초록 바탕 글자를 본다. 본문 렌더러는 글을 열 때 늦게 불러온다 */
const BLOG_FILLER = Array.from({ length: 6 }, (_, i) => `지어낸 문단 ${i + 1}. 화면을 확인하려고 채운 글이에요.`).join('\n\n');
const BLOG_POST_PATH = (slug) => new RegExp(`/api/v1/blog/posts/${slug}$`);
const BLOG_FAKE_POST = (slug, title, headings, extra = {}) => ({
  match: BLOG_POST_PATH(slug), method: 'GET',
  data: {
    slug, title, categoryCode: 'FAKE', categoryName: '지어낸 분류', seriesCode: '', seriesTitle: '', seriesOrder: 0,
    publishDateText: '2026년 12월 1일', readingMinutes: 3, prNumber: 0, tags: [], summary: '', markdownUrl: `/api/v1/blog/posts/${slug}.md`,
    body: headings.length
      ? headings.map((h, i) => `## ${h}\n\n${BLOG_FILLER}${i === 0 ? '\n\n:::steps\n1. 지어낸 첫 단계\n2. 지어낸 둘째 단계\n:::' : ''}`).join('\n\n')
      : BLOG_FILLER,
    toc: headings.map((h) => ({ id: h.replaceAll(' ', '-'), text: h, level: 2 })),
    prevInSeries: null, nextInSeries: null, related: [], ...extra,
  },
});
const BLOG_FAKE_COMMENTS = {
  match: /\/api\/v1\/blog\/posts\/toc-[a-z-]+\/comments$/, method: 'GET',
  data: { open: true, count: 1, comments: [{ id: 'FAKE-COMMENT', authorName: '지어낸 손님', body: '지어낸 댓글이에요', createdText: '2026년 12월 2일', member: false, edited: false, deleted: false, replies: [] }] },
};
const BLOG_FAKE_POSTS = [
  BLOG_FAKE_POST('toc-first', '지어낸 첫 글', ['첫째 절', '둘째 절', '셋째 절'], { nextInSeries: { slug: 'toc-second', title: '지어낸 둘째 글' } }),
  BLOG_FAKE_POST('toc-second', '지어낸 둘째 글', ['다른 절', '마지막 절']),
  BLOG_FAKE_POST('toc-none', '제목이 없는 지어낸 글', []),
  BLOG_FAKE_COMMENTS,
];
const BLOG_FAKE_DRAFT = {
  match: /\/api\/v1\/blog\/admin\/posts\/FAKE-POST$/, method: 'GET',
  data: {
    postId: 'FAKE-POST', status: 'DRAFT', statusName: '초안', public: false, title: '지어낸 초안', slug: 'toc-draft', summary: '', categoryCode: '',
    seriesCode: '', seriesOrder: 0, prNumber: 0, tags: [], body: '지어낸 본문', publishDate: '', publishDateText: '', publicUrl: '',
  },
};
const BLOG_TOC_ON = (id) => ({ focus: `.toc li.active > a[href="#${id}"]` });

/*
 * 로그인 화면(auth)의 소셜 흐름. 제공자 목록과 대기 정보는 지어낸 답이고, 소셜 버튼이 여는 게이트웨이 주소도 여기서 답해 실제 제공자에는 가지 않는다.
 * 값은 모두 지어낸 것이다
 */
const authStub = (route, body) => route.fulfill({ status: 200, contentType: 'text/html; charset=utf-8', body: `<!doctype html><meta name="viewport" content="width=device-width"><link rel="icon" href="data:,"><title>지어낸 화면</title><main>${body}</main>` });
const socialProviders = (...names) => ({ match: /\/oauth2\/providers$/, method: 'GET', data: names });
const SOCIAL_START = { match: /\/oauth2\/authorization\/[a-z]+$/, method: 'GET', respond: (route) => authStub(route, `지어낸 소셜 시작 화면 ${new URL(route.request().url()).pathname}`) };
const AUTH_PENDING = /\/api\/v1\/auth\/oauth\/pending\/[^/]+$/;
const pendingAnswer = (status, provider, extra = {}) => ({ match: AUTH_PENDING, method: 'GET', data: { status, provider, email: 'ma***@example.com', nickname: '', ...extra } });
const PENDING_PATH = (status) => `/?oauth_pending=made-up-pending&status=${status}`;
/*
 * 로그인한 뒤 돌아가는 앱(redirect_uri 가 없으면 관리자 화면)의 자리. 그 앱은 이 묶음에 떠 있지 않을 수 있어 화면만 지어낸다.
 * 브라우저에 남은 로그인 쿠키로 진짜 게이트웨이에 silent 로그인을 해 보고, 돌아온 주소와 결과를 글로 적는다. 주소의 쿼리 값은 적지 않는다.
 * 요청은 이 화면이 아니라 컨텍스트가 보낸다. Chromium 은 지어낸 화면이 localhost 로 보내는 요청을 막는다
 */
const LOGIN_LANDING = {
  match: /^\/$/, method: 'GET',
  respond: async (route) => {
    const url = route.request().url();
    if (new URL(url).origin !== 'http://localhost:5178') return route.fallback();
    const res = await pageOf(route).context().request.post(`${gateway}/api/v1/auth/silent`);
    const token = res.ok() ? (await res.json()).data?.accessToken : null;
    const { origin, pathname, search } = new URL(url);
    return authStub(route, `<p>돌아온 주소 [${origin}${pathname}${search ? ' 쿼리 있음' : ''}]</p><p>${token ? '로그인됨' : `로그인 안 됨 (${res.status()})`}</p>`);
  },
};

/* 없는 아이디는 실행마다 새로 짓는다. auth 는 틀린 로그인을 아이디별로 세므로 같은 스택에서 여러 번 돌려도 쌓이지 않는다 */
const UNKNOWN_LOGIN_ID = `nobody-${Date.now().toString(36)}`;

/* 로그인 화면에 허용 목록 밖의 돌아갈 주소를 준다. 그 주소는 여기서 답해 바깥으로 나가지 않는다 */
const OUTSIDE_PATH = `/?redirect_uri=${encodeURIComponent('https://outside.example.test/outside-landing')}`;
const OUTSIDE_LANDING = { match: /^\/outside-landing$/, method: 'GET', respond: (route) => authStub(route, `바깥 화면 [${new URL(route.request().url()).origin}]`) };
/* 누르기와, 다음에 보여야 할 것을 기다리는 조작 */
const tap = (css) => ({ css });
const until = (css) => ({ css, shown: true });
const SUBMIT = 'form button:not([type="button"])';

/*
 * 홈의 개발자 센터(/developer, T-159d). 키, 비밀번호, 이름은 모두 지어낸 것이고 키 API의 답도 지어낸다.
 * 가짜 서버는 창마다 목록을 기억한다: 만들면 목록에 들어가고 끊으면 빠진다
 */
const DEV_KEY = `mwk_${'e2eFake'.repeat(7).slice(0, 43)}`;
const DEV_TYPED = `지어낸 값 ${Date.now().toString(36)}`;
const DEV_NAME = '지어낸 새 키';
const DEV_SCOPES = [{ scope: 'notify:send', description: '내 알림 방에 알림 보내기' }];
const DEV_TWO_SCOPES = [...DEV_SCOPES, { scope: 'fake:read', description: '지어낸 둘째 일' }];
const DEV_KEYS = [
  { id: '01JFAKEKEY0000000000000002', name: '지어낸 집 PC 백업 스크립트가 끝나면 알리는 아주 긴 이름의 키', keyPrefix: 'mwk_Fak2', scopes: ['notify:send'], createDt: '2026-12-30T09:10:11', lastUsedDt: '2026-12-31T08:05:00' },
  { id: '01JFAKEKEY0000000000000001', name: '지어낸 서버', keyPrefix: 'mwk_Fak1', scopes: ['notify:send'], createDt: '2026-12-29T21:00:00', lastUsedDt: null },
];
const devNewKey = (name, scopes) => ({ id: '01JFAKEKEY0000000000000003', name, keyPrefix: DEV_KEY.slice(0, 8), scopes, createDt: '2026-12-31T10:00:00', lastUsedDt: null });
const devJson = (route, status, body, headers = {}) => route.fulfill({
  status, contentType: status < 400 ? 'application/json' : 'application/problem+json', body: JSON.stringify(body),
  headers: { 'access-control-allow-origin': '*', 'access-control-expose-headers': 'Retry-After', ...headers },
});
const devProblem = (status, code, detail, retryAfter) => (route) => devJson(route, status, { status, code, detail }, retryAfter ? { 'Retry-After': String(retryAfter) } : {});
/*
 * 키 원문과 비밀번호가 저장소·쿠키·주소·콘솔에 나타나면 예외를 던진다(장면이 실패한다).
 * 원문이 문서나 입력 칸 어디에든 있는지는 html[data-key]의 shown, gone으로, 복사한 것이 원문인지는 html[data-copied]로 알린다
 */
const watchDevSecrets = (key, password, copyFails) => {
  document.currentScript.remove();
  navigator.clipboard.writeText = async (text) => {
    if (copyFails) throw new DOMException('지어낸 거절', 'NotAllowedError');
    document.documentElement.dataset.copied = text === key ? 'key' : 'other';
  };
  const secrets = [key, password];
  const check = (where, text) => { if (secrets.some((secret) => text.includes(secret))) throw new Error(`키나 비밀번호가 ${where}에 남았다`); };
  for (const level of ['debug', 'log', 'info', 'warn', 'error']) {
    const write = console[level].bind(console);
    console[level] = (...args) => { write(...args); check('콘솔', args.map(String).join(' ')); };
  }
  setInterval(() => {
    const inputs = [...document.querySelectorAll('input')].map((el) => el.value).join(' ');
    document.documentElement.dataset.key = (document.documentElement.outerHTML + inputs).includes(key) ? 'shown' : 'gone';
    check('브라우저 저장소', JSON.stringify([{ ...localStorage }, { ...sessionStorage }]));
    check('쿠키나 주소', decodeURIComponent(document.cookie + window.location.href));
  }, 100);
};
const devCenter = ({ scopes = DEV_SCOPES, keys = DEV_KEYS, create, list, css = '', copyFails = false } = {}) => {
  const lists = new WeakMap();
  const pageOf = (route) => route.request().frame().page();
  const now = (route) => lists.get(pageOf(route)) ?? keys;
  const add = (route) => {
    const { name, scopes: chosen, password } = route.request().postDataJSON();
    if (name !== DEV_NAME || chosen.length !== 1 || password !== DEV_TYPED) return devProblem(400, 'E2E400', '지어낸 서버가 모르는 요청이다')(route);
    lists.set(pageOf(route), [devNewKey(name, chosen), ...now(route)]);
    return null;
  };
  return [
    {
      match: /^\/developer$/, method: 'GET',
      respond: async (route) => {
        const html = await (await route.fetch()).text();
        const head = `<head><style>${css}</style><script>(${watchDevSecrets})(${JSON.stringify(DEV_KEY)}, ${JSON.stringify(DEV_TYPED)}, ${copyFails});</script>`;
        return route.fulfill({ status: 200, contentType: 'text/html; charset=utf-8', body: html.replace('<head>', () => head) });
      },
    },
    { match: /\/api-keys\/scopes$/, method: 'GET', data: scopes },
    { match: /\/api-keys$/, method: 'GET', respond: (route) => (list ? list(route) : devJson(route, 200, { success: true, data: now(route) })) },
    {
      match: /\/api-keys$/, method: 'POST',
      respond: (route) => (create ? create(route, () => add(route)) : add(route) ?? devJson(route, 201, { success: true, data: { ...now(route)[0], key: DEV_KEY } })),
    },
    {
      match: /\/api-keys\/[^/]+$/, method: 'DELETE',
      respond: (route) => {
        const id = route.request().url().split('/').pop();
        lists.set(pageOf(route), now(route).filter((k) => k.id !== id));
        return devJson(route, 200, { success: true, data: null });
      },
    },
  ];
};
const DEV_CREATE_COUNT = (count) => ({ method: 'POST', match: /\/api-keys$/, count });
const DEV_SUBMIT = '[role="dialog"] button[type="submit"]';
const DEV_PASSWORD_INPUT = '[role="dialog"] input[type="password"]';
const DEV_NAME_INPUT = '[role="dialog"] input[type="text"]';
const DEV_OPEN_CREATE = [tap('button:text-is("새 키 만들기")'), until(DEV_NAME_INPUT)];
const DEV_FILL = [...DEV_OPEN_CREATE, { fill: [DEV_NAME_INPUT, DEV_NAME] }, { fill: [DEV_PASSWORD_INPUT, DEV_TYPED] }];
/* 비밀번호 칸에서 Enter를 꾹 누른다. 요청은 한 번이어야 한다 */
const DEV_CREATE = [...DEV_FILL, { focus: DEV_PASSWORD_INPUT }, { hold: 'Enter' }];
const DEV_CREATED = [...DEV_CREATE, until('html[data-key="shown"]'), until('[role="dialog"] h2:has-text("키를 만들었어요")')];
/* 실패한 뒤: 창과 이름은 남고 비밀번호 칸은 비었다 */
const DEV_KEPT = [{ valueIs: [DEV_NAME_INPUT, DEV_NAME] }, { valueIs: [DEV_PASSWORD_INPUT, ''] }];
const DEV_OPEN_REVOKE = [tap('button[aria-label="지어낸 서버 끊기"]'), until('[role="dialog"]')];
const DEV_MISMATCH_TEXT = '비밀번호가 맞지 않아요.';
const DEV_ONCE = '이 창을 닫으면 다시 볼 수 없어요.';
/* "키 복사"의 설명이 만든 창의 제목과 경고를 가리키는지. 낭독기가 포커스와 함께 읽는다 */
const DEV_COPY_DESCRIBED = [
  until('button:text-is("키 복사")[aria-describedby*="-done-title"][aria-describedby*="-done-once"]'),
  until('[id$="-done-title"]:text-is("키를 만들었어요")'),
  until(`[id$="-done-once"]:has-text("${DEV_ONCE}")`),
];
const DEV_WIDTHS = [320, 390, 1280];
const DEV_MAIN_OK = [{ fitsWidth: true }, { tall: { css: 'main button', min: 44, widths: DEV_WIDTHS } }];
const DEV_DIALOG_OK = [{ fits: { css: '.dev-form', widths: DEV_WIDTHS } }, { tall: { css: '[role="dialog"] button', min: 44, widths: DEV_WIDTHS } }];
const devFailure = (name, create, extra) => ({ name, path: '/developer', only: 'mobile', fulfill: devCenter({ create }), requestCount: DEV_CREATE_COUNT(1), ...extra });
/*
 * 화면 목록. 화면 하나는 { name, path?, actions?, mock?, seed?, anonymous? }.
 *   actions: 순서대로 실행한다. { click: '텍스트' } | { css: '선택자' } | { noHash: true }(주소의 # 뒤에 값이 없는지 본다) | { fill: ['선택자', '값'] } | { press: '키' } | { wait: ms }
 *            | { files: ['선택자', [{ name, mimeType, buffer }]] } (파일 고르기 칸에 지어낸 파일을 넣는다)
 *            | { select: ['선택자', '항목 글'] } (select 에서 그 글의 항목을 고른다) | { selected: ['선택자', '항목 글'] } (고른 항목이 그 글인지 본다)
 *            | { allDisabled: '선택자' } (그 안의 입력칸·select·textarea가 모두 disabled 이거나 readonly 인지 본다: 읽기 전용 화면)
 *            | { valueIs: ['선택자', '값'] } (입력칸의 값이 그 값인지 본다: 목록으로 나갔다 다시 열어 서버에 남은 값을 본다)
 *            | { scroll: 'bottom' | px } (창을 내린다. 이 조작이 있으면 전체 페이지가 아니라 보이는 화면만 찍어, 떠 있는 공통 머리가 본문 위에 놓인 모습을 남긴다)
 *            | { headerOpaque: true } (공통 머리 .app-header가 화면 맨 위에 붙어 있고 바탕이 불투명해 아래 본문 글을 가리는지 본다)
 *            | { fitsWidth: true } (문서가 창의 폭을 넘지 않는지 본다. 폰 변형은 넘치면 창이 함께 넓어져 summary의 overflowX가 0이다)
 *            | { clearOf: ['아이콘 선택자', '입력칸 선택자'] } (입력칸 왼쪽에 얹은 아이콘이 글자가 시작하는 자리와 겹치지 않는지 본다)
 *            | { twice: '선택자' } (같은 자리를 빠르게 두 번 누른다) | { hold: '키' } (키를 꾹 눌러 repeat를 보낸다)
 *            | { signIn: true } (로컬 스택에 새 사용자를 만들고, 열린 로그인 화면의 아이디·비밀번호 칸에 그 값을 넣어 "로그인"을 누른다)
 *            | { tall: { css, min, widths } } (폭마다 찾은 요소의 높이가 모두 min 이상인지 본다)
 *            | { fits: { css, widths } } (폭마다 css 와 그 안의 모든 요소가 창의 안쪽 폭을 넘지 않는지 본다)
 *            | { clock: ms } (화면의 시계를 멈추고 그만큼만 앞으로 돌린다. 0 이면 멈추기만 한다) | { lines: { css, max } } (글이 max 줄을 넘지 않는지 본다)
 *            | { back: true } (브라우저의 뒤로 가기) | { pinch: '선택자' } (그 요소 위에서 두 손가락을 벌린 뒤 한 손가락으로 왼쪽으로 민다. 휴대폰 화면만)
 *   mock: 'error' 면 DATA 요청에 500, 'loading' 이면 응답을 보류한 채 찍는다.
 *   fulfill: [{ match, method?, status?, data?, problem?, respond? }] 이면 그 요청만 지어낸 응답으로 바꾼다(실제 서버로 만들 수 없는 화면).
 *            data 는 { success: true, data } 로 감싸고, problem 은 그대로 problem+json 으로 준다. 이 화면의 오류는 세지 않는다.
 *            respond(route, n) 이면 n번째(1부터) 요청마다 직접 답한다(route.fallback() 은 실제 서버로, 답하지 않으면 응답 보류).
 *   seed: true 면 찍기 전에 API로 데이터를 만든다(SEED[앱]). 글자면 SEED[그 이름].
 *   anonymous: true 면 로그인하지 않고 연다.
 *   login: 'silent' 면 주소에 토큰을 붙이지 않고, 브라우저에 로그인 쿠키만 넣고 연다. 앱이 보낸 silent 요청을 붙잡아 두고 checking 글
 *            (기본 '로그인 확인 중')이 보이는지 본 뒤 놓아 주고, 로그인된 본문(main)에 글이 있는지 본다.
 *          'none' 이면 쿠키 없이 열어 로그인 화면으로 가는지 본다. stays: '글' 이면 로그인 없이 보는 앱이라 그 글이 든 본문에 머무르는지 본다.
 *          둘 다 데스크톱 라이트 한 장만 찍는다. auth 를 뺀 모든 앱에 하나씩 있어야 한다(--self-test 가 본다).
 *   user: '이름' 이면 앱의 users[이름]()이 만든 사용자로 연다(정회원 가입 전 상태 같은 화면).
 *   noRequest: 정규식이면 그 경로로 나간 요청을 페이지 오류로 센다(관리자 아닌 사용자의 관리자 API 같은 것).
 *   requestCount: { method, match, count } 면 경로가 match 에 맞는 그 요청이 꼭 count 번 나가야 한다.
 *   expectRequest: 정규식 목록이면 경로+쿼리가 각각에 맞는 요청이 한 번 이상 나가야 한다(사진 크기 같은 것).
 *   expectText: 화면 글에 있어야 하는 말(여럿이면 목록). noText: 화면 글과 문서 제목에 없어야 하는 말 목록.
 * 앱의 join 은 사용자를 만들 때 부르는 가입 API, enroll(token) 은 가입이 승인을 거쳐야 하는 앱의 가입 절차다.
 */
const APPS = {
  auth: {
    port: 5173,
    anonymousOnly: true,
    /* 캡처에서 가리는 곳: 값이 든 아이디 칸. 빈 칸은 자리표시 글이 보이게 그대로 찍는다 */
    mask: '#auth-login-id:not(:placeholder-shown), #auth-register-id:not(:placeholder-shown)',
    /* 화면이 정해졌는지 보는 조건. 맞은 뒤에도 통신이 잠잠해지고 늦은 오류가 드러날 때까지는 다른 앱처럼 지켜본다. 카드가 그려지고 소셜 제공자 목록을 읽었다 */
    ready: () => !!document.querySelector('.auth-card') && !document.querySelector('.auth-social-area--pending'),
    /* 장면마다 새 컨텍스트가 다시 받는 바깥 글꼴은 한 번만 받아 나눠 쓴다 */
    sharedFonts: true,
    scenes: [
      { name: 'login', expectText: ['myworld 통합 계정으로 로그인하세요.', '회원가입'] },
      { name: 'register', actions: [tap('button:text-is("회원가입")'), { focus: 'input[placeholder="표시 이름"]' }], expectText: 'myworld 통합 계정을 만드세요.' },
      { name: 'login-error', actions: [{ fill: ['input[placeholder="아이디"]', UNKNOWN_LOGIN_ID] }, { fill: ['input[type="password"]', 'Wrong-pass-1!'] }, tap(SUBMIT), until('text=아이디 또는 비밀번호가 맞지 않아요.'), { wait: 1200 }], expectText: '아이디 또는 비밀번호가 맞지 않아요.' },
      { name: 'login-empty', actions: [tap('form button:text-is("로그인")'), until('text=아이디와 비밀번호를 입력해 주세요.')], expectText: '아이디와 비밀번호를 입력해 주세요.' },
      { name: 'login-success', only: 'mobile', fulfill: [LOGIN_LANDING], actions: [{ signIn: true }, { focus: 'main:has-text("돌아온 주소")' }, { noHash: true }], expectText: ['돌아온 주소 [http://localhost:5178/]', '로그인됨'] },
      { name: 'login-outside-redirect', path: OUTSIDE_PATH, only: 'mobile', fulfill: [LOGIN_LANDING, OUTSIDE_LANDING], actions: [{ signIn: true }, { focus: 'main:has-text("돌아온 주소")' }, { noHash: true }], expectText: ['돌아온 주소 [http://localhost:5178/]', '로그인됨'] },
      { name: 'social-both', fulfill: [socialProviders('google', 'kakao')], expectText: ['또는', 'Google로 계속', '카카오로 계속'] },
      { name: 'social-google-only', fulfill: [socialProviders('google')], expectText: ['또는', 'Google로 계속'], noText: ['카카오로 계속'] },
      { name: 'social-none', fulfill: [socialProviders()], expectText: '회원가입', noText: ['또는', 'Google로 계속', '카카오로 계속'] },
      { name: 'social-google-start', only: 'mobile', fulfill: [socialProviders('google', 'kakao'), SOCIAL_START], actions: [tap('button:has-text("Google로 계속")'), until('text=지어낸 소셜 시작 화면')], expectText: '지어낸 소셜 시작 화면 /oauth2/authorization/google' },
      { name: 'social-kakao-start', only: 'mobile', fulfill: [socialProviders('google', 'kakao'), SOCIAL_START], actions: [tap('button:has-text("카카오로 계속")'), until('text=지어낸 소셜 시작 화면')], expectText: '지어낸 소셜 시작 화면 /oauth2/authorization/kakao' },
      { name: 'oauth-confirm', path: PENDING_PATH('existing'), fulfill: [pendingAnswer('existing', 'KAKAO', { nickname: '지어낸이' })], expectText: ['연동된 계정이 있어요', '지어낸이', '이 계정으로 로그인', '다른 방법으로 로그인'] },
      { name: 'oauth-link', path: PENDING_PATH('link'), fulfill: [pendingAnswer('link', 'GOOGLE')], expectText: ['같은 이메일의 계정이 있어요', '이 계정에 잇기', '잇지 않고 돌아가기'] },
      { name: 'oauth-register', path: PENDING_PATH('new'), fulfill: [pendingAnswer('new', 'GOOGLE')], actions: [{ focus: 'input[placeholder="표시 이름을 입력해 주세요"]' }], expectText: ['Google로 가입', '처음 오셨군요', '가입 완료'] },
      { name: 'oauth-register-empty', path: PENDING_PATH('new'), fulfill: [pendingAnswer('new', 'GOOGLE')], actions: [tap('button:text-is("가입 완료")'), until('text=닉네임을 입력해 주세요.')], expectText: '닉네임을 입력해 주세요.' },
      { name: 'oauth-expired', path: PENDING_PATH('existing'), fulfill: [{ match: AUTH_PENDING, method: 'GET', status: 410, problem: { code: 'AUTH018' } }], actions: [until('text=인증 세션이 만료됐어요.')], expectText: ['인증 세션이 만료됐어요.', 'myworld 통합 계정으로 로그인하세요.'] },
      { name: 'server-down', mockAll: 'error', actions: [{ fill: ['input[placeholder="아이디"]', 'nobody-here'] }, { fill: ['input[type="password"]', 'Wrong-pass-1!'] }, tap(SUBMIT), until('.auth-notice'), { wait: 800 }] },
    ],
  },
  home: {
    port: 5180,
    env: { VITE_API_URL: gateway, VITE_AUTH_UI_URL: AUTH_UI },
    scenes: [
      { name: 'services', anonymous: true },
      { name: 'loading', anonymous: true, mock: 'loading' },
      { name: 'error', anonymous: true, mock: 'error' },
      /* 로그인 없이 보는 앱이라 확인 중에도 본문이 그대로 보인다. 로그인된 것은 더보기의 로그아웃으로 안다. 이어서 더보기로 개발자 센터에 들어간다(키 API는 진짜) */
      {
        name: 'silent-login', login: 'silent', checking: '개인 서비스 포털',
        actions: [{ css: '.header-more-btn' }, until('button:text-is("로그아웃")'), tap('button:text-is("개발자 센터")'), until('h1:text-is("개발자 센터")'), until('text=아직 만든 키가 없어요.')],
        expectText: ['내 계정으로 MyWorld API를 부르는 키를 만들어요.', '아직 만든 키가 없어요.'],
      },
      { name: 'login-none', login: 'none', stays: '개인 서비스 포털', actions: [{ css: '.header-more-btn' }], noText: ['로그아웃', '개발자 센터'] },
      {
        name: 'developer-login-none', path: '/developer', anonymous: true, only: 'mobile',
        fulfill: [{ match: /^\/$/, method: 'GET', respond: (route) => route.fulfill({ status: 200, contentType: 'text/html; charset=utf-8', body: `<!doctype html><title>로그인</title><main>${LOGIN_STUB_TEXT}</main>` }) }],
        actions: [until(`text=${LOGIN_STUB_TEXT}`)], expectText: LOGIN_STUB_TEXT, noRequest: /\/api-keys/,
      },
      {
        name: 'developer', path: '/developer', fulfill: devCenter(), actions: DEV_MAIN_OK,
        expectText: ['mwk_Fak1…', '내 알림 방에 알림 보내기', '2026-12-30', '2026-12-31 08:05', '아직 안 씀', 'X-Api-Key: <키>', 'title', 'body', 'level', 'dedupeKey', '1분에 60번', '비밀번호나 인증 코드는 알림에 넣지 마세요', '키가 새면 바로 끊으세요'],
      },
      { name: 'developer-320', path: '/developer', only: 'mobile', width: 320, fulfill: devCenter(), actions: DEV_MAIN_OK },
      { name: 'developer-large', path: '/developer', fulfill: devCenter({ css: LARGE_TEXT }), actions: [{ fitsWidth: true }, { tall: { css: 'main button', min: 44, widths: DEV_WIDTHS } }] },
      { name: 'developer-320-large', path: '/developer', only: 'mobile', width: 320, fulfill: devCenter({ css: LARGE_TEXT }), actions: [{ fitsWidth: true }] },
      { name: 'developer-list-error', path: '/developer', only: 'mobile', fulfill: devCenter({ list: devProblem(500, 'E2E500', '지어낸 오류') }), actions: [until('button:text-is("다시 시도")'), tap('button:text-is("다시 시도")'), { focusedOn: '#dev-keys-title' }, until('button:text-is("다시 시도")')], expectText: '키 목록을 불러오지 못했어요.' },
      {
        name: 'developer-create', path: '/developer', fulfill: devCenter(), requestCount: DEV_CREATE_COUNT(0),
        actions: [...DEV_OPEN_CREATE, { focusedOn: DEV_NAME_INPUT }, until('[role="dialog"] input[type="checkbox"]:checked'), ...DEV_DIALOG_OK, { focus: DEV_NAME_INPUT }],
        expectText: ['지금 비밀번호', '키가 만들어지면 알림으로 알려 드려요.'],
      },
      { name: 'developer-create-320-large', path: '/developer', only: 'mobile', width: 320, fulfill: devCenter({ css: LARGE_TEXT }), actions: [{ focus: 'button:text-is("새 키 만들기")' }, { press: 'Enter' }, until(DEV_NAME_INPUT), ...DEV_DIALOG_OK] },
      {
        name: 'developer-two-scopes', path: '/developer', only: 'mobile', fulfill: devCenter({ scopes: DEV_TWO_SCOPES }), requestCount: DEV_CREATE_COUNT(0),
        actions: [...DEV_FILL, until('[role="dialog"]:not(:has(input:checked))'), tap(DEV_SUBMIT), { focusedOn: '[role="dialog"] input[type="checkbox"]' }],
        expectText: ['지어낸 둘째 일', '할 수 있는 일을 하나 이상 골라 주세요.'],
      },
      {
        name: 'developer-sending', path: '/developer', only: 'mobile', fulfill: devCenter({ create: () => new Promise(() => {}) }), requestCount: DEV_CREATE_COUNT(1),
        actions: [...DEV_FILL, { twice: DEV_SUBMIT }, { press: 'Enter' }, { press: 'Escape' }, { allDisabled: '[role="dialog"]' }, until(`${DEV_SUBMIT}:disabled`), { valueIs: [DEV_PASSWORD_INPUT, ''] }],
        expectText: '만드는 중…',
      },
      {
        name: 'developer-created', path: '/developer', fulfill: devCenter(), requestCount: DEV_CREATE_COUNT(1),
        actions: [...DEV_CREATED, { focusedOn: 'button:text-is("키 복사")' }, ...DEV_COPY_DESCRIBED, until('html:not([data-copied])'), { press: 'Escape' }, until('html[data-key="shown"]'), ...DEV_DIALOG_OK],
        expectText: [DEV_ONCE, DEV_KEY, `X-Api-Key: ${DEV_KEY}`],
      },
      { name: 'developer-created-320-large', path: '/developer', only: 'mobile', width: 320, fulfill: devCenter({ css: LARGE_TEXT, copyFails: true }), actions: [{ focus: 'button:text-is("새 키 만들기")' }, { press: 'Enter' }, { wait: 300 }, ...DEV_CREATED.slice(DEV_OPEN_CREATE.length), { press: 'Enter' }, until('text=복사하지 못해 글을 골라 두었어요.'), ...DEV_DIALOG_OK], expectText: DEV_ONCE },
      {
        name: 'developer-created-closed', path: '/developer', only: 'mobile', fulfill: devCenter(), requestCount: DEV_CREATE_COUNT(1),
        actions: [...DEV_CREATED, { press: 'Enter' }, until('html[data-copied="key"]'), until('text=복사했어요.'), { focus: 'button:text-is("닫기")' }, { press: 'Enter' }, until('html[data-key="gone"]'), until(`h3:text-is("${DEV_NAME}")`), { focused: '새 키 만들기' }, { wait: 300 }],
        expectText: [`${DEV_KEY.slice(0, 8)}…`, DEV_NAME], noText: [DEV_KEY, DEV_KEY.slice(0, 9), DEV_ONCE],
      },
      devFailure('developer-password-wrong', devProblem(400, 'AUTH058', '지어낸 서버 문구'), { actions: [...DEV_CREATE, until(`text=${DEV_MISMATCH_TEXT}`), { focusedOn: `${DEV_PASSWORD_INPUT}[aria-invalid="true"]` }, ...DEV_KEPT] }),
      devFailure('developer-429-auth', devProblem(429, 'AUTH060', '지어낸 서버 문구', 790), { actions: [...DEV_CREATE, until('[role="alert"]'), ...DEV_KEPT], expectText: '14분 뒤에 다시 해 주세요.', noText: [DEV_MISMATCH_TEXT] }),
      devFailure('developer-429-gateway', devProblem(429, 'GATEWAY429', '지어낸 서버 문구', 20), { actions: [...DEV_CREATE, until('[role="alert"]'), ...DEV_KEPT], expectText: '잠시 뒤에 다시 해 주세요.', noText: [DEV_MISMATCH_TEXT] }),
      devFailure('developer-no-password', devProblem(403, 'AUTH059', '비밀번호가 있는 계정만 API 키를 만들 수 있어요.'), { actions: [...DEV_CREATE, until('[role="alert"]')], expectText: '비밀번호가 있는 계정만 API 키를 만들 수 있어요.' }),
      devFailure('developer-limit', devProblem(409, 'AUTH053', 'API 키는 10개까지 만들 수 있어요. 쓰지 않는 키를 끊고 다시 만들어 주세요.'), { actions: [...DEV_CREATE, until('[role="alert"]')], expectText: 'API 키는 10개까지 만들 수 있어요.' }),
      /* 서버는 키를 만들었는데 답이 끊겼다. 목록을 다시 읽어 그 키가 보인다 */
      devFailure('developer-lost', (route, add) => { add(); return route.abort('connectionreset'); }, {
        actions: [...DEV_CREATE, until(`h3:text-is("${DEV_NAME}")`), { focused: '새 키 만들기' }], expectText: '키가 만들어졌을 수도 있으니 아래 목록에 모르는 키가 있으면 끊고 새로 만들어 주세요.',
      }),
      { name: 'developer-revoke', path: '/developer', fulfill: devCenter(), actions: [...DEV_OPEN_REVOKE, ...DEV_DIALOG_OK], expectText: ['지어낸 서버 키를 끊을까요?', '되돌릴 수 없어요'] },
      {
        name: 'developer-revoked', path: '/developer', only: 'mobile', fulfill: devCenter(),
        actions: [{ focus: 'button[aria-label="지어낸 서버 끊기"]' }, { press: 'Enter' }, until('[role="dialog"]'), { press: 'Tab' }, { focused: '끊기' }, { press: 'Enter' }, until('text=키를 끊었어요.'), { focused: '내 API 키' }, { wait: 300 }],
        noText: ['지어낸 서버', 'mwk_Fak1'],
      },
    ],
  },
  portfolio: {
    port: 5174,
    join: '/api/v1/membership/join',
    scenes: [
      { name: 'empty' },
      { name: 'list', seed: true },
      { name: 'list-table', seed: true, actions: [{ css: '[data-tour="view-toggle"] button:last-child' }] },
      { name: 'new', actions: [{ css: '[data-tour="new-portfolio"]' }, { wait: 400 }] },
      { name: 'edit', seed: 'portfolio-dated', only: 'mobile', actions: [{ css: '.btn-edit' }, { tall: { css: '.btn-clear-date', min: 44, widths: [390] } }] },
      /* 바꾼 것 없이 저장하면 창이 바로 닫힌다. 둘째 누름과 꾹 누른 Enter가 뒤의 카드에 닿으면 창이 떠 포커스가 카드의 수정 단추에 있지 않다 */
      { name: 'edit-twice', seed: 'portfolio-dated', noText: ['포트폴리오 수정', '닫기'], actions: [{ css: '.btn-edit' }, { focus: '.modal-footer .btn-primary' }, { twice: '.modal-footer .btn-primary' }, { focusedOn: '.btn-edit' }] },
      { name: 'edit-enter-twice', seed: 'portfolio-dated', noText: ['포트폴리오 수정'], actions: [{ css: '.btn-edit' }, { press: 'Enter' }, { press: 'Enter' }, { wait: 500 }, { focusedOn: '.btn-edit' }, { css: '.btn-edit' }, { hold: 'Enter' }, { wait: 300 }, { focusedOn: '.btn-edit' }] },
      /* 글자 200%: 가장 좁은 폭(검색 칸의 돋보기)과 눕힌 폰 두 폭(머리말). 721의 넘침은 글꼴에 따라 달라, 단추가 "+"만 남았는지도 본다 */
      { name: 'big-text-320', seed: true, only: 'mobile', width: 320, fulfill: [BIG_TEXT(200)], actions: [{ fitsWidth: true }, { clearOf: ['.search-icon', '.search-input'] }] },
      { name: 'big-text-667', seed: true, only: 'mobile', width: 667, noText: ['+ 새 포트폴리오'], fulfill: [BIG_TEXT(200)], actions: [{ fitsWidth: true }] },
      { name: 'big-text-721', seed: true, only: 'mobile', width: 721, noText: ['+ 새 포트폴리오'], fulfill: [BIG_TEXT(200)], actions: [{ fitsWidth: true }] },
      { name: 'loading', mock: 'loading' },
      { name: 'error', mock: 'error' },
      { name: 'silent-login', login: 'silent' },
      { name: 'login-none', login: 'none' },
    ],
  },
  invest: {
    port: 5175,
    join: '/api/v1/invest/membership/join',
    scenes: [
      { name: 'dashboard' },
      { name: 'holdings', expectText: '증권사별 자산', noText: ['매수', '매도', '적용 환율', '토스 결제환율', 'NaN', 'undefined'], fulfill: investDashboard(INVEST_TWO_ACCOUNTS) },
      { name: 'holdings-no-rate', expectText: '환율을 받지 못해 해외 종목은 합계에서 빠졌어요', noText: ['증권사별 자산', 'NaN', 'undefined'], fulfill: investDashboard(INVEST_NO_RATE) },
      {
        name: 'holdings-detail-focus', expectText: '지어낸종목 18', noText: ['← 뒤로', 'NaN', 'undefined'], fulfill: INVEST_DETAIL_FULFILL,
        actions: [
          { select: [HOLDINGS_SORT, '이름 순'], mobile: true }, { focus: LOW_HOLDING }, { scrollAt: 'keep' }, { press: 'Enter' }, { wait: 500 }, { focusedOn: DETAIL_NAME }, { scrollAt: 'top' },
          { press: 'Escape' }, { wait: 500 }, { focusedOn: LOW_HOLDING }, { scrollAt: 'kept' },
          { css: LOW_HOLDING }, { focusedOn: DETAIL_NAME }, { click: '← 뒤로' }, { focusedOn: LOW_HOLDING }, { scrollAt: 'kept' },
          { css: STOCK_SEARCH }, { fill: ['.stock-search-input', '지어낸'] }, { wait: 800 }, { css: '.stock-dropdown-item' }, { focusedOn: DETAIL_NAME }, { scrollAt: 'top' },
          { press: 'Escape' }, { wait: 500 }, { focusedOn: STOCK_SEARCH }, { scrollAt: 'kept' }, { selected: [HOLDINGS_SORT, '이름 순'], mobile: true },
        ],
      },
      /* 상세 위에 열린 머리말 메뉴와 도움말은 Escape로 그것만 닫힌다 */
      {
        name: 'holdings-detail-menus', expectText: '내 보유 현황', noText: ['NaN', 'undefined'], fulfill: INVEST_DETAIL_FULFILL,
        actions: [
          { css: LOW_HOLDING }, { focusedOn: DETAIL_NAME },
          { css: '.header-more-btn' }, { focus: '.header-more-dropdown button' }, { press: 'Escape' }, { wait: 500 }, { focus: 'body:not(:has(.header-more-dropdown)) .stock-page-stock-name' },
          { css: '.app-header .myworld-onboarding-trigger' }, { focus: '.myworld-onboarding-overlay button' }, { press: 'Escape' }, { wait: 500 }, { focus: 'body:not(:has(.myworld-onboarding-overlay)) .stock-page-stock-name' },
        ],
      },
      /* 폰에서 끊긴 채 맨 아래까지 내린다. 마지막 카드가 떠 있는 안내 위로 다 올라와야 한다 */
      { name: 'stream-lost-bottom', only: 'mobile', noText: ['NaN', 'undefined'], fulfill: INVEST_STREAM_LOST, actions: [{ wait: 6000 }, { focus: '.stream-phone-notice' }, { scroll: 'bottom' }] },
      /* 머리말의 연결 표시가 보이는 가장 좁은 폭. 글자 200%에서 넘치는 만큼을 summary.json 과 스크린샷 폭으로 본다 */
      { name: 'quotes-live-641', only: 'mobile', width: 641, expectText: 'LIVE · 시세 실시간', noText: ['NaN', 'undefined'], fulfill: investLive() },
      { name: 'quotes-live-641-large-text', only: 'mobile', width: 641, expectText: 'LIVE · 시세 실시간', noText: ['NaN', 'undefined'], fulfill: investLive(LARGE_TEXT) },
      /* 글자 200%에서 머리말이 넘치던 폭(main은 0이다). 폰 변형이라 summary.json 이 아니라 스크린샷 폭으로 본다 */
      { name: 'quotes-live-901-large-text', only: 'mobile', width: 901, expectText: 'LIVE · 시세 실시간', noText: ['NaN', 'undefined'], fulfill: investLive(LARGE_TEXT) },
      { name: 'quotes-live-960-large-text', only: 'mobile', width: 960, expectText: 'LIVE · 시세 실시간', noText: ['NaN', 'undefined'], fulfill: investLive(LARGE_TEXT) },
      { name: 'quotes-late-641', only: 'mobile', width: 641, expectText: '값이 늦어지고 있어요', noText: ['NaN', 'undefined'], fulfill: investLive('', true), actions: LATE_TIME_SHOWN },
      { name: 'quotes-late-641-large-text', only: 'mobile', width: 641, expectText: '값이 늦어지고 있어요', noText: ['NaN', 'undefined'], fulfill: investLive(LARGE_TEXT, true), actions: LATE_TIME_SHOWN },
      { name: 'quotes-late-901-large-text', only: 'mobile', width: 901, expectText: '값이 늦어지고 있어요', noText: ['NaN', 'undefined'], fulfill: investLive(LARGE_TEXT, true), actions: LATE_TIME_SHOWN },
      { name: 'quotes-late-960-large-text', only: 'mobile', width: 960, expectText: '값이 늦어지고 있어요', noText: ['NaN', 'undefined'], fulfill: investLive(LARGE_TEXT, true), actions: LATE_TIME_SHOWN },
      { name: 'quotes-late', only: 'mobile', noText: ['NaN', 'undefined'], fulfill: investLive('', true), actions: [{ focus: '.stream-phone-notice:has-text("기준")' }] },
      /* 가장 좁은 폭의 글자 200%에서는 늦음 안내가 세 줄이다. 맨 아래까지 내리면 마지막 카드가 그 위로 다 올라와야 한다 */
      { name: 'quotes-late-320-large-text', only: 'mobile', width: 320, noText: ['NaN', 'undefined'], fulfill: investLive(LARGE_TEXT, true), actions: [{ focus: '.stream-phone-notice:has-text("기준")' }, { scroll: 'bottom' }] },
      /* 시세는 왔는데 대시보드만 늦다. 시각이 잔고를 읽은 때라고 밝힌다 */
      { name: 'quotes-late-balance', noText: ['NaN', 'undefined'], fulfill: investLive('', true, INVEST_LIVE, true), actions: [{ focus: ':is(.sse-late-time, .stream-phone-notice):has-text("잔고"):visible' }] },
      { name: 'market-closed', expectText: '장 마감', noText: ['시세 실시간', 'NaN', 'undefined'], fulfill: [...investLive('', false, INVEST_CLOSED), INVEST_INDICATORS], actions: [{ focus: '.market-strip:has-text("지어낸 해외 지수")' }] },
      { name: 'market-closed-320-large-text', only: 'mobile', width: 320, expectText: '장 마감', noText: ['NaN', 'undefined'], fulfill: [...investLive(LARGE_TEXT, false, INVEST_CLOSED), INVEST_INDICATORS] },
      { name: 'dividends', expectText: '예상 144,000원', noText: ['NaN', 'undefined'], fulfill: investDividends(true), actions: [investTab('배당'), { focus: '.dividend-months' }] },
      { name: 'dividends-320-large-text', only: 'mobile', width: 320, expectText: '예상 144,000원', noText: ['NaN', 'undefined'], fulfill: [LARGE_TEXT_PAGE, ...investDividends(true)], actions: [investTab('배당'), { focus: '.dividend-months' }] },
      { name: 'dividends-filtered', only: 'mobile', expectText: FILTER_SCOPE_TEXT, noText: ['NaN', 'undefined'], fulfill: investDividends(true), actions: [FOREIGN_ONLY, investTab('배당'), { focus: '.dividend-months' }] },
      { name: 'dividends-empty', expectText: '받은 배당이 없어요', noText: ['NaN', 'undefined'], fulfill: investDividends(false), actions: [investTab('배당')] },
      { name: 'transactions', expectText: '모두 불러왔어요', noText: ['1e-8', 'NaN', 'undefined'], fulfill: INVEST_TRANSACTIONS, actions: [investTab('거래내역'), { click: '더 보기' }, { focusedOn: '.tx-end' }] },
      { name: 'transactions-filtered', only: 'mobile', expectText: FILTER_SCOPE_TEXT, noText: ['NaN', 'undefined'], fulfill: INVEST_TRANSACTIONS, actions: [FOREIGN_ONLY, investTab('거래내역'), { focus: '.tx-more-btn' }] },
      { name: 'transactions-one-failed', expectText: '읽지 못한 계좌 1개의 거래는 빠졌어요', noText: ['모두 불러왔어요', 'NaN', 'undefined'], fulfill: investTransactionsPartly(false), actions: [investTab('거래내역'), { focus: '.failed-brokers + .tx-more button' }] },
      { name: 'transactions-one-failed-retried', only: 'mobile', expectText: '모두 불러왔어요', noText: ['읽지 못한 계좌', '불러오지 못한 계좌'], fulfill: investTransactionsPartly(true), actions: [investTab('거래내역'), { focus: '.failed-brokers + .tx-more button' }, { wait: 1200 }, { press: 'Enter' }, { wait: 500 }, { focusedOn: '[aria-label="거래 유형"] .filter-chip.active' }] },
      { name: 'transactions-dividend', only: 'mobile', expectText: '정산 30,600원', noText: ['매수', '매도', 'NaN', 'undefined'], fulfill: INVEST_TRANSACTIONS, actions: [investTab('거래내역'), { css: '.filter-chip:has-text("배당")' }] },
      { name: 'detail-dividends', expectText: '유의 · 지어낸 투자주의', noText: ['NaN', 'undefined'], fulfill: investDividendDetail(false), actions: [OPEN_FIRST_HOLDING, { focus: '.stock-dividend-list' }] },
      { name: 'detail-dividends-failed', only: 'mobile', expectText: '일부 계좌의 배당을 모으지 못했어요', noText: ['NaN', 'undefined'], fulfill: investDividendDetail(true), actions: [OPEN_FIRST_HOLDING, { focus: '.stock-dividend-list' }] },
      /* 글자 200%에서 시세 정보와 보유 현황의 값이 카드 밖으로 잘리지 않아야 한다 */
      { name: 'detail-1024-large-text', only: 'mobile', width: 1024, expectText: '1,080,900원', noText: ['NaN', 'undefined'], fulfill: [LARGE_TEXT_PAGE, ...investDividendDetail(false)], actions: [OPEN_FIRST_HOLDING, { focus: '.stock-dividend-list' }] },
      { name: 'detail-gone', expectText: '지금 대시보드에 이 종목이 없어요', noText: ['NaN', 'undefined'], fulfill: INVEST_DETAIL_GONE, actions: [OPEN_FIRST_HOLDING, { wait: 5000 }, { focus: '.stock-pos-gone' }] },
      {
        name: 'manual-dividend', expectText: '주당 배당금 (USD, 선택)', noText: ['예전에 이 브라우저에', 'NaN', 'undefined'], fulfill: INVEST_MANUAL_DIVIDEND,
        actions: OPEN_MANUAL_ROW,
      },
      { name: 'manual-dividend-old', expectText: OLD_DIVIDEND_TEXT, noText: ['NaN', 'undefined'], fulfill: investOldDividend(), actions: OPEN_MANUAL_ROW },
      { name: 'manual-dividend-old-320-large-text', only: 'mobile', width: 320, expectText: OLD_DIVIDEND_TEXT, noText: ['NaN', 'undefined'], fulfill: investOldDividend(LARGE_TEXT), actions: OPEN_MANUAL_ROW_BY_KEY },
      { name: 'loading', mock: 'loading' },
      { name: 'error', mock: 'error' },
      { name: 'silent-login', login: 'silent' },
      { name: 'login-none', login: 'none' },
    ],
  },
  plan: {
    port: 5176,
    join: '/api/v1/plan/membership/join',
    scenes: [
      { name: 'calendar-empty' },
      { name: 'calendar', seed: true },
      { name: 'period', actions: [{ click: 'Pink 캘린더' }] },
      { name: 'new-event', seed: true, actions: [{ css: '[data-tour="new-event"]' }, { wait: 400 }] },
      /* 적은 것이 없으면 뒤로 가기 한 번에 창만 닫힌다. "취소"로 닫은 뒤에도 헛도는 칸이 없다 */
      {
        name: 'new-event-back', seed: true, only: 'mobile', noText: ['적던 내용을 버릴까요?'],
        actions: [...WEEK_THEN_MONTH, OPEN_NEW_EVENT, { back: true }, { focus: NO_DIALOG }, OPEN_NEW_EVENT, { fill: [EVENT_TITLE, '지어낸 버릴 일정'] }, { click: '취소' }, { focus: NO_DIALOG }, ...LEFT_TO_WEEK],
      },
      /* 날짜 창 → 새 일정으로 이어져도 뒤로 가기 한 번씩이다 */
      {
        name: 'day-sheet-back', seed: true, only: 'mobile',
        actions: [
          ...WEEK_THEN_MONTH, { css: '.calendar-cell.selected' }, { back: true }, { focus: NO_DIALOG },
          { css: '.calendar-cell.selected' }, { click: '+ 일정 추가' }, { back: true }, { focus: NO_DIALOG }, ...LEFT_TO_WEEK,
        ],
      },
      /* 적은 것이 있으면 뒤로 가기, Escape, ✕ 모두 묻는다. 묻는 창의 뒤로 가기와 Escape는 그 창만 닫고 값과 포커스가 남는다 */
      {
        name: 'new-event-discard', seed: true, expectText: '적던 내용을 버릴까요?',
        actions: [
          OPEN_NEW_EVENT, { fill: [EVENT_TITLE, '지어낸 적던 일정'] },
          { back: true }, { focused: '계속 쓰기' }, { back: true }, { focusedOn: EVENT_TITLE }, { valueIs: [EVENT_TITLE, '지어낸 적던 일정'] },
          { press: 'Escape' }, { wait: 300 }, { focused: '계속 쓰기' }, { press: 'Escape' }, { wait: 300 }, { focusedOn: EVENT_TITLE },
          { css: '.myworld-dialog-close' }, { click: '계속 쓰기' }, { valueIs: [EVENT_TITLE, '지어낸 적던 일정'] },
          { focus: EVENT_TITLE }, { back: true }, { focused: '계속 쓰기' },
          { mobile: true, tall: { css: '.myworld-dialog-actions button', min: 44, widths: [320, 360, 390] } },
        ],
      },
      /* 고쳤다가 되돌리면 묻지 않고, "버리기"는 두 창을 함께 닫는다 */
      {
        name: 'new-event-discarded', seed: true, only: 'mobile', noText: ['지어낸 버릴 일정', '적던 내용을 버릴까요?'],
        actions: [
          ...WEEK_THEN_MONTH, OPEN_NEW_EVENT, { fill: [EVENT_TITLE, '지어낸 버릴 일정'] }, { fill: [EVENT_TITLE, ''] }, { press: 'Escape' }, { focus: NO_DIALOG },
          OPEN_NEW_EVENT, { fill: [EVENT_TITLE, '지어낸 버릴 일정'] }, { back: true }, { click: '버리기' }, { focus: NO_DIALOG }, ...LEFT_TO_WEEK,
        ],
      },
      /* 저장이 5xx면 저장됐는지 모른다고 하고, 닫을 때 묻는 글도 그렇게 바뀐다 */
      {
        name: 'new-event-unsure', seed: true, expectText: '저장됐는지 확인하지 못했어요. 닫으면 적은 내용은 이 화면에서 사라져요.',
        fulfill: [{ match: /\/plan\/events$/, method: 'POST', status: 502, problem: { code: 'COMMON502' } }], expectRequest: [/\/plan\/events\?/],
        actions: [
          OPEN_NEW_EVENT, { fill: [EVENT_TITLE, '지어낸 모르는 일정'] }, { click: '저장' },
          { focus: '[role="dialog"]:has([role="alert"]:has-text("저장됐는지 알 수 없어요. 달력에서 확인해 주세요.")) .btn-primary:enabled' }, { back: true }, { focused: '계속 쓰기' },
        ],
      },
      /* 창을 띄운 채 계정이 바뀌면 화면이 새로 열린다. 창이 쌓은 기록을 되돌리다 새로 열기를 취소하면 5초 안에 알림이 보이지 않는다 */
      {
        name: 'new-event-user-changed', seed: true, expectText: '다른 계정으로 로그인되어 화면을 새로 열었어요.', noText: ['지어낸 앞사람 일정', '연결이 늦어지고 있어요'],
        fulfill: USER_CHANGES(),
        actions: [OPEN_NEW_EVENT, { fill: [EVENT_TITLE, '지어낸 앞사람 일정'] }, { click: '저장' }, { css: '.mw-toast', shown: true }, { focus: NO_DIALOG }],
      },
      /* 별명을 적고 뒤로 가기나 Escape로 닫아도 저장돼, 다시 열면 남아 있다 */
      {
        name: 'nickname-back', seed: true, only: 'mobile',
        actions: ['back', 'press'].flatMap((how) => [
          { css: PLAN_OPTIONS }, { css: '.calendar-item [title="캘린더 설정"]' }, { fill: [NICKNAME, `지어낸 별명 ${how}`] },
          how === 'back' ? { back: true } : { press: 'Escape' }, { focus: NO_DIALOG }, { wait: 500 },
          { css: PLAN_OPTIONS }, { css: '.calendar-item [title="캘린더 설정"]' }, { wait: 500 }, { valueIs: [NICKNAME, `지어낸 별명 ${how}`] }, { press: 'Escape' }, { focus: NO_DIALOG },
        ]),
      },
      /* 휴대폰은 날짜를 눌러 그날 창을 열어야 일정이 보인다. 시드 일정이 오늘이라 처음 고른 칸(오늘)을 누른다 */
      { name: 'day-sheet', seed: true, only: 'mobile', actions: [{ css: '.calendar-cell.selected' }, { wait: 400 }, { atBottom: '.day-sheet' }] },
      { name: 'event-detail', seed: true, actions: [{ css: '.calendar-cell.selected', mobile: true }, { click: '주간 회의' }, { wait: 400 }] },
      { name: 'new-calendar', actions: [{ click: '캘린더 만들기' }, { wait: 400 }] },
      /*
       * 주간으로 바꿔 빈 12시 칸의 한가운데(12시 30분)를 눌러 만들고 그 시각에 블록이 선 것을 본다. 폭·테마마다 하나씩 쌓이므로 일정이 없는 날을 누른다.
       * 휴대폰은 시간표가 없어 + 버튼으로 만들고 목록에서 찾는다
       */
      {
        name: 'week', seed: true, noText: ['undefined', 'NaN'],
        actions: [
          { css: '.calendar-view-switch [role="radio"]:has-text("주간")' },
          { css: '.week-day:not(:has(.week-block)) .week-slot[data-hour="12"], .toolbar-new-event' },
          { fill: ['[role="dialog"] input.form-input', '지어낸 주간 일정'] }, { click: '저장' },
          { focus: '.week-block[style*="top: 750px"]:has-text("지어낸 주간 일정"):has-text("오후 12시 30분 ~ 오후 1시 30분"), .week-list-event:has-text("지어낸 주간 일정")' },
        ],
      },
      /* 오늘은 내 기록과 상대 기간이 겹친다. 날짜 단추의 이름으로 읽히는지도 함께 본다 */
      {
        name: 'week-period', seed: true, noText: ['undefined', 'NaN'], fulfill: FAKE_PERIODS,
        actions: [OPEN_WEEK, { focus: '.week-head-day[aria-current="date"][aria-label*=", Pink 기간, 지어낸 상대 Pink 기간,"], .week-list-day[aria-current="date"]:has-text("지어낸 상대 Pink 기간")' }],
      },
      /* 표시를 끄면 사라진다. 저장은 지어낸 답으로 받아 다음 장면의 설정을 바꾸지 않는다. 패널을 연 채 누른 앨범 탭은 패널만 닫고 포커스가 톱니로 간다 */
      {
        name: 'week-period-off', seed: true, expectText: '주간 회의', noText: ['지어낸 상대', 'Pink 기간', 'Pink 예정'],
        fulfill: [...FAKE_PERIODS, ...SETTINGS_KEPT({})], expectRequest: [/\/plan\/settings$/],
        actions: [
          OPEN_WEEK, { css: '[aria-label="캘린더 옵션"]' }, { click: 'Pink 주기 표시' }, { css: '.plan-view-tab:has-text("앨범")' },
          { focusedOn: 'body:not(:has(.plan-options-panel)) [aria-label="캘린더 옵션"]' },
        ],
      },
      { name: 'week-period-long-name', seed: true, fulfill: FAKE_LONG_NAME, actions: [OPEN_WEEK] },
      /* "Pink 주기 표시" 답이 기록보다 늦으면 받을 때까지 그리지 않고, 켜져 있으면 받은 뒤 그린다 */
      { name: 'period-late-on', seed: true, fulfill: [...FAKE_PERIODS, ...LATE_SETTINGS('Y')], expectRequest: PERIODS_ASKED, actions: [...PINK_WAITS, { focus: PINK_SHOWN }] },
      {
        name: 'period-late-off', seed: true, noText: ['지어낸 상대', 'Pink 기간', 'Pink 예정'], fulfill: [...FAKE_PERIODS, ...LATE_SETTINGS('N')], expectRequest: PERIODS_ASKED,
        actions: [...PINK_WAITS, { wait: 500 }, { focus: NO_PINK }],
      },
      /* 답이 실패하면 월간에도 주간에도 그리지 않고, 켜짐과 꺼짐을 모르므로 스위치도 눌리지 않는다 */
      {
        name: 'period-failed', seed: true, noText: ['지어낸 상대', 'Pink 기간', 'Pink 예정'], expectRequest: PERIODS_ASKED,
        fulfill: [...FAKE_PERIODS, { match: /\/plan\/settings$/, method: 'GET', status: 500, problem: { code: 'COMMON500' } }],
        actions: [{ focus: NO_PINK }, OPEN_WEEK, { focus: NO_PINK }, { css: '[aria-label="캘린더 옵션"]' }, { focus: '.toggle-row:has-text("Pink 주기 표시"):has(input:disabled)' }, { focus: `.plan-options-panel:has-text("${SETTINGS_UNREAD}")` }, { focus: PINK_DESCRIBED }],
      },
      /* 설정을 읽지 못하면 Pink 기록 창의 주기 칸과 저장은 꺼지고 까닭이 보이며, 날짜 기록은 켜져 있다. 창을 열면 포커스가 켜져 있는 첫 칸(종류)에 있다 */
      {
        name: 'period-cells-off', expectText: '설정을 불러오지 못해 지금은 바꿀 수 없어요. 새로고침해 주세요.', noText: ['설정을 불러오는 중이에요'],
        fulfill: [{ match: /\/plan\/settings$/, method: 'GET', status: 500, problem: { code: 'COMMON500' } }],
        actions: [
          { click: 'Pink 캘린더' }, { click: '+ 기록 추가' }, { focusedOn: '[role="dialog"] select' },
          { focus: '[role="dialog"]:has-text("설정을 불러오지 못해 지금은 바꿀 수 없어요"):has(input[type="number"]:disabled):has([role="group"] button:disabled:has-text("저장")) .btn-primary:enabled:has-text("기록 추가")' },
          { scroll: 0 },
        ],
      },
      /* 읽기 전에 연 창은 "종류"를 바꿀 때까지 설정 답을 붙잡는다. 주기 칸이 켜져도 포커스와 고른 종류는 그대로다 */
      {
        name: 'period-cells-on', noText: ['설정을 불러오는 중이에요', '설정을 불러오지 못해'],
        fulfill: [{
          match: /\/plan\/settings$/, method: 'GET',
          respond: async (route) => {
            await pageOf(route).waitForFunction(() => document.querySelector('[role="dialog"] select')?.value === 'END');
            return SETTINGS_KEPT({})[0].respond(route);
          },
        }],
        actions: [
          { click: 'Pink 캘린더' }, { click: '+ 기록 추가' }, { focusedOn: '[role="dialog"]:has-text("설정을 불러오는 중이에요"):has(input[type="number"]:disabled) select' },
          { select: ['[role="dialog"] select', 'Pink 종료'] }, { focusedOn: '[role="dialog"]:has(input[type="number"]:enabled) select' }, { selected: ['[role="dialog"] select', 'Pink 종료'] },
          { scroll: 0 },
        ],
      },
      /* 저장은 됐는데 다시 읽기가 실패하면 저장했다고 하고 창을 닫을 수 있다 */
      {
        name: 'period-record-late', expectText: '저장했어요. 달력에는 잠시 뒤에 보일 수 있어요.', noText: ['알 수 없어요'],
        fulfill: [
          { match: /\/plan\/period\/markers$/, method: 'POST', data: null },
          { match: /\/plan\/period\/predictions$/, method: 'GET', status: 500, problem: { code: 'COMMON500' } },
        ],
        actions: [{ click: 'Pink 캘린더' }, { click: '+ 기록 추가' }, { click: '기록 추가' }, { focus: '[role="dialog"] .btn-primary:enabled' }, { focus: '.myworld-dialog-close[aria-disabled="false"]' }],
      },
      /* 못 읽었다는 줄이 보인 뒤 다른 설정을 저장하며 값을 알게 되면, 줄이 사라지고 스위치와 Pink가 돌아온다 */
      {
        name: 'settings-recovered', seed: true, noText: [SETTINGS_UNREAD, '설정을 저장하지 못했어요'], fulfill: [...FAKE_PERIODS, ...SETTINGS_RECOVER()],
        actions: [
          OPEN_WEEK, { css: PLAN_OPTIONS }, { focus: `.plan-options-panel:has-text("${SETTINGS_UNREAD}")` }, { css: PLAN_OPTIONS },
          { css: '.plan-view-tab:has-text("앨범")' }, { css: '.plan-view-tab:has-text("일정 캘린더")' }, { focus: NO_PINK },
          { css: PLAN_OPTIONS }, { click: '공휴일 표시' }, { focus: '.toggle-row:has-text("Pink 주기 표시"):has(input:enabled:checked)' },
          { focus: '.toggle-row:has-text("공휴일 표시"):has(input:not(:checked))' }, { focus: PINK_SHOWN },
        ],
      },
      /* 일정 후보 뽑기. 길 셋과 어디로 보내는지가 먼저 보이고, 허용되지 않은 사용자에게는 단추가 없다 */
      { name: 'extract-start', expectText: ['사진 고르기', '녹음하기', '음성 파일 고르기', '글 붙여 넣기', 'Claude(Anthropic)로 보내져요'], fulfill: FAKE_EXTRACT(), actions: [OPEN_EXTRACT, ...EXTRACT_SHAPE] },
      { name: 'extract-start-big-text', only: 'mobile', width: 320, expectText: '글 붙여 넣기', fulfill: [BIG_TEXT(200), ...FAKE_EXTRACT()], actions: [OPEN_EXTRACT] },
      { name: 'extract-off', only: 'mobile', noText: ['사진·음성으로 추가'], fulfill: FAKE_EXTRACT({ access: { enabled: false, image: false, audio: false, text: false } }), expectRequest: [/\/plan\/extractions\/access$/] },
      /* 녹음하는 동안 뒤로 가기는 버릴지 묻고, 묻는 창을 닫으면 녹음이 이어진다. 보내기 전에는 음성이 나가지 않는다 */
      {
        name: 'extract-recording', expectText: ['녹음하고 있어요', '남은 시간'], noText: ['녹음한 것을 버릴까요?'], fulfill: [FAKE_MIC, ...FAKE_EXTRACT()],
        actions: [OPEN_EXTRACT, { click: '녹음하기' }, { shown: true, css: '.extract-body [role="timer"]:has-text("2:5")' }, { back: true }, { focused: '계속하기' }, { click: '계속하기' }, ...EXTRACT_SHAPE],
      },
      { name: 'extract-finding', expectText: ['일정을 뽑는 중이에요', '창을 닫아도 계속 뽑아요'], fulfill: FAKE_EXTRACT(), actions: [...SEND_TEXT, { shown: true, css: '.extract-status:has-text("일정을 뽑는 중")' }] },
      {
        name: 'extract-cards', expectText: ['확인할 일정이 3개 있어요', '확인 필요', '붙여 넣은 글', '모두 저장'], fulfill: FAKE_EXTRACT({ results: [EXTRACT_FOUND] }),
        actions: [...SEND_TEXT, { shown: true, css: '[data-item="c"] .extract-unsure' }, ...EXTRACT_SHAPE],
      },
      /* 저장이 거절된 카드. 까닭과 단추 줄이 붙지 않고, 좁은 폭에서도 창 안에 든다 */
      {
        name: 'extract-card-refused', only: 'mobile', expectText: '일정을 넣을 캘린더를 골라 주세요.',
        fulfill: [...FAKE_EXTRACT({ rows: [EXTRACT_CARDS] }), { match: /\/items\/a\/save$/, status: 400, problem: { status: 400, code: 'PLAN056', detail: '지어낸 까닭' } }],
        actions: [OPEN_EXTRACT, { css: '.extract-row' }, { css: '[data-item="a"] .btn-primary' }, { shown: true, css: '[data-item="a"] [role="alert"]' }, ...EXTRACT_SHAPE],
      },
      { name: 'extract-cards-big-text', only: 'mobile', width: 320, expectText: '확인 필요', fulfill: [BIG_TEXT(200), ...FAKE_EXTRACT({ rows: [EXTRACT_CARDS] })], actions: [OPEN_EXTRACT, { css: '.extract-row' }] },
      /* "모두 저장"은 확인이 필요한 카드를 건너뛴다 */
      {
        name: 'extract-saved', expectText: ['저장했어요', '달력에서 보기', '확인할 일정이 1개 있어요'], noText: ['모두 저장'], expectRequest: [/\/items\/a\/save$/, /\/items\/b\/save$/],
        fulfill: FAKE_EXTRACT({ rows: [EXTRACT_CARDS] }), actions: [OPEN_EXTRACT, { css: '.extract-row' }, { click: '모두 저장' }, { shown: true, css: '[data-item="b"] .extract-saved' }, ...EXTRACT_SHAPE],
      },
      /* 고치던 창을 뒤로 가기로 닫아도 묻지 않고 고친 값이 카드에 남으며, 포커스가 그 카드로 돌아온다. 다시 연 창을 찍는다 */
      {
        name: 'extract-edit', expectText: '뽑은 일정 고치기', noText: ['적던 내용을 버릴까요?'], expectRequest: [/\/items\/c$/], fulfill: FAKE_EXTRACT({ rows: [EXTRACT_CARDS] }),
        actions: [
          OPEN_EXTRACT, { css: '.extract-row' }, { css: '[data-item="c"] .btn-secondary' }, { fill: ['[role="dialog"]:has-text("뽑은 일정 고치기") input.form-input', '지어낸 고친 예약'] }, { back: true },
          { shown: true, css: '[data-item="c"] h3:has-text("지어낸 고친 예약")' }, { focusedOn: '[data-item="c"] .btn-secondary' }, { css: '[data-item="c"] .btn-secondary' },
        ],
      },
      {
        name: 'extract-none', expectText: ['뽑을 일정이 없어요', '다시 하기', '직접 추가'], noText: ['이렇게 들었어요', '붙여 넣은 글'], fulfill: FAKE_EXTRACT({ results: [{ status: 'READY' }] }),
        actions: [...SEND_TEXT, { shown: true, css: '.extract-status:has-text("뽑을 일정이 없어요")' }, ...EXTRACT_SHAPE],
      },
      { name: 'extract-failed', expectText: ['음성을 글로 옮기지 못했어요.', '다시 시도', '버리기'], fulfill: FAKE_EXTRACT({ rows: [EXTRACT_STOPPED] }), actions: [OPEN_EXTRACT, { css: '.extract-row' }, ...EXTRACT_SHAPE] },
      {
        name: 'extract-day-limit', only: 'mobile', expectText: '오늘은 더 뽑을 수 없어요. 내일 다시 해 주세요.', noText: ['다시 보내기'],
        fulfill: FAKE_EXTRACT({ refuse: { status: 429, code: 'PLAN058', detail: '지어낸 까닭' } }), actions: SEND_TEXT,
      },
      /* 보내는 중에 닫은 뒤 하루 한도로 거절되면 알림이 까닭을 말하고, 다시 연 창에 보낸 글이 있다 */
      {
        name: 'extract-day-limit-closed', only: 'mobile', expectText: '오늘은 더 뽑을 수 없어요. 내일 다시 해 주세요.', noText: ['다시 보내기', '적던 내용을 버릴까요?'],
        fulfill: FAKE_EXTRACT({ refuse: { status: 429, code: 'PLAN058', detail: '지어낸 까닭' }, refuseAfter: 2000 }),
        actions: [
          ...SEND_TEXT, { press: 'Escape' }, { shown: true, css: '.mw-toast:has-text("오늘은 더 뽑을 수 없어요")' }, OPEN_EXTRACT,
          { valueIs: ['#extract-text', EXTRACT_TEXT] }, { shown: true, css: '.extract-body [role="alert"]:has-text("오늘은 더 뽑을 수 없어요")' },
        ],
      },
      /* 마이크를 거절당했고, 권한이 바뀐 것을 알 수 없는 브라우저 */
      {
        name: 'extract-no-mic', only: 'mobile', expectText: ['마이크를 쓸 수 없게 되어 있어요', '다시 확인', '음성 파일 고르기'], noText: ['녹음하기'], fulfill: [NO_MIC, ...FAKE_EXTRACT()],
        actions: [OPEN_EXTRACT, { click: '녹음하기' }, { shown: true, css: '.extract-no-mic button' }, ...EXTRACT_SHAPE],
      },
      {
        name: 'extract-left', expectText: ['아직 끝나지 않은 것', '확인할 일정 3개', '뽑지 못하고 멈췄어요', '새로 추가'], fulfill: FAKE_EXTRACT({ rows: [EXTRACT_CARDS, EXTRACT_STOPPED] }),
        actions: [{ shown: true, css: '.extract-count:has-text("2")' }, OPEN_EXTRACT, ...EXTRACT_SHAPE],
      },
      /* 저장하지 못하면 알리고 스위치가 돌아온다. 패널을 연 채 안내를 닫을 수 있다. 전체 페이지로 찍으면 화면 크기가 바뀌며 toast가 나타나는 움직임이 다시 돌아 흐리게 찍히므로 보이는 화면만 찍는다 */
      {
        name: 'settings-save-failed', seed: true, expectText: '설정을 저장하지 못했어요. 잠시 뒤 다시 시도해 주세요.', expectRequest: [/\/plan\/settings$/],
        fulfill: [{ match: /\/plan\/settings$/, method: 'PATCH', status: 500, problem: { code: 'COMMON500' } }],
        actions: [
          { css: PLAN_OPTIONS }, { click: '공휴일 표시' }, { focus: SAVE_FAILED_TOAST }, { focus: '.toggle-row:has-text("공휴일 표시"):has(input:checked)' },
          { css: '.mw-toast-close' }, { focus: 'body:not(:has(.mw-toast)) [aria-label="캘린더 옵션"]' },
          { css: PLAN_OPTIONS }, { click: '기념일 표시' }, { focus: SAVE_FAILED_TOAST }, { focus: '.toggle-row:has-text("기념일 표시"):has(input:checked)' },
          { scroll: 0 },
        ],
      },
      /* 서버는 저장했는데 답만 잃으면 다시 읽어 바꾼 값이 남고, 이어서 다른 설정을 저장해도 지켜진다 */
      {
        name: 'settings-answer-lost', seed: true, only: 'mobile', noText: ['설정을 저장하지 못했어요'], fulfill: SETTINGS_KEPT({ lost: true }),
        actions: [
          { css: PLAN_OPTIONS }, { click: 'Pink 주기 표시' }, { wait: 500 }, SWITCHED_OFF('Pink 주기 표시'),
          { click: '공휴일 표시' }, { wait: 500 }, SWITCHED_OFF('공휴일 표시'), SWITCHED_OFF('Pink 주기 표시'),
        ],
      },
      /* 첫 저장이 닿지 않은 채 떠나는 신호(pagehide)가 와도, 확인되지 않은 바꿈을 다시 보내 새로 연 화면에 둘 다 있다 */
      {
        name: 'settings-left', seed: true, only: 'mobile', noText: ['설정을 저장하지 못했어요'], fulfill: SETTINGS_KEPT({ leaves: true }),
        actions: [
          { css: PLAN_OPTIONS }, { click: '공휴일 표시' }, { click: 'Pink 주기 표시' }, { css: PLAN_OPTIONS }, { css: '.plan-view-tab:has-text("앨범")' }, { wait: 4000 },
          { css: PLAN_OPTIONS }, SWITCHED_OFF('공휴일 표시'), SWITCHED_OFF('Pink 주기 표시'),
        ],
      },
      { name: 'week-narrow', seed: true, only: 'mobile', width: 320, fulfill: FAKE_PERIODS, actions: [OPEN_WEEK] },
      /* 글자를 키운 좁은 폰에서도 달(주간은 달과 첫날)이 보인다. 150%는 해까지 들어가고 200%는 달만 남는다. 누르기는 그 글자가 화면에 보일 때만 된다 */
      { name: 'month-big-text', seed: true, only: 'mobile', width: 320, fulfill: [BIG_TEXT(150)], actions: [{ css: '.plan-label-short' }, { focus: '.calendar-cell.selected' }] },
      { name: 'month-biggest-text', seed: true, only: 'mobile', width: 320, fulfill: [BIG_TEXT(200)], actions: [{ css: '.plan-label-month' }, { focus: '.calendar-cell.selected' }] },
      { name: 'week-big-text', seed: true, only: 'mobile', width: 320, expectText: '주간 회의', fulfill: [BIG_TEXT(150), ...FAKE_PERIODS], actions: [OPEN_WEEK, { css: '.plan-label-day' }] },
      { name: 'week-list', seed: true, only: 'mobile', expectText: '일정 없음', actions: [{ css: '.calendar-view-switch [role="radio"]:has-text("주간")' }] },
      { name: 'week-day-sheet', seed: true, only: 'mobile', expectText: '주간 회의', actions: [{ css: '.calendar-view-switch [role="radio"]:has-text("주간")' }, { css: '.week-list-day[aria-current="date"]' }, { atBottom: '.day-sheet' }] },
      { name: 'album-empty', expectText: '달력에서 날짜를 눌러 사진을 올릴 수 있어요', seed: true, actions: [{ click: '앨범' }] },
      { name: 'album', seed: 'plan-album', noText: ['undefined', 'NaN', '사진을 불러오지 못했어요'], actions: [{ click: '앨범' }, { focus: '.album-photo:has(img)' }] },
      /* 한 쪽(60장)보다 많은 사진을 끝까지 내려 이어 받는다. 다 받으면 "더 불러오는 중" 자리가 사라진다 */
      { name: 'album-scroll', seed: 'plan-album', actions: [{ click: '앨범' }, { scroll: 'bottom' }, { wait: 1200 }, { scroll: 'bottom' }, { wait: 800 }, { focus: '.album:not(:has(.album-more))' }] },
      {
        name: 'album-viewer', seed: 'plan-album', expectText: '올림',
        actions: [
          { click: '앨범' }, { css: '.album-photo' }, { focusedOn: '.photo-viewer [aria-label="닫기"]' }, { focus: '.photo-viewer-prev[aria-disabled="true"]' },
          { press: 'ArrowRight' }, { focus: '.photo-viewer-prev[aria-disabled="false"]' },
          { press: 'Escape' }, { focusedOn: '.album-photo' }, { css: '.album-photo' }, { css: '.photo-viewer-next' }, { focus: '.photo-viewer-slide.current:has(img.photo-viewer-img)' },
        ],
      },
      /* 몇 장을 넘겨도 뒤로 가기 한 번에 크게 보기만 닫히고 누른 칸으로 돌아온다. 지우기 확인 창이 위에 있으면 그 창만 닫힌다 */
      {
        name: 'album-viewer-back', seed: 'plan-album',
        actions: [
          { click: '앨범' }, { css: '.album-photo' }, { press: 'ArrowRight' }, { press: 'ArrowRight' }, { press: 'ArrowRight' },
          { css: '[aria-label="사진 메뉴"]' }, { css: '.photo-viewer-menu-list .danger' }, { focus: '.myworld-dialog-actions .btn-danger' }, { back: true },
          { focus: 'body:not(:has(.myworld-dialog)) .photo-viewer [aria-label="닫기"]' }, { back: true }, { focusedOn: '.album-photo' }, { focus: 'body:not(:has(.photo-viewer)) .album-photo' },
        ],
      },
      /* ✕로 닫으면 기록이 남지 않는다: 다음 뒤로 가기는 앨범에 오기 전의 주간 → 월간 바꾸기를 되돌린다 */
      {
        name: 'album-viewer-close-back', seed: 'plan-album',
        actions: [
          { css: '.calendar-view-switch [role="radio"]:has-text("주간")' }, { click: '앨범' }, { css: '.album-photo' }, { css: '.photo-viewer [aria-label="닫기"]' },
          { back: true }, { click: '일정 캘린더' }, { focus: '.calendar-view-switch [role="radio"][aria-checked="true"]:has-text("월간")' },
        ],
      },
      { name: 'album-viewer-loading', seed: 'plan-album', expectText: '사진 받는 중…', fulfill: [{ match: /\/original$/, method: 'GET', respond: () => new Promise(() => {}) }], actions: [{ click: '앨범' }, { css: '.album-photo' }] },
      { name: 'album-viewer-failed', seed: 'plan-album', expectText: '사진을 불러오지 못했어요', noText: ['사진 받는 중…'], fulfill: [{ match: /\/original$/, method: 'GET', status: 404, problem: { code: 'PLAN045' } }], actions: [{ click: '앨범' }, { css: '.album-photo' }] },
      /* 두 손가락 벌리기와, 커진 화면에서 한 손가락으로 끌기는 사진을 넘기지 않는다 */
      { name: 'album-viewer-pinch', seed: 'plan-album', only: 'mobile', actions: [{ click: '앨범' }, { css: '.album-photo' }, { pinch: '.photo-viewer-stage' }, { focus: '.photo-viewer-prev[aria-disabled="true"]' }] },
      /* 고른 칸에 키보드 포커스가 온 모습. 옆 칸은 고르기만 했다 */
      {
        name: 'album-selected-focus', seed: 'plan-album',
        actions: [{ click: '앨범' }, { click: '선택' }, { css: '.album-cell:nth-child(2) .album-photo' }, { press: 'Shift' }, { focus: '.album-photo' }, { press: 'Space' }, { focusedOn: '.album-photo[aria-checked="true"]' }],
      },
      { name: 'album-go-day', seed: 'plan-album', actions: [{ click: '앨범' }, { css: '.album-photo' }, { press: 'ArrowRight' }, { css: '[aria-label="사진 메뉴"]' }, { click: '이 날로 가기' }, { focusedOn: '.day-photo-sheet .modal-close' }, { css: '.day-photo-thumb:has(img)' }, { press: 'Escape' }, { wait: 600 }] },
      {
        name: 'album-delete', seed: 'plan-album', expectText: '사진 2장을 지웠어요.',
        actions: [
          { click: '앨범' }, { click: '선택' }, { css: '.album-photo' }, { css: '.album-cell:nth-child(2) .album-photo' }, { focus: '.album-toolbar:has-text("2장 선택") .btn-danger' },
          { css: '.album-toolbar .btn-danger' }, { css: '.myworld-dialog-actions .btn-danger' }, { wait: 800 },
        ],
      },
      /* 찍은 날짜가 든 JPEG은 그날, 없는 PNG는 오늘, 형식이 다른 파일은 까닭. 아직 올리지 않은 확인 창 */
      {
        name: 'album-upload-confirm', seed: 'plan-upload', expectText: 'JPEG, PNG, WebP 사진만 올릴 수 있습니다.',
        actions: [
          { click: '앨범' }, { files: ['.album input[type="file"]', ALBUM_PHOTOS()] },
          { valueIs: ['.album-upload-row:nth-child(1) .myworld-seg--year', '2024'] }, { focus: '.album-upload-row:nth-child(2):has-text("찍은 날짜 없음") .myworld-seg' },
        ],
      },
      /* 여러 장 고르기 → 둘째 사진의 날짜 바꾸기 → 올리기 → 격자의 두 달에 보임 */
      {
        name: 'album-upload', seed: 'plan-upload', expectText: '사진 2장을 올렸어요.', expectRequest: [/\/days\/2024-02-03\/photos$/, /\/days\/2025-05-04\/photos$/],
        actions: [
          { click: '앨범' }, { files: ['.album input[type="file"]', ALBUM_PHOTOS()] },
          { fill: ['.album-upload-row:nth-child(2) .myworld-seg:nth-of-type(3)', '04'] }, { fill: ['.album-upload-row:nth-child(2) .myworld-seg:nth-of-type(2)', '05'] },
          { fill: ['.album-upload-row:nth-child(2) .myworld-seg--year', '2025'] }, { click: '올리기' },
          { focus: '.album-month[aria-label^="2025년 5월"] .album-photo:has(img)' }, { focus: '.album-month[aria-label^="2024년 2월"] .album-photo:has(img)' },
        ],
      },
      /* 올리는 중의 뒤로 가기는 묻고, 계속 올리면 창이 남아 다음 뒤로 가기에도 묻는다. 첫 장의 응답을 보류해 올리는 중으로 둔다 */
      {
        name: 'album-upload-back', seed: 'plan-upload', expectText: '이미 올라간 사진은 남아요.', fulfill: [{ match: /\/days\/[^/]+\/photos$/, method: 'POST', respond: () => new Promise(() => {}) }],
        actions: [
          { click: '앨범' }, { files: ['.album input[type="file"]', ALBUM_PHOTOS()] }, { back: true }, { focus: 'body:not(:has(.myworld-dialog)) .album' },
          { files: ['.album input[type="file"]', ALBUM_PHOTOS()] }, { click: '올리기' }, { back: true }, { click: '계속 올리기' },
          { focus: '.myworld-dialog:has-text("올리는 중 1/2") .btn-secondary' }, { back: true }, { focus: '.myworld-dialog:has-text("올리기를 그만둘까요?") .btn-danger' },
        ],
      },
      /* 서버가 실패로 답하면 창이 남고 까닭과 "다시 시도"가 보인다 */
      {
        name: 'album-upload-failed', seed: 'plan-upload', expectText: '연결이 느려 올리지 못했어요. 다시 시도해 주세요.',
        fulfill: [{ match: /\/days\/2024-02-03\/photos$/, method: 'POST', status: 408, problem: { code: 'COMMON408', detail: '지어낸 까닭으로 올리지 못했습니다.' } }],
        actions: [{ click: '앨범' }, { files: ['.album input[type="file"]', ALBUM_PHOTOS().slice(0, 1)] }, { click: '올리기' }, { focus: '.album-upload-row button:has-text("다시 시도")' }],
      },
      /* 저장된 뒤 답을 못 받아 "다시 시도"를 눌러도 한 장이다(앨범, 그날 사진 창, 기프티콘) */
      /* 저장된 뒤 답만 잃었다: 목록을 다시 읽어 올라간 것으로 센다 */
      {
        name: 'album-upload-saved', seed: 'plan-album-lost', only: 'mobile', expectText: '사진 1장을 올렸어요.', noText: [SAVED_TWICE, '다시 시도'], fulfill: ANSWER_LOST(DAY_PHOTOS_PATH),
        actions: [{ click: '앨범' }, { files: ['.album input[type="file"]', ALBUM_PHOTOS().slice(0, 1)] }, { click: '올리기' }, { wait: 800 }, { focus: '.album-photo:has(img)' }],
      },
      /* 다시 읽기도 실패하면 처음 실패를 보이고, 다시 시도해도 한 장이다 */
      {
        name: 'album-upload-retry', seed: 'plan-album-unread', only: 'mobile', expectText: '사진 1장을 올렸어요.', noText: [SAVED_TWICE, 'Failed to fetch'], fulfill: [...ANSWER_LOST(DAY_PHOTOS_PATH), REREAD_LOST(DAY_PHOTOS_PATH)],
        actions: [{ click: '앨범' }, { files: ['.album input[type="file"]', ALBUM_PHOTOS().slice(0, 1)] }, { click: '올리기' }, { focus: '.album-upload-row:has-text("서버에 연결할 수 없습니다.")' }, { css: '.album-upload-row button:has-text("다시 시도")' }, { focus: '.album-photo:has(img)' }],
      },
      /* 올린 뒤 앨범을 다시 읽는 사이 캘린더를 바꿔도 앞 캘린더의 사진이 섞이지 않는다 */
      {
        name: 'album-upload-reread-switch', seed: 'plan-album-reread', only: 'mobile', expectText: '아직 사진이 없어요.', fulfill: [...ALBUM_OTHER_CALENDAR, ...ANSWER_LOST(DAY_PHOTOS_PATH), REREAD_SLOW(/\/plan\/calendars\/[^/]+\/photos$/, 1500)],
        noRequest: new RegExp(`/${OTHER_CALENDAR.id}/photos/`),
        actions: [{ click: '앨범' }, { files: ['.album input[type="file"]', ALBUM_PHOTOS().slice(0, 1)] }, { click: '올리기' }, { wait: 500 }, { select: ['.album-calendar', OTHER_CALENDAR.calendarName] }, { wait: 1500 }, { focus: '.album:has(.empty-state):not(:has(.album-photo)) .album-calendar' }],
      },
      {
        name: 'day-photo-saved', seed: 'plan-day-lost', only: 'mobile', expectText: '1/1장 올렸어요', noText: [SAVED_TWICE, '다시 시도'], fulfill: ANSWER_LOST(DAY_PHOTOS_PATH),
        actions: [...OPEN_DAY_PHOTOS, PICK_DAY_PHOTOS(1), { focus: '.day-photo-thumb:has(img)' }],
      },
      {
        name: 'day-photo-retry', seed: 'plan-day-unread', only: 'mobile', expectText: '1/1장 올렸어요', noText: [SAVED_TWICE, 'Failed to fetch'], fulfill: [...ANSWER_LOST(DAY_PHOTOS_PATH), REREAD_LOST(DAY_PHOTOS_PATH)],
        actions: [...OPEN_DAY_PHOTOS, { wait: 500 }, PICK_DAY_PHOTOS(1), { focus: '.day-photo-error-text:has-text("fake-taken.jpg: 서버에 연결할 수 없습니다.")' }, { css: '.day-photo-upload-failures button:has-text("다시 시도")' }, { wait: 800 }, { focusedOn: '.day-photo-upload-status' }, { focus: '.day-photo-thumb:has(img)' }],
      },
      /* 여러 장 가운데 하나만 거절됐다. 읽어 주는 자리에는 한 줄만 있고 실패 목록은 그 밖에 있다 */
      {
        name: 'day-photo-one-failed', seed: 'plan-day-partial', only: 'mobile', expectText: '1장을 올렸어요. 1장을 올리지 못했어요.',
        fulfill: [{ match: DAY_PHOTOS_PATH, method: 'POST', respond: (route, n) => (n === 2 ? route.fulfill({ status: 413, contentType: 'application/problem+json', body: JSON.stringify({ status: 413, code: 'PLAN047', detail: '지어낸 까닭으로 큽니다.' }) }) : route.fallback()) }],
        actions: [...OPEN_DAY_PHOTOS, PICK_DAY_PHOTOS(2), { focus: '.day-photo-upload-line:not(:has(li)) ~ .day-photo-upload-failures button' }],
      },
      {
        name: 'day-photo-timeout', seed: 'plan-day-photo', only: 'mobile', expectText: 'fake-taken.jpg: 연결이 느려 올리지 못했어요. 다시 시도해 주세요.',
        fulfill: [{ match: DAY_PHOTOS_PATH, method: 'POST', status: 408, problem: { code: 'COMMON408', detail: '지어낸 까닭' } }],
        actions: [...OPEN_DAY_PHOTOS, PICK_DAY_PHOTOS(1), { focus: '.day-photo-upload-failures button:has-text("다시 시도")' }],
      },
      {
        name: 'day-photo-timeout-twice', seed: 'plan-day-slow', only: 'mobile', expectText: `fake-taken.jpg: ${SLOW_TWICE}`,
        fulfill: [{ match: DAY_PHOTOS_PATH, method: 'POST', status: 408, problem: { code: 'COMMON408', detail: '지어낸 까닭' } }],
        actions: [...OPEN_DAY_PHOTOS, PICK_DAY_PHOTOS(1), { css: '.day-photo-upload-failures button:has-text("다시 시도")' }, { focus: '.day-photo-upload-failures button:has-text("다시 시도")' }],
      },
      /* 올리는 중의 Escape는 묻고(계속 올리기), "그만두기"도 같은 창을 띄운다 */
      {
        name: 'day-photo-stop-ask', seed: 'plan-day-photo', only: 'mobile', expectText: '이미 올라간 사진은 남아요.',
        fulfill: [{ match: DAY_PHOTOS_PATH, method: 'POST', respond: () => new Promise(() => {}) }],
        actions: [...OPEN_DAY_PHOTOS, PICK_DAY_PHOTOS(2), { press: 'Escape' }, { click: '계속 올리기' }, { focus: '.upload-stop' }, { click: '그만두기' }, { focus: '.myworld-dialog:has-text("올리기를 그만둘까요?") .btn-danger' }],
      },
      /* 그만두면 보내던 한 장을 마치고 창을 닫는다. 둘째 장을 보내면 답이 없어 창이 닫히지 않고 아래 조작이 실패한다 */
      {
        name: 'day-photo-stop', seed: 'plan-day-stop', only: 'mobile', noText: ['올리는 중', '그만두기'],
        fulfill: [{ match: DAY_PHOTOS_PATH, method: 'POST', respond: async (route, n) => { if (n > 1) return undefined; await new Promise((r) => { setTimeout(r, 2000); }); return route.fallback(); } }],
        actions: [...OPEN_DAY_PHOTOS, PICK_DAY_PHOTOS(2), { click: '그만두기' }, { click: '그만 올리기' }, { wait: 2500 }, { css: '.day-sheet-btn:has-text("사진")' }, { focus: '.day-photo-sheet .day-photo-thumb' }],
      },
      /* 그만둔 뒤 마지막 장이 실패하거나 알 수 없으면 창이 남는다. 다시 시도에는 보내지 않은 장이 섞이지 않는다 */
      {
        name: 'day-photo-stop-failed', seed: 'plan-day-stop', only: 'mobile', expectText: ONE_FAILED_ONE_SKIPPED, noText: [SENT_SKIPPED, '올라갔는지'], fulfill: STOP_ENDING('failed'),
        actions: [...OPEN_DAY_PHOTOS, PICK_DAY_PHOTOS(2), ...STOP_UPLOAD, { focusedOn: '.day-photo-upload-status' }, DAY_RESULT(ONE_FAILED_ONE_SKIPPED)],
      },
      {
        name: 'day-photo-stop-unknown', seed: 'plan-day-stop', only: 'mobile', expectText: ONE_UNKNOWN_ONE_SKIPPED, noText: [SENT_SKIPPED, '올리지 못했어요'], fulfill: STOP_ENDING('unknown'),
        actions: [...OPEN_DAY_PHOTOS, PICK_DAY_PHOTOS(2), ...STOP_UPLOAD, DAY_RESULT(ONE_UNKNOWN_ONE_SKIPPED)],
      },
      {
        name: 'day-photo-stop-retry', seed: 'plan-day-stop', only: 'mobile', expectText: '1장을 올렸어요. 1장은 올리지 않았어요.', noText: [SENT_SKIPPED], fulfill: STOP_ENDING('failed'),
        actions: [...OPEN_DAY_PHOTOS, PICK_DAY_PHOTOS(2), ...STOP_UPLOAD, { css: '.day-photo-upload-failures button:has-text("다시 시도")' }, { wait: 800 }, { focusedOn: '.day-photo-upload-status' }],
      },
      {
        name: 'day-photo-stop-before-send', seed: 'plan-day-stop', only: 'mobile', expectText: NONE_SENT, noText: [SENT_SKIPPED, '올리는 중'], fulfill: SLOW_LIST(0),
        actions: [
          ...OPEN_DAY_PHOTOS, { wait: 4500 }, PICK_DAY_PHOTOS(2), { click: '그만두기' }, { wait: 4500 },
          { focusedOn: '.day-photo-upload-status' }, { focus: '.day-photo-upload-again .btn-primary:text-is("고른 2장 올리기")' },
        ],
      },
      {
        name: 'day-photo-before-send-again', seed: 'plan-day-stop', only: 'mobile', expectText: '2/2장 올렸어요', noText: [SENT_SKIPPED, '올린 사진이 없어요'], fulfill: SLOW_LIST(2),
        actions: [...OPEN_DAY_PHOTOS, { wait: 4500 }, PICK_DAY_PHOTOS(2), { press: 'Escape' }, { wait: 4500 }, { click: '고른 2장 올리기' }, { wait: 8000 }],
      },
      {
        name: 'day-photo-before-send-close', seed: 'plan-day-stop', only: 'mobile', noText: [SENT_SKIPPED, '올린 사진이 없어요'], fulfill: SLOW_LIST(0),
        actions: [
          ...OPEN_DAY_PHOTOS, { wait: 4500 }, PICK_DAY_PHOTOS(1), { css: '.day-photo-sheet [aria-label="닫기"]' }, { focus: '.day-photo-upload-again button' },
          { click: '닫기' }, { wait: 4500 }, { css: '.day-sheet-btn:has-text("사진")' },
        ],
      },
      /* 준비하는 중에서 올리는 중으로 바뀔 때 읽어 주는 자리의 글은 한 번씩만 바뀐다 */
      {
        name: 'day-photo-preparing', seed: 'plan-day-stop', only: 'mobile', expectText: '올리는 중 1/2',
        fulfill: [
          { match: DAY_PHOTOS_PATH, method: 'GET', respond: async (route) => { await new Promise((r) => { setTimeout(r, 2000); }); return route.fallback(); } },
          { match: DAY_PHOTOS_PATH, method: 'POST', respond: () => new Promise(() => {}) },
        ],
        actions: [...OPEN_DAY_PHOTOS, { wait: 2500 }, { watch: '.day-photo-upload-status' }, PICK_DAY_PHOTOS(2), { wait: 2500 }, { heard: [PREPARING, '올리는 중 1/2'] }],
      },
      /* "그만두기"에 포커스를 둔 채, 또 묻는 창이 떠 있는 채 올리기가 끝나면 결과 안내로 간다 */
      {
        name: 'day-photo-stop-focus', seed: 'plan-day-stop', only: 'mobile', expectText: '1/1장 올렸어요', fulfill: STOP_ENDING('saved'),
        actions: [...OPEN_DAY_PHOTOS, PICK_DAY_PHOTOS(1), { focus: '.upload-stop' }, { wait: 3000 }, { focusedOn: '.day-photo-upload-status' }],
      },
      {
        name: 'day-photo-stop-focus-asking', seed: 'plan-day-stop', only: 'mobile', expectText: '1/1장 올렸어요', noText: ['올리기를 그만둘까요?'], fulfill: STOP_ENDING('saved'),
        actions: [...OPEN_DAY_PHOTOS, PICK_DAY_PHOTOS(1), { focus: '.upload-stop' }, { click: '그만두기' }, { wait: 3000 }, { focusedOn: '.day-photo-upload-status' }],
      },
      /* 캘린더가 둘이면 올리는 중에도 고르기 칸이 좁아지지 않는다 */
      {
        name: 'day-photo-two-calendars', seed: 'plan-day-two', only: 'mobile', expectText: '올리는 중 1/2',
        fulfill: [{ match: DAY_PHOTOS_PATH, method: 'POST', respond: () => new Promise(() => {}) }],
        actions: [...OPEN_DAY_PHOTOS, PICK_DAY_PHOTOS(2), { focus: '.upload-stop' }],
      },
      {
        name: 'album-upload-stop', seed: 'plan-upload', expectText: '사진 1장을 올렸어요. 1장은 올리지 않았어요.', noText: [SENT_SKIPPED], fulfill: STOP_ENDING('saved'),
        actions: [...START_ALBUM, ...STOP_UPLOAD, { focus: '.album-photo:has(img)' }],
      },
      {
        name: 'album-upload-stop-failed', seed: 'plan-upload', expectText: ONE_FAILED_ONE_SKIPPED, noText: [SENT_SKIPPED, '올라갔는지'], fulfill: STOP_ENDING('failed'),
        actions: [...START_ALBUM, ...STOP_UPLOAD, ALBUM_RESULT(ONE_FAILED_ONE_SKIPPED, '실패한 1장 다시 시도')],
      },
      {
        name: 'album-upload-stop-unknown', seed: 'plan-upload', expectText: ONE_UNKNOWN_ONE_SKIPPED, noText: [SENT_SKIPPED, '올리지 못했어요'], fulfill: STOP_ENDING('unknown'),
        actions: [...START_ALBUM, ...STOP_UPLOAD, ALBUM_RESULT(ONE_UNKNOWN_ONE_SKIPPED, '1장 다시 시도')],
      },
      {
        name: 'album-upload-stop-retry', seed: 'plan-upload', expectText: '사진 1장을 올렸어요. 1장은 올리지 않았어요.', noText: [SENT_SKIPPED], fulfill: STOP_ENDING('failed'),
        actions: [...START_ALBUM, ...STOP_UPLOAD, { click: '실패한 1장 다시 시도' }, { focus: '.album-photo:has(img)' }],
      },
      {
        name: 'album-upload-stop-before-send', seed: 'plan-upload', expectText: NONE_SENT, noText: [SENT_SKIPPED, '올렸어요', '올리는 중'], fulfill: SLOW_LIST(0),
        actions: [...START_ALBUM, { click: '그만두기' }, { wait: 4500 }, { focus: '.myworld-dialog .btn-primary:text-is("고른 2장 올리기")' }],
      },
      /* 두 장의 날짜가 달라 늦춘 목록 읽기를 두 번 기다린다 */
      {
        name: 'album-upload-before-send-again', seed: 'plan-upload', only: 'mobile', expectText: '사진 2장을 올렸어요.', noText: [SENT_SKIPPED], fulfill: SLOW_LIST(2),
        actions: [...START_ALBUM, { css: '.myworld-dialog [aria-label="닫기"]' }, { wait: 4500 }, { click: '고른 2장 올리기' }, { wait: 11000 }, { focus: '.album-photo:has(img)' }],
      },
      {
        name: 'album-upload-before-send-close', seed: 'plan-upload', only: 'mobile', noText: [SENT_SKIPPED, '올렸어요'], fulfill: SLOW_LIST(0),
        actions: [...START_ALBUM, { press: 'Escape' }, { click: '닫기' }, { wait: 4500 }, { focus: 'body:not(:has(.myworld-dialog)) .album button' }],
      },
      {
        name: 'album-upload-preparing', seed: 'plan-upload', only: 'mobile', expectText: '올리는 중 1/2',
        fulfill: [
          { match: DAY_PHOTOS_PATH, method: 'GET', respond: async (route) => { await new Promise((r) => { setTimeout(r, 2000); }); return route.fallback(); } },
          { match: DAY_PHOTOS_PATH, method: 'POST', respond: () => new Promise(() => {}) },
        ],
        actions: [...START_ALBUM.slice(0, 2), { watch: '.album-upload-progress' }, ...START_ALBUM.slice(2), { wait: 2500 }, { heard: [PREPARING, '올리는 중 1/2'] }],
      },
      /* 저장한 뒤 500으로 답해도 목록을 다시 읽어 올린 것으로 세고, 저장하지 않은 500은 올리지 못한 것으로 센다 */
      {
        name: 'day-photo-saved-500', seed: 'plan-day-lost', only: 'mobile', expectText: '1/1장 올렸어요', noText: [SAVED_TWICE, '다시 시도'], fulfill: ANSWER_LOST(DAY_PHOTOS_PATH, 500),
        actions: [...OPEN_DAY_PHOTOS, PICK_DAY_PHOTOS(1), { wait: 800 }, { focusedOn: '.day-photo-upload-status' }, { focus: '.day-photo-thumb:has(img)' }],
      },
      {
        name: 'album-upload-failed-500', seed: 'plan-upload', only: 'mobile', expectText: '2장을 올리지 못했어요.', noText: ['올라갔는지', '올렸어요'],
        fulfill: [{ match: DAY_PHOTOS_PATH, method: 'POST', status: 500, problem: { code: 'COMMON500', detail: '지어낸 서버 오류입니다.' } }],
        actions: [...START_ALBUM, { wait: 1500 }, { focusedOn: '.album-upload-result' }, { focus: '.myworld-dialog .btn-primary:text-is("실패한 2장 다시 시도")' }],
      },
      /* 목록을 다시 읽지 못하면 알리고, 다시 불러오면 목록과 올린 수를 맞춘다. 다시 보내지 않는다 */
      {
        name: 'day-photo-unread', seed: 'plan-day-lost', only: 'mobile', expectText: '목록을 새로 불러오지 못했어요.', noText: [SAVED_TWICE],
        fulfill: [...ANSWER_LOST(DAY_PHOTOS_PATH, 500), { match: DAY_PHOTOS_PATH, method: 'GET', respond: (route) => (posted.has(pageOf(route)) ? route.abort() : route.fallback()) }],
        actions: [...OPEN_DAY_PHOTOS, { wait: 500 }, PICK_DAY_PHOTOS(1), { click: '다시 불러오기' }, { focusedOn: '.upload-unread button' }],
      },
      {
        name: 'day-photo-unread-reload', seed: 'plan-day-lost', only: 'mobile', expectText: '1/1장 올렸어요', noText: [SAVED_TWICE, '불러오지 못했어요', '다시 시도'], fulfill: [...ANSWER_LOST(DAY_PHOTOS_PATH, 500), REREAD_LOST(DAY_PHOTOS_PATH)],
        actions: [...OPEN_DAY_PHOTOS, { wait: 500 }, PICK_DAY_PHOTOS(1), { click: '다시 불러오기' }, { wait: 500 }, { focusedOn: '.day-photo-upload-status' }, { focus: '.day-photo-thumb:has(img)' }],
      },
      {
        name: 'album-upload-unread-reload', seed: 'plan-album-lost', only: 'mobile', expectText: '사진 1장을 올렸어요.', noText: [SAVED_TWICE, '다시 시도'], fulfill: [...ANSWER_LOST(DAY_PHOTOS_PATH, 500), REREAD_LOST(DAY_PHOTOS_PATH)],
        actions: [{ click: '앨범' }, { files: ['.album input[type="file"]', ALBUM_PHOTOS().slice(0, 1)] }, { click: '올리기' }, { click: '다시 불러오기' }, { focus: 'body:not(:has(.myworld-dialog)) .album-photo:has(img)' }],
      },
      /* 그만둔 직후에 이어 누른 것은 결과가 나온 창을 닫거나 다시 올리지 않는다: 빠른 두 번 누르기, Enter, 꾹 누른 Escape */
      ...[
        ['twice', [{ twice: '.upload-stop' }]],
        ['enter', [{ focus: '.upload-stop' }, { press: 'Enter' }, { press: 'Enter' }, { press: 'Enter' }]],
        ['escape', [{ hold: 'Escape' }]],
      ].flatMap(([how, stop]) => [
        {
          name: `day-photo-stop-${how}`, seed: 'plan-day-stop', only: 'mobile', expectText: NONE_SENT, noText: [SENT_SKIPPED], fulfill: SLOW_LIST(0),
          actions: [...OPEN_DAY_PHOTOS, { wait: 4500 }, PICK_DAY_PHOTOS(2), ...stop, { wait: 300 }, { focusedOn: '.day-photo-upload-status' }],
        },
        {
          name: `album-upload-stop-${how}`, seed: 'plan-upload', only: 'mobile', expectText: NONE_SENT, noText: [SENT_SKIPPED], fulfill: SLOW_LIST(0),
          actions: [...START_ALBUM, ...stop, { wait: 300 }, { focusedOn: '.album-upload-result' }],
        },
      ]),
      /* Chrome이 누르지 않은 채 쌓은 칸을 건너뛰는 것은 이 장면들(*-back-twice)이 재현하지 못한다. 그 규칙은 backLayers.test.js가 지킨다 */
      /* 그만둔 뒤 한 번 더 뒤로 가면 창만 닫힌다. 기록에 빈 칸이 없어 그다음 뒤로 가기는 앞서 한 주간 → 월간 바꾸기를 되돌린다 */
      {
        name: 'day-photo-back-twice', seed: 'plan-day-stop', only: 'mobile', noText: [SENT_SKIPPED], fulfill: SLOW_LIST(0),
        actions: [
          { css: '.calendar-view-switch [role="radio"]:has-text("주간")' }, { css: '.calendar-view-switch [role="radio"]:has-text("월간")' },
          ...OPEN_DAY_PHOTOS, { wait: 4500 }, PICK_DAY_PHOTOS(2), { back: true }, { focus: `.day-photo-sheet:has-text("${NONE_SENT}") .day-photo-upload-again button` },
          { back: true }, { focus: 'body:not(:has(.day-photo-sheet)) .day-sheet button' },
          /* 그날 창도 닫히며 쌓은 칸을 되돌린다. 되돌리기 전에 온 뒤로 가기는 그것과 겹친다(사람은 낼 수 없는 간격) */
          { press: 'Escape' }, { focus: NO_DIALOG }, { wait: 300 }, { back: true },
          { focus: '.calendar-view-switch [role="radio"][aria-checked="true"]:has-text("주간")' },
        ],
      },
      {
        name: 'album-upload-back-twice', seed: 'plan-upload', only: 'mobile', noText: [SENT_SKIPPED, '올렸어요'], fulfill: SLOW_LIST(0),
        actions: [...START_ALBUM, { back: true }, { focus: `.myworld-dialog:has-text("${NONE_SENT}") .btn-primary` }, { back: true }, { focus: 'body:not(:has(.myworld-dialog)) .album button' }],
      },
      /* 첫 장을 올린 뒤 둘째 날짜의 목록을 읽는 동안 그만두면 묻지 않고 올린 수와 올리지 않은 수를 함께 보인다 */
      {
        name: 'album-upload-stop-second-day', seed: 'plan-upload', expectText: '1장을 올렸어요. 1장은 올리지 않았어요.', noText: [SENT_SKIPPED, '올리기를 그만둘까요?'],
        fulfill: [
          { match: DAY_PHOTOS_PATH, method: 'GET', respond: async (route) => { if (posted.has(pageOf(route))) await new Promise((r) => { setTimeout(r, 6000); }); return route.fallback(); } },
          { match: DAY_PHOTOS_PATH, method: 'POST', respond: (route, n) => { posted.add(pageOf(route)); return n > 1 ? sentSkipped(route) : route.fallback(); } },
        ],
        actions: [...START_ALBUM, { wait: 1000 }, { click: '그만두기' }, { focusedOn: '.album-upload-result' }, { focus: '.myworld-dialog .btn-primary:text-is("고른 1장 올리기")' }],
      },
      /* 기프티콘도 500이면 올라갔는지 알 수 없다고 한다 */
      {
        name: 'gifticon-upload-500', seed: 'plan-gifticon-lost', only: 'mobile', expectText: UNSURE, noText: ['올리지 못했어요'], fulfill: ANSWER_LOST(/\/gifticons$/, 500),
        actions: [...OPEN_GIFTICONS, PICK_GIFTICONS(1), { click: '올리기' }, { wait: 800 }, { focusedOn: '.album-upload-result' }, { focus: '.myworld-dialog .btn-primary:text-is("1장 다시 시도")' }],
      },
      /* 다시 읽는 동안에는 캘린더를 바꿀 수 없고, 읽은 목록은 보낸 캘린더에만 들어간다 */
      {
        name: 'day-photo-reread', seed: 'plan-day-reread', only: 'mobile', expectText: '1/1장 올렸어요', fulfill: [REREAD_SLOW(DAY_PHOTOS_PATH, 2000), ...ALBUM_OTHER_CALENDAR.slice(0, 2), { match: new RegExp(`/${OTHER_CALENDAR.id}/days/[^/]+/photos$`), method: 'GET', data: [] }, ...ANSWER_LOST(DAY_PHOTOS_PATH)],
        actions: [...OPEN_DAY_PHOTOS, { wait: 500 }, PICK_DAY_PHOTOS(1), { focus: '.day-photo-upload-target[aria-disabled="true"]' }, { wait: 2500 }, { focus: '.day-photo-sheet:not(:has(.day-photo-group[aria-label^="지어낸 다른 캘린더"])) .day-photo-group[aria-label^="지어낸 그날 사진"] .day-photo-thumb' }],
      },
      /* 기프티콘 목록으로는 가릴 수 없다. 창을 닫으면 다시 읽은 보관함에 보이고, 다시 시도해도 한 장이다 */
      {
        name: 'gifticon-upload-unsure', seed: 'plan-gifticon-lost', only: 'mobile', expectText: UNSURE, fulfill: ANSWER_LOST(/\/gifticons$/),
        actions: [...OPEN_GIFTICONS, PICK_GIFTICONS(1), { click: '올리기' }, { focus: '.album-upload-progress:text-is("1장은 올라갔는지 알 수 없어요. 목록을 확인해 주세요.")' }, { focus: '.album-upload-row button:has-text("다시 시도")' }],
      },
      {
        name: 'gifticon-upload-unsure-close', seed: 'plan-gifticon-lost', only: 'mobile', fulfill: ANSWER_LOST(/\/gifticons$/),
        actions: [...OPEN_GIFTICONS, PICK_GIFTICONS(1), { click: '올리기' }, { css: '.myworld-dialog-close' }, { focus: '.gifticon-card:has(img)' }],
      },
      {
        name: 'gifticon-upload-retry', seed: 'plan-gifticon-flow', only: 'mobile', expectText: '기프티콘 1장을 올렸어요.', noText: [SAVED_TWICE], fulfill: ANSWER_LOST(/\/gifticons$/),
        actions: [...OPEN_GIFTICONS, PICK_GIFTICONS(1), { click: '올리기' }, { css: '.album-upload-row button:has-text("다시 시도")' }, { focus: '.gifticon-card:has(img)' }],
      },
      /* 앨범에서 캘린더를 바꾼 직후 앞 캘린더의 사진을 새 캘린더 주소로 요청하지 않는다 */
      {
        name: 'album-switch-calendar', seed: 'plan-album', only: 'mobile', expectText: '아직 사진이 없어요.', fulfill: ALBUM_OTHER_CALENDAR,
        noRequest: new RegExp(`/${OTHER_CALENDAR.id}/photos/`),
        actions: [{ click: '앨범' }, { focus: '.album-photo:has(img)' }, { select: ['.album-calendar', OTHER_CALENDAR.calendarName] }, { focus: '.album:has(.empty-state) .album-calendar' }],
      },
      /* 그날 사진 창에서 올릴 캘린더는 사용자가 고를 때만 바뀐다. 목록이 다시 읽혀도 그대로 올라간다 */
      ...['reordered', 'added', 'failed'].map((then) => ({
        name: `day-photo-calendars-${then}`, seed: 'plan-day-photo', only: 'mobile', expectText: '1/1장 올렸어요', noText: [WRONG_CALENDAR, '더 이상 볼 수 없어'], fulfill: DAY_PHOTOS_REREAD(then),
        actions: [
          ...OPEN_DAY_PHOTOS, { click: '변경 이력' }, { wait: 800 }, ...(then === 'failed' ? [] : [{ selected: [DAY_PHOTO_TARGET, '지어낸 그날 사진'] }]),
          PICK_DAY_PHOTOS(1), { focus: '.day-photo-thumb:has(img)' },
        ],
      })),
      /* 고른 캘린더가 없어지면 고르기를 비우고, 다시 고를 때까지 올리지 않는다 */
      /* 누르지 않은 갱신이라 포커스를 "사진 올리기"로 옮기지 않는다. 다른 캘린더의 사진도 읽지 못해(403) 누른 "변경 이력"은 사라진다 */
      {
        name: 'day-photo-calendar-gone', seed: 'plan-day-photo', only: 'mobile', expectText: '지어낸 그날 사진 캘린더를 더 이상 볼 수 없어 사진을 올릴 수 없어요.', noText: [WRONG_CALENDAR, '올렸어요'], fulfill: DAY_PHOTOS_REREAD('gone'),
        actions: [
          ...OPEN_DAY_PHOTOS, { click: '변경 이력' }, { wait: 800 }, { selected: [DAY_PHOTO_TARGET, '캘린더 고르기'] }, { focusedOn: 'body' }, PICK_DAY_PHOTOS(1), { focus: '.day-photo-upload .btn-primary[aria-disabled="true"]' },
        ],
      },
      {
        name: 'day-photo-calendar-gone-pick', seed: 'plan-day-photo', only: 'mobile', noText: ['더 이상 볼 수 없어'], fulfill: DAY_PHOTOS_REREAD('gone'),
        actions: [
          ...OPEN_DAY_PHOTOS, { click: '변경 이력' }, { wait: 800 }, { select: [DAY_PHOTO_TARGET, OTHER_CALENDAR.calendarName] }, { focusedOn: '.day-photo-upload:not(:has(select)) .btn-primary[aria-disabled="false"]' },
        ],
      },
      /* 올리는 중에 없어지면 남은 장은 보내지 않고 까닭을 목록에 남긴다 */
      {
        name: 'day-photo-calendar-gone-sending', seed: 'plan-day-photo', only: 'mobile', expectText: 'fake-undated.png: 지어낸 그날 사진 캘린더를 더 이상 볼 수 없어 올리지 않았어요.', noText: ['1/2장 올렸어요', '2/2장 올렸어요'],
        fulfill: calendarsReread(/\/days\/[^/]+\/photos$/, 'POST', 'gone'),
        actions: [...OPEN_DAY_PHOTOS, PICK_DAY_PHOTOS(2), { wait: 1500 }, { selected: [DAY_PHOTO_TARGET, '캘린더 고르기'] }],
      },
      /* 올리는 중에 그 캘린더에서 빠지면 남은 사진을 다른 캘린더로 보내지 않고 알린다 */
      {
        name: 'album-upload-calendar-gone', seed: 'plan-upload', expectText: '지어낸 올리기 캘린더를 더 이상 볼 수 없어 사진을 올리지 않았어요.', noText: ['올렸어요', '다시 시도'],
        fulfill: calendarsReread(/\/days\/[^/]+\/photos$/, 'POST', 'gone'),
        actions: [{ click: '앨범' }, { files: ['.album input[type="file"]', ALBUM_PHOTOS()] }, { click: '올리기' }, { wait: 1000 }, { focus: '.myworld-dialog:has-text("지어낸 올리기 캘린더에 올려요.") .btn-secondary:has-text("닫기")' }],
      },
      /* 목록을 다시 읽었는데 캘린더가 그대로면 이어서 올라간다 */
      {
        name: 'album-upload-calendars-reread', seed: 'plan-upload', expectText: '사진 2장을 올렸어요.', fulfill: calendarsReread(/\/days\/[^/]+\/photos$/, 'POST', 'same'),
        actions: [{ click: '앨범' }, { files: ['.album input[type="file"]', ALBUM_PHOTOS()] }, { click: '올리기' }, { wait: 1000 }, { focus: '.album-photo:has(img)' }],
      },
      /* 지우기 확인도 연 때의 캘린더에만 보낸다 */
      {
        name: 'album-delete-calendar-gone', seed: 'plan-album', expectText: '지어낸 앨범 캘린더를 더 이상 볼 수 없어 사진을 지우지 않았어요.', noText: ['지웠어요'],
        fulfill: calendarsReread(/\/plan\/calendars\/[^/]+\/photos$/, 'DELETE', 'gone'),
        actions: [
          { click: '앨범' }, { css: '.album-photo' }, { css: '[aria-label="사진 메뉴"]' }, { css: '.photo-viewer-menu-list .danger' }, { css: '.myworld-dialog-actions .btn-danger' }, { wait: 800 },
          { css: '[aria-label="사진 메뉴"]' }, { css: '.photo-viewer-menu-list .danger' }, { css: '.myworld-dialog-actions .btn-danger' }, { focus: 'body:not(:has(.photo-viewer)) .album' },
        ],
      },
      { name: 'gifticon', seed: 'plan-gifticon', expectText: '기한 지남', noText: ['undefined', 'NaN', 'null'], actions: [...OPEN_GIFTICONS, { focus: '.gifticon-card:has(img)' }] },
      { name: 'gifticon-used', seed: 'plan-gifticon', expectText: '님 · ', actions: [...OPEN_GIFTICONS, { css: '.gifticon-filter [role="radio"]:has-text("사용 완료")' }, { focus: '.gifticon-card.used:has(img)' }] },
      /* 이미 쓴 것은 흐린 채로 열리고 "그림 보기"를 눌러야 원본이 보인다 */
      {
        name: 'gifticon-used-viewer', seed: 'plan-gifticon',
        actions: [
          ...OPEN_GIFTICONS, { css: '.gifticon-filter [role="radio"]:has-text("전체")' }, { css: '.gifticon-card.used' },
          { focus: '.gifticon-viewer:has(.blurred .gifticon-viewer-thumb) button:has-text("그림 보기")' }, { css: '.gifticon-viewer button:has-text("그림 보기")' },
          { focus: '.gifticon-viewer:has(.gifticon-viewer-original) button:has-text("그림 가리기")' }, { css: '.gifticon-viewer button:has-text("그림 가리기")' },
          { focus: '.gifticon-viewer:has(.blurred) button:has-text("사용 완료 취소")' },
        ],
      },
      /* 처음 받을 때만 실패시킨다(dev의 StrictMode는 처음에 두 번 받으므로 둘 다). 실패해도 포커스는 닫기에 있고, "다시 시도"를 누르면 그림 자리로 간다 */
      {
        name: 'gifticon-retry', seed: 'plan-gifticon',
        fulfill: [{ match: /\/gifticons\/[^/]+\/original$/, respond: (route, calls) => (calls <= 2 ? route.fulfill({ status: 500 }) : route.fallback()) }],
        actions: [
          ...OPEN_GIFTICONS, { css: '.gifticon-card:not(.used)' }, { focus: '.gifticon-viewer-failed button' },
          { focus: '.gifticon-viewer [aria-label="닫기"]' }, { focusedOn: '.gifticon-viewer [aria-label="닫기"]' },
          { focus: '.gifticon-viewer-failed button' }, { press: 'Enter' }, { focusedOn: '.gifticon-viewer-stage' }, { focus: '.gifticon-viewer:has(.gifticon-viewer-original) .gifticon-viewer-stage' },
        ],
      },
      /* 고치기 창은 지금 값으로 채워 열린다. 뒤로 가기는 그 창만 닫는다 */
      {
        name: 'gifticon-edit', seed: 'plan-gifticon',
        actions: [
          ...OPEN_GIFTICONS, { css: '.gifticon-card' }, { css: '[aria-label="기프티콘 메뉴"]' }, { click: '이름·만료일 고치기' }, { back: true },
          { focus: 'body:not(:has(.myworld-dialog)) .gifticon-viewer [aria-label="닫기"]' }, { css: '[aria-label="기프티콘 메뉴"]' }, { click: '이름·만료일 고치기' },
          { valueIs: ['.myworld-dialog input.form-input', '지어낸 지난 쿠폰'] },
        ],
      },
      /* 손대지 않은 만료일은 저장 직전에 읽은 값으로 보내고, 일부러 비운 것은 비운 값으로 보낸다. 읽지 못하면 저장하지 않는다 */
      {
        name: 'gifticon-edit-by-other', seed: 'plan-gifticon', only: 'mobile', expectText: '이름과 만료일을 고쳤어요.', fulfill: GIFTICON_EDITED_BY_OTHER({ sent: '2099-12-31' }),
        actions: [...OPEN_GIFTICON_EDIT, { fill: ['.myworld-dialog input.form-input', '지어낸 새 이름'] }, { click: '저장' }, { focus: 'body:not(:has(.myworld-dialog)) .gifticon-viewer:has-text("2099년 12월 31일까지") [aria-label="닫기"]' }],
      },
      {
        name: 'gifticon-edit-clear', seed: 'plan-gifticon', only: 'mobile', expectText: '이름과 만료일을 고쳤어요.', fulfill: GIFTICON_EDITED_BY_OTHER({ sent: null }),
        actions: [...OPEN_GIFTICON_EDIT, { css: '.myworld-dialog .gifticon-expiry-row .btn-ghost' }, { click: '저장' }, { focus: 'body:not(:has(.myworld-dialog)) .gifticon-viewer [aria-label="닫기"]' }],
      },
      {
        name: 'gifticon-edit-reread-failed', seed: 'plan-gifticon', only: 'mobile', noText: ['고쳤어요'], fulfill: GIFTICON_EDITED_BY_OTHER({ reread: 'failed' }),
        noRequest: /\/gifticons\/[^/]+$/,
        actions: [...OPEN_GIFTICON_EDIT, { fill: ['.myworld-dialog input.form-input', '지어낸 새 이름'] }, { click: '저장' }, { focus: '.myworld-dialog:has(.album-upload-warning) .btn-primary' }, { valueIs: ['.myworld-dialog input.form-input', '지어낸 새 이름'] }],
      },
      /* 캘린더를 바꾸면 앞 캘린더의 그림을 새 캘린더 주소로 요청하지 않고, 늦게 온 앞 캘린더의 목록도 보이지 않는다 */
      {
        name: 'gifticon-switch-calendar', seed: 'plan-gifticon', only: 'mobile', expectText: '아직 기프티콘이 없어요.', noText: ['지어낸 케이크'], fulfill: GIFTICON_OTHER_CALENDAR,
        noRequest: new RegExp(`/${OTHER_CALENDAR.id}/gifticons/`),
        actions: [
          ...OPEN_GIFTICONS, { focus: '.gifticon-card:has(img)' }, { select: ['.album-calendar', OTHER_CALENDAR.calendarName] }, { focus: '.gifticons:has(.empty-state) .album-calendar' },
          { select: ['.album-calendar', '지어낸 보관함'] }, { focus: '.gifticon-card:has(img)' }, { css: '.gifticon-filter [role="radio"]:has-text("전체")' },
          { select: ['.album-calendar', OTHER_CALENDAR.calendarName] }, { wait: 800 }, { focus: '.gifticons:has(.empty-state) .album-calendar' },
        ],
      },
      /* 올리기 → 크게 보기 → 사용 완료 → 흐려짐 → 취소. 폭·테마마다 한 장씩 쌓이고 끝에는 모두 안 쓴 것이다 */
      {
        name: 'gifticon-flow', seed: 'plan-gifticon-flow', expectText: '사용 완료를 취소했어요.', expectRequest: [/\/gifticons$/, /\/used$/],
        actions: [
          ...OPEN_GIFTICONS, PICK_GIFTICONS(1), { fill: ['.album-upload-row input.form-input', '지어낸 커피 한 잔'] },
          { fill: ['.album-upload-row .myworld-seg--year', '2099'] }, { fill: ['.album-upload-row .myworld-seg:nth-of-type(2)', '12'] }, { fill: ['.album-upload-row .myworld-seg:nth-of-type(3)', '31'] },
          { click: '올리기' }, { focus: '.gifticon-card:has(img):has-text("2099년 12월 31일까지")' }, { css: '.gifticon-card' }, { focusedOn: '.gifticon-viewer [aria-label="닫기"]' },
          { focus: '.gifticon-viewer:has(.gifticon-viewer-original) .gifticon-viewer-use' }, { css: '.gifticon-viewer-use' }, { css: '.myworld-dialog-actions .btn-primary' },
          { focus: '.gifticon-viewer:has(.blurred) button:has-text("사용 완료 취소")' }, { back: true }, { focusedOn: '.gifticon-card.used' },
          { css: '.gifticon-card.used' }, { css: '.gifticon-viewer button:has-text("사용 완료 취소")' }, { focus: '.gifticon-viewer:has(.gifticon-viewer-original) .gifticon-viewer-use' },
        ],
      },
      {
        name: 'gifticon-upload-confirm', seed: 'plan-gifticon-flow', expectText: 'JPEG, PNG, WebP 사진만 올릴 수 있습니다.',
        actions: [
          ...OPEN_GIFTICONS, PICK_GIFTICONS(3), { fill: ['.album-upload-row .myworld-seg--year', '2099'] }, { click: '올리기' },
          { focusedOn: '.album-upload-row .myworld-seg--year' }, { focus: '.album-upload-row input.form-input' }, { focus: '.album-upload-row:has-text("만료일을 끝까지 적거나 비워 주세요.") input.form-input' },
        ],
      },
      /* 한도에 닿으면 남은 장은 보내지 않는다 */
      {
        name: 'gifticon-full', seed: 'plan-gifticon-flow', expectText: '안 쓴 기프티콘은 500개까지 둘 수 있어요.',
        fulfill: [{ match: /\/gifticons$/, method: 'POST', status: 409, problem: { code: 'PLAN053', detail: '지어낸 까닭' } }],
        actions: [...OPEN_GIFTICONS, PICK_GIFTICONS(2), { click: '올리기' }, { focus: '.album-upload-row:nth-child(2):has-text("올리지 못함") button:has-text("다시 시도")' }],
      },
      /* 기프티콘 창도 연 때의 캘린더에만 보낸다. 빠지면 남은 것을 보내지 않고 알린다 */
      {
        name: 'gifticon-upload-calendar-gone', seed: 'plan-gifticon-flow', expectText: '지어낸 새 보관함 캘린더를 더 이상 볼 수 없어 기프티콘을 올리지 않았어요.', noText: ['올렸어요', '다시 시도'],
        fulfill: calendarsReread(/\/gifticons$/, 'POST', 'gone'),
        actions: [...OPEN_GIFTICONS, PICK_GIFTICONS(2), { click: '올리기' }, { wait: 1000 }, { focus: '.myworld-dialog:has-text("지어낸 새 보관함 캘린더에 올려요.") .btn-secondary:has-text("닫기")' }],
      },
      {
        name: 'gifticon-use-calendar-gone', seed: 'plan-gifticon', expectText: '지어낸 보관함 캘린더를 더 이상 볼 수 없어 사용 완료로 표시하지 않았어요.', noText: ['표시했어요'],
        fulfill: calendarsReread(/\/gifticons\/[^/]+\/used$/, 'PUT', 'gone'),
        actions: [
          ...OPEN_GIFTICONS, { css: '.gifticon-card' }, { css: '.gifticon-viewer-use' }, { css: '.myworld-dialog-actions .btn-primary' }, { wait: 800 },
          { css: '.gifticon-viewer-use' }, { css: '.myworld-dialog-actions .btn-primary' }, { focus: 'body:not(:has(.gifticon-viewer)) .gifticons' },
        ],
      },
      /* 내가 눌렀지만 다른 멤버가 먼저 표시했다 */
      {
        name: 'gifticon-used-by-other', seed: 'plan-gifticon', expectText: '방금 지어낸 멤버님이 사용 완료로 표시했어요.',
        fulfill: [{
          match: /\/gifticons\/[^/]+\/used$/, method: 'PUT',
          respond: (route) => route.fulfill({
            status: 200, contentType: 'application/json',
            body: JSON.stringify({ success: true, data: { id: new URL(route.request().url()).pathname.split('/').at(-2), title: null, expireDate: null, uploaderName: '지어낸 멤버', createDt: '2026-12-26T03:00:00', usedYn: 'Y', usedByName: '지어낸 멤버', usedDt: '2026-12-26T03:04:05', width: 60, height: 120, imageVersion: 1 } }),
          }),
        }],
        actions: [...OPEN_GIFTICONS, { css: '.gifticon-card' }, { css: '.gifticon-viewer-use' }, { css: '.myworld-dialog-actions .btn-primary' }, { focus: '.gifticon-viewer:has(.blurred) button:has-text("그림 보기")' }],
      },
      { name: 'loading', mock: 'loading' },
      { name: 'error', mock: 'error' },
      { name: 'silent-login', login: 'silent' },
      { name: 'login-none', login: 'none' },
    ],
  },
  blog: {
    port: 5177,
    scenes: [
      { name: 'list', anonymous: true },
      { name: 'post', path: '/posts/go-first-service', anonymous: true },
      { name: 'post-scrolled', path: '/posts/go-first-service', anonymous: true, only: 'mobile', actions: [{ scroll: 1200 }, { headerOpaque: true }] },
      { name: 'not-found', path: '/posts/no-such-post', anonymous: true },
      /* 본문이 늦게 오는 경우: 글을 바로 연다 */
      { name: 'toc-direct', path: '/posts/toc-first', anonymous: true, fulfill: BLOG_FAKE_POSTS, actions: [{ scroll: 200 }, BLOG_TOC_ON('첫째-절')] },
      /* 제목 주소로 바로 연 글은 그 제목으로 내려가고 목차가 그 제목을 짚는다 */
      { name: 'toc-hash', path: '/posts/toc-first#셋째-절', anonymous: true, fulfill: BLOG_FAKE_POSTS, actions: [BLOG_TOC_ON('셋째-절')] },
      /* 다른 글로 옮긴 뒤, 그리고 본문 렌더러를 이미 받아 둔 채 뒤로 돌아온 뒤 */
      {
        name: 'toc-moved', path: '/posts/toc-first', anonymous: true, fulfill: BLOG_FAKE_POSTS,
        actions: [{ css: '.series-nav-next' }, { scroll: 200 }, BLOG_TOC_ON('다른-절'), { back: true }, { scroll: 200 }, BLOG_TOC_ON('첫째-절')],
      },
      { name: 'toc-none', path: '/posts/toc-none', anonymous: true, fulfill: BLOG_FAKE_POSTS, expectText: '제목이 없는 지어낸 글', noText: ['목차'] },
      /* 초록 바탕의 글자(단계 번호, 댓글 단추 hover). 빈 칸이라 눌러도 보내지 않고 마우스만 올라간다 */
      { name: 'green-comment', path: '/posts/toc-first', anonymous: true, fulfill: BLOG_FAKE_POSTS, actions: [{ css: '.comments button.primary' }] },
      /* 발행일 칸은 저장한 글에만 있다. 하루를 고른 뒤 다시 열어 고른 날짜를 남긴다 */
      {
        name: 'green-calendar', path: '/manage/posts/FAKE-POST', admin: true, fulfill: [BLOG_FAKE_DRAFT],
        actions: [{ css: '.myworld-seg-calendar-btn' }, { css: '.react-datepicker__day--015:not(.react-datepicker__day--outside-month)' }, { css: '.myworld-seg-calendar-btn' }],
      },
      { name: 'green-settings', path: '/manage/settings', admin: true, actions: [{ css: '.settings-btn:has-text("수정")' }] },
      { name: 'loading', mock: 'loading', anonymous: true },
      { name: 'error', mock: 'error', anonymous: true },
      { name: 'manage', path: '/manage', admin: true },
      /* 블로그에서 로그인이 필요한 곳은 운영 관리뿐이다 */
      { name: 'silent-login', login: 'silent', path: '/manage', admin: true },
      { name: 'login-none', login: 'none', path: '/manage' },
    ],
  },
  admin: {
    port: 5178,
    admin: true,
    scenes: [
      { name: 'accounts' },
      { name: 'services', actions: [{ click: '서비스 관리' }] },
      { name: 'gateway', actions: [{ click: 'Gateway 모니터링' }] },
      { name: 'icons', actions: [{ click: '아이콘 관리' }] },
      { name: 'policies', actions: [{ click: '등급·접근 정책' }] },
      { name: 'settings', actions: [{ click: '시스템 설정' }] },
      { name: 'error', mock: 'error' },
      { name: 'silent-login', login: 'silent' },
      { name: 'login-none', login: 'none' },
    ],
  },
  notify: {
    port: 5181,
    /* 가입 절차가 없다. 로그인한 사용자면 바로 쓴다 */
    scenes: [
      { name: 'rooms-empty', expectText: '아직 알림이 없어요', fulfill: [NOTIFY_STREAM_IDLE, { match: NOTIFY_ROOMS_MATCH, method: 'GET', data: { unreadCount: 0, rooms: [] } }] },
      /* 여러 방: 한글 이름, 마지막 알림 제목 한 줄, 시각(오늘·올해·다른 해), 안 읽은 수 */
      {
        name: 'rooms', expectText: '포트폴리오', noText: ['undefined'],
        fulfill: [NOTIFY_STREAM_IDLE, { match: NOTIFY_ROOMS_MATCH, method: 'GET', data: NOTIFY_ROOMS(2, [{ service: 'portfolio', unreadCount: 0, last: { id: NOTIFY_ID(10), title: '지어낸 포트폴리오 알림', occurredAt: '2025-11-02T02:00:00Z' } }]) }],
      },
      /* 방 하나: 날짜 구분선, important, 긴 본문, 태그가 글자로 보이는 본문, 링크가 없는 알림. 읽음 요청이 나가야 한다 */
      {
        name: 'room', path: '/rooms/plan', expectText: '<b>굵게</b>', noText: ['undefined'], expectRequest: [/\/api\/v1\/notify\/rooms\/plan\/read$/],
        fulfill: [
          NOTIFY_STREAM_IDLE,
          { match: NOTIFY_ROOMS_MATCH, method: 'GET', data: NOTIFY_ROOMS(0) },
          { match: NOTIFY_LIST_MATCH, method: 'GET', data: { items: NOTIFY_ROOM_ITEMS, hasNext: false, nextBefore: NOTIFY_ID(1) } },
          NOTIFY_READ,
        ],
      },
      /* 위로 올려 더 읽는 중: 첫 쪽은 주고 before가 붙은 요청은 보류한다 */
      {
        name: 'room-loading-more', path: '/rooms/plan', expectText: '이전 알림을 불러오는 중', expectRequest: [/\/notifications\?before=/],
        fulfill: [
          NOTIFY_STREAM_IDLE,
          { match: NOTIFY_ROOMS_MATCH, method: 'GET', data: NOTIFY_ROOMS(0) },
          {
            match: NOTIFY_LIST_MATCH, method: 'GET',
            respond: (route) => (new URL(route.request().url()).searchParams.has('before')
              ? undefined
              : notifyJson(route, { items: NOTIFY_ROOM_ITEMS.slice(0, 2), hasNext: true, nextBefore: NOTIFY_ID(5) })),
          },
          NOTIFY_READ,
        ],
      },
      /* 위를 읽는 중에 온 새 알림: 목록은 자리를 지키고 "새 알림 1개" 버튼만 뜬다. 방 목록의 마지막 알림과 안 읽은 수도 바뀐다 */
      {
        name: 'room-new-below', path: '/rooms/plan', expectText: '새 알림 1개', noText: ['undefined', '실시간 연결이 끊'],
        fulfill: NOTIFY_NEW_BELOW_FULFILL, actions: [{ css: '.noti-delete' }, { wait: 2500 }],
      },
      /* 실시간 연결이 끊겨 다시 붙는 중(503): 머리 아래에 작게 보이고, 목록은 30초 주기 읽기로 그대로 쓴다 */
      {
        name: 'stream-reconnecting', path: '/rooms/plan', expectText: '실시간 연결이 끊겨 다시 연결하는 중이에요', noText: ['undefined'],
        fulfill: [
          { match: NOTIFY_STREAM_MATCH, method: 'GET', status: 503, problem: { code: 'COMMON503', detail: '지어낸 점검 중' } },
          { match: NOTIFY_ROOMS_MATCH, method: 'GET', data: NOTIFY_ROOMS(0) },
          { match: NOTIFY_LIST_MATCH, method: 'GET', data: { items: NOTIFY_ROOM_ITEMS, hasNext: false, nextBefore: NOTIFY_ID(1) } },
          NOTIFY_READ,
        ],
      },
      /* 다시 붙기를 그만둔 뒤(요청이 틀렸다는 400): "다시 연결하는 중"이 아니라 "끊겼어요"와 "다시 연결" 버튼 */
      {
        name: 'stream-stopped', expectText: '실시간 연결이 끊겼어요', noText: ['다시 연결하는 중'],
        fulfill: [
          { match: NOTIFY_STREAM_MATCH, method: 'GET', status: 400, problem: { code: 'COMMON400', detail: '지어낸 잘못된 요청' } },
          { match: NOTIFY_ROOMS_MATCH, method: 'GET', data: NOTIFY_ROOMS(2) },
        ],
      },
      { name: 'error', mock: 'error', expectText: '방 목록을 불러오지 못했어요' },
      { name: 'silent-login', login: 'silent' },
      { name: 'login-none', login: 'none' },
    ],
  },
  yuunnmy: {
    port: 5179,
    /* 정회원은 관리자 승인으로만 된다(join은 승인 없이 403 ACCESS003). 신청 → 관리자 승인 */
    enroll: (token) => yuunnmyEnroll(token),
    users: {
      none: () => newUser('yuunnmy', { enroll: false }),
      pending: async () => {
        const token = await newUser('yuunnmy', { enroll: false });
        await api('POST', '/api/v1/yuunnmy/access/requests', { note: '화면 확인용 지어낸 신청이에요' }, token);
        return token;
      },
      rejected: async () => {
        const token = await newUser('yuunnmy', { enroll: false });
        const request = await api('POST', '/api/v1/yuunnmy/access/requests', { note: '거절될 지어낸 신청' }, token);
        await api('POST', `/api/v1/yuunnmy/access/admin/requests/${request.requestId}/reject`, undefined, await yuunnmyAdmin());
        return token;
      },
      /* 관리자이지만 정회원은 아니다. 관리자 화면은 정회원 확인과 상관없이 열려야 한다 */
      admin: () => yuunnmyAdmin(),
    },
    scenes: [
      { name: 'silent-login', login: 'silent' },
      { name: 'login-none', login: 'none' },
      { name: 'list-empty' },
      /* 같은 가게 리뷰가 둘이면 만든 순서로 "1번째 리뷰·2번째 리뷰", 줄마다 만든 때·컨셉과 지우기(만드는 중이면 막힘) */
      { name: 'list-same-store', expectText: '2번째 리뷰', fulfill: SAME_STORE_FULFILL },
      /* 지우기 확인 창: 가게·만든 날짜·사진 수·초안 수, 되돌릴 수 없음, 확정한 리뷰라 네이버 글은 남는다는 줄 */
      {
        name: 'list-delete-confirm', only: 'mobile', expectText: '네이버에 이미 저장한 글은 그대로 남아요.', fulfill: SAME_STORE_FULFILL,
        actions: [{ css: '.review-actions button' }, { wait: 500 }],
      },
      /* 새 입력 화면: 가게 → 시킨 메뉴 → 포인트 → 컨셉 → 사진, 하단 고정 "초안 만들기". 컨셉 목록은 로컬 시드(털털한·단정한·유쾌한) */
      /* 직접 적는 위치 칸은 없다(T-40an, 지도 장소로 고른다) */
      { name: 'new-review', expectText: '포스팅 컨셉', noText: ['위치 (선택)', '예전에 적은 위치'], noRequest: /\/review\/admin\//, actions: [{ click: '새 리뷰' }, { wait: 400 }] },
      /* 예전 리뷰의 위치는 읽기 글과 "지우기"만. 지우면 저장할 때 반영된다고 안내한다 */
      {
        name: 'review-with-old-location', seed: true, expectText: OLD_LOCATION, noText: ['위치 (선택)'], fulfill: OLD_LOCATION_FULFILL,
        actions: [{ click: '가상 국수집' }, { wait: 800 }],
      },
      {
        name: 'review-old-location-cleared', seed: true, only: 'mobile', expectText: '예전에 적은 위치를 지웠어요', fulfill: OLD_LOCATION_FULFILL,
        actions: [{ click: '가상 국수집' }, { wait: 800 }, { click: '지우기' }, { wait: 200 }],
      },
      /*
       * 폰에서 사진 다섯 장을 한 번에 고른다. 첫 장은 실제로 올리고, 둘째는 형식 오류(REVIEW013), 셋째는 응답을 보류해 올리는 중,
       * 넷째·다섯째는 기다림으로 남는다(진행·실패 섞임)
       */
      {
        name: 'review-uploading', seed: true, only: 'mobile', expectText: '다시 시도',
        fulfill: [{
          match: /\/reviews\/[^/]+\/photos$/, method: 'POST',
          respond: (route, n) => {
            if (n === 1) return route.fallback();
            if (n === 2) return route.fulfill({ status: 400, contentType: 'application/problem+json', body: JSON.stringify({ status: 400, code: 'REVIEW013', detail: '지원하지 않는 형식입니다.' }) });
            return new Promise(() => {});
          },
        }],
        actions: [{ click: '가상 국수집' }, { wait: 600 }, { files: ['input[type="file"]', PICKED_PHOTOS()] }, { wait: 1500 }],
      },
      /* 시킨 메뉴 줄(T-40z): 이름·가격을 적고 Enter로 다음 줄. 가격은 비워도 된다 */
      {
        name: 'menu-input', expectText: '2/20줄', noRequest: /\/review\/admin\//,
        actions: [
          { click: '새 리뷰' }, { wait: 400 }, { fill: ['input[required]', '가상 국수집'] },
          { fill: [MENU_NAME(1), '가상 국수'] }, { fill: [MENU_PRICE(1), '9,000원'] }, { css: MENU_PRICE(1) }, { press: 'Enter' },
          { fill: [MENU_NAME(2), '가상 만두'] }, { wait: 200 },
        ],
      },
      /* 메뉴가 비면 저장을 막고 메뉴 칸 아래에 안내한다(서버로 보내지 않는다) */
      {
        name: 'menu-input-empty', only: 'mobile', expectText: '시킨 메뉴를 한 줄 이상 적어 주세요.',
        actions: [{ click: '새 리뷰' }, { wait: 400 }, { fill: ['input[required]', '가상 국수집'] }, { click: '저장' }, { wait: 300 }],
      },
      /* 안내가 뜬 뒤 메뉴 이름을 한 글자라도 적으면 안내와 aria-invalid가 바로 풀린다(T-40ac) */
      {
        name: 'menu-input-recovered', only: 'mobile', expectText: '1/20줄', noText: ['시킨 메뉴를 한 줄 이상 적어 주세요.'],
        actions: [
          { click: '새 리뷰' }, { wait: 400 }, { fill: ['input[required]', '가상 국수집'] }, { click: '저장' }, { wait: 300 },
          { fill: [MENU_NAME(1), '가'] }, { wait: 200 },
        ],
      },
      /* 네이버 장소 고르기(지어낸 결과 3곳). 실제 네이버 검색은 부르지 않는다 */
      {
        name: 'place-search', seed: true, expectText: '가상 국수집 <b>2호점</b>', fulfill: PLACES_FULFILL,
        actions: [{ click: '가상 국수집' }, { wait: 600 }, { click: '네이버에서 찾기' }, { wait: 500 }],
      },
      {
        name: 'place-picked', seed: true, only: 'mobile', expectText: '장소를 골랐어요: 가상 국수집 본점', noText: ['가게 이름이나 주소'], fulfill: PLACES_FULFILL,
        actions: [{ click: '가상 국수집' }, { wait: 600 }, { click: '네이버에서 찾기' }, { wait: 500 }, { click: '가상 국수집 본점' }, { wait: 300 }],
      },
      /*
       * 검색어 칸(T-40bw): 처음 값은 가게 이름, 사람이 바꾸면 그 값으로 찾고 Enter로도 찾는다. 빈 검색어는 서버로 보내지 않고 안내한다.
       * 검색어는 요청 query 로 본다(expectRequest)
       */
      {
        name: 'place-query-edit', seed: true, only: 'mobile', expectText: '‘지어낸동 지점’(으)로 찾은 결과', fulfill: PLACES_FULFILL,
        expectRequest: [/\/places\?query=%EC%A7%80%EC%96%B4%EB%82%B8%EB%8F%99(%20|\+)%EC%A7%80%EC%A0%90$/],
        actions: [{ click: '가상 국수집' }, { wait: 600 }, { fill: ['input[id$="place-query-input"]', '지어낸동 지점'] }, { press: 'Enter' }, { wait: 500 }],
      },
      {
        name: 'place-query-initial', seed: true, only: 'mobile', expectText: '‘가상 국수집’(으)로 찾은 결과', fulfill: PLACES_FULFILL,
        actions: [{ click: '가상 국수집' }, { wait: 600 }, { click: '네이버에서 찾기' }, { wait: 500 }],
      },
      {
        name: 'place-query-empty', seed: true, only: 'mobile', expectText: '가게 이름이나 주소를 적어 주세요(100자까지).', fulfill: PLACES_FULFILL,
        noRequest: /\/review\/places/,
        actions: [{ click: '가상 국수집' }, { wait: 600 }, { fill: ['input[id$="place-query-input"]', '   '] }, { click: '네이버에서 찾기' }, { wait: 400 },
          { focusedOn: 'input[id$="place-query-input"][aria-invalid="true"]' }],
      },
      /* 고른 뒤 "다시 찾기"는 접어 둔 검색어 칸을 다시 열고 포커스를 둔다. 검색어를 비우면 다시 가게 이름을 따라간다 */
      {
        name: 'place-refind', seed: true, only: 'mobile', expectText: '네이버에서 찾기', fulfill: PLACES_FULFILL,
        actions: [{ click: '가상 국수집' }, { wait: 600 }, { click: '네이버에서 찾기' }, { wait: 500 }, { click: '가상 국수집 본점' }, { wait: 300 },
          { click: '다시 찾기' }, { wait: 300 }, { focusedOn: 'input[id$="place-query-input"]' }],
      },
      {
        name: 'place-query-follow', seed: true, only: 'mobile', expectText: '‘가상 국수집’(으)로 찾은 결과', fulfill: PLACES_FULFILL,
        actions: [{ click: '가상 국수집' }, { wait: 600 }, { fill: ['input[id$="place-query-input"]', '지어낸동 지점'] }, { fill: ['input[id$="place-query-input"]', ''] },
          { valueIs: ['input[id$="place-query-input"]', ''] }, { click: '네이버에서 찾기' }, { wait: 500 }],
      },
      /* 칸을 다 지운 뒤 새로 적으면 가게 이름이 앞에 붙지 않고 새 글자만 검색어가 된다 */
      {
        name: 'place-query-retype', seed: true, only: 'mobile', expectText: '‘지어낸동’(으)로 찾은 결과', noText: ['가상 국수집지어낸동'], fulfill: PLACES_FULFILL,
        actions: [{ click: '가상 국수집' }, { wait: 600 }, { fill: ['input[id$="place-query-input"]', ''] }, { valueIs: ['input[id$="place-query-input"]', ''] },
          { fill: ['input[id$="place-query-input"]', '지어낸동'] }, { click: '네이버에서 찾기' }, { wait: 500 }],
      },
      {
        name: 'place-no-results', seed: true, only: 'mobile', expectText: '찾지 못했어요. 도로명과 번호까지 넣어 다시 찾아 보세요.', noText: ['직접 넣기'],
        fulfill: NO_PLACES_FULFILL,
        actions: [{ click: '가상 국수집' }, { wait: 600 }, { click: '네이버에서 찾기' }, { wait: 500 }, { focusedOn: PLACE_QUERY }],
      },
      /*
       * 같은 칸에서 주소로 찾기(T-140b). 주소처럼 보이면 주소 검색만 부르고, 결과는 도로명·지번·건물 이름이다.
       * 키보드만으로 찾고 고르고, 고른 카드는 가게 이름과 주소로 찾는 지도 링크를 보인다
       */
      {
        name: 'place-address-results', seed: true, expectText: '가상 빌딩 <b>A동</b>', fulfill: PLACES_FULFILL, noRequest: /\/review\/places$/,
        expectRequest: [/\/places\/address\?query=/], actions: [...FIND_IN_STORE('지어낸로 1'), { focusedOn: '.place-result' }],
      },
      {
        name: 'place-address-results-360', seed: true, only: 'mobile', width: 360, expectText: '지번 지어낸시 지어낸동 1-1', fulfill: PLACES_FULFILL, actions: FIND_IN_STORE('지어낸로 1'),
      },
      {
        name: 'place-address-picked', seed: true, expectText: '네이버에서 찾음', noText: ['가상 빌딩', '가게 이름이나 주소'], fulfill: PLACES_FULFILL,
        actions: [...FIND_IN_STORE('지어낸로 1'), { press: 'Enter' }, { wait: 300 }, { css: '.place-card:has-text("가상 국수집")' }, { focus: ADDRESS_MAP_LINK('지어낸시 지어낸구 지어낸로 1') }],
      },
      /* 카드의 "고치기"는 이름만 바꾼다. 주소는 "다시 찾기"로 바꾸고, 사람이 붙인 이름은 남는다(T-40do) */
      {
        name: 'place-rename', seed: true, expectText: '비우면 위의 가게 이름을 써요.', noText: ['다시 찾기'], fulfill: PLACES_FULFILL,
        actions: [...FIND_IN_STORE('지어낸로 1'), { press: 'Enter' }, { wait: 300 }, { click: '고치기' }, { wait: 300 }, { focusedOn: PLACE_NAME }, { valueIs: [PLACE_NAME, '가상 국수집'] }, { fill: [PLACE_NAME, '가상 국수집 별관'] }],
      },
      {
        name: 'place-renamed-refound', seed: true, only: 'mobile', expectText: '네이버에서 찾음', noText: ['직접 넣음', '이 이름으로 넣기'], fulfill: PLACES_FULFILL,
        actions: [...FIND_IN_STORE('지어낸로 1'), { press: 'Enter' }, { wait: 300 }, { click: '고치기' }, { wait: 300 }, { fill: [PLACE_NAME, '가상 국수집 별관'] }, { press: 'Enter' }, { wait: 300 },
          { focusedOn: '.place-actions button:has-text("고치기")' }, { css: '.place-card:has-text("가상 국수집 별관")' }, { focus: ADDRESS_MAP_LINK('지어낸시 지어낸구 지어낸로 1') },
          { click: '다시 찾기' }, { wait: 300 }, { fill: [PLACE_QUERY, '지어낸로 1-2'] }, { press: 'Enter' }, { wait: 500 }, { css: '.place-result >> nth=1' }, { wait: 300 },
          { css: '.place-card:has-text("가상 국수집 별관")' }, { focus: ADDRESS_MAP_LINK('지어낸시 지어낸구 지어낸로 1-2') }],
      },
      /* 가게를 고른 뒤 가게 이름을 비우고 주소를 골랐다가 취소하면 앞의 카드로 돌아가 "다시 찾기"에 포커스가 간다 */
      {
        name: 'place-address-cancel', seed: true, only: 'mobile', expectText: '가상 국수집 본점', noText: ['이 이름으로 넣기'], fulfill: PLACES_FULFILL,
        actions: [{ click: '가상 국수집' }, { wait: 600 }, { click: '네이버에서 찾기' }, { wait: 500 }, { click: '가상 국수집 본점' }, { wait: 300 }, { fill: ['input[required]', ''] },
          { click: '다시 찾기' }, { wait: 300 }, { fill: [PLACE_QUERY, '지어낸로 1'] }, { press: 'Enter' }, { wait: 500 }, { press: 'Enter' }, { wait: 300 }, { focusedOn: PLACE_NAME },
          { css: '.place-card button:has-text("취소")' }, { wait: 300 }, { focusedOn: '.place-actions button:has-text("다시 찾기")' }],
      },
      /* 실제 서비스에 저장하고 다시 열어도 주소로 찾은 장소(좌표가 있다) 그대로다 */
      {
        name: 'place-address-saved', only: 'mobile', expectText: '네이버에서 찾음', noText: ['직접 넣음'], fulfill: PLACES_FULFILL,
        actions: [{ click: '새 리뷰' }, { wait: 400 }, { fill: ['input[required]', '지어낸 주소 국수집'] }, { fill: [MENU_NAME(1), '가상 국수'] }, { fill: ['input[aria-label="포인트 1번째 줄"]', '지어낸 국물이 따뜻했다'] }, { css: '.concept-card' },
          { fill: [PLACE_QUERY, '지어낸로 1'] }, { press: 'Enter' }, { wait: 500 }, { press: 'Enter' }, { wait: 300 }, { click: '저장' }, { wait: 1200 }, { css: '.back-link' }, { wait: 600 }, { css: '.review-link:has-text("지어낸 주소 국수집")' }, { wait: 800 }],
      },
      {
        name: 'place-address-none', seed: true, only: 'mobile', expectText: '찾지 못했어요. 도로명과 번호까지 넣어 다시 찾아 보세요.', noText: ['직접 넣기'], fulfill: NO_PLACES_FULFILL,
        actions: [...FIND_IN_STORE('지어낸로 999'), { focusedOn: PLACE_QUERY }],
      },
      /* 첫 검색이 0개이고 두 번째가 한도(429)에 걸리면 "없음"이 아니라 실패로 알린다 */
      {
        name: 'place-second-limited', seed: true, only: 'mobile', expectText: '짧은 시간에 너무 많이 찾았어요.', noText: ['찾지 못했어요.', '직접 넣'],
        fulfill: [{ match: PLACE_BY_ADDRESS, method: 'GET', data: [] }, { match: PLACE_BY_NAME, method: 'GET', status: 429, problem: { code: 'REVIEW032', detail: '잠시 뒤 다시 찾아 주세요.' } }],
        actions: [...FIND_IN_STORE('지어낸로 999'), { focusedOn: '.place-actions button:has-text("네이버에서 찾기")' }, { css: '.place-picker .inline-warning:has-text("장소 없이도 초안을 만들 수 있어요.")', shown: true }],
      },
      {
        name: 'place-search-failed', seed: true, only: 'mobile', width: 320, expectText: '네이버에 연결하지 못했어요. 잠시 뒤 다시 찾아 주세요. 장소 없이도 초안을 만들 수 있어요.', noText: ['직접 넣'],
        fulfill: [{ match: PLACE_BY_NAME, method: 'GET', status: 502, problem: { code: 'REVIEW031', detail: '지어낸 오류' } }],
        actions: [{ click: '가상 국수집' }, { wait: 600 }, { click: '네이버에서 찾기' }, { wait: 500 }, { focusedOn: '.place-actions button:has-text("네이버에서 찾기")' }],
      },
      /* 주소처럼 보이는 가게 이름은 주소로 안 나오면 이름으로 한 번 더 찾는다 */
      {
        name: 'place-address-is-name', seed: true, only: 'mobile', expectText: '가상 국수집 본점', fulfill: placeSearch(FAKE_PLACES, []),
        expectRequest: [/\/places\/address\?query=/, /\/places\?query=/], actions: FIND_IN_STORE('지어낸로 3길 카페'),
      },
      /* 지도 키만 없으면(503 REVIEW048) 이름으로만, 검색 키만 없으면(503 REVIEW030) 주소로는 찾는다 */
      {
        name: 'place-address-unavailable', seed: true, only: 'mobile', expectText: '찾지 못했어요. 지금은 주소로 찾을 수 없어요.', noText: ['지점명이나 주소로', '가게 이름이나 주소', '직접 넣'],
        fulfill: [{ match: PLACE_BY_NAME, method: 'GET', data: [] }, PLACE_SEARCH_OFF(PLACE_BY_ADDRESS, 'REVIEW048')],
        actions: [...FIND_IN_STORE('지어낸로 1'), { focus: '.place-query label:text-is("가게 이름")' }, { focus: '.place-picker button:has-text("네이버에서 찾기")' }],
      },
      {
        name: 'place-name-unavailable', seed: true, only: 'mobile', expectText: '지번 지어낸시 지어낸동 1-1', noText: ['처음엔 가게 이름이에요.', '가게 이름이나 주소'],
        fulfill: [PLACE_SEARCH_OFF(PLACE_BY_NAME, 'REVIEW030'), { match: PLACE_BY_ADDRESS, method: 'GET', data: FAKE_ADDRESSES }],
        actions: [{ click: '가상 국수집' }, { wait: 600 }, { click: '네이버에서 찾기' }, { wait: 500 }, { focus: '.place-notice:has-text("지금은 가게 이름으로 찾을 수 없어요.")' }, { focus: '.place-query label:text-is("주소")' }, { fill: [PLACE_QUERY, '지어낸로 1'] }, { press: 'Enter' }, { wait: 500 }],
      },
      /* 아래 고정 바와 위 머리가 키보드 포커스를 가리지 않는다. 안내 글이 떠 바가 높아진 뒤에도. 초안 고치기 화면에는 바가 없어 머리만 본다 */
      {
        name: 'review-tab-clear', seed: true, only: 'mobile', expectText: '바뀐 것이 없어요.',
        actions: [{ click: '가상 국수집' }, { wait: 600 }, { tabClear: '.action-bar' }, { click: '저장' }, { wait: 600 }, { tabClear: '.action-bar' }],
      },
      { name: 'draft-tab-clear', seed: true, only: 'mobile', fulfill: draftFulfill(FAKE_DRAFT_COPY), actions: [...OPEN_DRAFT_1, { click: '고치기' }, { wait: 300 }, { tabClear: '.app-header' }] },
      /* 리뷰 메뉴(T-40dr). 넓은 화면(폭 1280)은 왼쪽에 붙고, 초안과 입력 칸을 옮겨 다녀도 남는다. 뒤로 가기도 그 칸으로 온다 */
      {
        name: 'nav-wide-moves', seed: true, only: 'mobile', width: 1280, expectText: '시킨 메뉴 (필수)', fulfill: NAV_FULFILL(7),
        actions: [...OPEN_NAV, { css: '.review-nav button:text-is("이전 초안 2개 더 보기")' }, { css: NAV_LINK('1번째 초안') }, { wait: 800 },
          { focusedOn: DRAFT_TITLE(1) }, NAV_HERE('1번째 초안'), { css: NAV_LINK('시킨 메뉴') }, { wait: 1000 }, { focusedOn: MENUS_TITLE }, NAV_HERE('시킨 메뉴'),
          { back: true }, { wait: 800 }, { css: DRAFT_TITLE(1), shown: true }, { css: NAV_LINK('추가 요청') }, { wait: 1000 }, { css: NAV_LINK('시킨 메뉴') }, { css: NAV_LINK('포인트') }, { back: true }, { focusedOn: MENUS_TITLE }],
      },
      { name: 'nav-width-900', seed: true, only: 'mobile', width: 900, fulfill: NAV_FULFILL(1, { last: { status: 'CONFIRMED' }, review: { status: 'CONFIRMED' } }), actions: [...OPEN_NAV, { css: '.review-nav .nav-state:text-is("확정")', shown: true }, { fitsWidth: true }] },
      /* 휴대폰과 좁은 화면은 제목 아래에 붙는 한 줄. "초안 n개"를 눌러 고른다 */
      {
        name: 'nav-strip-drafts', seed: true, only: 'mobile', fulfill: NAV_FULFILL(7),
        actions: [...OPEN_NAV, { css: '.strip-drafts' }, { css: '.strip-panel a:has-text("7번째 초안")', shown: true }, { press: 'Escape' }, { focusedOn: '.strip-drafts' }, { css: '.review-strip:not(:has(.strip-panel))', shown: true },
          { press: 'Enter' }, { wait: 200 }, { fitsWidth: true }, { lastClear: ['.strip-panel', '.action-bar'] }],
      },
      /* 낮은 화면에서도 펼친 목록의 마지막 줄까지 고정 바 위에 보이고 눌린다 */
      ...[[390, 664], [320, 568], [844, 390]].map(([width, height]) => ({
        name: `nav-strip-drafts-${width}x${height}`, seed: true, only: 'mobile', width, height, fulfill: NAV_FULFILL(7),
        actions: [...OPEN_NAV, { css: '.strip-drafts' }, { lastClear: ['.strip-panel', '.action-bar'] }, { css: '.strip-panel .nav-more' }, { lastClear: ['.strip-panel', '.action-bar'] },
          { css: '.strip-panel a:has-text("1번째 초안")' }, { wait: 800 }, { focusedOn: DRAFT_TITLE(1) }, { back: true }, { wait: 800 }, { css: '.strip-drafts' }],
      })),
      /* 펼친 목록의 끝은 반쯤 걸치고(글자 200%도), 펼친 채 다른 칸을 누르면 목록을 닫고 그 칸으로 간다(T-40dz) */
      ...[[844, 390, []], [390, 844, []], [844, 390, [YUUNNMY_BIG_TEXT]], [390, 844, [YUUNNMY_BIG_TEXT]]].map(([width, height, big]) => ({
        name: `nav-strip-peek-${width}x${height}${big.length ? '-large-text' : ''}`, seed: true, only: 'mobile', width, height, fulfill: [...NAV_FULFILL(7), ...big],
        actions: [...OPEN_NAV, { css: '.strip-drafts' }, { wait: 300 }, { peek: '.strip-panel' }, { css: '.strip-link:has-text("컨셉")' }, { wait: 1000 },
          { focusedOn: '[id$="conceptId-label"]' }, { css: '.review-strip:not(:has(.strip-panel))', shown: true }],
      })),
      /* # 주소로 바로 열어도 붙은 메뉴 줄이 칸 제목을 가리지 않는다 */
      {
        name: 'nav-strip-hash', path: `/reviews/${NAV_REVIEW.reviewId}`, hash: '#concept', only: 'mobile', fulfill: [...NAV_FULFILL(7), { match: /\/api\/v1\/yuunnmy\/review\/reviews\/01JFAKENAVREVIEW0000000001$/, method: 'GET', data: NAV_REVIEW }],
        actions: [{ focusedOn: '[id$="conceptId-label"]' }, { below: ['[id$="conceptId-label"]', '.review-strip'] }],
      },
      {
        name: 'nav-strip-moves', seed: true, only: 'mobile', expectText: '포스팅 컨셉', fulfill: NAV_FULFILL(7),
        actions: [...OPEN_NAV, { css: '.strip-drafts' }, { css: '.strip-panel a:has-text("5번째 초안")' }, { wait: 800 }, { focusedOn: DRAFT_TITLE(5) },
          { css: '.strip-link:has-text("컨셉")' }, { wait: 1000 }, { focusedOn: '[id$="conceptId-label"]' }, { css: '.strip-link[aria-current]:has-text("컨셉")', shown: true }],
      },
      { name: 'nav-strip-320-large-text', seed: true, only: 'mobile', width: 320, fulfill: [...NAV_FULFILL(3), YUUNNMY_BIG_TEXT], actions: [...OPEN_NAV, { fitsWidth: true }, { css: '.strip-drafts' }, { fitsWidth: true }, { lastClear: ['.strip-panel', '.action-bar'] }] },
      /* 만드는 중과 실패는 메뉴와 맨 위의 초안 칸에 글로 */
      { name: 'nav-drafting', seed: true, only: 'mobile', width: 1280, fulfill: NAV_FULFILL(1, { review: { draftingYn: 'Y' } }), actions: [...OPEN_NAV, { css: '.review-nav .nav-state:text-is("만드는 중")', shown: true }] },
      { name: 'nav-failed', seed: true, only: 'mobile', fulfill: NAV_FULFILL(0, { review: { draftError: '지어낸 실패 까닭' } }), actions: [...OPEN_NAV, { css: '.review-strip .nav-state:text-is("실패")', shown: true }] },
      /* 저장하지 않은 내용: 칸을 옮길 때는 묻지 않고, 초안이나 목록으로 갈 때 묻는다(장면은 확인 창을 "취소"로 닫는다) */
      {
        name: 'nav-unsaved', seed: true, only: 'mobile', width: 1280, fulfill: NAV_FULFILL(2),
        actions: [...OPEN_NAV, { fill: [POINT_1, '지어낸 고친 포인트'] }, { css: NAV_LINK('추가 요청') }, { wait: 300 }, NAV_HERE('추가 요청'), { css: NAV_LINK('2번째 초안') }, { wait: 500 }, { valueIs: [POINT_1, '지어낸 고친 포인트'] },
          { css: '.back-link' }, { wait: 500 }, { valueIs: [POINT_1, '지어낸 고친 포인트'] }],
      },
      /* 올리는 중에 초안으로 옮겨도 남은 사진까지 끝까지 올라간다 */
      {
        name: 'nav-uploading', seed: true, only: 'mobile', width: 1280, fulfill: NAV_UPLOADS(2),
        actions: [...OPEN_NAV, NAV_PHOTOS(3), { css: NAV_LINK('2번째 초안') }, { wait: 300 },
          { css: DRAFT_TITLE(2), shown: true }, { css: '.review-nav .nav-state:text-is("올리는 중")', shown: true }, { css: NAV_LINK('사진 1장'), shown: true }, { css: NAV_LINK('사진 2장'), shown: true }, { css: NAV_LINK('사진 3장'), shown: true }],
      },
      /* 마지막 사진이 올라가는 중에 초안에서 돌아와도, 새로 고치지 않고 그 사진이 목록에 나온다 */
      {
        name: 'nav-uploading-back', seed: true, only: 'mobile', fulfill: NAV_UPLOADS(1),
        actions: [...OPEN_NAV, NAV_PHOTOS(1), { css: '.strip-link:has-text("초안")' }, { css: DRAFT_TITLE(1), shown: true }, { css: '.strip-link:has-text("사진")' },
          { css: '.strip-link:has-text("사진 1장")', shown: true }, { css: '.photo-grid img', shown: true }],
      },
      { name: 'nav-vlog', seed: 'yuunnmy-vlog', only: 'mobile', width: 1280, expectText: '협찬 코드 (선택)', actions: [{ css: OPEN_VLOG }, { wait: 800 }, { css: NAV_LINK('협찬 코드') }, { wait: 500 }, { focusedOn: '[id$="sponsor-label"]' }, NAV_HERE('협찬 코드')] },
      { name: 'nav-new-review', only: 'mobile', width: 1280, noText: ['아직 없어요'], actions: [{ click: '새 리뷰' }, { wait: 500 }, { css: NAV_LINK('시킨 메뉴') }, { wait: 500 }, { focusedOn: MENUS_TITLE }] },
      /* 고른 장소를 지우고 저장하면 보낼 것이 없다 */
      {
        name: 'place-cleared-save', seed: true, only: 'mobile', expectText: '바뀐 것이 없어요.', noText: ['네이버 지도에서 보기'], fulfill: PLACES_FULFILL,
        actions: [{ click: '가상 국수집' }, { wait: 600 }, ...PICK_FIRST_PLACE, { css: '.place-picker .place-actions button:has-text("지우기")' }, { wait: 300 }, { focusedOn: PLACE_QUERY }, { click: '저장' }, { wait: 500 }],
      },
      /*
       * 예전에 직접 넣은 장소(T-40do): 그대로 보이고, 다른 칸만 고쳐 저장해도 남는다. 다시 찾아 바꾸거나 지울 수 있다.
       * 시드 글은 다른 장면도 쓰니 저장은 지어내 답한다
       */
      { name: 'place-old', seed: true, expectText: '직접 넣음', noText: ['가게 이름이나 주소'], fulfill: vlogChangedElsewhere({ before: withOldPlace, after: withOldPlace }), actions: [{ click: '가상 국수집' }, { wait: 800 }, OLD_PLACE_CARD, { focus: ADDRESS_MAP_LINK(OLD_PLACE.roadAddress) }] },
      {
        name: 'place-old-saved', seed: true, only: 'mobile', expectText: '저장했어요.', fulfill: vlogChangedElsewhere({ before: withOldPlace, after: withOldPlace, savePatch: true }),
        actions: [{ click: '가상 국수집' }, { wait: 800 }, { fill: ['input[aria-label="포인트 1번째 줄"]', '지어낸 고친 포인트'] }, { click: '저장' }, { wait: 800 }, OLD_PLACE_CARD, { css: '.back-link' }, { wait: 600 }, { click: '가상 국수집' }, { wait: 800 },
          OLD_PLACE_CARD, { valueIs: ['input[aria-label="포인트 1번째 줄"]', '지어낸 고친 포인트'] }, { fill: ['input[aria-label="포인트 1번째 줄"]', '지어낸 또 고친 포인트'] }, { click: '저장' }, { wait: 800 }],
      },
      {
        name: 'place-old-refound', seed: true, only: 'mobile', expectText: '저장했어요.', noText: ['직접 넣음'], fulfill: [...vlogChangedElsewhere({ before: withOldPlace, after: withOldPlace, savePatch: true }), ...PLACES_FULFILL],
        actions: [{ click: '가상 국수집' }, { wait: 800 }, { click: '다시 찾기' }, { wait: 300 }, ...STORE_PLACE, { css: `.place-card:has-text("${OLD_PLACE.name}"):has-text("네이버에서 찾음")` }, { click: '저장' }, { wait: 800 }],
      },
      {
        name: 'place-old-cleared', seed: true, only: 'mobile', expectText: '저장했어요.', noText: ['직접 넣음'], fulfill: vlogChangedElsewhere({ before: withOldPlace, after: withOldPlace, savePatch: true }),
        actions: [{ click: '가상 국수집' }, { wait: 800 }, ...REMOVE_HEAD, { click: '저장' }, { wait: 800 }],
      },
      {
        name: 'place-old-locked', seed: true, only: 'mobile', expectText: '직접 넣음', noText: ['네이버에서 찾기', '다시 찾기', '고치기'],
        fulfill: OLD_PLACE_LOCKED_FULFILL, actions: [{ click: '가상 국수집' }, { wait: 800 }],
      },
      /* 서버에 두 검색 키가 모두 없으면(503 REVIEW030, REVIEW048) 검색 칸을 숨기고 까닭과 장소 없이도 된다는 것을 안내한다 */
      {
        name: 'place-search-unavailable', seed: true, only: 'mobile', expectText: '검색 설정이 없어 지금은 장소를 찾을 수 없어요. 장소 없이도 초안을 만들 수 있어요.', noText: ['네이버에서 찾기', '직접'],
        fulfill: [PLACE_SEARCH_OFF(PLACE_BY_NAME, 'REVIEW030'), PLACE_SEARCH_OFF(PLACE_BY_ADDRESS, 'REVIEW048')],
        actions: [{ click: '가상 국수집' }, { wait: 600 }, { click: '네이버에서 찾기' }, { wait: 500 }, { focusedOn: '.place-picker .place-notice' }],
      },
      /*
       * 협찬 코드(T-40bo): 협찬 스위치·협찬처·협찬 문구 없이 "협찬 코드(있으면 붙여 넣기)" 칸 하나가 늘 보이고 저장된 코드 요약이 붙는다.
       * 코드 속 링크·이미지와 협찬처 API 요청은 0건이어야 한다
       */
      {
        name: 'review-sponsor-code', seed: true, expectText: '코드 있음(링크 sponsor.example.test, 이미지 1개)',
        noText: ['협찬 받은 리뷰', '협찬 아님', '선택 안 함', '협찬 문구'],
        fulfill: SPONSOR_CODE_REVIEW_FULFILL, noRequest: SPONSOR_CODE_REQUEST,
        actions: [{ click: '가상 국수집' }, { wait: 800 }],
      },
      /*
       * 사진마다 메뉴 고르기(T-40be): 시드가 1번째 사진을 지어낸 해물짬뽕탕으로 지정해 두고, 화면에서 2번째 사진을 "메뉴 아님"으로 고른다(실제 PATCH).
       * 안내 한 줄과 select 가 보이고, 고른 뒤 PATCH 응답으로 값이 남는다. 저장하는 동안 select 가 꺼지지 않아 포커스가 그 select 에 남는다(WCAG 2.4.3)
       */
      {
        name: 'review-photo-menu', seed: 'yuunnmy-photo-menu', expectText: '사진마다 메뉴를 골라 두면 초안이 그 이름 그대로 써요',
        actions: [{ click: '가상 짬뽕집' }, { wait: 800 }, { focus: 'select[aria-label="2번째 사진 메뉴"]' }, { select: ['select[aria-label="2번째 사진 메뉴"]', '메뉴 아님(가게·분위기)'] },
          { focusedOn: 'select[aria-label="2번째 사진 메뉴"]' }, { selected: ['select[aria-label="2번째 사진 메뉴"]', '메뉴 아님(가게·분위기)'] },
          { selected: ['select[aria-label="1번째 사진 메뉴"]', '지어낸 해물짬뽕탕'] }],
      },
      /*
       * 사진 분석 결과를 종류별로 묶어 보기(T-40bm): 지어낸 분석(원격 요청·분석 요청 0건). 사람이 지정한 메뉴가 분석보다 먼저라
       * 1번째 사진은 "음식 · 지어낸 해물짬뽕탕"에 "직접 고침". 2번째 사진 종류를 외관으로 고치면 실제 PATCH 뒤 외관 묶음으로 옮겨 가고 포커스는 그 select에 남는다
       */
      {
        name: 'review-photo-groups', seed: 'yuunnmy-photo-menu', expectText: '음식 · 지어낸 해물짬뽕탕', fulfill: PHOTO_GROUPS_FULFILL, noRequest: /\/photos\/analyze/,
        actions: [{ click: '가상 짬뽕집' }, { wait: 800 }, { focus: 'select[aria-label="2번째 사진 종류"]' }, { select: ['select[aria-label="2번째 사진 종류"]', '외관'] },
          { selected: ['select[aria-label="2번째 사진 종류"]', '외관'] }, { focusedOn: 'select[aria-label="2번째 사진 종류"]' }],
      },
      /*
       * 밑반찬(T-40dq): 메뉴 모름 음식으로 읽힌 2번째 사진의 종류를 밑반찬으로 바꾸면 실제 PATCH 뒤 "밑반찬" 묶음이
       * 시킨 메뉴 묶음 앞에 생기고 포커스는 그 select에 남는다. 저장이 남으므로 시드를 따로 쓴다
       */
      {
        name: 'review-photo-side', seed: 'yuunnmy-photo-side', expectText: '밑반찬', fulfill: PHOTO_SIDE_FULFILL, noRequest: /\/photos\/analyze/,
        actions: [{ click: '가상 짬뽕집' }, { wait: 800 }, { focus: 'select[aria-label="2번째 사진 종류"]' }, { select: ['select[aria-label="2번째 사진 종류"]', '밑반찬'] },
          { css: '.photo-group:has(ul[aria-label="밑반찬 사진"]) + .photo-group ul[aria-label="음식 · 지어낸 해물짬뽕탕 사진"]', shown: true },
          { selected: ['select[aria-label="2번째 사진 종류"]', '밑반찬'] }, { focusedOn: 'select[aria-label="2번째 사진 종류"]' }],
      },
      /* "사진 분석"을 누르면 분석 중을 보이다가 끝나면 "사진 분석 완료"와 종류별 묶음(분석은 지어낸 응답) */
      {
        name: 'review-photo-analyze', seed: 'yuunnmy-photo-menu', only: 'mobile', expectText: '사진 분석 완료 2장', fulfill: PHOTO_ANALYZE_FULFILL,
        actions: [{ click: '가상 짬뽕집' }, { wait: 800 }, { css: 'button[aria-describedby="analyze-status"]' }, { wait: 4500 }],
      },
      /* 임시저장·발행된 리뷰도 확정처럼 읽기 전용: 입력·사진·저장·초안 만들기가 막히고 안내가 보인다(T-40bt) */
      ...['SAVED', 'PUBLISHED'].map((status) => ({
        name: `review-locked-${status.toLowerCase()}`, seed: true, expectText: LOCKED_NOTICE,
        noText: ['사진 추가', '초안 만들기'], fulfill: statusFulfill(status),
        actions: [{ click: '가상 국수집' }, { wait: 800 }, { allDisabled: 'form[aria-label="리뷰 입력"]' }],
      })),
      /* 사진 PATCH: 늦게 온 캡션 응답이 그 사이 바꾼 메뉴를 옛 값으로 되돌리지 않고, 같은 칸 PATCH는 차례로 가 마지막 값이 남는다(T-40bt) */
      {
        name: 'review-photo-late-caption', seed: 'yuunnmy-photo-menu', only: 'mobile', expectText: '사진마다 메뉴를 골라 두면 초안이 그 이름 그대로 써요', fulfill: LATE_CAPTION_FULFILL,
        actions: [{ click: '가상 짬뽕집' }, { wait: 800 }, { fill: ['input[aria-label="2번째 사진 캡션"]', '지어낸 늦은 캡션'] },
          { focus: 'select[aria-label="2번째 사진 메뉴"]' }, { select: ['select[aria-label="2번째 사진 메뉴"]', '메뉴 아님(가게·분위기)'] },
          { wait: 2200 }, { selected: ['select[aria-label="2번째 사진 메뉴"]', '메뉴 아님(가게·분위기)'] }],
      },
      {
        name: 'review-photo-caption-order', seed: 'yuunnmy-photo-menu', only: 'mobile', fulfill: SLOW_FIRST_CAPTION_FULFILL,
        actions: [{ click: '가상 짬뽕집' }, { wait: 800 },
          { fill: ['input[aria-label="1번째 사진 캡션"]', '지어낸 초기 캡션'] }, { focus: 'input[aria-label="2번째 사진 캡션"]' }, { wait: 700 },
          { fill: ['input[aria-label="1번째 사진 캡션"]', '지어낸 첫째 캡션'] }, { focus: 'input[aria-label="2번째 사진 캡션"]' },
          { fill: ['input[aria-label="1번째 사진 캡션"]', '지어낸 둘째 캡션'] }, { focus: 'input[aria-label="2번째 사진 캡션"]' },
          { wait: 3500 }, { click: '← 내 리뷰' }, { click: '가상 짬뽕집' }, { wait: 800 }, { valueIs: ['input[aria-label="1번째 사진 캡션"]', '지어낸 둘째 캡션'] }],
      },
      /* 코드가 없는 리뷰에도 칸이 보이고, 서버 400(errors.sponsorCode)은 칸 아래 안내로 보인다 */
      {
        name: 'review-sponsor-code-error', seed: true, only: 'mobile', expectText: '협찬 코드에 링크나 이미지가 없습니다.',
        fulfill: SPONSOR_CODE_400_FULFILL, noRequest: SPONSOR_API,
        actions: [{ click: '가상 국수집' }, { wait: 800 }, { fill: ['textarea.sponsor-code-input', '<p>지어낸 글만 있는 코드</p>'] }, { click: '저장' }, { wait: 500 }],
      },
      /*
       * 작가에게 추가 요청(T-40bi·T-40bh): 컨셉 아래 여러 줄 칸과 안내, 적고 저장하면 실제 PATCH로 남는다
       */
      {
        name: 'review-extra-request', seed: true, expectText: '컨셉 말고 더 부탁할 것. 주차·웨이팅처럼 찾아봐야 하는 건 웹에서 찾아 넣어요.',
        actions: [{ click: '가상 국수집' }, { wait: 800 }, { fill: ['textarea[id$="-extraRequest"]', '지어낸 요청: 주차 되는지 찾아서 한 줄 넣어 줘'] }, { click: '저장' }, { wait: 600 }, { focus: 'textarea[id$="-extraRequest"]' }],
      },
      /*
       * 리뷰 목록 초안 상태(T-40bh): 만드는 중 / 초안 완료 · 시각 / 실패 배지, 처음 본 뒤 끝난 초안의 "새" 표시, 만드는 중일 때 새로 고침 안내
       */
      {
        name: 'review-list-status', expectText: '초안 완료 · 12월 21일 14:05', fulfill: REVIEW_LIST_STATUS_FULFILL,
        actions: [{ click: '새 리뷰' }, { wait: 400 }, { click: '← 내 리뷰' }, { wait: 600 }, { focus: '.chip-new' }],
      },
      /* 사진 관리 목록은 썸네일(긴 변 640px) */
      { name: 'review-with-photos', seed: true, expectRequest: [/\/photos\/[^/?]+\?size=thumb$/], actions: [{ click: '가상 국수집' }, { wait: 800 }] },
      /* 로컬 스택의 Claude 설정(가짜 서버 여부)과 상관없이 같은 거절 화면이 나오게 초안 요청만 LLM002로 바꾼다 */
      {
        name: 'draft-refused', seed: true,
        fulfill: [{ match: /\/reviews\/[^/]+\/drafts$/, method: 'POST', status: 503, problem: { code: 'LLM002', detail: 'Claude를 부를 수 없습니다.' } }],
        actions: [{ click: '가상 국수집' }, { click: '초안 만들기' }, { wait: 600 }],
      },
      /* 로컬 스택은 실제 초안을 만들 수 없어 지어낸 초안을 보인다. script·onclick이 든 html이 화면에서 걸러지는지도 본다 */
      /* 편집장 보고서의 쓴 컨셉과 "웹에서 찾은 정보"(출처 링크는 새 탭, javascript: 주소는 링크가 아니다) */
      {
        name: 'draft-with-web-sources', seed: true, expectText: '웹에서 찾은 정보', fulfill: draftFulfill(FAKE_DRAFT_WEB),
        actions: [{ click: '가상 국수집' }, { click: '1번째 초안' }, { wait: 800 }],
      },
      /*
       * 초안 비용(T-40bh): 초안 목록 줄의 합계, 맨 위 "이 초안 비용"을 펼친 단계별 표(작가·편집장·고치기·사진 분석),
       * CLI 안내 한 줄, 가격 모름, $0(금액 단위는 USD 하나, #254 리뷰). 편집장 보고서의 추가 요청 판단 한 줄(T-40bi)
       */
      {
        name: 'draft-usage', seed: true, expectText: 'CLI는 구독으로 돌아 실제 청구 없음, API였다면 $0.0322', fulfill: DRAFT_USAGE_FULFILL,
        noText: ['review.draft.write'],
        actions: [{ click: '가상 국수집' }, { wait: 600 }, { click: '1번째 초안' }, { wait: 800 }, { css: '.usage-box > summary' }, { wait: 300 }],
      },
      /* 출처를 확인하지 못한 웹 사실: 미리보기 위 앰버 경고와 확정 확인 창의 경고 한 줄 */
      {
        name: 'draft-web-dropped', seed: true, expectText: '출처를 확인하지 못한 내용이 초안에 남아 있을 수 있어요', fulfill: draftFulfill(FAKE_DRAFT_DROPPED),
        actions: [{ click: '가상 국수집' }, { click: '1번째 초안' }, { wait: 800 }],
      },
      {
        name: 'draft-web-dropped-confirm', seed: true, only: 'mobile', fulfill: draftFulfill(FAKE_DRAFT_DROPPED),
        actions: [{ click: '가상 국수집' }, { click: '1번째 초안' }, { wait: 600 }, { click: '이 초안으로 확정' }, { wait: 300 }],
      },
      /* 의견대로 다시 쓰기(T-40br): 보낸 직후 생성 중(칸·버튼 막힘), 끝나면 2번째 초안이 열리고 버전 고르기에 의견 한 줄 */
      {
        name: 'draft-feedback-drafting', seed: true, expectText: '초안 만드는 중이에요. 몇 분 걸릴 수 있어요. 끝나면 새 버전을 열어요.', fulfill: FEEDBACK_FULFILL,
        actions: [...OPEN_DRAFT_1, { fill: [FEEDBACK_INPUT, `  ${FEEDBACK_TEXT}  `] }, { click: '의견대로 다시 쓰기' }, { wait: 500 }, { focusedOn: 'button[type="submit"][aria-disabled="true"]' }],
      },
      {
        name: 'draft-feedback-done', seed: true, expectText: '의견대로 고친 2번째 초안이에요. 앞 버전은 그대로 남아 있어요.', fulfill: FEEDBACK_FULFILL,
        actions: [...OPEN_DRAFT_1, { fill: [FEEDBACK_INPUT, FEEDBACK_TEXT] }, { click: '의견대로 다시 쓰기' }, { wait: 7500 },
          { selected: ['.draft-toolbar select', '2번째 · 1번째에 준 의견 "지어낸 의견: 둘째 문단을 줄이고 국물 이야기를 더 해…"'] },
          { focusedOn: 'h1.page-title' }],
      },
      /* 다른 곳에서 시작한 생성: 안내를 보이고 칸은 막힌다. 다른 탭이 먼저 보내 409 REVIEW017을 받아도 끝나면 새 버전을 따라간다 */
      {
        name: 'draft-drafting-elsewhere', seed: true, only: 'mobile', expectText: '다른 곳에서 초안을 만들고 있어요', noText: ['의견대로 고친 2번째 초안이에요'], fulfill: DRAFTING_ELSEWHERE_FULFILL,
        actions: OPEN_DRAFT_1,
      },
      {
        name: 'draft-feedback-409-follow', seed: true, only: 'mobile', expectText: '2번째 초안', noText: ['의견대로 고친 2번째 초안이에요'], fulfill: FEEDBACK_409_FULFILL,
        actions: [...OPEN_DRAFT_1, { fill: [FEEDBACK_INPUT, FEEDBACK_TEXT] }, { click: '의견대로 다시 쓰기' }, { wait: 7500 }, { selected: ['.draft-toolbar select', '2번째 · 1번째에 준 의견 "지어낸 의견: 둘째 문단을 줄이고 국물 이야기를 더 해…"'] }],
      },
      /* 막힌 조건이어도 의견 카드는 접힌 안내 한 줄로 남는다(칸·버튼은 접힌다) */
      {
        name: 'draft-feedback-collapsed', seed: true, only: 'mobile', expectText: '작가에게 의견', noText: ['이 초안을 읽고 고칠 점을 적으면'], fulfill: draftFulfill({ ...FAKE_DRAFT, status: 'CONFIRMED' }),
        actions: OPEN_DRAFT_1,
      },
      /* 임시저장·발행된 리뷰의 초안: 안내가 보이고 고치기·확정·의견은 없다 */
      ...['SAVED', 'PUBLISHED'].map((status) => ({
        name: `draft-locked-${status.toLowerCase()}`, seed: true, only: 'mobile', expectText: LOCKED_NOTICE, noText: ['이 초안으로 확정'],
        fulfill: [...statusFulfill(status), ...draftFulfill(FAKE_DRAFT)], actions: OPEN_DRAFT_1,
      })),
      /* 확정 창: 남은 지적·실패한 검사·잘림·고치기 전 지적이 있으면 개수와 줄을 앰버로 보이고 "그래도 확정". 없으면 지금 그대로 */
      {
        name: 'draft-confirm-remaining', seed: true, only: 'mobile', expectText: '남은 문제 4건이 있어요',
        fulfill: draftFulfill(FAKE_DRAFT_REMAINING),
        actions: [...OPEN_DRAFT_1, { click: '이 초안으로 확정' }, { wait: 300 }],
      },
      {
        name: 'draft-confirm-warning-shown', seed: true, only: 'mobile', expectText: '그래도 확정',
        fulfill: draftFulfill(FAKE_DRAFT_REMAINING),
        actions: [...OPEN_DRAFT_1, { click: '이 초안으로 확정' }, { wait: 300 }],
      },
      {
        name: 'draft-confirm-clean', seed: true, only: 'mobile', expectText: '이 초안으로 확정할까요?', noText: ['그래도 확정', '남은 문제'],
        fulfill: draftFulfill(FAKE_DRAFT_CLEAN),
        actions: [...OPEN_DRAFT_1, { click: '이 초안으로 확정' }, { wait: 300 }],
      },
      /* 막힘: 고치기에 저장하지 않은 고침, 확정한 초안, 빈 의견 */
      {
        name: 'draft-feedback-unsaved', seed: true, only: 'mobile', expectText: '고친 내용을 먼저 저장해 주세요.', fulfill: draftFulfill(FAKE_DRAFT),
        actions: [...OPEN_DRAFT_1, { click: '고치기' }, { fill: ['form.editor input.input', '지어낸 새 제목'] }, { wait: 200 }],
      },
      {
        name: 'draft-feedback-confirmed', seed: true, only: 'mobile', expectText: '확정한 초안이라 의견대로 다시 쓸 수 없어요.', fulfill: draftFulfill({ ...FAKE_DRAFT, status: 'CONFIRMED' }),
        actions: OPEN_DRAFT_1,
      },
      {
        name: 'draft-feedback-empty', seed: true, only: 'mobile', expectText: '작가에게 줄 의견을 적어 주세요.', fulfill: draftFulfill(FAKE_DRAFT),
        actions: [...OPEN_DRAFT_1, { fill: [FEEDBACK_INPUT, '   '] }, { click: '의견대로 다시 쓰기' }, { focusedOn: FEEDBACK_INPUT }],
      },
      /* 메뉴가 빠진 채 저장된 초안: 화면 맨 위 "빠진 메뉴: …" 경고와 확정 창에서 한 번 더 묻는 줄(T-40aj) */
      {
        name: 'draft-missing-menus', seed: true, expectText: '빠진 메뉴: 지어낸 해물짬뽕, 지어낸 찹쌀탕수육', fulfill: draftFulfill(FAKE_DRAFT_MISSING_MENUS),
        actions: [{ click: '가상 국수집' }, { click: '1번째 초안' }, { wait: 800 }],
      },
      {
        name: 'draft-missing-menus-confirm', seed: true, only: 'mobile', expectText: '본문에 빠진 메뉴가 있어요', fulfill: draftFulfill(FAKE_DRAFT_MISSING_MENUS),
        actions: [{ click: '가상 국수집' }, { click: '1번째 초안' }, { wait: 600 }, { click: '이 초안으로 확정' }, { wait: 300 }],
      },
      /* 새 서버 검사 NO_ADDRESS·PHOTO_TAIL은 보고서에 한글 이름으로, 빠진 메뉴가 없으면 맨 위 경고도 없다 */
      {
        name: 'draft-report-new-checks', seed: true, expectText: '본문에 상세 주소', noText: ['NO_ADDRESS', 'PHOTO_TAIL', '빠진 메뉴:'], fulfill: draftFulfill(FAKE_DRAFT_NEW_CHECKS),
        actions: [{ click: '가상 국수집' }, { click: '1번째 초안' }, { wait: 800 }],
      },
      /* 네이버 블로그로 옮기기(T-40an): "글 복사" 뒤 안내, 메뉴 채우기 결과 한 줄. 실제 네이버에는 붙이지 않는다 */
      {
        name: 'draft-copy', seed: true, expectText: '복사했어요. 네이버 글쓰기에 붙여 넣고', fulfill: draftFulfill(FAKE_DRAFT_COPY),
        actions: [{ click: '가상 국수집' }, { click: '1번째 초안' }, { wait: 800 }, { click: '글 복사' }, { wait: 300 }],
      },
      /*
       * 예전 초안의 협찬처 배너(T-40bo): 코드 없는 sponsorBanner 블록은 그리지 않고 배너 요청도 없다.
       * "글 복사"·"사진 모두 받기" 뒤 안내에도 협찬 배너 줄이 없다. zip은 지어낸 빈 zip
       */
      {
        name: 'draft-legacy-banner', seed: true, only: 'mobile', expectText: '01번부터 글의 [사진 n] 순서예요', noText: ['00_협찬배너', '협찬 배너'], noRequest: SPONSOR_API,
        fulfill: [
          ...draftFulfill(FAKE_DRAFT_LEGACY_BANNER),
          { match: /\/photos\.zip(\?|$)/, method: 'GET', respond: (route) => route.fulfill({ status: 200, contentType: 'application/zip', body: FAKE_ZIP }) },
        ],
        actions: [{ click: '가상 국수집' }, { click: '1번째 초안' }, { wait: 800 }, { click: '글 복사' }, { wait: 300 }, { click: '사진 모두 받기' }, { wait: 500 }],
      },
      /*
       * 협찬 코드(T-40bb): 맨 위는 코드를 그리지 않은 자리 표시 상자, "글 복사" 뒤 코드 안내, "사진 모두 받기" 뒤 00_협찬코드.html 한 줄.
       * 코드 속 링크·이미지와 배너 요청은 0건이어야 한다
       */
      {
        name: 'draft-sponsor-code', seed: true, expectText: '맨 앞 00_협찬코드.html 파일은 협찬 코드예요', noText: ['00_협찬배너'], noRequest: SPONSOR_CODE_REQUEST,
        fulfill: [
          ...draftFulfill(FAKE_DRAFT_SPONSOR_CODE), ...SPONSOR_CODE_REVIEW_FULFILL,
          { match: /\/photos\.zip(\?|$)/, method: 'GET', respond: (route) => route.fulfill({ status: 200, contentType: 'application/zip', body: FAKE_ZIP }) },
        ],
        actions: [{ click: '가상 국수집' }, { click: '1번째 초안' }, { wait: 800 }, { click: '글 복사' }, { wait: 300 }, { click: '사진 모두 받기' }, { wait: 500 }],
      },
      /* 초안 보기의 사진 아래 "메뉴: 이름(지정)"(T-40be). 지정 없는 사진은 표시가 없고, PHOTO_MENU_TAG 는 한글 이름으로 */
      {
        name: 'draft-photo-menu', seed: 'yuunnmy-photo-menu', expectText: '메뉴: 지어낸 해물짬뽕탕(지정)', noText: ['PHOTO_MENU_TAG'],
        fulfill: draftFulfill(FAKE_DRAFT_PHOTO_MENU),
        actions: [{ click: '가상 짬뽕집' }, { click: '1번째 초안' }, { wait: 800 }],
      },
      /*
       * 사진 배치(T-40bm): 접힌 칸을 펴면 메뉴판 칸의 목록과 "못 읽은 메뉴 2개", 안 넣은 사진(점수·이유)과 넣기/빼기.
       * 넣기로 바꾸면 실제 PATCH use 뒤 "초안을 다시 만들면 반영돼요". MENUBOARD_TEXT 는 한글 이름으로
       */
      {
        name: 'draft-photo-plan', seed: 'yuunnmy-photo-menu', expectText: '초안을 다시 만들면 반영돼요', noText: ['MENUBOARD_TEXT'],
        fulfill: [...draftFulfill(FAKE_DRAFT_PHOTO_PLAN), ...PHOTO_GROUPS_FULFILL],
        actions: [{ click: '가상 짬뽕집' }, { click: '1번째 초안' }, { wait: 800 }, { css: '.photo-plan > summary' }, { css: '.plan-unused > summary' },
          { select: ['select[aria-label="01_menu-a.png 넣기·빼기"]', '넣기'] }, { selected: ['select[aria-label="01_menu-a.png 넣기·빼기"]', '넣기'] }],
      },
      /* 배치 카드의 밑반찬 칸 이름(T-40dq) */
      {
        name: 'draft-photo-side', seed: 'yuunnmy-photo-menu', only: 'mobile', expectText: '밑반찬',
        fulfill: [...draftFulfill(FAKE_DRAFT_PHOTO_SIDE), ...PHOTO_GROUPS_FULFILL],
        actions: [{ click: '가상 짬뽕집' }, { click: '1번째 초안' }, { wait: 800 }, { css: '.photo-plan > summary' },
          { css: '.plan-slot-head b:text-is("밑반찬")', shown: true }],
      },
      /* 슬라이드 사진을 크게 열었다 "크게 보기 닫기"를 누르면 포커스가 그 썸네일로 돌아온다 */
      {
        name: 'draft-photo-strip-focus', seed: 'yuunnmy-photo-menu', only: 'mobile', expectText: '슬라이드 2장 · 옆으로 넘겨 보기',
        fulfill: [...draftFulfill(FAKE_DRAFT_PHOTO_STRIP), ...PHOTO_GROUPS_FULFILL],
        actions: [{ click: '가상 짬뽕집' }, { click: '1번째 초안' }, { wait: 800 }, { focus: ".blog-set-item >> nth=1" }, { press: 'Enter' }, { wait: 300 },
          { click: '크게 보기 닫기' }, { focusedOn: '.blog-set-item[aria-pressed="false"] >> nth=1' }],
      },
      /* 고친 뒤 편집장이 다시 보지 않은 초안은 passed여도 "통과" 대신 안내만, 확정 창은 생성 때 지적을 센다(#250 검증 NOTES) */
      {
        name: 'draft-unreviewed-passed', seed: true, only: 'mobile', expectText: '고친 뒤 편집장이 다시 보지 않았어요', noText: ['통과'],
        fulfill: draftFulfill(FAKE_DRAFT_UNREVIEWED_PASSED), actions: OPEN_DRAFT_1,
      },
      {
        name: 'draft-unreviewed-passed-confirm', seed: true, only: 'mobile', expectText: '남은 문제 1건이 있어요',
        fulfill: draftFulfill(FAKE_DRAFT_UNREVIEWED_PASSED), actions: [...OPEN_DRAFT_1, { click: '이 초안으로 확정' }, { wait: 300 }],
      },
      /* 409로 다른 곳의 생성을 따라갈 때 적어 둔 의견은 지우지 않는다(#250 검증 NOTES) */
      {
        name: 'draft-feedback-409-keeps-text', seed: true, only: 'mobile', expectText: '다른 곳에서 초안을 만들고 있어요', fulfill: FEEDBACK_409_FULFILL,
        actions: [...OPEN_DRAFT_1, { fill: [FEEDBACK_INPUT, FEEDBACK_TEXT] }, { click: '의견대로 다시 쓰기' }, { wait: 500 }, { valueIs: [FEEDBACK_INPUT, FEEDBACK_TEXT] }],
      },
      /* 협찬 코드가 없는 초안은 "사진 모두 받기" 뒤 안내에 협찬 줄이 없다 */
      {
        name: 'draft-copy-zip-saved', seed: true, only: 'mobile', expectText: '01번부터 글의 [사진 n] 순서예요', noText: ['00_협찬배너'],
        fulfill: [
          ...draftFulfill(FAKE_DRAFT_COPY),
          { match: /\/photos\.zip(\?|$)/, method: 'GET', respond: (route) => route.fulfill({ status: 200, contentType: 'application/zip', body: FAKE_ZIP }) },
        ],
        actions: [{ click: '가상 국수집' }, { click: '1번째 초안' }, { wait: 800 }, { click: '사진 모두 받기' }, { wait: 500 }],
      },
      /* 사진 받는 중 키보드로 "멈추기"(Tab → Enter): 버튼이 사라져도 포커스가 "사진 모두 받기"로 돌아온다(WCAG 2.4.3) */
      {
        name: 'draft-copy-stop-focus', seed: true, only: 'mobile', expectText: '사진 받기를 멈췄어요',
        fulfill: [...draftFulfill(FAKE_DRAFT_COPY), { match: /\/photos\.zip(\?|$)/, method: 'GET', respond: () => new Promise(() => {}) }],
        actions: [
          { click: '가상 국수집' }, { click: '1번째 초안' }, { wait: 800 }, { click: '사진 모두 받기' }, { wait: 300 },
          { press: 'Tab' }, { focused: '멈추기' }, { press: 'Enter' }, { wait: 300 }, { focused: '사진 모두 받기' },
        ],
      },
      {
        name: 'draft-copy-menu-fill', seed: true, only: 'mobile', expectText: '메뉴 채우기: 지어낸 해물짬뽕 문단을', fulfill: draftFulfill(FAKE_DRAFT_COPY),
        actions: [{ click: '가상 국수집' }, { click: '1번째 초안' }, { wait: 800 }],
      },
      /* 콜라주 3장·슬라이드 5장(T-40bz): 낱장 사진과 라벨, 글 복사, 고쳐 저장해도 블록이 같은 모양으로 남는다 */
      {
        name: 'draft-image-sets', seed: true, expectText: '콜라주 3장', fulfill: draftFulfill(FAKE_DRAFT_IMAGE_SETS),
        actions: [{ click: '가상 국수집' }, { click: '1번째 초안' }, { wait: 800 }, { css: '[data-image-set="imageStrip"] button.blog-set-item' }, { focusedOn: '.blog-set-open button' }],
      },
      {
        name: 'draft-image-sets-copy', seed: true, only: 'mobile', expectText: '복사했어요. 네이버 글쓰기에 붙여 넣고', fulfill: draftFulfill(FAKE_DRAFT_IMAGE_SETS),
        actions: [{ click: '가상 국수집' }, { click: '1번째 초안' }, { wait: 800 }, { click: '글 복사' }, { wait: 300 }],
      },
      {
        name: 'draft-image-sets-saved', seed: true, only: 'mobile', expectText: '초안을 저장했어요.', noText: ['콜라주·슬라이드 블록이 달라졌다'],
        fulfill: [...draftFulfill(FAKE_DRAFT_IMAGE_SETS), ...IMAGE_SETS_SAVE_FULFILL],
        actions: [{ click: '가상 국수집' }, { click: '1번째 초안' }, { wait: 800 }, { click: '고치기' }, { fill: ['form.editor input.input', '지어낸 새 제목'] }, { css: 'form.editor button[type="submit"]' }, { wait: 500 }, { click: '콜라주 3장' }],
      },
      /* 초안 끝의 지도 카드와, 서버 검사 지적이 남은 지적에 한 번 더 들어 있어도 한 번만 보이는지 */
      {
        name: 'draft-with-place', seed: true, expectText: '네이버 지도에서 보기', fulfill: draftFulfill(FAKE_DRAFT_PLACE),
        actions: [{ click: '가상 국수집' }, { click: '1번째 초안' }, { wait: 800 }],
      },
      {
        name: 'draft-with-place-scrolled', seed: true, only: 'mobile', fulfill: draftFulfill(FAKE_DRAFT_PLACE),
        actions: [{ click: '가상 국수집' }, { click: '1번째 초안' }, { wait: 800 }, { scroll: 600 }, { headerOpaque: true }],
      },
      {
        name: 'draft', seed: true,
        /* 초안 미리보기 사진은 레티나에서도 선명하게 preview(긴 변 1280px) */
        expectRequest: [/\/photos\/[^/?]+\?size=preview$/],
        fulfill: [
          { match: /\/reviews\/[^/]+\/drafts$/, method: 'GET', data: [{ version: 1, status: 'DRAFT', title: '지어낸 초안 제목', rounds: 1 }] },
          { match: /\/reviews\/[^/]+\/drafts\/1$/, method: 'GET', data: () => FAKE_DRAFT },
        ],
        actions: [{ click: '가상 국수집' }, { click: '1번째 초안' }, { wait: 800 }],
      },
      { name: 'loading', mock: 'loading' },
      { name: 'error', mock: 'error' },
      /* 사용 신청: 신청 전, 대기, 거절 뒤 */
      { name: 'access-request', user: 'none', noRequest: /\/access\/admin\// },
      { name: 'access-pending', user: 'pending', noRequest: /\/access\/admin\// },
      { name: 'access-rejected', user: 'rejected', noRequest: /\/access\/admin\// },
      /* 관리자 목록은 로컬 DB에 쌓인 다른 실행의 신청과 섞이므로 지어낸 목록(대기 2건·정회원 1명)으로 바꾼다 */
      { name: 'admin-access', path: '/admin/access', user: 'admin', fulfill: ADMIN_ACCESS_FULFILL },
      { name: 'admin-approve-confirm', path: '/admin/access', user: 'admin', fulfill: ADMIN_ACCESS_FULFILL, actions: [{ click: '승인' }, { wait: 300 }] },
      { name: 'admin-members', path: '/admin/access', user: 'admin', fulfill: ADMIN_ACCESS_FULFILL, actions: [{ click: '정회원' }, { wait: 300 }] },
      /* 관리자가 아닌 정회원: 안내만 보이고 관리자 API는 나가지 않는다 */
      { name: 'admin-forbidden', path: '/admin/access', noRequest: /\/access\/admin\// },
      { name: 'concept-admin-forbidden', path: '/admin/concepts', only: 'mobile', expectText: '관리자만 볼 수 있어요', noRequest: /\/review\/admin\// },
      /* 컨셉 관리(지어낸 목록: 쓰는 중 3개·보관 1개, 프롬프트에 태그·script). 프롬프트는 글로 보인다 */
      { name: 'concept-admin', path: '/admin/concepts', user: 'admin', fulfill: ADMIN_CONCEPTS_FULFILL, expectText: '<b>태그</b>', actions: [{ click: '프롬프트 보기' }, { wait: 200 }] },
      { name: 'concept-admin-edit', path: '/admin/concepts', user: 'admin', only: 'mobile', fulfill: ADMIN_CONCEPTS_FULFILL, expectText: '3번째 버전이 새로 생기고', actions: [{ click: '고치기' }, { wait: 300 }] },
      /* 협찬 템플릿 관리(T-139b): 사이트 이름과 HTML 두 칸, {{code}}의 서버 오류, {{code}}가 있어 꺼진 옛 템플릿. HTML 속 주소는 부르지 않는다 */
      {
        name: 'sponsor-admin-form', path: '/admin/sponsor-templates', user: 'admin', fulfill: ADMIN_TEMPLATES_FULFILL, noRequest: SPONSOR_CODE_REQUEST,
        expectText: '사이트에서 받은 HTML을 그대로 붙여 넣어 주세요.', noText: ['코드 찾는 법', '되돌리기', '작은 숫자가 위에'],
        actions: [...NEW_TEMPLATE, { fill: ['textarea[id$="-html"]', FAKE_TEMPLATE_HTML] }],
      },
      {
        name: 'sponsor-admin-form-360', path: '/admin/sponsor-templates', user: 'admin', only: 'mobile', width: 360, fulfill: ADMIN_TEMPLATES_FULFILL, noRequest: SPONSOR_CODE_REQUEST,
        expectText: '사이트에서 받은 HTML을 그대로 붙여 넣어 주세요.', actions: [...NEW_TEMPLATE, { fill: ['textarea[id$="-html"]', FAKE_TEMPLATE_HTML] }],
      },
      {
        name: 'sponsor-admin-error', path: '/admin/sponsor-templates', user: 'admin', only: 'mobile', fulfill: TEMPLATE_400_FULFILL, noRequest: SPONSOR_CODE_REQUEST,
        expectText: '{{code}} 없이 사이트에서 받은 HTML을 그대로 넣어 주세요.',
        noText: ['요청 값이 올바르지 않'], actions: [...NEW_TEMPLATE, { fill: ['textarea[id$="-html"]', FAKE_OLD_TEMPLATE_HTML] }, { click: '등록' }, { wait: 500 }],
      },
      /* 쓰는 템플릿이 하나도 없고 꺼진 옛 템플릿이 있으면 펼치지 않아도 까닭이 보인다 */
      {
        name: 'sponsor-admin-only-old', path: '/admin/sponsor-templates', user: 'admin', only: 'mobile', noRequest: SPONSOR_CODE_REQUEST,
        fulfill: [{ match: ADMIN_TEMPLATE_LIST, method: 'GET', data: [FAKE_TEMPLATE(3, '지어낸 옛 체험단', 'N', FAKE_OLD_TEMPLATE_HTML)] }],
        expectText: '전에 만든 템플릿은 코드 자리가 있어 꺼 두었어요. 사이트 이름과 HTML로 다시 등록해 주세요.',
      },
      {
        name: 'sponsor-admin-off', path: '/admin/sponsor-templates', user: 'admin', only: 'mobile', fulfill: ADMIN_TEMPLATES_FULFILL, noRequest: SPONSOR_CODE_REQUEST,
        expectText: '{{code}}가 있어 껐어요. 받은 HTML 그대로 새로 등록해 주세요.', actions: [{ click: '꺼진 템플릿 1개' }, { wait: 300 }],
      },
      /* 리뷰의 협찬 고르기(T-139b): 사이트를 고르면 칸이 더 없다. 코드 값이 있는 옛 리뷰는 이름(꺼짐)으로, 템플릿이 없으면 붙여 넣기 칸만 */
      { name: 'review-sponsor-pick', seed: true, fulfill: TEMPLATE_CHOICES_FULFILL, expectText: PICKED_TEXT, noText: ['코드 값'], actions: PICK_SITE },
      { name: 'review-sponsor-pick-360', seed: true, only: 'mobile', width: 360, fulfill: TEMPLATE_CHOICES_FULFILL, expectText: PICKED_TEXT, actions: PICK_SITE },
      {
        name: 'review-sponsor-old', seed: true, only: 'mobile', fulfill: [...TEMPLATE_CHOICES_FULFILL, ...OLD_TEMPLATE_REVIEW_FULFILL], noRequest: SPONSOR_CODE_REQUEST,
        expectText: PICKED_TEXT, noText: ['코드 값'],
        actions: [{ click: '가상 국수집' }, { wait: 800 }, { selected: [SPONSOR_SELECT, '지어낸 옛 체험단 (꺼짐)'] }, { focus: SPONSOR_SELECT }],
      },
      {
        name: 'review-sponsor-no-template', seed: true, only: 'mobile', fulfill: templateChoices([]), expectText: '협찬 코드(있으면 붙여 넣기)',
        actions: [{ click: '가상 국수집' }, { wait: 800 }, { focus: 'textarea.sponsor-code-input' }],
      },
      /* 말투 가이드(지어낸 버전 3개, 생성 실행 도는 중 2/4, 마지막 수집 결과). 내용은 마크다운 원문을 글로 */
      { name: 'style-guide-admin', path: '/admin/style-guide', user: 'admin', fulfill: ADMIN_STYLE_GUIDE_FULFILL, expectText: '묶음 요약 2/4', actions: [{ click: '내용 보기' }, { wait: 500 }] },
      /*
       * 게이트웨이 허용 목록 밖 사용자: 정회원 확인이 403 COMMON403(지금 게이트웨이) 또는 404(T-40s)면
       * 서비스 이름·메뉴·신청 화면 없이 "페이지를 찾을 수 없어요"만. 막힌 요청 뒤로는 yuunnmy API를 더 부르지 않는다
       */
      {
        name: 'not-found', user: 'none', expectText: '페이지를 찾을 수 없어요', noText: ['리뷰 노트', '사용 신청', '초대'],
        fulfill: [{ match: /\/api\/v1\/yuunnmy\/membership\/status$/, method: 'GET', status: 403, problem: { code: 'COMMON403', detail: '권한이 없습니다.' } }],
        noRequest: /\/api\/v1\/yuunnmy\/(?!membership\/status$)/,
      },
      {
        name: 'not-found-404', user: 'none', expectText: '페이지를 찾을 수 없어요', noText: ['리뷰 노트', '사용 신청', '초대'],
        fulfill: [
          { match: /\/api\/v1\/yuunnmy\/membership\/status$/, method: 'GET', data: false },
          { match: /\/api\/v1\/yuunnmy\/access\/requests\/me$/, method: 'GET', status: 404, problem: { code: 'COMMON404', detail: '대상을 찾을 수 없습니다.' } },
        ],
        noRequest: /\/api\/v1\/yuunnmy\/(?!membership\/status$|access\/requests\/me$)/,
      },
      /* 게이트웨이 COMMON404가 아닌 404는 막힘이 아니라 오류 + 다시 시도. 정회원 확인이 끝나지 않았으니 서비스 이름은 없다 */
      {
        name: 'membership-error-404', user: 'none', only: 'mobile', expectText: '다시 시도', noText: ['리뷰 노트', '페이지를 찾을 수 없어요'],
        fulfill: [
          { match: /\/api\/v1\/yuunnmy\/membership\/status$/, method: 'GET', data: false },
          { match: /\/api\/v1\/yuunnmy\/access\/requests\/me$/, method: 'GET', status: 404, problem: { code: 'REVIEW009', detail: '대상을 찾을 수 없습니다.' } },
        ],
      },
      /* 오토 포스팅 내려받기(T-40ae): 지어낸 버전 정보, 설치 안내. 폰 폭에서는 "PC에서 받아 주세요"가 더 보인다 */
      {
        name: 'autopost', path: '/autopost', expectText: '0.0.1-e2e', noRequest: AUTOPOST_FILE,
        fulfill: autopostFulfill(FAKE_RELEASE, (route) => route.abort()),
      },
      /* 올라온 버전이 없으면(404 REVIEW035) 안내만 */
      {
        name: 'autopost-none', path: '/autopost', only: 'mobile', expectText: '아직 올라온 버전이 없어요', noText: ['내려받기'],
        fulfill: [{ match: AUTOPOST_LATEST, method: 'GET', status: 404, problem: { code: 'REVIEW035', detail: '데스크톱 앱 배포본이 없습니다.' } }],
      },
      /* 받는 중: 파일 응답을 보류해 진행 막대와 "멈추기"가 보인다 */
      {
        name: 'autopost-downloading', path: '/autopost', expectText: '멈추기',
        fulfill: autopostFulfill(FAKE_RELEASE, () => new Promise(() => {})),
        actions: [{ click: '내려받기' }, { wait: 300 }],
      },
      /* 받은 바이트의 SHA-256이 latest와 다르면 저장하지 않고 오류 */
      {
        name: 'autopost-hash-mismatch', path: '/autopost', expectText: '저장하지 않았어요',
        fulfill: autopostFulfill({ ...FAKE_RELEASE, sha256: '0'.repeat(64) },
          (route) => route.fulfill({ status: 200, contentType: 'application/zip', body: FAKE_ZIP })),
        actions: [{ click: '내려받기' }, { wait: 500 }],
      },
      /* 지어낸 HEIC(ftyp 헤더뿐). 서버가 썸네일을 못 만들어(422 REVIEW022) 자리 표시가 보여야 한다 */
      /* vlog(T-128b): 글 종류를 고르면 필요한 칸만. 처음 값은 맛집 리뷰다 */
      { name: 'vlog-new', expectText: '초안에는 찍은 시각 순서로 들어가요.', noText: ['가게 이름 (필수)', '시킨 메뉴 (필수)', '카테고리', '포인트', '끌면'], actions: NEW_VLOG },
      {
        name: 'vlog-places', expectText: '3/10곳', fulfill: PLACES_FULFILL,
        actions: [...NEW_VLOG, { fill: ['input[required]', VLOG_TOPIC] }, { click: '+ 장소 더하기' }, { wait: 200 }, { fill: [inPlace(1, 'input[id$="place-query-input"]'), '가상 국수'] }, { press: 'Enter' }, { wait: 500 },
          { css: '.place-result' }, { wait: 300 }, ...ADD_PLACE(2, '가상 책방'), { press: 'Enter' }, { wait: 300 }, ...ADD_PLACE(3, '가상 카페')],
      },
      /* vlog의 간 곳은 이름 칸이 없어, 주소를 고르면 카드 안에서 장소 이름만 묻는다. 적고 Enter면 카드가 된다 */
      ...[320, 390].map((width) => ({
        name: `vlog-address-name-${width}`, only: 'mobile', width, expectText: '장소 이름을 적어 주세요.', noText: ['네이버에서 찾기', '비우면'], fulfill: PLACES_FULFILL,
        actions: [...VLOG_FIND_ADDRESS, { focusedOn: inPlace(1, PLACE_NAME) }, { css: `${inPlace(1, '.place-card .place-address')}:text-is("지어낸시 지어낸구 지어낸로 1")` }, { focus: inPlace(1, PLACE_NAME) }, { press: 'Enter' }, { wait: 300 }, { focusedOn: inPlace(1, `${PLACE_NAME}[aria-invalid="true"]`) }],
      })),
      {
        name: 'vlog-address-card', only: 'mobile', expectText: '네이버에서 찾음', noText: ['직접 넣음', '이 이름으로 넣기'], fulfill: PLACES_FULFILL,
        actions: [...VLOG_FIND_ADDRESS, { fill: [inPlace(1, PLACE_NAME), '가상 책방'] }, { press: 'Enter' }, { wait: 300 }, { css: `${inPlace(1, '.place-card')}:has-text("가상 책방")` }],
      },
      /* 순서를 바꾸고 지운다. 포커스는 옮긴 장소의 같은 단추에 남고, 끝에 닿으면 남은 단추로 간다 */
      {
        name: 'vlog-places-order', only: 'mobile', expectText: '1/10곳', fulfill: PLACES_FULFILL,
        actions: [...NEW_VLOG, ...ADD_PLACE(1, '가상 책방'), ...ADD_PLACE(2, '가상 카페'),
          { css: 'button[aria-label="2번째 장소 가상 카페 위로"]' }, { wait: 200 }, { valueIs: [inPlace(1, PLACE_NAME), '가상 카페'] }, { focusedOn: 'button[aria-label="1번째 장소 가상 카페 아래로"]' },
          { css: 'button[aria-label="1번째 장소 가상 카페 지우기"]' }, { wait: 200 }, { valueIs: [inPlace(1, PLACE_NAME), '가상 책방'] }],
      },
      /* 글 종류를 오가도 적은 것이 남는다 */
      {
        name: 'vlog-switch-keeps', only: 'mobile', expectText: '1/10곳', fulfill: PLACES_FULFILL,
        actions: [{ click: '새 리뷰' }, { wait: 400 }, { fill: ['input[required]', '가상 국수집'] }, { fill: [MENU_NAME(1), '가상 국수'] }, { css: '.post-type [role="radio"]:has-text("vlog")' }, { wait: 200 },
          ...ADD_PLACE(1, '가상 책방'), { css: '.post-type [role="radio"]:has-text("맛집 리뷰")' }, { wait: 200 }, { valueIs: [MENU_NAME(1), '가상 국수'] }, { valueIs: ['input[required]', '가상 국수집'] },
          { css: '.post-type [role="radio"]:has-text("vlog")' }, { wait: 200 }, { valueIs: [inPlace(1, PLACE_NAME), '가상 책방'] }],
      },
      /* 지운 자리에 올라온 곳은 알리고 포커스는 그 "지우기"로. vlog에 다녀와도 같고 안내는 사라진다(T-128c) */
      {
        name: 'vlog-remove-head', only: 'mobile', fulfill: PLACES_FULFILL,
        actions: [...VLOG_THREE_TO_REVIEW, ...REMOVE_HEAD, { focusedOn: '.place-picker button:text-is("지우기")' }, { css: '.place-card:has-text("가상 카페")' },
          PLACE_NOTICE('vlog에 적은 다음 장소예요.'), PLACE_NOTICE('다른 장소 1곳은 맛집 리뷰로 저장하면 사라져요.')],
      },
      /* 검색어만 적은 칸은 종류를 바꾸거나 vlog를 저장하면 빠지고, 보이는 줄로 알린다. 사라지는 장소로는 세지 않는다(T-128d) */
      {
        name: 'vlog-query-turn', only: 'mobile', noText: [DROPPED_LINE], fulfill: PLACES_FULFILL,
        actions: [...NEW_VLOG, ...ADD_PLACE(1, '가상 책방'), { press: 'Enter' }, { wait: 200 }, { click: '+ 장소 더하기' }, { wait: 200 }, { fill: [inPlace(2, 'input[id$="place-query-input"]'), '지어낸 카페'] },
          { css: TYPE_RADIO('맛집 리뷰') }, { wait: 200 }, PLACE_NOTICE(UNPICKED_LINE), { css: '.place-card:has-text("가상 책방")' }],
      },
      {
        name: 'vlog-query-save', only: 'mobile', seed: 'yuunnmy-vlog', expectText: '3/10곳', noText: ['4번째 장소'],
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, { click: '+ 장소 더하기' }, { wait: 200 }, { fill: [inPlace(4, 'input[id$="place-query-input"]'), '지어낸 카페'] }, { click: '저장' }, { wait: 500 },
          { css: '.saved:has-text("바뀐 것이 없어요.")' }, PLACE_NOTICE(UNPICKED_LINE)],
      },
      /* 다른 탭에서 장소가 줄었으면 이번에는 저장하지 않고 앰버색으로 알리고, 다시 누르면 저장한다(T-128d) */
      { name: 'vlog-places-shrunk', seed: 'yuunnmy-vlog', noText: [REFUSED_LINE, DROPPED_LINE, '저장했어요.'], fulfill: vlogChangedElsewhere({ after: firstPlaceOnly, savePatch: true }), actions: SAVE_AFTER_SHRUNK },
      {
        name: 'vlog-places-shrunk-save', only: 'mobile', seed: 'yuunnmy-vlog', noText: [DROPPED_LINE, LOADED_LINE, '아직 저장하지 않았어요'], fulfill: vlogChangedElsewhere({ after: firstPlaceOnly, savePatch: true }),
        actions: [...SAVE_AFTER_SHRUNK, { click: '저장' }, { wait: 800 }, { css: '.saved:has-text("저장했어요.")' }, { css: '.place-card:has-text("가상 책방")' }],
      },
      /* 늘었으면 409 REVIEW047(실제 서비스) 뒤에 늘어난 장소를 불러온다. 안내대로 vlog로 돌아가 그대로 저장해도 다른 탭의 장소가 남는다 */
      {
        name: 'vlog-places-grown', only: 'mobile', seed: 'yuunnmy-vlog', expectText: '3/10곳', noText: [DROPPED_LINE, LOADED_LINE, CLASH_LINE], fulfill: vlogChangedElsewhere({ before: firstPlaceOnly, savePatch: 'vlog' }),
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, { css: 'text=1/10곳' }, ...GROWN_THEN_BACK(PLACE_NOTICE(LOADED_LINE)), { css: inPlace(3, '.place-card') },
          { click: '저장' }, { wait: 800 }, { css: '.saved:has-text("저장했어요.")' }, { css: `${inPlace(3, '.place-card')}:has-text("가상 공원")` }],
      },
      /* 이 화면에서도 장소를 고쳤으면 화면의 것을 두고 겹쳤다고 알린다. 안내를 본 뒤 저장하면 화면의 것이, 단추를 누르면 저장된 것이 남는다 */
      {
        name: 'vlog-places-clash', seed: 'yuunnmy-vlog', expectText: '2/10곳', noText: ['바꿀 수 없어요'], fulfill: [...vlogChangedElsewhere({ before: firstPlaceOnly, savePatch: 'vlog' }), ...PLACES_FULFILL], actions: GROWN_CLASH,
      },
      {
        name: 'vlog-places-clash-save', only: 'mobile', seed: 'yuunnmy-vlog', expectText: '2/10곳', noText: [CLASH_LINE], fulfill: [...vlogChangedElsewhere({ before: firstPlaceOnly, savePatch: 'vlog' }), ...PLACES_FULFILL],
        actions: [...GROWN_CLASH, { click: '저장' }, { wait: 800 }, { css: '.saved:has-text("저장했어요.")' }, { css: `${inPlace(2, '.place-card')}:has-text("가상 빵집")` }],
      },
      {
        name: 'vlog-places-clash-load', only: 'mobile', seed: 'yuunnmy-vlog', expectText: '3/10곳', noText: [CLASH_LINE, '가상 빵집'], fulfill: [...vlogChangedElsewhere({ before: firstPlaceOnly, savePatch: 'vlog' }), ...PLACES_FULFILL],
        actions: [...GROWN_CLASH, { click: '저장된 내용 불러오기' }, { focusedOn: '[id$="places-label"]' }, PLACE_NOTICE(LOADED_LINE), { css: `${inPlace(3, '.place-card')}:has-text("가상 공원")` }],
      },
      /* 사진을 지우다 장소가 겹쳤는데 안내를 아직 못 봤으면 저장을 한 번 멈추고 보여 준다. 본 뒤에는 저장한다(T-128g) */
      { name: 'vlog-photo-clash-held', seed: 'yuunnmy-vlog', noText: ['저장했어요.'], fulfill: photoDeletedElsewhereChanged(), actions: PHOTO_CLASH_HELD },
      {
        name: 'vlog-photo-clash-save', only: 'mobile', seed: 'yuunnmy-vlog', expectText: '2/10곳', noText: [CLASH_LINE], fulfill: photoDeletedElsewhereChanged(),
        actions: [...PHOTO_CLASH_HELD, { click: '저장' }, { wait: 800 }, { css: '.saved:has-text("저장했어요.")' }],
      },
      /* 저장하는 동안 고친 값은 남고 한 번 더 저장하면 간다. "초안 만들기"였으면 초안을 시작하지 않는다(T-128g) */
      { name: 'vlog-save-late', only: 'mobile', seed: 'yuunnmy-vlog', expectText: '저장했어요.', noText: ['저장하는 동안 고친'], fulfill: slowSave(), actions: [...SAVE_LATE('저장', '저장했어요. 저장하는 동안 고친 내용은 한 번 더 저장해 주세요.'), { click: '저장' }, { wait: 2000 }, { valueIs: [EXTRA_REQUEST, '지어낸 늦은 부탁'] }] },
      { name: 'vlog-draft-late', only: 'mobile', seed: 'yuunnmy-vlog', expectText: HELD_ACTION, noText: ['만드는 중이에요'], fulfill: slowSave(), actions: SAVE_LATE('초안 만들기', HELD_SAVING) },
      /* 사진을 기다리는 초안(T-128i): 저장하지 않은 글이 있으면 시작하지 않고 그렇게 알린다. 다시 누르면 저장한 뒤 한 번 시작한다 */
      { name: 'vlog-draft-upload-late', seed: 'yuunnmy-vlog', expectText: HELD_ACTION, noText: ['만드는 중이에요'], fulfill: fakeSavedReview({ saveMs: 1500, uploadMs: 4000 }), actions: DRAFT_UPLOAD_LATE },
      { name: 'vlog-draft-upload-late-320', only: 'mobile', width: 320, seed: 'yuunnmy-vlog', expectText: HELD_ACTION, noText: ['만드는 중이에요'], fulfill: fakeSavedReview({ saveMs: 1500, uploadMs: 4000 }), actions: DRAFT_UPLOAD_LATE },
      {
        name: 'vlog-draft-upload-again', only: 'mobile', seed: 'yuunnmy-vlog', noText: [HELD_SAVING], fulfill: fakeSavedReview({ saveMs: 1500, uploadMs: 4000, draftNeeds: LATE_NEEDS }),
        actions: [...DRAFT_UPLOAD_LATE, { click: '초안 만들기' }, { wait: 1500 }, ...DRAFT_STARTED],
      },
      {
        name: 'vlog-draft-upload-edit', only: 'mobile', seed: 'yuunnmy-vlog', noText: [HELD_UPLOADING], fulfill: fakeSavedReview({ uploadMs: 3500, draftNeeds: LATE_NEEDS }),
        actions: [
          ...DRAFT_WHILE_UPLOADING, BAR_SAYS('사진을 다 올리면 초안을 만들어요.'), { fill: [EXTRA_REQUEST, '지어낸 늦은 부탁'] }, BAR_SAYS(WAITS_FOR_SAVE), { wait: 3500 }, BAR_SAYS(HELD_UPLOADING), BAR_SAYS('한 번 더 눌러 주세요.'),
          { click: '초안 만들기' }, { wait: 500 }, ...DRAFT_STARTED,
        ],
      },
      {
        name: 'vlog-draft-upload-quiet', only: 'mobile', seed: 'yuunnmy-vlog', noText: ['아직 만들지 않았어요'], fulfill: fakeSavedReview({ uploadMs: 2500, draftNeeds: { points: ['지어낸 보낸 일'] } }),
        actions: [...DRAFT_WHILE_UPLOADING, BAR_SAYS('사진을 다 올리면 초안을 만들어요.'), { wait: 2500 }, ...DRAFT_STARTED],
      },
      /* 예약한 뒤 "저장"을 눌렀을 때: 답을 받았는데 남은 글이 있으면 사진을 기다리지 않고 바로 거둔다. 저장하는 사이 사진이 끝나면 답을 기다렸다 시작한다 */
      {
        name: 'vlog-draft-upload-save-late', only: 'mobile', seed: 'yuunnmy-vlog', fulfill: fakeSavedReview({ saveMs: 1200, uploadMs: 9000, draftNeeds: LATE_NEEDS }),
        actions: [
          ...DRAFT_WHILE_UPLOADING, BAR_SAYS('사진을 다 올리면 초안을 만들어요.'), { fill: [EXTRA_REQUEST, '지어낸 이른 부탁'] }, { click: '저장' }, { fill: [EXTRA_REQUEST, '지어낸 늦은 부탁'] }, BAR_SAYS(HELD_SAVING),
          { click: '초안 만들기' }, BAR_SAYS('사진을 다 올리면 초안을 만들어요.'), { wait: 5000 }, ...DRAFT_STARTED,
        ],
      },
      {
        name: 'vlog-draft-upload-save-quiet', only: 'mobile', seed: 'yuunnmy-vlog', noText: ['아직 만들지 않았어요'], fulfill: fakeSavedReview({ saveMs: 2000, uploadMs: 4500, draftNeeds: LATE_NEEDS }),
        actions: [...DRAFT_WHILE_UPLOADING, BAR_SAYS('사진을 다 올리면 초안을 만들어요.'), { fill: [EXTRA_REQUEST, '지어낸 늦은 부탁'] }, { click: '저장' }, { wait: 2500 }, ...DRAFT_STARTED],
      },
      /* 예약한 초안을 거둔 안내가 저장 오류에 가렸으면 다음 저장 안내에 붙는다 */
      {
        name: 'vlog-draft-upload-hidden', only: 'mobile', seed: 'yuunnmy-vlog', noText: ['만드는 중이에요'], fulfill: fakeSavedReview({ uploadMs: 6000, refusedSaves: [2] }),
        actions: [
          ...DRAFT_WHILE_UPLOADING, { fill: [EXTRA_REQUEST, '지어낸 늦은 부탁'] }, BAR_SAYS(WAITS_FOR_SAVE), { click: '저장' }, { css: '.action-bar .notice-warning' }, { wait: 5000 },
          { click: '저장' }, BAR_SAYS('저장했어요. 초안은 아직 만들지 않았어요.'),
        ],
      },
      /* 저장하는 동안 고른 사진도 기다린다. 초안을 시작하는 동안 바꾼 캡션은 초안 답의 옛 사진 목록에 덮이지 않는다 */
      {
        name: 'vlog-draft-photo-saving', only: 'mobile', seed: 'yuunnmy-vlog', expectText: '3/200장', fulfill: fakeSavedReview({ saveMs: 2500, uploadMs: 6000, draftNeeds: { points: ['지어낸 보낸 일'] } }),
        actions: [
          { css: OPEN_VLOG }, { wait: 800 }, { fill: [FIRST_POINT, '지어낸 보낸 일'] }, { click: '초안 만들기' }, LATE_PHOTO, BAR_SAYS('사진을 다 올리면 초안을 만들어요.'), { wait: 2500 }, ...DRAFT_STARTED,
        ],
      },
      {
        name: 'vlog-draft-caption', only: 'mobile', seed: 'yuunnmy-vlog', fulfill: fakeSavedReview({ draftMs: 2000, draftNeeds: { points: ['지어낸 보낸 일'] } }),
        actions: [
          { css: OPEN_VLOG }, { wait: 800 }, { fill: [FIRST_POINT, '지어낸 보낸 일'] }, { click: '초안 만들기' }, { fill: ['input[aria-label="1번째 사진 캡션"]', '지어낸 늦은 캡션'] }, { press: 'Tab' },
          ...DRAFT_STARTED, { valueIs: ['input[aria-label="1번째 사진 캡션"]', '지어낸 늦은 캡션'] },
        ],
      },
      /* 사진에서 바꾼 것이 저장된 뒤에 초안을 시작한다(T-128j) */
      {
        name: 'vlog-draft-order-soon', only: 'mobile', seed: 'yuunnmy-vlog', fulfill: fakeSavedReview({ photoMs: { order: 400 }, draftNeeds: SWAPPED }),
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, ...SWAP_PHOTOS, ...PRESS(DRAFT_BUTTON), ...DRAFT_STARTED, TILE_IS(1, 'vlog-b.png')],
      },
      {
        name: 'vlog-draft-order-late', seed: 'yuunnmy-vlog', fulfill: fakeSavedReview({ photoMs: { order: 3000 }, draftNeeds: SWAPPED }),
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, ...SWAP_PHOTOS, ...PRESS(DRAFT_BUTTON), DRAFT_ASKING, STARTING_LOCK, { css: 'button[aria-label="1번째 사진 지우기"]:disabled', shown: true }, { wait: 2500 }, ...DRAFT_STARTED],
      },
      /* 기다리는 모습. 종류와 메뉴를 잇달아 바꾼 것이 모두 저장돼야 하고, 그동안 고르기는 막힌다 */
      {
        name: 'review-draft-photo-asking', seed: 'yuunnmy-photo-menu', expectText: '초안을 시작하는 중이라', fulfill: fakeSavedReview({ start: withAnalysis, photoMs: { kind: 9000 } }),
        actions: [{ click: '가상 짬뽕집' }, { wait: 800 }, { select: ['select[aria-label="2번째 사진 종류"]', '외관'] }, ...PRESS(DRAFT_BUTTON), DRAFT_ASKING, { allDisabled: '.photo-groups' }],
      },
      {
        name: 'review-draft-photo-picks', only: 'mobile', seed: 'yuunnmy-photo-menu',
        fulfill: fakeSavedReview({ start: withAnalysis, photoMs: { kind: 1500, menu: 2500 }, draftNeeds: { photos: (photos) => photos[1].kind === 'interior' && photos[1].menu === '지어낸 짬뽕' } }),
        actions: [
          { click: '가상 짬뽕집' }, { wait: 800 }, { select: ['select[aria-label="2번째 사진 종류"]', '외관'] }, { select: ['select[aria-label="2번째 사진 종류"]', '내부'] },
          { select: ['select[aria-label="2번째 사진 메뉴"]', '지어낸 짬뽕'] }, ...PRESS(DRAFT_BUTTON), { wait: 1500 }, ...DRAFT_STARTED,
        ],
      },
      {
        name: 'vlog-draft-caption-soon', only: 'mobile', seed: 'yuunnmy-vlog', fulfill: fakeSavedReview({ photoMs: { caption: 1500 }, draftNeeds: { photos: (photos) => photos[0].caption === '지어낸 막 적은 캡션' } }),
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, { fill: ['input[aria-label="1번째 사진 캡션"]', '지어낸 막 적은 캡션'] }, { css: DRAFT_BUTTON }, { wait: 1000 }, ...DRAFT_STARTED],
      },
      /* 지우는 창이 떠 있는 동안에는 단추를 누를 수 없으므로, 사진을 다 올려 저절로 시작하는 초안이 지우기를 기다린다 */
      {
        name: 'vlog-draft-delete-late', only: 'mobile', seed: 'yuunnmy-vlog', fulfill: fakeSavedReview({ uploadMs: 3000, photoMs: { delete: 4000 }, draftNeeds: { photos: PHOTO_NAMES('vlog-b.png', '03_late.png') } }),
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, LATE_PHOTO, { css: DRAFT_BUTTON }, ...DELETE_FIRST_PHOTO, { wait: 4000 }, ...DRAFT_STARTED],
      },
      {
        name: 'vlog-draft-upload-order', only: 'mobile', seed: 'yuunnmy-vlog', fulfill: fakeSavedReview({ uploadMs: 2500, photoMs: { order: 4000 }, draftNeeds: { photos: PHOTO_NAMES('vlog-b.png', 'vlog-a.png', '03_late.png') } }),
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, LATE_PHOTO, { css: DRAFT_BUTTON }, ...SWAP_PHOTOS, { wait: 2500 }, STARTING_LOCK, { wait: 1500 }, ...DRAFT_STARTED],
      },
      /* 올리는 동안 실패한 저장도 단추를 누른 뒤의 것이면 막는다 */
      {
        name: 'vlog-draft-upload-order-fails', only: 'mobile', seed: 'yuunnmy-vlog', noText: ['만드는 중이에요'], fulfill: fakeSavedReview({ uploadMs: 3000, refusedPhotos: ['order'] }),
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, LATE_PHOTO, { css: DRAFT_BUTTON }, ...SWAP_PHOTOS, { wait: 3000 }, PHOTOS_NOT_SAVED],
      },
      {
        name: 'vlog-draft-order-fails', seed: 'yuunnmy-vlog', expectText: '사진을 확인해 주세요.', noText: ['만드는 중이에요'], fulfill: fakeSavedReview({ photoMs: { order: 1500 }, refusedPhotos: ['order'] }),
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, ...SWAP_PHOTOS, ...PRESS(DRAFT_BUTTON), PHOTOS_NOT_SAVED, { css: '.review-side .notice-warning' }, TILE_IS(1, 'vlog-a.png')],
      },
      {
        name: 'vlog-draft-order-fails-again', only: 'mobile', seed: 'yuunnmy-vlog', noText: ['저장하지 못해'], fulfill: fakeSavedReview({ photoMs: { order: 1500 }, refusedPhotos: ['order'], draftNeeds: { photos: PHOTO_NAMES('vlog-a.png', 'vlog-b.png') } }),
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, ...SWAP_PHOTOS, ...PRESS(DRAFT_BUTTON), PHOTOS_NOT_SAVED, { css: DRAFT_BUTTON }, ...DRAFT_STARTED],
      },
      {
        name: 'vlog-draft-both-fail', only: 'mobile', seed: 'yuunnmy-vlog', noText: ['만드는 중이에요'], fulfill: fakeSavedReview({ refusedSaves: [1], refusedPhotos: ['order'] }),
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, { fill: [FIRST_POINT, '지어낸 보낸 일'] }, ...SWAP_PHOTOS, ...PRESS(DRAFT_BUTTON), { css: '.review-side .notice-warning' }, { css: '.action-bar .notice-warning' }, { valueIs: [FIRST_POINT, '지어낸 보낸 일'] }],
      },
      {
        name: 'vlog-draft-order-stuck', only: 'mobile', seed: 'yuunnmy-vlog', noText: ['아직 저장하고 있어요'], fulfill: fakeSavedReview({ photoMs: { order: 13000 }, draftNeeds: SWAPPED }),
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, ...SWAP_PHOTOS, ...PRESS(DRAFT_BUTTON), { wait: 9000 }, DRAFT_ASKING, { wait: 1000 }, PHOTOS_STILL_SAVING, { css: DRAFT_BUTTON }, { wait: 1500 }, ...DRAFT_STARTED],
      },
      /* 떠났다가 돌아와도 앞 화면이 보낸 저장을 기다리고, 끝나면 그 순서를 보인다 */
      {
        name: 'vlog-draft-order-return', only: 'mobile', seed: 'yuunnmy-vlog', fulfill: fakeSavedReview({ photoMs: { order: 6000 }, draftNeeds: SWAPPED }),
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, ...SWAP_PHOTOS, { click: '← 내 리뷰' }, { css: OPEN_VLOG }, { wait: 800 }, { css: DRAFT_BUTTON }, DRAFT_ASKING, { wait: 3500 }, ...DRAFT_STARTED, TILE_IS(1, 'vlog-b.png')],
      },
      /* 초안 보기에서 바꾼 넣기·빼기도 기다린다. 의견도 그 뒤에 보내고, 못 보냈거나 그사이 떠나면 적은 의견을 남긴다 */
      {
        name: 'review-draft-use-late', only: 'mobile', seed: 'yuunnmy-photo-menu', fulfill: [...draftFulfill(FAKE_DRAFT_PHOTO_PLAN), ...fakeSavedReview({ start: withAnalysis, photoMs: { use: 5000 }, draftNeeds: USED })],
        actions: [...USE_THEN_REVISE.slice(0, -2), { css: '.back-link' }, { wait: 500 }, { css: DRAFT_BUTTON }, DRAFT_ASKING, { wait: 3000 }, ...DRAFT_STARTED],
      },
      /*
       * 초안을 시작하기 전에 읽은 답이 초안 답보다 늦게 와도 "만드는 중"이 풀리지 않는다(heldRead 가 그 차례를 만든다). 돌아온 화면, 초안 보기에서 온 화면,
       * 누르고 떠났다가 돌아온 화면, 저장이 실패해 다시 읽는 중에 다시 누른 화면. 초안 요청이 실패하면 단추가 풀리고 다시 읽은 순서가 보인다
       */
      {
        name: 'vlog-draft-order-return-read', only: 'mobile', seed: 'yuunnmy-vlog', fulfill: fakeSavedReview({ photoMs: { order: 4000 }, draftNeeds: SWAPPED, heldRead: true }),
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, ...SWAP_PHOTOS, { click: '← 내 리뷰' }, { css: OPEN_VLOG }, { wait: 800 }, WATCH_DRAFT_BUTTON, { css: DRAFT_BUTTON }, DRAFT_ASKING, { wait: 2000 }, ...DRAFT_STAYS, PHOTO_LOCKED, TILE_IS(1, 'vlog-b.png')],
      },
      {
        name: 'review-draft-use-read', only: 'mobile', seed: 'yuunnmy-photo-menu', fulfill: [...draftFulfill(FAKE_DRAFT_PHOTO_PLAN), ...fakeSavedReview({ start: withAnalysis, photoMs: { use: 4000 }, draftNeeds: USED, heldRead: true })],
        actions: [...USE_THEN_REVISE.slice(0, -2), { css: '.back-link' }, { wait: 500 }, WATCH_DRAFT_BUTTON, { css: DRAFT_BUTTON }, DRAFT_ASKING, { wait: 2500 }, ...DRAFT_STAYS],
      },
      {
        name: 'vlog-draft-order-leave-read', only: 'mobile', seed: 'yuunnmy-vlog', fulfill: fakeSavedReview({ photoMs: { order: 4000 }, draftNeeds: SWAPPED, heldRead: true }),
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, ...SWAP_PHOTOS, ...PRESS(DRAFT_BUTTON), DRAFT_ASKING, { click: '← 내 리뷰' }, { css: OPEN_VLOG }, DRAFT_ASKING, WATCH_DRAFT_BUTTON, { wait: 2500 }, { css: '#drafting-reason' }, { wait: 1500 }, { heard: ['초안 만드는 중…'] }, PHOTO_LOCKED, TILE_IS(1, 'vlog-b.png')],
      },
      {
        name: 'vlog-draft-order-fails-read', only: 'mobile', seed: 'yuunnmy-vlog', noText: ['저장하지 못해'], fulfill: fakeSavedReview({ photoMs: { order: 1500 }, refusedPhotos: ['order'], draftNeeds: { photos: PHOTO_NAMES('vlog-a.png', 'vlog-b.png') }, heldRead: true }),
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, ...SWAP_PHOTOS, ...PRESS(DRAFT_BUTTON), PHOTOS_NOT_SAVED, WATCH_DRAFT_BUTTON, { css: DRAFT_BUTTON }, ...DRAFT_STAYS, PHOTO_LOCKED],
      },
      {
        name: 'vlog-draft-order-return-refused', only: 'mobile', seed: 'yuunnmy-vlog', noText: ['만드는 중이에요'], fulfill: fakeSavedReview({ photoMs: { order: 4000 }, draftNeeds: { photos: () => false }, heldRead: true, refusal: { status: 409, code: 'REVIEW016' } }),
        actions: [
          { css: OPEN_VLOG }, { wait: 800 }, ...SWAP_PHOTOS, { click: '← 내 리뷰' }, { css: OPEN_VLOG }, { wait: 800 }, WATCH_DRAFT_BUTTON, { css: DRAFT_BUTTON }, DRAFT_ASKING, { wait: 2000 },
          { css: '.action-bar .notice-warning', shown: true }, { wait: 1500 }, { heard: ['요청 중…', '초안 만들기'] }, BUTTON_SAYS('초안 만들기'), TILE_IS(1, 'vlog-b.png'),
        ],
      },
      /*
       * 돌아온 화면이 초안의 상태를 읽지 못할 때(T-128k). 한 번 실패하면 2초 뒤 다시 읽어 끝날 때까지 이어 보고, 네 번 모두 실패하면 단추를 풀지 않고
       * "다시 확인"으로 둔다. 답이 없는 요청은 30초에 끊는다
       */
      {
        name: 'vlog-draft-return-read-fails', only: 'mobile', seed: 'yuunnmy-vlog', expectText: '지어낸 새 초안', fulfill: fakeSavedReview({ photoMs: { order: 400 }, startMs: 4000, draftNeeds: SWAPPED, readsAfter: ['error'], draftDoneMs: 6000 }),
        actions: [...PRESS_AND_RETURN, { wait: 4000 }, { css: '#drafting-reason', shown: true }, { wait: 5000 }, { css: '.draft-link', shown: true }, { heard: ['초안 만드는 중…', '초안 만들기'] }, TILE_IS(1, 'vlog-b.png')],
      },
      {
        name: 'vlog-draft-unread', seed: 'yuunnmy-vlog', noText: ['만드는 중이에요'], fulfill: fakeSavedReview({ photoMs: { order: 400 }, startMs: 4000, draftNeeds: SWAPPED, readsAfter: Array(9).fill('error') }), requestCount: ONE_DRAFT_REQUEST,
        actions: [...PRESS_AND_RETURN, { clock: 0 }, { wait: 4000 }, { clock: 2000 }, { clock: 4000 }, DRAFT_ASKING, { clock: 8000 }, ...UNREAD, { css: '#photo-lock:has-text("지금 상태를 몰라")', shown: true }, PHOTO_LOCKED, { heard: ['다시 확인'] }],
      },
      {
        name: 'vlog-draft-unread-again', only: 'mobile', seed: 'yuunnmy-vlog', noText: ['읽지 못했어요'], fulfill: fakeSavedReview({ photoMs: { order: 400 }, draftHangs: true, draftNeeds: SWAPPED, readsAfter: Array(5).fill('error') }), requestCount: ONE_DRAFT_REQUEST,
        actions: [
          { css: OPEN_VLOG }, { wait: 800 }, { clock: 0 }, ...SWAP_PHOTOS, ...PRESS(DRAFT_BUTTON), { wait: 800 }, WATCH_DRAFT_BUTTON, { clock: 30000 }, { clock: 2000 }, { clock: 4000 }, { clock: 8000 }, ...UNREAD, { focusedOn: DRAFT_BUTTON },
          ...PRESS(DRAFT_BUTTON), { wait: 500 }, ...UNREAD, { focusedOn: DRAFT_BUTTON }, ...PRESS(DRAFT_BUTTON), ...DRAFT_STARTED, { heard: ['다시 확인', '확인 중…', '다시 확인', '확인 중…', '초안 만드는 중…'] }, TILE_IS(1, 'vlog-b.png'),
        ],
      },
      {
        name: 'vlog-draft-return-read-hangs', only: 'mobile', seed: 'yuunnmy-vlog', fulfill: fakeSavedReview({ photoMs: { order: 400 }, startMs: 4000, draftNeeds: SWAPPED, readsAfter: ['hang'] }),
        actions: [...PRESS_AND_RETURN, { clock: 0 }, { wait: 4000 }, { clock: 29000 }, DRAFT_ASKING, { clock: 1500 }, { clock: 2000 }, ...DRAFT_STARTED, { heard: ['초안 만드는 중…'] }, TILE_IS(1, 'vlog-b.png')],
      },
      {
        name: 'vlog-draft-no-answer', only: 'mobile', seed: 'yuunnmy-vlog', fulfill: fakeSavedReview({ photoMs: { order: 400 }, draftHangs: true, draftNeeds: SWAPPED }), requestCount: ONE_DRAFT_REQUEST,
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, { clock: 0 }, ...SWAP_PHOTOS, ...PRESS(DRAFT_BUTTON), { wait: 800 }, { clock: 29900 }, DRAFT_ASKING, { clock: 100 }, ...DRAFT_STARTED, PHOTO_LOCKED],
      },
      {
        name: 'vlog-draft-no-answer-idle', only: 'mobile', seed: 'yuunnmy-vlog', noText: ['만드는 중이에요'], fulfill: fakeSavedReview({ draftHangs: true }), requestCount: ONE_DRAFT_REQUEST,
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, { clock: 0 }, ...PRESS(DRAFT_BUTTON), { wait: 300 }, SEEN(STARTING_LOCK), { clock: 30000 }, SEEN(BAR_WARNING('초안을 시작하지 못했어요. 다시 눌러 주세요.')), BUTTON_SAYS('초안 만들기'), PHOTOS_FREE, { focusedOn: DRAFT_BUTTON }],
      },
      /* 돌아온 화면도 떠난 화면의 초안 요청이 어떻게 끝났는지 안다 */
      {
        name: 'vlog-draft-return-conflict', only: 'mobile', seed: 'yuunnmy-vlog', noText: ['이미 만들고 있어요'], fulfill: fakeSavedReview({ photoMs: { order: 400 }, startMs: 4000, refusal: { status: 409, code: 'REVIEW017', started: true } }),
        actions: [...PRESS_AND_RETURN, { wait: 3000 }, ...DRAFT_STARTED, { heard: ['초안 만드는 중…'] }],
      },
      {
        name: 'vlog-draft-return-refused', only: 'mobile', seed: 'yuunnmy-vlog', noText: ['만드는 중이에요'], fulfill: fakeSavedReview({ photoMs: { order: 400 }, startMs: 4000, refusal: { status: 409, code: 'REVIEW016' } }),
        actions: [...PRESS_AND_RETURN, { wait: 3000 }, BAR_WARNING('관리자가 말투 가이드를 승인해야 초안을 만들 수 있어요.'), { heard: ['초안 만들기'] }, PHOTOS_FREE],
      },
      /* 앞 화면의 초안 요청이 끝나기 전에 읽은 옛 답이, 끝난 뒤에 읽은 답보다 늦게 온다. 앞 화면의 요청을 차례로 치지 않으면 "만드는 중"이 풀린다 */
      {
        name: 'vlog-draft-return-old-read', only: 'mobile', seed: 'yuunnmy-vlog', fulfill: fakeSavedReview({ photoMs: { order: 3000 }, draftNeeds: SWAPPED, startMs: 500, oldReadMs: 1500 }),
        actions: [...PRESS_AND_RETURN, { css: '#drafting-reason', shown: true }, { wait: 2500 }, { heard: ['초안 만드는 중…'] }, TILE_IS(1, 'vlog-b.png')],
      },
      /* 초안 요청이 거절됐을 때, 요청하는 동안 버린 읽기를 다시 읽지 않으면 사진이 옛 순서로 남는다. 요청이 끝난 뒤에 버린 것은 vlog-draft-order-return-refused 가 본다 */
      {
        name: 'vlog-draft-refused-reread', only: 'mobile', seed: 'yuunnmy-vlog', fulfill: fakeSavedReview({ photoMs: { order: 4000 }, startMs: 1000, refusal: { status: 409, code: 'REVIEW016' } }),
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, ...SWAP_PHOTOS, { click: '← 내 리뷰' }, { css: OPEN_VLOG }, { wait: 800 }, { css: DRAFT_BUTTON }, DRAFT_ASKING, { wait: 3000 }, BAR_WARNING('관리자가 말투 가이드를'), TILE_IS(1, 'vlog-b.png')],
      },
      /*
       * 저장이나 새 리뷰 만들기의 답이 30초를 넘으면 다시 보내지 않고 서버를 읽는다. 저장돼 있으면 그대로 잇고, 아직 없으면 단추를 "다시 확인"으로 둔다.
       * 단추를 풀면 요청이 둘이 되어 requestCount 가 떨어진다
       */
      {
        name: 'vlog-new-no-answer', only: 'mobile', seed: 'yuunnmy-vlog', fulfill: fakeLateCreate({ answers: false }), requestCount: ONE_REVIEW_MADE,
        actions: [...NEW_VLOG, ...VLOG_BASICS, LATE_PHOTO, { clock: 0 }, { click: '저장' }, { wait: 300 }, { clock: 29000 }, SAVE_BLOCKED, { clock: 1000 }, { wait: 500 }, SEEN({ css: 'h1:text-is("지어낸 새 vlog 주제")' }), SEEN({ css: 'text=1/200장' })],
      },
      {
        name: 'vlog-new-lands-late', only: 'mobile', seed: 'yuunnmy-vlog', fulfill: fakeLateCreate({ landMs: 6000 }), requestCount: ONE_REVIEW_MADE,
        actions: [
          ...NEW_VLOG, ...VLOG_BASICS, TWO_PHOTOS, { clock: 0 }, { click: '초안 만들기' }, { wait: 300 }, { clock: 31000 }, SEEN(BAR_WARNING('저장됐는지 아직 몰라요.')), BUTTON_SAYS('다시 확인'), SAVE_BLOCKED,
          ...PRESS(DRAFT_BUTTON), { wait: 300 }, BUTTON_SAYS('다시 확인'), { wait: 6000 }, SEEN({ css: 'text=2/200장' }), ...DRAFT_STARTED,
        ],
      },
      /*
       * 새 리뷰의 사진과 초안(T-128l). 초안은 사진이 모두 올라간 뒤 한 번만 요청하고, 사진 수는 서버가 판단한다.
       * 첫 장이 올라간 순간 화면의 사진 목록은 아직 비어 있을 수 있어, 화면이 세면 한 장만 넣은 새 리뷰의 초안이 시작되지 않는다
       */
      {
        name: 'vlog-new-draft-one-photo', only: 'mobile', seed: 'yuunnmy-vlog', noText: ['사진을 한 장 이상'], fulfill: fakeLateCreate(), requestCount: ONE_DRAFT_REQUEST,
        actions: [...NEW_VLOG, ...VLOG_BASICS, LATE_PHOTO, { click: '초안 만들기' }, SEEN({ css: 'text=1/200장' }), ...DRAFT_STARTED],
      },
      {
        name: 'vlog-new-draft-uploading', only: 'mobile', seed: 'yuunnmy-vlog', noText: ['사진을 한 장 이상'], fulfill: fakeLateCreate({ uploadMs: 1200, needPhotos: 3 }), requestCount: ONE_DRAFT_REQUEST,
        actions: [
          ...NEW_VLOG, ...VLOG_BASICS, PHOTOS_NAMED('late-a.png', 'late-b.png', 'late-c.png'), { click: '저장' }, SEEN({ css: '.photo-uploading' }), { click: '초안 만들기' }, BAR_SAYS('사진을 다 올리면 초안을 만들어요.'),
          SEEN({ css: '.photo-tile:nth-child(3):not(.photo-pending)' }), ...DRAFT_STARTED,
        ],
      },
      {
        name: 'vlog-new-draft-upload-fails', only: 'mobile', seed: 'yuunnmy-vlog', noText: ['만드는 중이에요'], fulfill: fakeLateCreate({ uploadFails: true }), requestCount: { ...ONE_DRAFT_REQUEST, count: 0 },
        actions: [...NEW_VLOG, ...VLOG_BASICS, LATE_PHOTO, { click: '초안 만들기' }, SEEN(BAR_WARNING('올리지 못한 사진이 1장 있어 초안을 만들지 않았어요.'))],
      },
      {
        name: 'vlog-new-draft-no-photo', only: 'mobile', seed: 'yuunnmy-vlog', noText: ['만드는 중이에요'], fulfill: fakeLateCreate(), requestCount: NO_DRAFT_REQUEST, actions: NO_PHOTO_DRAFT,
      },
      /* 사진이 없으면 요청하지 않으므로 서버가 늦거나 끊기거나 다른 까닭으로 거절할 때도 같은 안내가 보인다(T-128n) */
      ...Object.entries({
        hangs: () => undefined, cut: (route) => route.abort('connectionreset'), 'no-llm': (route, refuse) => refuse(route, 503, 'LLM002'),
      }).map(([name, draft]) => ({
        name: `vlog-new-draft-no-photo-${name}`, only: 'mobile', seed: 'yuunnmy-vlog', noText: ['만드는 중이에요'], fulfill: fakeLateCreate({ draft }), requestCount: NO_DRAFT_REQUEST, actions: NO_PHOTO_DRAFT,
      })),
      /* 올린 사진을 모두 지워도 같다 */
      {
        name: 'vlog-draft-photos-deleted', only: 'mobile', seed: 'yuunnmy-vlog', noText: ['만드는 중이에요'], fulfill: fakeSavedReview(), requestCount: NO_DRAFT_REQUEST,
        actions: [
          { css: OPEN_VLOG }, { wait: 800 }, ...DELETE_FIRST_PHOTO, SEEN({ css: 'text=1/200장' }), { wait: 500 }, ...DELETE_FIRST_PHOTO, SEEN({ css: 'text=0/200장' }),
          { click: '초안 만들기' }, SEEN(BAR_WARNING(NO_PHOTO_LINE)), BUTTON_SAYS('초안 만들기'),
        ],
      },
      /*
       * 만들기의 답이 끊긴 뒤 다시 누른다(T-128n). 같은 요청 키로 보내 이미 만든 리뷰를 받는다. 사진은 한 번씩만 올라가고(needPhotos 와 꼭 같아야 초안이 시작된다),
       * 그사이 고친 제목은 한 번 저장된 뒤에 초안이 시작된다. 저장이 실패하면 시작하지 않는다
       */
      {
        name: 'vlog-new-again', only: 'mobile', seed: 'yuunnmy-vlog', fulfill: fakeLateCreate({ lost: true, needPhotos: 2 }), requestCount: { ...ONE_SAVE, count: 0 },
        actions: [...CREATE_LOST, { click: '초안 만들기' }, SEEN({ css: 'text=2/200장' }), ...DRAFT_STARTED, ...ONE_IN_LIST('지어낸 새 vlog 주제')],
      },
      {
        name: 'vlog-new-again-edited', only: 'mobile', seed: 'yuunnmy-vlog', fulfill: fakeLateCreate({ lost: true, needPhotos: 2, needSaved: { storeName: '지어낸 고친 주제' } }), requestCount: ONE_SAVE,
        actions: [...CREATE_LOST, EDIT_TOPIC, { click: '초안 만들기' }, SEEN({ css: 'h1:text-is("지어낸 고친 주제")' }), SEEN({ css: 'text=2/200장' }), ...DRAFT_STARTED, ...ONE_IN_LIST('지어낸 고친 주제')],
      },
      {
        name: 'vlog-new-again-save', only: 'mobile', seed: 'yuunnmy-vlog', noText: ['만드는 중이에요'], fulfill: fakeLateCreate({ lost: true }), requestCount: ONE_SAVE,
        actions: [...CREATE_LOST, EDIT_TOPIC, { click: '저장' }, SEEN({ css: 'h1:text-is("지어낸 고친 주제")' }), BAR_SAYS('저장했어요.'), SEEN({ css: 'text=2/200장' })],
      },
      {
        name: 'vlog-new-again-save-fails', only: 'mobile', seed: 'yuunnmy-vlog', noText: ['만드는 중이에요'], fulfill: fakeLateCreate({ lost: true, saveFails: true }), requestCount: NO_DRAFT_REQUEST,
        actions: [
          ...CREATE_LOST, EDIT_TOPIC, { click: '초안 만들기' }, SEEN({ css: 'h1:text-is("지어낸 새 vlog 주제")' }), SEEN({ css: '.action-bar .notice-warning' }), SEEN({ css: 'text=2/200장' }),
          { wait: 1000 }, BUTTON_SAYS('초안 만들기'), { valueIs: ['input[required]', '지어낸 고친 주제'] },
        ],
      },
      {
        name: 'vlog-save-no-answer', only: 'mobile', seed: 'yuunnmy-vlog', noText: ['서버의 답이'], fulfill: fakeSavedReview({ saveHangs: true }), requestCount: ONE_SAVE,
        actions: [...SAVE_THEN_30S, BAR_SAYS('저장했어요.'), { click: '저장' }, BAR_SAYS('바뀐 것이 없어요.'), { valueIs: [FIRST_POINT, '지어낸 보낸 일'] }],
      },
      {
        name: 'vlog-save-unread', only: 'mobile', seed: 'yuunnmy-vlog', noText: ['읽지 못했어요'], fulfill: fakeSavedReview({ saveHangs: true, readsAfter: Array(4).fill('error') }), requestCount: ONE_SAVE,
        actions: [...SAVE_THEN_30S, { clock: 2000 }, { clock: 4000 }, { clock: 8000 }, ...UNREAD, SAVE_BLOCKED, ...PRESS(DRAFT_BUTTON), { wait: 500 }, BAR_SAYS('저장했어요.'), BUTTON_SAYS('초안 만들기')],
      },
      /* 막힌 단추의 까닭과, 기다림이 1초가 되면 보이는 글 */
      {
        name: 'vlog-draft-asking-slow', only: 'mobile', seed: 'yuunnmy-vlog', expectText: '요청하는 중이에요.', fulfill: fakeSavedReview({ draftHangs: true }),
        actions: [
          { css: OPEN_VLOG }, { wait: 800 }, { clock: 0 }, ...PRESS(DRAFT_BUTTON), { wait: 300 }, { focusedOn: DRAFT_BUTTON }, DRAFT_BLOCKED_WHY('초안을 요청하는 중이라 지금은 누를 수 없어요.'), { watch: BAR_STATUS },
          { clock: 600 }, { heard: [] }, { clock: 400 }, { heard: ['요청하는 중이에요. 잠시만 기다려 주세요.'] },
        ],
      },
      {
        name: 'vlog-draft-fails-big-text', only: 'mobile', width: 320, seed: 'yuunnmy-vlog', fulfill: [YUUNNMY_BIG_TEXT, ...fakeSavedReview({ photoMs: { order: 500 }, refusedPhotos: ['order'] })],
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, ...SWAP_PHOTOS, ...PRESS(DRAFT_BUTTON), PHOTOS_NOT_SAVED, BAR_NOTICE_DOUBLED, FIELDS_DOUBLED, BAR_FLOWS, { fitsWidth: true }],
      },
      { name: 'vlog-big-text-360', only: 'mobile', width: 360, seed: 'yuunnmy-vlog', fulfill: [YUUNNMY_BIG_TEXT], actions: [{ css: OPEN_VLOG }, { wait: 800 }, FIELDS_DOUBLED, BAR_FLOWS, { fitsWidth: true }] },
      { name: 'review-big-text', only: 'mobile', seed: 'yuunnmy-photo-menu', fulfill: [YUUNNMY_BIG_TEXT], actions: [{ click: '가상 짬뽕집' }, { wait: 800 }, FIELDS_DOUBLED, BAR_FLOWS, { fitsWidth: true }] },
      { name: 'list-big-text', only: 'mobile', width: 320, expectText: '2번째 리뷰', fulfill: [YUUNNMY_BIG_TEXT, ...SAME_STORE_FULFILL], actions: [{ css: '.page-head .btn[data-font="32px"]', shown: true }, { fitsWidth: true }] },
      /* 저장하는 동안 "저장"이 포커스를 지키고 까닭을 읽어 준다 */
      {
        name: 'vlog-save-keeps-focus', only: 'mobile', seed: 'yuunnmy-vlog', fulfill: slowSave(), requestCount: ONE_SAVE,
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, { fill: [FIRST_POINT, '지어낸 보낸 일'] }, ...PRESS(SAVE_BUTTON), SAVE_BLOCKED, { focusedOn: SAVE_BUTTON }, { press: 'Enter' }, SEEN(BAR_SAYS('저장했어요.')), { focusedOn: `${SAVE_BUTTON}:not([aria-disabled])` }],
      },
      {
        name: 'draft-revise-use-late', seed: 'yuunnmy-photo-menu', expectText: '초안 만드는 중이에요.', fulfill: [...draftFulfill(FAKE_DRAFT_PHOTO_PLAN), ...fakeSavedReview({ start: withAnalysis, photoMs: { use: 3500 }, draftNeeds: USED })],
        actions: [...USE_THEN_REVISE, ...REVISE_ASKING, { wait: 3000 }, { valueIs: ['textarea.feedback-input', ''] }],
      },
      {
        name: 'draft-revise-use-fails', seed: 'yuunnmy-photo-menu', expectText: '사진 배치를 확인한 뒤 "의견대로 다시 쓰기"를 다시 눌러 주세요.', noText: ['초안 만드는 중이에요.'],
        fulfill: [...draftFulfill(FAKE_DRAFT_PHOTO_PLAN), ...fakeSavedReview({ start: withAnalysis, photoMs: { use: 2000 }, refusedPhotos: ['use'] })],
        actions: [...USE_THEN_REVISE, REVISE_WARNING('사진에서 바꾼 것을 저장하지 못해 의견을 보내지 않았어요.'), { valueIs: ['textarea.feedback-input', '지어낸 의견'] }, { selected: [USE_SELECT, '자동'] }],
      },
      {
        name: 'draft-revise-use-stuck', only: 'mobile', seed: 'yuunnmy-photo-menu', expectText: '초안 만드는 중이에요.', noText: ['아직 저장하고 있어요'],
        fulfill: [...draftFulfill(FAKE_DRAFT_PHOTO_PLAN), ...fakeSavedReview({ start: withAnalysis, photoMs: { use: 13500 }, draftNeeds: USED })],
        actions: [...USE_THEN_REVISE, { wait: 9000 }, ...REVISE_ASKING, { wait: 1000 }, REVISE_WARNING('사진에서 바꾼 것을 아직 저장하고 있어요.'), { valueIs: ['textarea.feedback-input', '지어낸 의견'] }, ...PRESS('.feedback-card button[type="submit"]'), { wait: 3000 }],
      },
      {
        name: 'draft-revise-leave', only: 'mobile', seed: 'yuunnmy-photo-menu', noText: ['초안 만드는 중이에요.'], noRequest: /\/revise$/,
        fulfill: [...draftFulfill(FAKE_DRAFT_PHOTO_PLAN), ...fakeSavedReview({ start: withAnalysis, photoMs: { use: 3000 } })],
        actions: [...USE_THEN_REVISE, ...REVISE_ASKING, { css: '.back-link' }, { wait: 3000 }, { click: '1번째 초안' }, { wait: 800 }, { valueIs: ['textarea.feedback-input', '지어낸 의견'] }],
      },
      /* 남은 글을 되돌리면 안내를 거두고, 그 뒤에 또 고쳐도 다시 보이지 않는다 */
      {
        name: 'vlog-save-late-undone', only: 'mobile', seed: 'yuunnmy-vlog', noText: ['저장하는 동안 고친'], fulfill: fakeSavedReview({ saveMs: 1500 }),
        actions: [
          { css: OPEN_VLOG }, { wait: 800 }, { fill: [FIRST_POINT, '지어낸 보낸 일'] }, { click: '저장' }, { fill: [EXTRA_REQUEST, '지어낸 늦은 부탁'] }, BAR_SAYS(LEFT_SAVING),
          { fill: [EXTRA_REQUEST, ''] }, { wait: 300 }, { fill: [EXTRA_REQUEST, '지어낸 다시 적은 부탁'] }, { wait: 300 },
        ],
      },
      /* 또 남아 같은 안내가 나올 때도 저장을 시작하며 비웠다가 넣어 다시 읽힌다 */
      {
        name: 'vlog-save-late-twice', only: 'mobile', seed: 'yuunnmy-vlog', expectText: LEFT_SAVING, fulfill: fakeSavedReview({ saveMs: 1500 }),
        actions: [
          { css: OPEN_VLOG }, { wait: 800 }, { fill: [FIRST_POINT, '지어낸 보낸 일'] }, { click: '저장' }, { fill: [EXTRA_REQUEST, '지어낸 늦은 부탁'] }, BAR_SAYS(LEFT_SAVING), { watch: '.action-bar [role="status"]' },
          { click: '저장' }, { fill: [EXTRA_REQUEST, '지어낸 더 늦은 부탁'] }, { wait: 1500 }, BAR_SAYS(LEFT_SAVING), { heard: ['', LEFT_SAVING] },
        ],
      },
      /* 글 종류를 바꿔 저장하면 서버가 사진 분석을 지우므로 다시 읽어 맞춘다 */
      {
        name: 'review-type-photos', only: 'mobile', seed: 'yuunnmy-photo-menu', noText: ['사진 분석 완료'], fulfill: fakeSavedReview({ start: withAnalysis }),
        actions: [
          { click: '가상 짬뽕집' }, { wait: 800 }, { css: '#analyze-status:has-text("사진 분석 완료 2장")' }, { css: TYPE_RADIO('vlog') }, { click: '저장' }, BAR_SAYS('저장했어요.'),
          { css: '#analyze-status:has-text("AI가 사진마다")' },
        ],
      },
      /* 협찬을 바꾼 저장의 답을 잃은 뒤 처음 사이트로 되돌리면 그 사이트가 저장되고 초안에 들어간다 */
      {
        name: 'review-lost-sponsor', only: 'mobile', seed: 'yuunnmy-photo-menu', fulfill: [...TEMPLATE_CHOICES_FULFILL, ...lostSponsor()],
        actions: [
          { click: '가상 짬뽕집' }, { wait: 800 }, { select: [SPONSOR_SELECT, '협찬 없음'] }, ...SAVE_LOST, { select: [SPONSOR_SELECT, '지어낸 체험단'] }, { click: '초안 만들기' }, ...DRAFT_STARTED,
        ],
      },
      {
        name: 'vlog-lost-sponsor', only: 'mobile', seed: 'yuunnmy-vlog', fulfill: [...TEMPLATE_CHOICES_FULFILL, ...lostSponsor()],
        actions: [
          { css: OPEN_VLOG }, { wait: 800 }, { css: '.fold-card summary:has-text("협찬 코드")' }, { select: [SPONSOR_SELECT, '직접 붙여 넣기'] },
          { fill: ['textarea.sponsor-code-input', '<a href="https://sponsor.example.test/fake-sponsor-code/other">가</a>'] }, ...SAVE_LOST, { select: [SPONSOR_SELECT, '지어낸 체험단'] }, { click: '초안 만들기' }, ...DRAFT_STARTED,
        ],
      },
      /* 거절된 저장과 같은 값을 다른 탭이 저장했으면 겹침이라 한 번 멈춘다 */
      {
        name: 'vlog-refused-clash', only: 'mobile', seed: 'yuunnmy-vlog', noText: [CLASH_LINE], fulfill: fakeSavedReview({ refusedSaves: [1], theirs: { extraRequest: '지어낸 첫 부탁' } }),
        actions: [
          ...LOST_THEN_REREAD, CLASH_NOTICE('추가 요청'), { click: '저장' }, BAR_WARNING('아직 저장하지 않았어요. 위쪽 안내를 보고 다시 눌러 주세요.'), { click: '저장' }, BAR_SAYS('저장했어요.'),
          { valueIs: [EXTRA_REQUEST, '지어낸 둘째 부탁'] },
        ],
      },
      /* 새 글을 만드는 동안 고쳤으면 넘어간 화면에서도 초안을 시작하지 않는다. 만들기는 실제 서비스로 보내고 답만 늦춘다 */
      {
        name: 'vlog-new-draft-late', only: 'mobile', seed: 'yuunnmy-vlog', expectText: HELD_ACTION, noText: ['만드는 중이에요'],
        fulfill: [
          { match: /\/api\/v1\/yuunnmy\/review\/reviews$/, method: 'POST', respond: async (route) => { const { res, json } = await reviewJson(route); await new Promise((r) => { setTimeout(r, 1500); }); return route.fulfill({ response: res, json }); } },
          { match: /\/reviews\/[^/]+\/drafts$/, method: 'POST', status: 500, problem: { code: 'COMMON500', detail: '지어낸 실패' } },
        ],
        actions: [...NEW_VLOG, ...VLOG_BASICS, LATE_PHOTO, { click: '초안 만들기' }, { fill: [EXTRA_REQUEST, '지어낸 늦은 부탁'] }, { wait: 3000 }, { css: 'text=1/200장' }, BAR_SAYS(HELD_SAVING), { valueIs: [EXTRA_REQUEST, '지어낸 늦은 부탁'] }],
      },
      /* 답만 잃은 저장(T-128i): 자기가 저장한 값은 겹침이 아니고 마지막 값이 저장된다. 다른 탭도 바꾸었으면 겹침이다 */
      {
        name: 'vlog-lost-answer', only: 'mobile', seed: 'yuunnmy-vlog', noText: [CLASH_LINE, '아직 저장하지 않았어요'], fulfill: fakeSavedReview({ lostSaves: 1 }),
        actions: [
          ...LOST_THEN_REREAD, { click: '저장' }, BAR_SAYS('저장했어요.'), { click: '← 내 리뷰' }, { wait: 500 }, { css: OPEN_VLOG }, { wait: 800 }, { valueIs: [EXTRA_REQUEST, '지어낸 둘째 부탁'] },
        ],
      },
      { name: 'vlog-lost-answer-clash', only: 'mobile', seed: 'yuunnmy-vlog', fulfill: fakeSavedReview({ lostSaves: 1, theirs: { extraRequest: '지어낸 다른 탭의 부탁' } }), actions: [...LOST_THEN_REREAD, CLASH_NOTICE('추가 요청')] },
      /* 찍은 시각을 모르는 사진에만 표시하고 놓이는 자리를 말한다(T-128f). 맛집 리뷰에는 없다. 시각은 지어낸 값 */
      {
        name: 'vlog-photo-time-mixed', width: 360, seed: 'yuunnmy-vlog', expectText: '찍은 시각이 없는 사진은 이야기에 맞는 자리에 놓아요. 언제 찍었는지 "그날 있었던 일"에 적으면 더 잘 맞아요.',
        fulfill: fakeSavedReview({ start: (r) => r.photos.forEach((p, i) => Object.assign(p, { takenAt: i === 0 ? '2026-05-17T18:00:00' : null })) }),
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, { css: '.photo-tile:nth-child(2) .photo-no-time:text-is("찍은 시각 없음")' }],
      },
      {
        name: 'vlog-photo-time-none', width: 360, seed: 'yuunnmy-vlog', expectText: '찍은 시각이 없어 올린 순서대로 들어가요. 순서를 바꿀 수 있어요.',
        fulfill: fakeSavedReview({ start: (r) => r.photos.forEach((p) => Object.assign(p, { takenAt: null })) }),
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, { css: '.photo-tile:nth-child(1) .photo-no-time' }, { css: '.photo-tile:nth-child(2) .photo-no-time' }],
      },
      {
        name: 'vlog-photo-time-all', only: 'mobile', width: 360, seed: 'yuunnmy-vlog', expectText: '초안에는 찍은 시각 순서로 들어가요.', noText: ['찍은 시각이 없', '찍은 시각 없음', '여기서 바꾼 순서'],
        fulfill: fakeSavedReview({ start: (r) => r.photos.forEach((p) => Object.assign(p, { takenAt: '2026-05-17T18:00:00' })) }),
        actions: [{ css: OPEN_VLOG }, { wait: 800 }],
      },
      {
        name: 'review-photo-time', only: 'mobile', width: 360, seed: 'yuunnmy-photo-menu', expectText: '사진을 길게 눌러 끌면 순서가 바뀌어요.', noText: ['찍은 시각', '찍은 시간'],
        fulfill: fakeSavedReview({ start: (r) => r.photos.forEach((p) => Object.assign(p, { takenAt: null })) }),
        actions: [{ click: '가상 짬뽕집' }, { wait: 800 }],
      },
      /* 저장하는 동안 바꾼 사진은 저장 답 뒤에도 그대로다(T-128i). 저장 답에는 바꾸기 전의 사진 목록이 들어 있다 */
      {
        name: 'vlog-save-photos', only: 'mobile', seed: 'yuunnmy-vlog', expectText: '3/200장', fulfill: fakeSavedReview({ saveMs: 3000 }),
        actions: [
          { css: OPEN_VLOG }, { wait: 800 }, { fill: [FIRST_POINT, '지어낸 보낸 일'] }, { click: '저장' }, LATE_PHOTO, { fill: ['input[aria-label="1번째 사진 캡션"]', '지어낸 늦은 캡션'] }, { press: 'Tab' }, { wait: 3000 },
          BAR_SAYS('저장했어요.'), { valueIs: ['input[aria-label="1번째 사진 캡션"]', '지어낸 늦은 캡션'] },
        ],
      },
      {
        name: 'review-save-photo-menu', only: 'mobile', seed: 'yuunnmy-photo-menu', fulfill: fakeSavedReview({ saveMs: 1500 }),
        actions: [
          { click: '가상 짬뽕집' }, { wait: 800 }, { fill: [EXTRA_REQUEST, '지어낸 부탁'] }, { click: '저장' }, { select: ['select[aria-label="2번째 사진 메뉴"]', '지어낸 짬뽕'] }, { wait: 1200 },
          BAR_SAYS('저장했어요.'), { selected: ['select[aria-label="2번째 사진 메뉴"]', '지어낸 짬뽕'] },
        ],
      },
      /* 저장과 엇갈려 버린 읽기는 다시 읽는다(T-128i). 앞은 저장하는 동안 읽은 것, 뒤는 저장보다 먼저 나가 저장 뒤에 온 것이다 */
      {
        name: 'vlog-save-photo-delete', only: 'mobile', seed: 'yuunnmy-vlog', expectText: '1/200장', fulfill: fakeSavedReview({ saveMs: 2500 }),
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, { fill: [FIRST_POINT, '지어낸 보낸 일'] }, { click: '저장' }, ...DELETE_FIRST_PHOTO, { wait: 2500 }, BAR_SAYS('저장했어요.')],
      },
      {
        name: 'vlog-save-late-read', only: 'mobile', seed: 'yuunnmy-vlog', expectText: '1/200장', fulfill: fakeSavedReview({ slowRead: 2500 }),
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, { fill: [FIRST_POINT, '지어낸 보낸 일'] }, ...DELETE_FIRST_PHOTO, { click: '저장' }, BAR_SAYS('저장했어요.'), { wait: 2500 }],
      },
      /* 그사이 초안이 생겼으면 종류가 vlog로 굳고, 막대는 장소가 아니라 초안을 까닭으로 든다 */
      {
        name: 'vlog-draft-elsewhere', only: 'mobile', seed: 'yuunnmy-vlog', expectText: '글 종류: vlog', noText: ['장소 칸의 안내', '바꿀 수 없어요. vlog인 채로'],
        fulfill: [...vlogChangedElsewhere({ after: (review) => ({ ...review, status: 'DRAFTED', latestDraftVersion: 1 }) }), { match: /\/reviews\/[^/]+\/drafts$/, method: 'GET', data: [] }],
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, ...VLOG_TO_REVIEW, { click: '저장' }, { wait: 800 }, BAR_WARNING('다른 곳에서 초안이 생겨 글 종류를 바꿀 수 없어요.')],
      },
      /* 저장하면 버려지는 곳을 장소 칸 아래에 알린다. 한 곳뿐이면 없다(T-128c) */
      { name: 'vlog-review-drops', expectText: 'vlog에 적은 다른 장소 2곳은 맛집 리뷰로 저장하면 사라져요.', fulfill: PLACES_FULFILL, actions: VLOG_THREE_TO_REVIEW },
      { name: 'vlog-review-one-place', only: 'mobile', noText: [DROPPED_LINE], fulfill: PLACES_FULFILL, actions: [{ click: '새 리뷰' }, { wait: 400 }, { fill: ['input[required]', '지어낸 국수집'] }, ...STORE_PLACE, { css: '.place-card' }] },
      /* 바뀐 것이 없거나 저장이 실패하면 세 곳이 그대로고, 저장되면 한 곳이다(실제 서비스, 첫 PATCH만 실패) */
      { name: 'vlog-review-drop-save', only: 'mobile', seed: 'yuunnmy-vlog', expectText: '1/10곳', fulfill: [...FIRST_SAVE_FAILS, ...PLACES_FULFILL], actions: REVIEW_DROP_SAVE },
      /* 올라온 곳이 아직 이름을 적는 중이어도 지울 수 있다 */
      {
        name: 'vlog-remove-text-head', only: 'mobile', expectText: '0/10곳', noText: ['vlog에 적은 다음 장소예요.', '번째 장소'], fulfill: PLACES_FULFILL,
        actions: [...NEW_VLOG, ...ADD_PLACE(1, '가상 책방'), { press: 'Enter' }, { wait: 200 }, ...ADD_PLACE(2, '가상 카페'), { css: TYPE_RADIO('맛집 리뷰') }, { wait: 200 },
          ...REMOVE_HEAD, { focusedOn: '.place-picker button:text-is("지우기")' }, ...REMOVE_HEAD, { css: TYPE_RADIO('vlog') }, { wait: 200 }],
      },
      {
        name: 'vlog-remove-all', only: 'mobile', expectText: '0/10곳', noText: ['vlog에 적은 다음 장소예요.', '번째 장소'], fulfill: PLACES_FULFILL,
        actions: [...VLOG_THREE_TO_REVIEW, ...REMOVE_HEAD, { css: TYPE_RADIO('vlog') }, { wait: 200 }, { css: TYPE_RADIO('맛집 리뷰') }, { wait: 200 }, { css: '.place-card:has-text("가상 카페")' },
          ...REMOVE_HEAD, ...REMOVE_HEAD, { css: TYPE_RADIO('vlog') }, { wait: 200 }],
      },
      /* 바르게 채운 칸의 오류만 바로 사라진다 */
      { name: 'vlog-error-clears', only: 'mobile', noText: ['주제를 적어 주세요.'], expectText: '그날 있었던 일을 한 줄 이상 적어 주세요.', actions: [...NEW_VLOG, { click: '저장' }, { wait: 300 }, { fill: ['input[required]', VLOG_TOPIC] }, { wait: 200 }] },
      { name: 'vlog-no-topic', only: 'mobile', expectText: '그날 있었던 일을 한 줄 이상 적어 주세요.', noText: ['시킨 메뉴를 한 줄 이상 적어 주세요.', '포인트'], noRequest: /\/reviews\/[^/]+$/, actions: [...NEW_VLOG, { click: '저장' }, { wait: 300 }, { focusedOn: 'input[required]' }, { css: '.field-error:has-text("주제를 적어 주세요.")' }] },
      /* 만들기(실제 서비스): 장소 없음, 한 곳, 세 곳. 만들면 그 글의 화면으로 간다 */
      { name: 'vlog-create-0', only: 'mobile', seed: 'yuunnmy-vlog', expectText: '리뷰 지우기', noText: ['번째 장소'], actions: [...NEW_VLOG, ...VLOG_BASICS, { click: '저장' }, { wait: 1200 }] },
      {
        name: 'vlog-create-1', only: 'mobile', seed: 'yuunnmy-vlog', expectText: '리뷰 지우기', noText: ['2번째 장소', '이 이름으로 넣기'], fulfill: PLACES_FULFILL,
        actions: [...NEW_VLOG, ...VLOG_BASICS, ...ADD_PLACE(1, '가상 책방'), { click: '+ 장소 더하기' }, { wait: 200 }, { fill: [inPlace(2, 'input[id$="place-query-input"]'), '지어낸 카페'] },
          { click: '저장' }, { wait: 1200 }, { css: '.place-card' }, PLACE_NOTICE(UNPICKED_LINE)],
      },
      {
        name: 'vlog-create-3', only: 'mobile', seed: 'yuunnmy-vlog', expectText: '리뷰 지우기', noText: ['이 이름으로 넣기'], fulfill: PLACES_FULFILL,
        actions: [...NEW_VLOG, ...VLOG_BASICS, ...ADD_PLACE(1, '가상 책방'), ...ADD_PLACE(2, '가상 카페'), ...ADD_PLACE(3, '가상 공원'),
          { click: '저장' }, { wait: 1200 }, { css: inPlace(3, '.place-card') }],
      },
      /* 저장된 장소가 둘이면 하나를 지우고 바로 맛집 리뷰로 바꿀 수 없다(409 REVIEW047, 실제 서비스). 안내대로 vlog인 채 저장한 뒤 바꾸면 된다 */
      {
        name: 'vlog-to-review-refused', only: 'mobile', seed: 'yuunnmy-vlog', expectText: 'vlog인 채로 장소를 한 곳으로 줄여 저장한 뒤 바꿔 주세요.', noText: [DROPPED_LINE], fulfill: PLACES_FULFILL, actions: VLOG_REFUSED,
      },
      {
        name: 'vlog-to-review', only: 'mobile', seed: 'yuunnmy-vlog', expectText: '저장했어요.', noText: ['간 곳 (선택)', '바꿀 수 없어요'], fulfill: PLACES_FULFILL,
        actions: [...VLOG_REFUSED, { css: TYPE_RADIO('vlog') }, { wait: 200 }, { click: '저장' }, { wait: 800 }, { css: '.saved:has-text("저장했어요.")' }, { css: TYPE_RADIO('맛집 리뷰') }, { wait: 200 }, { click: '저장' }, { wait: 800 }, { css: '.place-card:has-text("가상 카페")' }],
      },
      /* 바뀐 것이 없으면 빈 장소 칸을 접고 열어 둔 이름 칸을 닫는다 */
      {
        name: 'vlog-same-folds', only: 'mobile', seed: 'yuunnmy-vlog', expectText: '3/10곳', noText: ['이 이름으로 넣기', '네이버에서 찾기', '4번째 장소'],
        actions: [{ css: OPEN_VLOG }, { wait: 800 }, { css: inPlace(2, 'button:has-text("고치기")') }, { wait: 200 }, { valueIs: [inPlace(2, PLACE_NAME), '가상 카페'] }, { click: '+ 장소 더하기' }, { wait: 200 },
          { click: '저장' }, { wait: 500 }, { css: '.saved:has-text("바뀐 것이 없어요.")' }],
      },
      /* 저장된 vlog: 목록의 표시, 간 곳 카드 셋, 메뉴가 없어 사진마다 메뉴 고르기도 없다 */
      { name: 'vlog-list', seed: 'yuunnmy-vlog', expectText: 'vlog' },
      { name: 'vlog-saved', seed: 'yuunnmy-vlog', expectText: '3/10곳', noText: ['사진마다 메뉴', 'AI가 판단'], actions: [{ css: OPEN_VLOG }, { wait: 800 }, { css: inPlace(3, '.place-card') }] },
      { name: 'vlog-tab-clear', only: 'mobile', seed: 'yuunnmy-vlog', actions: [{ css: OPEN_VLOG }, { wait: 800 }, { tabClear: '.action-bar' }] },
      /* 초안이 생긴 뒤에는 글 종류를 글로만 보인다 */
      { name: 'vlog-type-fixed', only: 'mobile', seed: 'yuunnmy-vlog', expectText: '글 종류: vlog', noText: ['맛집 리뷰'], fulfill: draftFulfill(FAKE_VLOG_DRAFT), actions: [{ css: OPEN_VLOG }, { wait: 800 }] },
      /* vlog 초안: 장소 카드 여러 개, 메뉴 관련 빈 줄 없음, 글 복사에 장소가 제자리, 지도는 하나씩 옮기고 지운다 */
      { name: 'vlog-draft', seed: 'yuunnmy-vlog', expectText: '가상 공원', noText: ['빠진 메뉴', '메뉴 모름', '읽은 메뉴', '가게를 넣어요'], fulfill: draftFulfill(FAKE_VLOG_DRAFT), actions: OPEN_VLOG_DRAFT },
      {
        name: 'vlog-draft-edit', only: 'mobile', seed: 'yuunnmy-vlog', expectText: '가상 책방', noText: ['가상 카페'], fulfill: draftFulfill(FAKE_VLOG_DRAFT),
        actions: [...OPEN_VLOG_DRAFT, { click: '고치기' }, { wait: 300 }, { css: 'button[aria-label*="(가상 카페) 블록 지우기"]' }, { wait: 200 },
          { css: 'button[aria-label^="3번째"][aria-label*="(가상 책방) 블록 아래로"]' }, { wait: 200 }, { focusedOn: 'button[aria-label^="4번째"][aria-label*="(가상 책방) 블록 아래로"]' }],
      },
      { name: 'vlog-draft-copy', only: 'mobile', seed: 'yuunnmy-vlog', expectText: '복사했어요. 네이버 글쓰기에 붙여 넣고', fulfill: draftFulfill(FAKE_VLOG_DRAFT), actions: [...OPEN_VLOG_DRAFT, { click: '글 복사' }, { wait: 300 }] },
      { name: 'photo-heic-placeholder', seed: 'yuunnmy-heic', actions: [{ click: '가상 HEIC 국수집' }, { wait: 800 }] },
    ],
  },
};

/* yuunnmy 신청을 승인해 줄 관리자. 실행마다 한 명 */
let yuunnmyAdminToken = null;
async function yuunnmyAdmin() {
  yuunnmyAdminToken ??= newUser('yuunnmy', { admin: true, enroll: false });
  return yuunnmyAdminToken;
}

async function yuunnmyEnroll(token) {
  const request = await api('POST', '/api/v1/yuunnmy/access/requests', { note: '화면 확인용 지어낸 신청이에요' }, token);
  await api('POST', `/api/v1/yuunnmy/access/admin/requests/${request.requestId}/approve`, undefined, await yuunnmyAdmin());
}

/* 데이터가 있는 화면을 만들기 위해 API로 넣는 값 */
const SEED = {
  async portfolio(token) {
    const items = [
      { portfolioName: '사내 결재 시스템 개편', techStack: 'Java, Spring Boot, React', links: [{ linkType: 'GITHUB', linkLabel: 'GitHub', linkUrl: 'https://github.com/example/a', sortOrder: 0 }] },
      { portfolioName: '아주 긴 이름을 가진 포트폴리오 항목으로 줄바꿈과 말줄임을 확인한다', techStack: 'Go, PostgreSQL, Redis, Kubernetes, TypeScript, Vite', links: [] },
      { portfolioName: '모바일 앱', techStack: 'React Native', links: [] },
    ];
    for (const p of items) await api('POST', '/api/v1/portfolios', p, token);
  },
  async 'portfolio-dated'(token) {
    await api('POST', '/api/v1/portfolios', { portfolioName: '지어낸 끝난 프로젝트', startDt: '2024-01-02', endDt: '2024-03-04', links: [] }, token);
  },
  async plan(token) {
    let calendarId = (await api('GET', '/api/v1/plan/calendars', undefined, token))?.[0]?.id;
    if (!calendarId) calendarId = (await api('POST', '/api/v1/plan/calendars', { calendarName: '개인', color: '#4f46e5' }, token)).id;
    const day = (offset, hour, title, allDay = false) => ({
      calendarId, title, startDt: kstDateTime(offset, hour), endDt: kstDateTime(offset, hour + 1), allDayYn: allDay ? 'Y' : 'N',
    });
    const events = [
      day(0, 9, '주간 회의'), day(0, 11, '점심 약속'), day(0, 13, '코드 리뷰'), day(0, 15, '운동'),
      day(1, 10, '아주 긴 제목의 일정으로 칸 안에서 어떻게 잘리는지 확인하기 위한 일정'),
      day(3, 0, '휴가', true), day(-2, 13, '병원'),
    ];
    for (const e of events) await api('POST', '/api/v1/plan/events', e, token);
  },
  /* 앨범 한 쪽(60장)보다 많은 단색 사진. 오늘부터 하루 세 장씩 거슬러 올라간다. 지우기 장면이 변형마다 두 장씩 지워도 두 쪽이 남는다 */
  async 'plan-album'(token) {
    const { id } = await api('POST', '/api/v1/plan/calendars', { calendarName: '지어낸 앨범', color: '#0ca678' }, token);
    const colors = [[232, 89, 12], [25, 113, 194], [47, 158, 68], [134, 46, 156], [240, 140, 0]];
    for (let i = 0; i < 75; i++) {
      const day = kstDateTime(-Math.floor(i / 3), 0).slice(0, 10);
      const form = new FormData();
      form.append('file', new Blob([solidPng(colors[i % colors.length], i % 2 ? 90 : 48, 60)], { type: 'image/png' }), `fake-${i}.png`);
      const res = await fetch(`${gateway}/api/v1/plan/calendars/${id}/days/${day}/photos`, {
        method: 'POST', headers: { Authorization: `Bearer ${token}` }, body: form, signal: AbortSignal.timeout(20000),
      });
      if (!res.ok) throw new Error(`POST day photos → ${res.status}`);
    }
  },
  /* 올리기 장면의 빈 캘린더. 앨범을 세는 다른 장면과 섞이지 않게 사용자를 따로 쓴다 */
  async 'plan-upload'(token) {
    await api('POST', '/api/v1/plan/calendars', { calendarName: '지어낸 올리기', color: '#1971c2' }, token);
  },
  /* 보관함: 기한이 지난 것, 7일 안인 것, 넉넉한 것, 이름과 만료일이 없는 것, 쓴 것. 그림은 모두 단색이다 */
  async 'plan-gifticon'(token) {
    const { id } = await api('POST', '/api/v1/plan/calendars', { calendarName: '지어낸 보관함', color: '#f08c00' }, token);
    const day = (offset) => kstDateTime(offset, 0).slice(0, 10);
    const items = [
      ['지어낸 지난 쿠폰', day(-2), [134, 46, 156]], ['지어낸 케이크', day(3), [232, 89, 12]], ['아주 긴 이름의 지어낸 기프티콘이 두 줄을 넘으면 어떻게 잘리는지 본다', day(200), [25, 113, 194]],
      ['', '', [47, 158, 68]], ['지어낸 쓴 커피', day(30), [201, 42, 42]],
    ];
    let last;
    for (const [title, expireDate, rgb] of items) {
      const form = new FormData();
      form.append('file', new Blob([solidPng(rgb, 60, 120)], { type: 'image/png' }), 'fake.png');
      form.append('title', title);
      form.append('expireDate', expireDate);
      const res = await fetch(`${gateway}/api/v1/plan/calendars/${id}/gifticons`, {
        method: 'POST', headers: { Authorization: `Bearer ${token}` }, body: form, signal: AbortSignal.timeout(20000),
      });
      if (!res.ok) throw new Error(`POST gifticons → ${res.status}`);
      last = (await res.json()).data.id;
    }
    await api('PUT', `/api/v1/plan/calendars/${id}/gifticons/${last}/used`, undefined, token);
  },
  async 'plan-day-photo'(token) {
    await api('POST', '/api/v1/plan/calendars', { calendarName: '지어낸 그날 사진', color: '#0ca678' }, token);
  },
  async 'plan-day-two'(token) {
    await api('POST', '/api/v1/plan/calendars', { calendarName: '지어낸 그날 사진', color: '#0ca678' }, token);
    await api('POST', '/api/v1/plan/calendars', { calendarName: '지어낸 이름이 긴 두 번째 캘린더', color: '#e8590c' }, token);
  },
  async 'plan-gifticon-flow'(token) {
    await api('POST', '/api/v1/plan/calendars', { calendarName: '지어낸 새 보관함', color: '#1971c2' }, token);
  },
  /* 올리기 실패 장면은 저장되는 장수를 보므로 장면마다 빈 캘린더를 가진 사용자를 따로 쓴다 */
  async 'plan-day-lost'(token) { await SEED['plan-day-photo'](token); },
  async 'plan-day-unread'(token) { await SEED['plan-day-photo'](token); },
  async 'plan-day-partial'(token) { await SEED['plan-day-photo'](token); },
  async 'plan-day-slow'(token) { await SEED['plan-day-photo'](token); },
  async 'plan-day-stop'(token) { await SEED['plan-day-photo'](token); },
  async 'plan-day-reread'(token) { await SEED['plan-day-photo'](token); },
  async 'plan-album-lost'(token) { await SEED['plan-upload'](token); },
  async 'plan-album-unread'(token) { await SEED['plan-upload'](token); },
  async 'plan-album-reread'(token) { await SEED['plan-upload'](token); },
  async 'plan-gifticon-lost'(token) { await SEED['plan-gifticon-flow'](token); },
  /* 지어낸 리뷰 하나 + 단색 PNG 두 장. 실제 가게·메모·사진은 넣지 않는다(공개 저장소) */
  async yuunnmy(token) {
    const points = ['메뉴: 지어낸 국수 한 그릇', '가격: 9,000원', '맛: 국물이 맑다(지어낸 포인트)', '웨이팅: 없음'];
    const review = await api('POST', '/api/v1/yuunnmy/review/reviews', { storeName: '가상 국수집', category: '맛집', points, menus: [{ name: '가상 국수' }], conceptId: '01jyuunnmyconcept000000001' }, token);
    await uploadPhotos(review.reviewId, token, [['sample-a.png', [232, 89, 12]], ['sample-b.png', [25, 113, 194]]].map(([name, rgb]) => [name, solidPng(rgb), 'image/png']));
  },
  /* 사진 메뉴 지정(T-40be): 지어낸 메뉴 두 개와 단색 PNG 두 장. 1번째 사진만 지어낸 해물짬뽕탕으로 지정한다 */
  async 'yuunnmy-photo-menu'(token) {
    const menus = [{ name: '지어낸 해물짬뽕탕', price: '15,000원' }, { name: '지어낸 짬뽕' }];
    const review = await api('POST', '/api/v1/yuunnmy/review/reviews', { storeName: '가상 짬뽕집', category: '맛집', points: ['맛: 국물이 진하다(지어낸 포인트)'], menus, conceptId: '01jyuunnmyconcept000000001' }, token);
    await uploadPhotos(review.reviewId, token, [['menu-a.png', solidPng([201, 42, 42]), 'image/png'], ['menu-b.png', solidPng([240, 140, 0]), 'image/png']]);
    const { photos } = await api('GET', `/api/v1/yuunnmy/review/reviews/${review.reviewId}`, undefined, token);
    await api('PATCH', `/api/v1/yuunnmy/review/reviews/${review.reviewId}/photos/${photos[0].photoId}`, { menu: '지어낸 해물짬뽕탕' }, token);
  },
  async 'yuunnmy-photo-side'(token) { await SEED['yuunnmy-photo-menu'](token); },
  /* 지어낸 vlog 하나(간 곳 셋, 메뉴 없음) + 단색 PNG 두 장 */
  async 'yuunnmy-vlog'(token) {
    const places = [
      { name: '가상 책방', roadAddress: '지어낸시 지어낸로 1', link: 'https://example.com/fake-book', mapx: '1270000000', mapy: '375000000' },
      { name: '가상 카페', roadAddress: '지어낸시 지어낸로 2' }, { name: '가상 공원', roadAddress: '지어낸시 지어낸로 3' },
    ];
    const review = await api('POST', '/api/v1/yuunnmy/review/reviews', { postType: 'VLOG', storeName: VLOG_TOPIC, points: ['지어낸 우산 하나로 둘이 걸었다'], places, conceptId: '01jyuunnmyconcept000000001' }, token);
    await uploadPhotos(review.reviewId, token, [['vlog-a.png', solidPng([12, 133, 153]), 'image/png'], ['vlog-b.png', solidPng([116, 184, 22]), 'image/png']]);
  },
  /* 지어낸 리뷰 하나 + 지어낸 HEIC 한 장(ftyp 상자만, 실제 사진 아님) + PNG 한 장 */
  async 'yuunnmy-heic'(token) {
    const points = ['메뉴: 지어낸 국수'];
    const review = await api('POST', '/api/v1/yuunnmy/review/reviews', { storeName: '가상 HEIC 국수집', category: '맛집', points, menus: [{ name: '가상 국수' }], conceptId: '01jyuunnmyconcept000000001' }, token);
    await uploadPhotos(review.reviewId, token, [['sample-c.heic', fakeHeic(), 'image/heic'], ['sample-d.png', solidPng([47, 158, 68]), 'image/png']]);
  },
};

/* 서버가 HEIC로 알아보는 가장 작은 바이트(ftyp 상자, 브랜드 heic). 그림 데이터는 없다 */
export function fakeHeic() {
  const box = Buffer.alloc(24);
  box.writeUInt32BE(24, 0);
  box.write('ftypheic', 4, 'ascii');
  box.write('mif1heic', 16, 'ascii');
  return box;
}

async function uploadPhotos(reviewId, token, files) {
  for (const [name, bytes, type] of files) {
      const form = new FormData();
      form.append('file', new Blob([bytes], { type }), name);
      const res = await fetch(`${gateway}/api/v1/yuunnmy/review/reviews/${reviewId}/photos`, {
        method: 'POST', headers: { Authorization: `Bearer ${token}` }, body: form, signal: AbortSignal.timeout(20000),
      });
      if (!res.ok) throw new Error(`POST photos → ${res.status}`);
  }
}

/* 찍은 시각(EXIF DateTimeOriginal, "2024:02:03 10:20:30")이 든 회색 48x32 JPEG. 위치 정보는 없다 */
export function takenJpeg(taken) {
  const u16 = (n) => [n >> 8, n & 255];
  const segment = (marker, body) => [0xff, marker, ...u16(body.length + 2), ...body];
  const text = (s) => [...Buffer.from(s, 'latin1')];
  /* IFD0(8)에는 Exif IFD 자리(26)만, Exif IFD에는 찍은 시각의 자리(44)만 있다 */
  const tiff = [
    ...text('MM'), ...u16(42), 0, 0, 0, 8,
    ...u16(1), ...u16(0x8769), ...u16(4), 0, 0, 0, 1, 0, 0, 0, 26, 0, 0, 0, 0,
    ...u16(1), ...u16(0x9003), ...u16(2), 0, 0, 0, 20, 0, 0, 0, 44, 0, 0, 0, 0,
    ...text(`${taken}\0`),
  ];
  const codeCounts = (...counts) => [...counts, ...Array(16 - counts.length).fill(0)];
  /* 8x8 칸 24개. 첫 칸의 DC만 +256이고(부호 10, 값 100000000) 나머지는 앞 칸과 같다(부호 0). 칸마다 AC는 끝 표시(부호 0) 하나다 */
  const bits = `10100000000${'0'}${'00'.repeat(23)}`;
  const scan = bits.padEnd(Math.ceil(bits.length / 8) * 8, '1').match(/.{8}/g).map((b) => parseInt(b, 2));
  return Buffer.from([
    0xff, 0xd8,
    ...segment(0xe1, [...text('Exif\0\0'), ...tiff]),
    ...segment(0xdb, [0, ...Array(64).fill(1)]),
    ...segment(0xc0, [8, ...u16(32), ...u16(48), 1, 1, 0x11, 0]),
    ...segment(0xc4, [0x00, ...codeCounts(1, 1), 0, 9]),
    ...segment(0xc4, [0x10, ...codeCounts(1), 0]),
    ...segment(0xda, [1, 1, 0x00, 0, 63, 0]),
    ...scan, 0xff, 0xd9,
  ]);
}

/* 한 가지 색으로 칠한 작은 PNG(기본 48x32). 시드 사진용 */
export function solidPng([r, g, b], width = 48, height = 32) {
  const crcTable = Array.from({ length: 256 }, (_, n) => {
    let c = n;
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    return c >>> 0;
  });
  const crc = (buf) => {
    let c = 0xffffffff;
    for (const byte of buf) c = crcTable[(c ^ byte) & 0xff] ^ (c >>> 8);
    return (c ^ 0xffffffff) >>> 0;
  };
  const chunk = (type, data) => {
    const body = Buffer.concat([Buffer.from(type, 'ascii'), data]);
    const len = Buffer.alloc(4);
    len.writeUInt32BE(data.length);
    const sum = Buffer.alloc(4);
    sum.writeUInt32BE(crc(body));
    return Buffer.concat([len, body, sum]);
  };
  const header = Buffer.alloc(13);
  header.writeUInt32BE(width, 0);
  header.writeUInt32BE(height, 4);
  header[8] = 8;
  header[9] = 2;
  const row = Buffer.concat([Buffer.from([0]), Buffer.from(Array.from({ length: width }, () => [r, g, b]).flat())]);
  const pixels = Buffer.concat(Array.from({ length: height }, () => row));
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk('IHDR', header), chunk('IDAT', deflateSync(pixels)), chunk('IEND', Buffer.alloc(0)),
  ]);
}

/*
 * 오늘에서 offsetDays 만큼 떨어진 KST 날짜의 hour 시를 'YYYY-MM-DDTHH:mm:ss'(KST 벽시계)로 만든다.
 * 앱과 브라우저(timezoneId Asia/Seoul)가 보는 '오늘'은 KST라, 러너 시간대(CI는 UTC)와 상관없이 같은 날에 놓인다.
 * hour 가 24를 넘으면 다음 날로 넘어간다.
 */
export function kstDateTime(offsetDays, hour, now = Date.now()) {
  const kst = new Date(now + 9 * 3600000);
  const t = new Date(Date.UTC(kst.getUTCFullYear(), kst.getUTCMonth(), kst.getUTCDate() + offsetDays, hour));
  return t.toISOString().slice(0, 19);
}

async function api(method, p, body, token) {
  const res = await fetch(gateway + p, {
    method,
    headers: { 'Content-Type': 'application/json', ...(token ? { Authorization: `Bearer ${token}` } : {}) },
    body: body ? JSON.stringify(body) : undefined,
    signal: AbortSignal.timeout(20000),
  });
  const json = await res.json().catch(() => null);
  if (!res.ok || json?.success === false) throw new Error(`${method} ${p} → ${res.status}`);
  return json?.data;
}

async function waitFor(url, seconds) {
  const deadline = Date.now() + seconds * 1000;
  while (Date.now() < deadline) {
    try {
      if ((await fetch(url, { signal: AbortSignal.timeout(3000) })).ok) return;
    } catch { /* 아직 안 떴다 */ }
    await new Promise((r) => setTimeout(r, 1000));
  }
  throw new Error(`${url} 가 ${seconds}초 안에 응답하지 않았다`);
}

/* 로컬 스택의 auth DB에서만 실행한다. dev-stack.sh 의 psql_admin 과 같은 순서로 로컬 psql, 없으면 컨테이너 */
function localAuthSql(sql) {
  const pgPort = process.env.MYWORLD_PG_PORT ?? '55432';
  const args = ['-h', '127.0.0.1', '-p', pgPort, '-U', 'postgres', '-d', 'myworld_auth', '-v', 'ON_ERROR_STOP=1', '-qAt', '-c', sql];
  if (existsSync(join(root, '.dev', 'pg', 'PG_VERSION'))) {
    execFileSync('psql', args, { stdio: 'pipe' });
  } else {
    execFileSync('docker', ['exec', '-i', 'myworld-dev-pg', 'psql', '-U', 'postgres', '-d', 'myworld_auth', '-v', 'ON_ERROR_STOP=1', '-qAt', '-c', sql], { stdio: 'pipe' });
  }
}

function ulid() {
  const alphabet = '0123456789abcdefghjkmnpqrstvwxyz';
  let s = Date.now().toString(32).padStart(10, '0');
  for (let i = 0; i < 16; i++) s += alphabet[Math.floor(Math.random() * 32)];
  return s.slice(0, 26);
}

let userSeq = 0;
/* newUser 가 만든 사용자의 토큰 → 로그인 정보. login: 'silent' 장면이 로그인 쿠키를 새로 받을 때 쓴다 */
const loginOf = new Map();

/* 로그인 응답이 내리는 리프레시 쿠키를 Playwright 쿠키로. auth 와 같은 속성(Secure, HttpOnly, SameSite=Strict)이다. 값은 어디에도 찍지 않는다 */
async function loginCookie(token) {
  const res = await fetch(`${gateway}/api/v1/auth/login`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(loginOf.get(token)), signal: AbortSignal.timeout(20000),
  });
  const value = res.headers.getSetCookie().map((c) => /^refreshToken=([^;]+)/.exec(c)?.[1]).find(Boolean);
  if (!res.ok || !value) throw new Error(`로그인 쿠키를 받지 못했다 (${res.status})`);
  return { name: 'refreshToken', value, domain: new URL(gateway).hostname, path: '/', httpOnly: true, secure: true, sameSite: 'Strict' };
}
async function newUser(app, { admin = false, enroll = true } = {}) {
  const loginId = `scr${Date.now().toString(36)}${(userSeq++).toString(36)}`;
  /* 실행마다 새로 만든다. 어디에도 찍지 않는다 */
  const password = `Aa1!${randomBytes(12).toString('base64url')}`;
  await api('POST', '/api/v1/users', { loginId, password, nickname: '화면확인' });
  let { accessToken } = await api('POST', '/api/v1/auth/login', { loginId, password });
  if (admin) {
    const userId = JSON.parse(Buffer.from(accessToken.split('.')[1], 'base64url').toString()).sub;
    localAuthSql(`INSERT INTO auth_user_roles (id, user_id, role_id, creator, create_dt) SELECT '${ulid()}', '${userId}', id, 'e2e-screens', now() FROM auth_roles WHERE role_name = 'ROLE_ADMIN' ON CONFLICT DO NOTHING`);
    ({ accessToken } = await api('POST', '/api/v1/auth/login', { loginId, password }));
  }
  if (enroll && APPS[app].join) await api('POST', APPS[app].join, undefined, accessToken);
  if (enroll && APPS[app].enroll) await APPS[app].enroll(accessToken);
  loginOf.set(accessToken, { loginId, password });
  return accessToken;
}

/* 앱의 mask 선택자에 걸리는 칸을 회색으로 덮어 찍는다. 움직임은 끝낸 모습으로 찍는다 */
const shotMask = (conf, page) => (conf.mask ? { mask: [page.locator(conf.mask)], maskColor: '#808080', animations: 'disabled' } : {});

const VARIANTS = [
  { name: 'desktop-light', viewport: { width: 1280, height: 860 }, dark: false },
  { name: 'desktop-dark', viewport: { width: 1280, height: 860 }, dark: true },
  { name: 'mobile-light', viewport: { width: 390, height: 844 }, dark: false, mobile: true },
  { name: 'mobile-dark', viewport: { width: 390, height: 844 }, dark: true, mobile: true },
];

/* 장면을 찍을 변형(width, height 가 있는 장면은 폰 변형의 폭과 높이만 바꾼다). login 장면은 훅 순서와 이동만 보므로 하나면 된다 */
const variantsOf = (scene) => VARIANTS.filter((v) => (scene.login ? v.name === 'desktop-light' : scene.only !== 'mobile' || v.mobile));

/* 화면에서 바로 잴 수 있는 것: 가로 넘침, 24px 미만 터치 대상(WCAG 2.2 2.5.8) */
function measurePage() {
  const doc = document.documentElement;
  const overflowX = Math.max(doc.scrollWidth, document.body?.scrollWidth ?? 0) - window.innerWidth;
  const small = [];
  for (const el of document.querySelectorAll('a[href], button, input:not([type="hidden"]), select, textarea, [role="button"], [onclick]')) {
    const r = el.getBoundingClientRect();
    if (r.width === 0 || r.height === 0) continue;
    const style = getComputedStyle(el);
    if (style.visibility === 'hidden' || style.display === 'none') continue;
    if (el.tagName === 'A' && style.display === 'inline' && el.closest('p, li, td')) continue;
    if (r.width < 24 || r.height < 24) {
      const label = (el.getAttribute('aria-label') || el.textContent || el.getAttribute('placeholder') || el.tagName).trim().slice(0, 30);
      small.push(`${el.tagName.toLowerCase()} "${label}" ${Math.round(r.width)}×${Math.round(r.height)}`);
    }
  }
  return { overflowX: overflowX > 1 ? overflowX : 0, smallTargets: [...new Set(small)] };
}

/* 아래에서 올라오는 시트가 화면 바닥과 좌우 끝에 붙어 있는지 본다 */
async function expectAtBottom(page, css) {
  const box = await page.locator(css).first().evaluate((el) => {
    const r = el.getBoundingClientRect();
    return { left: r.left, right: r.right, bottom: r.bottom, vw: window.innerWidth, vh: window.innerHeight };
  });
  if (Math.abs(box.bottom - box.vh) > 1 || box.left > 1 || Math.abs(box.right - box.vw) > 1) {
    throw new Error(`${css}가 바닥에 붙지 않았다: left ${Math.round(box.left)} right ${Math.round(box.right)} bottom ${Math.round(box.bottom)} (화면 ${box.vw}x${box.vh})`);
  }
}

/*
 * Tab 으로 끝까지 내려갔다가 Shift+Tab 으로 올라오며, 포커스된 칸이 아래 고정 바(css)와 위 머리(.app-header)에 조금도 가려지지 않는지 본다(WCAG 2.4.11).
 * 바와 머리 안의 단추는 세지 않는다. 바가 없는 화면은 css에 .app-header를 준다
 */
async function expectTabClear(page, css) {
  /* 누른 단추 곁에서 이어 가지 않게, 문서 처음부터 시작한다 */
  await page.evaluate(() => {
    document.body.tabIndex = -1;
    document.body.focus();
    document.body.removeAttribute('tabindex');
    window.scrollTo(0, 0);
  });
  for (const key of ['Tab', 'Shift+Tab']) {
    const hidden = [];
    let count = 0;
    for (; count < 300; count += 1) {
      await page.keyboard.press(key);
      const at = await page.evaluate((barCss) => {
        const el = document.activeElement;
        if (!el || el === document.body) return null;
        const header = document.querySelector('.app-header');
        const bar = document.querySelector(barCss);
        const r = el.getBoundingClientRect();
        const inside = bar.contains(el) || header.contains(el);
        const under = bar !== header && r.bottom > bar.getBoundingClientRect().top + 0.5;
        const over = r.top < header.getBoundingClientRect().bottom - 0.5;
        return { covered: !inside && (under || over), label: (el.getAttribute('aria-label') || el.textContent.trim() || el.id || el.tagName).slice(0, 30) };
      }, css);
      if (!at) break;
      if (at.covered) hidden.push(at.label);
    }
    if (count < 10) throw new Error(`${key} 로 지난 칸이 ${count}개뿐이다`);
    if (hidden.length) throw new Error(`${key} 로 지날 때 ${css} 나 머리에 가려진 칸 ${hidden.length}곳: ${hidden.slice(0, 8).join(', ')}`);
  }
}

/* 공통 머리가 맨 위에 붙어 있고 바탕 알파가 1이어야 스크롤한 본문 글이 머리 아래로 비쳐 겹쳐 보이지 않는다 */
async function expectHeaderOpaque(page) {
  const h = await page.locator('.app-header').first().evaluate((el) => {
    const bg = getComputedStyle(el).backgroundColor;
    const alpha = bg === 'transparent' ? 0 : Number(bg.match(/rgba?\(([^)]*)\)/)?.[1].split(/[\s,/]+/).filter(Boolean)[3] ?? 1);
    return { bg, alpha, top: el.getBoundingClientRect().top, scrollY: window.scrollY };
  });
  if (h.scrollY === 0) throw new Error('창이 내려가지 않았다: 스크롤한 상태를 볼 수 없다');
  if (Math.abs(h.top) > 1) throw new Error(`.app-header가 맨 위에 붙지 않았다: top ${Math.round(h.top)}`);
  if (h.alpha < 1) throw new Error(`.app-header 바탕이 비친다: ${h.bg}`);
}

/* list 안을 끝까지 내리면 마지막 링크나 단추가 화면 안에 통째로 있고, 아래 고정 바(bar)에 가리지 않아 눌리는지 본다 */
async function expectLastClear(page, list, bar) {
  const at = await page.locator(list).first().evaluate((el, barCss) => {
    el.scrollTop = el.scrollHeight;
    const last = [...el.querySelectorAll('a, button')].at(-1);
    const r = last.getBoundingClientRect();
    const isHit = (y) => last.contains(document.elementFromPoint(r.left + r.width / 2, y));
    return { clear: r.bottom <= window.innerHeight && isHit(r.top + 3) && isHit(r.bottom - 3), bottom: Math.round(r.bottom), bar: Math.round(document.querySelector(barCss)?.getBoundingClientRect().top ?? NaN), height: window.innerHeight };
  }, bar);
  if (!at.clear) throw new Error(`${list} 의 마지막 줄이 가려졌다: 끝 ${at.bottom}, ${bar} 위쪽 ${at.bar}, 화면 ${at.height}`);
}

/* 넘치는 목록은 마지막에 보이는 글줄이 반쯤 걸쳐야 더 있는 줄 안다(T-40dz) */
async function expectPeek(page, list) {
  const at = await page.locator(list).first().evaluate((el) => {
    const edge = el.getBoundingClientRect().bottom - (el.offsetHeight - el.clientHeight);
    const range = document.createRange();
    const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
    const seen = [];
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      range.selectNodeContents(node);
      for (const r of range.getClientRects()) if (r.top < edge && r.bottom > edge) seen.push(Math.round(((edge - r.top) / r.height) * 100));
    }
    return { over: el.scrollHeight > el.clientHeight + 1, seen };
  });
  if (at.over && !at.seen.some((percent) => percent >= 25 && percent <= 75)) throw new Error(`${list} 가 줄 끝에서 끊겼다: 걸친 글줄 ${JSON.stringify(at.seen)}`);
}

async function expectBelow(page, css, over) {
  const [top, bottom] = await Promise.all([page.locator(css).first().evaluate((el) => el.getBoundingClientRect().top), page.locator(over).first().evaluate((el) => el.getBoundingClientRect().bottom)]);
  if (top < bottom) throw new Error(`${css} 가 ${over} 에 ${Math.round(bottom - top)}px 가려졌다`);
}

async function expectFitsWidth(page) {
  const { width } = page.viewportSize();
  const doc = await page.evaluate(() => Math.max(document.documentElement.scrollWidth, document.body.scrollWidth));
  if (doc > width) throw new Error(`문서가 창보다 ${doc - width}px 넓다`);
}

async function expectClearOf(page, icon, input) {
  const iconRight = await page.locator(icon).first().evaluate((el) => el.getBoundingClientRect().right);
  const textLeft = await page.locator(input).first().evaluate((el) => {
    const style = getComputedStyle(el);
    return el.getBoundingClientRect().left + parseFloat(style.borderLeftWidth) + parseFloat(style.paddingLeft);
  });
  if (iconRight > textLeft) throw new Error(`${icon} 이 ${input} 의 글자와 ${(iconRight - textLeft).toFixed(1)}px 겹친다`);
}

/* select 의 고른 항목 글이 label 인지 본다(서버에 저장된 값이 화면에 남았는지) */
async function expectSelected(page, css, label) {
  const got = await page.locator(css).first().evaluate((el) => el.selectedOptions[0]?.textContent ?? '');
  if (got !== label) throw new Error(`${css} 의 고른 항목이 "${label}"이 아니다: "${got}"`);
}

/* css 안의 입력칸·select·textarea 가 모두 막혀(disabled·readonly) 있는지: 읽기 전용 화면. fieldset 이 disabled 면 그 안은 막힌 것이다 */
async function expectAllDisabled(page, css) {
  const open = await page.locator(css).first().evaluate((root) => [...root.querySelectorAll('input, textarea, select')]
    .filter((el) => !el.disabled && !el.readOnly && !el.matches('fieldset:disabled *'))
    .map((el) => el.outerHTML.slice(0, 80)));
  if (open.length > 0) throw new Error(`${css} 안에 막히지 않은 입력칸이 있다: ${open.join(' | ')}`);
}

/* 입력칸의 값이 value 인지(서버에 남은 값을 새로 열어 본다) */
async function expectValueIs(page, css, value) {
  const got = await page.locator(css).first().inputValue();
  if (got !== value) throw new Error(`${css} 의 값이 "${value}"가 아니다: "${got}"`);
}

/* 지금 포커스가 css 로 찾은 요소에 있는지(저장 중 꺼져 body로 가지 않았는지) */
async function expectFocusedOn(page, css) {
  const ok = await page.locator(css).first().evaluate((el) => document.activeElement === el);
  if (!ok) {
    const now = await page.evaluate(() => (document.activeElement === document.body ? '(body)' : document.activeElement?.outerHTML.slice(0, 80)));
    throw new Error(`포커스가 ${css} 에 있지 않다: ${now}`);
  }
}

/* 폭마다 css 로 찾은 단추가 모두 min(px) 이상 높은지. 다 본 뒤 원래 폭으로 돌린다 */
async function expectTall(page, { css, min, widths }) {
  const before = page.viewportSize();
  for (const width of widths) {
    await page.setViewportSize({ ...before, width });
    const heights = await page.locator(css).evaluateAll((els) => els.map((el) => el.getBoundingClientRect().height));
    if (!heights.length || heights.some((h) => h < min)) throw new Error(`폭 ${width}에서 ${css} 의 높이가 ${min}px 보다 낮다: ${heights.join(', ') || '없음'}`);
  }
  await page.setViewportSize(before);
}

/* 폭마다 css 와 그 안의 요소가 창([role="dialog"])의 안쪽(여백과 스크롤바를 뺀) 폭에 드는지. 다 본 뒤 원래 폭으로 돌린다 */
async function expectFits(page, { css, widths }) {
  const before = page.viewportSize();
  for (const width of widths) {
    await page.setViewportSize({ ...before, width });
    const out = await page.locator(css).first().evaluate((body) => {
      const dialog = body.closest('[role="dialog"]');
      const style = getComputedStyle(dialog);
      const from = dialog.getBoundingClientRect().left + dialog.clientLeft - dialog.scrollLeft;
      const left = from + parseFloat(style.paddingLeft);
      const right = from + dialog.clientWidth - parseFloat(style.paddingRight);
      const wide = [body, ...body.querySelectorAll('*')].filter((el) => {
        const r = el.getBoundingClientRect();
        return r.width > 0 && (r.left < left - 1 || r.right > right + 1);
      }).map((el) => `${el.tagName.toLowerCase()}.${el.className}`);
      if (dialog.scrollWidth > dialog.clientWidth) wide.push(`창 ${dialog.scrollWidth} > ${dialog.clientWidth}`);
      return wide;
    });
    if (out.length) throw new Error(`폭 ${width}에서 창의 안쪽을 넘는다: ${out.slice(0, 5).join(', ')}`);
  }
  await page.setViewportSize(before);
}

/* 지금 포커스가 글이 text인 요소에 있는지 */
async function expectFocused(page, text) {
  const now = await page.evaluate(() => {
    const el = document.activeElement;
    return !el || el === document.body ? '(body)' : el.textContent.trim();
  });
  if (now !== text) throw new Error(`포커스가 "${text}"에 있지 않다: ${now}`);
}

/* silent 로그인 요청을 open() 까지 붙잡아 둔다. 로컬에서는 응답이 너무 빨라 "로그인 확인 중"이 그려졌는지 볼 수 없다. 요청과 응답은 진짜다 */
async function holdSilentLogin(context) {
  let open;
  const opened = new Promise((r) => { open = r; });
  const statuses = [];
  context.on('response', (r) => { if (SILENT_PATH.test(r.url())) statuses.push(r.status()); });
  await context.route((u) => SILENT_PATH.test(u.pathname), async (route) => {
    await opened;
    /* 기다리는 사이 페이지가 닫혔으면 이을 요청이 없다 */
    await route.continue().catch(() => {});
  });
  return { open, statuses };
}
const SILENT_PATH = /\/api\/v1\/auth\/silent$/;

/* 로그인이 끝난 앱의 본문. "로그인 확인 중"과 불러오는 중(aria-busy)은 본문으로 치지 않는다 */
const mainText = (checking) => [...document.querySelectorAll('main:not(.mw-login-required):not([aria-busy="true"])')]
  .map((m) => m.innerText.trim()).filter((t) => t && !(checking && t.includes(checking))).join('\n');
const waitForMain = (page, checking) => page.waitForFunction(mainText, checking, { timeout: 15000 });

/*
 * 운영 사용자가 지나는 순서: 로그인 확인 중 → (silent 응답) → 로그인된 본문. 여기서 훅 수가 달라지면 React 가 예외를 던지고 본문이 빈다.
 * 예외와 콘솔의 React 오류는 runApp 이 센다.
 */
async function expectSilentLogin(page, silent, scene) {
  const checking = scene.checking ?? '로그인 확인 중';
  await page.locator('main', { hasText: checking }).first().waitFor({ timeout: 15000 })
    .catch(() => { throw new Error(`로그인을 확인하는 동안 "${checking}" 이 보이지 않았다`); });
  if (silent.statuses.length) throw new Error('silent 응답을 놓아 주기 전에 응답이 왔다');
  silent.open();
  /* 확인 중에도 같은 본문이 보이는 앱(scene.checking)은 그 글을 걸러 내지 않는다 */
  const transient = scene.checking ? null : checking;
  await waitForMain(page, transient)
    .catch(() => { throw new Error(`로그인된 뒤 본문(main)이 비어 있다 (silent 응답: ${silent.statuses.join(', ') || '없음'})`); });
  await page.waitForLoadState('networkidle', { timeout: 4000 }).catch(() => {});
  await page.waitForTimeout(600);
  if (!silent.statuses.length || silent.statuses.some((s) => s !== 200)) throw new Error(`silent 로그인이 되지 않았다 (응답: ${silent.statuses.join(', ') || '없음'})`);
  if (!await page.evaluate(mainText, transient)) throw new Error('로그인된 본문(main)이 보였다가 비었다');
}

/* 로그인하지 않은 사용자: 로그인 화면으로 가고 돌아올 주소가 이 앱이다. stays 면 가지 않고 본문에 머무른다 */
async function expectNoLogin(page, silent, scene, base) {
  silent.open();
  if (scene.stays) {
    await page.waitForLoadState('networkidle', { timeout: 4000 }).catch(() => {});
    await page.waitForTimeout(600);
    if (!silent.statuses.length) throw new Error('silent 로그인을 확인하지 않았다');
    if (new URL(page.url()).origin !== base || !(await page.evaluate(mainText, null)).includes(scene.stays)) throw new Error(`로그인 없이 보는 본문이 없다: ${scene.stays}`);
    return;
  }
  /* 주소가 아니라 도착한 화면의 글을 기다린다. StrictMode 에서는 이동이 두 번 나가 첫 이동이 끊기고, waitForURL 은 그때 예외를 던진다 */
  await page.getByText(LOGIN_STUB_TEXT).waitFor({ timeout: 15000 })
    .catch(() => { throw new Error('로그인하지 않았는데 로그인 화면으로 가지 않았다'); });
  const back = new URL(page.url()).searchParams.get('redirect_uri') ?? '';
  if (!back.startsWith(base)) throw new Error('로그인 화면에 넘긴 redirect_uri 가 이 앱의 주소가 아니다');
}

/* 두 손가락으로 벌려 화면을 키운 뒤 한 손가락으로 왼쪽으로 민다. 브라우저가 정말 확대됐는지도 본다 */
async function pinchThenDrag(page, selector) {
  const box = await page.locator(selector).first().boundingBox({ timeout: 5000 });
  const cdp = await page.context().newCDPSession(page);
  const at = (dx, id) => ({ x: Math.round(box.x + box.width / 2 + dx), y: Math.round(box.y + box.height / 2), id });
  const touch = (type, touchPoints) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints });
  /* 손가락은 하나씩 닿는다 */
  await touch('touchStart', [at(-20, 0)]);
  await touch('touchStart', [at(-20, 0), at(20, 1)]);
  for (let d = 30; d <= 120; d += 10) await touch('touchMove', [at(-d, 0), at(d, 1)]);
  await touch('touchEnd', [at(-120, 0)]);
  await touch('touchEnd', []);
  await page.waitForTimeout(300);
  const scale = await page.evaluate(() => window.visualViewport.scale);
  if (scale < 1.2) throw new Error(`두 손가락으로 벌려도 화면이 커지지 않았다 (배율 ${scale})`);
  await touch('touchStart', [at(60, 0)]);
  for (let d = 50; d >= -60; d -= 10) await touch('touchMove', [at(d, 0)]);
  await touch('touchEnd', []);
  await page.waitForTimeout(400);
}

/* 읽어 주는 자리의 글이 바뀐 차례를 모은다. heard 조작이 그 차례를 견준다 */
const watchText = (page, selector) => page.locator(selector).first().evaluate((el) => {
  window.__heard = [];
  let last = el.textContent;
  new MutationObserver(() => {
    if (el.textContent === last) return;
    last = el.textContent;
    window.__heard.push(last);
  }).observe(el, { subtree: true, childList: true, characterData: true });
});

async function expectHeard(page, texts) {
  const heard = await page.evaluate(() => window.__heard);
  if (JSON.stringify(heard) !== JSON.stringify(texts)) throw new Error(`읽어 주는 글이 다르다: ${JSON.stringify(heard)} != ${JSON.stringify(texts)}`);
}

/* 같은 자리를 빠르게 두 번 누른다. 첫 누름에 화면이 바뀌어도 둘째는 그 자리에 떨어진다 */
async function clickTwice(page, selector) {
  const box = await page.locator(selector).first().boundingBox({ timeout: 5000 });
  await page.mouse.dblclick(box.x + box.width / 2, box.y + box.height / 2);
  await page.waitForTimeout(500);
}

/* 화면의 시계(setTimeout, Date)를 멈추고 ms 만큼 돌린다. 네트워크 답은 진짜 시간으로 온다 */
const stoppedClocks = new WeakSet();
async function turnClock(page, ms) {
  if (!stoppedClocks.has(page)) {
    stoppedClocks.add(page);
    await page.clock.install();
    await page.clock.pauseAt(Date.now() + 1000);
  }
  if (ms) await page.clock.runFor(ms);
  await page.waitForTimeout(300);
}

async function expectLines(page, { css, max }) {
  const lines = await page.locator(css).first().evaluate((el) => {
    const range = document.createRange();
    range.selectNodeContents(el);
    return new Set([...range.getClientRects()].map((r) => Math.round(r.top))).size;
  });
  if (!lines || lines > max) throw new Error(`${css} 의 글이 ${lines}줄이다(${max}줄까지)`);
}

/* 키를 꾹 누른다. 두 번째 down부터 브라우저에 repeat로 간다 */
async function holdKey(page, key) {
  for (let i = 0; i < 5; i += 1) {
    await page.keyboard.down(key);
    await page.waitForTimeout(50);
  }
  await page.keyboard.up(key);
}

/* 스크롤 자리: keep은 지금 자리를 적어 두고(0이면 볼 것이 없으니 실패), kept는 그 자리인지, top은 맨 위인지 본다 */
async function checkScroll(page, how) {
  const { now, kept } = await page.evaluate((keep) => {
    if (keep) window.__scrollKept = window.scrollY;
    return { now: window.scrollY, kept: window.__scrollKept };
  }, how === 'keep');
  if (how === 'keep' && now === 0) throw new Error('아래로 내려가지 않아 스크롤 자리를 볼 수 없다');
  const want = how === 'top' ? 0 : kept;
  if (Math.abs(now - want) > 1) throw new Error(`스크롤 자리가 다르다: ${now} != ${want}`);
}

/* 새 사용자로 로그인 화면에서 직접 로그인한다. 요청과 응답은 진짜다. 만든 값은 어디에도 찍지 않는다 */
async function signIn(page) {
  const { loginId, password } = loginOf.get(await newUser('auth'));
  await page.locator('#auth-login-id').fill(loginId, { timeout: 5000 });
  await page.locator('#auth-login-password').fill(password, { timeout: 5000 });
  await page.locator('form button:text-is("로그인")').click({ timeout: 5000 });
}

async function act(page, a, variant) {
  if (a.mobile && !variant.mobile) return undefined;
  if (a.wait) return page.waitForTimeout(a.wait);
  if (a.press) return page.keyboard.press(a.press);
  if (a.hold) return holdKey(page, a.hold);
  if (a.signIn) return signIn(page);
  if (a.noHash) {
    if (new URL(page.url()).hash) throw new Error('도착한 주소에 # 뒤의 값이 있다');
    return undefined;
  }
  if (a.clock !== undefined) return turnClock(page, a.clock);
  if (a.lines) return expectLines(page, a.lines);
  if (a.twice) return clickTwice(page, a.twice);
  if (a.back) {
    await page.evaluate(() => window.history.back());
    return page.waitForTimeout(500);
  }
  if (a.pinch) return pinchThenDrag(page, a.pinch);
  if (a.watch) return watchText(page, a.watch);
  if (a.heard) return expectHeard(page, a.heard);
  if (a.focused) return expectFocused(page, a.focused);
  if (a.scrollAt) return checkScroll(page, a.scrollAt);
  if (a.focusedOn) return expectFocusedOn(page, a.focusedOn);
  if (a.tall) return expectTall(page, a.tall);
  if (a.fits) return expectFits(page, a.fits);
  if (a.focus) return page.locator(a.focus).first().focus({ timeout: 5000 });
  if (a.fill) return page.locator(a.fill[0]).first().fill(a.fill[1], { timeout: 5000 });
  if (a.files) {
    await page.locator(a.files[0]).first().setInputFiles(a.files[1], { timeout: 5000 });
    return page.waitForTimeout(500);
  }
  if (a.select) {
    await page.locator(a.select[0]).first().selectOption({ label: a.select[1] }, { timeout: 5000 });
    return page.waitForTimeout(800);
  }
  if (a.selected) return expectSelected(page, a.selected[0], a.selected[1]);
  if (a.allDisabled) return expectAllDisabled(page, a.allDisabled);
  if (a.valueIs) return expectValueIs(page, a.valueIs[0], a.valueIs[1]);
  if (a.atBottom) return expectAtBottom(page, a.atBottom);
  if (a.headerOpaque) return expectHeaderOpaque(page);
  if (a.fitsWidth) return expectFitsWidth(page);
  if (a.lastClear) return expectLastClear(page, a.lastClear[0], a.lastClear[1]);
  if (a.below) return expectBelow(page, a.below[0], a.below[1]);
  if (a.peek) return expectPeek(page, a.peek);
  if (a.clearOf) return expectClearOf(page, a.clearOf[0], a.clearOf[1]);
  if (a.tabClear) return expectTabClear(page, a.tabClear);
  if (a.scroll !== undefined) {
    await page.evaluate((y) => window.scrollTo(0, y === 'bottom' ? document.documentElement.scrollHeight : y), a.scroll);
    return page.waitForTimeout(300);
  }
  if (a.shown) return page.locator(a.css).first().waitFor({ timeout: 5000 });
  const target = a.click ? page.getByText(a.click, { exact: true }).first() : page.locator(a.css).first();
  await target.click({ timeout: 5000 });
  await page.waitForTimeout(500);
}

/* 기록에 남기는 주소는 출처와 경로만이다. 쿼리(토큰·검색어)와 # 뒤는 지우고, 쿼리가 있었다는 것만 ?… 로 남긴다 */
export function scrubUrl(url) {
  try {
    const u = new URL(url);
    return `${u.origin}${u.pathname}${u.search ? '?…' : ''}`;
  } catch {
    return String(url).split(/[?#]/)[0];
  }
}

/* 페이지에서 온 글(콘솔, 예외, Playwright 오류 문구)에 섞인 주소의 쿼리와 토큰 모양 글자를 지운다 */
export function scrubText(text) {
  return scrubTokens(String(text)
    .replace(/\bhttps?:\/\/[^\s"'<>)\]]+/g, (m) => scrubUrl(m))
    .replace(/(\/[\w\-./%~]*)\?[^\s"'<>)\]]+/g, '$1?…'));
}

/* 토큰 모양 글자만 지운다. 주소의 쿼리는 남긴다 */
export function scrubTokens(text) {
  return replaceTokens(String(text), () => '<token>');
}

/*
 * 컨텍스트의 모든 창(화면이 연 새 창 포함)에서 난 처리 안 된 예외를 하나씩 onException(글)에 넘긴다. mainPage()는 장면의 창을 돌려준다.
 * weberror 는 장면의 창에서 난 예외도 준다. page 의 pageerror 를 함께 들으면 같은 예외를 두 번 센다
 */
export function watchExceptions(context, mainPage, onException) {
  context.on('weberror', (e) => {
    const error = e.error();
    const from = e.page();
    const where = from && from !== mainPage() ? ` (새 창 ${scrubUrl(from.url())})` : '';
    onException(`${scrubText(error?.message ?? error)}${where}`);
  });
}

/* 실패한 장면 하나에 남기는 콘솔 오류·실패한 요청 줄 수. 그 뒤는 건수만 센다 */
const KEEP_CONSOLE = 5;
const KEEP_NETWORK = 8;
const KEEP_MESSAGES = 5;
const keeper = (keep) => ({ total: 0, lines: [], keep });
const keepLine = (k, line) => {
  k.total += 1;
  if (k.lines.length < k.keep) k.lines.push(line.length > 300 ? `${line.slice(0, 300)}…` : line);
};
const isLocalHost = (url) => {
  try {
    const { hostname } = new URL(url);
    return hostname === 'localhost' || hostname === '127.0.0.1';
  } catch {
    return false;
  }
};

/*
 * 실패 기록(일어난 순서) → 찍을 줄. 묶음마다 첫 실패 하나만 주소·콘솔·요청·스크린샷까지 풀어 쓰고,
 * 그 묶음에서 뒤따른 실패는 장면 수와 오류 건수, 이름 몇 개만 남긴다(전부는 failures.json)
 */
const sceneName = (f) => (f.scene ? `${f.scene}${f.variant ? `/${f.variant}` : ''}` : '(장면 밖)');
export function failureReport(failures) {
  const lines = [];
  const byLabel = new Map();
  for (const f of [...failures].sort((a, b) => a.at - b.at)) byLabel.set(f.label, [...(byLabel.get(f.label) ?? []), f]);
  let head = '첫 오류';
  for (const [label, list] of byLabel) {
    const [first, ...rest] = list;
    lines.push(`  ${head} [${label}]${first.scene ? ` ${sceneName(first)}` : ''} (시작 뒤 ${first.at}초)`);
    lines.push(`    오류: ${first.messages[0]}`);
    if (first.url) lines.push(`    주소: ${first.url}`);
    for (const [name, k] of [['콘솔 오류', first.console], ['실패한 요청', first.network]]) {
      if (!k?.total) continue;
      lines.push(`    ${name} ${k.total}건${k.total > k.lines.length ? `, 처음 ${k.lines.length}줄` : ''}:`);
      for (const l of k.lines) lines.push(`      ${l}`);
    }
    if (first.screenshot) lines.push(`    스크린샷: ${first.screenshot}`);
    const more = first.errors - 1;
    if (more > 0) lines.push(`    같은 장면의 오류 ${more}건 더`);
    if (rest.length) {
      const names = rest.map(sceneName);
      lines.push(`    뒤따른 실패 ${rest.length}개 장면, 오류 ${rest.reduce((n, f) => n + f.errors, 0)}건: ${names.slice(0, 6).join(', ')}${names.length > 6 ? ` 외 ${names.length - 6}개` : ''}`);
    }
    head = '다른 묶음의 첫 오류';
  }
  return lines;
}

const sinceStart = () => Math.round((Date.now() - startedAt) / 1000);
/* 장면 밖에서 난 오류(서버가 안 뜸, 예산 초과, 시드 실패)도 같은 모양의 기록으로 남긴다 */
const jobFailure = (label, message, scene = null) => ({ label, scene, variant: null, at: sinceStart(), url: null, errors: 1, messages: [message], console: null, network: null, screenshot: null });

/* 바깥 글꼴 응답을 실행 동안 한 번만 받는다. 제한 시간 안에 두 번 다 받지 못한 글꼴은 남은 실행 동안 끊어, 기본 글꼴로 이어 찍는다 */
const FONT_HOSTS = new Set(['fonts.googleapis.com', 'fonts.gstatic.com', 'cdn.jsdelivr.net']);
const FONT_TIMEOUT = 6000;
const fontResponses = new Map();
/* 처음 부른 장면이 닫혀도 끊기지 않게 브라우저 밖에서 받는다. 글꼴 CSS 는 브라우저 이름(user-agent)에 따라 답이 달라 그것만 넘긴다 */
async function fetchFont(url, userAgent) {
  for (let attempt = 1; attempt <= 2; attempt++) {
    try {
      const res = await fetch(url, { headers: { 'user-agent': userAgent }, signal: AbortSignal.timeout(FONT_TIMEOUT) });
      const body = Buffer.from(await res.arrayBuffer());
      if (res.ok) return { status: 200, headers: { 'content-type': res.headers.get('content-type') ?? 'application/octet-stream', 'access-control-allow-origin': '*' }, body };
    } catch { /* 다시 받아 본다 */ }
  }
  console.log(`  글꼴을 받지 못해 기본 글꼴로 찍는다: ${scrubTokens(scrubUrl(url))}`);
  return null;
}
async function answerFont(route) {
  const url = route.request().url();
  if (!fontResponses.has(url)) fontResponses.set(url, fetchFont(url, route.request().headers()['user-agent']));
  const font = await fontResponses.get(url);
  await (font ? route.fulfill(font) : route.abort('timedout')).catch(() => {});
}
/* 글꼴이 정해질 때까지 기다리되 제한 시간을 넘기지 않는다 */
const fontsSettled = (page) => page.evaluate((ms) => Promise.race([
  document.fonts.ready.then(() => true),
  new Promise((done) => { setTimeout(done, ms); }),
]), FONT_TIMEOUT).catch(() => {});

/*
 * 보낸 요청이 모두 답을 받고 quiet ms 동안 새 통신이 없을 때까지 기다린다(길어도 limit ms). page.goto 앞에서 부른다.
 * networkidle 은 앱이 본문을 읽지 않은 no-store 응답을 끝나지 않은 요청으로 세어 늘 제한 시간까지 간다(로그인 전의 silent 401)
 */
function watchAnswers(page) {
  const open = new Set();
  let last = Date.now();
  const settle = (request) => { if (open.delete(request)) last = Date.now(); };
  page.on('request', (request) => { open.add(request); last = Date.now(); });
  page.on('response', (response) => settle(response.request()));
  page.on('requestfailed', settle);
  return async (quiet, limit) => {
    const until = Date.now() + limit;
    while (Date.now() < until && (open.size || Date.now() - last < quiet)) await page.waitForTimeout(50);
  };
}

async function runApp(browser, job, outDir, onlyPath, summary) {
  const { app, port } = job;
  const conf = APPS[app];
  const appDir = [`apps/myworld-${app}-ui-web`, `apps/myworld-${app}-web`].find((d) => existsSync(join(root, d)));
  if (!appDir || !conf) throw new Error(`앱을 찾을 수 없다: ${app}`);
  /* 의존성 캐시는 서버(포트)마다 따로 둔다. 같은 앱의 묶음들이 한 폴더를 같이 쓰면 서로의 묶음을 바꿔 놓는다(e2e-vite-server.mjs) */
  const vite = spawn(process.execPath, [join(root, 'scripts', 'e2e-vite-server.mjs'), join(root, appDir), String(port), join(root, appDir, 'node_modules', '.vite-e2e', String(port))], {
    cwd: join(root, appDir),
    env: { ...process.env, ...(conf.env ?? {}) },
    stdio: ['ignore', 'pipe', 'pipe'],
  });
  let viteLog = '';
  vite.stdout.on('data', (d) => { viteLog += d; });
  vite.stderr.on('data', (d) => { viteLog += d; });

  const errors = [];
  const failures = [];
  const external = new Set();
  const shots = [];
  const scenes = onlyPath ? [{ name: onlyPath.replace(/[^a-z0-9]+/gi, '-').replace(/^-|-$/g, '') || 'root', path: onlyPath }] : job.scenes;
  /* 실패 하나를 기록한다. 이 묶음의 첫 실패는 끝까지 기다리지 않고 바로 한 줄 찍는다 */
  const record = (failure) => {
    if (!failures.length) console.log(`  ✗ ${job.label} 첫 오류 (시작 뒤 ${failure.at}초): ${failure.messages[0]}`);
    failures.push(failure);
  };
  try {
    const base = `http://localhost:${port}`;
    await waitFor(base, 60).catch((e) => { throw new Error(`${e.message}\n${viteLog}`); });
    const users = {};
    /* 사용자는 시드까지 끝난 뒤에만 기억한다. 시드가 실패한 사용자를 뒤 장면이 그대로 쓰면 그 실패가 장면마다 되풀이된다 */
    const tokenFor = async (scene) => {
      if (scene.login === 'none' || scene.anonymous || (conf.anonymousOnly && !scene.login)) return null;
      const seedName = typeof scene.seed === 'string' ? scene.seed : app;
      const key = scene.user ? `user:${scene.user}` : `${scene.admin || conf.admin ? 'admin' : 'user'}${scene.seed ? `-seed-${seedName}` : ''}`;
      if (!users[key]) {
        const created = scene.user ? await conf.users[scene.user]() : await newUser(app, { admin: !!(scene.admin || conf.admin) });
        if (scene.seed) await SEED[seedName](created);
        users[key] = created;
      }
      return users[key];
    };
    scenesLoop: for (const scene of scenes) {
      let token;
      try {
        token = await tokenFor(scene);
      } catch (e) {
        const message = `[${app} ${scene.name}] 사용자·시드를 만들지 못해 이 장면을 건너뛰었다: ${scrubText(e.message.split('\n')[0])}`;
        errors.push(message);
        record(jobFailure(job.label, message, scene.name));
        continue;
      }
      const path = scene.path ?? '/';
      const url = token && !scene.login ? `${base}${path}${path.includes('?') ? '&' : '?'}accessToken=${encodeURIComponent(token)}${scene.hash ?? ''}` : `${base}${path}`;
      const mocked = !!(scene.mock || scene.mockAll || scene.fulfill);
      for (const v of variantsOf(scene)) {
        const tag = `${scene.name}/${v.name}`;
        if (overBudget()) {
          const message = `[${job.label}] 전체 예산 ${budgetMin}분을 넘겨 ${tag} 부터 건너뛰었다`;
          errors.push(message);
          record(jobFailure(job.label, message));
          break scenesLoop;
        }
        /*
         * 이 장면의 오류(일어난 순서). 장면마다 새 컨텍스트에서 시작하고, 무슨 일이 있어도(예외 포함) 닫고 다음 장면으로 간다.
         * 콘솔 오류와 실패한 요청은 오류로 세지 않는 장면(일부러 오류를 만든 화면)에서도 모아 두었다가, 그 장면이 실패하면 기록에 붙인다
         */
        const fail = [];
        const seen = { console: keeper(KEEP_CONSOLE), network: keeper(KEEP_NETWORK) };
        const file = join(outDir, `${app}-${scene.name}-${v.name}.png`);
        let context = null;
        let page = null;
        let shot = false;
        let stop = false;
        try {
          context = await newGuardedContext(browser, {
            viewport: v.mobile ? { width: scene.width ?? v.viewport.width, height: scene.height ?? v.viewport.height } : v.viewport, colorScheme: v.dark ? 'dark' : 'light',
            isMobile: !!v.mobile, hasTouch: !!v.mobile, deviceScaleFactor: v.mobile ? 2 : 1, locale: 'ko-KR', timezoneId: 'Asia/Seoul',
          }, prodRequests);
          /* plan index.html 이 동기로 읽는 카카오 SDK. CI에서 응답이 늦으면 첫 화면이 통째로 멈춘다. 앱은 window.Kakao 가 없으면 공유만 건너뛴다 */
          await context.route((u) => u.hostname === 'developers.kakao.com', (route) => route.fulfill({ status: 200, contentType: 'application/javascript', body: '' }));
          if (conf.sharedFonts) await context.route((u) => FONT_HOSTS.has(u.hostname), answerFont);
          /* 테마는 모든 앱이 @myworld/ui-common THEME_STORAGE_KEY('mwThemeMode') 하나로 캐시하고, 로그인하면 서버 값(themeModeCd)으로 덮어쓴다. 둘 다 맞춘다 */
          const themeMode = v.dark ? 'DARK' : 'LIGHT';
          if (token) await api('PUT', '/api/v1/users/me/preferences', { themeModeCd: themeMode }, token);
          await context.addInitScript((mode) => { try { localStorage.setItem('mwThemeMode', mode); } catch { /* 저장소 없음 */ } }, themeMode);
          if (scene.login === 'silent') await context.addCookies([await loginCookie(token)]);
          const silent = scene.login ? await holdSilentLogin(context) : null;
          /* 로그인 화면 앱은 이 묶음에서 떠 있지 않을 수 있다. 어디로 갔는지만 보므로 빈 자리를 지어내 답한다 */
          if (scene.login) {
            await context.route((u) => u.origin === AUTH_UI, (route) => route.fulfill({ status: 200, contentType: 'text/html; charset=utf-8', body: `<!doctype html><title>로그인</title><main>${LOGIN_STUB_TEXT}</main>` }));
          }
          watchExceptions(context, () => page, (text) => {
            keepLine(seen.console, `예외: ${text}`);
            fail.push(`[${app} ${tag}] 처리 안 된 예외: ${text}`);
          });
          page = await context.newPage();
          if (scene.mock) {
            await context.route(DATA[app], (route) => (scene.mock === 'error'
              ? route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, message: '일시적인 서버 오류', code: 'E2E500' }) })
              : new Promise(() => {})));
          }
          for (const f of scene.fulfill ?? []) {
            let calls = 0;
            await context.route((u) => f.match.test(u.pathname), (route) => {
              if (f.method && route.request().method() !== f.method) return route.fallback();
              if (f.respond) return f.respond(route, ++calls);
              const data = typeof f.data === 'function' ? f.data() : f.data;
              return f.problem
                ? route.fulfill({ status: f.status ?? 400, contentType: 'application/problem+json', body: JSON.stringify({ status: f.status ?? 400, ...f.problem }) })
                : route.fulfill({ status: f.status ?? 200, contentType: 'application/json', body: JSON.stringify({ success: true, data }) });
            });
          }
          if (scene.mockAll === 'error') await context.route(/localhost:80\d\d\/api\//, (route) => route.abort('connectionrefused'));
          /* 콘솔 오류와 실패한 요청은 일부러 오류를 만든 장면(mocked)에서는 세지 않는다. 처리 안 된 예외는 어느 장면에서든 화면이 죽은 것이라 센다 */
          const pageError = (message) => { if (!mocked) fail.push(`[${app} ${tag}] ${message}`); };
          if (scene.noRequest) {
            page.on('request', (r) => {
              if (scene.noRequest.test(new URL(r.url()).pathname)) fail.push(`[${app} ${tag}] 나가면 안 되는 요청: ${r.method()} ${r.url().split('?')[0]}`);
            });
          }
          const seenRequests = [];
          let counted = 0;
          if (scene.requestCount) page.on('request', (r) => { if (r.method() === scene.requestCount.method && scene.requestCount.match.test(new URL(r.url()).pathname)) counted += 1; });
          if (scene.expectRequest) page.on('request', (r) => { const u = new URL(r.url()); seenRequests.push(u.pathname + u.search); });
          /* 리소스 실패는 콘솔 문구에 URL이 없으므로 requestfailed로 URL을 잡아 로컬과 외부를 나눈다 */
          page.on('console', (m) => {
            if (m.type() !== 'error' || m.text().startsWith('Failed to load resource')) return;
            const text = scrubText(m.text());
            keepLine(seen.console, text);
            pageError(`console: ${text}`);
          });
          page.on('requestfailed', (r) => {
            const why = r.failure()?.errorText;
            const where = scrubTokens(scrubUrl(r.url()));
            if (why !== 'net::ERR_ABORTED') keepLine(seen.network, `${r.method()} ${where} ${why}`);
            if (isLocalHost(r.url())) {
              if (why !== 'net::ERR_ABORTED') pageError(`${why} ${where}`);
            } else if (!isProdUrl(r.url())) external.add(where);
          });
          page.on('response', (r) => {
            if (r.status() < 400) return;
            const where = scrubTokens(scrubUrl(r.url()));
            keepLine(seen.network, `${r.request().method()} ${where} → ${r.status()}`);
            if (r.status() >= 500 && isLocalHost(r.url())) pageError(`${r.status()} ${where}`);
          });
          /* load는 응답 없는 외부 리소스(폰트, CDN)에 묶여 CI에서 가끔 30초를 넘긴다. 첫 화면은 DOMContentLoaded까지만 필수로 기다리고, 한 번 다시 시도한다 */
          const answered = conf.ready ? watchAnswers(page) : null;
          let loaded = false;
          for (let attempt = 1; attempt <= 2 && !loaded; attempt++) {
            try {
              await page.goto(url, { waitUntil: 'domcontentloaded', timeout: 45000 });
              loaded = true;
            } catch (e) {
              if (attempt === 2) fail.push(`[${app} ${tag}] 페이지가 두 번 모두 45초 안에 열리지 않았다 (${e.name}). 이 앱의 남은 화면은 건너뛴다`);
            }
          }
          if (!loaded) {
            stop = true;
          } else {
            if (scene.login) {
              await (scene.login === 'silent' ? expectSilentLogin(page, silent, scene) : expectNoLogin(page, silent, scene, base));
            } else if (scene.mock === 'loading') {
              await page.waitForTimeout(1500);
            } else {
              await page.waitForLoadState('load', { timeout: 15000 }).catch(() => {});
              /* 조건이 끝내 맞지 않으면 뒤의 조작과 글 확인이 실패를 알린다 */
              if (conf.ready) await page.waitForFunction(conf.ready, null, { timeout: 15000 }).catch(() => {});
              /* 개발 모드는 첫 요청을 두 번 보낸다. 늦은 답이 조작한 화면을 되돌리지 않게 답이 모두 올 때까지 기다린다 */
              await (answered ? answered(500, 10000) : page.waitForLoadState('networkidle', { timeout: 4000 }).catch(() => {}));
              if (conf.sharedFonts) await fontsSettled(page);
              await page.waitForTimeout(600);
            }
            for (const a of scene.actions ?? []) {
              try {
                await act(page, a, v);
              } catch (e) {
                fail.push(`[${app} ${tag}] 조작 실패 ${JSON.stringify(a)}: ${scrubText(e.message.split('\n')[0])}`);
                break;
              }
            }
            if (scene.expectRequest) {
              await page.waitForLoadState('networkidle', { timeout: 4000 }).catch(() => {});
              for (const want of scene.expectRequest) {
                if (!seenRequests.some((u) => want.test(u))) fail.push(`[${app} ${tag}] 나가야 할 요청이 없다: ${want}`);
              }
            }
            if (scene.requestCount && counted !== scene.requestCount.count) fail.push(`[${app} ${tag}] ${scene.requestCount.method} ${scene.requestCount.match} 요청이 ${counted}번 나갔다(${scene.requestCount.count}번이어야 한다)`);
            if (scene.expectText || scene.noText) {
              const text = await page.locator('body').innerText().catch(() => '');
              const title = await page.title().catch(() => '');
              for (const want of [scene.expectText ?? []].flat()) {
                if (!text.includes(want)) fail.push(`[${app} ${tag}] 보여야 할 글이 없다: ${want}`);
              }
              for (const no of scene.noText ?? []) {
                if (text.includes(no) || title.includes(no)) fail.push(`[${app} ${tag}] 보이면 안 되는 글: ${no}`);
              }
            }
            const metrics = await Promise.race([
              page.evaluate(measurePage),
              new Promise((_, reject) => setTimeout(() => reject(new Error('measurePage 10초 초과')), 10000).unref()),
            ]).catch(() => ({ overflowX: 0, smallTargets: [] }));
            const scrolled = (scene.actions ?? []).some((a) => a.scroll !== undefined);
            await page.screenshot({ path: file, fullPage: !scrolled, timeout: 20000, ...shotMask(conf, page) });
            shot = true;
            shots.push(file);
            summary.push({ app, scene: scene.name, variant: v.name, file: file.slice(root.length + 1).replace(/\\/g, '/'), ...metrics });
          }
        } catch (e) {
          fail.push(`[${app} ${tag}] 장면을 끝내지 못했다: ${scrubText(String(e?.message ?? e).split('\n')[0])}`);
        } finally {
          if (fail.length) {
            /* 스크린샷을 찍기 전에 멈췄으면 보이는 화면만이라도 남긴다 */
            if (!shot && page) shot = await page.screenshot({ path: file, timeout: 5000, ...shotMask(conf, page) }).then(() => true, () => false);
            record({
              label: job.label, scene: scene.name, variant: v.name, at: sinceStart(),
              url: page ? scrubUrl(page.url()) : null, errors: fail.length, messages: fail.slice(0, KEEP_MESSAGES),
              console: seen.console, network: seen.network,
              screenshot: shot ? file.slice(root.length + 1).replace(/\\/g, '/') : null,
            });
            errors.push(...fail);
          }
          await context?.close().catch(() => {});
        }
        if (stop) break scenesLoop;
      }
    }
  } finally {
    /* vite가 막 뜬 직후 앱이 바로 실패하면 vite가 띄운 esbuild가 남아 stdout 파이프를 잡고 있어 이 스크립트가 끝나지 않는다(CI 30분 대기).
       파이프를 닫고 자식을 놓아 준 뒤 끝낸다 */
    vite.stdout.destroy();
    vite.stderr.destroy();
    vite.unref();
    vite.kill();
  }
  return { app, shots, errors, external, failures };
}

/* 전체 예산. 넘기면 남은 앱·화면을 건너뛰고 그때까지 찍은 것과 오류를 남긴 채 종료 코드 1 */
const budgetMin = Number(process.env.E2E_SCREENS_BUDGET_MIN) || 15;
const startedAt = Date.now();
const overBudget = () => Date.now() - startedAt > budgetMin * 60000;

/*
 * 이 스크립트에서 바뀐 줄(새 파일 기준 줄 번호) → 그 줄이 영향을 주는 앱 집합. 정할 수 없으면 null(전체).
 * APPS.<앱> 안의 줄은 그 앱, 맨 위 상수·함수는 그것을 쓰는 곳을 따라가 APPS 의 한 앱 안에서만 쓰이면 그 앱이다.
 * 실행기(runApp, main 등)나 여러 앱이 같이 쓰는 것에 닿으면 null.
 */
export function screensScriptOwners(source, changedLines) {
  const lines = source.split('\n');
  const regions = [];
  for (let i = 0; i < lines.length; i++) {
    const l = lines[i];
    if (!l || /^[\s})\]]/.test(l) || /^(\/\*|\/\/)/.test(l)) continue;
    const name = l.match(/^(?:export\s+)?(?:const|let|var|async\s+function|function)\s+([A-Za-z_$][\w$]*)/)?.[1] ?? null;
    regions.push({ start: i, name });
  }
  /* 줄 → 영역. 영역 바로 위 주석·빈 줄은 그 영역에 붙인다 */
  const regionAt = (i) => {
    let j = i;
    while (j < lines.length && (lines[j] === '' || /^(\/\*| \*|\/\/)/.test(lines[j])) && !regions.some((r) => r.start === j)) j++;
    let found = null;
    for (const r of regions) if (r.start <= j) found = r;
    return found;
  };
  const appsRegion = regions.find((r) => r.name === 'APPS');
  const appsEnd = appsRegion ? (regions[regions.indexOf(appsRegion) + 1]?.start ?? lines.length) : -1;
  const appAt = (i) => {
    if (!appsRegion || i < appsRegion.start || i >= appsEnd) return undefined;
    let app = null;
    for (let k = appsRegion.start; k <= i; k++) app = lines[k].match(/^ {2}([a-z0-9]+): \{/)?.[1] ?? app;
    return app;
  };
  const memo = new Map();
  const ownersOfRegion = (region, seen = new Set()) => {
    if (memo.has(region)) return memo.get(region);
    if (!region?.name || region === appsRegion || seen.has(region)) return null;
    seen.add(region);
    const end = regions[regions.indexOf(region) + 1]?.start ?? lines.length;
    /* obj.NAME 같은 속성 접근은 빼고, ...NAME 펼침은 센다 */
    const re = new RegExp(`(?<![\\w$])(?<![^.]\\.)${region.name.replace(/\$/g, '\\$')}\\b`);
    const out = new Set();
    let refs = 0;
    for (let i = 0; i < lines.length; i++) {
      if (i >= region.start && i < end) continue;
      if (!re.test(lines[i].replace(/\/\*.*?\*\//g, '').replace(/^\s*(\*|\/\/).*$/, ''))) continue;
      refs++;
      const app = appAt(i);
      const got = app !== undefined ? (app ? new Set([app]) : null) : ownersOfRegion(regionAt(i), seen);
      if (!got) { memo.set(region, null); seen.delete(region); return null; }
      for (const a of got) out.add(a);
    }
    seen.delete(region);
    const result = refs ? out : null;
    memo.set(region, result);
    return result;
  };
  const owners = new Set();
  for (const n of changedLines) {
    const i = Math.min(Math.max(n - 1, 0), lines.length - 1);
    const app = appAt(i);
    const got = app !== undefined ? (app ? new Set([app]) : null) : ownersOfRegion(regionAt(i));
    if (!got) return null;
    for (const a of got) owners.add(a);
  }
  return owners;
}

/* 화면 e2e가 앱마다 띄우는 dev 서버. verify-scope.mjs 는 이 파일을 화면 스크립트로 알지 못하므로 여기서 전체로 고른다 */
const VITE_SERVER_SCRIPT = 'scripts/e2e-vite-server.mjs';

/*
 * 바뀐 파일 목록 → { all, apps, reason }. apps 는 APPS 순서.
 * screensOwners 는 scripts/e2e-screens.mjs 가 바뀌었을 때 그 변경이 닿는 앱 집합(null 이면 전체)
 */
export function selectApps(files, screensOwners = null, layout = repoLayout()) {
  const apps = new Set();
  const all = (reason) => ({ all: true, apps: Object.keys(APPS), reason });
  for (const f of files.map((x) => x.replace(/\\/g, '/'))) {
    const c = classify(f, layout);
    if (f === VITE_SERVER_SCRIPT) return all(`${f} 가 바뀌었다(화면 e2e가 앱마다 띄우는 dev 서버)`);
    if (c.unit === 'screens') {
      if (!screensOwners) return all(`${f} 의 실행기·공통 부분이 바뀌었다`);
      for (const a of screensOwners) apps.add(a);
      continue;
    }
    if (c.screensAll) return all(`${f} 가 바뀌었다(${c.why})`);
    if (c.unit === 'all' && f.startsWith('apps/')) return all(`${f} 는 화면 목록(APPS)의 어느 앱인지 정할 수 없다`);
    if (c.unit !== 'web') continue;
    const app = c.name.match(/^myworld-([a-z0-9]+)-(?:ui-)?web$/)?.[1];
    if (!app || !APPS[app]) return all(`${f} 는 화면 목록(APPS)의 어느 앱인지 정할 수 없다`);
    apps.add(app);
  }
  const picked = Object.keys(APPS).filter((a) => apps.has(a));
  return picked.length
    ? { all: false, apps: picked, reason: `바뀐 앱: ${picked.join(', ')}` }
    : { all: false, apps: [], reason: '화면을 그리는 파일(apps/<앱>/, 공통 UI, 루트 npm 파일, 화면 e2e 스크립트)이 바뀌지 않았다' };
}

/* 바뀐 파일(verify-scope.mjs 의 changedSince)에, 이 스크립트가 바뀌었으면 그 변경이 닿는 앱 집합을 더한다. 기준을 못 찾으면 null */
function changedFiles() {
  const changed = changedSince();
  if (!changed) return null;
  const { base, head, range, files } = changed;
  try {
    let screensOwners = null;
    if (files.includes('scripts/e2e-screens.mjs')) {
      const source = head ? git('show', `${head}:scripts/e2e-screens.mjs`) : readFileSync(fileURLToPath(import.meta.url), 'utf8');
      const hunks = git('diff', '--no-renames', '-U0', ...range, '--', 'scripts/e2e-screens.mjs');
      const changedLines = [];
      for (const m of hunks.matchAll(/^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@/gm)) {
        const start = Number(m[1]);
        const count = m[2] === undefined ? 1 : Number(m[2]);
        if (count === 0) changedLines.push(start, start + 1);
        for (let k = 0; k < count; k++) changedLines.push(start + k);
      }
      screensOwners = screensScriptOwners(source.replace(/\r\n/g, '\n'), changedLines);
    }
    return { base, files, screensOwners };
  } catch {
    return null;
  }
}

function pickChanged() {
  const forced = forcedAllReason(process.env, { screens: true });
  if (forced) return { all: true, apps: Object.keys(APPS), reason: forced };
  const changed = changedFiles();
  if (!changed) return { all: true, apps: Object.keys(APPS), reason: 'main과의 기준 커밋을 하나로 정하지 못했다(얕은 clone, 기준 없음, 교차 merge)' };
  const picked = selectApps(changed.files, changed.screensOwners);
  return { ...picked, reason: `${picked.reason} (기준 ${changed.base.slice(0, 9)}, 바뀐 파일 ${changed.files.length}개)` };
}

/* 장면 하나의 예상 장 수 */
const shotsOf = (scene) => variantsOf(scene).length;
/* 예상 장 수가 이보다 많은 앱은 묶음으로 나눈다. 묶음은 최대 3개 */
const SPLIT_OVER = 30;
const SPLIT_PORT_BASE = 5190;

/* 장면을 순서대로 parts 묶음으로, 장 수가 고르게 */
export function splitScenes(scenes, parts) {
  const total = shotsIn(scenes);
  const chunks = [[]];
  let acc = 0;
  for (const s of scenes) {
    const k = chunks.length;
    if (k < parts && chunks[k - 1].length && acc >= (total * k) / parts) chunks.push([]);
    chunks[chunks.length - 1].push(s);
    acc += shotsOf(s);
  }
  return chunks;
}

const shotsIn = (scenes) => scenes.reduce((n, s) => n + shotsOf(s), 0);

/* CI job 하나가 맡을 장 수와 job 의 최대 개수 */
const SHARD_SHOTS = 90;
const SHARD_MAX = 4;
/* 예상 장 수가 이 이하인 앱은 나누지 않고 한 shard 에 통째로 넣는다(shard 마다 dev 서버와 시드 사용자를 새로 만드는 값을 아낀다) */
const SHARD_WHOLE = 60;
export const shardCount = (shots) => Math.min(SHARD_MAX, Math.ceil(shots / SHARD_SHOTS));

/* 고른 앱 → [{ app, scenes }]. APPS 순서 */
const wholeApps = (apps) => apps.map((app) => ({ app, scenes: APPS[app].scenes }));

/*
 * 고른 앱의 장면을 count 개의 shard 로 나눈다 → [[{ app, scenes }]]. 어느 컴퓨터에서 계산해도 결과가 같다.
 * 작은 앱(통째로)을 큰 것부터, 그 뒤에 큰 앱의 장면을 하나씩, 예상 장 수가 가장 적은 shard 에 넣는다. 앱 안의 장면 순서는 그대로다
 */
export function shardScenes(apps, count) {
  const shards = Array.from({ length: count }, () => ({ shots: 0, byApp: new Map() }));
  const put = (app, scenes) => {
    const to = shards.reduce((least, s) => (s.shots < least.shots ? s : least));
    to.shots += shotsIn(scenes);
    to.byApp.set(app, [...(to.byApp.get(app) ?? []), ...scenes]);
  };
  const sized = wholeApps(apps).map((a) => ({ ...a, shots: shotsIn(a.scenes) }));
  for (const a of sized.filter((x) => x.shots <= SHARD_WHOLE).sort((x, y) => y.shots - x.shots)) put(a.app, a.scenes);
  for (const a of sized.filter((x) => x.shots > SHARD_WHOLE)) for (const s of a.scenes) put(a.app, [s]);
  return shards.map((s) => apps.filter((app) => s.byApp.has(app)).map((app) => ({ app, scenes: s.byApp.get(app) })));
}

/* '2/4' → { index: 2, count: 4 }. 모양이 틀리면 null */
export function parseShard(text) {
  const m = /^([1-9])\/([1-9])$/.exec(text ?? '');
  if (!m) return null;
  const [index, count] = [Number(m[1]), Number(m[2])];
  return index <= count && count <= SHARD_MAX ? { index, count } : null;
}

/* 큐에 넣을 일. 앱이거나 앱의 장면 묶음. 예상 장 수가 큰 순서. picked 는 [{ app, scenes }] */
export function buildJobs(picked) {
  const jobs = [];
  let nextPort = SPLIT_PORT_BASE;
  for (const { app, scenes } of picked) {
    const { port } = APPS[app];
    const shots = shotsIn(scenes);
    const parts = shots > SPLIT_OVER ? Math.min(3, Math.ceil(shots / SPLIT_OVER)) : 1;
    const chunks = parts > 1 ? splitScenes(scenes, parts) : [scenes];
    chunks.forEach((chunkScenes, i) => {
      jobs.push({
        app, part: i + 1, scenes: chunkScenes, port: i === 0 ? port : nextPort++,
        label: chunks.length > 1 ? `${app} 묶음 ${i + 1}/${chunks.length}` : app,
        expected: shotsIn(chunkScenes),
      });
    });
  }
  return jobs.sort((a, b) => b.expected - a.expected);
}

/* 진짜 브라우저로 본다. 스택도 네트워크도 쓰지 않는다 */
async function selfTestExceptions() {
  const { chromium } = require('playwright');
  const browser = await chromium.launch();
  try {
    const context = await newGuardedContext(browser);
    const seen = [];
    let page = null;
    watchExceptions(context, () => page, (text) => seen.push(text));
    page = await context.newPage();
    await page.setContent('<button>새 창</button>');
    await page.evaluate(() => {
      setTimeout(() => { throw new Error('지어낸 화면 예외'); }, 0);
      Promise.reject(new Error('지어낸 거절'));
      Promise.reject(new Error('잡은 거절')).catch(() => {});
      document.querySelector('button').onclick = () => {
        const w = window.open('about:blank');
        w.document.write('<script>setTimeout(() => { throw new Error("지어낸 새 창 예외"); }, 0)</' + 'script>');
      };
    });
    await page.click('button');
    for (const until = Date.now() + 5000; seen.length < 3 && Date.now() < until;) await page.waitForTimeout(50);
    await page.waitForTimeout(300);
    assert.deepEqual([...seen].sort(), ['지어낸 거절', '지어낸 새 창 예외 (새 창 about:blank)', '지어낸 화면 예외'].map((t) => t.replace('about:blank', scrubUrl('about:blank'))).sort(),
      '화면과 새 창의 예외를 한 번씩만 센다');
    console.log('  처리 안 된 예외: 화면 2건, 새 창 1건을 한 번씩');
  } finally {
    await browser.close();
  }
}

async function selfTest() {
  const late = Date.parse('2026-12-14T16:30:00Z');
  const day = Date.parse('2026-12-15T03:00:00Z');
  for (const now of [late, day]) {
    assert.equal(kstDateTime(0, 9, now), '2026-12-15T09:00:00', `${new Date(now).toISOString()} 의 KST 오늘`);
    assert.equal(kstDateTime(1, 10, now), '2026-12-16T10:00:00');
    assert.equal(kstDateTime(-2, 13, now), '2026-12-13T13:00:00');
    assert.equal(kstDateTime(0, 24, now), '2026-12-16T00:00:00');
  }
  assert.equal(kstDateTime(0, 9, Date.parse('2026-12-31T15:00:00Z')), '2027-01-01T09:00:00');
  console.log('  UTC 2026-12-14T16:30Z →', kstDateTime(0, 9, late));
  console.log('  UTC 2026-12-15T03:00Z →', kstDateTime(0, 9, day));
  const png = solidPng([1, 2, 3], 4, 2);
  assert.deepEqual([...png.subarray(0, 8)], [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a], 'PNG 서명');
  assert.equal(png.readUInt32BE(16), 4);
  assert.equal(png.readUInt32BE(20), 2);
  const heic = fakeHeic();
  assert.equal(heic.subarray(4, 12).toString('ascii'), 'ftypheic', 'HEIC ftyp 상자');

  const pick = (files) => selectApps(files);
  assert.deepEqual(pick(['apps/myworld-yuunnmy-ui-web/src/App.jsx']).apps, ['yuunnmy'], 'yuunnmy 화면만');
  assert.deepEqual(pick(['apps/myworld-home-web/index.html', 'apps/myworld-plan-ui-web/src/x.jsx']).apps, ['home', 'plan'], '두 앱');
  assert.equal(pick(['apps/myworld-ui-common/src/tokens.css', 'apps/myworld-plan-ui-web/a.jsx']).all, true, '공통 UI는 전체');
  assert.equal(pick(['package-lock.json']).all, true, '루트 lock은 전체');
  assert.equal(pick(['scripts/e2e-screens.mjs']).all, true, '이 스크립트는 전체');
  assert.equal(pick(['scripts/e2e-vite-server.mjs', 'docs/README.md']).all, true, 'dev 서버 보조 파일은 전체');
  assert.equal(pick(['apps/myworld-new-ui-web/src/x.jsx']).all, true, 'APPS에 없는 앱은 전체');
  assert.equal(pick(['apps/README.md']).all, true, 'apps/ 아래 애매한 경로는 전체');
  const none = pick(['myworld-yuunnmy/internal/app/review.go', 'docs/README.md', 'apps/myworld-yuunnmy-autopost/app.py', 'scripts/e2e-smoke.mjs']);
  assert.deepEqual([none.all, none.apps], [false, []], '서비스·문서·autopost만 바뀌면 건너뜀');
  console.log('  선택: yuunnmy 화면 →', pick(['apps/myworld-yuunnmy-ui-web/src/App.jsx']).apps.join(','),
    '| ui-common →', pick(['apps/myworld-ui-common/src/index.js']).all ? '전체' : '?',
    '| 서비스만 →', none.apps.length ? '?' : '건너뜀');

  const self = readFileSync(fileURLToPath(import.meta.url), 'utf8').replace(/\r\n/g, '\n').split('\n');
  const lineOf = (needle) => self.findIndex((l) => l.includes(needle)) + 1;
  const ownersAt = (needle) => screensScriptOwners(self.join('\n'), [lineOf(needle)]);
  assert.deepEqual([...ownersAt("name: 'photo-heic-placeholder'")], ['yuunnmy'], 'APPS.yuunnmy 장면 줄은 yuunnmy');
  assert.deepEqual([...ownersAt("name: 'day-sheet'")], ['plan'], 'APPS.plan 장면 줄은 plan');
  /* 찾는 글에 상수 이름을 쓰면 이 검사 자체가 그 이름을 쓰는 곳이 되므로 값의 일부로 찾는다 */
  assert.deepEqual([...ownersAt('fake-sponsor-code/campaign')], ['yuunnmy'], 'yuunnmy 장면만 쓰는 지어낸 값은 yuunnmy');
  assert.equal(ownersAt('const VARIANTS = ['), null, '모든 앱이 쓰는 값은 전체');
  assert.equal(ownersAt('async function act(page'), null, '실행기는 전체');
  assert.deepEqual(selectApps(['scripts/e2e-screens.mjs', 'myworld-yuunnmy/a.go'], new Set(['yuunnmy'])).apps, ['yuunnmy'], '장면만 바뀐 스크립트');
  assert.equal(selectApps(['scripts/e2e-screens.mjs'], null).all, true, '실행기가 바뀐 스크립트는 전체');

  const jobs = buildJobs(wholeApps(Object.keys(APPS)));
  for (const app of Object.keys(APPS)) {
    const mine = jobs.filter((j) => j.app === app).sort((a, b) => a.part - b.part);
    assert.deepEqual(mine.flatMap((j) => j.scenes.map((s) => s.name)), APPS[app].scenes.map((s) => s.name), `${app} 묶음을 합치면 원래 장면과 같다`);
  }
  const ports = jobs.map((j) => j.port);
  assert.equal(new Set(ports).size, ports.length, '묶음 포트가 겹치지 않는다');
  for (let i = 1; i < jobs.length; i++) assert.ok(jobs[i - 1].expected >= jobs[i].expected, '큐는 예상 장 수가 큰 순서');
  const totalShots = Object.values(APPS).reduce((n, c) => n + c.scenes.reduce((m, s) => m + shotsOf(s), 0), 0);
  assert.equal(jobs.reduce((n, j) => n + j.expected, 0), totalShots, '묶음 예상 장 수 합계');

  /* shard 를 합치면 원래 장면과 같다: 전체, 앱 하나씩, 작은 앱만 */
  const every = Object.keys(APPS);
  const small = every.filter((a) => shotsIn(APPS[a].scenes) <= SHARD_WHOLE);
  const keysOf = (picked) => picked.flatMap(({ app, scenes }) => scenes.map((s) => `${app}/${s.name}`));
  for (const apps of [every, small, ...every.map((a) => [a])]) {
    const want = keysOf(wholeApps(apps));
    assert.equal(new Set(want).size, want.length, `${apps}: 장면 이름이 겹치지 않는다`);
    for (let count = 1; count <= SHARD_MAX; count++) {
      const shards = shardScenes(apps, count);
      assert.equal(shards.length, count);
      assert.deepEqual(shards.flatMap(keysOf).sort(), [...want].sort(), `${apps}: shard ${count}개를 합치면 원래 장면과 같다`);
      for (const shard of shards) {
        for (const { app, scenes } of shard) assert.deepEqual(scenes, APPS[app].scenes.filter((s) => scenes.includes(s)), `${app}: shard 안에서도 장면 순서가 그대로다`);
        assert.deepEqual(keysOf(buildJobs(shard)).sort(), keysOf(shard).sort(), 'shard 의 큐는 그 shard 의 장면 전부다');
      }
    }
  }
  const sizes = (apps, count) => shardScenes(apps, count).map((shard) => shard.reduce((n, a) => n + shotsIn(a.scenes), 0));
  for (let count = 2; count <= SHARD_MAX; count++) {
    const n = sizes(every, count);
    assert.ok(Math.max(...n) - Math.min(...n) <= VARIANTS.length, `전체를 ${count}개로 나누면 장 수가 고르다: ${n}`);
  }
  assert.deepEqual([0, 1, 90, 91, 180, 181, 276, 460, 5000].map(shardCount), [0, 1, 1, 2, 2, 3, 4, 4, 4], '장 수마다 나눌 개수');
  assert.deepEqual(parseShard('2/4'), { index: 2, count: 4 });
  for (const bad of ['0/4', '5/4', '1/5', '1', '1/', '', undefined, '1/4x', '01/4']) assert.equal(parseShard(bad), null, `틀린 --shard: ${bad}`);
  console.log(`  shard: 전체 ${totalShots}장 → ${[1, 2, 3, 4].map((c) => sizes(every, c).join('+')).join(' | ')}`);

  /* 로그인이 있는 앱은 모두 두 로그인 길을 지나고, 어떻게 나눠도 그 장면이 빠지지 않는다 */
  const withLogin = every.filter((a) => a !== 'auth');
  for (const app of withLogin) {
    for (const login of ['silent', 'none']) {
      const own = APPS[app].scenes.filter((s) => s.login === login);
      assert.equal(own.length, 1, `${app}: login: '${login}' 장면이 하나 있어야 한다`);
      assert.equal(shotsOf(own[0]), 1, `${app}: 로그인 장면은 한 장`);
      assert.ok(!own[0].mock && !own[0].mockAll && !own[0].fulfill, `${app}: 로그인 장면은 응답을 지어내지 않는다(지어내면 콘솔 오류를 세지 않는다)`);
    }
  }
  for (let count = 1; count <= SHARD_MAX; count++) {
    const n = shardScenes(every, count).flatMap((shard) => shard.flatMap((a) => a.scenes)).filter((s) => s.login).length;
    assert.equal(n, withLogin.length * 2, `shard ${count}개를 합치면 로그인 장면이 모두 있다`);
  }
  console.log(`  로그인 길: ${withLogin.join(', ')} × silent, none`);

  /* 기록에는 토큰·쿼리 값이 남지 않는다. 값은 모두 지어낸 것이고, 토큰 모양 글자는 여기서 조립한다(저장소에 토큰처럼 보이는 글자를 두지 않는다) */
  const fakeJwt = [`eyJ${'a'.repeat(12)}`, 'b'.repeat(16), 'c'.repeat(12)].join('.');
  assert.equal(scrubUrl(`http://localhost:5179/reviews/01JFAKE?accessToken=${fakeJwt}&q=지어낸#frag`), 'http://localhost:5179/reviews/01JFAKE?…', '주소는 출처와 경로만');
  assert.equal(scrubUrl('http://localhost:8080/api/v1/x'), 'http://localhost:8080/api/v1/x', '쿼리 없는 주소는 그대로');
  assert.equal(scrubUrl('/api/v1/x?token=abc'), '/api/v1/x', '읽을 수 없는 주소도 쿼리를 뗀다');
  const noisy = scrubText(`GET http://localhost:8080/api/v1/places?query=지어낸 failed, /?accessToken=${fakeJwt} Authorization: Bearer ${fakeJwt} raw ${fakeJwt} token=abcdef123`);
  for (const secret of [fakeJwt, '지어낸', 'abcdef123', 'query=']) assert.ok(!noisy.includes(secret), `기록에 남으면 안 되는 값: ${secret} ← ${noisy}`);
  assert.ok(noisy.includes('http://localhost:8080/api/v1/places?…'), '경로는 남는다');
  assert.equal(scrubText('locator.click: Timeout 5000ms exceeded.'), 'locator.click: Timeout 5000ms exceeded.', '주소가 없는 글은 그대로');

  /* 첫 오류 하나만 풀어 쓰고 뒤따른 실패는 수만 남긴다 */
  const failed = (label, scene, at, extra = {}) => ({
    label, scene, variant: 'mobile-light', at, url: 'http://localhost:5191/', errors: 2, messages: [`[${scene}] 조작 실패`, `[${scene}] 보여야 할 글이 없다`],
    console: { total: 0, lines: [], keep: 5 }, network: { total: 0, lines: [], keep: 8 }, screenshot: `shots/${scene}.png`, ...extra,
  });
  const report = failureReport([
    ...Array.from({ length: 40 }, (_, i) => failed('가짜 묶음 2/2', `late-${i}`, 300 + i)),
    failed('가짜 묶음 2/2', 'first-scene', 120, {
      console: { total: 12, lines: ['Warning: Invalid hook call.'], keep: 5 }, network: { total: 1, lines: ['GET http://localhost:5191/x.js → 504'], keep: 8 },
    }),
    failed('가짜 묶음 1/2', 'other-job', 200),
    { label: '가짜 앱', scene: null, variant: null, at: 400, url: null, errors: 1, messages: ['[가짜 앱] 서버가 뜨지 않았다'], console: null, network: null, screenshot: null },
  ]);
  assert.equal(report[0], '  첫 오류 [가짜 묶음 2/2] first-scene/mobile-light (시작 뒤 120초)', '가장 먼저 난 실패가 맨 위');
  assert.ok(report.includes('    콘솔 오류 12건, 처음 1줄:') && report.includes('      GET http://localhost:5191/x.js → 504') && report.includes('    스크린샷: shots/first-scene.png'), '첫 오류의 콘솔·요청·스크린샷');
  assert.ok(report.includes('    뒤따른 실패 40개 장면, 오류 80건: late-0/mobile-light, late-1/mobile-light, late-2/mobile-light, late-3/mobile-light, late-4/mobile-light, late-5/mobile-light 외 34개'), '뒤따른 실패는 수와 이름 몇 개만');
  assert.equal(report.filter((l) => l.includes('조작 실패')).length, 2, '오류 문구는 묶음마다 첫 실패의 한 줄뿐');
  assert.ok(report.includes('  다른 묶음의 첫 오류 [가짜 앱] (시작 뒤 400초)'), '장면 밖 오류도 남는다');
  assert.ok(report.length < 30, `실패 41개 장면의 보고가 ${report.length}줄`);
  console.log(`  실패 보고: 실패 43개 장면 → ${report.length}줄`);

  console.log(`  큐: ${jobs.map((j) => `${j.label}(${j.expected}장, :${j.port})`).join(' ')} = ${totalShots}장`);
  await selfTestExceptions();
  console.log('✓ e2e-screens 자체 검사 통과');
}

/* GITHUB_OUTPUT 이 있으면(CI) 값을 적는다 */
const ciOutput = (values) => {
  if (process.env.GITHUB_OUTPUT) appendFileSync(process.env.GITHUB_OUTPUT, Object.entries(values).map(([k, v]) => `${k}=${v}\n`).join(''));
};

async function main(args) {
  const dryRun = args.includes('--dry-run');
  const planOnly = args.includes('--plan');
  let shard = null;
  const shardAt = args.indexOf('--shard');
  if (shardAt >= 0) {
    shard = parseShard(args[shardAt + 1]);
    if (!shard || !['--all', '--changed'].includes(args[0])) {
      console.error(`--shard 는 --changed 나 --all 뒤에 i/n 으로 쓴다(1 ≤ i ≤ n ≤ ${SHARD_MAX}): ${args.join(' ')}`);
      process.exit(2);
    }
    args = args.filter((_, i) => i !== shardAt && i !== shardAt + 1);
  }
  args = args.filter((a) => a !== '--dry-run' && a !== '--plan');
  const all = args[0] === '--all';
  const changed = args[0] === '--changed';
  const [appArg, pathArg] = all || changed ? [] : args;
  if (!all && !changed && !appArg) {
    console.error('사용법: node scripts/e2e-screens.mjs --changed | --all | <앱> [경로] | --self-test');
    process.exit(2);
  }
  if (!all && !changed && !APPS[appArg]) {
    console.error(`앱을 찾을 수 없다: ${appArg} (있는 앱: ${Object.keys(APPS).join(', ')})`);
    process.exit(2);
  }
  let apps = all ? Object.keys(APPS) : [appArg];
  if (changed) {
    const picked = pickChanged();
    console.log(`  고른 앱: ${picked.all ? '전체' : picked.apps.join(', ') || '없음'} — ${picked.reason}`);
    if (!picked.apps.length && !planOnly && !shard) {
      console.log('- 화면 e2e 건너뜀: 화면이 바뀌지 않았다. 전체를 돌리려면 E2E_SCREENS_ALL=1 npm run verify:e2e 또는 node scripts/e2e-screens.mjs --all');
      return;
    }
    apps = picked.apps;
  }
  const totalShots = apps.reduce((n, a) => n + shotsIn(APPS[a].scenes), 0);
  if (planOnly) {
    const count = shardCount(totalShots);
    console.log(`  화면 ${totalShots}장 → job ${count}개${count ? ` (예상 ${shardScenes(apps, count).map((s) => `${s.reduce((n, a) => n + shotsIn(a.scenes), 0)}장`).join(', ')})` : ''}`);
    ciOutput({ count, shots: totalShots, list: JSON.stringify(Array.from({ length: Math.max(count, 1) }, (_, i) => i + 1)) });
    return;
  }
  const expect = process.env.E2E_SCREENS_EXPECT;
  if (shard && expect && !/^(0|[1-9]\d{0,3})$/.test(expect)) {
    console.error('✗ E2E_SCREENS_EXPECT 는 네 자리까지의 장 수다');
    process.exit(1);
  }
  if (shard && expect && Number(expect) !== totalShots) {
    console.error(`✗ 나누기를 정한 job 은 ${expect}장을 골랐는데 여기서는 ${totalShots}장이다. 이대로 나누면 빠지는 장면이 생긴다`);
    process.exit(1);
  }
  const picked = shard ? shardScenes(apps, shard.count)[shard.index - 1] : wholeApps(apps);
  if (shard) console.log(`  shard ${shard.index}/${shard.count}: 전체 ${totalShots}장 가운데 ${picked.reduce((n, a) => n + shotsIn(a.scenes), 0)}장`);
  if (dryRun) {
    for (const j of buildJobs(picked)) console.log(`  큐: ${j.label} 예상 ${j.expected}장, 포트 ${j.port}`);
    return;
  }

  const stamp = new Date().toISOString().replace(/[:.]/g, '-');
  const outDir = join(root, '.dev', 'evidence', 'screens', shard ? `${stamp}-shard-${shard.index}-of-${shard.count}` : stamp);
  mkdirSync(outDir, { recursive: true });
  const { chromium } = require('playwright');
  const browser = await chromium.launch();
  const summary = [];
  const results = [];
  /* 앱·묶음마다 포트가 달라 동시에 돌려도 된다. 한 번에 셋까지, 예상 장 수가 큰 것부터. 경로 하나만 볼 때는 나누지 않는다 */
  const queue = pathArg ? [{ app: appArg, port: APPS[appArg].port, label: appArg, scenes: APPS[appArg].scenes }] : buildJobs(picked);
  async function worker() {
    while (queue.length) {
      const job = queue.shift();
      const { app, label } = job;
      if (overBudget()) {
        const message = `[${label}] 전체 예산 ${budgetMin}분을 넘겨 건너뛰었다`;
        results.push({ app, shots: [], errors: [message], external: new Set(), failures: [jobFailure(label, message)] });
        continue;
      }
      const t0 = Date.now();
      console.log(`  ▶ ${label} 시작${job.expected ? ` (예상 ${job.expected}장)` : ''}`);
      let r;
      try {
        r = await runApp(browser, job, outDir, pathArg, summary);
      } catch (e) {
        const message = `[${label}] ${scrubText(e.message)}`;
        r = { app, shots: [], errors: [message], external: new Set(), failures: [jobFailure(label, message)] };
      }
      results.push(r);
      console.log(`  ■ ${label} 끝: ${r.shots.length}장, ${Math.round((Date.now() - t0) / 1000)}초${r.errors.length ? `, 오류 ${r.errors.length}건` : ''}`);
    }
  }
  await Promise.all([worker(), worker(), worker()]);
  await browser.close();

  summary.sort((a, b) => a.file.localeCompare(b.file));
  writeFileSync(join(outDir, 'summary.json'), JSON.stringify(summary, null, 2));

  if (shard) ciOutput({ [`shots_${shard.index}`]: summary.length });
  const errors = results.flatMap((r) => r.errors);
  const failures = results.flatMap((r) => r.failures).sort((a, b) => a.at - b.at);
  if (failures.length) writeFileSync(join(outDir, 'failures.json'), JSON.stringify(failures, null, 2));
  const external = new Set(results.flatMap((r) => [...r.external]));
  const perApp = new Map();
  for (const r of results) perApp.set(r.app, (perApp.get(r.app) ?? 0) + r.shots.length);
  for (const [app, n] of [...perApp].sort(([a], [b]) => a.localeCompare(b))) console.log(`  📸 ${app}: ${n}장`);
  console.log(`  폴더: ${outDir}`);
  console.log(`  걸린 시간: ${Math.round((Date.now() - startedAt) / 1000)}초 (예산 ${budgetMin}분)`);
  const overflow = summary.filter((s) => s.overflowX);
  if (overflow.length) {
    console.log(`  ⚠ 가로 넘침 ${overflow.length}장 (summary.json):`);
    for (const s of overflow.slice(0, 8)) console.log(`    ${s.app} ${s.scene} ${s.variant} +${s.overflowX}px`);
  }
  if (external.size) {
    console.log(`  ⚠ 외부 리소스 ${external.size}개를 받지 못했다 (네트워크 제한 환경이면 정상):`);
    for (const u of [...external].slice(0, 5)) console.log(`    ${u}`);
  }
  console.log(`  운영 도메인 요청: ${prodRequests.length}건`);
  if (prodRequests.length) {
    for (const u of [...new Set(prodRequests.map((p) => `${p.how} ${p.url}`))].slice(0, 10)) console.log(`    ${u}`);
    console.log('✗ 운영 도메인으로 요청이 나가려 했다. 앱 주소 설정을 로컬로 바꾼다');
    process.exitCode = 1;
  }
  if (errors.length) {
    console.log(`✗ 페이지 오류 ${errors.length}건, 실패한 장면 ${failures.length}개 (전부는 ${join(outDir, 'failures.json')})`);
    for (const line of failureReport(failures)) console.log(line);
    process.exitCode = 1;
  } else {
    console.log(`✓ 화면 ${summary.length}장, 페이지 오류 없음`);
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  if (process.argv[2] === '--self-test') await selfTest();
  else {
    await main(process.argv.slice(2));
    /* 남은 자식 프로세스(vite의 esbuild 등)가 있어도 결과를 다 적었으면 끝낸다 */
    process.exit(process.exitCode ?? 0);
  }
}
