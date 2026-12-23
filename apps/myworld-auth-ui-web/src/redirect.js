/**
 * @파일명 : redirect
 * @설명 : 로그인 뒤 돌아갈 주소(redirect_uri) 검사. auth-ui는 돌아갈 주소에 토큰을 붙이지 않는다(앱이 돌아온 뒤
 *        refresh 쿠키로 스스로 받는다). 그래도 아무 주소나 받으면 조작된 링크 하나로 로그인 화면이 사용자를
 *        바깥 사이트로 보낸다(오픈 리다이렉트: myworld 로그인을 거친 것처럼 보이는 피싱. SSO 쿠키가 있으면 클릭조차 필요 없다).
 *        허용 목록(VITE_REDIRECT_ALLOWED, 쉼표로 나눈 origin 패턴)에 맞는 http(s) 주소만 통과시킨다.
 *        패턴: 'https://admin.zemnnni.com'(정확히), 'https://*.zemnnni.com'(서브도메인 하나 이상), 'http://localhost:*'(아무 포트).
 */

export function parsePatterns(text) {
  return (text ?? '').split(',').map((s) => s.trim()).filter(Boolean);
}

function matches(url, pattern) {
  const m = /^(https?):\/\/(\*\.)?([^/:*]+)(?::(\d+|\*))?$/.exec(pattern);
  if (!m) return false;
  const [, scheme, wildcard, host, port] = m;
  if (url.protocol !== `${scheme}:`) return false;
  const hostOk = wildcard ? url.hostname.endsWith(`.${host}`) : url.hostname === host;
  if (!hostOk) return false;
  if (port === '*') return true;
  return url.port === (port ?? '');
}

/* 허용되면 원래 주소를, 아니면 null을 돌려준다. 사용자 정보(user:pass@)가 든 주소는 받지 않는다 */
export function allowedRedirect(raw, patterns) {
  if (!raw) return null;
  let url;
  try {
    url = new URL(raw);
  } catch {
    return null;
  }
  if (url.username || url.password) return null;
  return patterns.some((p) => matches(url, p)) ? url.toString() : null;
}
