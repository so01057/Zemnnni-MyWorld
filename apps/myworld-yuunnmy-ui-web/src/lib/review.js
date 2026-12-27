/**
 * @파일명 : review
 * @설명 : 리뷰 화면 규칙(순수 함수). 입력 폼(가게·카테고리·지도 장소·시킨 메뉴·포인트·컨셉·협찬 코드·작가에게 추가 요청)과 서버 값 오가기, 보낸 칸만 담는 PATCH 본문,
 *        직접 적는 위치 칸은 없다(T-40an, 지도 장소로 고른다). 예전 리뷰의 위치는 읽기 글로만 두고 지우기만 할 수 있다(PATCH location: "").
 *        협찬은 협찬 코드 하나다(T-40bo). 코드가 있으면 협찬 리뷰이고, 서버가 거른 값을 돌려준다(비우면 지운다).
 *        코드는 사이트 템플릿 + 코드 값, 또는 통째로 붙여 넣기 가운데 하나로 넣는다(T-40de, lib/sponsors.js sponsorState).
 *        협찬처(sponsorId)·협찬 문구(sponsorText)·sponsoredYn은 보내지 않는다(서버가 코드 유무로 정한다, T-40bg).
 *        작가에게 추가 요청(extraRequest, T-40bi)은 선택 여러 줄 글이고 비우면 지운다.
 *        글 종류(postType, T-128b)가 vlog면 간 곳(places) 여러 개를 쓰고 카테고리·위치는 쓰지 않는다. 장소는 폼의 places 하나이고 맛집 리뷰는 첫 번째 곳을 쓴다. 맛집 리뷰로 저장된 뒤에는 서버에 남는 한 곳만 남긴다(T-128c). 폼은 두 종류의 칸을 모두 들고,
 *        보내는 것은 고른 종류의 칸뿐이다(lib/vlog.js).
 *        입력 검사, 사진 순서 바꾸기, 사진 크기별 주소, 올리기 전 검사, 초안 생성 기다리기 판단, 주소 읽기.
 */
import { LIST_POLL_MS } from './draftStatus.js';
import { errorText } from './messages.js';
import { cleanMenus, menuErrors, menusFromReview, sameMenus } from './menus.js';
import { cleanPlace, emptyManualPlace, followStoreName, manualPlaceErrors, placeToSave, placeView, samePlace, usesManualText, withoutUndo } from './place.js';
import { cleanPoints, pointErrors, pointsFromReview, samePoints } from './points.js';
import { sponsorCreateFields, sponsorErrors, sponsorFormFromReview, sponsorPatchFields } from './sponsors.js';
import { DAY_WHAT, PLACES_MAX, PLACE_WHAT, POST_REVIEW, droppedPlacesText, headSlot, isEmptySlot, isVlog, newSlot, otherPlaceCount, placesErrors, placesToSave, samePlaces, slotField, slotToSave, slotsAfterSave, slotsFromPlaces } from './vlog.js';

export { placeToSave };

export const LIMITS = { storeName: 100, category: 50, caption: 500, extraRequest: 1000 };

/* 작가에게 추가 요청(T-40bi): 줄바꿈을 \n으로 맞추고 앞뒤 공백을 뗀 글. 서버도 같게 정리하고 1000자(코드 포인트)까지 받는다 */
export const cleanExtraRequest = (text) => String(text ?? '').replace(/\r\n?/g, '\n').trim();
export const extraRequestLength = (text) => [...cleanExtraRequest(text)].length;

/*
 * 확정한 뒤의 상태는 모두 읽기 전용이다(서비스 문서 "리뷰 상태": CONFIRMED → SAVED → PUBLISHED는 입력·사진·초안 어느 것도 못 바꾼다, 409 REVIEW012).
 * 화면은 서버 거절만 기다리지 않고 이 한 함수로 입력·사진·버튼을 막는다.
 */
export const LOCKED_STATUSES = ['CONFIRMED', 'SAVED', 'PUBLISHED'];
export const isLocked = (status) => LOCKED_STATUSES.includes(status);

