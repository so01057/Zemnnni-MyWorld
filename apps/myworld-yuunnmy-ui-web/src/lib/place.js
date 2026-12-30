/**
 * @파일명 : place
 * @설명 : 네이버에서 찾아 고른 장소(place)를 다루는 순수 함수. 검색어 만들기, 검색 실패 갈래, 보낼 값 정리, 같은지 보기,
 *        카드·초안 place 블록에 보일 값(이름·분류·주소·안전한 지도 링크), 카드 안에서 이름만 적거나 고치는 상태(naming).
 *        장소는 검색 칸 하나로만 넣는다(T-40do). 그 글을 가게 이름과 주소로 갈라 찾는다(findPlaces, T-140b).
 *        예전에 직접 넣어 저장한 장소는 좌표가 모두 빈 것으로, 주소로 찾은 장소는 좌표만 있고 분류와 링크가 빈 것으로 본다.
 *        서버 규칙은 yuunnmy.md "입력 모델" place와 "가게 검색". 결과 글은 태그가 있어도 글로만 보인다(화면은 React 글로만 넣는다).
 */
import { safeHref } from './draftReport.js';

export const PLACE_FIELDS = ['name', 'category', 'address', 'roadAddress', 'mapx', 'mapy', 'link'];
export const PLACE_QUERY_MAX = 50;

export const ADDRESS_QUERY_MAX = 100;

/* 검색 칸의 글(처음 값은 가게 이름)을 한 줄로 정리한다. 비었거나 100자를 넘으면 null(서버는 400 errors.query) */
export function placeQuery(text) {
  const q = String(text ?? '').trim().replace(/\s+/g, ' ');
  if (!q || [...q].length > ADDRESS_QUERY_MAX) return null;
  return q;
}

const NO_PLACE_OK_TEXT = '장소 없이도 초안을 만들 수 있어요.';
export const SEARCH_FAILED_TEXT = `네이버에 연결하지 못했어요. 잠시 뒤 다시 찾아 주세요. ${NO_PLACE_OK_TEXT}`;
export const SEARCH_LIMIT_TEXT = `짧은 시간에 너무 많이 찾았어요. 1분쯤 뒤에 다시 찾아 주세요. ${NO_PLACE_OK_TEXT}`;
export const SEARCH_UNAVAILABLE_TEXT = `검색 설정이 없어 지금은 장소를 찾을 수 없어요. ${NO_PLACE_OK_TEXT}`;
export const NOT_FOUND_TEXT = '찾지 못했어요. 도로명과 번호까지 넣어 다시 찾아 보세요.';
export const NAME_OFF_TEXT = '지금은 가게 이름으로 찾을 수 없어요. 주소로 찾아 주세요.';
/* 주소 검색이 꺼져 있으면 도로명을 넣어도 찾을 수 없다 */
export const NOT_FOUND_NO_ADDRESS_TEXT = `찾지 못했어요. 지금은 주소로 찾을 수 없어요. 가게 이름이나 지점 이름을 바꿔 보세요. ${NO_PLACE_OK_TEXT}`;

/* 검색 칸의 이름. 키가 없어 꺼진 쪽(off)은 적지 않는다 */
export function queryLabel(off) {
  if (off.name) return '주소';
  return off.address ? '가게 이름' : '가게 이름이나 주소';
}

/* 찾기 단추 곁의 안내. 키가 없어 꺼진 쪽(off)은 말하지 않는다. listed는 vlog의 간 곳(따라갈 가게 이름이 없다) */
export function searchHint(off, listed = false) {
  if (listed) {
    if (off.name) return '도로명과 번호로 찾아요.';
    return `동네나 지점 이름을 함께 적으면 잘 찾아요.${off.address ? '' : ' 주소로도 찾아요.'}`;
  }
  if (off.name) return '도로명과 번호로 찾아요. 고르면 초안 끝에 지도가 붙어요.';
  return `처음엔 가게 이름이에요. 동네·지점명${off.address ? '으로' : '이나 주소로'} 바꿔 찾을 수 있고, 고르면 초안 끝에 지도가 붙어요.`;
}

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

/* 주소 검색 결과 [{ address(지번), roadAddress, building, mapx, mapy }]. 두 주소가 모두 빈 결과는 뺀다 */
const ADDRESS_FIELDS = ['address', 'roadAddress', 'building', 'mapx', 'mapy'];
export function addressResults(list) {
  return (Array.isArray(list) ? list : [])
    .map((r) => Object.fromEntries(ADDRESS_FIELDS.map((k) => [k, String(r?.[k] ?? '').trim()])))
    .filter((r) => r.roadAddress || r.address).slice(0, 5);
}

