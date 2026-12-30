/**
 * @파일명 : photoGroups
 * @설명 : 사진 분석(T-40bk) 결과로 사진을 종류별로 묶어 보이는 순수 함수(T-40bm).
 *        사진의 최종 종류·메뉴는 서버 vision.Resolve와 같은 규칙으로 정한다: 사람이 정한 종류(kind)가 먼저,
 *        사람이 메뉴를 지정했으면 음식, "메뉴 아님"이면 분석이 음식이라 해도 기타. 분석의 메뉴는 최종 종류가 음식이고
 *        확신(confidence)이 0.5 이상일 때만 쓴다(yuunnmy.md "사진 분석"). PATCH 응답이 메뉴 칸만 덮어도 화면이 바로 맞게
 *        서버의 effective 대신 지금 칸들로 다시 셈한다.
 *        서버가 화면이 모르는 종류를 주면 "기타"로 본다.
 *        묶음 순서는 외관 → 내부 → 메뉴판 → 밑반찬(T-40dq) → 시킨 메뉴마다 음식 → 메뉴 모름 음식 → 기타 → 분석 전(서버 배치 계획의 칸 순서와 같다).
 *        분석 상태(분석 전·분석 중·완료·일부 못 함)와 다시 읽은 목록에서 분석 칸만 옮기는 것도 여기 있다.
 */
import { NO_MENU } from './photoMenu.js';

export const KINDS = ['exterior', 'interior', 'menuboard', 'side', 'food', 'other'];
export const KIND_LABELS = { exterior: '외관', interior: '내부', menuboard: '메뉴판', side: '밑반찬', food: '음식', other: '기타' };
export const MENU_CONFIDENCE = 0.5;
export const OWNER = 'owner';
export const ANALYSIS = 'analysis';

/* 종류 고르기 select: "AI가 판단"(빈 값, 사람 값 풀기)과 여섯 종류 */
export const KIND_OPTIONS = [{ value: '', label: 'AI가 판단' }, ...KINDS.map((k) => ({ value: k, label: KIND_LABELS[k] }))];

/* 분석 중 다시 읽기 간격, 진척 없이 이만큼 지나면 멈추고 "일부 못 함"으로 본다 */
export const ANALYZE_POLL_MS = 3000;
export const ANALYZE_STALL_MS = 60_000;

/* 사진 n장을 다시 분석하는 호출 수(서버 vision.BatchSize 8장씩) */
export const analyzeCalls = (n) => Math.ceil(Math.max(0, Number(n) || 0) / 8);

const text = (v) => (typeof v === 'string' && v.trim() ? v.trim() : null);

/* 종류 값. 없으면 null, 화면이 모르는 값이면 'other' */
export const knownKind = (v) => {
  if (!text(v)) return null;
  return KINDS.includes(v) ? v : 'other';
};

/*
 * 사진 하나의 최종 값 { kind, kindBy, menu, menuBy, score }. 서버 vision.Resolve와 같은 규칙.
 * kindBy·menuBy는 'owner'(사람이 고침)·'analysis'·''(아무도 안 정함)
 */
export function resolvePhoto(photo) {
  const a = photo?.analysis && typeof photo.analysis === 'object' ? photo.analysis : null;
  const own = knownKind(photo?.kind);
  const tag = text(photo?.menu);
  let kind = null;
  let kindBy = '';
  if (own) { kind = own; kindBy = OWNER; }
  else if (tag && tag !== NO_MENU) { kind = 'food'; kindBy = OWNER; }
  else if (a && tag && a.kind === 'food') { kind = 'other'; kindBy = OWNER; }
  else if (knownKind(a?.kind)) { kind = knownKind(a.kind); kindBy = ANALYSIS; }
  let menu = null;
  let menuBy = '';
  if (tag === NO_MENU) menuBy = OWNER;
  else if (tag) { menu = tag; menuBy = OWNER; }
  else if (a && text(a.menu) && Number(a.confidence) >= MENU_CONFIDENCE && kind === 'food') { menu = text(a.menu); menuBy = ANALYSIS; }
  const score = a && Number.isFinite(Number(a.score)) ? Number(a.score) : null;
  return { kind, kindBy, menu, menuBy, score };
}

export const isAnalyzed = (photo) => Boolean(photo?.analysisAt && photo?.analysis);

/* 사람이 고친 값이 있으면 "직접 고침" 표시 */
export const ownerEdited = (eff) => eff.kindBy === OWNER || eff.menuBy === OWNER;

/* 점수 별 "★★★☆☆"와 읽을 글 "점수 3/5". 점수가 없으면 null */
export function scoreStars(score) {
  const n = Number(score);
  if (!Number.isFinite(n) || n < 1) return null;
  const s = Math.max(1, Math.min(5, Math.round(n)));
  return { stars: '★'.repeat(s) + '☆'.repeat(5 - s), label: `점수 ${s}/5` };
}

/* 한 줄 설명(분석 note). 없으면 '' */
export const photoNote = (photo) => text(photo?.analysis?.note) ?? '';

const menuNames = (menus) => [...new Set((menus ?? []).map((m) => String(m?.name ?? '').trim()).filter(Boolean))];

