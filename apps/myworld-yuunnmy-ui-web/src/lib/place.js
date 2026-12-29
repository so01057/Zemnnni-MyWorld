/**
 * @파일명 : place
 * @설명 : 네이버 지역 검색으로 고르거나 직접 넣은 가게(place)를 다루는 순수 함수. 검색어 만들기, 검색 실패 갈래, 보낼 값 정리, 같은지 보기,
 *        카드·초안 place 블록에 보일 값(이름·분류·주소·안전한 지도 링크), 직접 넣기 칸의 검사와 네이버 지도 "공유" 글 나누기.
 *        검색 칸 하나의 글을 가게 이름과 주소로 가르고(findPlaces), 주소로 고른 장소의 좌표를 지키거나 비운다(T-140b).
 *        직접 넣은 장소는 따로 표시해 저장하지 않고 좌표가 모두 빈 것으로, 주소로 찾은 장소는 좌표만 있고 분류와 링크가 빈 것으로 본다.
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

export const SEARCH_FAILED_TEXT = '지금 찾을 수 없어요. 잠시 뒤 다시 찾거나, 주소를 직접 넣어 주세요. 장소 없이도 저장돼요.';
export const SEARCH_UNAVAILABLE_TEXT = '가게 검색을 쓸 수 없어요. 주소를 직접 넣을 수 있고, 장소 없이도 저장돼요.';
export const TRY_ADDRESS_TEXT = '가게 이름으로 안 나오면 주소로 찾아 보세요.';
export const NO_ADDRESS_TEXT = '이 주소를 찾지 못했어요. 도로명과 번호까지 적어 주세요.';
export const NAME_OFF_TEXT = '가게 이름 검색을 쓸 수 없어요. 주소로 찾거나 직접 넣어 주세요.';
export const ADDRESS_OFF_TEXT = '주소 검색을 쓸 수 없어요. 주소를 직접 넣어 주세요.';
export const NO_NAME_TEXT = '이 이름으로 찾은 가게가 없어요. 주소를 직접 넣어 주세요.';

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

/*
 * 검색 칸의 글로 찾는다. 주소처럼 보이면 주소부터, 아니면 가게 이름부터 부르고, 결과가 없거나 그쪽 키가 없으면 다른 쪽을 한 번 더 부른다
 * ("○○로 3길 카페" 같은 가게 이름을 주소로 잘못 갈라도 찾게). 가게 이름은 50자까지라 더 긴 글은 주소로만 찾는다.
 *   off: 키가 없다고 이미 아는 쪽 { name, address }. 답에 새로 안 것까지 담아 돌려준다
 * 부른 검색이 실패하면 앞의 검색이 0개였어도 실패로 알린다. 한도에 걸린 것을 "없음"으로 보이지 않는다.
 *   isCurrent: 그사이 다른 일을 했으면 false. 더 부르지 않는다
 * 답의 kind: 'results' | 'empty' | 'failed'(502·429·네트워크) | 'unavailable'(두 키가 모두 없다)
 *   results는 way('name'|'address')와 results를, empty는 보일 글 text와 직접 넣기 단추를 둘지 manual을 함께 준다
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
      else return { kind: 'failed', off };
    }
  }
  if (off.name && off.address) return { kind: 'unavailable', off };
  return { kind: 'empty', ...emptyResult(asAddress, off), off };
}

function emptyResult(asAddress, off) {
  if (off.address) return { text: asAddress ? ADDRESS_OFF_TEXT : NO_NAME_TEXT, manual: true };
  if (asAddress) return { text: NO_ADDRESS_TEXT, manual: true };
  return off.name ? { text: NAME_OFF_TEXT, manual: true } : { text: TRY_ADDRESS_TEXT, manual: false };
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

/*
 * 고른 장소 카드의 지도 링크. link가 없으면(주소로 찾은 것, 직접 넣은 것) 주소로 찾는 네이버 지도 주소를 보일 때 만든다(저장하지 않는다).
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
 *   focus: 'query' | 'result' | 'change' | 'find' | 'clear' | 'address'
 * 결과가 없으면 바로 고쳐 찾도록 검색 칸으로, 실패면 남은 찾기·바꾸기 버튼으로, 503으로 검색 길이 사라지면 지우기(장소 있음) 또는 직접 넣기의 주소 칸으로 돌린다.
 */
