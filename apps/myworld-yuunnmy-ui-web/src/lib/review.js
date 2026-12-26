/**
 * @파일명 : review
 * @설명 : 리뷰 화면 규칙(순수 함수). 입력 폼(가게·카테고리·지도 장소·시킨 메뉴·포인트·컨셉·협찬 코드·작가에게 추가 요청)과 서버 값 오가기, 보낸 칸만 담는 PATCH 본문,
 *        직접 적는 위치 칸은 없다(T-40an, 지도 장소로 고른다). 예전 리뷰의 위치는 읽기 글로만 두고 지우기만 할 수 있다(PATCH location: "").
 *        협찬은 협찬 코드 하나다(T-40bo). 코드가 있으면 협찬 리뷰이고, 서버가 거른 값을 돌려준다(비우면 지운다).
 *        코드는 사이트 템플릿 + 코드 값, 또는 통째로 붙여 넣기 가운데 하나로 넣는다(T-40de, lib/sponsors.js sponsorState).
 *        협찬처(sponsorId)·협찬 문구(sponsorText)·sponsoredYn은 보내지 않는다(서버가 코드 유무로 정한다, T-40bg).
 *        작가에게 추가 요청(extraRequest, T-40bi)은 선택 여러 줄 글이고 비우면 지운다.
 *        입력 검사, 사진 순서 바꾸기, 사진 크기별 주소, 올리기 전 검사, 초안 생성 기다리기 판단, 주소 읽기.
 */
import { cleanMenus, menuErrors, menusFromReview, sameMenus } from './menus.js';
import { cleanPlace, emptyManualPlace, manualPlaceErrors, manualPlaceValue, samePlace, usesManualText } from './place.js';
import { cleanPoints, pointErrors, pointsFromReview, samePoints } from './points.js';
import { sponsorCreateFields, sponsorErrors, sponsorFormFromReview, sponsorPatchFields } from './sponsors.js';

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
export function lockedNotice(status) {
  if (status === 'SAVED' || status === 'PUBLISHED') return '이미 블로그에 넣은 리뷰예요. 고칠 수 없어요.';
  if (status === 'CONFIRMED') return '확정한 리뷰예요. 메뉴·포인트·사진·초안을 더 고칠 수 없어요.';
  return '';
}

/* 서버 리뷰를 폼으로. 메뉴·포인트는 편집 줄(빈 줄 하나 이상), 장소는 고른 가게 또는 null, 컨셉은 리뷰가 든 버전 id */
export function formFromReview(review) {
  return {
    storeName: review?.storeName ?? '',
    category: review?.category ?? '',
    location: review?.location ?? '',
    place: cleanPlace(review?.place),
    manualPlace: emptyManualPlace(),
    menus: menusFromReview(review?.menus),
    points: pointsFromReview(review?.points),
    conceptId: review?.conceptId ?? '',
    ...sponsorFormFromReview(review),
    extraRequest: review?.extraRequest ?? '',
  };
}

/* 보낼 장소: 화면에 보이는 것(place.js usesManualText). 직접 넣기 글을 쓸 때인데 틀리면 고른 장소를 둔다(validateForm이 먼저 막는다) */
export function placeToSave(form, mode = 'search') {
  if (!usesManualText(form, mode) || Object.keys(manualPlaceErrors(form.manualPlace, form.storeName)).length) return form.place;
  return manualPlaceValue(form.manualPlace, form.storeName);
}

/* 저장 뒤의 폼: 서버 값으로 맞추되, 저장에 쓰지 않은 직접 넣기 글은 남긴다 */
export function formAfterSave(review, current, mode) {
  const next = formFromReview(review);
  return usesManualText(current, mode) ? next : { ...next, manualPlace: current.manualPlace };
}

/* 새 리뷰를 만들면 화면이 새로 열린다. 저장에 쓰지 않은 직접 넣기 글을 그 리뷰 화면으로 넘긴다 */
export const parkedManualPlaces = new Map();

/* POST 본문: 폼 전체. memo·location은 보내지 않는다. 고른 컨셉·장소가 없으면 그 칸을 빼고 보낸다 */
export function createBody(form, placeMode) {
  const body = {
    storeName: form.storeName.trim(),
    category: form.category.trim(),
    menus: cleanMenus(form.menus),
    points: cleanPoints(form.points),
  };
  if (form.conceptId) body.conceptId = form.conceptId;
  Object.assign(body, sponsorCreateFields(form));
  const extra = cleanExtraRequest(form.extraRequest);
  if (extra) body.extraRequest = extra;
  const place = cleanPlace(placeToSave(form, placeMode));
  if (place) body.place = place;
  return body;
}

