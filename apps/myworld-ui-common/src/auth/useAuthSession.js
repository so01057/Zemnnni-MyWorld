/**
 * @작성자 : zemnnni
 * @파일명 : useAuthSession
 * @작성일 : 2026-10-28
 * @설명 : 앱 공용 로그인 세션 훅. 토큰을 SSO silent 로그인으로 채우고(옛 auth-ui가 주소에 붙인 토큰이 있으면
 *        그것을 먼저 쓴다. 호환용), 공용 API 클라이언트를 만들어 준다.
 *        로그인 화면에서 막 돌아왔는데 silent가 실패하면 loginStalled가 true다. 이때 앱은 로그인 화면으로
 *        다시 보내지 않고 LoginRequired 안내를 보인다(돌려보내기 → silent 실패 → 로그인으로 보내기가 되풀이되지 않게).
 *        만료 처리(expire)는 앱마다 달랐던 것을 하나로 정했다: 401 → silent 재발급 → 재시도, 그래도 401이면
 *        토큰만 비운다(SSO 세션이 이미 끝난 상태라 서버 로그아웃은 하지 않는다). 로그인 화면 이동은
 *        토큰이 빈 것을 보고 앱이 정한다.
 *        갱신한 토큰의 사용자가 앞 토큰과 다르면 토큰을 비우고 앱의 첫 화면을 새로 불러온다(createRefresh,
 *        reopenForChangedUser). 새로 연 화면은 그 사실을 한 번 알린다. 10초 안에 또 바뀌면 새로 불러오지 않고 loginStalled로 둔다.
 *        로그아웃(logout)은 서버가 받아들였을 때만(2xx, 401) 토큰을 비우고 true를 돌려준다. 503이 두 번 이어지거나
 *        네트워크 오류, 20초 넘게 응답 없음이면 토큰을 그대로 두고 닫을 때까지 남는 안내(showToast)를 띄운 뒤 false를 돌려준다. 요청 중에 다시 불러도 한 번만 보낸다.
 */
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { createApiClient } from '../api/client.js';
import { trySilentLogin } from '../silentAuth.js';
import { dismissToast, showToast } from '../toast.js';
import {
  LOGOUT_FAILED_MESSAGE, USER_CHANGED_MESSAGE, clearAccessTokenFromUrl, createLogout, createRefresh, readAccessTokenFromUrl,
  reopenForChangedUser, returnedFromLoginOnce, serverLogout, takeUserChangedNotice,
} from './session.js';

export function useAuthSession(gatewayUrl) {
  const [accessToken, setAccessToken] = useState(readAccessTokenFromUrl);
  const [checking, setChecking] = useState(() => !accessToken);
  const [loginStalled, setLoginStalled] = useState(false);
  const tokenRef = useRef(accessToken);
  tokenRef.current = accessToken;

  useEffect(() => { clearAccessTokenFromUrl(); }, []);

  useEffect(() => { if (takeUserChangedNotice()) showToast(USER_CHANGED_MESSAGE); }, []);

  useEffect(() => {
    const returned = returnedFromLoginOnce();
    if (accessToken) { setChecking(false); return undefined; }
    let cancelled = false;
    trySilentLogin(gatewayUrl).then((token) => {
      if (cancelled) return;
      if (token) setAccessToken(token);
      else if (returned) setLoginStalled(true);
      setChecking(false);
    });
    return () => { cancelled = true; };
    // 첫 진입 때 한 번만 확인한다
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const expire = useCallback(() => {
    tokenRef.current = '';
    setAccessToken('');
  }, []);

  const refresh = useMemo(() => createRefresh({
    requestToken: () => trySilentLogin(gatewayUrl),
    getToken: () => tokenRef.current,
    onToken: (token) => {
      tokenRef.current = token;
      setAccessToken(token);
      if (token) setLoginStalled(false);
    },
    onUserChanged: () => {
      /* 새로 불러오는 동안은 checking이라 앱이 화면을 거두고 "로그인 확인 중"을 그린다(로그인 화면으로 보내지 않는다) */
      const reopening = reopenForChangedUser();
      if (reopening) {
        setChecking(true);
      } else {
        window.history.replaceState({}, '', '/');
        setLoginStalled(true);
        setChecking(false);
      }
      expire();
      return reopening;
    },
  }), [gatewayUrl, expire]);

  /* 앱이 onClick에 그대로 넘기므로(인자로 클릭 이벤트가 온다) 인자는 받지 않는다 */
  const logout = useMemo(() => createLogout({
    request: () => {
      dismissToast();
      return serverLogout(gatewayUrl, tokenRef.current);
    },
    onDone: expire,
    onFailed: () => showToast(LOGOUT_FAILED_MESSAGE, { persist: true }),
  }), [gatewayUrl, expire]);

  const api = useMemo(() => createApiClient({
    baseUrl: gatewayUrl,
    getAccessToken: () => tokenRef.current,
    refreshAccessToken: refresh,
    onAuthFailed: expire,
  }), [gatewayUrl, refresh, expire]);

  return { accessToken, checking, isLoggedIn: !!accessToken, loginStalled, api, refresh, expire, logout };
}
