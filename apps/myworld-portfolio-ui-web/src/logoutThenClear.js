/**
 * @작성자 : zemnnni
 * @파일명 : logoutThenClear
 * @작성일 : 2026-12-26
 * @설명 : 로그아웃이 됐을 때만 화면 상태를 비운다. 실패하면 로그인이 남아 있으므로 목록도 그대로 둔다.
 *        logout의 Promise를 돌려줘 헤더가 끝날 때까지 버튼을 막는다.
 */
export async function logoutThenClear(logout, clear) {
  const ok = await logout();
  if (ok) clear();
  return ok;
}