/* 읽기 전용 안내 글. 임시저장·발행된 리뷰는 이미 블로그에 넣은 글이다 */
export function lockedNotice(status, vlog = false) {
  if (status === 'SAVED' || status === 'PUBLISHED') return '이미 블로그에 넣은 리뷰예요. 고칠 수 없어요.';
  if (status === 'CONFIRMED' && vlog) return `확정한 vlog예요. 메뉴·${DAY_WHAT}·사진·초안을 더 고칠 수 없어요.`;
  if (status === 'CONFIRMED') return '확정한 리뷰예요. 메뉴·포인트·사진·초안을 더 고칠 수 없어요.';
  return '';
}

/* 서버 리뷰를 폼으로. 메뉴·포인트는 편집 줄(빈 줄 하나 이상), 장소는 고른 가게 또는 null, 컨셉은 리뷰가 든 버전 id */
export function formFromReview(review) {
  const postType = review?.postType ?? POST_REVIEW;
  return {
    postType,
    places: slotsFromPlaces(isVlog({ postType }) ? review?.places : [review?.place]),
    storeName: review?.storeName ?? '',
    category: review?.category ?? '',
    location: review?.location ?? '',
    menus: menusFromReview(review?.menus),
    points: pointsFromReview(review?.points),
    conceptId: review?.conceptId ?? '',
    ...sponsorFormFromReview(review),
    extraRequest: review?.extraRequest ?? '',
  };
}

/* 맛집 리뷰의 장소 칸에서 저장에 쓸 값 */
const headToSave = (form) => {
  const head = headSlot(form);
  return placeToSave({ ...head, storeName: form.storeName }, head.mode);
};
const headUsesText = (form) => usesManualText(headSlot(form), headSlot(form).mode);

/*
 * 서버 값으로 새로 채운 폼(next)에, 보내지 않아 서버에는 없는 것을 지금 폼(cur)에서 옮긴다:
 * 저장에 쓰지 않은 직접 넣기 글과 고르지 않은 글 종류의 칸. 맛집 리뷰는 서버가 한 곳만 두므로 두 번째 곳부터는 버린다
 * (저장된 뒤와 처음 읽을 때만 부른다. 저장할 것이 없으면 formWhenSame이 남긴다)
 */
export function keepUnsent(next, cur) {
  if (!isVlog(next)) {
    const [head] = cur.places;
    return head ? { ...next, places: [{ ...head, place: next.places[0]?.place ?? null }] } : next;
  }
  const places = next.places.map((slot, i) => (cur.places[i] && samePlace(cur.places[i].place, slot.place) ? cur.places[i] : slot));
  return { ...next, places, category: cur.category || next.category };
}

/* 저장 뒤의 폼: 서버 값으로 맞추되, 보내지 않은 것은 남긴다 */
export function formAfterSave(review, current) {
  const next = formFromReview(review);
  if (isVlog(next)) return keepUnsent(next, { ...clearUndo(current), places: slotsAfterSave(current.places) });
  const cleared = clearUndo(current);
  if (!cleared.places.length) return keepUnsent(next, cleared);
  const [head] = cleared.places;
  const manualPlace = headUsesText(current) ? emptyManualPlace() : head.manualPlace;
  return keepUnsent(next, { ...cleared, places: [{ ...head, manualPlace }] });
}

/*
 * 저장할 것이 없을 때의 폼. 되돌리기는 사라지고, 칸의 글 대신 저장된 장소가 남은 때는 카드를 그 장소로 되돌린다.
 * vlog는 빈 장소 칸과, 저장된 것과 같은 직접 넣기 칸도 접는다. 맛집 리뷰는 저장한 것이 없으므로 두 번째 곳부터를 버리지 않는다
 */
export function formWhenSame(review, form) {
  if (isVlog(form)) return { ...clearUndo(form), places: slotsAfterSave(form.places) };
  const cleared = clearUndo(form);
  if (!keptPlaceText(review, form)) return cleared;
  const settled = formAfterSave(review, form);
  return { ...settled, places: [...settled.places.slice(0, 1), ...cleared.places.slice(1)] };
}

/*
 * 맛집 리뷰의 장소 칸 아래 한 줄. 저장된 vlog의 장소가 둘 이상이면 서버가 종류 바꾸기를 거절하므로(409 REVIEW047) 사라진다고 하지 않고
 * 할 일을 알린다. 그 밖에는 저장하면 버려지는 곳이 있을 때 그 수를 알린다. review는 저장된 값(새 글은 null)
 */
