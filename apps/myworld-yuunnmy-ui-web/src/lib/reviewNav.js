/**
 * @파일명 : reviewNav
 * @설명 : 리뷰 화면과 초안 화면이 함께 쓰는 메뉴(T-40dr, components/ReviewNav.jsx)에 무엇을 보일지 정하는 순수 함수.
 *        초안 줄(최신 먼저, 상태, 그 버전을 만든 의견 한 줄)과 입력 칸 줄(이름, 사진 장수, 비었거나 틀렸다는 표시), 지금 보는 칸 고르기.
 *        줄마다 상태 글은 state { text, tone } 하나다. 임시저장·예약·발행을 더할 때도 draftState에서 그 글만 바꾼다(T-40dn).
 */
import { DRAFT_STATUS_LABELS } from './messages.js';
import { cleanMenus } from './menus.js';
import { cleanPoints } from './points.js';
import { validateForm } from './review.js';
import { feedbackLine } from './revise.js';
import { DAY_WHAT, isVlog } from './vlog.js';

/* 접지 않고 보이는 초안 수 */
export const NAV_DRAFTS_SHOWN = 5;
export const EMPTY_STATE = { text: '비었음', tone: 'warn' };
export const WRONG_STATE = { text: '확인 필요', tone: 'warn' };

/* 초안 한 버전의 상태 글. 보통 초안(DRAFT)은 없다 */
export const draftState = (draft) => (draft.status === 'DRAFT' ? null : { text: DRAFT_STATUS_LABELS[draft.status] ?? draft.status, tone: 'done' });

/* 아직 버전이 없는 새 초안의 상태 글: 만드는 중이거나 마지막 만들기가 실패했다. 아니면 null */
export function runState(review) {
  if (review?.draftingYn === 'Y') return { text: '만드는 중', tone: 'warn' };
  return review?.draftError ? { text: '실패', tone: 'warn' } : null;
}

/* 초안 줄. 최신 먼저. 목록을 아직 모르면 null */
export function draftEntries(drafts) {
  if (!drafts) return null;
  const versions = drafts.map((d) => d.version);
  return [...drafts].sort((a, b) => b.version - a.version)
    .map((d) => ({ version: d.version, label: `${d.version}번째 초안`, state: draftState(d), note: feedbackLine({ ownerFeedback: d.ownerFeedback }, versions) }));
}

/* 보일 줄과 접은 수. 지금 보는 초안은 접지 않는다 */
export function foldEntries(entries, { open = false, current = null } = {}) {
  const shown = entries.filter((e, i) => open || i < NAV_DRAFTS_SHOWN || e.version === current);
  return { shown, hidden: entries.length - shown.length };
}

/*
 * 한 줄 메뉴에서 펼친 초안 목록의 높이. 메뉴 줄 아래(top)부터 고정 바 위까지고, bar는 바가 차지한 높이(붙어 있지 않으면 0)다.
 * 큰 글자로 바가 높아 두 줄쯤도 남지 않으면 바 위에 겹쳐 화면 끝까지 쓴다
 */
const PANEL_MIN = 120;
export function panelHeight({ top, viewport, bar = 0 }) {
  const clear = viewport - bar - top;
  return Math.floor(clear >= PANEL_MIN ? clear : Math.max(viewport - top, PANEL_MIN));
}

/*
 * 목록이 max보다 길면 마지막에 보이는 글줄의 가운데에서 끊어 더 있다는 것을 알린다. 줄 끝에서 딱 끊기면 그게 끝인 줄 안다.
 * full은 목록 전체 높이, lines는 목록 위에서 잰 글줄 가운데 자리
 */
export function peekHeight({ lines, max, full }) {
  const inside = lines.filter((y) => y < max);
  return full > max && inside.length ? Math.floor(Math.max(...inside)) : max;
}

const PERSON_EVENTS = ['wheel', 'touchstart', 'pointerdown', 'keydown'];

/*
 * 사람이 화면을 만지면 told를 부른다. 스크롤 막대를 끌면 입력 사건이 없으므로 scroll도 본다:
 * 문서 높이가 그대로인데 자리가 화면이 옮긴 곳(at)도 직전 자리도 아니면 사람이다. 늦게 온 자료로 브라우저가 자리를 맞추는 때는 높이가 달라진다
 */
export function watchPerson(win, told, at) {
  const root = win.document.documentElement;
  let last = { y: win.scrollY, height: root.scrollHeight };
  const onScroll = () => {
    const now = { y: win.scrollY, height: root.scrollHeight };
    if (now.height === last.height && Math.abs(now.y - last.y) > 1 && Math.abs(now.y - at()) > 1) told();
    last = now;
  };
  win.addEventListener('scroll', onScroll, { passive: true });
  PERSON_EVENTS.forEach((type) => win.addEventListener(type, told, { capture: true, passive: true }));
  return () => {
    win.removeEventListener('scroll', onScroll);
    PERSON_EVENTS.forEach((type) => win.removeEventListener(type, told, { capture: true }));
  };
}

