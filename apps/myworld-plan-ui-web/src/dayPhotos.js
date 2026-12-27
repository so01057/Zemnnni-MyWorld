/**
 * @작성자 : zemnnni
 * @파일명 : dayPhotos
 * @작성일 : 2026-12-15
 * @설명 : 날짜 사진 화면 규칙(월 격자 조회 범위, 대표사진 합치기·갱신, 이미지 URL, 올린 사람 이름, 올리기 전 검사, 대표로·삭제 진행 안내, 변경 이력)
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

/*
 * 화면 읽기 도구용 사진 이름. 같은 사람이 여러 장 올려도 구분되게 캘린더 안 순번(n/전체)을 넣고,
 * 캘린더가 둘 이상 보이면 캘린더 이름을 앞에 붙인다. 예: "우리 가족 지민님 사진 2/3"
 */
export function photoLabel({ uploader, index, total, calendarName }) {
  const prefix = calendarName ? `${calendarName} ` : '';
  return `${prefix}${uploader}님 사진 ${index + 1}/${total}`;
}

/* 서버 한도(dayphoto/image.go)와 같은 값. 형식은 서버가 파일 앞 바이트로 다시 판별한다 */
export const PHOTO_MAX_BYTES = 10 * 1024 * 1024;
export const PHOTO_ACCEPT = 'image/jpeg,image/png,image/webp';
const PHOTO_TYPES = PHOTO_ACCEPT.split(',');
const PHOTO_TOO_LARGE = '사진은 10MB까지 올릴 수 있습니다.';
const PHOTO_TYPE_INVALID = 'JPEG, PNG, WebP 사진만 올릴 수 있습니다.';

/*
 * 올리기 전 검사. 통과하면 null, 아니면 서버(PLAN047/048)와 같은 문구.
 * 브라우저가 형식을 모르면(type이 빈 값) 막지 않고 서버 판별에 맡긴다. 사진을 줄이지 않는다.
 */
export function checkPhotoFile(file) {
  if (file.size > PHOTO_MAX_BYTES) return PHOTO_TOO_LARGE;
  if (file.type && !PHOTO_TYPES.includes(file.type)) return PHOTO_TYPE_INVALID;
  return null;
}

/*
 * 업로드 응답(사진 한 장)을 그날 목록 끝에 붙인다(서버 목록도 올린 순).
 * 새 사진이 대표(첫 장)면 나머지는 대표가 아니다. 같은 id가 이미 있으면(다시 시도의 답) 더하지 않고 그 자리에서 바꾼다.
 */
export function applyUploadedPhoto(photos, uploaded) {
  const before = photos ?? [];
  const list = uploaded.coverYn === 'Y' ? before.map((p) => (p.coverYn === 'Y' ? { ...p, coverYn: 'N' } : p)) : before;
  return list.some((p) => p.id === uploaded.id) ? list.map((p) => (p.id === uploaded.id ? uploaded : p)) : [...list, uploaded];
}

const PHOTO_ACTION_TEXT = {
  cover: { running: '대표 사진을 바꾸는 중이에요…', done: '대표 사진을 바꿨어요' },
  delete: { running: '사진을 지우는 중이에요…', done: '사진을 지웠어요' },
};

/*
 * 대표로·삭제 처리 상태({ kind: 'cover' | 'delete', phase: 'running' | 'done' | 'failed' })에 맞는 진행 안내.
 * 실패는 경고색 오류 문구가 따로 알리므로 빈 값이다. 상태가 없거나 모르는 값도 빈 값.
 */
export function photoActionStatus(action) {
  const text = action ? PHOTO_ACTION_TEXT[action.kind] : null;
  if (!text) return '';
  return text[action.phase] ?? '';
}

/*
 * 한 캘린더의 photo-covers(월 격자 범위)에서 그날 항목만 새 응답으로 바꾼다.
 * fresh: 그날 하루(from=to=date)로 받은 응답. 비었으면 그날 사진이 없어진 것이다.
 */
export function replaceDayCover(covers, date, fresh) {
  const kept = (Array.isArray(covers) ? covers : []).filter((c) => c.date !== date);
  const day = (fresh ?? []).filter((c) => c.date === date && c.photoCount > 0);
  return [...kept, ...day].sort((a, b) => (a.date < b.date ? -1 : a.date > b.date ? 1 : 0));
}

/* 서버 시각은 UTC를 시간대 없이 준다("2026-12-15T03:04:05.123456"). 화면 시간대로 "12월 15일 오후 12:04" */
export function formatLogTime(createDt) {
  if (!createDt) return '';
  const d = new Date(/[zZ]|[+-]\d\d:?\d\d$/.test(createDt) ? createDt : `${createDt}Z`);
  if (Number.isNaN(d.getTime())) return '';
  const h = d.getHours();
  return `${d.getMonth() + 1}월 ${d.getDate()}일 ${h < 12 ? '오전' : '오후'} ${h % 12 || 12}:${pad2(d.getMinutes())}`;
}

/*
 * 캘린더별 photo-logs를 하나로: 최신순 limit건, "닉네임 · 행동 이름 · 시각"에 쓸 값.
 * entries: [{ calendar, logs, members }] - logs는 서버가 이미 최신순으로 준다.
 */
export function mergePhotoLogs(entries, limit = 100) {
  const all = [];
  for (const { calendar, logs, members } of entries ?? []) {
    for (const l of logs ?? []) {
      all.push({
        id: l.id,
        calendarId: calendar.id,
        calendarName: calendar.calendarName,
        color: calendar.color,
        actor: uploaderName(members, l.actorId),
        actionName: l.actionName || l.action,
        at: l.createDt ?? '',
        time: formatLogTime(l.createDt),
      });
    }
  }
  all.sort((a, b) => (a.at < b.at ? 1 : a.at > b.at ? -1 : (a.id < b.id ? 1 : -1)));
  return all.slice(0, limit).map(({ at, ...rest }) => rest);
}
