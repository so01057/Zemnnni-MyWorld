/**
 * @파일명 : revise
 * @설명 : 초안 보기의 "작가에게 의견" → "의견대로 다시 쓰기"(T-40br, 서버 T-40bq `POST .../drafts/{version}/revise`)를 위한 순수 함수.
 *        칸을 막는 이유, 보내기 전 검사, 새 버전 보고서의 주인 의견(editorReport.ownerFeedback)을 버전 고르기 한 줄로.
 *        바탕 버전을 주인이 지웠으면(T-40cy) "지운 n번째"로 쓴다.
 */

import { browserStorage } from './browserStorage.js';

/* 서버 reviews.MaxFeedback 과 같은 길이(앞뒤 공백을 뺀 1~1000자) */
export const FEEDBACK_MAX = 1000;

/* 버전 고르기에 붙는 의견 한 줄의 길이 */
const LINE_MAX = 30;

/*
 * 의견 칸을 막는 이유. 막지 않으면 null. 먼저 맞는 것 하나만.
 *   reviewConfirmed  리뷰를 확정했다
 *   draftStatus      이 버전의 상태(DRAFT가 아니면 막는다)
 *   drafting         초안 생성·의견 반영이 돌고 있다(draftingYn = Y)
 *   uploading        이 리뷰의 사진을 올리는 중이다(만들기 시작하면 남은 장이 거절된다)
 *   dirty            고치기에 저장하지 않은 사람 고침이 있다
 */
export function feedbackBlockReason({ reviewConfirmed, draftStatus, drafting, uploading = false, dirty }) {
  if (reviewConfirmed) return '확정한 리뷰라 의견대로 다시 쓸 수 없어요.';
  if (draftStatus !== 'DRAFT') return '확정한 초안이라 의견대로 다시 쓸 수 없어요.';
  if (drafting) return '초안을 만드는 중이에요. 끝난 뒤 의견을 보낼 수 있어요.';
  if (uploading) return '사진을 올리는 중이에요. 다 올린 뒤 의견을 보낼 수 있어요.';
  if (dirty) return '고친 내용을 먼저 저장해 주세요.';
  return null;
}

/* 보내기 전 검사. 문제가 없으면 null, 있으면 안내 문구 */
export function feedbackError(text) {
  const trimmed = String(text ?? '').trim();
  if (!trimmed) return '작가에게 줄 의견을 적어 주세요.';
  if ([...trimmed].length > FEEDBACK_MAX) return `의견은 ${FEEDBACK_MAX}자까지 적을 수 있어요.`;
  return null;
}

/* 보낼 본문. 앞뒤 공백은 서버도 빼지만 글자 수를 서버와 같게 센다 */
export const feedbackBody = (text) => ({ feedback: String(text ?? '').trim() });

const names = (v) => (Array.isArray(v) ? v.map((n) => String(n ?? '').trim()).filter(Boolean) : []);

/*
 * 새 버전 보고서의 주인 의견(editorReport.ownerFeedback = { fromVersion, feedback, appliedNote(편집장이 마지막으로 본 판단), branched, branchNote,
 * chainNote, menuBoardExclude, menuBoardIgnored, menuBoardNote }).
 * 의견으로 만든 버전이 아니면 null. text는 앞뒤 공백만 뺀 원문(보고서에 줄바꿈 그대로), feedback은 줄바꿈·공백을 한 칸으로 줄인 한 줄
 */
export function ownerFeedbackView(report) {
  const of = report?.ownerFeedback;
  if (!of || typeof of !== 'object') return null;
  const text = String(of.feedback ?? '').trim();
  const feedback = text.replace(/\s+/g, ' ');
  if (!feedback) return null;
  const from = Number(of.fromVersion);
  return {
    fromVersion: Number.isInteger(from) && from > 0 ? from : null,
    text,
    feedback,
    appliedNote: String(of.appliedNote ?? '').trim(),
    latestVersion: Number.isInteger(Number(of.latestVersion)) && Number(of.latestVersion) > 0 ? Number(of.latestVersion) : null,
    branched: of.branched === true,
    branchNote: String(of.branchNote ?? '').trim(),
    chainNote: String(of.chainNote ?? '').trim(),
    menuBoardNote: String(of.menuBoardNote ?? '').trim(),
    menuBoardExclude: names(of.menuBoardExclude),
    menuBoardIgnored: names(of.menuBoardIgnored),
  };
}