export function searchOutcome({ kind, way, results = [], text = '', off }, hasPlace = false) {
  if (kind === 'noQuery') return { status: noQueryText(off), warning: noQueryText(off), focus: 'query' };
  if (kind === 'unavailable') return { status: SEARCH_UNAVAILABLE_TEXT, warning: '', focus: hasPlace ? 'clear' : 'address' };
  if (kind === 'failed') return { status: SEARCH_FAILED_TEXT, warning: SEARCH_FAILED_TEXT, focus: hasPlace ? 'change' : 'find' };
  if (kind === 'empty') return { status: text, warning: '', focus: 'query' };
  return { status: way === 'address' ? `네이버에서 주소 ${results.length}개를 찾았어요.` : `네이버에서 가게 ${results.length}곳을 찾았어요.`, warning: '', focus: 'result' };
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

/* 주소로 찾은 장소: 좌표는 있고 분류와 링크가 비었다. 네이버가 분류와 링크를 주지 않은 가게도 같은 꼴이라 카드에는 "네이버에서 찾음"이라고 적는다 */
export const isAddressPlace = (place) => !!place && !isManualPlace(place) && !String(place.category ?? '').trim() && !String(place.link ?? '').trim();

/* 카드에서 "고치기"로 이름과 주소를 고칠 수 있는 장소: 직접 넣은 것과 주소로 찾은 것. 주소로 찾은 것에 공유 글의 링크를 더해도 고칠 수 있다 */
export const isEditablePlace = (place) => isManualPlace(place) || (!!place && !String(place.category ?? '').trim());

/*
 * 직접 넣기 칸의 상태. name이 null이면 위의 가게 이름을 따라간다. link는 공유 글에서 담은 네이버 주소,
 * linkFor·linkName은 그 링크가 가리키는 주소 글과 이름(둘 중 하나가 달라지면 링크를 쓰지 않는다).
 * split은 방금 공유 글을 나눠 넣은 상태(이름이나 주소를 고치면 꺼진다), editing은 직접 넣은 장소를 "고치기"로 연 상태.
 * dropped는 검색 길에서 장소를 지워 이 글을 검색 길의 저장에 쓰지 않는 상태(칸을 고치면 꺼진다).
 * found는 주소로 찾은 결과의 주소와 좌표 { address, roadAddress, mapx, mapy }(없으면 null). 번호까지 같고 뒤에 층·호 같은 말만 이어진 동안만 좌표를 쓴다(foundKept).
 * undo는 "되돌리기" 단추가 할 일: { kind: 'name' } 이름을 바꿔 빠진 링크, { kind: 'share', before } 공유 글이 바꾼 칸. 없으면 null
 */
export const emptyManualPlace = () => ({ name: null, address: '', link: '', linkFor: '', linkName: '', split: false, editing: false, dropped: false, found: null, undo: null });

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

const spaced = (text) => String(text ?? '').trim().replace(/\s+/g, ' ');

/*
 * 공유 글의 지도 링크를 둘지 볼 때 쓰는, 담은 주소가 끝난 자리. 빈칸을 두어도 "-1", "번길 5", "9길 5", 다른 길의 번호가 이어지면 다른 주소다.
 * 적은 그대로와 괄호를 지운 글이 모두 통과해야 한다("110 (새빛동)-1"은 110-1이다).
 * 링크는 이름까지 같을 때만 두고 카드에서 눌러 볼 수 있어, 좌표(isAddressDetail)보다 느슨하다.
 * 그중 두 꼴만 같은 건물의 덧말로 남긴다(헷갈리면 뺀다): 괄호 하나 안에 길 이름과 번호만(SAME_ROAD_NOTE), " - " 뒤가 모두 층·호·동 말(dashUnits)
 */
const AFTER_ADDRESS = /^(?=$|[\s,(])(?![\s,]*[-‐-―−]\s*\d)(?!\s*번길)(?!.*(?:로|길) ?\d+(?:-\d+)?(?=$|[\s,()]))/;
const SAME_ROAD_NOTE = /^ ?\([가-힣][가-힣\d·]*(?:로|길) ?\d+(?:-\d+)?\)$/;
const dashUnits = (rest) => rest.startsWith(' - ') && rest.slice(3).split(' ').every((word) => UNIT.test(word));

/* 담은 주소로 시작하는 동안만(층·호를 이어 적은 때) 같은 주소로 본다 */
function startsWithAddress(address, base) {
  const from = spaced(base);
  const now = spaced(address);
  if (!from || !now.startsWith(from)) return false;
  const rest = now.slice(from.length);
  return [rest, rest.replace(/\([^()]*\)/g, ' ')].every((text) => AFTER_ADDRESS.test(text)) || SAME_ROAD_NOTE.test(rest) || dashUnits(rest);
}

const addressKept = (manual) => startsWithAddress(manual.address, manual.linkFor);

/*
 * 좌표를 둔 채 주소의 번호 뒤에 이어 적을 수 있는 말만 정해 둔다. 여기 없는 꼴은 모두 다른 주소로 본다(헷갈리면 좌표를 비운다).
 *   UNIT: 단위가 붙은 숫자(2층, 지하1층, B1층, 201호, 101동)와 가동·A동·상가동. 붙여 적어도 된다(101동202호).
 *        영문 층 표기(2F, B1, B1F. 대소문자 무관)는 홀로 적은 것만(B112F, 1F2F, B1B2는 아니다)
 *   건물 이름: 숫자가 없는 두 글자 이상의 말. 한 글자(의, 산, 및)와 주소를 잇는 말(번지, 다시, 에서), 옆·뒤편·부근·일대처럼 다른 자리를 가리키는 말,
 *        낱말 전체가 앞건물·건너·주변 같은 말(NEARBY_WORD), 다른 동네나 길로 끝나는 말은 아니다
 *   DONG_NAME: 괄호 안의 동 이름. 괄호 안에서만 이름에 숫자가 있을 수 있다(나래로1가, 새빛1동)
 */
const UNIT = /^(?:(?:(?:지하|지상|[A-Za-z])?제?\d+(?:층|호실?)|제?\d+동|(?:[가나다라마바사아자차카타파하A-Za-z]|상가)동)+|[Bb][1-9][Ff]?|[1-9]\d?[Ff])$/;
const BUILDING_WORD = /^[가-힣A-Za-z][가-힣A-Za-z&·]+$/;
const LINKING_WORD = /번지|번길|번째|필지|블록|블럭|다시|대시|에서|부터|까지|그리고|또는|혹은|근처|인근|건너편|맞은편|옆|뒤편|뒷편|부근|일대(?:에|$)|(?:시|군|구|읍|면|동|리|로|길)$/;
const NEARBY_WORD = /^(?:앞건물|뒷건물|앞집|옆집|뒷집|건너|반대편|주변|앞쪽|뒤쪽|옆쪽)$/;
const DONG_NAME = /^[가-힣]+(?:\d+가|\d*동|리)$/;

const isDetailWord = (word) => UNIT.test(word) || (BUILDING_WORD.test(word) && !LINKING_WORD.test(word) && !NEARBY_WORD.test(word));
const wordsOf = (text) => text.split(/[\s,]+/).filter(Boolean);

/* 번호 뒤의 글이 층·호·동, 괄호 안 동 이름, 건물 이름뿐인가. 빈 글이면 참 */
function isAddressDetail(rest) {
  if (rest && !/^[\s,(]/.test(rest)) return false;
  const inside = [];
  const outside = rest.replace(/\(([^()]*)\)/g, (_, text) => { inside.push(...wordsOf(text)); return ' '; });
  return wordsOf(outside).every(isDetailWord) && inside.every((word) => DONG_NAME.test(word) || isDetailWord(word));
}

/*
 * 도로명 주소(○○로 12, ○○로3길 4-5)나 지번(○○동 12-3, ○○리 산 1)의 번호까지. 저장된 장소를 다시 열면 뒤에 이어 적은 층·호가 원래 주소와
 * 붙어 있어, 층·호만 고친 것인지 보려면 번호까지만 견줘야 한다. 번호가 없거나(동 이름만 넣어 찾은 결과) 번호 뒤가 이어 적을 수 있는 말이 아니면 빈 글자
 */
const ADDRESS_NUMBER = /[가-힣\d](?:(?:로|길) ?(?:지하 ?)?|(?:동|리|가|읍|면) (?:산 ?)?)\d+(?:-\d+)?(?=$|[\s,(])/g;
export function addressBase(address) {
  const text = spaced(address);
  const ends = [...text.matchAll(ADDRESS_NUMBER)].map((m) => m.index + m[0].length);
  const end = ends.find((at) => isAddressDetail(text.slice(at)));
  return end ? text.slice(0, end) : '';
}

/*
 * 주소로 찾은 결과의 좌표를 그대로 쓸 수 있는가. 글이 같거나(빈칸은 달라도 된다) 번호까지 같고 그 뒤가 이어 적을 수 있는 말(isAddressDetail)일 때만 쓴다.
 * 틀린 좌표는 오토 포스팅이 지도에 핀으로 넣으므로 그 밖에는 비운다. 원래대로 적으면 다시 쓴다
 */
function sameSpot(address, from) {
  const now = spaced(address);
  const base = addressBase(from);
  return now === spaced(from) || (Boolean(base) && now.startsWith(base) && isAddressDetail(now.slice(base.length)));
}
const foundKept = ({ found, address }) => Boolean(found) && [found.roadAddress, found.address].filter(Boolean).some((from) => sameSpot(address, from));

/* 좌표가 빠진다는(빠졌다는) 안내. 보이는 글과 읽어 주는 글이 같다. addressOff는 주소 검색을 쓸 수 없어 다시 찾을 길이 없는 때 */
const spotText = (first, addressOff) => `${first} 블로그에 지도 대신 주소만 들어갈 수 있어요. ${addressOff ? '지금은 주소로 찾을 수 없어요.' : '지도를 넣으려면 주소로 다시 찾아 주세요.'}`;
export const spotDroppingText = (addressOff) => spotText('주소가 바뀌어 지도 위치가 빠져요.', addressOff);
export const spotLostText = (addressOff) => spotText('지도 위치가 빠졌어요.', addressOff);

/* 주소로 찾은 장소의 주소를 고쳐, 이대로 넣으면 좌표가 비는가. 주소를 비운 동안은 "주소를 적어 주세요"가 먼저라 아니다 */
export const dropsSpot = (manual) => Boolean(manual.found) && Boolean(spaced(manual.address)) && !foundKept(manual);

/*
 * 좌표가 빠진 채 들어간 장소인가. 저장하지 않고 칸(manual.lost)에만 두어 새로고침하면 "직접 넣음"만 남는다.
 * 서버에서 다시 받은 값과도 맞도록 좌표가 빈 같은 이름과 주소로 본다
 */
export const isLostPlace = (place, { lost }) => Boolean(lost) && isManualPlace(place)
  && spaced(place.name) === spaced(lost.name) && spaced(place.roadAddress) === spaced(lost.roadAddress);

/* 칸의 글을 장소(after)로 넣은 뒤의 빈 칸. 좌표가 이번에 빠졌거나, 빠져 있던 장소(before)를 좌표 없이 다시 고쳤으면 그 사실을 남긴다 */
export function settledManual(manual, before, after) {
  const lost = dropsSpot(manual) || (isLostPlace(before, manual) && isManualPlace(after));
  return lost ? { ...emptyManualPlace(), lost: after } : emptyManualPlace();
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
 * 고칠 수 있는 카드(isEditablePlace)를 "고치기" 없이 볼 때는 칸이 없으므로 쓰지 않는다
 */
export function usesManualText({ place, manualPlace }, mode) {
  if (!manualPlace || !hasManualText(manualPlace)) return false;
  if (place && isEditablePlace(place) && !manualPlace.editing) return false;
  return mode === 'manual' || (!place && !manualPlace.dropped);
}

/* "고치기"로 연 칸의 이름이나 주소가 그 장소와 달라졌는가 */
function editedPlace(place, manual, storeName) {
  const view = placeView(place);
  return Boolean(view && manual?.editing)
    && (spaced(manual.address) !== spaced(view.address) || (manual.name !== null && spaced(manualPlaceName(manual, storeName)) !== spaced(view.name)));
}

/*
 * 저장하면 어느 장소가 들어가는지 알리는 한 줄. 화면만 보고 알 수 있으면 빈 글자.
 *   검색 길: 고른 장소 없이 직접 넣기 글이 저장될 때 그 글을 보인다. "고치기"로 고치던 장소를 두고 온 때는 위 장소가 들어간다고 알린다
 *   직접 넣기 길: 카드와 칸이 함께 보일 때 어느 쪽인지 말한다
 */
export function placeSaveNotice({ place, manualPlace, storeName }, mode) {
  const uses = usesManualText({ place, manualPlace }, mode);
  const invalid = uses && Object.keys(manualPlaceErrors(manualPlace, storeName)).length > 0;
  if (mode === 'manual') {
    if (!place || (isEditablePlace(place) && !manualPlace.editing)) return '';
    if (!uses) return '저장하면 위 장소가 들어가요. 아래에 주소를 적으면 그 주소로 바뀌어요.';
    return invalid ? '위 장소 대신 아래 글을 저장해요. 먼저 칸을 바르게 채워 주세요.' : '저장하면 위 장소 대신 아래에 적은 주소가 들어가요.';
  }
  if (!uses) return place && editedPlace(place, manualPlace, storeName) ? '저장하면 위 장소가 들어가요. 고치던 내용은 저장되지 않아요.' : '';
  if (invalid) return '직접 넣기에 적다 만 글이 있어요. 저장하려면 마저 적거나 비워 주세요.';
  const { name, roadAddress, link } = manualPlaceValue(manualPlace, storeName);
  return `저장하면 직접 넣기에 적은 장소가 들어가요: ${name}, ${roadAddress}${link ? ' (지도 링크 포함)' : ''}`;
}

/*
 * 장소를 새로 고르거나 지운 뒤의 칸: "고치기"를 연 채면 비우고(고치던 이름과 주소는 그 장소를 고치는 동안에만 쓴다), 그 밖에는 적은 글을 남긴다.
 * 검색 길에서 지웠으면 남긴 글을 저장에 쓰지 않게 표시한다
 */
export function manualAfterPlaceChange(manual, { cleared, mode }) {
  if (manual.editing) return emptyManualPlace();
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

/*
 * 직접 넣기 칸을 보낼 place로. 주소는 roadAddress에 넣고 나머지 칸은 빈 글자.
 * 주소로 찾은 것이면 지번과 좌표를 함께 두고, 주소를 고치지 않았으면 두 주소도 찾은 그대로다
 */
export function manualPlaceValue(manual, storeName) {
  const place = { name: oneLine(manualPlaceName(manual, storeName)), roadAddress: oneLine(manual.address), link: manualLink(manual, storeName) };
  if (!foundKept(manual)) return cleanPlace(place);
  const { found } = manual;
  const same = spaced(manual.address) === spaced(found.roadAddress || found.address);
  return cleanPlace({ ...place, roadAddress: same ? found.roadAddress : place.roadAddress, address: found.address, mapx: found.mapx, mapy: found.mapy });
}

const foundOf = ({ address, roadAddress, mapx, mapy }) => ({ address: address ?? '', roadAddress: roadAddress ?? '', mapx, mapy });

/* 고른 주소를 직접 넣기 칸에 채운다. 이름은 비워 두고 사람에게 묻는다. editing은 이미 있는 장소를 바꾸는 중인가 */
export const manualFromAddress = (result, editing) => ({
  ...emptyManualPlace(), address: result.roadAddress || result.address, found: isManualPlace(result) ? null : foundOf(result), editing,
});

/* 고른 주소를 장소로. 건물 이름은 가게 이름이 아니므로 쓰지 않는다 */
export const addressPlace = (result, name) => cleanPlace({ ...foundOf(result), name: oneLine(name) });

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
    found: isManualPlace(place) ? null : foundOf(place),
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
export const looksLikeAddress = (line) => /\d/.test(line) && /[가-힣](시|도|군|구|읍|면|동|리|로|길|가)(?=$|[\s,\d])/.test(line);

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
