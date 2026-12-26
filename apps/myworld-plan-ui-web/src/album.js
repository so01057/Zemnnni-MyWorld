/**
 * @작성자 : zemnnni
 * @파일명 : album
 * @작성일 : 2026-12-26
 * @설명 : 앨범 규칙. 쪽 이어 붙이기, 월 묶기, 고르기, 지운 뒤 줄이기, 사진 이름, 처음 보일 캘린더, 밀어 넘기기 판단.
 *        React와 네트워크 없이 판단만 두어 node:test로 확인한다.
 */
import { formatLogTime, uploaderName } from './dayPhotos.js';

export const PAGE_SIZE = 60;
/* 달로 건너뛸 때는 서버 한도(120)로 크게 받아 요청 수를 줄인다 */
export const JUMP_PAGE_SIZE = 120;
/* 서버가 한 번에 지우는 장수(MaxBulkDelete) */
export const MAX_SELECTED = 100;
export const MISSING_PHOTO_CODE = 'PLAN045';
export const LAST_CALENDAR_KEY = 'planLastCalendar';

export const monthOf = (photo) => photo.photoDate.slice(0, 7);

/* 다음 쪽을 뒤에 붙인다. 이미 있는 사진은 다시 넣지 않는다 */
export function appendPage(photos, page) {
  const known = new Set(photos.map((p) => p.id));
  return [...photos, ...(page?.photos ?? []).filter((p) => !known.has(p.id))];
}

export function monthTitle(month) {
  const [y, m] = month.split('-').map(Number);
  return `${y}년 ${m}월`;
}

export function dayTitle(day) {
  const [y, m, d] = day.split('-').map(Number);
  return `${y}년 ${m}월 ${d}일`;
}

/*
 * 앨범 순서(최신 날짜부터)의 사진을 달마다 묶는다. dayLabel은 날짜가 바뀌는 첫 사진에만 있다.
 * 장수는 photo-months의 값이다. 아직 다 받지 않은 달도 전체 장수를 보이기 위해서고, 그 달이 없으면 받은 장수를 쓴다.
 */
export function groupByMonth(photos, months) {
  const counts = new Map((months ?? []).map((m) => [m.month, m.count]));
  const groups = [];
  let day = null;
  for (const photo of photos) {
    const month = monthOf(photo);
    let group = groups[groups.length - 1];
    if (group?.month !== month) {
      group = { month, title: monthTitle(month), count: 0, cells: [] };
      groups.push(group);
    }
    group.cells.push({ photo, dayLabel: photo.photoDate === day ? null : `${Number(photo.photoDate.slice(8, 10))}일` });
    day = photo.photoDate;
  }
  return groups.map((g) => ({ ...g, count: Math.max(counts.get(g.month) ?? 0, g.cells.length) }));
}

/* 지운 사진만큼 목록과 달 장수를 줄인다. 0장이 된 달은 뺀다 */
export function removePhotos(photos, months, ids) {
  const gone = new Set(ids);
  const minus = {};
  for (const p of photos) if (gone.has(p.id)) minus[monthOf(p)] = (minus[monthOf(p)] ?? 0) + 1;
  return {
    photos: photos.filter((p) => !gone.has(p.id)),
    months: months.map((m) => ({ ...m, count: m.count - (minus[m.month] ?? 0) })).filter((m) => m.count > 0),
  };
}

/* 고른 캘린더가 목록에서 없어졌는지(지워짐, 멤버에서 빠짐). 목록을 받지 못했을 때는 App이 앞의 목록을 그대로 두므로 없어진 것이 아니다 */
export const isGone = (calendars, id) => Boolean(id) && !calendars.some((c) => c.id === id);

/* 보던 캘린더가 목록에서 없어졌을 때(캘린더에서 빠졌거나 지워짐). name은 창을 연 때의 이름, what은 하지 않은 일 */
export const lostNotice = (name, what) => ({ warn: true, text: `${name} 캘린더를 더 이상 볼 수 없어 ${what}.` });

/* 고르기를 뒤집는다. 한 번에 지울 수 있는 장수를 넘기면 그대로 둔다(같은 Set을 돌려준다) */
export function toggleSelected(selected, id) {
  if (!selected.has(id) && selected.size >= MAX_SELECTED) return selected;
  const next = new Set(selected);
  if (!next.delete(id)) next.add(id);
  return next;
}

/*
 * 고른 사진이 아직 있는지 알려면 목록을 더 읽어야 하는지. 모두 찾았거나, 끝까지 읽었거나, 고른 사진 가운데 가장 이른 날짜를
 * 지나쳤으면 더 읽지 않는다. minCount는 보던 자리가 줄지 않게 채울 장수다.
 */
export function needsMoreToCheck({ photos, cursor }, targets, minCount) {
  if (!cursor) return false;
  if (photos.length < minCount) return true;
  const known = new Set(photos.map((p) => p.id));
  const missing = targets.filter((t) => !known.has(t.id));
  if (missing.length === 0) return false;
  const oldest = missing.reduce((min, t) => (t.photoDate < min ? t.photoDate : min), missing[0].photoDate);
  return photos.length === 0 || photos[photos.length - 1].photoDate >= oldest;
}

