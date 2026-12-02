/**
 * @작성자 : zemnnni
 * @파일명 : jwt
 * @작성일 : 2026-10-28
 * @설명 : 액세스 토큰 payload 읽기(서명 검증 없음). 화면 표시·분기용일 뿐이고 권한 판단은 서버가 한다.
 */

export function decodeJwtPayload(token) {
  if (!token) return null;
  try {
    const base64 = token.split('.')[1].replace(/-/g, '+').replace(/_/g, '/');
    const json = decodeURIComponent(
      atob(base64).split('').map((c) => `%${c.charCodeAt(0).toString(16).padStart(2, '0')}`).join(''),
    );
    return JSON.parse(json);
  } catch {
    return null;
  }
}

/* 토큰의 대표 역할(role 클레임, 예: 'ADMIN'). 없으면 빈 문자열 */
export function getRole(token) {
  const payload = decodeJwtPayload(token);
  return payload?.role ? String(payload.role) : '';
}

export function hasRole(token, role) {
  return getRole(token).replace(/^ROLE_/, '') === role;
}

/* 만료 시각(ms). exp가 없으면 null */
export function getExpiresAt(token) {
  const payload = decodeJwtPayload(token);
  return payload?.exp ? payload.exp * 1000 : null;
}
