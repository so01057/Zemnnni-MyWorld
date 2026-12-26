/**
 * @작성자 : zemnnni
 * @파일명 : session
 * @작성일 : 2026-10-28
 * @설명 : 로그인 세션 공용 처리 — auth-ui 로그인 화면 이동, 로그인에서 돌아온 표시, 토큰 갱신과 사용자 바뀜, 서버 로그아웃.
 *        토큰은 메모리(state)에만 두고 localStorage에 남기지 않는다(rules/gateway-auth.md).
 *        auth-ui는 돌려보낼 주소에 토큰을 붙이지 않는다. 앱은 돌아온 뒤 SSO silent 로그인으로 토큰을 받는다.
 */
import { isDifferentUser } from './jwt.js';

/* 옛 auth-ui가 ?accessToken=로 돌려보낸 토큰(호환용). 배포 순서가 섞여도 깨지지 않게 한동안 읽고 바로 지운다.
   모든 화면이 새 auth-ui와 함께 배포된 뒤 따로 없앤다(docs/explanation/jwt-security.md 4.4).
   읽기만 한다(useState 초기화에서 써도 안전 — StrictMode는 두 번 부른다) */
export function readAccessTokenFromUrl() {
  return new URLSearchParams(window.location.search).get('accessToken') || '';
}

/* 주소창에서 accessToken 파라미터만 지운다(딥링크용 ?eventId=, ?joinCode=, ?kakao= 등은 남김) */
export function clearAccessTokenFromUrl() {
  const params = new URLSearchParams(window.location.search);
  if (!params.has('accessToken')) return;
  params.delete('accessToken');
  const rest = params.toString();
  window.history.replaceState({}, '', window.location.pathname + (rest ? `?${rest}` : ''));
}

export function loginPageUrl(authUiUrl, redirectUri = window.location.origin) {
  return `${authUiUrl}?redirect_uri=${encodeURIComponent(redirectUri)}`;
}

/* "방금 로그인 화면으로 보냈다" 표시. 토큰이나 사용자 정보는 넣지 않는다 */
export const LOGIN_RETURN_KEY = 'myworld.loginReturn';

/* 쿠키를 막은 브라우저는 sessionStorage를 읽는 것만으로 예외를 던진다 */
function sessionStorageOrNull() {
  try {
    return window.sessionStorage ?? null;
  } catch {
    return null;
  }
}

/* 로그인 화면에서 돌아왔는데 토큰을 받지 못했을 때의 안내. LoginRequired와 자기 안내를 그리는 화면(블로그 운영 관리)이 같이 쓴다 */
export const LOGIN_STALLED_TITLE = '로그인 상태를 이어 가지 못했어요';
export const LOGIN_STALLED_BODY = '다시 로그인해 주세요. 계속 이 화면이 나오면 브라우저가 쿠키를 막고 있는지 확인해 주세요.';

/* 처음 열 때 로그인을 확인하지 못했을 때의 안내. 쓰는 곳은 위와 같다 */
export const LOGIN_UNVERIFIED_TITLE = '연결하지 못했어요';
export const LOGIN_UNVERIFIED_BODY = '로그인을 확인하지 못했어요. 인터넷 연결을 확인하고 다시 시도해 주세요.';

/* 처음 열 때의 확인이 늦어지면 "로그인 확인 중…"을 바꾸고, 다시 시도한 것도 안 되면 본문을 바꾼다. 쓰는 곳은 위와 같다 */
export const LOGIN_CHECKING_TEXT = '로그인 확인 중…';
export const LOGIN_SLOW_TEXT = '연결이 늦어지고 있어요. 조금만 기다려 주세요.';
export const LOGIN_RETRY_PENDING_LABEL = '확인 중';
export const LOGIN_RETRY_FAILED_BODY = '아직 연결되지 않아요. 잠시 뒤 다시 시도해 주세요.';

export function markLoginRedirect(storage = sessionStorageOrNull()) {
  try {
    storage?.setItem(LOGIN_RETURN_KEY, '1');
  } catch { /* 저장소가 막혀 있으면 takeLoginReturn이 막힌 것 자체를 돌아온 것으로 본다 */ }
}

/* 표시를 한 번 읽고 지운다. 저장소를 쓸 수 없으면 true다: 쿠키도 막혀 있어 silent 로그인이 되지 않으므로
   로그인 화면으로 자동으로 보내면 끝없이 오가게 된다 */
