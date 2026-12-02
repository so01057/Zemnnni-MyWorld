/* SSO 자동 로그인 - auth-ui로 화면을 이동시키지 않고, 현재 페이지에서 직접 SSO 쿠키 유효성을 확인한다.
   모든 프론트엔드가 같은 루트 도메인(zemnnni.com)의 서브도메인이라 same-site로 취급되어,
   다른 서비스 origin에서도 credentials:'include' fetch로 auth의 HttpOnly 쿠키를 그대로 사용할 수 있다. */
export async function trySilentLogin(gatewayUrl) {
  try {
    const res = await fetch(`${gatewayUrl}/api/v1/auth/silent`, {
      method: 'POST',
      credentials: 'include',
    });
    if (!res.ok) return null;
    const json = await res.json();
    return json.data?.accessToken ? json.data.accessToken : null;
  } catch {
    return null;
  }
}
