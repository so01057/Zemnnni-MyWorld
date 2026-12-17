/**
 * @작성자 : zemnnni
 * @파일명 : modalFocus
 * @작성일 : 2026-12-16
 * @설명 : 모달 대화상자의 포커스 판단(처음 둘 자리, Tab 순환 대상)과 뒤 화면 inert 적용·복원.
 *        DOM 전체가 아니라 요소의 속성 몇 개만 쓰므로 node:test로 확인한다.
 */

export const FOCUSABLE = [
  'button:not([disabled])',
  'input:not([disabled]):not([type="hidden"])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  'summary',
  '[href]',
  '[tabindex]:not([tabindex="-1"])',
].join(', ');

const TEXT_ENTRY_TAGS = new Set(['INPUT', 'SELECT', 'TEXTAREA']);
const NON_TEXT_INPUT_TYPES = new Set(['checkbox', 'radio', 'button', 'submit', 'reset', 'color', 'file', 'range']);

/* 처음 포커스를 둘 자리: 첫 입력칸, 없으면 첫 포커스 대상. 없으면 -1(대화상자 자체) */
export function initialFocusIndex(elements) {
  const entry = elements.findIndex((el) => TEXT_ENTRY_TAGS.has(el.tagName)
    && !(el.tagName === 'INPUT' && NON_TEXT_INPUT_TYPES.has(String(el.type).toLowerCase())));
  if (entry >= 0) return entry;
  return elements.length > 0 ? 0 : -1;
}

/*
 * Tab을 눌렀을 때 직접 옮겨야 할 자리. -1이면 브라우저 기본 이동에 맡긴다.
 * activeIndex가 -1이면 포커스가 목록 밖(대화상자 자체 등)에 있으니 방향에 맞는 끝으로 보낸다.
 */
export function trapTabIndex(count, activeIndex, shiftKey) {
  if (count <= 0) return -1;
  if (activeIndex < 0) return shiftKey ? count - 1 : 0;
  if (shiftKey && activeIndex === 0) return count - 1;
  if (!shiftKey && activeIndex === count - 1) return 0;
  return -1;
}

/*
 * keep(대화상자 포털)을 뺀 형제 요소에 inert와 aria-hidden="true"를 붙이고, 되돌리는 함수를 돌려준다.
 * 이미 inert인 요소는 건드리지 않는다. aria-hidden은 원래 값을 기억했다가 되돌린다
 * (inert만으로는 접근성 트리에서 빠지지 않는 도구가 있다).
 */
export function inertSiblings(siblings, keep) {
  const marked = [];
  for (const el of siblings) {
    if (el === keep || el.hasAttribute('inert')) continue;
    marked.push({ el, ariaHidden: el.getAttribute('aria-hidden') });
    el.setAttribute('inert', '');
    el.setAttribute('aria-hidden', 'true');
  }
  return () => {
    for (const { el, ariaHidden } of marked) {
      el.removeAttribute('inert');
      if (ariaHidden === null) el.removeAttribute('aria-hidden');
      else el.setAttribute('aria-hidden', ariaHidden);
    }
  };
}

/*
 * 닫을 때 포커스를 돌릴 자리. chain은 열 때 잡아 둔 [연 요소, 부모, 조부모, …]다.
 * 연 요소가 아직 화면에 있으면 그 요소, 사라졌으면(더보기 메뉴 항목처럼 메뉴와 함께 닫힘) 아직 남아 있는
 * 가장 가까운 조상 안의 첫 포커스 대상(예: 더보기 버튼). 없으면 null.
 */
export function returnFocusTarget(chain, focusableSelector = FOCUSABLE) {
  const [opener, ...ancestors] = chain;
  if (opener?.isConnected) return opener;
  const alive = ancestors.find((el) => el?.isConnected);
  return alive?.querySelector(focusableSelector) ?? null;
}

/*
 * 제출이 실패한 뒤 포커스를 둘 자리. 처리 중에는 제출 버튼과 입력칸이 disabled라 포커스가 body로 빠진다.
 * 다시 고칠 입력칸(targets 앞쪽부터 화면에 남은 첫 요소)으로 옮기고, 없으면 마지막 후보(오류 문구)로 옮긴다.
 * 옮긴 요소를 돌려준다. 후보가 모두 없으면 null.
 */
export function focusAfterFailure(targets) {
  const alive = targets.filter((el) => el?.isConnected && !el.disabled);
  const target = alive[0] ?? null;
  target?.focus();
  return target;
}

/*
 * 처리(제출·업로드·삭제)를 시작하기 직전에 부른다. 처리 중에는 누른 버튼과 입력이 disabled가 되어 그 위의
 * 포커스가 body로 빠지므로, 미리 tabIndex=-1인 대화상자 자체(dialog)로 옮겨 처리 중에도 대화상자 안에 둔다.
 * active는 지금 포커스를 가진 요소(document.activeElement). 옮겼으면 true, 이미 대화상자 자체에 있으면 false.
 */
