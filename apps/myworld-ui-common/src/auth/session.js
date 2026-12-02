/**
 * @작성자 : zemnnni
 * @파일명 : session
 * @작성일 : 2026-10-28
 * @설명 : 로그인 세션 공용 처리 — URL로 넘어온 토큰 받기, auth-ui 로그인 화면 이동, 서버 로그아웃.
 *        토큰은 메모리(state)에만 두고 localStorage에 남기지 않는다(rules/gateway-auth.md).
 */

/* auth-ui가 ?accessToken=로 돌려보낸 토큰. 읽기만 한다(useState 초기화에서 써도 안전 — StrictMode는 두 번 부른다) */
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

/* redirectUri를 주지 않으면 앱 첫 화면(origin)으로 돌아온다 */
export function redirectToLogin(authUiUrl, redirectUri) {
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
