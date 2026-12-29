/**
 * @파일명 : vlog
 * @설명 : 글 종류(맛집 리뷰·vlog)와 vlog가 간 곳 목록의 순수 함수(T-128b). 서버 규칙은 yuunnmy.md "입력 모델"의 postType·places.
 *        장소는 폼의 places 하나뿐이다(T-128c). 한 칸은 { key, place, manualPlace, mode, query }(고른 카드, 직접 넣기 글, 넣는 길, 사람이 적은 검색어)이고,
 *        vlog는 목록 전체를, 맛집 리뷰는 첫 번째 칸을 보여 주고 보낸다. 맛집 리뷰에서 첫 번째 곳을 지우면 다음 곳이 그 자리에 올라온다.
 *        맛집 리뷰가 보여 주지 않는 두 번째 곳부터는 맛집 리뷰로 저장된 뒤에만 버리고, 그 전에는 몇 곳이 사라지는지 알린다(review.js placesNote).
 *        아무것도 넣지 않은 칸은 보내지 않는다. vlog에는 가게 이름이 없어 직접 넣기의 이름이 따라갈 것도 없다.
 */
import { cleanPlace, emptyManualPlace, manualPlaceErrors, manualPlaceName, hasManualText, placeToSave, placeView, samePlace, settledManual, usesManualText } from './place.js';

export const POST_REVIEW = 'REVIEW';
export const POST_VLOG = 'VLOG';
export const POST_TYPES = [{ value: POST_REVIEW, label: '맛집 리뷰' }, { value: POST_VLOG, label: 'vlog' }];
export const PLACES_MAX = 10;
export const PLACE_WHAT = '장소 이름';
/* vlog의 포인트 카드 이름. 오류, 칸 이름, 안내가 모두 이 이름으로 부른다 */
export const DAY_WHAT = '그날 있었던 일';

/* 찍은 시각을 모르는 사진(T-128f). takenAt 칸이 없는 옛 답은 모르는지 알 수 없어 치지 않는다 */
export const NO_TIME_TEXT = '찍은 시각 없음';
export const hasNoTime = (photo) => photo?.takenAt === null;

const BY_TIME_TEXT = '초안에는 찍은 시각 순서로 들어가요.';
/* vlog 사진 안내. 올라간 사진 가운데 주인이 초안에서 뺀 것(use 'OUT')은 빼고 본다. 서버가 고르는 규칙을 따라 장 수를 세지는 않는다 */
export function photoTimeHint(photos) {
  const list = (photos ?? []).filter((p) => p.use !== 'OUT');
  if (list.some((p) => p.takenAt === undefined)) return `${BY_TIME_TEXT} 여기서 바꾼 순서는 찍은 시각이 없는 사진에만 쓰여요.`;
  const missing = list.filter(hasNoTime).length;
  if (missing === 0) return BY_TIME_TEXT;
  if (missing === list.length) return `찍은 시각이 없어 올린 순서대로 들어가요.${list.length > 1 ? ' 순서를 바꿀 수 있어요.' : ''}`;
  return `${BY_TIME_TEXT} 찍은 시각이 없는 사진은 이야기에 맞는 자리에 놓아요. 언제 찍었는지 "${DAY_WHAT}"에 적으면 더 잘 맞아요.`;
}

export const isVlog = (it) => it?.postType === POST_VLOG;
export const postTypeLabel = (it) => (isVlog(it) ? 'vlog' : '맛집 리뷰');

let seq = 0;
export const newSlot = (part) => ({ key: `v${(seq += 1)}`, place: null, manualPlace: emptyManualPlace(), mode: 'search', ...part });
export const slotsFromPlaces = (places) => (Array.isArray(places) ? places : []).map(cleanPlace).filter(Boolean).map((place) => newSlot({ place }));

const slotUsesText = (slot) => usesManualText(slot, slot.mode);
export const isEmptySlot = (slot) => !slot.place && !slotUsesText(slot);
/* 이 칸을 저장하면 들어갈 장소. 빈 칸은 null */
export const slotToSave = (slot) => cleanPlace(placeToSave({ ...slot, storeName: '' }, slot.mode));
export const placesToSave = (slots) => slots.map(slotToSave).filter(Boolean);
export const samePlaces = (a, b) => a.length === b.length && a.every((place, i) => samePlace(place, b[i]));

/* 알림과 단추 이름에 쓸 이름. 아직 빈 칸이면 '' */
export const slotName = (slot) => (slot.place?.name ?? manualPlaceName(slot.manualPlace, '')).trim();

/* 칸마다의 오류 이름. 화면 칸의 id와 같은 모양이라 그 칸으로 포커스를 옮길 수 있다 */
export const slotField = (slot, name) => `places-${slot.key}-${name}`;

