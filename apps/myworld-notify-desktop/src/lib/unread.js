/**
 * @파일명 : unread
 * @설명 : 알림 화면의 문서 제목에서 안 읽은 수를 읽고, 배지와 트레이 문구로 바꾼다.
 */
export const APP_TITLE = 'myworld 알림';

/* 화면(apps/myworld-notify-ui-web/src/lib/rooms.js 의 documentTitle)이 쓰는 제목: "알림" 또는 "(3) 알림" */
const SCREEN_TITLE = '알림';
const UNREAD_TITLE = /^\(([1-9][0-9]{0,8})\) 알림$/;

/* 제목 → 안 읽은 수. 형식이 맞지 않으면 null (로그인 화면, 안내 페이지, 바뀐 형식). null 이면 배지를 지운다 */
export function parseUnreadTitle(title) {
  if (title === SCREEN_TITLE) return 0;
  const match = UNREAD_TITLE.exec(typeof title === 'string' ? title : '');
  return match ? Number(match[1]) : null;
}

/* 안 읽은 수의 글자: 1~99, 넘으면 99+(배지 그림은 "+"). 0 이거나 모르면 빈 문자열(배지 없음) */
export function badgeLabel(count) {
  if (!Number.isInteger(count) || count <= 0) return '';
  return count > 99 ? '99+' : String(count);
}

export function trayTooltip(count) {
  const label = badgeLabel(count);
  return label ? `${APP_TITLE} · 안 읽은 알림 ${label}개` : APP_TITLE;
}
/* 시험용 줄 */