export function takeLoginReturn(storage = sessionStorageOrNull()) {
  if (!storage) return true;
  try {
    const marked = storage.getItem(LOGIN_RETURN_KEY) === '1';
    storage.removeItem(LOGIN_RETURN_KEY);
    return marked;
  } catch {
    return true;
  }
}

/* 페이지를 한 번 여는 동안 같은 답을 돌려준다(StrictMode는 effect를 두 번 부른다) */
let returnedFromLogin = null;
export function returnedFromLoginOnce() {
  if (returnedFromLogin === null) returnedFromLogin = takeLoginReturn();
  return returnedFromLogin;
}

/* redirectUri를 주지 않으면 앱 첫 화면(origin)으로 돌아온다 */
export function redirectToLogin(authUiUrl, redirectUri) {
  markLoginRedirect();
  window.location.replace(loginPageUrl(authUiUrl, redirectUri));
}

/* 토큰 갱신. 받은 토큰의 사용자가 앞 토큰과 같으면(또는 견줄 수 없으면) onToken에 넘기고 그 토큰을 돌려준다.
   사용자가 바뀌었으면 새 토큰을 어디에도 넘기지 않고 onUserChanged를 한 번 부른다. 그 뒤로는 이 페이지에서 토큰을 받지 않는다.
   onUserChanged가 true(페이지를 새로 불러온다)면 이 갱신과 동시에 돌던 갱신, 나중에 부른 갱신 모두 끝나지 않는 Promise다.
   기다리던 요청이 오류로 끝나 앱이 오류 창을 띄우는 일 없이 페이지와 함께 사라진다. false면 모두 null이다.
   requestToken이 오류를 던지면(로그인을 확인하지 못함) 아무것도 바꾸지 않고 그대로 던진다. null은 로그인이 끝난 것이다.
   앞 토큰은 요청을 보내기 전에 읽어 둔다: 기다리는 동안 토큰이 비워져도 견줄 수 있다 */
export function createRefresh({ requestToken, getToken, onToken, onUserChanged }) {
  let ended = null;
  return async function refresh() {
    if (ended) return ended;
    const previous = getToken();
    const token = await requestToken();
    if (ended) return ended;
    if (isDifferentUser(previous, token)) {
      ended = onUserChanged() ? new Promise(() => {}) : Promise.resolve(null);
      return ended;
    }
    onToken(token || '');
    return token;
  };
}

export const USER_CHANGED_MESSAGE = '다른 계정으로 로그인되어 화면을 새로 열었어요.';

/* 마지막으로 새로 연 시각(ms)과 "새로 연 뒤 알릴 것" 표시. 토큰이나 사용자 정보는 넣지 않는다 */
export const USER_CHANGED_AT_KEY = 'myworld.userChangedAt';
export const USER_CHANGED_NOTICE_KEY = 'myworld.userChangedNotice';

export const USER_CHANGED_GUARD_MS = 10000;

/* 앱이 건 "저장하지 않은 내용이 있어요" 확인(beforeunload)을 건너뛰게 하는 스위치. 돌려받은 함수를 부르면 그때부터 묻지 않는다.
   Chromium은 beforeunload 리스너를 capture와 상관없이 건 순서대로 부르므로, 앱보다 먼저 걸리게 이 모듈을 읽을 때 만든다 */
export function createLeaveConfirmSkip(win) {
  let skipping = false;
  win?.addEventListener('beforeunload', (e) => { if (skipping) e.stopImmediatePropagation(); });
  return () => { skipping = true; };
}

const skipLeaveConfirm = createLeaveConfirmSkip(globalThis.window);

/* 앱의 첫 화면을 새로 불러온다. 떠나기 확인에서 취소하면 화면이 남으므로 묻지 않는다. 10초 안에 이미 한 번 했으면 하지 않고 false를 돌려준다.
   저장소를 쓸 수 없으면 막음과 알림 없이 새로 불러온다 */
export function reopenForChangedUser({ storage = sessionStorageOrNull(), now = Date.now(), win = window, skipConfirm = skipLeaveConfirm } = {}) {
  try {
    const last = Number(storage?.getItem(USER_CHANGED_AT_KEY) || NaN);
    if (Math.abs(now - last) < USER_CHANGED_GUARD_MS) return false;
    storage?.setItem(USER_CHANGED_AT_KEY, String(now));
    storage?.setItem(USER_CHANGED_NOTICE_KEY, '1');
  } catch { /* 저장소가 막혀 있다 */ }
  skipConfirm();
  /* 뒤로 가기로 이 페이지가 그대로 되살아나면(bfcache) 다시 첫 화면을 연다 */
  win.addEventListener('pageshow', (e) => { if (e.persisted) win.location.replace('/'); });
  win.location.replace('/');
  return true;
}