/* 이름과 주소가 모두 같은 장소는 서버가 받지 않는다. 이름만 같은 지점 둘은 된다 */
const twinKey = (place) => JSON.stringify([place.name.replace(/\s+/g, ' '), placeView(place).address]);

export function placesErrors(slots) {
  const errors = {};
  const seen = new Map();
  slots.forEach((slot, i) => {
    if (slotUsesText(slot)) {
      for (const [name, text] of Object.entries(manualPlaceErrors(slot.manualPlace, '', PLACE_WHAT))) errors[slotField(slot, name)] = text;
    }
    const place = slotToSave(slot);
    if (!place) return;
    const key = twinKey(place);
    if (seen.has(key)) errors.places ??= `${seen.get(key) + 1}번째와 ${i + 1}번째 장소가 이름도 주소도 같아요. 하나를 지워 주세요.`;
    else seen.set(key, i);
  });
  return errors;
}

/* 저장한 뒤의 칸: 저장된 장소가 카드로 보이고, 저장에 쓰지 않은 글은 남는다. 빈 칸은 뺀다. 카드가 된 칸은 key를 바꿔 새로 그린다(편 채로 남지 않게) */
export function slotsAfterSave(slots) {
  return slots.filter((slot) => !isEmptySlot(slot)).map((slot) => {
    const place = slotToSave(slot);
    return slotUsesText(slot)
      ? newSlot({ place, mode: slot.mode, manualPlace: settledManual(slot.manualPlace, slot.place, place) })
      : { ...slot, place, manualPlace: { ...slot.manualPlace, undo: null } };
  });
}

export function moveSlot(slots, index, delta) {
  const to = index + delta;
  if (!slots[index] || !slots[to]) return slots;
  const next = [...slots];
  [next[index], next[to]] = [next[to], next[index]];
  return next;
}

/* 맛집 리뷰의 장소 칸. 아직 없으면 빈 칸(목록에는 넣지 않는다) */
export const BLANK_SLOT = Object.freeze({ place: null, manualPlace: emptyManualPlace(), mode: 'search' });
export const headSlot = (form) => form.places[0] ?? BLANK_SLOT;
export const editHead = (form, patch) => ({ ...form, places: [{ ...(form.places[0] ?? newSlot()), ...patch }, ...form.places.slice(1)] });
/* 맛집 리뷰에서 첫 번째 곳을 지운 뒤의 목록. 빈 칸은 건너뛴다. 올라올 곳이 없으면 빈 목록 */
export const afterHeadRemoved = (slots) => slots.slice(1).filter((slot) => !isEmptySlot(slot));
export const NEXT_PLACE_TEXT = 'vlog에 적은 다음 장소예요. 이 글에 쓰지 않으면 지워 주세요.';
/* 맛집 리뷰로 저장하면 버려지는 곳의 수(빈 칸은 빼고 첫 번째 곳 뒤) */
export const otherPlaceCount = (slots) => slots.slice(1).filter((slot) => !isEmptySlot(slot)).length;
/* 검색어만 적고 고르지 않은 칸이 있는가. 글 종류를 바꾸면 그런 칸은 빠지고 검색어도 사라진다. 장소가 아니라 위의 수에는 들지 않는다 */
export const hasUnpickedQuery = (slots) => slots.some((slot) => isEmptySlot(slot) && Boolean(slot.query?.trim()));
export const UNPICKED_QUERY_TEXT = '고르지 않은 검색어는 저장되지 않아요.';
export const droppedPlacesText = (count) => `vlog에 적은 다른 장소 ${count}곳은 맛집 리뷰로 저장하면 사라져요.`;

/*
 * 글 종류를 바꾼 폼. 장소 목록은 하나라 옮기거나 채우지 않고 빈 칸만 뺀다. 가게 이름을 따라가던 첫 번째 칸의 직접 넣기 이름만
 * vlog에서는 지금 이름으로 적어 두고(가게 이름 칸이 주제가 된다), 고치지 않고 돌아오면 다시 따라가게 한다.
 */
export function switchPostType(form, postType) {
  if (form.postType === postType) return form;
  const [head, ...rest] = form.places.filter((slot) => !isEmptySlot(slot));
  const next = { ...form, postType, places: head ? [head, ...rest] : [] };
  if (!head) return next;
  if (postType !== POST_VLOG) {
    const { followed, ...slot } = head;
    if (followed === undefined || slot.manualPlace.name !== followed) return next;
    return { ...next, places: [{ ...slot, manualPlace: { ...slot.manualPlace, name: null } }, ...rest] };
  }
  if (head.manualPlace.name !== null || !hasManualText(head.manualPlace)) return next;
  const name = manualPlaceName(head.manualPlace, form.storeName);
  return { ...next, places: [{ ...head, followed: name, manualPlace: { ...head.manualPlace, name } }, ...rest] };
}
