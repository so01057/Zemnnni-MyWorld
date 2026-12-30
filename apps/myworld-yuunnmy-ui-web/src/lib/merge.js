/**
 * @파일명 : merge
 * @설명 : 새로 받은 리뷰를 고치던 화면에 맞추는 순수 함수(T-128g). 저장 답, 사진이나 초안 때문에 다시 읽은 답이 모두 mergeAnswer 하나를 지난다.
 *        칸마다 기준(마지막으로 받은 저장된 값. 저장 답이면 보낸 값)과 화면을 견준다. 같으면 새 값으로 바꾸고, 다르면 화면 값을 둔다.
 *        화면에서 고친 칸이 다른 곳에서도 다르게 바뀌었으면 겹친 칸(clash)이다. 장소, 메뉴, 포인트는 목록 전체가 한 칸이다.
 *        답을 받지 못한 저장(lost)은 저장됐는지 모른다. 다시 읽은 값이 그때 보낸 값과 같으면 이 화면이 저장한 것이다(T-128i).
 */
import { DAY_WHAT, PLACES_MAX, isEmptySlot, isVlog, newSlot, samePlaces, switchPostType } from './vlog.js';
import { cleanPlace, manualPlaceErrors, placeToSave, samePlace, usesManualText } from './place.js';
import { sameMenus } from './menus.js';
import { samePoints } from './points.js';
import { sponsorState } from './sponsors.js';
import { cleanExtraRequest, formAfterSave, formFromReview, patchBody, resolveConceptId } from './review.js';

/* 화면의 장소. 적다 만 칸은 null이라 저장된 어느 장소와도 같지 않다(카드 위에 적다 만 글도 고친 것이다). 빈 칸은 뺀다 */
const shownPlaces = (form) => form.places.filter((slot) => !isEmptySlot(slot)).map((slot) => {
  const storeName = isVlog(form) || slot !== form.places[0] ? '' : form.storeName;
  const unfinished = usesManualText(slot, slot.mode) && Object.keys(manualPlaceErrors(slot.manualPlace, storeName)).length > 0;
  return unfinished ? null : cleanPlace(placeToSave({ ...slot, storeName }, slot.mode));
});

const sameText = (key) => (a, b) => a[key].trim() === b[key].trim();
const always = () => true;
const reviewOnly = (form) => !isVlog(form);

/* 폼의 칸. keys는 폼의 이름, sentIn은 그 폼으로 저장할 때 보내는 칸인가(vlog는 카테고리와 위치를 보내지 않는다). 겹친 칸은 이 순서로 알린다 */
const FIELDS = {
  storeName: { keys: ['storeName'], same: sameText('storeName'), sentIn: always, label: (form) => (isVlog(form) ? '주제' : '가게 이름') },
  category: { keys: ['category'], same: sameText('category'), sentIn: reviewOnly, label: () => '카테고리' },
  location: { keys: ['location'], same: sameText('location'), sentIn: reviewOnly, label: () => '위치' },
  points: { keys: ['points'], same: (a, b) => samePoints(a.points, b.points), sentIn: always, label: (form) => (isVlog(form) ? DAY_WHAT : '포인트') },
  menus: { keys: ['menus'], same: (a, b) => sameMenus(a.menus, b.menus), sentIn: always, label: () => '메뉴' },
  places: { keys: ['places'], same: (a, b) => samePlaces(shownPlaces(a), shownPlaces(b)), sentIn: always, label: () => '장소' },
  conceptId: { keys: ['conceptId'], same: (a, b) => a.conceptId === b.conceptId, sentIn: always, label: () => '컨셉' },
  sponsor: {
    keys: ['sponsorMode', 'sponsorTemplateId', 'sponsorCode'], sentIn: always, label: () => '협찬',
    same: (a, b) => JSON.stringify(sponsorState(a)) === JSON.stringify(sponsorState(b)),
  },
  extraRequest: { keys: ['extraRequest'], same: (a, b) => cleanExtraRequest(a.extraRequest) === cleanExtraRequest(b.extraRequest), sentIn: always, label: () => '추가 요청' },
  postType: { keys: ['postType'], same: (a, b) => a.postType === b.postType, sentIn: always, label: () => '글 종류' },
};
export const FIELD_NAMES = Object.keys(FIELDS);
const pick = (form, field) => Object.fromEntries(FIELDS[field].keys.map((key) => [key, form[key]]));

/* PATCH 본문에 든 칸 */
const BODY_FIELDS = { place: 'places', sponsorTemplateId: 'sponsor', sponsorCode: 'sponsor' };
export const sentFields = (body) => [...new Set(Object.keys(body).map((key) => BODY_FIELDS[key] ?? key))];

/* 맛집 리뷰는 첫 번째 곳만 보낸다 */
const sentForm = (form) => (isVlog(form) ? form : { ...form, places: form.places.slice(0, 1) });

/*
 * 실패했거나 답을 받지 못한 저장에서 보낸 것(T-128i). 다음 저장이 성공하거나 다시 읽을 때까지 lost 목록에 둔다.
 * 서버가 거절한 것(4xx)은 저장되지 않았으므로 landed가 거짓이다. 끊김과 5xx는 저장됐을 수 있다
 */