/* 서버에 그 검색의 키가 없다는 답(503). 두 키는 서로 독립이다 */
const OFF_CODE = { name: 'REVIEW030', address: 'REVIEW048' };
/* 1분에 찾을 수 있는 횟수를 넘었다는 답(429) */
const LIMIT_CODE = 'REVIEW032';

/*
 * 검색 칸의 글로 찾는다. 주소처럼 보이면 주소부터, 아니면 가게 이름부터 부르고, 결과가 없거나 그쪽 키가 없으면 다른 쪽을 한 번 더 부른다
 * ("○○로 3길 카페" 같은 가게 이름을 주소로 잘못 갈라도 찾게). 가게 이름은 50자까지라 더 긴 글은 주소로만 찾는다.
 *   off: 키가 없다고 이미 아는 쪽 { name, address }. 답에 새로 안 것까지 담아 돌려준다
 * 부른 검색이 실패하면 앞의 검색이 0개였어도 실패로 알린다. 한도에 걸린 것을 "없음"으로 보이지 않는다.
 *   isCurrent: 그사이 다른 일을 했으면 false. 더 부르지 않는다
 * 답의 kind: 'results' | 'empty' | 'failed'(502·429·네트워크) | 'unavailable'(두 키가 모두 없다)
 *   results는 way('name'|'address')와 results를, empty와 failed는 보일 글 text를 함께 준다
 */
export async function findPlaces(query, reviews, known = {}, isCurrent = () => true) {
  const off = { ...known };
  const long = [...query].length > PLACE_QUERY_MAX;
  const asAddress = long || looksLikeAddress(query);
  const ways = long ? ['address'] : asAddress ? ['address', 'name'] : ['name', 'address'];
  for (const way of ways) {
    if (off[way] || !isCurrent()) continue;
    try {
      const results = way === 'address' ? addressResults(await reviews.placesByAddress(query)) : placeResults(await reviews.places(query));
      if (results.length) return { kind: 'results', way, results, off };
    } catch (err) {
      if (err?.code === OFF_CODE[way]) off[way] = true;
      else return { kind: 'failed', text: err?.code === LIMIT_CODE ? SEARCH_LIMIT_TEXT : SEARCH_FAILED_TEXT, off };
    }
  }
  if (off.name && off.address) return { kind: 'unavailable', off };
  return { kind: 'empty', text: off.address ? NOT_FOUND_NO_ADDRESS_TEXT : NOT_FOUND_TEXT, off };
}

/* 보일 주소는 도로명이 먼저, 없으면 지번(서버 place 블록의 address와 같은 규칙) */
export const shownAddress = (place) => String(place.roadAddress ?? '').trim() || String(place.address ?? '').trim();

/*
 * 카드·place 블록에 보일 값.
 * href는 http·https일 때만(아니면 링크 없이 글).
 */
export function placeView(place) {
  if (!place || !String(place.name ?? '').trim()) return null;
  return {
    name: String(place.name).trim(),
    category: String(place.category ?? '').trim(),
    address: shownAddress(place),
    href: place.link ? safeHref(place.link) : null,
  };
}

/*
 * 고른 장소 카드의 지도 링크. link가 없으면(주소로 찾은 것, 예전에 직접 넣은 것) 주소로 찾는 네이버 지도 주소를 보일 때 만든다(저장하지 않는다).
 * link가 있는데 http·https가 아니면 링크를 두지 않는다
 */
export function placeMapHref(place) {
  const view = placeView(place);
  if (!view) return null;
  if (String(place.link ?? '').trim()) return view.href;
  return view.address ? `https://map.naver.com/p/search/${encodeURIComponent(view.address)}` : null;
}

/* 빈 검색어 경고는 검색 칸 이름(queryLabel)에 맞춘다 */
export function noQueryText(off = {}) {
  const label = queryLabel(off);
  return `${label}${label === '가게 이름' ? '을' : '를'} 적어 주세요(100자까지).`;
}