/*
 * 종류별 묶음 [{ key, kind, menu, label, items: [{ photo, index, eff }] }]. 빈 묶음은 없다.
 * 음식은 시킨 메뉴 순서대로 메뉴마다 한 묶음, 메뉴를 모르면 "음식 · 메뉴 모름". 분석도 사람 값도 없는 사진은 "분석 전".
 * 묶음 안은 올린 순서(index) 그대로다
 */
export function photoGroups(photos, menus, { showMenus = true } = {}) {
  const order = menuNames(menus);
  const buckets = new Map();
  const put = (key, base, item) => {
    if (!buckets.has(key)) buckets.set(key, { key, ...base, items: [] });
    buckets.get(key).items.push(item);
  };
  (photos ?? []).forEach((photo, index) => {
    const eff = resolvePhoto(photo);
    const item = { photo, index, eff };
    if (!eff.kind) put('none', { kind: null, menu: null, label: '분석 전' }, item);
    else if (eff.kind === 'food') {
      if (eff.menu) put(`food:${eff.menu}`, { kind: 'food', menu: eff.menu, label: `음식 · ${eff.menu}` }, item);
      else put('food:', { kind: 'food', menu: null, label: showMenus ? '음식 · 메뉴 모름' : '음식' }, item);
    } else put(eff.kind, { kind: eff.kind, menu: null, label: KIND_LABELS[eff.kind] }, item);
  });
  const rank = (g) => {
    if (g.kind === null) return [9, 0];
    if (g.kind === 'food') {
      const i = g.menu ? order.indexOf(g.menu) : -1;
      return [4, g.menu ? (i < 0 ? order.length : i) : order.length + 1];
    }
    return [{ exterior: 0, interior: 1, menuboard: 2, side: 3, other: 5 }[g.kind], 0];
  };
  return [...buckets.values()].sort((x, y) => {
    const [a1, a2] = rank(x);
    const [b1, b2] = rank(y);
    return a1 - b1 || a2 - b2 || x.items[0].index - y.items[0].index;
  });
}

/*
 * 분석 상태.
 *   none     분석한 사진이 하나도 없고 분석을 시작하지 않음
 *   running  분석을 시작했고 아직 분석 없는 사진이 있음(started가 참)
 *   done     모든 사진에 분석이 있음
 *   partial  일부만 분석됨(분석이 멈췄거나 한도·실패로 빠짐)
 * stalled는 분석 중 진척 없이 오래 지났는지. 그러면 running 대신 partial(하나도 없으면 failed)
 */
export function analysisStatus(photos, { started = false, stalled = false } = {}) {
  const list = photos ?? [];
  const done = list.filter(isAnalyzed).length;
  const total = list.length;
  if (total === 0) return { state: 'none', done, total };
  if (done === total) return { state: 'done', done, total };
  if (started && !stalled) return { state: 'running', done, total };
  if (started && done === 0) return { state: 'failed', done, total };
  if (done === 0) return { state: 'none', done, total };
  return { state: 'partial', done, total };
}

/* 분석 상태 한 줄. showMenus가 false면(메뉴 없는 vlog) 메뉴를 말하지 않는다 */
export function analysisStatusText({ state, done, total }, { showMenus = true } = {}) {
  const menu = showMenus ? '·메뉴' : '';
  switch (state) {
    case 'running': return `사진 분석 중 ${done}/${total}장. 몇 분 걸릴 수 있어요.`;
    case 'done': return `사진 분석 완료 ${total}장. 종류${showMenus ? '·메뉴가' : '가'} 틀리면 눌러서 고쳐 주세요.`;
    case 'partial': return `사진 ${total - done}장은 분석하지 못했어요. 다시 분석하거나, 그대로 초안을 만들면 작가가 직접 봐요.`;
    case 'failed': return '사진 분석이 끝나지 않았어요. 잠시 뒤 다시 눌러 보거나, 그대로 초안을 만들면 작가가 직접 봐요.';
    default: return `AI가 사진마다 종류${menu}·점수를 정해요. 누르지 않아도 초안을 만들 때 분석해요.`;
  }
}

/*
 * 분석 중 다시 읽은 사진 목록(fresh)에서 분석 칸(analysis·analysisAt·effective)만 지금 목록(current)에 옮긴다.
 * 그 사이 고친 캡션·메뉴·종류를 옛 값으로 되돌리지 않게 한다. 지금 목록에 없는 사진은 넣지 않는다
 */
export function mergeAnalysis(current, fresh) {
  const byId = new Map((fresh ?? []).map((p) => [p.photoId, p]));
  return (current ?? []).map((p) => {
    const f = byId.get(p.photoId);
    if (!f) return p;
    return { ...p, analysis: f.analysis ?? null, analysisAt: f.analysisAt ?? null, effective: f.effective ?? p.effective };
  });
}

/* PATCH 본문 */
export const photoKindBody = (value) => ({ kind: KINDS.includes(value) ? value : null });
export const USE_VALUES = ['IN', 'OUT'];
export const photoUseBody = (value) => ({ use: USE_VALUES.includes(value) ? value : null });
