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

/* 서버 로그아웃(Redis 마커 기록 + SSO 쿠키 만료). 화면 이동·상태 정리 전에 반드시 끝까지 기다려야
   이동 도중 요청이 끊기지 않는다. 네트워크 실패해도 로컬 로그아웃은 진행하도록 예외를 삼킨다 */
export async function serverLogout(gatewayUrl, accessToken) {
  try {
    await fetch(`${gatewayUrl}/api/v1/auth/logout`, {
      method: 'POST',
      credentials: 'include',
      headers: accessToken ? { Authorization: `Bearer ${accessToken}` } : {},
    });
  } catch { /* 로컬 로그아웃은 계속 */ }
}
