/**
 * @파일명 : draftStatus
 * @설명 : 리뷰 목록의 초안 상태 배지(만드는 중 / 초안 완료 · 시각 / 실패)와 "새" 표시(처음 볼 때까지)를 정하는 순수 함수.
 *        초안 만들기를 누른 뒤 기다리지 않게(T-40bh), 목록이 열려 있으면 만드는 중인 리뷰가 있을 때만 LIST_POLL_MS마다 다시 읽는다.
 *        "본 초안"은 브라우저 저장소(localStorage)에 리뷰마다 본 마지막 버전으로 남긴다. 처음 목록을 열 때는 지금 있는 초안을
 *        모두 본 것으로 두어, 이 기능 전에 만든 초안이 한꺼번에 "새"로 뜨지 않게 한다.
 *        저장소를 지운 뒤 처음 열 때도 최근(RECENT_DONE_MS 안)에 끝난 초안은 본 것으로 두지 않아 "새"가 남는다(#254 검증 NOTES).
 *        완료 시각·완료 표시·"새" 판단은 서버가 주는 latestDraftAt(가장 최근 초안 버전이 만들어진 시각, T-40cg)을 쓴다.
 *        주인의 PATCH 고치기·확정은 이 값을 바꾸지 않고, 다시 쓰기로 새 버전이 생기면 새 시각이 된다. latestDraftAt이 null이면
 *        초안이 없는 것이라 완료 표시도 "새"도 없다.
 */
import { isClearedUserKey } from '@myworld/ui-common/userStorage';
import { browserStorage } from './browserStorage.js';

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
export function draftBadge(review) {
  if (!review) return null;
  if (review.draftingYn === 'Y') return { kind: 'drafting', label: '만드는 중' };
  if (review.draftError) return { kind: 'failed', label: '실패' };
  if (review.latestDraftAt && review.status === 'DRAFTED') {
    const at = formatDoneAt(review.latestDraftAt);
    return { kind: 'done', label: at ? `초안 완료 · ${at}` : '초안 완료' };
  }
  return null;
}

export const anyDrafting = (items) => Array.isArray(items) && items.some((r) => r?.draftingYn === 'Y');

/* 저장소 값 { init, seen: { reviewId: version } }. 못 읽으면 빈 값(예전 doneAt 칸은 버린다) */
export function parseSeen(raw) {
  try {
    const v = JSON.parse(raw ?? '');
    if (v && typeof v === 'object' && v.seen && typeof v.seen === 'object') {
      return { init: !!v.init, seen: { ...v.seen } };
    }
  } catch {
    /* 깨진 값은 처음부터 */
  }
  return { init: false, seen: {} };
}

/* 끝난 지 RECENT_DONE_MS가 안 된 초안(DRAFTED, 시각은 latestDraftAt) */
const recentlyDone = (r, now) => {
  if (r?.draftingYn === 'Y' || r?.status !== 'DRAFTED' || !r?.latestDraftVersion || !r?.latestDraftAt) return false;
  const t = new Date(r.latestDraftAt).getTime();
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

/* 초안을 열었을 때: 그 리뷰의 본 버전을 올린다 */
export function markSeen(state, reviewId, version) {
  const v = Number(version ?? 0);
  if (!reviewId || !(v > (state.seen[reviewId] ?? 0))) return state;
  return { ...state, seen: { ...state.seen, [reviewId]: v } };
}

/* "새" 표시: 만드는 중이 아니고, 초안 완료 시각(latestDraftAt)이 있으며, 마지막 초안이 본 버전보다 새것 */
export function isNewDraft(state, review) {
  if (!review || review.draftingYn === 'Y' || !review.latestDraftAt) return false;
  return Number(review.latestDraftVersion ?? 0) > (state.seen[review.reviewId] ?? 0);
}

/* 지난 목록에서 만드는 중이던 리뷰 중 이번에 초안이 끝난 가게 이름(스크린 리더 알림용) */
export function finishedNow(before, after) {
  const was = new Set((before ?? []).filter((r) => r?.draftingYn === 'Y').map((r) => r.reviewId));
  return (after ?? []).filter((r) => was.has(r.reviewId) && r.draftingYn !== 'Y' && !r.draftError).map((r) => r.storeName);
}

/*
 * 브라우저 저장소 읽기·쓰기. userKey는 SEEN_KEY에 사용자 id를 붙인 것(userStorageKey)이고, null(사용자를 모름)이면
 * 읽지도 쓰지도 않는다. 저장소를 쓸 수 없으면(사생활 모드 등) 이번 화면에서만 사용자마다 기억한다
 */
const memory = new Map();

/* 사용자를 나누기 전의 값(SEEN_KEY)은 지금 사용자에게 처음 한 번 옮긴다 */
function adoptOld(userKey, storage) {
  try {
    const old = storage?.getItem(SEEN_KEY);
    if (old === null || old === undefined) return;
    if (storage.getItem(userKey) === null) storage.setItem(userKey, old);
    storage.removeItem(SEEN_KEY);
  } catch {
    /* 못 옮기면 옛 값을 두고 다음에 다시 한다 */
  }
}

export function loadSeen(userKey, storage = browserStorage('localStorage')) {
  if (!userKey || isClearedUserKey(userKey)) return parseSeen(null);
  adoptOld(userKey, storage);
  try {
    return parseSeen(storage?.getItem(userKey) ?? memory.get(userKey));
  } catch {
    return parseSeen(memory.get(userKey));
  }
}

export function saveSeen(state, userKey, storage = browserStorage('localStorage')) {
  if (!userKey || isClearedUserKey(userKey)) return;
  const raw = JSON.stringify(state);
  memory.set(userKey, raw);
  try {
    storage?.setItem(userKey, raw);
  } catch {
    /* 저장소를 못 쓰면 memory로만 */
  }
}

/* 초안 화면을 열면 부른다 */
export function rememberSeen(reviewId, version, userKey, storage) {
  const state = loadSeen(userKey, storage);
  const next = markSeen(state, reviewId, version);
  if (next !== state) saveSeen(next, userKey, storage);
}
