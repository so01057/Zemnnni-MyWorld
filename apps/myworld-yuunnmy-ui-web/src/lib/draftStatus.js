/**
 * @파일명 : draftStatus
 * @설명 : 리뷰 목록의 초안 상태 배지(만드는 중 / 초안 완료 · 시각 / 실패)와 "새" 표시(처음 볼 때까지)를 정하는 순수 함수.
 *        초안 만들기를 누른 뒤 기다리지 않게(T-40bh), 목록이 열려 있으면 만드는 중인 리뷰가 있을 때만 LIST_POLL_MS마다 다시 읽는다.
 *        "본 초안"은 브라우저 저장소(localStorage)에 리뷰마다 본 마지막 버전으로 남긴다. 처음 목록을 열 때는 지금 있는 초안을
 *        모두 본 것으로 두어, 이 기능 전에 만든 초안이 한꺼번에 "새"로 뜨지 않게 한다.
 *        저장소를 지운 뒤 처음 열 때도 최근(RECENT_DONE_MS 안)에 끝난 초안은 본 것으로 두지 않아 "새"가 남는다(#254 검증 NOTES).
 *        완료 시각은 리뷰의 modifiedAt이다(생성이 끝날 때 서버가 고친다). 서버에 초안 완료 시각 칸이 없어, 목록이 그 버전을 처음 본
 *        때의 modifiedAt을 저장소(doneAt)에 남겨 두고 그 뒤 리뷰를 고쳐도(PATCH) 남긴 시각을 쓴다. 목록이 보기 전에 고친 리뷰는
 *        고친 시각이 된다(서버 칸이 생기면 그것으로 바꾼다).
 */

export const LIST_POLL_MS = 20_000;
export const SEEN_KEY = 'yuunnmy.seenDrafts';
export const RECENT_DONE_MS = 10 * 60_000;

const pad = (n) => String(n).padStart(2, '0');