export function placesNote(review, form) {
  if (isVlog(form)) return '';
  if (isTurnRefused(review, form)) return errorText({ code: 'REVIEW047' });
  const count = otherPlaceCount(form.places);
  return count ? droppedPlacesText(count) : '';
}

/* 저장된 장소가 둘 이상인 vlog를 맛집 리뷰로 바꾸려는 중이라 서버가 거절할 저장인가 */
export const isTurnRefused = (review, form) => !isVlog(form) && isVlog(review) && (review.places?.length ?? 0) > 1;

/*
 * 다른 탭에서 바뀐 장소 수를 알려고 다시 읽은 리뷰(fresh)에서 글 종류·장소·초안 상태만 옮긴다. 나머지 칸까지 옮기면
 * 다른 탭에서 고친 글이 이 화면의 옛 글과 달라 보여, 다음 저장이 고치지 않은 칸까지 보내 되돌린다
 */
export function withSavedPlaces(review, fresh) {
  const { status, draftingYn, draftError, latestDraftVersion } = fresh;
  return { ...review, postType: fresh.postType ?? POST_REVIEW, places: fresh.places ?? null, place: fresh.place ?? null, status, draftingYn, draftError, latestDraftVersion };
}

/* 저장된 장소를 간 순서대로. 맛집 리뷰는 한 곳이거나 없다 */
const savedPlaces = (review) => (isVlog(review) ? review.places ?? [] : [review?.place]).map(cleanPlace).filter(Boolean);
/* 화면의 장소. 적다 만 칸은 null이라 저장된 어느 장소와도 같지 않다(카드 위에 적다 만 글도 고친 것이다) */
const shownPlaces = (form) => form.places.filter((slot) => !isEmptySlot(slot)).map((slot) => {
  const storeName = isVlog(form) || slot !== form.places[0] ? '' : form.storeName;
  const unfinished = usesManualText(slot, slot.mode) && Object.keys(manualPlaceErrors(slot.manualPlace, storeName)).length > 0;
  return unfinished ? null : cleanPlace(placeToSave({ ...slot, storeName }, slot.mode));
});

export const PLACES_LOADED = 'loaded';
export const PLACES_CLASH = 'clash';
export const PLACES_NEWS_TEXT = {
  [PLACES_LOADED]: '다른 곳에서 바뀐 장소를 불러왔어요.',
  [PLACES_CLASH]: '다른 곳에서도 장소가 바뀌었어요. 저장하면 이 화면의 장소로 바뀌어요.',
};

/* 화면의 장소를 저장된 것으로 바꾼 폼. 글 종류와 다른 칸은 그대로다. 같은 장소의 칸은 다시 그리지 않고, 아직 비어 있는 칸은 뒤에 남긴다 */
export function loadSavedPlaces(review, form) {
  const left = [...form.places];
  const places = savedPlaces(review).map((place) => {
    const at = left.findIndex((slot) => !usesManualText(slot, slot.mode) && samePlace(slot.place, place));
    return at < 0 ? newSlot({ place }) : left.splice(at, 1)[0];
  });
  return { ...form, places: [...places, ...left.filter(isEmptySlot)].slice(0, Math.max(PLACES_MAX, places.length)) };
}

/*
 * 리뷰를 다시 읽어 저장된 장소가 달라졌을 때(before → now) 화면의 장소를 어떻게 할지. { load, news }를 돌려준다.
 * 화면에서 고쳤는지는 before의 장소와 견준다. 글 종류만 바꾼 것은 목록이 그대로라 고친 것이 아니다.
 *   고치지 않았으면 load가 true이고 PLACES_LOADED를 알린다
 *   고쳤으면 화면의 장소를 두고 PLACES_CLASH를 알린다. 저장하면 다른 곳에서 바꾼 장소가 사라지기 때문이다
 *   저장된 장소가 그대로면 news는 undefined(보이던 안내를 둔다), 화면과 같은 장소로 바뀌었으면 null(알릴 것이 없다)
 */
export function settlePlaces(before, now, form) {
  const [was, saved, shown] = [savedPlaces(before), savedPlaces(now), shownPlaces(form)];
  if (samePlaces(was, saved)) return { load: false, news: undefined };
  if (samePlaces(shown, saved)) return { load: false, news: null };
  return samePlaces(shown, was) ? { load: true, news: PLACES_LOADED } : { load: false, news: PLACES_CLASH };
}

