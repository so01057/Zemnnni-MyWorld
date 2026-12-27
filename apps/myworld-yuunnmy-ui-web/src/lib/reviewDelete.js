/**
 * @파일명 : reviewDelete
 * @설명 : 리뷰·초안 지우기(T-40cz, 서버 T-40cy)와 같은 가게 리뷰 구분을 정하는 순수 함수.
 *        서버에는 실수로 지우는 것을 막는 장치가 없어 확인 창이 유일한 막이다. 그래서 확인 창 글은 여기서 한 번에 만든다.
 *        - 리뷰 지우기: 모든 상태에서 되고(확정 뒤 읽기 전용이어도), 만드는 중(draftingYn = Y)이면 막고 이유를 보인다.
 *        - 초안 지우기: DRAFT 버전만. 확정한 버전·확정한 리뷰에는 버튼이 없고, 만드는 중이면 막는다.
 *        - 같은 가게 구분: 가게 이름(앞뒤 공백·대소문자 무시)이 같은 리뷰가 둘 이상이면 만든 순서로 "n번째 리뷰".
 */
import { isVlog } from './vlog.js';
import { formatDoneAt } from './draftStatus.js';
import { LOCKED_STATUSES, draftPath, reviewPath } from './review.js';
import { summary } from './uploadQueue.js';

export const DRAFTING_BLOCK = '초안을 만드는 중이라 지금은 지울 수 없어요. 끝난 뒤 지워 주세요.';
export const IRREVERSIBLE = '되돌릴 수 없어요. 사진과 초안이 모두 지워져요.';
export const NAVER_KEPT = '네이버에 이미 저장한 글은 그대로 남아요.';
export const FILES_WARNING = '사진 파일 일부를 지우지 못했어요. 리뷰는 지워졌고, 남은 파일은 관리자가 정리해요.';
export const DRAFT_IRREVERSIBLE = '되돌릴 수 없어요. 이 버전의 제목과 본문이 지워져요. 다른 버전과 사진은 그대로예요.';

const storeKey = (name) => String(name ?? '').trim().toLowerCase();
const time = (value) => {
  const t = new Date(value ?? '').getTime();
  return Number.isNaN(t) ? Number.POSITIVE_INFINITY : t;
};

/*
 * 같은 가게 이름 리뷰의 만든 순서. { reviewId: 1 | 2 | … }이고 이름이 하나뿐인 리뷰는 들지 않는다.
 * 만든 시각이 같거나 읽을 수 없으면 reviewId(ULID, 만든 순서) 순서로
 */
export function storeOrdinals(items) {
  const groups = new Map();
  (Array.isArray(items) ? items : []).forEach((r) => {
    if (!r?.reviewId) return;
    const key = storeKey(r.storeName);
    if (!groups.has(key)) groups.set(key, []);
    groups.get(key).push(r);
  });
  const out = {};
  groups.forEach((list) => {
    if (list.length < 2) return;
    [...list]
      .sort((a, b) => time(a.createdAt) - time(b.createdAt) || String(a.reviewId).localeCompare(String(b.reviewId)))
      .forEach((r, i) => { out[r.reviewId] = i + 1; });
  });
  return out;
}

/* 이름 옆 표시: "2번째 리뷰". 구분이 필요 없으면 '' */
export const ordinalLabel = (ordinals, reviewId) => (ordinals?.[reviewId] ? `${ordinals[reviewId]}번째 리뷰` : '');

/* 목록 줄의 만든 때·컨셉: "12월 21일 14:05 만듦 · 털털한". 둘 다 없으면 '' */
export function createdLine(review) {
  const at = formatDoneAt(review?.createdAt);
  const concept = String(review?.conceptName ?? '').trim();
  return [at ? `${at} 만듦` : '', concept].filter(Boolean).join(' · ');
}

export const UPLOADING_BLOCK = '사진을 올리는 중이라 지금은 지울 수 없어요. 다 올린 뒤 지워 주세요.';
/* 목록 줄에는 짧게 쓴다 */
export const DRAFTING_BLOCK_SHORT = '초안 만드는 중이라 못 지워요';
export const UPLOADING_BLOCK_SHORT = '사진 올리는 중이라 못 지워요';

