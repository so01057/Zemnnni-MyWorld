/**
 * @파일명 : vlog
 * @설명 : 글 종류(맛집 리뷰·vlog)와 vlog가 간 곳 목록의 순수 함수(T-128b). 서버 규칙은 yuunnmy.md "입력 모델"의 postType·places.
 *        간 곳 한 칸은 { key, place, manualPlace, mode }로, 맛집 리뷰의 장소 칸(고른 카드, 직접 넣기 글, 넣는 길)과 같은 것을 칸마다 따로 든다.
 *        아무것도 넣지 않은 칸은 보내지 않는다. vlog에는 가게 이름이 없어 직접 넣기의 이름이 따라갈 것도 없다.
 */
import { cleanPlace, emptyManualPlace, manualPlaceErrors, manualPlaceName, hasManualText, placeToSave, placeView, samePlace, usesManualText } from './place.js';

export const POST_REVIEW = 'REVIEW';
export const POST_VLOG = 'VLOG';
export const POST_TYPES = [{ value: POST_REVIEW, label: '맛집 리뷰' }, { value: POST_VLOG, label: 'vlog' }];
export const PLACES_MAX = 10;
export const PLACE_WHAT = '장소 이름';
/* vlog의 포인트 카드 이름. 오류, 칸 이름, 안내가 모두 이 이름으로 부른다 */
export const DAY_WHAT = '그날 있었던 일';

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
  return slots.filter((slot) => !isEmptySlot(slot)).map((slot) => (slotUsesText(slot)
    ? newSlot({ place: slotToSave(slot), mode: slot.mode })
    : { ...slot, place: slotToSave(slot), manualPlace: { ...slot.manualPlace, undo: null } }));
}

export function moveSlot(slots, index, delta) {
  const to = index + delta;
  if (!slots[index] || !slots[to]) return slots;
  const next = [...slots];
  [next[index], next[to]] = [next[to], next[index]];
  return next;
}

/*
 * 글 종류를 바꾼 폼. 두 종류의 칸을 모두 들고 있어 오가도 적은 것이 남는다.
 * 장소는 서버가 종류를 바꿀 때처럼 옮겨 채운다: 처음 vlog로 가면 맛집 리뷰의 장소가 첫 번째 간 곳이 되고, 맛집 리뷰의 장소가 비었는데 간 곳이 하나면 그곳이 맛집 리뷰의 장소가 된다.
 * 맛집 리뷰의 장소를 넣는 길(placeMode)은 폼 밖에 있어 함께 받고 돌려준다
 */
export function switchPostType(form, postType, placeMode) {
  if (form.postType === postType) return { form, placeMode };
  const next = { ...form, postType, visited: [...new Set([...form.visited, form.postType, postType])] };
  if (postType === POST_VLOG) {
    if (form.visited.includes(postType)) return { form: next, placeMode };
    const { place, manualPlace, storeName } = form;
    if (!place && !hasManualText(manualPlace)) return { form: next, placeMode };
    /* 따라가던 가게 이름은 vlog에서 주제가 되므로 지금 이름을 적어 둔다 */
    const name = hasManualText(manualPlace) ? manualPlaceName(manualPlace, storeName) : null;
    next.places = [newSlot({ place, manualPlace: { ...manualPlace, name, undo: null }, mode: placeMode })];
    return { form: next, placeMode };
  }
  const filled = form.places.filter((slot) => !isEmptySlot(slot));
  if (form.place || hasManualText(form.manualPlace) || filled.length !== 1) return { form: next, placeMode };
  next.place = filled[0].place;
  next.manualPlace = { ...filled[0].manualPlace, undo: null };
  return { form: next, placeMode: filled[0].mode };
}