/*
 * 찾기가 끝난 뒤 알림 칸에 읽힐 글(status), 보이는 경고(warning), 포커스를 둘 곳(focus).
 *   kind: 'noQuery' | 'results' | 'empty' | 'failed' | 'unavailable'
 *   focus: 'query' | 'result' | 'find' | 'reason'
 * 결과가 없으면 바로 고쳐 찾도록 검색 칸으로, 실패면 찾기 버튼으로 돌린다. 503으로 검색 칸이 사라지면 그 까닭을 적은 글로 옮긴다
 * (포커스가 그 글을 읽으므로 알림 칸은 비운다)
 */
export function searchOutcome({ kind, way, results = [], text = '', off }) {
  if (kind === 'noQuery') return { status: noQueryText(off), warning: noQueryText(off), focus: 'query' };
  if (kind === 'unavailable') return { status: '', warning: '', focus: 'reason' };
  if (kind === 'failed') return { status: text, warning: text, focus: 'find' };
  if (kind === 'empty') return { status: text, warning: '', focus: 'query' };
  return { status: way === 'address' ? `네이버에서 주소 ${results.length}개를 찾았어요.` : `네이버에서 가게 ${results.length}곳을 찾았어요.`, warning: '', focus: 'result' };
}

export const PLACE_NAME_MAX = 100;

/* 예전에 직접 넣은 장소(T-40do 전): 좌표가 모두 비었다(검색 결과는 좌표를 준다) */
export const isManualPlace = (place) => !!place && !String(place.mapx ?? '').trim() && !String(place.mapy ?? '').trim();

/* 주소로 찾은 장소: 좌표는 있고 분류와 링크가 비었다. 네이버가 분류와 링크를 주지 않은 가게도 같은 꼴이라 카드에는 "네이버에서 찾음"이라고 적는다 */
export const isAddressPlace = (place) => !!place && !isManualPlace(place) && !String(place.category ?? '').trim() && !String(place.link ?? '').trim();

/* 카드에서 "고치기"로 이름을 고칠 수 있는 장소: 사람이 이름을 붙인 것(주소로 찾은 것, 예전에 직접 넣은 것) */
export const isRenamable = (place) => isManualPlace(place) || (!!place && !String(place.category ?? '').trim());

/* 한 줄로: 줄 바꿈·탭 같은 제어 문자는 빈칸(서버는 제어 문자를 400으로 막는다) */
const oneLine = (text) => String(text ?? '').replace(/[\u0000-\u001f\u007f-\u009f\u2028\u2029]+/g, ' ').trim();

/* 고른 주소를 장소로. 건물 이름은 가게 이름이 아니므로 쓰지 않는다 */
export const addressPlace = ({ address, roadAddress, mapx, mapy }, name) => ({ name: oneLine(name), category: '', address, roadAddress, mapx, mapy, link: '' });

/*
 * 카드 안에서 이름을 적는 상태 naming: { name, place }. 적고 있지 않으면 null이다.
 *   name   적은 이름. null이면 위의 가게 이름을 따라간다(vlog의 간 곳은 따라갈 이름이 없다)
 *   place  이름을 붙일 장소. 주소로 막 고른 것이거나 "고치기"를 누른 그 장소다. 이름만 바뀌고 주소·좌표·링크는 그대로다
 */
export const renaming = (place) => ({ name: place.name, place });
export const namingName = (naming, storeName) => naming.name ?? String(storeName ?? '');

/* what은 이름 칸의 이름: 맛집 리뷰는 "가게 이름", vlog의 간 곳은 "장소 이름". 문제가 없으면 빈 글자 */
export function namingError(naming, storeName) {
  const name = oneLine(namingName(naming, storeName));
  if (!name) return '장소 이름을 적어 주세요.';
  return [...name].length > PLACE_NAME_MAX ? `장소 이름은 ${PLACE_NAME_MAX}자까지예요.` : '';
}

/* 보낼 장소: 이름을 적는 중이면 그 이름을 붙인 장소, 아니면 고른 장소. 이름이 틀리면 고른 장소를 둔다(검사가 먼저 막는다) */
export function placeToSave({ place, naming, storeName }) {
  if (!naming || namingError(naming, storeName)) return place;
  return { ...naming.place, name: oneLine(namingName(naming, storeName)) };
}

/* 주소처럼 보이는 글: 숫자가 있고 시·구·동·로·길 같은 말로 끝나는 토막이 있다 */
export const looksLikeAddress = (line) => /\d/.test(line) && /[가-힣](시|도|군|구|읍|면|동|리|로|길|가)(?=$|[\s,\d])/.test(line);