export const lostSave = (form, body, error) => ({ form: sentForm(form), fields: sentFields(body), body, landed: !(error?.status >= 400 && error.status < 500) });
const lostIn = (lost, field) => lost.filter((it) => it.fields.includes(field));
const landedIn = (lost) => lost.filter((it) => it.landed);

/* 보낸 본문이 저장됐다고 본 리뷰. 협찬은 두 칸이 한 묶음이다: 서버는 한 방식을 저장하면 다른 방식의 칸을 비운다 */
const withBody = (review, body) => ({ ...review, ...(sentFields(body).includes('sponsor') ? { sponsorTemplateId: null, sponsorCode: null } : {}), ...body });

/* 저장된 리뷰를 화면에 보이는 폼으로. 고친·보관된 컨셉은 화면이 스스로 지금 컨셉으로 바꾸므로 사람이 고친 것으로 보지 않게 여기서도 바꾼다 */
export function savedForm(review, concepts) {
  const form = formFromReview(review);
  return concepts ? { ...form, conceptId: resolveConceptId(review?.conceptId, review?.conceptName, concepts) } : form;
}

/* 화면의 장소를 저장된 것으로 바꾼 폼. 글 종류와 다른 칸은 그대로다. 같은 장소의 칸은 다시 그리지 않고, 아직 비어 있는 칸은 뒤에 남긴다 */
export function loadSavedPlaces(review, form) {
  const left = [...form.places];
  const places = shownPlaces(formFromReview(review)).map((place) => {
    const at = left.findIndex((slot) => !usesManualText(slot, slot.mode) && samePlace(slot.place, place));
    return at < 0 ? newSlot({ place }) : left.splice(at, 1)[0];
  });
  return { ...form, places: [...places, ...left.filter(isEmptySlot)].slice(0, Math.max(PLACES_MAX, places.length)) };
}

/* 저장한 뒤의 폼(formAfterSave)은 빈 장소 칸을 접는다. 저장하는 동안 더했거나 검색어를 적은 칸은 쓰는 중이라 남긴다 */
function afterSaved(now, form, sent) {
  const next = formAfterSave(now, form);
  if (!isVlog(next)) return next;
  const old = (slot) => sent.places.some((was) => was.key === slot.key && (was.query ?? '') === (slot.query ?? ''));
  return { ...next, places: [...next.places, ...form.places.filter((slot) => isEmptySlot(slot) && !old(slot))] };
}

/*
 * 화면 { review(마지막으로 받은 저장된 리뷰, 새 글은 null), form, clash, lost(답을 받지 못한 저장) }에 새로 받은 리뷰(now)를 맞춘다.
 *   sent    저장 답이면 { form(보낸 때의 폼), fields(보낸 칸) }. 보낸 칸의 새 값은 이 화면이 보낸 것이라 겹치지 않는다.
 *           보내는 사이 글 종류를 바꿨으면 종류와 장소를 함께 화면 값으로 둔다
 *   seen    겹쳤다는 안내를 바로 보여 준다는 뜻
 * 돌려주는 값: form, clash([{ field, seen }]), placesLoaded(다른 곳에서 바뀐 장소를 불러왔다), placesEdited(화면의 장소를 두었다), turned(글 종류가 저장된 것으로 바뀌었다)
 */
export function mergeAnswer({ review, form, clash = [], lost = [] }, now, { sent = null, seen = false, concepts = null } = {}) {
  const saved = savedForm(review, concepts);
  const next = savedForm(now, concepts);
  const same = (field, a, b) => FIELDS[field].same(a, b);
  const base = (field) => (sent && FIELDS[field].sentIn(sent.form) ? sent.form : saved);
  /*
   * 다시 읽은 답이면 보냈던 값도 기준이다. 보낸 뒤 처음 값으로 되돌린 칸도 고친 것이고, 보냈던 값이 저장돼 있으면 다른 곳의 변경이 아니다.
   * 서버가 거절한 저장은 저장되지 않았으니 치지 않는다. 같은 값이 저장돼 있어도 다른 곳에서 저장한 것이다
   */
  const unsure = (field) => (sent ? [] : lostIn(landedIn(lost), field));
  const mine = (field) => unsure(field).some((it) => same(field, it.form, next));
  /* 보낸 뒤에 또 고쳤는가 */
  const editedAfter = (field) => unsure(field).some((it) => !same(field, it.form, form));
  const edited = new Set(FIELD_NAMES.filter((field) => !same(field, base(field), form) || editedAfter(field)));
  const retyped = edited.has('postType');
  if (retyped && (sent || editedAfter('postType'))) edited.add('places');

  const turned = !retyped && form.postType !== next.postType;
  const shown = turned ? switchPostType(form, next.postType) : form;
  const fresh = sent ? afterSaved(now, shown, sent.form) : { ...next, places: loadSavedPlaces(now, shown).places };
  const touched = (field) => JSON.stringify(pick(sent.form, field)) !== JSON.stringify(pick(form, field));
  const merged = { ...shown };
  for (const field of FIELD_NAMES) {
    if (edited.has(field) || field === 'postType') continue;
    /* 값이 같으면 쓰던 모양(끝의 빈 줄, 띄어쓰기)을 둔다. 저장 답이면 저장하는 동안 손댄 칸만 */
    if (same(field, shown, next) && (!sent || (field !== 'places' && touched(field)))) continue;
    Object.assign(merged, pick(field === 'conceptId' ? next : fresh, field));
  }

  const elsewhere = (field) => !sent?.fields.includes(field) && !mine(field) && !same(field, saved, next);
  const kept = clash.filter((it) => edited.has(it.field) && !sent?.fields.includes(it.field) && !mine(it.field));
  const added = [...edited].filter((field) => elsewhere(field) && !same(field, shown, next) && !kept.some((it) => it.field === field));
  const all = [...kept, ...added.map((field) => ({ field, seen: false }))];
  return {
    form: merged,
    clash: seen ? seeClash(all, now, merged, concepts) : all,
    placesLoaded: !edited.has('places') && elsewhere('places'),
    placesEdited: edited.has('places'),
    turned,
  };
}