/* 다시 읽어 보니 다른 곳에서 초안이 생겨, 화면에서 고른 글 종류로는 바꿀 수 없게 됐는가(REVIEW046) */
export const isTypeTaken = (review, form) => isVlog(review) !== isVlog(form) && (review.draftingYn === 'Y' || Boolean(review.latestDraftVersion));

/*
 * 저장을 보내도 되는가. 거절될 저장이면 보내기 전에 다른 탭에서 장소를 줄였는지 다시 읽는다(reread는 새 리뷰를 돌려준다. 실패는 그대로 던진다).
 *   'send'    보낸다
 *   'fixed'   그사이 초안이 생겨 글 종류가 굳었다. 화면도 저장된 종류로 돌아가므로 보내지 않는다
 *   'refused' 다시 읽어도 두 곳 이상이라 보내지 않는다
 *   'changed' 한 곳 이하로 줄었다. 사라질 곳을 먼저 알려야 하므로 이번에는 보내지 않는다. 다음에 누르면 'send'다
 */
export async function checkTurn(review, form, reread) {
  if (!isTurnRefused(review, form)) return 'send';
  const now = await reread();
  if (isTypeTaken(now, form)) return 'fixed';
  return isTurnRefused(now, form) ? 'refused' : 'changed';
}

/* 새 리뷰를 만들면 화면이 새로 열린다. 만든 뒤의 폼(보내지 않은 것까지)과 검색어만 적은 칸이 빠졌는지를 { form, lostQuery }로 그 화면에 넘긴다 */
export const parkedForms = new Map();

/* 새 글에 적거나 고른 것이 있는가. 글 종류만 바꾼 것과 빈 장소 칸은 치지 않는다 */
export function isTouched(form) {
  const bare = (f) => JSON.stringify({ ...f, postType: null, places: f.places.filter((slot) => !isEmptySlot(slot)) });
  return bare(form) !== bare(formFromReview(null));
}

const mapManual = (form, change) => ({
  ...form,
  places: form.places.map((slot, i) => {
    const manualPlace = change(slot.manualPlace, slot, i);
    return manualPlace === slot.manualPlace ? slot : { ...slot, manualPlace };
  }),
});
export const clearUndo = (form) => mapManual(form, withoutUndo);

/*
 * 사람이 폼을 고친 뒤(prev → next) 장소의 "되돌리기"를 맞춘다. 다른 칸을 고치면 사라진다. 빈 장소 칸을 더하는 것은 고친 것이 아니다.
 * 맛집 리뷰에서 가게 이름을 따라가던 장소 이름은 가게 이름과 함께 바뀌므로, 그때 빠진 지도 링크의 되돌리기를 둔다
 */
export function settleUndo(prev, next) {
  const changed = Object.keys(next).filter((k) => next[k] !== prev[k]);
  const before = new Map(prev.places.map((slot) => [slot.key, slot]));
  const changedSlots = next.places.filter((slot) => before.has(slot.key) && before.get(slot.key) !== slot);
  return mapManual(next, (manual, slot, i) => {
    if (i === 0 && !isVlog(next) && changed.length === 1 && changed[0] === 'storeName' && manual.name === null) return followStoreName(manual, prev.storeName, next.storeName);
    const elsewhere = changed.some((k) => k !== 'places') || changedSlots.some((other) => other.key !== slot.key);
    return elsewhere ? withoutUndo(manual) : manual;
  });
}

/*
 * 칸의 글이 이미 저장된 장소와 같아 보낼 장소가 없는데, 위에는 다른 카드가 있던 때의 안내. 그런 장소가 없으면 빈 글자.
 * 저장 뒤 카드는 저장된 장소로 돌아온다(formAfterSave)
 */
export function keptPlaceText(review, form) {
  const saved = isVlog(review) ? review.places ?? [] : [review?.place];
  const rows = isVlog(form) ? form.places.map((slot) => ({ ...slot, sent: slotToSave(slot) })) : [{ ...headSlot(form), sent: headToSave(form) }];
  const kept = rows.filter((row) => row.sent && usesManualText(row, row.mode) && !samePlace(row.place, row.sent) && saved.some((place) => samePlace(place, row.sent)));
  if (kept.length === 0) return '';
  return `장소는 저장된 그대로예요: ${kept.map(({ sent }) => `${sent.name}, ${placeView(sent).address}`).join(' / ')}`;
}