/* 새로 연 뒤 알릴 것이 있는지 한 번 읽고 지운다 */
export function takeUserChangedNotice(storage = sessionStorageOrNull()) {
  try {
    const marked = storage?.getItem(USER_CHANGED_NOTICE_KEY) === '1';
    storage?.removeItem(USER_CHANGED_NOTICE_KEY);
    return marked;
  } catch {
    return false;
  }
}

export const LOGOUT_FAILED_MESSAGE = '로그아웃하지 못했어요. 다시 시도해 주세요.';

/* 요청 하나를 기다리는 가장 긴 시간. auth의 로그아웃은 잠금 대기 3번과 Redis 쓰기로 길게는 15초쯤 걸릴 수 있어 그보다 길게 둔다 */
export const LOGOUT_TIMEOUT_MS = 20000;

const LOGOUT_RETRY_DEFAULT_MS = 1000;
const LOGOUT_RETRY_MAX_MS = 5000;

/* 503의 Retry-After(초)를 기다릴 시간으로 바꾼다. 없거나 숫자가 아니면 1초, 길어도 5초다(그동안 화면은 기다리기만 한다).
   게이트웨이가 다른 origin이면 응답이 이 헤더를 내보이지(Access-Control-Expose-Headers) 않는 한 읽히지 않아 1초가 된다 */
export function logoutRetryDelayMs(retryAfter) {
  const text = String(retryAfter ?? '').trim();
  const seconds = text === '' ? NaN : Number(text);
  if (!Number.isFinite(seconds) || seconds < 0) return LOGOUT_RETRY_DEFAULT_MS;
  return Math.min(seconds * 1000, LOGOUT_RETRY_MAX_MS);
}

function sleep(ms) {
  return new Promise((resolve) => { setTimeout(resolve, ms); });
}

/* 서버 로그아웃(Redis 마커 기록 + SSO 쿠키 만료). 화면 이동·상태 정리 전에 반드시 끝까지 기다려야
   이동 도중 요청이 끊기지 않는다. 됐으면 true, 안 됐으면 false를 돌려주고 예외는 던지지 않는다.
   2xx와 401(이미 로그아웃됨, 쿠키 없음)은 된 것이다. 503(잠시 뒤 다시 시도)은 Retry-After 또는 1초 뒤 한 번만 다시 보낸다.
   요청마다 20초 안에 응답이 없으면 끊고(AbortController) 다시 보내지 않고 실패로 본다.
   false면 서버 세션이 살아 있을 수 있으므로 부르는 쪽은 로컬 로그인 상태를 지우지 않는다 */
export async function serverLogout(gatewayUrl, accessToken, { fetchImpl = fetch, wait = sleep } = {}) {
  const send = async () => {
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), LOGOUT_TIMEOUT_MS);
    try {
      return await fetchImpl(`${gatewayUrl}/api/v1/auth/logout`, {
        method: 'POST',
        credentials: 'include',
        headers: accessToken ? { Authorization: `Bearer ${accessToken}` } : {},
        signal: controller.signal,
      });
    } finally {
      clearTimeout(timer);
    }
  };
  const done = (res) => res.ok || res.status === 401;
  try {
    const first = await send();
    if (first.status !== 503) return done(first);
    await wait(logoutRetryDelayMs(first.headers?.get?.('Retry-After')));
    return done(await send());
  } catch {
    return false;
  }
}

/* 로그아웃 한 번의 흐름. 요청이 도는 동안 다시 부르면 새 요청을 보내지 않고 같은 결과를 기다린다(버튼을 여러 번 눌러도 한 번).
   request가 true면 onDone(로컬 상태 정리), 아니면 onFailed(안내)를 부르고 그 값을 돌려준다 */
export function createLogout({ request, onDone, onFailed }) {
  let running = null;
  return function logout() {
    if (running) return running;
    running = Promise.resolve()
      .then(request)
      .then((ok) => {
        if (ok) onDone();
        else onFailed();
        return ok;
      })
      .finally(() => { running = null; });
    return running;
  };
}

