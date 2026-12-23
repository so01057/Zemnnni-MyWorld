/**
 * @파일명 : messages
 * @설명 : 오류를 화면 문구로. 서버가 준 안내(detail)가 있으면 그대로 보인다.
 */
export function errorText(err) {
  if (err instanceof TypeError) return '서버에 연결할 수 없어요.';
  return typeof err?.detail === 'string' && err.detail ? err.detail : '잠시 뒤 다시 해 주세요.';
}
