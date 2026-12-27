/**
 * @작성자 : zemnnni
 * @파일명 : gifticon
 * @작성일 : 2026-12-26
 * @설명 : 기프티콘 보관함의 규칙. 만료 표시, 쓴 사람 글, 목록 새로 읽기와 합치기, 한 줄 찾기, 날짜 조각 읽기, 안내 글.
 *        React와 네트워크 없이 판단만 두어 node:test로 확인한다. 순서는 서버가 준 대로 두고 화면에서 바꾸지 않는다.
 */
import { imageExtension } from './album.js';
import { formatLogTime } from './dayPhotos.js';

export const USED_FILTERS = [{ value: 'N', label: '안 쓴 것' }, { value: 'Y', label: '사용 완료' }, { value: 'all', label: '전체' }];
export const TITLE_MAX = 100;
export const ACCESS_DENIED_CODE = 'PLAN002';
export const MISSING_CODE = 'PLAN051';
/* 안 쓴 기프티콘이 캘린더 한도(500개)를 넘는다 */
export const FULL_CODE = 'PLAN053';
export const FULL_UPLOAD_MESSAGE = '안 쓴 기프티콘은 500개까지 둘 수 있어요. 다 쓴 것은 사용 완료로 표시하거나 지워 주세요.';
export const FULL_RESTORE_MESSAGE = '안 쓴 기프티콘이 500개라 되돌릴 수 없어요. 안 쓴 것을 정리한 뒤 다시 해 주세요.';
export const GONE_MESSAGE = '이미 지워진 기프티콘이에요.';

export const PAGE_SIZE = 60;
const MAX_PAGE_SIZE = 120;
const SOON_DAYS = 7;

export const titleOf = (gifticon) => gifticon.title || '기프티콘';

const utcDay = (day) => { const [y, m, d] = day.split('-').map(Number); return Date.UTC(y, m - 1, d); };

/*
 * 만료 표시. 만료일이 없으면 null. today는 'YYYY-MM-DD'.
 * 결과: { state: 'plain' | 'soon'(7일 안) | 'past', text, until } - 쓴 것은 재촉할 까닭이 없어 늘 plain이다
 */
export function expiryOf({ expireDate, usedYn }, today) {
  if (!expireDate) return null;
  const [y, m, d] = expireDate.split('-').map(Number);
  const until = `${y === Number(today.slice(0, 4)) ? '' : `${y}년 `}${m}월 ${d}일까지`;
  const left = Math.round((utcDay(expireDate) - utcDay(today)) / 86400000);
  if (usedYn === 'Y' || left > SOON_DAYS) return { state: 'plain', text: until, until };
  if (left < 0) return { state: 'past', text: '기한 지남', until };
  return { state: 'soon', text: left === 0 ? '오늘까지' : `${until} (${left}일 남음)`, until };
}

/* 누가 언제 썼는지. 시각은 줄이 바뀔 때 갈라지지 않게 한 덩어리로 둔다 */
export function usedText({ usedByName, usedDt }) {
  return [usedByName && `${usedByName}님`, formatLogTime(usedDt).replace(/\s/g, '\u00a0')].filter(Boolean).join(' · ');
}

/*
 * 사용 완료가 된 뒤의 안내. myName은 이 캘린더에서 내 표시 이름(아직 모르면 빈 값).
 * mine: 내가 방금 눌렀는지. 눌렀어도 다른 사람이 먼저 표시했으면 서버가 그 사람 이름을 준다
 */
export function usedNotice({ usedByName }, myName, mine) {
  if (usedByName && usedByName === myName) return mine ? '사용 완료로 표시했어요.' : '사용 완료로 표시되어 있어요.';
  if (!usedByName) return mine ? '사용 완료로 표시했어요.' : '방금 다른 멤버가 사용 완료로 표시했어요.';
  return `${myName ? '방금 ' : ''}${usedByName}님이 사용 완료로 표시했어요.`;
}

/* 다음 쪽을 뒤에 붙인다. 쪽을 넘기는 사이 사용 완료로 바뀐 것은 다음 쪽에 한 번 더 오므로 거른다 */
export function appendGifticons(items, page) {
  const known = new Set(items.map((g) => g.id));
  return [...items, ...page.gifticons.filter((g) => !known.has(g.id))];
}