/* 장소 칸의 오류를 저장에 쓰는지와 상관없이 본다(이미 보인 오류가 아직 맞는지 볼 때) */
function manualErrors(form) {
  if (!isVlog(form)) return manualPlaceErrors(headSlot(form).manualPlace, form.storeName);
  const errors = {};
  for (const slot of form.places) {
    for (const [name, text] of Object.entries(manualPlaceErrors(slot.manualPlace, '', PLACE_WHAT))) errors[slotField(slot, name)] = text;
  }
  return errors;
}

/*
 * 폼을 고친 뒤 보이던 오류 가운데 바르게 채운 칸의 것만 지운다. 새 오류는 더하지 않는다.
 * 화면 검사에 없는 오류(서버가 준 것)는 그 칸의 값이 바뀌면 지운다. 지울 것이 없으면 받은 객체 그대로
 */
export function settleErrors(errors, prev, next, options) {
  const before = { ...manualErrors(prev), ...validateForm(prev, options) };
  const now = { ...manualErrors(next), ...validateForm(next, options) };
  let changed = false;
  const left = {};
  for (const [key, text] of Object.entries(errors)) {
    if (key in now) {
      left[key] = key in before ? now[key] : text;
    } else if (!(key in before) && prev[key] === next[key]) {
      left[key] = text;
    }
    if (left[key] !== text) changed = true;
  }
  return changed ? left : errors;
}

/* POST 본문: 폼 전체. memo·location은 보내지 않는다. 고른 컨셉·장소가 없으면 그 칸을 빼고 보낸다 */
export function createBody(form) {
  const vlog = isVlog(form);
  const body = {
    ...(vlog ? { postType: form.postType } : {}),
    storeName: form.storeName.trim(),
    ...(vlog ? {} : { category: form.category.trim() }),
    menus: cleanMenus(form.menus),
    points: cleanPoints(form.points),
  };
  if (form.conceptId) body.conceptId = form.conceptId;
  Object.assign(body, sponsorCreateFields(form));
  const extra = cleanExtraRequest(form.extraRequest);
  if (extra) body.extraRequest = extra;
  if (vlog) {
    const places = placesToSave(form.places);
    if (places.length) body.places = places;
    return body;
  }
  const place = cleanPlace(headToSave(form));
  if (place) body.place = place;
  return body;
}

/*
 * PATCH 본문: 바뀐 칸만. 메뉴·포인트는 정리한 값이 바뀌면 통째로, 장소를 지우면 null을 보낸다. 바뀐 것이 없으면 null.
 * 글 종류를 바꾸면 그 종류의 장소 칸도 늘 함께 보낸다(서버가 옮긴 장소 대신 화면에 보이는 것이 남게).
 * 위치는 예전 값을 지웠을 때만 빈 글자로 보낸다(서버는 빈 위치를 지우기로 받는다). 새로 적을 수는 없다
 */
export function patchBody(original, form) {
  const before = formFromReview(original);
  const body = {};
  if (form.storeName.trim() !== before.storeName) body.storeName = form.storeName.trim();
  const turned = form.postType !== before.postType;
  if (turned) body.postType = form.postType;
  if (isVlog(form)) {
    const places = placesToSave(form.places);
    if (turned || !samePlaces(places, placesToSave(before.places))) body.places = places;
  } else {
    if (form.category.trim() !== before.category) body.category = form.category.trim();
    if (before.location && !form.location.trim()) body.location = '';
    const place = headToSave(form);
    if (turned || !samePlace(place, original?.place)) body.place = cleanPlace(place);
  }
  if (!sameMenus(form.menus, before.menus)) body.menus = cleanMenus(form.menus);
  if (!samePoints(form.points, before.points)) body.points = cleanPoints(form.points);
  if (form.conceptId && form.conceptId !== before.conceptId) body.conceptId = form.conceptId;
  /* 협찬: 방식·값이 바뀌었을 때만 그 방식의 칸을(없음이면 sponsorCode: null). 추가 요청: 바뀌었으면 앞뒤 공백을 떼고 보내고, 비우면 null로 지운다 */
  Object.assign(body, sponsorPatchFields(before, form));
  const extra = cleanExtraRequest(form.extraRequest);
  if (extra !== cleanExtraRequest(before.extraRequest)) body.extraRequest = extra || null;
  return Object.keys(body).length ? body : null;
}