export function holdFocusOnDialog(dialog, active) {
  if (!dialog || active === dialog) return false;
  dialog.focus();
  return true;
}

/*
 * 처리가 끝난 뒤 포커스를 다음 자리(예: 이미지 선택 버튼)로 보내야 하는지. 대화상자 밖(body로 빠짐)이면 보내고,
 * 처리 중 holdFocusOnDialog로 대화상자 자체에 맡겨 둔 경우(held)도 보낸다. 사용자가 대화상자 안 다른 요소로
 * 옮겼거나, 처음 열려 대화상자 자체에 있는 것(held 아님)은 그대로 둔다.
 */
export function needsFocusAfterBusy(dialog, active, held) {
  if (!dialog) return false;
  if (!dialog.contains(active)) return true;
  return Boolean(held) && active === dialog;
}

/*
 * 모달이 열린 동안 window capture 단계에서 받은 keydown을 처리한다. Escape(한글 조합 중이 아닐 때)면
 * 전파를 멈춰 뒤 화면(더보기 메뉴 등 document에서 Escape를 받는 것)이 같이 닫히지 않게 하고 close를 부른다.
 * 같은 window에 걸린 다른 모달의 리스너도 stopImmediatePropagation으로 막아, 겹친 창에서 등록 순서와 상관없이
 * Escape 한 번은 맨 위 한 겹만 닫는다(맨 위가 아닌 창은 이 함수를 부르지 않고 넘겨야 한다).
 * close가 없으면(처리 중) 전파만 멈추고 닫지 않는다. 처리했으면 true.
 * 전파를 window capture에서 멈추므로 모달 안에 Escape를 스스로 받는 요소(드롭다운 등)를 넣으면 그 요소는
 * Escape를 받지 못한다. 그런 요소를 넣을 때는 이 함수를 부르기 전에 그 요소가 열려 있는지 먼저 본다.
 */
export function handleModalEscape(e, close) {
  if (e.key !== 'Escape' || e.isComposing) return false;
  e.stopImmediatePropagation();
  close?.();
  return true;
}

/*
 * 모달 바탕(data-modal-layer) 누르기. 누름(mousedown)과 뗌(mouseup)이 둘 다 바탕 자체에서 일어난 뒤의 click에서만
 * 닫는다. 카드 안에서 시작해 바탕에서 떼거나, 바탕에서 시작해 카드에서 떼는 끌기는 닫지 않는다(그때 click은
 * 공통 조상인 바탕에서 일어나므로 click의 target만으로는 가를 수 없다). 휴대폰 탭도 mousedown·mouseup·click이
 * 차례로 오고, 손가락을 끌면 click이 오지 않아 닫히지 않는다.
 * 바탕 자체의 mousedown은 기본 동작을 막아 포커스가 body로 빠지지 않게 한다(그래야 닫을 때 연 요소로 돌아간다).
 * mousedown에서 바로 닫지 않는 것은 휴대폰 탭의 뒤이은 click이 아래 요소(날짜 칸 등)에 떨어지지 않게 하려는 것이다.
 * 누름 상태를 기억하므로 모달마다 한 번 만들어 둔다(React: useState(createBackdropPress)).
 * onClick(e, close)의 close가 없으면(처리 중) 닫지 않는다. 닫았으면 true.
 */
export function createBackdropPress() {
  let downOnBackdrop = false;
  let upOnBackdrop = false;
  return {
    onMouseDown(e) {
      downOnBackdrop = e.target === e.currentTarget;
      upOnBackdrop = false;
      if (downOnBackdrop) e.preventDefault();
    },
    onMouseUp(e) {
      upOnBackdrop = downOnBackdrop && e.target === e.currentTarget;
    },
    onClick(e, close) {
      const both = downOnBackdrop && upOnBackdrop && e.target === e.currentTarget;
      downOnBackdrop = false;
      upOnBackdrop = false;
      if (!both || !close) return false;
      close();
      return true;
    },
  };
}

/* 대화상자 안에서 지금 보이는 포커스 대상(숨긴 파일 입력 등은 뺀다) */
export function focusableIn(box) {
  return [...box.querySelectorAll(FOCUSABLE)].filter((el) => el.getClientRects().length > 0);
}

/* 대화상자 onKeyDown에서 부른다. Tab·Shift+Tab을 box 안에서 돌리고, 포커스 대상이 없으면 box 자체에 둔다 */
export function trapTabIn(box, e) {
  if (e.key !== 'Tab' || !box) return;
  const items = focusableIn(box);
  if (items.length === 0) { e.preventDefault(); box.focus(); return; }
  const next = trapTabIndex(items.length, items.indexOf(document.activeElement), e.shiftKey);
  if (next < 0) return;
  e.preventDefault();
  items[next].focus();
}