export const replaceGifticon = (items, row) => items.map((g) => (g.id === row.id ? row : g));

/* 처음부터 다시 읽되 보던 만큼(count) 채운다. readPage(used, cursor, limit) */
export async function readAgain(readPage, used, count) {
  let next = { items: [], cursor: null };
  do {
    const limit = Math.min(MAX_PAGE_SIZE, Math.max(PAGE_SIZE, count - next.items.length));
    const page = await readPage(used, next.cursor, limit);
    next = { items: appendGifticons(next.items, page), cursor: page.nextCursor };
  } while (next.cursor && next.items.length < count);
  return next;
}

/*
 * 새로 읽은 목록에, 이 화면에서 바꿔 거르기에서 벗어난 것(kept)을 보던 자리에 남긴다.
 * 그래야 "안 쓴 것"에서 사용 완료를 누른 카드가 흐려진 채 보인다. 거르기를 바꾸거나 탭에 다시 들어오면 사라진다
 */
export function mergeKept(before, fresh, kept) {
  const merged = [...fresh];
  const known = new Set(fresh.map((g) => g.id));
  before.forEach((row, i) => {
    if (!kept.has(row.id) || known.has(row.id)) return;
    let at = 0;
    for (let j = i - 1; j >= 0 && at === 0; j--) at = merged.findIndex((g) => g.id === before[j].id) + 1;
    merged.splice(at, 0, row);
  });
  return merged;
}

/*
 * 한 줄의 지금 상태. 하나만 읽는 API가 없어 목록에서 찾는다. 알던 쪽(안 쓴 것·쓴 것)을 먼저, 없으면 다른 쪽을 본다. 없으면 null(지워짐).
 * 쓴 것은 쓴 시각 최신순이라, 방금 쓴 것이면 첫 쪽에 있고, 전에 쓴 것이면 그 시각을 지나칠 때까지만 읽는다
 */
export async function findGifticon(readPage, row) {
  const search = async (used) => {
    let cursor = null;
    do {
      const page = await readPage(used, cursor, MAX_PAGE_SIZE);
      const found = page.gifticons.find((g) => g.id === row.id);
      if (found) return found;
      const last = page.gifticons[page.gifticons.length - 1];
      if (used === 'Y' && (row.usedYn === 'N' || !last || last.usedDt < row.usedDt)) return null;
      cursor = page.nextCursor;
    } while (cursor);
    return null;
  };
  return await search(row.usedYn) ?? search(row.usedYn === 'Y' ? 'N' : 'Y');
}

/* 고치기에서 보낼 두 값. 손댄 칸(edits에 든 것)만 바꾸고, 나머지는 방금 읽은 줄의 값을 써서 다른 멤버가 고친 것을 지우지 않는다 */
export const editedValues = ({ title, expireDate }, edits) => ({ title, expireDate, ...edits });

/* 저장 직전에 다시 읽지 못해 저장하지 않았을 때의 글. 캘린더에서 빠졌으면 그 까닭을 붙인다 */
export const unsavedMessage = ({ code, detail }) => `저장하지 못했어요. ${(code === ACCESS_DENIED_CODE && detail) || '잠시 뒤 다시 시도해 주세요.'}`;

/* 날짜 칸의 조각(연, 월, 일) 글자. 'empty' | 'full' | 'partial'(덜 적었거나 없는 날짜) */
export function datePartsState([y, m, d]) {
  if (!y && !m && !d) return 'empty';
  if (y.length !== 4 || m.length !== 2 || d.length !== 2) return 'partial';
  const date = new Date(Date.UTC(Number(y), Number(m) - 1, Number(d)));
  return date.getUTCMonth() === Number(m) - 1 && date.getUTCDate() === Number(d) ? 'full' : 'partial';
}

export const gifticonImagePath = (calendarId, gifticon, kind) => `/api/v1/plan/calendars/${calendarId}/gifticons/${gifticon.id}/${kind}`;

/* 내려받는 파일 이름. 기프티콘의 이름은 넣지 않는다 */
export const gifticonFileName = ({ expireDate }, type) => `gifticon${expireDate ? `-${expireDate}` : ''}.${imageExtension(type)}`;
