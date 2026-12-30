/**
 * @파일명 : photoPlan
 * @설명 : 초안 보기의 "사진 배치"(editorReport.plan, 서버 T-40bl)를 화면 값으로 바꾸는 순수 함수(T-40bm).
 *        plan = { slots: [{ kind, menu, shape, files }], unused: [{ file, kind, menu, score, reason }],
 *                 menuBoard: [{ name, price }], menuBoardNote, fixes }. kind는 서버가 한글(외관·내부·메뉴판·밑반찬·음식·기타)로 주고,
 *        메뉴를 모르는 음식 칸의 menu는 "모름"이다. 계획이 없으면 planNote가 이유를 말한다.
 *        사진 이름은 생성 때 이름이라 지금 사진 목록에서 fileName으로 찾고, 없으면 photo가 null이다.
 *        메뉴판 칸의 "못 읽은 메뉴 n개"는 그 칸 사진들의 analysis.menuUnreadable 합이다.
 *        넣기/빼기(use_override)는 사진 PATCH의 use: 'IN'·'OUT'·null(자동).
 */
import { scoreStars } from './photoGroups.js';

export const MENU_UNKNOWN = '모름';
export const SHAPE_LABELS = { image: '낱장', imageGroup: '콜라주', imageStrip: '슬라이드' };
export const USE_OPTIONS = [{ value: '', label: '자동' }, { value: 'IN', label: '넣기' }, { value: 'OUT', label: '빼기' }];
export const USE_CHANGED_TEXT = '바꾼 넣기·빼기는 초안을 다시 만들면 반영돼요.';

const str = (v) => String(v ?? '').trim();
const list = (v) => (Array.isArray(v) ? v : []);

/* 12000 → "12,000원". 숫자가 아니면 '' */
export function formatWon(price) {
  const n = Number(price);
  if (price === null || price === undefined || price === '' || !Number.isFinite(n)) return '';
  return `${String(Math.round(n)).replace(/\B(?=(\d{3})+(?!\d))/g, ',')}원`;
}

/* 칸 이름: "외관", "음식 · 지어낸 국수", "음식 · 메뉴 모름" */
export function slotLabel(slot) {
  const kind = str(slot?.kind) || '사진';
  const menu = str(slot?.menu);
  if (!menu) return kind;
  return `${kind} · ${menu === MENU_UNKNOWN ? '메뉴 모름' : menu}`;
}

/* 칸 모양: "낱장", "콜라주 3장", "슬라이드 5장" */
export function shapeLabel(slot) {
  const name = SHAPE_LABELS[slot?.shape] ?? '';
  const n = list(slot?.files).filter((f) => str(f)).length;
  if (!name) return `${n}장`;
  return slot.shape === 'image' ? name : `${name} ${n}장`;
}

const findPhoto = (photos, file) => list(photos).find((p) => p?.fileName === file) ?? null;

/* 사진의 넣기/빼기 select 값('' = 자동) */
export const pickedUse = (photo) => (photo?.use === 'IN' || photo?.use === 'OUT' ? photo.use : '');

/*
 * 화면 값. 계획도 이유도 없으면 null.
 *   slots   [{ key, label, shape, files: [{ file, photo }], menuBoard: { lines, unreadable, note } | null }]
 *   unused  [{ file, photo, kind, menu, stars, reason }]
 *   fixes   서버가 바로잡은 것 글 목록
 * vlog에는 메뉴판 목록이 없어 메뉴판 사진 칸도 사진만 보인다(menuBoard null).
 *   note    계획이 없을 때 이유(planNote)
 *   total   칸에 든 사진 수
 */
export function photoPlanView(report, photos, { vlog = false } = {}) {
  const plan = report?.plan && typeof report.plan === 'object' ? report.plan : null;
  const note = str(report?.planNote);
  if (!plan && !note) return null;
  const board = list(plan?.menuBoard).filter((m) => str(m?.name)).map((m) => ({ name: str(m.name), price: formatWon(m.price) }));
  const slots = list(plan?.slots).map((slot, i) => {
    const files = list(slot?.files).map(str).filter(Boolean).map((file) => ({ file, photo: findPhoto(photos, file) }));
    const isBoard = !vlog && str(slot?.kind) === '메뉴판';
    const unreadable = files.reduce((sum, f) => sum + (Number(f.photo?.analysis?.menuUnreadable) || 0), 0);
    return {
      key: `${i}-${slotLabel(slot)}`,
      label: slotLabel(slot),
      shape: shapeLabel(slot),
      files,
      menuBoard: isBoard ? { lines: board.map((m) => (m.price ? `${m.name} ${m.price}` : m.name)), unreadable, note: str(plan?.menuBoardNote) } : null,
    };
  });
  const unused = list(plan?.unused).filter((u) => str(u?.file)).map((u) => ({
    file: str(u.file),
    photo: findPhoto(photos, str(u.file)),
    kind: str(u.kind),
    menu: str(u.menu) === MENU_UNKNOWN ? '' : str(u.menu),
    stars: scoreStars(u.score),
    reason: str(u.reason),
  }));
  return {
    slots,
    unused,
    fixes: list(plan?.fixes).map(str).filter(Boolean),
    note,
    total: slots.reduce((n, s) => n + s.files.length, 0),
  };
}

/* 접힌 칸의 요약 줄 */
export function photoPlanSummary(view) {
  if (!view) return '';
  if (view.slots.length === 0) return '사진 배치 · 계획 없음';
  return `사진 배치 · 칸 ${view.slots.length}개 · 사진 ${view.total}장${view.unused.length ? ` · 안 넣은 사진 ${view.unused.length}장` : ''}`;
}