/* 지우기가 PLAN045로 끝난 뒤, 다시 읽은 목록에 남은 것만 고른 채로 둔다 */
export function splitMissing(ids, photos) {
  const known = new Set(photos.map((p) => p.id));
  return { remaining: ids.filter((id) => known.has(id)), gone: ids.filter((id) => !known.has(id)) };
}

/*
 * 지우기 결과를 사람에게 알리는 글. result: { kind: 'deleted' | 'missing' | 'failed', count, remaining, gone, message }
 * warn이면 경고 모양으로 보인다.
 */
export function deleteNotice(result) {
  if (result.kind === 'deleted') return { warn: false, text: `사진 ${result.count}장을 지웠어요.` };
  if (result.kind === 'failed') return { warn: true, text: result.message };
  if (result.remaining.length === 0) return { warn: false, text: '이미 지워진 사진이에요.' };
  if (result.gone.length === 0) return { warn: true, text: '사진을 지우지 못했어요. 지우기를 다시 눌러 주세요.' };
  return { warn: true, text: `이미 지워진 사진이 있어서 아무것도 지우지 않았어요. 남은 ${result.remaining.length}장을 지우려면 지우기를 다시 눌러 주세요.` };
}

/* 올린 사람. 멤버 목록에 없으면 캘린더에서 나간 사람이다. 목록을 받지 못했으면(null) 이름을 말하지 않는다 */
export function albumUploader(members, userId) {
  if (!members) return '';
  return members.some((m) => m.userId === userId) ? uploaderName(members, userId) : '나간 멤버';
}

export function photoName(photo, uploader) {
  return `${dayTitle(photo.photoDate)} 사진${uploader ? `, 올린 사람 ${uploader}` : ''}`;
}

export function photoCaption(photo, uploader) {
  const at = formatLogTime(photo.createDt);
  /* 시각은 줄이 바뀔 때 "오후"와 "12:04"로 갈라지지 않게 한 덩어리로 둔다 */
  return [uploader, dayTitle(photo.photoDate), at && `${at.replace(/\s/g, '\u00a0')}에 올림`].filter(Boolean).join(' · ');
}

export const photoPath = (calendarId, photo, kind) => `/api/v1/plan/calendars/${calendarId}/photos/${photo.id}/${kind}?v=${photo.imageVersion}`;

const EXTENSIONS = { 'image/jpeg': 'jpg', 'image/png': 'png', 'image/webp': 'webp' };
export const imageExtension = (type) => EXTENSIONS[type] ?? 'jpg';
export const downloadName = (photo, type) => `photo-${photo.photoDate}.${imageExtension(type)}`;

/* 처음 보일 캘린더: 마지막으로 쓴 것, 없으면 달력에 보이는 첫 캘린더, 그것도 없으면 첫 캘린더 */
export function initialCalendarId(calendars, remembered, visibleIds) {
  const pick = calendars.find((c) => c.id === remembered) ?? calendars.find((c) => visibleIds.includes(c.id)) ?? calendars[0];
  return pick?.id ?? null;
}

/*
 * 지금 보일 캘린더. 캘린더 목록은 토큰이 바뀔 때도 다시 읽힌다. 보던 캘린더(shown)가 아직 있으면 그대로 두고,
 * 창이 떠 있거나 고르는 중이면(holding) 목록에서 없어졌어도 바꾸지 않는다. 바꾸면 올리기와 지우기가 고르지 않은 캘린더로 간다.
 */
export function shownCalendarId(shown, holding, calendars, remembered, visibleIds) {
  if (shown && (holding || calendars.some((c) => c.id === shown))) return shown;
  return initialCalendarId(calendars, remembered, visibleIds);
}

export function readLastCalendar(storage) {
  try {
    return storage?.getItem(LAST_CALENDAR_KEY) ?? null;
  } catch {
    return null;
  }
}

export function rememberCalendar(storage, id) {
  if (!id) return;
  try {
    storage?.setItem(LAST_CALENDAR_KEY, id);
  } catch (e) {
    console.warn('[album] 마지막으로 쓴 캘린더를 이 브라우저에 남기지 못했다', e?.name);
  }
}

const SWIPE_MIN = 48;
/* 손가락을 민 방향: 왼쪽으로 밀면 다음(1), 오른쪽이면 앞(-1). 짧거나 세로에 가까우면 0 */
export function swipeStep(start, end) {
  const dx = end.x - start.x;
  const dy = end.y - start.y;
  if (Math.abs(dx) < SWIPE_MIN || Math.abs(dx) < Math.abs(dy) * 1.5) return 0;
  return dx < 0 ? 1 : -1;
}

/* 크게 보던 사진이 지워진 뒤 보일 사진: 같은 자리의 다음 사진, 끝이었으면 앞 사진. 남은 것이 없으면 null */
export function nextAfterDelete(photos, index) {
  return photos[Math.min(index, photos.length - 1)]?.id ?? null;
}