/* "12월 21일 14:05"(이 기기 시간대). 읽을 수 없으면 '' */
export function formatDoneAt(value) {
  if (!value) return '';
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return '';
  return `${d.getMonth() + 1}월 ${d.getDate()}일 ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/*
 * 목록 한 줄의 초안 상태. 없으면 null.
 *   drafting  만드는 중
 *   failed    끝났는데 draftError가 있다
 *   done      초안이 있고 리뷰가 아직 초안 단계(DRAFTED)다. 확정 뒤는 리뷰 상태 칩이 말한다
 */
export function draftBadge(review, state) {
  if (!review) return null;
  if (review.draftingYn === 'Y') return { kind: 'drafting', label: '만드는 중' };
  if (review.draftError) return { kind: 'failed', label: '실패' };
  if (review.latestDraftVersion && review.status === 'DRAFTED') {
    const kept = state?.doneAt?.[review.reviewId];
    const at = formatDoneAt(kept && kept.version === Number(review.latestDraftVersion) ? kept.at : review.modifiedAt);
    return { kind: 'done', label: at ? `초안 완료 · ${at}` : '초안 완료' };
  }
  return null;
}

export const anyDrafting = (items) => Array.isArray(items) && items.some((r) => r?.draftingYn === 'Y');

/* 저장소 값 { init, seen: { reviewId: version }, doneAt: { reviewId: { version, at } } }. 못 읽으면 빈 값 */
export function parseSeen(raw) {
  try {
    const v = JSON.parse(raw ?? '');
    if (v && typeof v === 'object' && v.seen && typeof v.seen === 'object') {
      return { init: !!v.init, seen: { ...v.seen }, doneAt: v.doneAt && typeof v.doneAt === 'object' ? { ...v.doneAt } : {} };
    }
  } catch {
    /* 깨진 값은 처음부터 */
  }
  return { init: false, seen: {}, doneAt: {} };
}

/* 끝난 지 RECENT_DONE_MS가 안 된 초안(DRAFTED, 시각은 modifiedAt) */
const recentlyDone = (r, now) => {
  if (r?.draftingYn === 'Y' || r?.status !== 'DRAFTED' || !r?.latestDraftVersion) return false;
  const t = new Date(r.modifiedAt ?? '').getTime();
  return Number.isFinite(t) && now - t >= 0 && now - t < RECENT_DONE_MS;
};

/*
 * 처음 목록을 열 때 지금 초안을 모두 본 것으로. 이미 init이면 그대로.
 * 방금 끝난 초안(RECENT_DONE_MS 안)은 빼서, 저장소를 지운 뒤에도 새로 끝난 초안의 "새"가 사라지지 않게 한다
 */
export function seedSeen(state, items, now = Date.now()) {
  if (state.init) return state;
  const seen = { ...state.seen };
  for (const r of items ?? []) {
    const v = Number(r?.latestDraftVersion ?? 0);
    if (recentlyDone(r, now)) continue;
    if (r?.reviewId && v > (seen[r.reviewId] ?? 0)) seen[r.reviewId] = v;
  }
  return { ...state, init: true, seen };
}

/*
 * 초안 완료 시각을 남긴다: 끝난 초안(DRAFTED)의 버전을 처음 볼 때 modifiedAt. 같은 버전이면 그대로 둬서
 * 그 뒤 리뷰를 고쳐 modifiedAt이 바뀌어도 완료 시각은 그대로다. 바뀐 것이 없으면 같은 state
 */
export function recordDone(state, items) {
  let doneAt = null;
  for (const r of items ?? []) {
    const v = Number(r?.latestDraftVersion ?? 0);
    if (!r?.reviewId || !v || r.draftingYn === 'Y' || r.status !== 'DRAFTED' || !r.modifiedAt) continue;
    if (state.doneAt?.[r.reviewId]?.version === v) continue;
    doneAt = doneAt ?? { ...(state.doneAt ?? {}) };
    doneAt[r.reviewId] = { version: v, at: r.modifiedAt };
  }
  return doneAt ? { ...state, doneAt } : state;
}

/* 초안을 열었을 때: 그 리뷰의 본 버전을 올린다 */
export function markSeen(state, reviewId, version) {
  const v = Number(version ?? 0);
  if (!reviewId || !(v > (state.seen[reviewId] ?? 0))) return state;
  return { ...state, seen: { ...state.seen, [reviewId]: v } };
}

/* "새" 표시: 만드는 중이 아니고 마지막 초안이 본 버전보다 새것 */
export function isNewDraft(state, review) {
  if (!review || review.draftingYn === 'Y') return false;
  return Number(review.latestDraftVersion ?? 0) > (state.seen[review.reviewId] ?? 0);
}

/* 지난 목록에서 만드는 중이던 리뷰 중 이번에 초안이 끝난 가게 이름(스크린 리더 알림용) */
export function finishedNow(before, after) {
  const was = new Set((before ?? []).filter((r) => r?.draftingYn === 'Y').map((r) => r.reviewId));
  return (after ?? []).filter((r) => was.has(r.reviewId) && r.draftingYn !== 'Y' && !r.draftError).map((r) => r.storeName);
}

/* 브라우저 저장소 읽기·쓰기. 저장소를 쓸 수 없으면(사생활 모드 등) 이번 화면에서만 기억한다 */
const memory = { value: null };
export function loadSeen(storage = globalThis.localStorage) {
  try {
    return parseSeen(storage?.getItem(SEEN_KEY) ?? memory.value);
  } catch {
    return parseSeen(memory.value);
  }
}
export function saveSeen(state, storage = globalThis.localStorage) {
  const raw = JSON.stringify(state);
  memory.value = raw;
  try {
    storage?.setItem(SEEN_KEY, raw);
  } catch {
    /* 저장소를 못 쓰면 memory로만 */
  }
}

/* 초안 화면을 열면 부른다 */
export function rememberSeen(reviewId, version, storage) {
  const state = loadSeen(storage);
  const next = markSeen(state, reviewId, version);
  if (next !== state) saveSeen(next, storage);
}
