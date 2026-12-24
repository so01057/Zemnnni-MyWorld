/**
 * @파일명 : rooms
 * @설명 : 방(서비스) 이름과 주소(/, /rooms/<service>), 탭 제목. 방 목록과 안 읽은 수는 서버(GET /rooms)가 준 그대로 쓴다.
 */
/* 계약(docs/reference/notification-events.md)의 service 값. 모르는 값은 서버 값 그대로 보인다 */
const SERVICE_LABELS = {
  plan: '일정',
  invest: '투자',
  portfolio: '포트폴리오',
  blog: '블로그',
  yuunnmy: '노트',
  system: '시스템',
};

export const APP_NAME = '알림';

export const roomLabel = (service) => (Object.hasOwn(SERVICE_LABELS, service) ? SERVICE_LABELS[service] : String(service ?? ''));

const SERVICE_SHAPE = /^[a-z0-9_-]{1,20}$/;

export const roomPath = (service) => `/rooms/${encodeURIComponent(service)}`;

/* 주소 → { name: 'list' } | { name: 'room', service }. 모르는 주소는 방 목록이다 */
export function parseRoute(pathname) {
  const match = /^\/rooms\/([^/]+)\/?$/.exec(pathname ?? '');
  if (match && SERVICE_SHAPE.test(match[1])) return { name: 'room', service: match[1] };
  return { name: 'list' };
}

/* 탭 제목: 안 읽은 알림이 있으면 "(3) 알림" */
export function documentTitle(unreadCount) {
  return Number.isInteger(unreadCount) && unreadCount > 0 ? `(${unreadCount}) ${APP_NAME}` : APP_NAME;
}

/*
 * 화면 읽기 프로그램에 알릴 말. 안 읽은 수가 늘었을 때만 알린다(줄거나 그대로면 빈 문자열).
 * 처음 불러왔을 때(previous가 null)는 알리지 않는다: 목록의 배지가 이미 읽힌다.
 */
export function unreadAnnouncement(previous, current) {
  if (!Number.isInteger(previous) || !Number.isInteger(current) || current <= previous) return '';
  return `새 알림이 왔어요. 안 읽은 알림 ${current}개`;
}