/*
 * 입력 검사. 서버도 같은 한도로 다시 본다. 문제가 없으면 빈 객체.
 * concepts(고를 수 있는 ACTIVE 목록)가 하나 이상이면 그중 하나를 골라야 한다. 예전 리뷰의 컨셉이 보관됐으면 다시 고른다.
 */
export function validateForm(form, { concepts = [] } = {}) {
  const errors = {};
  const vlog = isVlog(form);
  if (!form.storeName.trim()) errors.storeName = vlog ? '주제를 적어 주세요.' : '가게 이름을 적어 주세요.';
  else if (form.storeName.trim().length > LIMITS.storeName) errors.storeName = `${vlog ? '주제는' : '가게 이름은'} ${LIMITS.storeName}자까지예요.`;
  if (vlog) Object.assign(errors, placesErrors(form.places));
  else {
    if (headUsesText(form)) Object.assign(errors, manualPlaceErrors(headSlot(form).manualPlace, form.storeName));
    if (form.category.trim().length > LIMITS.category) errors.category = `카테고리는 ${LIMITS.category}자까지예요.`;
  }
  if (!vlog || cleanMenus(form.menus).length > 0) Object.assign(errors, menuErrors(form.menus));
  Object.assign(errors, pointErrors(form.points, vlog ? { object: `${DAY_WHAT}을`, topic: `${DAY_WHAT}은` } : undefined));
  if (concepts.length > 0 && !concepts.some((c) => c.id === form.conceptId)) errors.conceptId = '포스팅 컨셉을 하나 골라 주세요.';
  Object.assign(errors, sponsorErrors(form));
  if (extraRequestLength(form.extraRequest) > LIMITS.extraRequest) errors.extraRequest = `작가에게 추가 요청은 ${LIMITS.extraRequest}자까지예요.`;
  return errors;
}

/*
 * 폼 오류 중 화면에서 가장 위에 있는 칸(포커스를 옮길 곳). 폰 화면 순서: 가게 → 장소 직접 넣기(이름 → 주소) → 카테고리 → 협찬(고르기 → 코드 값 → 붙여 넣기) → 메뉴 → 포인트 → 컨셉 → 추가 요청.
 * vlog는 주제 → 간 곳(칸마다 이름 → 주소) → 포인트 → 컨셉 → 메뉴 → 추가 요청 → 협찬.
 * 메뉴는 줄마다 이름(menus.N)과 가격(menuPrice.N)이 있어 줄 번호가 앞선 칸이 먼저다.
 */
const FIELD_ORDER = ['storeName', 'placeName', 'placeAddress', 'category', 'sponsorTemplateId', 'sponsorCodeValue', 'sponsorCode', 'menus', 'points', 'conceptId', 'extraRequest'];
const VLOG_FIELD_ORDER = ['storeName', 'places', 'points', 'conceptId', 'menus', 'extraRequest', 'sponsorTemplateId', 'sponsorCodeValue', 'sponsorCode'];
const lineOf = (keys, name) => keys.filter((k) => k.startsWith(`${name}.`)).map((k) => Number(k.slice(name.length + 1))).sort((a, b) => a - b)[0];
export function firstErrorField(errors, postType = POST_REVIEW) {
  const keys = Object.keys(errors ?? {});
  for (const name of isVlog({ postType }) ? VLOG_FIELD_ORDER : FIELD_ORDER) {
    const inSlot = name === 'places' && keys.find((k) => k.startsWith('places-'));
    if (inSlot) return inSlot;
    if (name === 'menus' && !(name in errors)) {
      const nameLine = lineOf(keys, 'menus');
      const priceLine = lineOf(keys, 'menuPrice');
      if (nameLine !== undefined && (priceLine === undefined || nameLine <= priceLine)) return `menus-${nameLine}`;
      if (priceLine !== undefined) return `menuPrice-${priceLine}`;
    }
    const line = lineOf(keys, name);
    if (line !== undefined && !(name in errors)) return `${name}-${line}`;
    if (name in errors) return name;
  }
  return keys[0] ?? null;
}

