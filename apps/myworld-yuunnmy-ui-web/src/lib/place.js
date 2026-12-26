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

/* 직접 넣기 칸 아래에 보이고 읽어 주는 안내: 공유 글을 나눴는지, 지도 링크를 담았는지 */
export const manualNotice = (manual) => [manual.split && SHARE_SPLIT_TEXT, manual.link && SHARE_LINK_TEXT].filter(Boolean).join(' ');

/* 이름 칸의 Enter: 주소가 비었으면 오류 없이 주소 칸으로('address'), 있으면 넣는다('submit') */
export const nameEnterAction = (manual) => (manual.address.trim() ? 'submit' : 'address');

/* 직접 넣은 장소: 좌표가 모두 비었다(검색 결과는 좌표를 준다) */
export const isManualPlace = (place) => !!place && !String(place.mapx ?? '').trim() && !String(place.mapy ?? '').trim();

/*
 * 직접 넣기 칸의 상태. name이 null이면 위의 가게 이름을 따라간다. link는 공유 글에서 담은 https 주소.
 * split은 방금 공유 글을 나눠 넣은 상태(이름이나 주소를 고치면 꺼진다), editing은 직접 넣은 장소를 "고치기"로 연 상태, pending은 "저장"·"초안 만들기" 때 장소로 넣어야 할 글이 있는 상태
 */
export const emptyManualPlace = () => ({ name: null, address: '', link: '', split: false, editing: false, pending: false });

export function editManualPlace(manual, change) {
  const next = { ...manual, ...change };
  if ('name' in change || 'address' in change) next.split = Boolean(change.split);
  if (!next.address.trim()) next.link = '';
  next.pending = next.editing || Boolean(next.address.trim() || next.name?.trim());
  return next;
}

export const manualPlaceName = (manual, storeName) => manual.name ?? String(storeName ?? '');

/* 한 줄로: 줄 바꿈·탭 같은 제어 문자는 빈칸(서버는 제어 문자를 400으로 막는다) */
const oneLine = (text) => String(text ?? '').replace(/[\u0000-\u001f\u007f-\u009f\u2028\u2029]+/g, ' ').trim();

export function manualPlaceErrors(manual, storeName) {
  const errors = {};
  const name = oneLine(manualPlaceName(manual, storeName));
  const address = oneLine(manual.address);
  if (!name) errors.placeName = '가게 이름을 적어 주세요.';
  else if ([...name].length > PLACE_NAME_MAX) errors.placeName = `가게 이름은 ${PLACE_NAME_MAX}자까지예요.`;
  if (!address) errors.placeAddress = '주소를 적어 주세요.';
  else if ([...address].length > PLACE_ADDRESS_MAX) errors.placeAddress = `주소는 ${PLACE_ADDRESS_MAX}자까지예요.`;
  return errors;
}

/* 직접 넣기 칸을 보낼 place로. 주소는 roadAddress에 넣고 나머지 칸은 빈 글자 */
export function manualPlaceValue(manual, storeName) {
  return cleanPlace({ name: oneLine(manualPlaceName(manual, storeName)), roadAddress: oneLine(manual.address), link: manual.link });
}

/* "고치기": 저장된 장소를 칸에 채운다. 이름이 가게 이름과 같으면 계속 따라간다 */
export function manualFromPlace(place, storeName) {
  const view = placeView(place);
  return {
    name: view.name === String(storeName ?? '').trim() ? null : view.name,
    address: view.address,
    link: String(place.link ?? ''),
    split: false,
    editing: true,
    pending: true,
  };
}

const httpsLink = (line) => {
  if (!/^https:\/\/\S+$/.test(line) || line.length > PLACE_LINK_MAX) return false;
  try { return new URL(line).protocol === 'https:'; } catch { return false; }
};

/*
 * 네이버 지도 "공유" 글: [네이버 지도] 머리줄, 이름, 주소, (있으면) https 링크. 모양이 다르면 null.
 * 링크는 담기만 하고 열어 보지 않는다
 */
export function parseShareText(text) {
  const lines = String(text ?? '').split(/\r\n|\r|\n|\u2028/).map((l) => l.trim()).filter(Boolean);
  if (!/^\[\s*네이버\s*지도\s*\]$/.test(lines.shift() ?? '')) return null;
  const link = lines.length === 3 && httpsLink(lines[2]) ? lines.pop() : '';
  if (lines.length !== 2 || lines.some((l) => /^https?:\/\//i.test(l))) return null;
  return { name: lines[0], address: lines[1], link, split: true };
}

/* 모양이 다른 여러 줄 글은 줄을 이어 한 줄로 */
export const joinLines = (text) => String(text ?? '').split(/\r\n|\r|\n|\u2028/).map((l) => l.trim()).filter(Boolean).join(' ');