/*
 * PATCH 본문: 바뀐 칸만. 메뉴·포인트는 정리한 값이 바뀌면 통째로, 장소를 지우면 null을 보낸다. 바뀐 것이 없으면 null.
 * 위치는 예전 값을 지웠을 때만 빈 글자로 보낸다(서버는 빈 위치를 지우기로 받는다). 새로 적을 수는 없다
 */
export function patchBody(original, form, placeMode) {
  const before = formFromReview(original);
  const body = {};
  if (form.storeName.trim() !== before.storeName) body.storeName = form.storeName.trim();
  if (form.category.trim() !== before.category) body.category = form.category.trim();
  if (before.location && !form.location.trim()) body.location = '';
  const place = placeToSave(form, placeMode);
  if (!samePlace(place, before.place)) body.place = cleanPlace(place);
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
export function validateForm(form, { concepts = [], placeMode = 'search' } = {}) {
  const errors = {};
  if (!form.storeName.trim()) errors.storeName = '가게 이름을 적어 주세요.';
  else if (form.storeName.trim().length > LIMITS.storeName) errors.storeName = `가게 이름은 ${LIMITS.storeName}자까지예요.`;
  if (usesManualText(form, placeMode)) Object.assign(errors, manualPlaceErrors(form.manualPlace, form.storeName));
  if (form.category.trim().length > LIMITS.category) errors.category = `카테고리는 ${LIMITS.category}자까지예요.`;
  Object.assign(errors, menuErrors(form.menus));
  Object.assign(errors, pointErrors(form.points));
  if (concepts.length > 0 && !concepts.some((c) => c.id === form.conceptId)) errors.conceptId = '포스팅 컨셉을 하나 골라 주세요.';
  Object.assign(errors, sponsorErrors(form));
  if (extraRequestLength(form.extraRequest) > LIMITS.extraRequest) errors.extraRequest = `작가에게 추가 요청은 ${LIMITS.extraRequest}자까지예요.`;
  return errors;
}

/*
 * 폼 오류 중 화면에서 가장 위에 있는 칸(포커스를 옮길 곳). 폰 화면 순서: 가게 → 장소 직접 넣기(이름 → 주소) → 카테고리 → 협찬(고르기 → 코드 값 → 붙여 넣기) → 메뉴 → 포인트 → 컨셉 → 추가 요청.
 * 메뉴는 줄마다 이름(menus.N)과 가격(menuPrice.N)이 있어 줄 번호가 앞선 칸이 먼저다.
 */
const FIELD_ORDER = ['storeName', 'placeName', 'placeAddress', 'category', 'sponsorTemplateId', 'sponsorCodeValue', 'sponsorCode', 'menus', 'points', 'conceptId', 'extraRequest'];
const lineOf = (keys, name) => keys.filter((k) => k.startsWith(`${name}.`)).map((k) => Number(k.slice(name.length + 1))).sort((a, b) => a - b)[0];
export function firstErrorField(errors) {
  const keys = Object.keys(errors ?? {});
  for (const name of FIELD_ORDER) {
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
export const POLL_MAX_MS = 5 * 60 * 1000;

/*
 * 초안 생성 기다리기의 다음 단계.
 *   'wait'    아직 만드는 중, 다시 읽는다
 *   'timeout' 최대 대기를 넘겼다. 멈추고 "나중에 다시 보기" 안내
 *   'failed'  끝났는데 draftError가 있다
 *   'done'    끝났고 새 초안이 생겼다(latestDraftVersion이 시작 때보다 크다)
 *   'idle'    끝났지만 새 초안이 없다
 */
export function pollStep({ review, startedAt, now, startVersion, maxMs = POLL_MAX_MS }) {
  if (review?.draftingYn === 'Y') return now - startedAt >= maxMs ? 'timeout' : 'wait';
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
export function createReviewLoader({ reviews, reviewId, setReview, setForm, setDrafts }) {
  return {
    async load() {
      const [r, d] = await Promise.all([reviews.get(reviewId), reviews.drafts(reviewId)]);
      setReview(r);
      setForm(formFromReview(r));
      setDrafts(d ?? []);
    },
    async reloadReview() {
      setReview(await reviews.get(reviewId));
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