/* 사진 목록에서 from 자리 사진을 to 자리로 옮긴 새 id 순서(끌어 놓기). 같은 자리거나 범위 밖이면 null */
export function movePhotoTo(photos, from, to) {
  if (from === to || from < 0 || from >= photos.length || to < 0 || to >= photos.length) return null;
  const ids = photos.map((p) => p.photoId);
  const [id] = ids.splice(from, 1);
  ids.splice(to, 0, id);
  return ids;
}

/* 사진 목록에서 index를 delta만큼 옮긴 새 id 순서(앞으로·뒤로 버튼). 못 옮기면 null */
export const movedPhotoIds = (photos, index, delta) => movePhotoTo(photos, index, index + delta);

/*
 * 리뷰가 든 컨셉 버전이 고를 수 있는 목록(ACTIVE)에 없을 때(관리자가 고쳐 새 버전이 됐거나 보관함) 같은 이름의 지금 컨셉을 고른다.
 * 목록에 있으면 그대로, 이름도 없으면 빈 값(다시 고르기 안내).
 */
export function resolveConceptId(conceptId, conceptName, concepts) {
  const list = concepts ?? [];
  if (!conceptId || list.some((c) => c.id === conceptId)) return conceptId ?? '';
  return list.find((c) => conceptName && c.name === conceptName)?.id ?? '';
}

/* 순서를 바꾼 뒤 스크린 리더에 읽힐 알림(aria-live). 파일 이름이 있으면 어느 사진인지 함께 */
export function photoMovedText(from, to, fileName) {
  const which = fileName ? `${from + 1}번째 사진(${fileName})` : `${from + 1}번째 사진`;
  return `${which}을 ${to + 1}번째로 옮겼어요.`;
}

/* 사진을 옮긴 뒤 포커스를 둘 버튼 방향. 끝에 닿아 같은 방향 버튼이 막히면 반대 방향 */
export function focusDirAfterMove(length, index, delta) {
  const to = index + delta;
  return to + delta < 0 || to + delta >= length ? -delta : delta;
}

/* 폰 갤러리에서 고르기: image/* 전부 + 형식이 비어 오는 HEIC. capture는 두지 않는다(카메라가 아니라 사진첩을 연다) */
export const PHOTO_ACCEPT = 'image/*,.heic,.heif,image/heic,image/heif';
export const PHOTO_MAX_BYTES = 20 * 1024 * 1024;
export const PHOTO_MAX_COUNT = 200;
const KNOWN_TYPES = ['image/jpeg', 'image/png', 'image/webp', 'image/heic', 'image/heif'];

/*
 * 보내기 전에 걸러낼 것. 통과하면 null, 아니면 서버 오류 코드(REVIEW013·014).
 * 휴대폰은 HEIC의 type을 비워 주기도 하므로 type이 비었으면 막지 않고 서버 판별(파일 앞 바이트)에 맡긴다.
 */
export function precheckPhoto(file) {
  if (file.size > PHOTO_MAX_BYTES) return 'REVIEW014';
  if (file.type && !KNOWN_TYPES.includes(file.type.toLowerCase())) return 'REVIEW013';
  return null;
}

export const POLL_INTERVAL_MS = 3000;
export const POLL_SLOW_AFTER_MS = 5 * 60 * 1000;
export const SLOW_DRAFT_TEXT = '아직 만드는 중이에요. 끝나면 여기에 바로 보여 드려요. 다른 화면에 다녀와도 괜찮아요.';

/* 기다린 시간에 맞는 다음 읽기까지의 간격. 처음 5분은 3초, 그 뒤로는 목록과 같은 20초 */
export const pollDelay = (waited) => (waited < POLL_SLOW_AFTER_MS ? POLL_INTERVAL_MS : LIST_POLL_MS);

/*
 * 초안 생성 기다리기의 다음 단계. 시간으로는 멈추지 않는다.
 *   'wait'    아직 만드는 중, 다시 읽는다
 *   'failed'  끝났는데 draftError가 있다
 *   'done'    끝났고 새 초안이 생겼다(latestDraftVersion이 시작 때보다 크다)
 *   'idle'    끝났지만 새 초안이 없다
 */
export function pollStep({ review, startVersion }) {
  if (review?.draftingYn === 'Y') return 'wait';
  if (review?.draftError) return 'failed';
  if ((review?.latestDraftVersion ?? 0) > (startVersion ?? 0)) return 'done';
  return 'idle';
}

