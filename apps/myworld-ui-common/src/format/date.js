/**
 * @작성자 : zemnnni
 * @파일명 : date
 * @작성일 : 2026-10-28
 * @설명 : 앱 공용 날짜·시각 표시 함수
 */

export const pad2 = (n) => String(n).padStart(2, '0');

/* 서버 LocalDateTime 문자열('2026-10-28T09:30:00') → '2026-10-28 09:30' */
export function formatDateTime(value) {
  if (!value) return '';
  return String(value).slice(0, 16).replace('T', ' ');
}
