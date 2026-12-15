/**
 * @작성자 : zemnnni
 * @파일명 : dayPhotos
 * @작성일 : 2026-12-15
 * @설명 : 날짜 사진 화면 규칙(월 격자 조회 범위, 여러 캘린더 대표사진 합치기, 이미지 URL 조립, 올린 사람 이름)
 */

const pad2 = (n) => String(n).padStart(2, '0');
const toKey = (d) => `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;

/* 월 격자(일요일 시작 6주 42칸)의 첫날~끝날. photo-covers는 from·to가 둘 다 필요하고 400일까지만 된다 */
export function monthGridRange(year, month) {
  const first = new Date(year, month, 1);
  const start = new Date(year, month, 1 - first.getDay());
  const end = new Date(start.getFullYear(), start.getMonth(), start.getDate() + 41);
  return { from: toKey(start), to: toKey(end) };
}

/* API는 게이트웨이 기준 상대경로("/api/v1/plan/...")를 준다. 이미 절대 URL이면 그대로 쓴다 */
export function gatewayImageUrl(gatewayUrl, path) {
  if (!path) return null;
  if (/^https?:\/\//.test(path)) return path;
  return `${String(gatewayUrl).replace(/\/+$/, '')}${path.startsWith('/') ? '' : '/'}${path}`;
}

/*
 * 캘린더별 photo-covers 응답을 날짜별 하나로 합친다.
 * calendarIds: 보이는 캘린더를 /calendars 응답 순서대로. 같은 날 대표가 여럿이면 앞선 캘린더 것을 쓴다.
 * coversByCalendar: { [calendarId]: CoverResponse[] | null } - null(요청 실패)은 건너뛴다.
 * 결과: { [YYYY-MM-DD]: { calendarId, coverUrl, photoCount } } - photoCount는 보이는 캘린더들의 그날 사진 합.
 */
export function mergeDayCovers(calendarIds, coversByCalendar, gatewayUrl) {
  const byDay = {};
  for (const calendarId of calendarIds) {
    const covers = coversByCalendar?.[calendarId];
    if (!Array.isArray(covers)) continue;
    for (const c of covers) {
      if (!c || !c.date || !(c.photoCount > 0)) continue;
      const day = (byDay[c.date] ??= { calendarId: null, coverUrl: null, photoCount: 0 });
      day.photoCount += c.photoCount;
      if (!day.coverUrl && c.coverThumbnailUrl) {
        day.calendarId = calendarId;
        day.coverUrl = gatewayImageUrl(gatewayUrl, c.coverThumbnailUrl);
      }
    }
  }
  return byDay;
}

/* 캘린더 멤버 별명이 없을 때 원본 ULID를 그대로 노출하지 않기 위한 대체 표시명 */
export const displayName = (userId, nickname) => (nickname && nickname.trim() ? nickname : `멤버 ${String(userId).slice(-4).toUpperCase()}`);

/* 사진을 올린 사람: 캘린더 상세의 members에서 찾고, 없으면(나간 멤버 등) 대체 표시명 */
export function uploaderName(members, userId) {
  const m = (members ?? []).find((x) => x.userId === userId);
  if (m) return m.displayName || displayName(m.userId, m.nickname);
  return displayName(userId, null);
}
