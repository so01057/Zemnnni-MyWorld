/**
 * @파일명 : timeline
 * @설명 : 방 안 알림 목록 다루기. 서버는 새것부터 주고(id 순서가 곧 보여 주는 순서), 화면은 메신저처럼 새것을 아래에 둔다.
 *        시각은 서버가 UTC(RFC3339)로 주고, 사용자의 시간대는 화면만 알기 때문에 날짜 구분선과 시각 글자는 여기서 만든다.
 */
const byId = (a, b) => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0);

/* 서버가 준 한 쪽(새것부터)을 화면 순서(오래된 것부터)로 */
export const toTimeline = (items) => [...(items ?? [])].sort(byId);

/*
 * 방 하나의 목록 상태. nextBefore는 더 옛 쪽을 읽을 때 쓰는 서버 커서다.
 * hasNewer(있을 때만 true)는 안전 상한(capAround)으로 새 쪽을 내려 목록이 가장 새 알림까지 닿지 않는다는 뜻이다.
 */
export const EMPTY_ROOM = { timeline: [], hasNext: false, nextBefore: null };

/* 위로 올려 더 읽은 옛 쪽을 앞에 붙인다. 겹친 id는 새로 받은 것으로, 커서는 그 쪽의 것으로 */
export function prependOlder(room, page) {
  const older = page?.items ?? [];
  const seen = new Set(older.map((n) => n.id));
  return {
    timeline: toTimeline([...older, ...room.timeline.filter((n) => !seen.has(n.id))]),
    hasNext: !!page?.hasNext,
    nextBefore: page?.hasNext ? page.nextBefore ?? null : null,
    ...(room.hasNewer ? { hasNewer: true } : {}),
  };
}

/*
 * 가장 새 쪽을 (다시) 읽어 합친다: 처음 열 때, 30초마다, 창에 포커스가 돌아올 때.
 * - 다음 쪽이 없으면 서버가 준 것이 그 방의 전부다.
 * - 읽어 둔 목록과 이어지지 않으면(그사이 한 쪽보다 많이 왔다) 새 쪽부터 다시 시작한다. 사이가 빈 목록을 보이지 않는다.
 * - 이어지면 새 쪽이 덮는 구간(그 쪽의 가장 오래된 id 이상)은 서버 것으로 바꿔 다른 곳에서 지운 알림이 사라지게 하고,
 *   더 읽어 둔 옛 알림과 그 커서는 그대로 둔다.
 * - 새 쪽을 내린 목록(hasNewer)은 새 쪽과 이어지면 다시 가장 새 알림까지 닿는다. 이어지지 않을 때 keepPlace면(위를 읽는 중)
 *   받은 room을 그대로 돌려준다. 새 쪽부터 다시 시작하면 읽던 알림이 사라진다.
 */
export function mergeNewest(room, page, keepPlace = false) {
  const items = toTimeline(page?.items);
  if (!page?.hasNext || items.length === 0) return { timeline: items, hasNext: false, nextBefore: null };
  const oldest = items[0].id;
  const known = room.timeline;
  if (known.length === 0 || known[known.length - 1].id < oldest) {
    if (keepPlace && room.hasNewer && known.length > 0) return room;
    return { timeline: items, hasNext: true, nextBefore: page.nextBefore ?? null };
  }
  return { timeline: [...known.filter((n) => n.id < oldest), ...items], hasNext: room.hasNext, nextBefore: room.nextBefore };
}

/* 새 쪽을 내린 목록(hasNewer)의 끝보다 새 알림인지. 이런 알림은 목록에 더하지 않고 "새 알림 n개"로만 센다 */
export function isBeyond(room, item) {
  const known = room.timeline;
  return !!room.hasNewer && known.length > 0 && item.id > known[known.length - 1].id;
}

/*
 * 실시간 연결로 받은 알림 하나를 더한다. id 순서 자리에 넣으므로 보통은 맨 끝이다.
 * - 같은 id가 이미 있으면 받은 room을 그대로 돌려준다(같은 알림이 두 번 와도 한 번만 보인다).
 * - 아직 읽지 않은 옛 쪽(hasNext)에 들어갈 늦게 도착한 옛 알림은 더하지 않는다. 위로 올려 읽을 때 나온다.
 * - 새 쪽을 내린 목록(hasNewer)의 끝보다 새 알림도 더하지 않는다(isBeyond). 더하면 사이가 빈 목록이 된다. 맨 아래로 가면 새 쪽을 다시 읽는다.
 */
export function appendLive(room, item) {
  const known = room.timeline;
  if (known.some((n) => n.id === item.id)) return room;
  if (isBeyond(room, item)) return room;
  if (room.hasNext && known.length > 0 && item.id < known[0].id) return room;
  return { ...room, timeline: toTimeline([...known, item]) };
}

/*
 * before에는 없고 after에는 있는 안 읽은 알림 수: 맨 아래를 보고 있지 않을 때 "새 알림 n개" 표시에 쓴다.
 * id 크기는 보지 않는다. id는 발생 시각을 따르므로 늦게 도착한 알림과 같은 초의 알림은 보던 목록의 가장 새 id보다 작을 수 있다.
 */
export function countAdded(before, after) {
  if (before.length === 0) return 0;
  const seen = new Set(before.map((n) => n.id));
  return after.filter((n) => !seen.has(n.id) && n.readYn !== 'Y').length;
}