/*
 * 만든 리뷰(created)로 넘어갈 때 가져갈 폼. sent는 보낸 폼, form은 지금 화면. resent면 앞서 보낸 글로 만들어진 리뷰일 수 있어(T-128n)
 * 보낸 폼이 저장됐다고 보지 않고 받은 리뷰와 견준다.
 *   left    답을 기다리는 동안 고친 칸이 남았다. 쓰다 만 글일 수 있어 대신 저장하지 않는다
 *   resave  받은 리뷰가 보낸 글과 다르다. 넘어간 화면이 한 번 저장한다
 */
export function takeCreated(created, { sent, form, resent = false, concepts = null }) {
  const got = mergeAnswer({ review: null, form }, created, { sent: { form: sent, fields: FIELD_NAMES }, concepts }).form;
  const left = unsavedFields(created, got, concepts).length > 0;
  if (!resent) return { form: got, left, resave: false };
  const mine = mergeAnswer({ review: created, form }, created, { concepts }).form;
  return { form: mine, left, resave: !left && unsavedFields(created, mine, concepts).length > 0 };
}

/* 저장하면 저장된 값과 달라질 칸. 맛집 리뷰는 첫 번째 곳만 보내므로 뒤에 남은 곳은 치지 않는다. 저장됐을 수 있는 값(lost)과 달라도 남은 칸이다 */
export function unsavedFields(review, form, concepts, lost = []) {
  const saved = savedForm(review, concepts);
  const [was, shown] = saved.postType === form.postType ? [sentForm(saved), sentForm(form)] : [saved, form];
  const differs = (field) => !FIELDS[field].same(was, shown) || lostIn(landedIn(lost), field).some((it) => !FIELDS[field].same(it.form, sentForm(form)));
  return FIELD_NAMES.filter((field) => FIELDS[field].sentIn(form) && differs(field) && !(field === 'conceptId' && !form.conceptId));
}

/* PATCH 본문. 답을 받지 못한 저장이 들어가 있을 수 있으므로, 그 뒤 처음 값으로 되돌린 칸도 보낸다. 보낼 것이 없으면 null */
export function bodyToSend(review, form, lost = []) {
  const body = { ...patchBody(review, form) };
  for (const it of landedIn(lost)) Object.assign(body, patchBody(withBody(review, it.body), form));
  return Object.keys(body).length ? body : null;
}

/* 겹친 칸 가운데 지금 저장하면 다른 곳의 값을 덮는 것. 화면에 알리는 것은 이것뿐이다 */
export function shownClash(clash, review, form, concepts) {
  if (!clash.length) return clash;
  const unsaved = unsavedFields(review, form, concepts);
  return clash.filter((it) => unsaved.includes(it.field)).sort((a, b) => FIELD_NAMES.indexOf(a.field) - FIELD_NAMES.indexOf(b.field));
}

/* 지금 보이는 안내를 본 것으로 한다 */
export function seeClash(clash, review, form, concepts) {
  const shown = shownClash(clash, review, form, concepts);
  return clash.map((it) => (shown.includes(it) ? { ...it, seen: true } : it));
}

export const clashText = (shown, form) => (shown.length
  ? `다른 곳에서도 이 글이 바뀌었어요(${shown.map((it) => FIELDS[it.field].label(form)).join(', ')}). 저장하면 이 화면의 내용으로 바뀌어요.`
  : '');

/* "저장된 내용 불러오기": 보이는 겹친 칸만 저장된 값으로 바꾼다. 다른 칸은 그대로다 */
export function loadClash({ review, form, clash }, concepts) {
  const fields = shownClash(clash, review, form, concepts).map((it) => it.field);
  const saved = savedForm(review, concepts);
  const next = { ...form };
  for (const field of fields) Object.assign(next, pick(field === 'places' ? loadSavedPlaces(review, form) : saved, field));
  return { form: next, fields, clash: clash.filter((it) => !fields.includes(it.field)) };
}
