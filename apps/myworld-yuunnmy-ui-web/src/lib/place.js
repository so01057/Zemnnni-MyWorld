/**
 * @파일명 : place
 * @설명 : 네이버 지역 검색으로 고르거나 직접 넣은 가게(place)를 다루는 순수 함수. 검색어 만들기, 검색 실패 갈래, 보낼 값 정리, 같은지 보기,
 *        카드·초안 place 블록에 보일 값(이름·분류·주소·안전한 지도 링크), 직접 넣기 칸의 검사와 네이버 지도 "공유" 글 나누기.
 *        직접 넣은 장소는 따로 표시해 저장하지 않고 좌표가 모두 빈 것으로 본다.
 *        서버 규칙은 yuunnmy.md "입력 모델" place와 "가게 검색". 결과 글은 태그가 있어도 글로만 보인다(화면은 React 글로만 넣는다).
 */
import { safeHref } from './draftReport.js';

export const PLACE_FIELDS = ['name', 'category', 'address', 'roadAddress', 'mapx', 'mapy', 'link'];
export const PLACE_QUERY_MAX = 50;

/* 검색어(처음 값은 가게 이름)를 정리한다. 비었거나 50자를 넘으면 null(서버는 400 errors.query) */
export function placeQuery(text) {
  const q = String(text ?? '').trim().replace(/\s+/g, ' ');
  if (!q || [...q].length > PLACE_QUERY_MAX) return null;
  return q;
}

/*
 * 검색 실패를 화면 갈래로.
 *   'unavailable'  503 REVIEW030: 서버에 검색 키가 없다. 찾기 버튼을 숨기고 장소 없이 저장할 수 있다고 안내
 *   'failed'       502 REVIEW031(네이버 실패)·429 REVIEW032(1분 10번)·그 밖의 오류: "지금 찾을 수 없어요" 안내
 */
export const searchFailure = (err) => (err?.code === 'REVIEW030' ? 'unavailable' : 'failed');

export const SEARCH_FAILED_TEXT = '지금 찾을 수 없어요. 잠시 뒤 다시 찾거나, 주소를 직접 넣어 주세요. 장소 없이도 저장돼요.';
export const SEARCH_UNAVAILABLE_TEXT = '가게 검색을 쓸 수 없어요. 주소를 직접 넣을 수 있고, 장소 없이도 저장돼요.';
export const NO_RESULTS_TEXT = '이 검색어로 찾은 장소가 없어요. 동네나 지점 이름으로 바꿔 보세요.';

/* 보낼 place 값: 알려진 칸만 글자로. 이름이 없으면 null(지움) */
export function cleanPlace(place) {
  if (!place || !String(place.name ?? '').trim()) return null;
  return Object.fromEntries(PLACE_FIELDS.map((k) => [k, String(place[k] ?? '').trim()]));
}

export const samePlace = (a, b) => JSON.stringify(cleanPlace(a)) === JSON.stringify(cleanPlace(b));

/* 검색 결과 목록. 배열이 아니거나 이름이 빈 결과는 뺀다. key는 목록 안에서의 자리 */
export function placeResults(list) {
  return (Array.isArray(list) ? list : []).map(cleanPlace).filter(Boolean).slice(0, 5);
}

/*
 * 카드·place 블록에 보일 값. 주소는 도로명이 먼저, 없으면 지번(서버 place 블록의 address와 같은 규칙).
 * href는 http·https일 때만(아니면 링크 없이 글).
 */
export function placeView(place) {
  if (!place || !String(place.name ?? '').trim()) return null;
  return {
    name: String(place.name).trim(),
    category: String(place.category ?? '').trim(),
    address: String(place.roadAddress ?? '').trim() || String(place.address ?? '').trim(),
    href: place.link ? safeHref(place.link) : null,
  };
}

export const NO_QUERY_TEXT = '검색어를 적어 주세요(50자까지).';

/*
 * 찾기가 끝난 뒤 알림 칸에 읽힐 글(status), 보이는 경고(warning), 포커스를 둘 곳(focus).
 *   kind: 'noQuery' | 'results' | 'failed' | 'unavailable'
 *   focus: 'query' | 'result' | 'change' | 'find' | 'clear' | 'address'
 * 찾기·바꾸기 버튼이 남아 있으면 그 버튼으로, 503으로 버튼이 사라지면 지우기(장소 있음) 또는 직접 넣기의 주소 칸으로 돌린다.
 */
