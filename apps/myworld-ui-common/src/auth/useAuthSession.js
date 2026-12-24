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
 */
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { createApiClient } from '../api/client.js';
import { trySilentLogin } from '../silentAuth.js';
import { clearAccessTokenFromUrl, readAccessTokenFromUrl, returnedFromLoginOnce, serverLogout } from './session.js';

export function useAuthSession(gatewayUrl) {
  const [accessToken, setAccessToken] = useState(readAccessTokenFromUrl);
  const [checking, setChecking] = useState(() => !accessToken);
  const [loginStalled, setLoginStalled] = useState(false);
  const tokenRef = useRef(accessToken);
  tokenRef.current = accessToken;

  useEffect(() => { clearAccessTokenFromUrl(); }, []);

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

  const refresh = useCallback(async () => {
    const token = await trySilentLogin(gatewayUrl);
    tokenRef.current = token || '';
    setAccessToken(token || '');
    if (token) setLoginStalled(false);
    return token;
  }, [gatewayUrl]);

  const expire = useCallback(() => {
    tokenRef.current = '';
    setAccessToken('');
  }, []);

  const logout = useCallback(async () => {
    await serverLogout(gatewayUrl, tokenRef.current);
    expire();
  }, [gatewayUrl, expire]);

  const api = useMemo(() => createApiClient({
    baseUrl: gatewayUrl,
    getAccessToken: () => tokenRef.current,
    refreshAccessToken: refresh,
    onAuthFailed: expire,
  }), [gatewayUrl, refresh, expire]);

  return { accessToken, checking, isLoggedIn: !!accessToken, loginStalled, api, refresh, expire, logout };
}