/*
 * 버전 이름. versions(지금 남은 버전 번호 목록)를 주면 그 안에 없는 버전은 주인이 지운 버전이라 "지운 n번째"로 쓴다(T-40cz).
 * 지운 버전으로 가는 링크·버튼은 두지 않는다. versions를 주지 않으면 확인하지 않는다
 */
export function isDeletedVersion(version, versions) {
  if (!Array.isArray(versions)) return false;
  return !versions.map(Number).includes(Number(version));
}

export const versionName = (version, versions) => `${isDeletedVersion(version, versions) ? '지운 ' : ''}${version}번째`;

/* 버전 고르기 한 줄: `1번째에 준 의견 "둘째 문단 너무 길어…"`. 의견으로 만든 버전이 아니면 '' */
export function feedbackLine(report, versions) {
  const view = ownerFeedbackView(report);
  if (!view) return '';
  const chars = [...view.feedback];
  const short = chars.length > LINE_MAX ? `${chars.slice(0, LINE_MAX).join('')}…` : view.feedback;
  return view.fromVersion ? `${versionName(view.fromVersion, versions)}에 준 의견 "${short}"` : `의견 "${short}"`;
}

/* 버전 고르기 option 글: `2번째 (확정) · 1번째에 준 의견 "…"` */
export function versionOptionLabel(draft, report, versions) {
  const line = feedbackLine(report, versions);
  return `${draft.version}번째${draft.status === 'CONFIRMED' ? ' (확정)' : ''}${line ? ` · ${line}` : ''}`;
}

/* 가장 큰 버전. 서버가 latestDraftVersion을 주면 그것과 목록 중 큰 값. 모르면 null */
export function latestVersion(drafts, latestDraftVersion) {
  const nums = [...(drafts ?? []).map((d) => Number(d.version)), Number(latestDraftVersion)].filter((n) => Number.isInteger(n) && n > 0);
  return nums.length ? Math.max(...nums) : null;
}

/* 의견 칸 곁 바탕 버전 안내. 보고 있는 버전이 최신이 아니면 stale = true와 최신 번호 */
export function baseVersionView(version, latest) {
  return { base: `${version}번째 초안 기준으로 다시 써요.`, stale: latest != null && latest > version, latest };
}

/* 의견으로 만든 버전이 어느 버전에서 갈라졌는지 한 줄. 지운 버전이면 "지운 n번째에서 갈라짐". 아니면 '' */
export function forkLine(report, versions) {
  const view = ownerFeedbackView(report);
  if (!view?.fromVersion) return '';
  const base = `${versionName(view.fromVersion, versions)}에서 갈라짐`;
  return view.branched && view.latestVersion ? `${base} · 그때 최신은 ${versionName(view.latestVersion, versions)}였어요` : base;
}

/* 리뷰의 의견 글 키. 화면은 여기에 사용자 id를 붙여(userStorageKey) 넘긴다 */
export const feedbackKey = (reviewId) => `yuunnmy:feedback:${reviewId}`;

/*
 * 쓰던 의견 글을 리뷰와 사용자 단위로 sessionStorage에 둔다. 버전을 옮겨 화면이 새로 그려져도 글이 남는다.
 * userKey가 null(사용자를 모름)이면 읽지도 쓰지도 않는다. 사용자를 나누기 전의 키는 누구의 글인지 알 수 없어
 * 읽지 않고 지운다. 저장소를 못 쓰면 조용히 건너뛴다
 */
export function loadFeedbackDraft(reviewId, userKey, storage = browserStorage('sessionStorage')) {
  try {
    storage?.removeItem(feedbackKey(reviewId));
    return (userKey && storage?.getItem(userKey)) || '';
  } catch {
    return '';
  }
}

export function saveFeedbackDraft(userKey, text, storage = browserStorage('sessionStorage')) {
  if (!userKey) return;
  try {
    if (text) storage?.setItem(userKey, text); else storage?.removeItem(userKey);
  } catch { /* 저장소를 못 쓰면 글은 이 화면에만 남는다 */ }
}