export function searchOutcome(kind, { count = 0, hasPlace = false } = {}) {
  const button = hasPlace ? 'change' : 'find';
  if (kind === 'noQuery') return { status: NO_QUERY_TEXT, warning: NO_QUERY_TEXT, focus: 'query' };
  if (kind === 'unavailable') return { status: SEARCH_UNAVAILABLE_TEXT, warning: '', focus: hasPlace ? 'clear' : 'address' };
  if (kind === 'failed') return { status: SEARCH_FAILED_TEXT, warning: SEARCH_FAILED_TEXT, focus: button };
  return count > 0
    ? { status: `네이버에서 가게 ${count}곳을 찾았어요.`, warning: '', focus: 'result' }
    : { status: '네이버에서 찾은 가게가 없어요.', warning: '', focus: button };
}

export const PLACE_NAME_MAX = 100;
export const PLACE_ADDRESS_MAX = 200;
const PLACE_LINK_MAX = 500;
export const SHARE_SPLIT_TEXT = '이름과 주소를 나눠 넣었어요.';
export const SHARE_LINK_TEXT = '지도 링크도 함께 담았어요.';
export const LINK_REMOVED_TEXT = '지도 링크를 뺐어요.';
export const NAME_LINK_LOST_TEXT = '이름을 바꿔 지도 링크를 뺐어요.';
export const LINK_RESTORED_TEXT = '지도 링크를 되돌렸어요.';
export const PASTE_UNDONE_TEXT = '붙여 넣기 전으로 되돌렸어요.';
export const UNSPLIT_TEXT = '공유 글을 나누지 못했어요. 주소만 남겨 주세요.';

/* 직접 넣기 칸 아래에 보이고 읽어 주는 안내: 이름을 바꿔 링크가 빠졌는지, 공유 글을 나눴는지, 지도 링크를 담았는지 */
export function manualNotice(manual, storeName) {
  if (manual.undo?.kind === 'name') return NAME_LINK_LOST_TEXT;
  return [manual.split && SHARE_SPLIT_TEXT, manualLink(manual, storeName) && SHARE_LINK_TEXT].filter(Boolean).join(' ');
}

/* 나누지 못한 공유 글이 주소 칸에 남아 있는가: "[네이버 지도]" 머리말이나 링크가 있다. 평범한 주소에는 없다 */
export const isUnsplitShare = (address) => /\[\s*네이버\s*지도\s*\]|https?:\/\//i.test(String(address ?? ''));

/* 이름 칸의 Enter: 주소가 비었으면 오류 없이 주소 칸으로('address'), 있으면 넣는다('submit') */
export const nameEnterAction = (manual) => (manual.address.trim() ? 'submit' : 'address');

/* 직접 넣은 장소: 좌표가 모두 비었다(검색 결과는 좌표를 준다) */
export const isManualPlace = (place) => !!place && !String(place.mapx ?? '').trim() && !String(place.mapy ?? '').trim();

/*
 * 직접 넣기 칸의 상태. name이 null이면 위의 가게 이름을 따라간다. link는 공유 글에서 담은 네이버 주소,
 * linkFor·linkName은 그 링크가 가리키는 주소 글과 이름(둘 중 하나가 달라지면 링크를 쓰지 않는다).
 * split은 방금 공유 글을 나눠 넣은 상태(이름이나 주소를 고치면 꺼진다), editing은 직접 넣은 장소를 "고치기"로 연 상태.
 * dropped는 검색 길에서 장소를 지워 이 글을 검색 길의 저장에 쓰지 않는 상태(칸을 고치면 꺼진다).
 * undo는 "되돌리기" 단추가 할 일: { kind: 'name' } 이름을 바꿔 빠진 링크, { kind: 'share', before } 공유 글이 바꾼 칸. 없으면 null
 */
export const emptyManualPlace = () => ({ name: null, address: '', link: '', linkFor: '', linkName: '', split: false, editing: false, dropped: false, undo: null });

export const manualPlaceName = (manual, storeName) => manual.name ?? String(storeName ?? '');

/* 칸을 고친 뒤의 상태. storeName은 이름이 따라가는 가게 이름 */
export function editManualPlace(manual, change, storeName) {
  const next = { ...manual, ...change };
  if ('name' in change || 'address' in change) next.split = Boolean(change.split);
  if ('link' in change) {
    next.linkFor = change.link ? next.address : '';
    next.linkName = change.link ? manualPlaceName(next, storeName) : '';
  }
  const changed = Object.keys(change).some((k) => change[k] !== manual[k]);
  if (changed) next.dropped = false;
  if (change.split) {
    const { undo, ...before } = manual;
    const filled = manualPlaceName(manual, storeName).trim() || manual.address.trim();
    return { ...next, undo: filled ? { kind: 'share', before } : null };
  }
  if ('name' in change) return offerLinkUndo(manual, next, storeName, storeName);
  return changed ? { ...next, undo: null } : next;
}

/* 띄어쓰기와 대소문자만 다른 이름은 같은 이름이다 */
const nameKey = (text) => String(text ?? '').normalize('NFC').replace(/\s+/g, '').toLowerCase();
const nameKept = (manual, storeName) => !manual.linkName || nameKey(manual.linkName) === nameKey(manualPlaceName(manual, storeName));

