/**
 * @작성자 : zemnnni
 * @파일명 : modalFocus
 * @작성일 : 2026-12-16
 * @설명 : 모달의 포커스 판단(처음 둘 자리, Tab 순환 대상). DOM 없이 값만 보고 정하므로 node:test로 확인한다.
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
 * 모달을 닫을 때 포커스를 돌려줄 자리. 연 요소가 DOM에 남아 있으면 그것, 메뉴 항목처럼 함께 사라졌으면
 * 그 메뉴를 연 버튼(fallback), 둘 다 없으면 null(브라우저 기본에 맡긴다).
 */
export function returnFocusTarget(opener, fallback) {
  if (opener?.isConnected) return opener;
  if (fallback?.isConnected) return fallback;
  return null;
}
