/**
 * @파일명 : place
 * @설명 : 네이버 지역 검색으로 고른 가게(place)를 다루는 순수 함수. 검색어 만들기, 검색 실패 갈래, 보낼 값 정리, 같은지 보기,
 *        카드·초안 place 블록에 보일 값(이름·분류·주소·안전한 지도 링크).
 *        서버 규칙은 yuunnmy.md "입력 모델" place와 "가게 검색". 결과 글은 태그가 있어도 글로만 보인다(화면은 React 글로만 넣는다).
 */
import { safeHref } from './draftReport.js';

export const PLACE_FIELDS = ['name', 'category', 'address', 'roadAddress', 'mapx', 'mapy', 'link'];
export const PLACE_QUERY_MAX = 50;

/* 가게 이름으로 검색어를 만든다. 비었거나 50자를 넘으면 null(서버는 400 errors.query) */
export function placeQuery(storeName) {
  const q = String(storeName ?? '').trim().replace(/\s+/g, ' ');
  if (!q || [...q].length > PLACE_QUERY_MAX) return null;
  return q;
}

/*
 * 검색 실패를 화면 갈래로.
 *   'unavailable'  503 REVIEW030: 서버에 검색 키가 없다. 찾기 버튼을 숨기고 장소 없이 저장할 수 있다고 안내
 *   'failed'       502 REVIEW031(네이버 실패)·429 REVIEW032(1분 10번)·그 밖의 오류: "지금 찾을 수 없어요" 안내
 */
export const searchFailure = (err) => (err?.code === 'REVIEW030' ? 'unavailable' : 'failed');

export const SEARCH_FAILED_TEXT = '지금 찾을 수 없어요. 잠시 뒤 다시 찾거나, 지도 장소 없이도 저장돼요.';
export const SEARCH_UNAVAILABLE_TEXT = '가게 검색을 쓸 수 없어요. 지도 장소 없이도 저장돼요.';
export const NO_RESULTS_TEXT = '찾은 가게가 없어요. 이름을 바꿔 다시 찾아 주세요. 지도 장소 없이도 저장돼요.';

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

export const NO_QUERY_TEXT = '가게 이름을 먼저 적어 주세요(50자까지).';

/*
 * 찾기가 끝난 뒤 알림 칸에 읽힐 글(status), 보이는 경고(warning), 포커스를 둘 곳(focus).
 *   kind: 'noQuery' | 'results' | 'failed' | 'unavailable'
 *   focus: 'storeName' | 'result' | 'change' | 'find' | 'clear' | 'next'
 * 찾기·바꾸기 버튼이 남아 있으면 그 버튼으로, 503으로 버튼이 사라지면 지우기(장소 있음) 또는 다음 칸(카테고리)으로 돌린다.
 */
export function searchOutcome(kind, { count = 0, hasPlace = false } = {}) {
  const button = hasPlace ? 'change' : 'find';
  if (kind === 'noQuery') return { status: NO_QUERY_TEXT, warning: NO_QUERY_TEXT, focus: 'storeName' };
  if (kind === 'unavailable') return { status: SEARCH_UNAVAILABLE_TEXT, warning: '', focus: hasPlace ? 'clear' : 'next' };
  if (kind === 'failed') return { status: SEARCH_FAILED_TEXT, warning: SEARCH_FAILED_TEXT, focus: button };
  return count > 0
    ? { status: `네이버에서 가게 ${count}곳을 찾았어요.`, warning: '', focus: 'result' }
    : { status: '네이버에서 찾은 가게가 없어요.', warning: '', focus: button };
}