/* 담을 때의 주소로 시작하는 동안만(층·호를 이어 적은 때) 같은 주소로 본다 */
function addressKept(manual) {
  const spaced = (text) => String(text ?? '').trim().replace(/\s+/g, ' ');
  const from = spaced(manual.linkFor);
  const now = spaced(manual.address);
  return Boolean(from) && now.startsWith(from) && /^$|^[\s,(]/.test(now.slice(from.length));
}

/* 링크는 이름과 주소가 담을 때 그대로인 동안만. 아니면 빈 글자이고, 원래대로 적으면 다시 붙는다 */
export const manualLink = (manual, storeName) => (addressKept(manual) && nameKept(manual, storeName) ? manual.link : '');

/* 이름이 바뀐 뒤의 상태: 그 때문에 링크가 막 빠졌으면(또는 빠진 채 이름을 더 고치는 중이면) 되돌리기를 둔다 */
function offerLinkUndo(before, after, storeBefore, storeAfter) {
  const lost = Boolean(after.link) && addressKept(after) && !nameKept(after, storeAfter);
  const offer = lost && (before.undo?.kind === 'name' || Boolean(manualLink(before, storeBefore)));
  return { ...after, undo: offer ? { kind: 'name' } : null };
}

/* 가게 이름을 따라가던 이름이 가게 이름과 함께 바뀌었다 */
export const followStoreName = (manual, before, after) => offerLinkUndo(manual, manual, before, after);

export const withoutUndo = (manual) => (manual.undo ? { ...manual, undo: null } : manual);

/* "되돌리기": 이름을 바꾼 때는 새 이름을 두고 링크만, 공유 글을 붙인 때는 붙이기 전의 이름·주소·링크로 */
export function undoManualPlace(manual, storeName) {
  if (manual.undo?.kind === 'share') return { ...manual.undo.before, split: false, undo: null };
  if (manual.undo?.kind === 'name') return { ...manual, linkName: manualPlaceName(manual, storeName), undo: null };
  return manual;
}

/* 직접 넣기 칸에 적은 글이 있는가("고치기"로 연 칸은 비워도 있는 것으로 보고 검사한다) */
export const hasManualText = (manual) => manual.editing || Boolean(manual.address.trim() || manual.name?.trim());

/*
 * 화면에 보이는 것이 저장된다: 저장할 때 직접 넣기 글을 쓰는가. 직접 넣기 길이면 칸의 글을 쓴다.
 * 검색 길이면 고른 카드를 쓰고 글은 남겨 두되, 고른 장소가 없으면 글을 쓰고 그 사실을 보인다(placeSaveNotice).
 * 검색 길에서 장소를 지웠으면(dropped) 쓰지 않는다.
 * 직접 넣은 카드를 "고치기" 없이 볼 때는 칸이 없으므로 쓰지 않는다
 */
export function usesManualText({ place, manualPlace }, mode) {
  if (!manualPlace || !hasManualText(manualPlace)) return false;
  if (place && isManualPlace(place) && !manualPlace.editing) return false;
  return mode === 'manual' || (!place && !manualPlace.dropped);
}

/*
 * 저장하면 어느 장소가 들어가는지 알리는 한 줄. 화면만 보고 알 수 있으면 빈 글자.
 *   검색 길: 고른 장소 없이 직접 넣기 글이 저장될 때 그 글을 보인다
 *   직접 넣기 길: 카드와 칸이 함께 보일 때 어느 쪽인지 말한다
 */
export function placeSaveNotice({ place, manualPlace, storeName }, mode) {
  const uses = usesManualText({ place, manualPlace }, mode);
  const invalid = uses && Object.keys(manualPlaceErrors(manualPlace, storeName)).length > 0;
  if (mode === 'manual') {
    if (!place || (isManualPlace(place) && !manualPlace.editing)) return '';
    if (!uses) return '저장하면 위 장소가 들어가요. 아래에 주소를 적으면 그 주소로 바뀌어요.';
    return invalid ? '위 장소 대신 아래 글을 저장해요. 먼저 칸을 바르게 채워 주세요.' : '저장하면 위 장소 대신 아래에 적은 주소가 들어가요.';
  }
  if (!uses) return '';
  if (invalid) return '직접 넣기에 적다 만 글이 있어요. 저장하려면 마저 적거나 비워 주세요.';
  const { name, roadAddress, link } = manualPlaceValue(manualPlace, storeName);
  return `저장하면 직접 넣기에 적은 장소가 들어가요: ${name}, ${roadAddress}${link ? ' (지도 링크 포함)' : ''}`;
}

/*
 * 장소를 새로 고르거나 지운 뒤의 칸: "고치기"를 연 채 지우면 비우고, 그 밖에는 적은 글을 남긴다.
 * 검색 길에서 지웠으면 남긴 글을 저장에 쓰지 않게 표시한다
 */
export function manualAfterPlaceChange(manual, { cleared, mode }) {
  if (cleared && manual.editing) return emptyManualPlace();
  const next = { ...manual, editing: false, undo: null };
  return cleared && mode === 'search' && hasManualText(next) ? { ...next, dropped: true } : next;
}

/* 한 줄로: 줄 바꿈·탭 같은 제어 문자는 빈칸(서버는 제어 문자를 400으로 막는다) */
const oneLine = (text) => String(text ?? '').replace(/[\u0000-\u001f\u007f-\u009f\u2028\u2029]+/g, ' ').trim();

/* what은 이름 칸의 이름: 맛집 리뷰는 "가게 이름", vlog의 간 곳은 "장소 이름" */
export function manualPlaceErrors(manual, storeName, what = '가게 이름') {
  const errors = {};
  const name = oneLine(manualPlaceName(manual, storeName));
  const address = oneLine(manual.address);
  if (!name) errors.placeName = `${what}을 적어 주세요.`;
  else if ([...name].length > PLACE_NAME_MAX) errors.placeName = `${what}은 ${PLACE_NAME_MAX}자까지예요.`;
  if (!address) errors.placeAddress = '주소를 적어 주세요.';
  else if ([...address].length > PLACE_ADDRESS_MAX) errors.placeAddress = `주소는 ${PLACE_ADDRESS_MAX}자까지예요.`;
  return errors;
}

/* 직접 넣기 칸을 보낼 place로. 주소는 roadAddress에 넣고 나머지 칸은 빈 글자 */
export function manualPlaceValue(manual, storeName) {
  return cleanPlace({ name: oneLine(manualPlaceName(manual, storeName)), roadAddress: oneLine(manual.address), link: manualLink(manual, storeName) });
}

/* 보낼 장소: 화면에 보이는 것(usesManualText). 직접 넣기 글을 쓸 때인데 틀리면 고른 장소를 둔다(검사가 먼저 막는다) */
export function placeToSave({ place, manualPlace, storeName }, mode = 'search') {
  if (!usesManualText({ place, manualPlace }, mode) || Object.keys(manualPlaceErrors(manualPlace, storeName)).length) return place;
  return manualPlaceValue(manualPlace, storeName);
}

/* "고치기": 저장된 장소를 칸에 채운다. 이름이 가게 이름과 같으면 계속 따라간다 */
export function manualFromPlace(place, storeName) {
  const view = placeView(place);
  return {
    name: view.name === String(storeName ?? '').trim() ? null : view.name,
    address: view.address,
    link: String(place.link ?? ''),
    linkFor: place.link ? view.address : '',
    linkName: place.link ? view.name : '',
    split: false,
    editing: true,
    dropped: false,
    undo: null,
  };
}

/* 공유 글에서 담는 링크는 https이고 호스트가 naver.me·naver.com(하위 포함)일 때만 */
const naverLink = (line) => {
  if (!/^https:\/\/\S+$/.test(line) || line.length > PLACE_LINK_MAX) return false;
  try {
    const { protocol, hostname } = new URL(line);
    return protocol === 'https:' && /(^|\.)naver\.(me|com)$/.test(hostname);
  } catch { return false; }
};

const isUrl = (line) => /^https?:\/\//i.test(line);
/* 주소처럼 보이는 줄: 숫자가 있고 시·구·동·로·길 같은 말로 끝나는 토막이 있다(전화번호·안내 글은 아니다) */
const looksLikeAddress = (line) => /\d/.test(line) && /[가-힣](시|도|군|구|읍|면|동|리|로|길|가)(?=$|[\s,\d])/.test(line);

/*
 * 네이버 지도 "공유" 글: [네이버 지도] 머리줄, 이름, 주소, (있으면) 링크. 모양이 다르면 null.
 * 링크는 담기만 하고 열어 보지 않는다
 */
export function parseShareText(text) {
  const lines = String(text ?? '').split(/\r\n|\r|\n|\u2028/).map((l) => l.trim()).filter(Boolean);
  if (!/^\[\s*네이버\s*지도\s*\]$/.test(lines.shift() ?? '')) return null;
  const url = lines.length === 3 && isUrl(lines[2]) ? lines.pop() : '';
  if (lines.length !== 2 || isUrl(lines[0]) || isUrl(lines[1]) || !looksLikeAddress(lines[1])) return null;
  return { name: lines[0], address: lines[1], link: naverLink(url) ? url : '', split: true };
}

/* 모양이 다른 여러 줄 글은 줄을 이어 한 줄로 */
export const joinLines = (text) => String(text ?? '').split(/\r\n|\r|\n|\u2028/).map((l) => l.trim()).filter(Boolean).join(' ');
