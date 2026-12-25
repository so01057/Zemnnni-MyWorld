/**
 * @작성자 : zemnnni
 * @파일명 : session
 * @작성일 : 2026-10-28
 * @설명 : 로그인 세션 공용 처리 — auth-ui 로그인 화면 이동, 로그인에서 돌아온 표시, 서버 로그아웃.
 *        토큰은 메모리(state)에만 두고 localStorage에 남기지 않는다(rules/gateway-auth.md).
 *        auth-ui는 돌려보낼 주소에 토큰을 붙이지 않는다. 앱은 돌아온 뒤 SSO silent 로그인으로 토큰을 받는다.
 */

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

