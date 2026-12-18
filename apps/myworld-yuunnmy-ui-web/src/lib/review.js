/**
 * @파일명 : review
 * @설명 : 리뷰 화면 규칙(순수 함수). 입력 폼과 서버 값 오가기, 보낸 칸만 담는 PATCH 본문, 입력 길이 검사,
 *        사진 순서 바꾸기, 사진 크기별 주소, 올리기 전 검사, 초안 생성 기다리기 판단, 주소 읽기.
 */

export const MEMO_FIELDS = [
  { key: 'menu', label: '메뉴' },
  { key: 'price', label: '가격' },
  { key: 'taste', label: '맛' },
  { key: 'good', label: '좋았던 점' },
  { key: 'bad', label: '아쉬운 점' },
  { key: 'waiting', label: '웨이팅' },
  { key: 'etc', label: '기타' },
];

export const LIMITS = { storeName: 100, category: 50, memo: 2000, sponsorText: 300, caption: 500 };

export function formFromReview(review) {
  const memo = {};
  for (const { key } of MEMO_FIELDS) memo[key] = review?.memo?.[key] ?? '';
  return {
    storeName: review?.storeName ?? '',
    category: review?.category ?? '',
    memo,
    sponsoredYn: review?.sponsoredYn === 'Y' ? 'Y' : 'N',
    sponsorText: review?.sponsorText ?? '',
  };
}

/* POST 본문: 폼 전체 */
export function createBody(form) {
  return {
    storeName: form.storeName.trim(),
    memo: { ...form.memo },
    sponsoredYn: form.sponsoredYn,
    sponsorText: form.sponsorText,
    category: form.category,
  };
}

/* PATCH 본문: 바뀐 칸만. 메모는 한 칸이라도 바뀌면 메모 전체를 보낸다. 바뀐 것이 없으면 null */
export function patchBody(original, form) {
  const before = formFromReview(original);
  const body = {};
  if (form.storeName.trim() !== before.storeName) body.storeName = form.storeName.trim();
  if (form.category !== before.category) body.category = form.category;
  if (form.sponsoredYn !== before.sponsoredYn) body.sponsoredYn = form.sponsoredYn;
  if (form.sponsorText !== before.sponsorText) body.sponsorText = form.sponsorText;
  if (MEMO_FIELDS.some(({ key }) => form.memo[key] !== before.memo[key])) body.memo = { ...form.memo };
  return Object.keys(body).length ? body : null;
}

/* 입력 검사. 서버도 같은 한도로 다시 본다. 문제가 없으면 빈 객체 */
export function validateForm(form) {
  const errors = {};
  if (!form.storeName.trim()) errors.storeName = '가게 이름을 적어 주세요.';
  else if (form.storeName.trim().length > LIMITS.storeName) errors.storeName = `가게 이름은 ${LIMITS.storeName}자까지예요.`;
  if (form.category.length > LIMITS.category) errors.category = `카테고리는 ${LIMITS.category}자까지예요.`;
  if (form.sponsorText.length > LIMITS.sponsorText) errors.sponsorText = `협찬 문구는 ${LIMITS.sponsorText}자까지예요.`;
  for (const { key, label } of MEMO_FIELDS) {
    if (form.memo[key].length > LIMITS.memo) errors[`memo.${key}`] = `${label}은(는) ${LIMITS.memo}자까지예요.`;
  }
  return errors;
}

/* 사진 목록에서 index를 delta만큼 옮긴 새 id 순서. 못 옮기면 null */
export function movedPhotoIds(photos, index, delta) {
  const to = index + delta;
  if (index < 0 || index >= photos.length || to < 0 || to >= photos.length) return null;
  const ids = photos.map((p) => p.photoId);
  const [id] = ids.splice(index, 1);
  ids.splice(to, 0, id);
  return ids;
}

/* 사진을 옮긴 뒤 포커스를 둘 버튼 방향. 끝에 닿아 같은 방향 버튼이 막히면 반대 방향 */
export function focusDirAfterMove(length, index, delta) {
  const to = index + delta;
  return to + delta < 0 || to + delta >= length ? -delta : delta;
}

export const PHOTO_ACCEPT = 'image/jpeg,image/png,image/webp,image/heic,.heic';
export const PHOTO_MAX_BYTES = 20 * 1024 * 1024;
export const PHOTO_MAX_COUNT = 40;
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

/* 주소를 화면으로. 모르는 주소는 목록. /admin/access는 관리자 사용 신청 관리 */
export function parseRoute(path) {
  const parts = String(path ?? '/').split('/').filter(Boolean).map((p) => decodeURIComponent(p));
  if (parts.length === 2 && parts[0] === 'admin' && parts[1] === 'access') return { name: 'adminAccess' };
  if (parts[0] !== 'reviews') return { name: 'list' };
  if (parts.length === 2 && parts[1] === 'new') return { name: 'new' };
  if (parts.length === 2) return { name: 'review', id: parts[1] };
  if (parts.length === 4 && parts[2] === 'drafts' && /^\d+$/.test(parts[3])) {
    return { name: 'draft', id: parts[1], version: Number(parts[3]) };
  }
  return { name: 'list' };
}

export const ADMIN_ACCESS_PATH = '/admin/access';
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