/* 초안 칸이 입력보다 먼저 나오는가: 초안이 있거나, 만드는 중이거나, 만들지 못했다는 안내가 있을 때 */
export const isDraftsFirst = (review, drafts) => Boolean(runState(review)) || (drafts ? drafts.length > 0 : Boolean(review?.latestDraftVersion));

/* 메뉴의 key는 주소의 # 뒤에 그대로 쓴다. 차례는 화면(ReviewPage)과 같다. 셋째는 한 줄 메뉴의 짧은 이름 */
const REVIEW_SECTIONS = [
  ['store', '가게'], ['menus', '시킨 메뉴', '메뉴'], ['points', '포인트'], ['concept', '컨셉'], ['extra', '추가 요청'], ['photos', '사진'],
];
const VLOG_SECTIONS = [
  ['topic', '주제'], ['places', '간 곳'], ['photos', '사진'], ['points', DAY_WHAT, '있었던 일'], ['concept', '컨셉'], ['menus', '메뉴'], ['extra', '추가 요청'], ['sponsor', '협찬 코드', '협찬'],
];

/* 오류 이름(lib/review.js validateForm, 서버 errors)이 어느 칸의 것인가 */
function sectionOf(name, vlog) {
  if (/^menu/.test(name)) return 'menus';
  if (/^points/.test(name)) return 'points';
  if (/^places/.test(name)) return 'places';
  if (name === 'conceptId') return 'concept';
  if (name === 'extraRequest') return 'extra';
  if (vlog && name === 'storeName') return 'topic';
  if (vlog && /^sponsor/.test(name)) return 'sponsor';
  return vlog ? null : 'store';
}

/* 꼭 필요한 칸이 비었는가. 컨셉은 고를 것이 하나도 없으면(빈 목록) 묻지 않는다 */
const IS_EMPTY = {
  store: (form) => !form.storeName.trim(),
  topic: (form) => !form.storeName.trim(),
  menus: (form) => !isVlog(form) && cleanMenus(form.menus).length === 0,
  points: (form) => cleanPoints(form.points).length === 0,
  concept: (form, concepts) => !form.conceptId && concepts?.length !== 0,
};

function photoState({ count, active, failed }) {
  if (active) return { text: '올리는 중', tone: 'warn' };
  if (failed) return { text: `${failed}장 못 올림`, tone: 'warn' };
  return count ? null : EMPTY_STATE;
}

/*
 * 입력 칸 줄 [{ key, label, short, count, state }]. photos는 { count, active(올리는 중), failed }, errors는 화면에 떠 있는 오류,
 * concepts는 고를 수 있는 컨셉(모르면 null). 읽기 전용이면 상태를 붙이지 않고, 화면에 없는 빈 칸(vlog의 메뉴·협찬)도 뺀다
 */
export function fieldEntries(form, { photos, errors = {}, concepts = null, readOnly = false, hasSponsor = false }) {
  const vlog = isVlog(form);
  const wrong = new Set(readOnly ? [] : Object.keys({ ...validateForm(form, { concepts: concepts ?? [] }), ...errors }).map((name) => sectionOf(name, vlog)));
  const stateOf = (key) => {
    if (readOnly) return null;
    if (key === 'photos') return photoState(photos);
    if (IS_EMPTY[key]?.(form, concepts)) return EMPTY_STATE;
    return wrong.has(key) ? WRONG_STATE : null;
  };
  const isGone = (key) => vlog && readOnly && ((key === 'menus' && cleanMenus(form.menus).length === 0) || (key === 'sponsor' && !hasSponsor));
  return (vlog ? VLOG_SECTIONS : REVIEW_SECTIONS).filter(([key]) => !isGone(key))
    .map(([key, label, short = label]) => ({ key, label, short, count: key === 'photos' && photos.count ? `${photos.count}장` : '', state: stateOf(key) }));
}

/*
 * 지금 보는 칸의 key. rects는 화면에 있는 칸 [{ key, top }](DOM 차례), line은 "지나갔다"고 볼 높이.
 * kept(메뉴에서 골랐거나 포커스가 있는 칸)가 있으면 그것이다. 아니면 line을 지난 칸 가운데 가장 아래 것,
 * 높이가 같으면(두 단) 앞의 것. 지난 칸이 없으면 맨 위 칸
 */
export function pickSection(rects, { line, kept = null }) {
  if (kept && rects.some((r) => r.key === kept)) return kept;
  const passed = rects.filter((r) => r.top <= line);
  const last = passed.reduce((best, r) => (!best || r.top > best.top ? r : best), null);
  const first = rects.reduce((best, r) => (!best || r.top < best.top ? r : best), null);
  return (last ?? first)?.key ?? null;
}