/*
 * 읽음으로 바꿀 위치(가장 새 알림의 id). 보낼 것이 없으면 null.
 * 서버는 "이 id까지(포함)"만 받는다. 목록의 가장 새 id를 보내면 그보다 id가 작은 늦게 온 알림도 함께 읽음이 된다.
 * sent는 이미 읽음으로 보낸 알림 id들이다(unreadIds). 화면은 "새 알림" 표시를 남겨 두므로(readYn은 받은 그대로다),
 * 아직 보내지 않은 안 읽은 알림이 남아 있을 때만 다시 보낸다. id가 보낸 위치보다 큰지는 보지 않는다.
 */
export function readUpTo(timeline, sent = null) {
  if (!timeline.some((n) => n.readYn !== 'Y' && !sent?.has(n.id))) return null;
  return timeline[timeline.length - 1].id;
}

/* 목록의 안 읽은 알림 id들. 읽음 요청이 성공하면 그때 보낸 목록의 이것이 "이미 보낸 것"이 된다 */
export const unreadIds = (timeline) => new Set(timeline.filter((n) => n.readYn !== 'Y').map((n) => n.id));

/* 방 화면이 들고 있는 알림 수의 상한 */
export const ROOM_LIMIT = 500;

/*
 * 목록이 상한을 넘으면 오래된 것부터 내린다. 내린 것은 위로 올리면 다시 받도록 커서를 남은 것 가운데 가장 오래된 id로 둔다
 * (서버의 before는 그 id보다 오래된 쪽을 준다). 넘지 않으면 받은 room을 그대로 돌려준다.
 */
export function capNewest(room, limit = ROOM_LIMIT) {
  const over = room.timeline.length - limit;
  if (over <= 0) return room;
  const timeline = room.timeline.slice(over);
  return { ...room, timeline, hasNext: true, nextBefore: timeline[0].id };
}

/* 위를 읽는 중에도 넘지 않는 안전 상한. 위를 읽는 동안에는 ROOM_LIMIT로 내리지 않으므로 이것이 없으면 목록이 끝없이 커진다 */
export const ROOM_HARD_LIMIT = 2000;

/*
 * 위를 읽는 중에 목록이 안전 상한을 넘으면 지금 보는 알림(anchorId, 화면 맨 위에 보이는 것)에서 먼 쪽부터 내린다.
 * - 보는 자리가 아래쪽 절반이면 오래된 것을 내리고 커서를 남은 것 가운데 가장 오래된 id로 둔다(capNewest와 같다).
 * - 위쪽 절반이면(위로 올려 옛 알림을 계속 읽는 중) 새것을 내리고 hasNewer를 켠다. 맨 아래로 가면 새 쪽을 다시 읽는다.
 * 보는 알림과 그 가까운 쪽은 내리지 않는다. anchorId를 모르면 오래된 것을 내린다. 넘지 않으면 받은 room을 그대로 돌려준다.
 */
export function capAround(room, anchorId, limit = ROOM_HARD_LIMIT) {
  const known = room.timeline;
  const over = known.length - limit;
  if (over <= 0) return room;
  const found = anchorId == null ? -1 : known.findIndex((n) => n.id >= anchorId);
  const at = found < 0 ? known.length - 1 : found;
  const below = known.length - 1 - at;
  if (at >= below) {
    const drop = Math.min(over, at);
    if (drop <= 0) return room;
    const timeline = known.slice(drop);
    return { ...room, timeline, hasNext: true, nextBefore: timeline[0].id };
  }
  return { ...room, timeline: known.slice(0, known.length - Math.min(over, below)), hasNewer: true };
}

const formatter = (options, timeZone) => new Intl.DateTimeFormat('ko-KR', { ...options, ...(timeZone ? { timeZone } : {}) });
const valid = (iso) => {
  if (!iso) return null;
  const date = new Date(iso);
  return Number.isNaN(date.getTime()) ? null : date;
};

/* 같은 날인지 가르는 키(사용자 시간대의 YYYY-MM-DD). 읽지 못한 시각은 빈 문자열 */
export function dayKey(iso, timeZone) {
  const date = valid(iso);
  if (!date) return '';
  const parts = formatter({ year: 'numeric', month: '2-digit', day: '2-digit' }, timeZone).formatToParts(date);
  const pick = (type) => parts.find((p) => p.type === type)?.value ?? '';
  return `${pick('year')}-${pick('month')}-${pick('day')}`;
}

/* 날짜 구분선 글자: 2026년 12월 23일 수요일 */
export function dayLabel(iso, timeZone) {
  const date = valid(iso);
  return date ? formatter({ year: 'numeric', month: 'long', day: 'numeric', weekday: 'long' }, timeZone).format(date) : '';
}

/* 알림 하나의 시각: 15:04 (24시간제) */
export function timeLabel(iso, timeZone) {
  const date = valid(iso);
  return date ? formatter({ hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }, timeZone).format(date) : '';
}

/* 방 목록의 마지막 알림 시각: 오늘이면 시각, 올해면 12월 3일, 그 밖에는 2025년 12월 3일 */
export function lastLabel(iso, now = new Date(), timeZone) {
  const date = valid(iso);
  if (!date) return '';
  const key = dayKey(iso, timeZone);
  const today = dayKey(now, timeZone);
  if (key === today) return timeLabel(iso, timeZone);
  const sameYear = key.slice(0, 4) === today.slice(0, 4);
  return formatter({ ...(sameYear ? {} : { year: 'numeric' }), month: 'long', day: 'numeric' }, timeZone).format(date);
}

/* 화면 순서의 알림을 날짜별 묶음으로: [{ key, label, items }] */
export function groupByDay(timeline, timeZone) {
  const groups = [];
  for (const item of timeline) {
    const key = dayKey(item.occurredAt, timeZone);
    const last = groups[groups.length - 1];
    if (last && last.key === key) last.items.push(item);
    else groups.push({ key, label: dayLabel(item.occurredAt, timeZone), items: [item] });
  }
  return groups;
}