/* 관리자 화면 주소. 정회원 확인과 상관없이 열린다 */
const ADMIN_ROUTES = { access: 'adminAccess', concepts: 'adminConcepts', 'style-guide': 'adminStyleGuide', 'sponsor-templates': 'adminSponsorTemplates' };
export const isAdminRoute = (name) => Object.values(ADMIN_ROUTES).includes(name);

/* 주소를 화면으로. 모르는 주소는 목록. /admin/access·/admin/concepts·/admin/style-guide·/admin/sponsor-templates는 관리자 화면, /autopost는 오토 포스팅 내려받기 */
export function parseRoute(path) {
  let parts;
  try {
    parts = String(path ?? '/').split('/').filter(Boolean).map((p) => decodeURIComponent(p));
  } catch {
    return { name: 'list' };
  }
  if (parts.length === 2 && parts[0] === 'admin' && ADMIN_ROUTES[parts[1]]) return { name: ADMIN_ROUTES[parts[1]] };
  if (parts.length === 1 && parts[0] === 'autopost') return { name: 'autopost' };
  if (parts[0] !== 'reviews') return { name: 'list' };
  if (parts.length === 2 && parts[1] === 'new') return { name: 'new' };
  if (parts.length === 2) return { name: 'review', id: parts[1] };
  if (parts.length === 4 && parts[2] === 'drafts' && /^\d+$/.test(parts[3])) {
    return { name: 'draft', id: parts[1], version: Number(parts[3]) };
  }
  return { name: 'list' };
}

export const ADMIN_ACCESS_PATH = '/admin/access';
export const ADMIN_CONCEPTS_PATH = '/admin/concepts';
export const ADMIN_STYLE_GUIDE_PATH = '/admin/style-guide';
export const ADMIN_SPONSOR_TEMPLATES_PATH = '/admin/sponsor-templates';
export const reviewPath = (id) => `/reviews/${encodeURIComponent(id)}`;
export const draftPath = (id, version) => `${reviewPath(id)}/drafts/${version}`;

/*
 * 리뷰 화면의 두 가지 다시 읽기.
 *   load          처음 열 때·다시 시도: 리뷰·초안 목록을 받고 폼도 서버 값으로 채운다
 *   reloadReview  사진을 올리거나 지운 뒤: 리뷰(사진 목록)만 다시 받는다. 저장하지 않은 폼은 건드리지 않는다
 */
export function createReviewLoader({ reviews, reviewId, setReview, takeReview = setReview, setForm, setDrafts }) {
  return {
    async load() {
      const [r, d] = await Promise.all([reviews.get(reviewId), reviews.drafts(reviewId)]);
      setReview(r);
      setForm(formFromReview(r));
      setDrafts(d ?? []);
    },
    async reloadReview() {
      takeReview(await reviews.get(reviewId));
    },
  };
}

/*
 * 사진 주소에 서버가 줄인 JPEG 크기를 붙인다. 화면은 원본을 쓰지 않는다(원본은 데스크톱 앱 내보내기용).
 *   'thumb'   긴 변 640px. 사진 관리 목록의 작은 칸
 *   'preview' 긴 변 1280px. 초안 미리보기(640px는 레티나에서 흐리다)
 * 이미 쿼리가 있으면 &로 붙이고, 이미 size가 있으면 그대로 둔다. #조각이 있으면 그 앞에 붙인다.
 */
export const PHOTO_SIZES = ['thumb', 'preview'];

export function photoUrl(url, size) {
  if (!PHOTO_SIZES.includes(size)) throw new Error(`알 수 없는 사진 크기: ${size}`);
  if (!url) return url;
  const s = String(url);
  const hashAt = s.indexOf('#');
  const base = hashAt < 0 ? s : s.slice(0, hashAt);
  const hash = hashAt < 0 ? '' : s.slice(hashAt);
  const queryAt = base.indexOf('?');
  if (queryAt >= 0 && /(^|&)size=/.test(base.slice(queryAt + 1))) return s;
  const sep = queryAt < 0 ? '?' : (base.endsWith('?') || base.endsWith('&') ? '' : '&');
  return `${base}${sep}size=${size}${hash}`;
}