/*
 * 사진 올리기 줄(uploadStore.get(id))이 아직 일하는지. 올리는 중이거나 자리를 옮기는 중(placing)이면 true,
 * withWaiting이면 기다리는 장도 센다(리뷰 화면: 보내기 방법이 있어 곧 올라간다).
 * 목록에서는 withWaiting 없이 부른다. 리뷰 화면을 떠나면 다음 장부터 멈추므로 기다리는 장은 멈춰 있고,
 * 떠나기 전에 보낸 한 장만 화면 밖에서 끝까지 간다. 그 한 장이 끝날 때까지 막는다
 */
export function isUploading(state, { withWaiting = false } = {}) {
  if (state?.placing) return true;
  const sum = summary(state?.queue ?? []);
  return sum.uploading > 0 || (withWaiting && sum.waiting > 0);
}

/*
 * 리뷰 지우기를 막는 이유. 지울 수 있으면 null. 확정 뒤 상태도 지울 수 있다.
 * uploading은 그 리뷰의 사진을 올리는 중(isUploading), short면 목록 줄에 맞는 짧은 글
 */
export function reviewDeleteBlock(review, { uploading = false, short = false } = {}) {
  if (review?.draftingYn === 'Y') return short ? DRAFTING_BLOCK_SHORT : DRAFTING_BLOCK;
  if (uploading) return short ? UPLOADING_BLOCK_SHORT : UPLOADING_BLOCK;
  return null;
}

/*
 * 리뷰 지우기 확인 창의 글. draftCount는 지금 남은 초안 버전 수(모르면 null → "확인 중"), freshPhotoCount는 창을 열 때 다시 읽은 사진 수(없으면 review의 수).
 * 확정·저장된 리뷰(isLocked)면 네이버 글이 남는다는 줄을 더한다
 */
export function reviewDeleteView(review, draftCount, freshPhotoCount = null) {
  const created = formatDoneAt(review?.createdAt);
  const photos = Number.isInteger(freshPhotoCount) && freshPhotoCount >= 0 ? freshPhotoCount : Number(review?.photoCount ?? review?.photos?.length ?? 0);
  const drafts = Number.isInteger(draftCount) && draftCount >= 0 ? `${draftCount}개` : '확인 중';
  return {
    title: '이 리뷰를 지울까요?',
    facts: [
      { label: isVlog(review) ? '주제' : '가게', value: String(review?.storeName ?? '').trim() || '이름 없음' },
      { label: '만든 날짜', value: created || '알 수 없음' },
      { label: '사진', value: `${photos}장` },
      { label: '초안', value: drafts },
    ],
    irreversible: IRREVERSIBLE,
    naverKept: LOCKED_STATUSES.includes(review?.status) ? NAVER_KEPT : '',
  };
}

/* 리뷰를 지운 뒤 알림. 서버가 버킷 파일을 다 못 지웠으면(filesRemovedYn = N) 경고를 함께 */
export function reviewDeletedNotice(storeName, result) {
  const name = String(storeName ?? '').trim();
  const done = name ? `"${name}" 리뷰를 지웠어요.` : '리뷰를 지웠어요.';
  if (result?.filesRemovedYn !== 'N') return { text: done, warning: '' };
  const raw = String(result?.warning ?? '').trim();
  if (raw) console.warn('[reviewDelete] server warning:', raw);
  return { text: done, warning: FILES_WARNING };
}

/*
 * 초안 버전 지우기 버튼. show = false면 그리지 않는다(확정한 버전, 확정한 리뷰).
 * 만드는 중이면 보이되 막고 reason을 보인다
 */
export function draftDeleteState({ reviewStatus, draftStatus, drafting }) {
  if (draftStatus !== 'DRAFT' || LOCKED_STATUSES.includes(reviewStatus)) return { show: false, reason: null };
  return { show: true, reason: drafting ? DRAFTING_BLOCK : null };
}

/* 초안을 지운 뒤 갈 곳: 남은 버전 중 가장 큰 것, 없으면 리뷰 화면 */
export function afterDraftDeletePath(reviewId, drafts, deletedVersion) {
  const left = (drafts ?? []).map((d) => Number(d.version)).filter((v) => Number.isInteger(v) && v > 0 && v !== Number(deletedVersion));
  return left.length ? draftPath(reviewId, Math.max(...left)) : reviewPath(reviewId);
}

/* 지운 초안 뒤 알림. anyLeft는 남은 버전이 있는지 */
export const draftDeletedText = (version, anyLeft) => (
  anyLeft ? `${version}번째 초안을 지웠어요.` : `${version}번째 초안을 지웠어요. 남은 초안이 없어 새 초안을 만들 수 있어요.`
);
